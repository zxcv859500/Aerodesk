import {
  isControlMessageWithinLimit,
  isSupportedKeyCode,
  keyReleaseEvent,
  mapPointer,
  normalizeWheel,
  validateClipboardText,
} from "./input.js";
import { sessionHello, viewerWebSocketURL } from "./windows-viewer-protocol.js";
import { recoveryDecision, shouldRetryRelayError } from "./recovery.js";

const video = document.querySelector("#remote-screen");
const screenGrid = document.querySelector("#remote-screens");
const screenVideos = new Map([[0, video]]);
const statusText = document.querySelector("#viewer-status");
const audioToggle = document.querySelector("#audio-toggle");
let current = null;
let pressedKeys = new Set();
let pressedButtons = new Set();
let controlling = false;
let pendingMove = null;
let moveFrame = 0;

function post(message) {
  window.chrome?.webview?.postMessage(message);
}

function sendControl(data) {
  const channel = current?.channel;
  if (!current?.active || !channel || channel.readyState !== "open") return false;
  if (channel.bufferedAmount > 262144) {
    const message = "입력 전송이 지연되어 원격 세션을 다시 연결합니다.";
    recover(current, message);
    return false;
  }
  if (data.type === "pointer" && data.action === "move" && channel.bufferedAmount > 16384)
    return false;
  try {
    channel.send(JSON.stringify(data));
    return true;
  } catch {
    return false;
  }
}

function setStatus(state, message) {
  statusText.textContent = message || state;
  post({ type: "status", state, message: message || "" });
}

function trackScreenIndex(track, mid = null) {
  if (track.id === "screen") return 0;
  const match = /^screen-([0-3])$/.exec(track.id);
  if (match) return Number(match[1]);
  return typeof mid === "string" && /^[0-3]$/.test(mid) ? Number(mid) : null;
}

function updateAudioControl(context) {
  const canPlay = Boolean(context.audioTrack && context.audioAvailable && context.hostAudioEnabled);
  const primary = screenVideos.get(0);
  if (primary) primary.muted = !canPlay || context.audioMuted;
  audioToggle.disabled = !canPlay;
  if (!context.audioAvailable) {
    audioToggle.textContent = "호스트 오디오 꺼짐";
  } else if (!context.hostAudioEnabled) {
    audioToggle.textContent = "호스트 음소거";
  } else {
    audioToggle.textContent = context.audioMuted ? "소리 켜기" : "소리 끄기";
  }
  audioToggle.setAttribute("aria-pressed", String(!context.audioMuted && canPlay));
}

function attachAudioTrack(context, track) {
  context.audioTrack = track;
  const primary = screenVideos.get(0);
  const primaryTrack = context.remoteTracks.get(0);
  if (primary && primaryTrack) {
    primary.srcObject = new MediaStream([primaryTrack, track]);
    primary.muted = true;
    primary.play().catch(() => {
      if (context.active && current === context)
        statusText.textContent = "원격 소리를 들으려면 소리 켜기를 누르세요.";
    });
  }
  updateAudioControl(context);
}

function screenVideo(index, name = `화면 ${index + 1}`) {
  let element = screenVideos.get(index);
  if (!element && screenGrid && typeof document.createElement === "function") {
    const tile = document.createElement("section");
    tile.className = "screen-tile";
    tile.dataset.screen = String(index);
    const title = document.createElement("h2");
    title.className = "screen-title";
    const next = document.createElement("video");
    next.dataset.screen = String(index);
    next.tabIndex = 0;
    next.playsInline = true;
    next.autoplay = true;
    next.setAttribute("aria-label", `원격 ${name}`);
    tile.append(title, next);
    screenGrid.append(tile);
    element = next;
    screenVideos.set(index, element);
    attachInputHandlers(element, index);
  }
  if (!element) return null;
  const tile = element.closest?.(".screen-tile");
  if (tile) {
    tile.hidden = true;
    const title = tile.querySelector(".screen-title");
    if (title) title.textContent = name;
    element.setAttribute?.("aria-label", `원격 ${name}`);
  }
  return element;
}

function sendResize(index, element) {
  const rect = element.getBoundingClientRect();
  sendControl({
    type: "resize",
    screen: index,
    width: Math.max(320, Math.min(3840, Math.round(rect.width * devicePixelRatio))),
    height: Math.max(180, Math.min(2160, Math.round(rect.height * devicePixelRatio))),
  });
}

function applyScreenList(context, descriptors) {
  if (!Array.isArray(descriptors) || descriptors.length > 4) return;
  const next = new Map();
  let previous = -1;
  for (const item of descriptors) {
    if (!item || !Number.isInteger(item.index) || item.index < 0 || item.index > 3 ||
        item.index <= previous || typeof item.name !== "string" || !item.name.trim() ||
        item.name.length > 128 || !Number.isInteger(item.width) || item.width < 1 || item.width > 32768 ||
        !Number.isInteger(item.height) || item.height < 1 || item.height > 32768) return;
    next.set(item.index, { ...item });
    previous = item.index;
  }
  context.screens = next;
  for (const [index, screen] of next) {
    const element = screenVideo(index, screen.name);
    if (!element) continue;
    element.closest?.(".screen-tile")?.removeAttribute?.("hidden");
    const track = context.remoteTracks.get(index);
    if (track && element.srcObject?.getVideoTracks?.()[0] !== track) {
      element.srcObject = new MediaStream([track]);
      element.play?.().catch(() => {
        if (context.active) statusText.textContent = "원격 화면을 시작할 수 없습니다. 화면을 눌러 재생하세요.";
      });
    }
    if (context.channel?.readyState === "open") sendResize(index, element);
  }
  for (const [index, element] of screenVideos) {
    if (!next.has(index)) element.closest?.(".screen-tile")?.setAttribute?.("hidden", "");
  }
}

function releasePressedInput() {
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  pendingMove = null;
  sendControl({ type: "release" });
  pressedKeys.clear();
  pressedButtons.clear();
}

function releaseInput(notify = false) {
  releasePressedInput();
  controlling = false;
  if (notify) post({ type: "status", state: "control-disabled", connected: current?.connected === true });
}

function closePeer(context, deactivate = true) {
  if (!context) return;
  if (deactivate) context.active = false;
  clearTimeout(context.connectionTimer);
  clearTimeout(context.iceTimer);
  try { context.channel?.close(); } catch {}
  try { context.pc?.close(); } catch {}
  context.channel = null;
  context.pc = null;
  audioToggle.disabled = true;
  audioToggle.textContent = "호스트 오디오 꺼짐";
  audioToggle.setAttribute("aria-pressed", "false");
  for (const [index, screenVideo] of screenVideos) {
    if (screenVideo.srcObject) screenVideo.srcObject = null;
    screenVideo.muted = true;
    if (index === 0) screenVideo.closest?.(".screen-tile")?.setAttribute?.("hidden", "");
    else {
      screenVideo.closest?.(".screen-tile")?.remove?.();
      screenVideos.delete(index);
    }
  }
}

function fail(context, message) {
  if (!context?.active || current !== context) return;
  context.active = false;
  releaseInput();
  context.connected = false;
  context.authorization = "";
  closePeer(context, false);
  try { context.ws?.close(); } catch {}
  statusText.textContent = message;
  post({ type: "status", state: "failed", message });
}

function recover(context, message) {
  if (!context?.active || current !== context || context.recoveryScheduled) return;
  const decision = recoveryDecision(context.recoveryAttempts);
  if (!decision.retry) {
    fail(context, message);
    return;
  }
  context.recoveryScheduled = true;
  releaseInput();
  context.connected = false;
  closePeer(context, false);
  try { context.ws?.close(); } catch {}
  setStatus("recovering", message);
  context.recoveryTimer = setTimeout(() => {
    if (!context.active || current !== context) return;
    start(context.directoryURL, context.sessionId, context.authorization, context.recoveryAttempts + 1);
  }, decision.delayMs);
}

function gatherIce(context) {
  const pc = context.pc;
  if (pc.iceGatheringState === "complete") return Promise.resolve();
  return new Promise((resolve, reject) => {
    const finish = (error) => {
      clearTimeout(context.iceTimer);
      pc.removeEventListener("icegatheringstatechange", changed);
      context.cancelGather = null;
      error ? reject(error) : resolve();
    };
    const changed = () => {
      if (pc.iceGatheringState === "complete") finish();
    };
    context.cancelGather = () => finish(new Error("연결이 취소되었습니다."));
    context.iceTimer = setTimeout(
      () => {
        const error = new Error("네트워크 경로를 확인하는 시간이 초과됐습니다.");
        error.name = "TimeoutError";
        finish(error);
      },
      15000,
    );
    pc.addEventListener("icegatheringstatechange", changed);
  });
}

async function startPeer(context, iceServers) {
  if (!context.active || context.pc || !Array.isArray(iceServers)) return;
  const pc = context.pc = new RTCPeerConnection({ iceServers, bundlePolicy: "max-bundle" });
  const receivers = Array.from({ length: 4 }, () => pc.addTransceiver("video", { direction: "recvonly" }));
  pc.addTransceiver("audio", { direction: "recvonly" });
  const codecs = RTCRtpReceiver.getCapabilities("video")?.codecs.filter((codec) =>
    /video\/(h264|rtx)/i.test(codec.mimeType));
  if (!codecs?.some((codec) => /video\/h264/i.test(codec.mimeType)))
    throw new Error("이 WebView2 런타임은 H.264 WebRTC 수신을 지원하지 않습니다.");
  receivers.forEach((receiver) => receiver.setCodecPreferences?.(codecs));

  pc.ontrack = (event) => {
    if (!context.active || current !== context) return;
    if (event.track.kind === "audio") {
      attachAudioTrack(context, event.track);
      return;
    }
    const index = trackScreenIndex(event.track, event.transceiver?.mid);
    if (index === null) return;
    context.remoteTracks.set(index, event.track);
    if (!context.screens.size && index === 0) {
      applyScreenList(context, [{ index: 0, name: "화면 1", width: 1920, height: 1080 }]);
      return;
    }
    const descriptor = context.screens.get(index);
    if (!descriptor) return;
    const target = screenVideo(index, descriptor.name);
    if (!target) return;
    target.closest?.(".screen-tile")?.removeAttribute?.("hidden");
    const tracks = [event.track];
    if (index === 0 && context.audioTrack) tracks.push(context.audioTrack);
    target.srcObject = new MediaStream(tracks);
    target.muted = index !== 0 || context.audioMuted || !context.audioAvailable || !context.hostAudioEnabled;
    target.play?.().catch(() => {
      if (context.active) statusText.textContent = "원격 화면을 시작할 수 없습니다. 화면을 눌러 재생하세요.";
    });
  };
  pc.onconnectionstatechange = () => {
    if (!context.active || current !== context) return;
    if (pc.connectionState === "connected") {
      clearTimeout(context.connectionTimer);
      context.connected = true;
      context.recoveryAttempts = 0;
      setStatus("connected", "원격 화면에 연결되었습니다.");
    } else if (pc.connectionState === "failed") {
      recover(context, "직접 연결과 TURN 중계가 끊겼습니다. 다시 연결을 시도합니다.");
    } else if (pc.connectionState === "disconnected") {
      recover(context, "원격 네트워크 연결이 끊겼습니다. 다시 연결을 시도합니다.");
    }
  };

  const channel = context.channel = pc.createDataChannel("control", { ordered: true });
  channel.onopen = () => {
    if (!context.active) return;
    for (const [index, descriptor] of context.screens) {
      const target = screenVideo(index, descriptor.name);
      if (target) sendResize(index, target);
    }
  };
  channel.onclose = () => {
    if (context.active) recover(context, "원격 제어 채널이 종료되어 다시 연결합니다.");
  };
  channel.onmessage = (event) => {
    if (!context.active || !isControlMessageWithinLimit(event.data)) return;
    try {
      const data = JSON.parse(event.data);
      if (data.type === "screens") {
        applyScreenList(context, data.screens);
        return;
      }
      if (data.type === "audio-state" && typeof data.available === "boolean" &&
          typeof data.enabled === "boolean" && (!data.enabled || data.available)) {
        context.audioAvailable = data.available;
        context.hostAudioEnabled = data.enabled;
        updateAudioControl(context);
        return;
      }
      if (data.type === "clipboard-text" && typeof data.text === "string") {
        validateClipboardText(data.text, true);
        post({ type: "clipboard-text", text: data.text });
      }
    } catch {
      /* Ignore malformed data channel messages. */
    }
  };

  await pc.setLocalDescription(await pc.createOffer());
  try {
    await gatherIce(context);
  } catch (error) {
    if (error instanceof Error && error.name === "TimeoutError") {
      recover(context, "네트워크 경로 확인 시간이 초과되어 다시 연결합니다.");
      return;
    }
    throw error;
  }
  if (!context.active || context.ws.readyState !== WebSocket.OPEN) return;
  context.ws.send(JSON.stringify({ type: "offer", sdp: pc.localDescription.sdp }));
}

async function start(directoryURL, sessionId, authorization, recoveryAttempts = 0) {
  stop();
  let socketURL;
  let hello;
  try {
    socketURL = viewerWebSocketURL(directoryURL);
    hello = sessionHello(sessionId, authorization);
  } catch (error) {
    post({ type: "error", message: error instanceof Error ? error.message : "세션 정보가 올바르지 않습니다." });
    return;
  }
  const context = current = {
    active: true,
    connected: false,
    recoveryAttempts,
    recoveryScheduled: false,
    directoryURL,
    sessionId,
    authorization,
    ws: null,
    pc: null,
    channel: null,
    cancelGather: null,
    remoteTracks: new Map(),
    audioTrack: null,
    audioAvailable: false,
    hostAudioEnabled: false,
    audioMuted: true,
    screens: new Map(),
  };
  setStatus("connecting", "호스트 화면을 연결하고 있습니다.");
  context.connectionTimer = setTimeout(() =>
    recover(context, "원격 화면 연결 시간이 초과되어 다시 시도합니다."), 45000);
  try {
    context.ws = new WebSocket(socketURL);
    context.ws.onopen = () => {
      if (!context.active) return;
      try {
        context.ws.send(JSON.stringify(sessionHello(sessionId, context.authorization)));
      } catch {
        fail(context, "중계 서버 인증을 시작하지 못했습니다.");
      }
    };
    context.ws.onmessage = async (event) => {
      if (!context.active || typeof event.data !== "string" || event.data.length > 262144) return;
      try {
        const message = JSON.parse(event.data);
        if (message.type === "ready") await startPeer(context, message.iceServers || []);
        else if (message.type === "answer" && context.pc && typeof message.sdp === "string")
          await context.pc.setRemoteDescription({ type: "answer", sdp: message.sdp });
        else if (message.type === "error") {
          const error = typeof message.message === "string" ? message.message : "중계 서버가 원격 연결을 거부했습니다.";
          if (shouldRetryRelayError(error, context.recoveryAttempts)) recover(context, "중계 서버가 다시 연결을 요청했습니다.");
          else fail(context, "중계 서버가 원격 연결을 거부했습니다.");
        }
        else if (message.type === "peer-left") fail(context, "호스트 공유가 종료되었습니다.");
      } catch (error) {
        fail(context, error instanceof Error ? error.message : "원격 연결 응답이 올바르지 않습니다.");
      }
    };
    context.ws.onerror = () => recover(context, "중계 서버에 다시 연결하고 있습니다.");
    context.ws.onclose = () => {
      if (!context.active) return;
      recover(context, "중계 서버 연결이 종료되어 다시 연결합니다.");
    };
  } catch (error) {
    fail(context, error instanceof Error ? error.message : "원격 연결을 시작하지 못했습니다.");
  }
}

function stop() {
  const context = current;
  releaseInput();
  current = null;
  if (!context) return;
  context.active = false;
  clearTimeout(context.connectionTimer);
  clearTimeout(context.recoveryTimer);
  context.cancelGather?.();
  closePeer(context);
  try { context.ws?.close(); } catch {}
  context.authorization = "";
  statusText.textContent = "호스트 승인을 기다리고 있습니다.";
}

function setControl(enabled) {
  controlling = enabled === true && current?.connected === true && current.channel?.readyState === "open";
  if (controlling) {
    const focused = document.activeElement?.tagName === "VIDEO" ? document.activeElement : video;
    focused.focus?.({ preventScroll: true });
  }
  else releaseInput();
}

function sendClipboardText(text) {
  try {
    validateClipboardText(text);
  } catch (error) {
    post({ type: "error", message: error instanceof Error ? error.message : "텍스트 형식이 올바르지 않습니다." });
    return false;
  }
  return sendControl({ type: "clipboard-set", text });
}

function requestHostClipboardText() {
  return sendControl({ type: "clipboard-get" });
}

function pointerPosition(event, target, clamp = false) {
  return mapPointer(event.clientX, event.clientY, target.getBoundingClientRect(), target.videoWidth, target.videoHeight, clamp);
}

function flushMove() {
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (pendingMove && controlling) sendControl(pendingMove);
  pendingMove = null;
}

function attachInputHandlers(target, screen) {
  const withScreen = (event) => ({ ...event, screen });
  target.addEventListener("pointermove", (event) => {
    if (!controlling || event.pointerType === "touch") return;
    const position = pointerPosition(event, target, pressedButtons.size > 0);
    if (!position) return;
    pendingMove = withScreen({ type: "pointer", action: "move", ...position, button: pressedButtons.values().next().value ?? 0 });
    if (!moveFrame) moveFrame = requestAnimationFrame(flushMove);
  });
  target.addEventListener("pointerdown", (event) => {
    if (!controlling || ![0, 1, 2].includes(event.button) || event.pointerType === "touch") return;
    const position = pointerPosition(event, target);
    if (!position) return;
    event.preventDefault();
    target.focus({ preventScroll: true });
    target.setPointerCapture(event.pointerId);
    flushMove();
    pressedButtons.add(event.button);
    sendControl(withScreen({ type: "pointer", action: "down", ...position, button: event.button }));
  });
  target.addEventListener("pointerup", (event) => {
    if (!controlling || !pressedButtons.has(event.button)) return;
    event.preventDefault();
    flushMove();
    const position = pointerPosition(event, target, true);
    if (position) sendControl(withScreen({ type: "pointer", action: "up", ...position, button: event.button }));
    else sendControl({ type: "release" });
    pressedButtons.delete(event.button);
    if (!pressedButtons.size && target.hasPointerCapture(event.pointerId)) target.releasePointerCapture(event.pointerId);
  });
  target.addEventListener("pointercancel", () => releaseInput(true));
  target.addEventListener("lostpointercapture", () => { if (pressedButtons.size) releaseInput(true); });
  target.addEventListener("contextmenu", (event) => { if (controlling) event.preventDefault(); });
  target.addEventListener("wheel", (event) => {
    if (!controlling || !pointerPosition(event, target)) return;
    event.preventDefault();
    sendControl(withScreen({ type: "wheel", ...normalizeWheel(event, target.clientHeight) }));
  }, { passive: false });
  target.addEventListener("keydown", (event) => {
    if (!controlling || event.code === "Escape" || event.isComposing || !isSupportedKeyCode(event.code)) return;
    event.preventDefault();
    pressedKeys.add(event.code);
    sendControl({ type: "key", action: "down", code: event.code });
  });
  target.addEventListener("blur", releasePressedInput);
}

attachInputHandlers(video, 0);
window.addEventListener("keyup", (event) => {
  const message = keyReleaseEvent(pressedKeys, event.code);
  if (!message) return;
  event.preventDefault();
  if (message.type === "release") releaseInput();
  else sendControl(message);
}, true);
window.addEventListener("keydown", (event) => {
  if (event.code === "Escape" && controlling) {
    releaseInput(true);
    event.preventDefault();
  }
}, true);
window.addEventListener("blur", releasePressedInput);
document.addEventListener("visibilitychange", () => { if (document.hidden) releaseInput(true); });
window.addEventListener("pagehide", stop);

audioToggle.addEventListener("click", async () => {
  if (!current?.active || !current.audioAvailable || !current.hostAudioEnabled) return;
  current.audioMuted = !current.audioMuted;
  updateAudioControl(current);
  if (!current.audioMuted) {
    try {
      await screenVideos.get(0)?.play();
    } catch {
      current.audioMuted = true;
      updateAudioControl(current);
      statusText.textContent = "WebView2에서 원격 소리를 재생할 수 없습니다.";
    }
  }
});

window.aeroDeskViewer = { start, stop, setControl, sendClipboardText, requestHostClipboardText };
post({ type: "ready" });
