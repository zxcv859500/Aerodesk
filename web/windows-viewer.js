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
const statusText = document.querySelector("#viewer-status");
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
    if (current.wasConnected || current.recoveryAttempts > 0) recover(current, message);
    else fail(current, message);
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
  if (video.srcObject) video.srcObject = null;
  video.hidden = true;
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
  if (!context?.active || current !== context || context.recoveryScheduled ||
      (!context.wasConnected && context.recoveryAttempts === 0)) return;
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
      () => finish(new Error("네트워크 경로를 확인하는 시간이 초과됐습니다.")), 15000,
    );
    pc.addEventListener("icegatheringstatechange", changed);
  });
}

async function startPeer(context, iceServers) {
  if (!context.active || context.pc || !Array.isArray(iceServers)) return;
  const pc = context.pc = new RTCPeerConnection({ iceServers, bundlePolicy: "max-bundle" });
  const receiver = pc.addTransceiver("video", { direction: "recvonly" });
  const codecs = RTCRtpReceiver.getCapabilities("video")?.codecs.filter((codec) =>
    /video\/(h264|rtx)/i.test(codec.mimeType));
  if (!codecs?.some((codec) => /video\/h264/i.test(codec.mimeType)))
    throw new Error("이 WebView2 런타임은 H.264 WebRTC 수신을 지원하지 않습니다.");
  receiver.setCodecPreferences?.(codecs);

  pc.ontrack = (event) => {
    if (!context.active || current !== context) return;
    video.srcObject = event.streams[0] || new MediaStream([event.track]);
    video.hidden = false;
    video.play().catch(() => {
      if (context.active) statusText.textContent = "원격 화면을 시작할 수 없습니다. 화면을 눌러 재생하세요.";
    });
  };
  pc.onconnectionstatechange = () => {
    if (!context.active || current !== context) return;
    if (pc.connectionState === "connected") {
      clearTimeout(context.connectionTimer);
      context.connected = true;
      context.wasConnected = true;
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
    const rect = video.getBoundingClientRect();
    sendControl({
      type: "resize",
      width: Math.max(1, Math.min(4096, Math.round(rect.width * devicePixelRatio))),
      height: Math.max(1, Math.min(4096, Math.round(rect.height * devicePixelRatio))),
    });
  };
  channel.onclose = () => {
    if (!context.active) return;
    if (context.wasConnected || context.recoveryAttempts > 0)
      recover(context, "원격 제어 채널이 종료되어 다시 연결합니다.");
    else fail(context, "원격 제어 채널이 종료되었습니다.");
  };
  channel.onmessage = (event) => {
    if (!context.active || !isControlMessageWithinLimit(event.data)) return;
    try {
      const data = JSON.parse(event.data);
      if (data.type === "clipboard-text" && typeof data.text === "string") {
        validateClipboardText(data.text, true);
        post({ type: "clipboard-text", text: data.text });
      }
    } catch {
      /* Ignore malformed data channel messages. */
    }
  };

  await pc.setLocalDescription(await pc.createOffer());
  await gatherIce(context);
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
    wasConnected: false,
    recoveryAttempts,
    recoveryScheduled: false,
    directoryURL,
    sessionId,
    authorization,
    ws: null,
    pc: null,
    channel: null,
    cancelGather: null,
  };
  setStatus("connecting", "호스트 화면을 연결하고 있습니다.");
  context.connectionTimer = setTimeout(() => fail(context, "원격 화면 연결 시간이 초과됐습니다."), 45000);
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
    context.ws.onerror = () => {
      if (context.wasConnected || context.recoveryAttempts > 0)
        recover(context, "중계 서버에 다시 연결하고 있습니다.");
      else fail(context, "중계 서버에 연결할 수 없습니다.");
    };
    context.ws.onclose = () => {
      if (!context.active) return;
      if (context.wasConnected || context.recoveryAttempts > 0)
        recover(context, "중계 서버 연결이 종료되어 다시 연결합니다.");
      else fail(context, "중계 서버 연결이 종료되었습니다.");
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
  if (controlling) video.focus({ preventScroll: true });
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

function pointerPosition(event, clamp = false) {
  return mapPointer(event.clientX, event.clientY, video.getBoundingClientRect(), video.videoWidth, video.videoHeight, clamp);
}

function flushMove() {
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (pendingMove && controlling) sendControl(pendingMove);
  pendingMove = null;
}

video.addEventListener("pointermove", (event) => {
  if (!controlling || event.pointerType === "touch") return;
  const position = pointerPosition(event, pressedButtons.size > 0);
  if (!position) return;
  pendingMove = { type: "pointer", action: "move", ...position, button: pressedButtons.values().next().value ?? 0 };
  if (!moveFrame) moveFrame = requestAnimationFrame(flushMove);
});
video.addEventListener("pointerdown", (event) => {
  if (!controlling || ![0, 1, 2].includes(event.button) || event.pointerType === "touch") return;
  const position = pointerPosition(event);
  if (!position) return;
  event.preventDefault();
  video.focus({ preventScroll: true });
  video.setPointerCapture(event.pointerId);
  flushMove();
  pressedButtons.add(event.button);
  sendControl({ type: "pointer", action: "down", ...position, button: event.button });
});
video.addEventListener("pointerup", (event) => {
  if (!controlling || !pressedButtons.has(event.button)) return;
  event.preventDefault();
  flushMove();
  const position = pointerPosition(event, true);
  if (position) sendControl({ type: "pointer", action: "up", ...position, button: event.button });
  else sendControl({ type: "release" });
  pressedButtons.delete(event.button);
  if (!pressedButtons.size && video.hasPointerCapture(event.pointerId)) video.releasePointerCapture(event.pointerId);
});
video.addEventListener("pointercancel", () => releaseInput(true));
video.addEventListener("lostpointercapture", () => { if (pressedButtons.size) releaseInput(true); });
video.addEventListener("contextmenu", (event) => { if (controlling) event.preventDefault(); });
video.addEventListener("wheel", (event) => {
  if (!controlling || !pointerPosition(event)) return;
  event.preventDefault();
  sendControl({ type: "wheel", ...normalizeWheel(event, video.clientHeight) });
}, { passive: false });
video.addEventListener("keydown", (event) => {
  if (!controlling || event.code === "Escape" || event.isComposing || !isSupportedKeyCode(event.code)) return;
  event.preventDefault();
  pressedKeys.add(event.code);
  sendControl({ type: "key", action: "down", code: event.code });
});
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

window.aeroDeskViewer = { start, stop, setControl, sendClipboardText, requestHostClipboardText };
post({ type: "ready" });
