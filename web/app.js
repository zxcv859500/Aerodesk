import { calculateMetrics, isSupportedKeyCode, keyReleaseEvent, mapPointer, normalizeWheel, parseSessionLink, validateSession } from './input.js';

const $ = id => document.getElementById(id);
const video = $('remote-video');
const stage = $('remote-stage');
const controlToggle = $('control-toggle');
let current = null;
let serial = 0;
let controlling = false;
const pressedKeys = new Set();
const pressedButtons = new Set();
let pendingMove = null;
let moveFrame = 0;

const stateText = {
  idle: ['연결 준비', '연결 대기 중'],
  connecting: ['연결 중', '호스트 확인 중'],
  negotiating: ['연결 중', '보안 연결 설정 중'],
  connected: ['연결됨', '연결됨'],
  recovering: ['연결 복구 중', '네트워크 연결 확인 중'],
  error: ['연결 확인 필요', '연결되지 않음'],
};

function showMessage(text, error = false) {
  $('message').hidden = !text;
  $('message').textContent = text || '';
  $('message').classList.toggle('error', error);
}

function setState(state) {
  document.body.dataset.state = state;
  const [header, label] = stateText[state];
  $('header-status').textContent = header;
  $('connection-status').textContent = label;
  const active = state === 'connected';
  const busy = ['connecting', 'negotiating', 'recovering'].includes(state);
  for (const id of ['header-dot', 'stage-dot']) {
    $(id).className = `status-dot${active ? ' active' : busy ? ' pending' : state === 'error' ? ' error' : ''}`;
  }
  $('connect').disabled = active || busy;
  $('disconnect').hidden = !active && !busy;
  $('connect-label').textContent = active ? 'Mac에 연결됨' : busy ? '연결하는 중…' : state === 'error' ? '다시 연결하기' : 'Mac에 연결하기';
  for (const id of ['session-link', 'room', 'token', 'relay-only']) $(id).disabled = active || busy;
  $('stage-eyebrow').textContent = busy ? 'ESTABLISHING CONNECTION' : 'READY WHEN YOU ARE';
  $('stage-title').textContent = busy ? 'Mac과 안전하게 연결하고 있어요' : '내 Mac과 연결할 준비가 됐어요';
  $('stage-description').replaceChildren();
  $('stage-description').append(document.createTextNode(busy ? '네트워크 경로를 찾고 있습니다.' : 'Mac에서 공유를 시작하고 연결 링크를 붙여넣으세요.'));
  $('stage-description').append(document.createElement('br'));
  $('stage-description').append(document.createTextNode(busy ? '처음 연결할 때는 잠시 시간이 걸릴 수 있습니다.' : '연결되면 이곳에 원격 화면이 나타납니다.'));
}

function metric(id, value, unit) {
  const small = document.createElement('small');
  small.textContent = unit;
  $(id).replaceChildren(document.createTextNode(value), small);
}

function resetMetrics() {
  metric('metric-rtt', '—', 'ms');
  metric('metric-fps', '—', 'fps');
  metric('metric-bitrate', '—', 'Mbps');
  metric('metric-loss', '—', '%');
}

function setControl(enabled) {
  enabled = Boolean(enabled && current?.channel?.readyState === 'open' && video.videoWidth);
  if (!enabled) releaseInput();
  controlling = enabled;
  controlToggle.checked = enabled;
  video.classList.toggle('controlling', enabled);
  $('control-badge').hidden = !enabled;
  $('view-mode').textContent = enabled ? '원격 제어' : '보기 전용';
  if (enabled) video.focus({ preventScroll: true });
}

function releaseInput() {
  pendingMove = null;
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (controlling || pressedKeys.size || pressedButtons.size) sendControl({ type: 'release' });
  pressedKeys.clear();
  pressedButtons.clear();
}

function closeSession(context = current) {
  if (!context || !context.active) return;
  context.active = false;
  if (context === current) setControl(false);
  clearTimeout(context.connectionTimer);
  clearTimeout(context.recoveryTimer);
  clearInterval(context.statsTimer);
  context.cancelGather?.();
  context.channel?.close();
  context.pc?.close();
  context.ws?.close(1000, 'Session ended');
  if (context === current) {
    current = null;
    controlToggle.disabled = true;
    $('fullscreen').disabled = true;
    $('play-video').hidden = true;
    video.pause();
    video.srcObject = null;
    video.hidden = true;
    $('empty-state').hidden = false;
    resetMetrics();
  }
}

function fail(context, message) {
  if (context && (context !== current || !context.active)) return;
  closeSession(context);
  setState('error');
  showMessage(message, true);
}

function relayError(message) {
  const text = typeof message === 'string' ? message : '';
  if (/auth|token|credential|room|unavailable|not found|invalid/i.test(text)) {
    return '세션을 확인할 수 없습니다. Mac에서 공유 중인지 확인하고 최신 연결 링크를 복사해주세요.';
  }
  if (/busy|occupied|viewer|already/i.test(text)) return '이미 다른 클라이언트가 연결되어 있습니다. 기존 연결을 종료한 뒤 다시 시도해주세요.';
  return '호스트에 연결할 수 없습니다. Mac의 공유 상태와 중계 서버 연결을 확인해주세요.';
}

async function gatherICE(pc, context) {
  if (pc.iceGatheringState === 'complete') return;
  await new Promise((resolve, reject) => {
    const finish = error => {
      clearTimeout(timer);
      pc.removeEventListener('icegatheringstatechange', changed);
      context.cancelGather = null;
      error ? reject(error) : resolve();
    };
    const changed = () => { if (pc.iceGatheringState === 'complete') finish(); };
    const timer = setTimeout(() => finish(new Error('네트워크 경로 확인 시간이 초과됐습니다. TURN 서버 설정과 방화벽을 확인해주세요.')), 15000);
    context.cancelGather = () => finish(new Error('연결이 취소되었습니다.'));
    pc.addEventListener('icegatheringstatechange', changed);
  });
}

async function startPeer(context, iceServers) {
  if (context.pc || !context.active) return;
  if (!Array.isArray(iceServers)) throw new Error('중계 서버의 연결 설정이 올바르지 않습니다.');
  if (context.relayOnly && !iceServers.some(server => (Array.isArray(server.urls) ? server.urls : [server.urls]).some(url => /^turns?:/.test(url)))) {
    throw new Error('이 서버에 TURN이 설정되지 않았습니다. 서버 설정을 확인하거나 TURN 중계만 사용을 해제해주세요.');
  }
  setState('negotiating');
  const pc = context.pc = new RTCPeerConnection({ iceServers, iceTransportPolicy: context.relayOnly ? 'relay' : 'all', bundlePolicy: 'max-bundle' });
  const receiver = pc.addTransceiver('video', { direction: 'recvonly' });
  const capabilities = RTCRtpReceiver.getCapabilities('video');
  const codecs = capabilities?.codecs.filter(codec => /video\/(h264|rtx)/i.test(codec.mimeType));
  if (!codecs?.some(codec => /video\/h264/i.test(codec.mimeType))) throw new Error('이 브라우저는 H.264 WebRTC 수신을 지원하지 않습니다. 최신 Chrome 또는 Edge를 사용해주세요.');
  if (receiver.setCodecPreferences) receiver.setCodecPreferences(codecs);
  pc.ontrack = event => {
    if (!context.active) return;
    video.srcObject = event.streams[0] || new MediaStream([event.track]);
    video.hidden = false;
    $('empty-state').hidden = true;
    video.play().catch(() => { if (context.active) $('play-video').hidden = false; });
  };
  pc.onconnectionstatechange = () => {
    if (!context.active) return;
    if (pc.connectionState === 'connected') {
      clearTimeout(context.connectionTimer);
      clearTimeout(context.recoveryTimer);
      setState('connected');
      showMessage('연결되었습니다. 원격 조작은 키보드·마우스 제어를 켜면 시작됩니다.');
      $('fullscreen').disabled = false;
    } else if (pc.connectionState === 'failed') {
      fail(context, '직접 연결과 중계 연결에 실패했습니다. 호스트와 TURN 서버의 네트워크 설정을 확인해주세요.');
    } else if (pc.connectionState === 'disconnected') {
      setControl(false);
      setState('recovering');
      clearTimeout(context.recoveryTimer);
      context.recoveryTimer = setTimeout(() => fail(context, '네트워크 연결이 끊어졌습니다. 연결 상태를 확인하고 다시 연결해주세요.'), 10000);
    }
  };
  const channel = context.channel = pc.createDataChannel('control', { ordered: true });
  channel.onopen = () => {
    if (!context.active) return;
    controlToggle.disabled = !video.videoWidth;
    sendControl({ type: 'quality', bitrate: Number($('quality').value) });
    context.statsTimer = setInterval(() => updateStats(context), 1000);
    updateStats(context);
  };
  channel.onclose = () => {
    if (!context.active) return;
    setControl(false);
    controlToggle.disabled = true;
    fail(context, '원격 제어 채널이 종료되었습니다. 다시 연결해주세요.');
  };
  channel.onmessage = event => {
    if (!context.active || typeof event.data !== 'string' || event.data.length > 4096) return;
    try {
      const data = JSON.parse(event.data);
      if (data.type === 'pong' && context.pings.has(data.id)) {
        metric('metric-rtt', String(Math.round(performance.now() - context.pings.get(data.id))), 'ms');
        context.pings.delete(data.id);
      }
    } catch { /* Ignore malformed telemetry without touching the video session. */ }
  };
  await pc.setLocalDescription(await pc.createOffer());
  await gatherICE(pc, context);
  if (!context.active || context.ws.readyState !== WebSocket.OPEN) return;
  context.ws.send(JSON.stringify({ type: 'offer', sdp: pc.localDescription.sdp }));
}

async function updateStats(context) {
  if (!context.active || !context.pc || context.collectingStats) return;
  const id = ++context.pingID;
  if (context.pings.size >= 5) context.pings.delete(context.pings.keys().next().value);
  context.pings.set(id, performance.now());
  sendControl({ type: 'ping', id });
  context.collectingStats = true;
  try {
    const stats = await context.pc.getStats();
    if (!context.active) return;
    for (const report of stats.values()) {
      if (report.type !== 'inbound-rtp' || report.kind !== 'video') continue;
      const snapshot = {
        timestamp: report.timestamp,
        bytesReceived: report.bytesReceived || 0,
        framesDecoded: report.framesDecoded || 0,
        packetsReceived: report.packetsReceived || 0,
        packetsLost: report.packetsLost || 0,
      };
      const metrics = calculateMetrics(snapshot, context.previousStats);
      context.previousStats = snapshot;
      if (metrics) {
        metric('metric-fps', metrics.fps.toFixed(0), 'fps');
        metric('metric-bitrate', metrics.mbps.toFixed(2), 'Mbps');
        metric('metric-loss', metrics.loss.toFixed(1), '%');
      }
    }
  } catch { /* A closed connection can reject its final pending stats read. */ }
  finally { context.collectingStats = false; }
}

function sendControl(data) {
  const channel = current?.channel;
  if (!channel || channel.readyState !== 'open') return false;
  if (channel.bufferedAmount > 262144) {
    fail(current, '입력 전송이 지연되어 연결을 종료했습니다. 네트워크 상태를 확인하고 다시 연결해주세요.');
    return false;
  }
  if (data.type === 'pointer' && data.action === 'move' && channel.bufferedAmount > 16384) return false;
  try { channel.send(JSON.stringify(data)); return true; }
  catch { return false; }
}

$('connect-form').addEventListener('submit', event => {
  event.preventDefault();
  if ($('connect').disabled) return;
  let credentials;
  try {
    credentials = $('session-link').value.trim() ? parseSessionLink($('session-link').value.trim(), location.origin) : validateSession($('room').value, $('token').value);
  } catch (error) { showMessage(error.message, true); return; }
  if (!window.isSecureContext || typeof RTCPeerConnection === 'undefined') {
    showMessage('원격 연결에는 HTTPS와 WebRTC를 지원하는 브라우저가 필요합니다. HTTPS 주소에서 최신 Chrome 또는 Edge로 접속해주세요.', true);
    return;
  }
  closeSession();
  $('room').value = credentials.room;
  $('token').value = credentials.token;
  $('session-link').value = '';
  const context = current = { serial: ++serial, active: true, pings: new Map(), pingID: 0, relayOnly: $('relay-only').checked };
  setState('connecting');
  showMessage('호스트를 확인하고 있습니다.');
  context.connectionTimer = setTimeout(() => fail(context, '연결 시간이 초과됐습니다. Mac의 공유 상태와 중계 서버 설정을 확인해주세요.'), 45000);
  try {
    const socketURL = new URL('/ws', location.href);
    socketURL.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = context.ws = new WebSocket(socketURL);
    ws.onopen = () => { if (context.active) ws.send(JSON.stringify({ type: 'hello', role: 'viewer', ...credentials })); };
    ws.onmessage = async event => {
      if (!context.active) return;
      try {
        if (typeof event.data !== 'string' || event.data.length > 262144) throw new Error('중계 서버가 올바르지 않은 응답을 보냈습니다.');
        const data = JSON.parse(event.data);
        if (data.type === 'ready') await startPeer(context, data.iceServers || []);
        else if (data.type === 'answer' && context.pc && typeof data.sdp === 'string') await context.pc.setRemoteDescription({ type: 'answer', sdp: data.sdp });
        else if (data.type === 'error') fail(context, relayError(data.message));
        else if (data.type === 'peer-left') fail(context, 'Mac에서 공유가 종료되었거나 호스트 연결이 끊어졌습니다.');
      } catch (error) { fail(context, error instanceof SyntaxError ? '중계 서버가 올바르지 않은 응답을 보냈습니다.' : error.message); }
    };
    ws.onerror = () => fail(context, '중계 서버에 연결할 수 없습니다. 서버 주소, HTTPS 인증서, 인터넷 연결을 확인해주세요.');
    ws.onclose = () => { if (context.active) fail(context, '세션 연결이 종료되었습니다. Mac의 공유 상태를 확인하고 다시 연결해주세요.'); };
  } catch { fail(context, '브라우저에서 연결을 시작하지 못했습니다. 최신 Chrome 또는 Edge에서 다시 시도해주세요.'); }
});

$('disconnect').addEventListener('click', () => {
  closeSession();
  setState('idle');
  showMessage('연결을 종료했습니다. 다시 연결하려면 Mac에 연결하기를 누르세요.');
});

controlToggle.addEventListener('change', () => setControl(controlToggle.checked));
$('quality').addEventListener('change', () => sendControl({ type: 'quality', bitrate: Number($('quality').value) }));
$('fullscreen').addEventListener('click', async () => {
  try { await stage.requestFullscreen(); } catch { showMessage('이 브라우저에서는 전체 화면을 열 수 없습니다.', true); }
});
$('play-video').addEventListener('click', async () => {
  try { await video.play(); $('play-video').hidden = true; } catch { showMessage('원격 화면을 재생할 수 없습니다. H.264 수신을 지원하는 브라우저인지 확인해주세요.', true); }
});
video.addEventListener('loadeddata', () => {
  if (current?.active) controlToggle.disabled = current.channel?.readyState !== 'open';
});

function pointerPosition(event, clamp = false) {
  return mapPointer(event.clientX, event.clientY, video.getBoundingClientRect(), video.videoWidth, video.videoHeight, clamp);
}

function flushMove() {
  if (moveFrame) cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  if (pendingMove && controlling) sendControl(pendingMove);
  pendingMove = null;
}

video.addEventListener('pointermove', event => {
  if (!controlling || event.pointerType === 'touch') return;
  const position = pointerPosition(event, pressedButtons.size > 0);
  if (!position) return;
  pendingMove = { type: 'pointer', action: 'move', ...position, button: pressedButtons.values().next().value ?? 0 };
  if (!moveFrame) moveFrame = requestAnimationFrame(flushMove);
});
video.addEventListener('pointerdown', event => {
  if (!controlling || ![0, 1, 2].includes(event.button) || event.pointerType === 'touch') return;
  const position = pointerPosition(event);
  if (!position) return;
  event.preventDefault();
  video.focus({ preventScroll: true });
  video.setPointerCapture(event.pointerId);
  flushMove();
  pressedButtons.add(event.button);
  sendControl({ type: 'pointer', action: 'down', ...position, button: event.button });
});
video.addEventListener('pointerup', event => {
  if (!controlling || !pressedButtons.has(event.button)) return;
  event.preventDefault();
  flushMove();
  const position = pointerPosition(event, true);
  if (position) sendControl({ type: 'pointer', action: 'up', ...position, button: event.button });
  else sendControl({ type: 'release' });
  pressedButtons.delete(event.button);
  if (!pressedButtons.size && video.hasPointerCapture(event.pointerId)) video.releasePointerCapture(event.pointerId);
});
video.addEventListener('pointercancel', releaseInput);
video.addEventListener('lostpointercapture', () => { if (pressedButtons.size) releaseInput(); });
video.addEventListener('contextmenu', event => { if (controlling) event.preventDefault(); });
video.addEventListener('wheel', event => {
  if (!controlling || !pointerPosition(event)) return;
  event.preventDefault();
  sendControl({ type: 'wheel', ...normalizeWheel(event, video.clientHeight) });
}, { passive: false });
video.addEventListener('keydown', event => {
  if (!controlling || event.code === 'Escape') return;
  // IME composition and browser-reserved shortcuts cannot reliably be remoted.
  if (event.isComposing || !isSupportedKeyCode(event.code)) return;
  event.preventDefault();
  pressedKeys.add(event.code);
  sendControl({ type: 'key', action: 'down', code: event.code });
});
window.addEventListener('keyup', event => {
  const message = keyReleaseEvent(pressedKeys, event.code);
  if (!message) return;
  event.preventDefault();
  if (message.type === 'release') releaseInput();
  else sendControl(message);
}, true);
window.addEventListener('keydown', event => {
  if (event.code === 'Escape' && controlling) {
    setControl(false);
    event.preventDefault();
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  }
}, true);
video.addEventListener('blur', releaseInput);
window.addEventListener('blur', () => setControl(false));
document.addEventListener('visibilitychange', () => { if (document.hidden) setControl(false); });
window.addEventListener('pagehide', () => { closeSession(); setState('idle'); });

setState('idle');
if (location.hash) {
  const link = location.href;
  // The bearer token never belongs in referrers, browser history, or server logs.
  history.replaceState(null, '', location.pathname + location.search);
  try {
    const session = parseSessionLink(link, location.origin);
    $('room').value = session.room;
    $('token').value = session.token;
    showMessage('연결 링크를 불러왔습니다. Mac에 연결하기를 눌러 시작하세요.');
  } catch (error) { showMessage(error.message, true); }
}
