import {
  calculateMetrics,
  isControlMessageWithinLimit,
  isSupportedKeyCode,
  keyReleaseEvent,
  mapPointer,
  normalizeWheel,
  parseSessionLink,
  validateClipboardText,
  validateSession,
} from "./input.js";
import { recoveryDecision, shouldRetryRelayError } from "./recovery.js";
import { createTelemetry, setBoundedMapEntry } from "./telemetry.js";
import { resolutionRequest } from "./resolution.js";
import {
  turnCredentialRenewalDelay,
  usesRelayCandidatePair,
} from "./turn-credentials.js";

const $ = (id) => document.getElementById(id);
const video = $("remote-video");
const screenGrid = $("remote-screens");
const screenVideos = new Map([[0, video]]);
const controlToggle = $("control-toggle");
const pasteClipboard = $("paste-clipboard");
const copyClipboard = $("copy-clipboard");
const audioToggle = $("audio-toggle");
let current = null;
let serial = 0;
let controlling = false;
const pressedKeys = new Set();
const pressedButtons = new Set();
let pendingMove = null;
let moveFrame = 0;
let activePointerScreen = null;
let pendingClipboardCopy = false;
const profiles = [];
const MAX_PENDING_INPUT_ACKS = 4096;
let selectedID = null;
let activeProfile = null;
let editingID = null;
let notificationTimer = 0;
let profileSerial = 0;

const stateText = {
  idle: "연결 대기",
  connecting: "호스트 확인 중",
  negotiating: "연결 설정 중",
  connected: "연결됨",
  recovering: "연결 복구 중",
  error: "연결 실패",
};

function showMessage(text, error = false) {
  clearTimeout(notificationTimer);
  $("message").hidden = !text;
  $("message").textContent = text || "";
  $("message").classList.toggle("error", error);
  if (text && !error)
    notificationTimer = setTimeout(() => {
      $("message").hidden = true;
    }, 4500);
}

function setState(state) {
  document.body.dataset.state = state;
  $("connection-status").textContent = stateText[state];
  const active = state === "connected";
  const busy = ["connecting", "negotiating", "recovering"].includes(state);
  $("stage-dot").className =
    `status-dot${active ? " active" : busy ? " pending" : state === "error" ? " error" : ""}`;
  document.querySelectorAll('[data-action="connect"]').forEach((button) => {
    button.disabled = active || busy;
  });
  $("connection-spinner").hidden = !busy;
  $("session-retry").hidden = state !== "error";
  $("stage-title").textContent =
    state === "error"
      ? "PC에 연결할 수 없습니다"
      : `${activeProfile?.name || "PC"}에 연결 중…`;
  $("stage-description").textContent =
    state === "error"
      ? "호스트의 공유 상태와 네트워크 연결을 확인해주세요."
      : state === "negotiating"
        ? "보안 연결을 설정하고 있습니다."
        : "호스트의 응답을 기다리고 있습니다.";
}

function selectProfile(id) {
  selectedID = id;
  document.querySelectorAll(".pc-card").forEach((card) => {
    const selected = card.dataset.profile === id;
    card.classList.toggle("selected", selected);
    card.setAttribute("aria-current", String(selected));
  });
}

function renderProfiles() {
  const query = $("search-pcs").value.trim().toLocaleLowerCase();
  const filtered = profiles.filter((profile) =>
    profile.name.toLocaleLowerCase().includes(query),
  );
  if ($("sort-pcs").value === "name")
    filtered.sort((a, b) => a.name.localeCompare(b.name));
  const grid = $("pc-grid");
  grid.replaceChildren();
  filtered.forEach((profile, index) => {
    const card = document.createElement("article");
    card.className = "pc-card";
    card.tabIndex = 0;
    card.dataset.profile = profile.id;
    card.setAttribute("aria-label", `${profile.name} 원격 PC`);
    card.innerHTML = `<div class="pc-preview" aria-hidden="true"><div class="pc-monitor"><svg viewBox="0 0 96 76"><rect x="7" y="6" width="82" height="51" rx="3" fill="#f6f9fc"/><rect x="12" y="11" width="72" height="40" rx="1" fill="#d0deeb" stroke="none"/><path d="M35 68h26M48 57v11"/><path d="M42 25h12v13H42zM44 22h8M46 41h4" stroke="#7895b1"/></svg></div></div><div class="pc-card-info"><div class="pc-text"><h2 class="pc-name"></h2><p class="pc-description"></p></div><div class="card-actions"><button class="button card-connect" data-action="connect" type="button">연결</button><details class="card-menu"><summary class="icon-button" aria-label="PC 옵션"><svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="4" r="1"/><circle cx="10" cy="10" r="1"/><circle cx="10" cy="16" r="1"/></svg></summary><div class="card-menu-popover"><button class="edit-pc" type="button">PC 편집</button><button class="delete-pc" type="button">제거</button></div></details></div></div>`;
    card.querySelector(".pc-name").textContent = profile.name;
    card.querySelector(".pc-description").textContent = profile.relayOnly
      ? "macOS · TURN 중계"
      : "macOS";
    const connect = card.querySelector('[data-action="connect"]');
    if (index === 0) connect.id = "connect";
    connect.addEventListener("click", (event) => {
      event.stopPropagation();
      connectProfile(profile);
    });
    card.addEventListener("click", () => selectProfile(profile.id));
    card.addEventListener("dblclick", (event) => {
      if (!event.target.closest("button, summary, details"))
        connectProfile(profile);
    });
    card.addEventListener("keydown", (event) => {
      if (event.target === card && event.code === "Enter") {
        event.preventDefault();
        connectProfile(profile);
      }
    });
    card
      .querySelector(".edit-pc")
      .addEventListener("click", () => openProfileDialog(profile));
    card.querySelector(".delete-pc").addEventListener("click", () => {
      const position = profiles.findIndex((item) => item.id === profile.id);
      if (position >= 0) profiles.splice(position, 1);
      if (selectedID === profile.id) selectedID = profiles[0]?.id || null;
      renderProfiles();
    });
    grid.append(card);
  });
  selectProfile(selectedID);
  $("pc-count").textContent = String(profiles.length);
  $("library-status-count").textContent = `${profiles.length}개의 PC`;
  $("library-empty").hidden = profiles.length > 0;
  $("no-results").hidden = !profiles.length || filtered.length > 0;
}

function openProfileDialog(profile = null) {
  editingID = profile?.id || null;
  document.querySelectorAll(".card-menu[open]").forEach((menu) => {
    menu.open = false;
  });
  $("dialog-title").textContent = profile ? "PC 편집" : "PC 추가";
  $("save-pc").textContent = profile ? "저장" : "추가";
  $("pc-name").value = profile?.name || "";
  $("session-link").value = "";
  $("room").value = profile?.room || "";
  $("token").value = profile?.token || "";
  $("relay-only").checked = profile?.relayOnly || false;
  $("link-hint").textContent = profile
    ? "링크를 비워두면 기존 연결 정보를 유지합니다."
    : "같은 중계 서버의 AeroDesk 연결 링크를 사용하세요.";
  $("manual-fields").open = false;
  $("form-error").hidden = true;
  $("pc-dialog").showModal();
  $("pc-name").focus();
}

function showLibrary() {
  closeSession();
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  $("session-view").hidden = true;
  $("pc-library").hidden = false;
  $("session-options").open = false;
  setState("idle");
  showMessage("");
  renderProfiles();
}

$("add-pc").addEventListener("click", () => openProfileDialog());
$("empty-add-pc").addEventListener("click", () => openProfileDialog());
$("close-dialog").addEventListener("click", () => $("pc-dialog").close());
$("cancel-dialog").addEventListener("click", () => $("pc-dialog").close());
$("pc-dialog").addEventListener("close", () => {
  $("session-link").value = "";
  $("room").value = "";
  $("token").value = "";
});
$("search-pcs").addEventListener("input", renderProfiles);
$("sort-pcs").addEventListener("change", renderProfiles);
document.addEventListener("click", (event) => {
  document
    .querySelectorAll(".card-menu[open], #session-options[open]")
    .forEach((menu) => {
      if (!menu.contains(event.target)) menu.open = false;
    });
});
$("connect-form").addEventListener("submit", (event) => {
  event.preventDefault();
  try {
    const credentials = $("session-link").value.trim()
      ? parseSessionLink($("session-link").value.trim(), location.origin)
      : validateSession($("room").value, $("token").value);
    const name = $("pc-name").value.trim();
    if (!name) throw new Error("PC 이름을 입력해주세요.");
    const profile = {
      id: editingID || `pc-${++profileSerial}`,
      name,
      ...credentials,
      relayOnly: $("relay-only").checked,
    };
    const position = profiles.findIndex((item) => item.id === editingID);
    if (position >= 0) profiles[position] = profile;
    else profiles.push(profile);
    selectedID = profile.id;
    $("pc-dialog").close();
    renderProfiles();
  } catch (error) {
    $("form-error").textContent = error.message;
    $("form-error").hidden = false;
  }
});
$("retry-connect").addEventListener("click", () => {
  if (activeProfile) connectProfile(activeProfile);
});
$("return-pcs").addEventListener("click", showLibrary);

function metric(id, value, unit) {
  const small = document.createElement("small");
  small.textContent = unit;
  $(id).replaceChildren(document.createTextNode(value), small);
}

function resetMetrics() {
  metric("metric-rtt", "—", "ms");
  metric("metric-fps", "—", "fps");
  metric("metric-bitrate", "—", "Mbps");
  metric("metric-loss", "—", "%");
}

function setControl(enabled) {
  enabled = Boolean(
    enabled && current?.channel?.readyState === "open" &&
      Array.from(screenVideos.values()).some((screen) =>
        !screen.closest(".remote-screen-tile")?.hidden && screen.videoWidth > 0),
  );
  if (!enabled) releaseInput();
  controlling = enabled;
  controlToggle.checked = enabled;
  screenVideos.forEach((screen) => screen.classList.toggle("controlling", enabled));
  $("control-badge").hidden = !enabled;
  $("view-mode").textContent = enabled ? "원격 제어" : "보기 전용";
  pasteClipboard.disabled = !enabled;
  copyClipboard.disabled = !enabled;
  if (enabled) {
    const focused = document.activeElement?.matches?.("video[data-screen]") ? document.activeElement : video;
    focused.focus({ preventScroll: true });
  }
}

function releaseInput() {
  pendingMove = null;
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (controlling || pressedKeys.size || pressedButtons.size)
    sendControl({ type: "release" });
  pressedKeys.clear();
  pressedButtons.clear();
  activePointerScreen = null;
  pendingClipboardCopy = false;
}

function closeSession(context = current) {
  if (!context || !context.active) return;
  context.active = false;
  if (context === current) setControl(false);
  clearTimeout(context.connectionTimer);
  clearTimeout(context.recoveryTimer);
  clearTurnCredentialRenewal(context);
  context.resolutionTimers?.forEach(clearTimeout);
  clearInterval(context.statsTimer);
  context.cancelGather?.();
  context.channel?.close();
  context.pc?.close();
  context.ws?.close(1000, "Session ended");
  if (context === current) {
    audioToggle.disabled = true;
    audioToggle.textContent = "호스트 오디오 꺼짐";
    audioToggle.setAttribute("aria-pressed", "false");
    current = null;
    controlToggle.disabled = true;
    pasteClipboard.disabled = true;
    copyClipboard.disabled = true;
    $("fullscreen").disabled = true;
    $("play-video").hidden = true;
    for (const [index, screen] of screenVideos) {
      screen.pause();
      screen.srcObject = null;
      screen.muted = true;
      if (index === 0) screen.closest(".remote-screen-tile").hidden = true;
      else {
        screen.closest(".remote-screen-tile").remove();
        screenVideos.delete(index);
      }
    }
    $("empty-state").hidden = false;
    resetMetrics();
  }
}

function trackScreenIndex(track, mid = null) {
  if (track.id === "screen") return 0;
  const match = /^screen-([0-3])$/.exec(track.id);
  if (match) return Number(match[1]);
  const negotiated = typeof mid === "string" && /^[0-3]$/.test(mid) ? Number(mid) : null;
  return negotiated;
}

function attachFrameTelemetry(context, index, element, track) {
  if (!("requestVideoFrameCallback" in element)) return;
  const sample = (now, metadata) => {
    if (
      !context.active || context !== current ||
      context.remoteTracks.get(index) !== track || track.readyState === "ended"
    ) return;
    const rtpTimestamp = Number.isInteger(metadata.rtpTimestamp) &&
      metadata.rtpTimestamp >= 0 && metadata.rtpTimestamp <= 0xffffffff
      ? metadata.rtpTimestamp
      : null;
    const frameEvent = context.telemetry.record("video-frame", {
      screen: index,
      callbackAtMs: now,
      mediaTime: metadata.mediaTime,
      presentedFrames: metadata.presentedFrames,
      expectedDisplayTimeMs: Number.isFinite(metadata.expectedDisplayTime)
        ? metadata.expectedDisplayTime
        : null,
      presentationTimeMs: Number.isFinite(metadata.presentationTime)
        ? metadata.presentationTime
        : null,
      receiveTimeMs: Number.isFinite(metadata.receiveTime)
        ? metadata.receiveTime
        : null,
      captureTimeMs: Number.isFinite(metadata.captureTime)
        ? metadata.captureTime
        : null,
      processingDurationSec: Number.isFinite(metadata.processingDuration)
        ? metadata.processingDuration
        : null,
      rtpTimestamp,
    });
    const sequence = (context.displayFrameSequences.get(index) || 0) + 1;
    context.displayFrameSequences.set(index, sequence);
    const correlationKey = `${index}:${rtpTimestamp}`;
    if (
      rtpTimestamp !== null &&
      sequence % 4 === 0 &&
      context.channel?.readyState === "open" &&
      context.channel.bufferedAmount <= 16384
    ) {
      setBoundedMapEntry(context.pendingFrameReports, correlationKey, frameEvent, 256);
      try {
        context.channel.send(JSON.stringify({ type: "frame-presented", screen: index, rtpTimestamp }));
      } catch {
        context.pendingFrameReports.delete(correlationKey);
      }
    }
    element.requestVideoFrameCallback(sample);
  };
  element.requestVideoFrameCallback(sample);
}

function attachRemoteTrack(context, index, track) {
  if (!Number.isInteger(index) || index < 0 || index > 3) return;
  context.remoteTracks.set(index, track);
  const descriptor = context.screens.get(index);
  const element = screenVideo(index, descriptor?.name || `화면 ${index + 1}`);
  const tracks = [track];
  if (index === 0 && context.audioTrack) tracks.push(context.audioTrack);
  element.srcObject = new MediaStream(tracks);
  element.muted = index !== 0 || context.audioMuted || !context.audioAvailable || !context.hostAudioEnabled;
  element.closest(".remote-screen-tile").hidden = false;
  element.hidden = false;
  $("empty-state").hidden = true;
  element.play().catch(() => {
    if (context.active) $("play-video").hidden = false;
  });
  attachFrameTelemetry(context, index, element, track);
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
      if (context.active && context === current) showMessage("원격 소리를 들으려면 소리 켜기를 눌러주세요.");
    });
  }
  updateAudioControl(context);
}

function screenVideo(index, name = `화면 ${index + 1}`) {
  let element = screenVideos.get(index);
  if (!element) {
    const tile = document.createElement("section");
    tile.className = "remote-screen-tile";
    tile.dataset.screen = String(index);
    const title = document.createElement("h2");
    title.className = "remote-screen-title";
    const next = document.createElement("video");
    next.dataset.screen = String(index);
    next.autoplay = true;
    next.muted = true;
    next.playsInline = true;
    next.tabIndex = 0;
    next.setAttribute("aria-label", `원격 ${name}`);
    tile.append(title, next);
    screenGrid.append(tile);
    element = next;
    screenVideos.set(index, element);
    attachScreenInputHandlers(element, index);
  }
  const tile = element.closest(".remote-screen-tile");
  if (tile) {
    const title = tile.querySelector(".remote-screen-title");
    if (title) title.textContent = name;
    element.setAttribute("aria-label", `원격 ${name}`);
  }
  return element;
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
  for (const [index, screen] of next) {
    const previous = context.screens.get(index);
    if (!previous || previous.width !== screen.width || previous.height !== screen.height) {
      context.requestedResolutions.delete(index);
      context.pendingResolutions.delete(index);
    }
  }
  context.screens = next;
  for (const [index, screen] of next) {
    const element = screenVideo(index, screen.name);
    element.closest(".remote-screen-tile").hidden = false;
    const track = context.remoteTracks.get(index);
    if (track && element.srcObject?.getVideoTracks?.()[0] !== track)
      attachRemoteTrack(context, index, track);
    if (context.channel?.readyState === "open") requestResolution(context, index);
  }
  for (const [index, element] of screenVideos) {
    if (!next.has(index)) element.closest(".remote-screen-tile").hidden = true;
  }
  if (!next.size) $("empty-state").hidden = false;
}

function fail(context, message) {
  if (context && (context !== current || !context.active)) return;
  closeSession(context);
  setState("error");
  showMessage(message, true);
}

function recover(context, message, plannedTurnRenewal = false) {
  if (
    !context?.active ||
    (!context.wasConnected && context.recoveryAttempts === 0) ||
    context.recoveryScheduled
  )
    return;
  const decision = recoveryDecision(context.recoveryAttempts);
  if (!decision.retry) {
    fail(context, message);
    return;
  }
  context.recoveryScheduled = true;
  clearTurnCredentialRenewal(context);
  setControl(false);
  setState("recovering");
  showMessage(
    plannedTurnRenewal
      ? "중계 자격 증명을 갱신하기 위해 새 연결을 준비하고 있습니다."
      : "연결이 끊겨 새 연결을 준비하고 있습니다.",
  );
  context.recoveryTimer = setTimeout(() => {
    if (!context.active) return;
    const profile = activeProfile;
    const attempts = context.recoveryAttempts + 1;
    closeSession(context);
    connectProfile(profile, attempts);
  }, decision.delayMs);
}

function clearTurnCredentialRenewal(context) {
  clearTimeout(context.turnCredentialRenewalTimer);
  context.turnCredentialRenewalTimer = null;
}

function updateTurnCredentialRenewal(context, pc, report) {
  if (
    !context.active ||
    context.pc !== pc ||
    pc.connectionState !== "connected"
  )
    return;
  if (!usesRelayCandidatePair(report)) {
    clearTurnCredentialRenewal(context);
    return;
  }
  const renewalDelay = turnCredentialRenewalDelay(context.iceServers);
  if (renewalDelay === null || context.turnCredentialRenewalTimer) return;
  context.turnCredentialRenewalTimer = setTimeout(() => {
    context.turnCredentialRenewalTimer = null;
    void pc
      .getStats()
      .then((currentReport) => {
        if (
          !context.active ||
          context.pc !== pc ||
          pc.connectionState !== "connected" ||
          !usesRelayCandidatePair(currentReport)
        )
          return;
        recover(
          context,
          "중계 자격 증명을 갱신할 수 없습니다. 연결을 다시 시도합니다.",
          true,
        );
      })
      .catch(() => {});
  }, renewalDelay);
}

function relayError(message) {
  const text = typeof message === "string" ? message : "";
  if (/auth|token|credential|room|unavailable|not found|invalid/i.test(text)) {
    return "세션을 확인할 수 없습니다. Mac에서 공유 중인지 확인하고 최신 연결 링크를 복사해주세요.";
  }
  if (/busy|occupied|viewer|already/i.test(text))
    return "이미 다른 클라이언트가 연결되어 있습니다. 기존 연결을 종료한 뒤 다시 시도해주세요.";
  return "호스트에 연결할 수 없습니다. Mac의 공유 상태와 중계 서버 연결을 확인해주세요.";
}

async function gatherICE(pc, context) {
  if (pc.iceGatheringState === "complete") return;
  await new Promise((resolve, reject) => {
    const finish = (error) => {
      clearTimeout(timer);
      pc.removeEventListener("icegatheringstatechange", changed);
      context.cancelGather = null;
      error ? reject(error) : resolve();
    };
    const changed = () => {
      if (pc.iceGatheringState === "complete") finish();
    };
    const timer = setTimeout(
      () =>
        finish(
          new Error(
            "네트워크 경로 확인 시간이 초과됐습니다. TURN 서버 설정과 방화벽을 확인해주세요.",
          ),
        ),
      15000,
    );
    context.cancelGather = () => finish(new Error("연결이 취소되었습니다."));
    pc.addEventListener("icegatheringstatechange", changed);
  });
}

async function startPeer(context, iceServers) {
  if (context.pc || !context.active) return;
  if (!Array.isArray(iceServers))
    throw new Error("중계 서버의 연결 설정이 올바르지 않습니다.");
  context.iceServers = iceServers;
  if (
    context.relayOnly &&
    !iceServers.some((server) =>
      (Array.isArray(server.urls) ? server.urls : [server.urls]).some((url) =>
        /^turns?:/.test(url),
      ),
    )
  ) {
    throw new Error(
      "이 서버에 TURN이 설정되지 않았습니다. 서버 설정을 확인하거나 TURN 중계만 사용을 해제해주세요.",
    );
  }
  setState("negotiating");
  const pc = (context.pc = new RTCPeerConnection({
    iceServers,
    iceTransportPolicy: context.relayOnly ? "relay" : "all",
    bundlePolicy: "max-bundle",
  }));
  const receivers = Array.from({ length: 4 }, () =>
    pc.addTransceiver("video", { direction: "recvonly" }),
  );
  pc.addTransceiver("audio", { direction: "recvonly" });
  const capabilities = RTCRtpReceiver.getCapabilities("video");
  const codecs = capabilities?.codecs.filter((codec) =>
    /video\/(h264|rtx)/i.test(codec.mimeType),
  );
  if (!codecs?.some((codec) => /video\/h264/i.test(codec.mimeType)))
    throw new Error(
      "이 브라우저는 H.264 WebRTC 수신을 지원하지 않습니다. 최신 Chrome 또는 Edge를 사용해주세요.",
    );
  receivers.forEach((receiver) => receiver.setCodecPreferences?.(codecs));
  pc.ontrack = (event) => {
    if (!context.active) return;
    if (event.track.kind === "audio") {
      attachAudioTrack(context, event.track);
      return;
    }
    const index = trackScreenIndex(event.track, event.transceiver?.mid);
    if (index === null) return;
    attachRemoteTrack(context, index, event.track);
  };
  pc.onconnectionstatechange = () => {
    if (!context.active) return;
    if (pc.connectionState === "connected") {
      clearTimeout(context.connectionTimer);
      clearTimeout(context.recoveryTimer);
      setState("connected");
      showMessage("");
      $("fullscreen").disabled = false;
      context.wasConnected = true;
      context.recoveryAttempts = 0;
    } else if (pc.connectionState === "failed") {
      recover(
        context,
        "직접 연결과 중계 연결에 실패했습니다. 호스트와 TURN 서버의 네트워크 설정을 확인해주세요.",
      );
    } else if (pc.connectionState === "disconnected") {
      recover(
        context,
        "네트워크 연결이 복구되지 않았습니다. 호스트와 네트워크 설정을 확인해주세요.",
      );
    }
  };
  const channel = (context.channel = pc.createDataChannel("control", {
    ordered: true,
  }));
  channel.onopen = () => {
    if (!context.active) return;
    controlToggle.disabled = !Array.from(screenVideos.values()).some((screen) =>
      !screen.closest(".remote-screen-tile")?.hidden && screen.videoWidth);
    pasteClipboard.disabled = true;
    copyClipboard.disabled = true;
    sendControl({ type: "quality", bitrate: Number($("quality").value) });
    for (const index of context.screens.keys()) requestResolution(context, index);
    context.statsTimer = setInterval(() => updateStats(context), 1000);
    updateStats(context);
  };
  channel.onclose = () => {
    if (!context.active) return;
    setControl(false);
    controlToggle.disabled = true;
    pasteClipboard.disabled = true;
    copyClipboard.disabled = true;
    if (context.wasConnected)
      recover(context, "원격 제어 채널이 종료되었습니다. 연결을 다시 시도합니다.");
    else fail(context, "원격 제어 채널이 종료되었습니다. 다시 연결해주세요.");
  };
  channel.onmessage = (event) => {
    if (
      !context.active ||
      typeof event.data !== "string" ||
      !isControlMessageWithinLimit(event.data)
    )
      return;
    try {
      const data = JSON.parse(event.data);
      if (data.type === "screens") {
        applyScreenList(context, data.screens);
      } else if (data.type === "audio-state" &&
                 typeof data.available === "boolean" && typeof data.enabled === "boolean" &&
                 (!data.enabled || data.available)) {
        context.audioAvailable = data.available;
        context.hostAudioEnabled = data.enabled;
        updateAudioControl(context);
      } else if (data.type === "pong" && context.pings.has(data.id)) {
        metric(
          "metric-rtt",
          String(Math.round(performance.now() - context.pings.get(data.id))),
          "ms",
        );
        context.pings.delete(data.id);
      } else if (
        data.type === "clipboard-text" &&
        typeof data.text === "string"
      ) {
        validateClipboardText(data.text, true);
        if (!navigator.clipboard?.writeText) {
          showMessage("브라우저가 클립보드 쓰기를 지원하지 않습니다.", true);
          return;
        }
        navigator.clipboard
          .writeText(data.text)
          .then(() => showMessage("원격 Mac의 텍스트를 클립보드로 가져왔습니다."))
          .catch(() => showMessage("브라우저가 클립보드 쓰기를 허용하지 않았습니다.", true));
      } else if (data.type === "input-ack" && Number.isSafeInteger(data.telemetryId)) {
        const sentAt = context.inputSent.get(data.telemetryId);
        if (sentAt !== undefined) {
          context.telemetry.record("input-ack", {
            telemetryId: data.telemetryId,
            valueMs: performance.now() - sentAt,
            hostReceived: true,
          });
          context.inputSent.delete(data.telemetryId);
        }
      } else if (
        data.type === "frame-presented-ack" &&
        (data.screen === undefined || (Number.isInteger(data.screen) && data.screen >= 0 && data.screen < 4)) &&
        Number.isInteger(data.rtpTimestamp) &&
        data.rtpTimestamp >= 0 &&
        data.rtpTimestamp <= 0xffffffff
      ) {
        const screen = Number.isInteger(data.screen) ? data.screen : 0;
        const correlationKey = `${screen}:${data.rtpTimestamp}`;
        const frameEvent = context.pendingFrameReports.get(correlationKey);
        if (frameEvent) {
          frameEvent.frameCorrelationMatched = data.matched === true;
          if (data.matched === true && Number.isSafeInteger(data.frameId))
            frameEvent.frameId = data.frameId;
          frameEvent.correlationAckAtMs = performance.now();
          context.pendingFrameReports.delete(correlationKey);
        }
      }
    } catch {
      /* Ignore malformed telemetry without touching the video session. */
    }
  };
  await pc.setLocalDescription(await pc.createOffer());
  await gatherICE(pc, context);
  if (!context.active || context.ws.readyState !== WebSocket.OPEN) return;
  context.ws.send(
    JSON.stringify({ type: "offer", sdp: pc.localDescription.sdp }),
  );
}

async function updateStats(context) {
  if (!context.active || !context.pc || context.collectingStats) return;
  const pc = context.pc;
  const id = ++context.pingID;
  if (context.pings.size >= 5)
    context.pings.delete(context.pings.keys().next().value);
  context.pings.set(id, performance.now());
  sendControl({ type: "ping", id });
  context.collectingStats = true;
  try {
    const stats = await pc.getStats();
    if (!context.active || context.pc !== pc) return;
    updateTurnCredentialRenewal(context, pc, stats);
    const videoReports = [];
    for (const report of stats.values()) {
      if (report.type === "candidate-pair" && report.state === "succeeded" && report.nominated) {
        context.telemetry.record("ice-candidate-pair", {
          localCandidateId: report.localCandidateId,
          remoteCandidateId: report.remoteCandidateId,
          currentRoundTripTime: report.currentRoundTripTime ?? null,
          availableOutgoingBitrate: report.availableOutgoingBitrate ?? null,
        });
      }
      if (report.type !== "inbound-rtp" || report.kind !== "video") continue;
      videoReports.push(report);
    }
    if (videoReports.length) {
      const snapshot = videoReports.reduce((total, report) => ({
        timestamp: Math.max(total.timestamp, report.timestamp || 0),
        bytesReceived: total.bytesReceived + (report.bytesReceived || 0),
        framesDecoded: total.framesDecoded + (report.framesDecoded || 0),
        packetsReceived: total.packetsReceived + (report.packetsReceived || 0),
        packetsLost: total.packetsLost + (report.packetsLost || 0),
      }), { timestamp: 0, bytesReceived: 0, framesDecoded: 0, packetsReceived: 0, packetsLost: 0 });
      const metrics = calculateMetrics(snapshot, context.previousStats);
      context.previousStats = snapshot;
      for (const report of videoReports) {
        context.telemetry.record("inbound-rtp", {
          screen: trackScreenIndex(
            { id: report.trackIdentifier || "" },
            typeof report.mid === "string" ? report.mid : null,
          ),
          timestamp: report.timestamp,
          bytesReceived: report.bytesReceived || 0,
          framesDecoded: report.framesDecoded || 0,
          packetsReceived: report.packetsReceived || 0,
          packetsLost: report.packetsLost || 0,
          jitter: report.jitter ?? null,
          framesDropped: report.framesDropped ?? null,
        });
      }
      if (metrics) {
        metric("metric-fps", metrics.fps.toFixed(0), "fps");
        metric("metric-bitrate", metrics.mbps.toFixed(2), "Mbps");
        metric("metric-loss", metrics.loss.toFixed(1), "%");
      }
    }
  } catch {
    /* A closed connection can reject its final pending stats read. */
  } finally {
    context.collectingStats = false;
  }
}

function sendControl(data) {
  const channel = current?.channel;
  if (!channel || channel.readyState !== "open") return false;
  if (channel.bufferedAmount > 262144) {
    fail(
      current,
      "입력 전송이 지연되어 연결을 종료했습니다. 네트워크 상태를 확인하고 다시 연결해주세요.",
    );
    return false;
  }
  if (
    data.type === "pointer" &&
    data.action === "move" &&
    channel.bufferedAmount > 16384
  )
    return false;
  let message = data;
  try {
    if (["pointer", "key", "wheel"].includes(data.type)) {
      const telemetryId = ++current.telemetryID;
      message = { ...data, telemetryId };
      setBoundedMapEntry(
        current.inputSent,
        telemetryId,
        performance.now(),
        MAX_PENDING_INPUT_ACKS,
      );
      current.telemetry.record("input-sent", { telemetryId, inputType: data.type });
    }
    channel.send(JSON.stringify(message));
    return true;
  } catch {
    if (message.telemetryId) current.inputSent.delete(message.telemetryId);
    return false;
  }
}

function requestResolution(context, index) {
  if (!context?.active || context !== current) return;
  const element = screenVideos.get(index);
  if (!element || element.closest(".remote-screen-tile")?.hidden) return;
  const rect = element.closest(".remote-screen-tile").getBoundingClientRect();
  const requested = resolutionRequest(
    rect.width,
    rect.height,
    window.devicePixelRatio || 1,
  );
  if (!requested) return;
  const sameSize = (value) =>
    value?.width === requested.width && value?.height === requested.height;
  if (
    sameSize(context.pendingResolutions.get(index)) ||
    sameSize(context.requestedResolutions.get(index))
  ) return;
  context.pendingResolutions.set(index, requested);
  clearTimeout(context.resolutionTimers.get(index));
  context.resolutionTimers.set(index, setTimeout(() => {
    context.resolutionTimers.delete(index);
    const next = context.pendingResolutions.get(index);
    context.pendingResolutions.delete(index);
    if (!next || !context.active || context !== current) return;
    if (sendControl({
      type: "resize", screen: index, width: next.width, height: next.height,
    }))
      context.requestedResolutions.set(index, next);
  }, 250));
}

if (typeof ResizeObserver !== "undefined") {
  const stageResolutionObserver = new ResizeObserver(() => {
    for (const [index, screen] of screenVideos)
      if (!screen.closest(".remote-screen-tile")?.hidden) requestResolution(current, index);
  });
  stageResolutionObserver.observe(screenGrid);
}
window.addEventListener("resize", () => {
  for (const [index, screen] of screenVideos)
    if (!screen.closest(".remote-screen-tile")?.hidden) requestResolution(current, index);
});

function isClipboardCopyShortcut(event) {
  return (
    (event.code === "KeyC" || event.code === "KeyX") &&
    (event.metaKey || event.ctrlKey)
  );
}

function requestClipboardAfterCopy(context) {
  setTimeout(() => {
    if (current !== context || !context.active || !controlling) return;
    sendControl({ type: "clipboard-get" });
  }, 120);
}

function connectProfile(profile, recoveryAttempts = 0) {
  if (current?.active) return;
  const credentials = { room: profile.room, token: profile.token };
  if (!window.isSecureContext || typeof RTCPeerConnection === "undefined") {
    showMessage(
      "원격 연결에는 HTTPS와 WebRTC를 지원하는 브라우저가 필요합니다. HTTPS 주소에서 최신 Chrome 또는 Edge로 접속해주세요.",
      true,
    );
    return;
  }
  closeSession();
  activeProfile = profile;
  selectedID = profile.id;
  $("session-name").textContent = profile.name;
  $("pc-library").hidden = true;
  $("session-view").hidden = false;
  $("session-options").open = false;
  const context = (current = {
    serial: ++serial,
    active: true,
    recoveryAttempts,
    recoveryScheduled: false,
    turnCredentialRenewalTimer: null,
    wasConnected: false,
    pings: new Map(),
    pingID: 0,
    telemetryID: 0,
    inputSent: new Map(),
    pendingFrameReports: new Map(),
    displayFrameSequences: new Map(),
    remoteTracks: new Map(),
    audioTrack: null,
    audioAvailable: false,
    hostAudioEnabled: false,
    audioMuted: true,
    screens: new Map(),
    resolutionTimers: new Map(),
    pendingResolutions: new Map(),
    requestedResolutions: new Map(),
    telemetry: createTelemetry(),
    relayOnly: profile.relayOnly,
  });
  window.__aerodeskDiagnostics = () => context.telemetry.snapshot();
  setState("connecting");
  showMessage("");
  context.connectionTimer = setTimeout(
    () =>
      fail(
        context,
        "연결 시간이 초과됐습니다. Mac의 공유 상태와 중계 서버 설정을 확인해주세요.",
      ),
    45000,
  );
  try {
    const socketURL = new URL("/ws", location.href);
    socketURL.protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = (context.ws = new WebSocket(socketURL));
    ws.onopen = () => {
      if (context.active)
        ws.send(
          JSON.stringify({ type: "hello", role: "viewer", ...credentials }),
        );
    };
    ws.onmessage = async (event) => {
      if (!context.active) return;
      try {
        if (typeof event.data !== "string" || event.data.length > 262144)
          throw new Error("중계 서버가 올바르지 않은 응답을 보냈습니다.");
        const data = JSON.parse(event.data);
        if (data.type === "ready")
          await startPeer(context, data.iceServers || []);
        else if (
          data.type === "answer" &&
          context.pc &&
          typeof data.sdp === "string"
        )
          await context.pc.setRemoteDescription({
            type: "answer",
            sdp: data.sdp,
          });
        else if (data.type === "error") {
          const message = relayError(data.message);
          if (shouldRetryRelayError(data.message, context.recoveryAttempts))
            recover(context, message);
          else fail(context, message);
        }
        else if (data.type === "peer-left")
          fail(
            context,
            "Mac에서 공유가 종료되었거나 호스트 연결이 끊어졌습니다.",
          );
      } catch (error) {
        fail(
          context,
          error instanceof SyntaxError
            ? "중계 서버가 올바르지 않은 응답을 보냈습니다."
            : error.message,
        );
      }
    };
    ws.onerror = () => {
      const message =
        "중계 서버에 연결할 수 없습니다. 서버 주소, HTTPS 인증서, 인터넷 연결을 확인해주세요.";
      if (context.wasConnected || context.recoveryAttempts > 0)
        recover(context, message);
      else fail(context, message);
    };
    ws.onclose = () => {
      if (!context.active) return;
      if (context.wasConnected || context.recoveryAttempts > 0)
        recover(context, "세션 연결이 종료되었습니다. 연결을 다시 시도합니다.");
      else fail(context, "세션 연결이 종료되었습니다. Mac의 공유 상태를 확인하고 다시 연결해주세요.");
    };
  } catch {
    fail(
      context,
      "브라우저에서 연결을 시작하지 못했습니다. 최신 Chrome 또는 Edge에서 다시 시도해주세요.",
    );
  }
}

$("disconnect").addEventListener("click", showLibrary);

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
      showMessage("브라우저에서 원격 소리를 재생할 수 없습니다.", true);
    }
  }
});

controlToggle.addEventListener("change", () =>
  setControl(controlToggle.checked),
);
$("quality").addEventListener("change", () =>
  sendControl({ type: "quality", bitrate: Number($("quality").value) }),
);
pasteClipboard.addEventListener("click", async () => {
  try {
    const text = validateClipboardText(await navigator.clipboard.readText());
    if (sendControl({ type: "clipboard-set", text }))
      showMessage("텍스트를 원격 Mac 클립보드에 보냈습니다.");
  } catch (error) {
    showMessage(error.message || "브라우저가 클립보드 읽기를 허용하지 않았습니다.", true);
  }
});
copyClipboard.addEventListener("click", () => {
  if (sendControl({ type: "clipboard-get" }))
    showMessage("원격 Mac 클립보드를 요청했습니다.");
});
$("fullscreen").addEventListener("click", async () => {
  try {
    await $("session-view").requestFullscreen();
  } catch {
    showMessage("이 브라우저에서는 전체 화면을 열 수 없습니다.", true);
  }
});
$("play-video").addEventListener("click", async () => {
  try {
    await Promise.all(Array.from(screenVideos.values())
      .filter((screen) => !screen.closest(".remote-screen-tile")?.hidden)
      .map((screen) => screen.play()));
    $("play-video").hidden = true;
  } catch {
    showMessage(
      "원격 화면을 재생할 수 없습니다. H.264 수신을 지원하는 브라우저인지 확인해주세요.",
      true,
    );
  }
});
function pointerPosition(event, target, clamp = false) {
  return mapPointer(
    event.clientX,
    event.clientY,
    target.getBoundingClientRect(),
    target.videoWidth,
    target.videoHeight,
    clamp,
  );
}

function flushMove() {
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (pendingMove && controlling) sendControl(pendingMove);
  pendingMove = null;
}

function attachScreenInputHandlers(target, screen) {
  target.addEventListener("loadeddata", () => {
    if (current?.active)
      controlToggle.disabled = current.channel?.readyState !== "open" ||
        !Array.from(screenVideos.values()).some((element) =>
          !element.closest(".remote-screen-tile")?.hidden && element.videoWidth > 0);
  });
  target.addEventListener("pointermove", (event) => {
    if (!controlling || event.pointerType === "touch" ||
        (pressedButtons.size > 0 && activePointerScreen !== screen)) return;
    const position = pointerPosition(event, target, pressedButtons.size > 0);
    if (!position) return;
    pendingMove = {
      type: "pointer",
      action: "move",
      screen,
      ...position,
      button: pressedButtons.values().next().value ?? 0,
    };
    if (!moveFrame) moveFrame = requestAnimationFrame(flushMove);
  });
  target.addEventListener("pointerdown", (event) => {
    if (!controlling || ![0, 1, 2].includes(event.button) || event.pointerType === "touch" ||
        (pressedButtons.size > 0 && activePointerScreen !== screen)) return;
    const position = pointerPosition(event, target);
    if (!position) return;
    event.preventDefault();
    target.focus({ preventScroll: true });
    target.setPointerCapture(event.pointerId);
    flushMove();
    activePointerScreen = screen;
    pressedButtons.add(event.button);
    sendControl({ type: "pointer", action: "down", screen, ...position, button: event.button });
  });
  target.addEventListener("pointerup", (event) => {
    if (!controlling || activePointerScreen !== screen || !pressedButtons.has(event.button)) return;
    event.preventDefault();
    flushMove();
    const position = pointerPosition(event, target, true);
    if (position)
      sendControl({ type: "pointer", action: "up", screen, ...position, button: event.button });
    else sendControl({ type: "release" });
    pressedButtons.delete(event.button);
    if (!pressedButtons.size) activePointerScreen = null;
    if (!pressedButtons.size && target.hasPointerCapture(event.pointerId))
      target.releasePointerCapture(event.pointerId);
  });
  target.addEventListener("pointercancel", releaseInput);
  target.addEventListener("lostpointercapture", () => {
    if (pressedButtons.size) releaseInput();
  });
  target.addEventListener("contextmenu", (event) => {
    if (controlling) event.preventDefault();
  });
  target.addEventListener("wheel", (event) => {
    if (!controlling || !pointerPosition(event, target)) return;
    event.preventDefault();
    sendControl({ type: "wheel", screen, ...normalizeWheel(event, target.clientHeight) });
  }, { passive: false });
  target.addEventListener("keydown", (event) => {
    if (!controlling || event.code === "Escape") return;
    // IME composition and browser-reserved shortcuts cannot reliably be remoted.
    if (event.isComposing || !isSupportedKeyCode(event.code)) return;
    event.preventDefault();
    if (isClipboardCopyShortcut(event)) pendingClipboardCopy = true;
    pressedKeys.add(event.code);
    sendControl({ type: "key", action: "down", code: event.code });
  });
  target.addEventListener("blur", releaseInput);
}

attachScreenInputHandlers(video, 0);
window.addEventListener(
  "keyup",
  (event) => {
    const message = keyReleaseEvent(pressedKeys, event.code);
    if (!message) return;
    event.preventDefault();
    if (message.type === "release") releaseInput();
    else sendControl(message);
    if (
      message.type === "key" &&
      (event.code === "KeyC" || event.code === "KeyX") &&
      pendingClipboardCopy
    ) {
      pendingClipboardCopy = false;
      const context = current;
      if (context) requestClipboardAfterCopy(context);
    }
  },
  true,
);
window.addEventListener(
  "keydown",
  (event) => {
    if (event.code === "Escape" && controlling) {
      setControl(false);
      event.preventDefault();
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    }
  },
  true,
);
window.addEventListener("blur", () => setControl(false));
document.addEventListener("visibilitychange", () => {
  if (document.hidden) setControl(false);
});
window.addEventListener("pagehide", showLibrary);

setState("idle");
if (location.hash) {
  const link = location.href;
  // Credentials stay in this tab's memory; neither browser storage nor history.
  history.replaceState(null, "", location.pathname + location.search);
  try {
    const credentials = parseSessionLink(link, location.origin);
    const profile = {
      id: `pc-${++profileSerial}`,
      name: "My Mac",
      ...credentials,
      relayOnly: false,
    };
    profiles.push(profile);
    selectedID = profile.id;
  } catch (error) {
    showMessage(error.message, true);
  }
}
renderProfiles();
