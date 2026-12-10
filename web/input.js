export const ROOM_RE = /^[a-f0-9]{32}$/;
export const TOKEN_RE = /^[a-f0-9]{64}$/;
export const MAX_CLIPBOARD_BYTES = 8 * 1024;
export const MAX_CONTROL_MESSAGE_BYTES = 64 * 1024;

export function isControlMessageWithinLimit(value) {
  return typeof value === 'string' && new TextEncoder().encode(value).length <= MAX_CONTROL_MESSAGE_BYTES;
}

export function validateClipboardText(value, allowEmpty = false) {
  if (typeof value !== "string") throw new Error("클립보드 텍스트가 아닙니다.");
  const bytes = new TextEncoder().encode(value).length;
  if ((!allowEmpty && value.length === 0) || bytes > MAX_CLIPBOARD_BYTES)
    throw new Error("클립보드 텍스트가 비어 있거나 너무 깁니다.");
  return value;
}

// The intersection of the Go protocol whitelist and InputController's macOS
// physical key map. Do not forward OS/media keys: unknown events reject a peer.
const SUPPORTED_KEY_RE = /^(Key[A-Z]|Digit[0-9]|F([1-9]|1[0-9]|20)|Numpad[0-9]|Arrow(Up|Down|Left|Right)|(Shift|Control|Alt|Meta)(Left|Right)|Enter|Escape|Backspace|Tab|Space|Minus|Equal|BracketLeft|BracketRight|Backslash|Semicolon|Quote|Backquote|Comma|Period|Slash|Delete|Insert|Home|End|PageUp|PageDown|Numpad(Add|Subtract|Multiply|Divide|Decimal|Enter|Equal)|IntlBackslash|IntlYen|IntlRo)$/;

export function isSupportedKeyCode(code) {
  return typeof code === 'string' && SUPPORTED_KEY_RE.test(code);
}

// Chrome on macOS can omit a normal key's keyup while Command is held. Releasing
// either Command key therefore releases the entire remote chord and local set.
export function keyReleaseEvent(pressedKeys, code) {
  if ((code === 'MetaLeft' || code === 'MetaRight') && pressedKeys.size) {
    pressedKeys.clear();
    return { type: 'release' };
  }
  if (!pressedKeys.delete(code)) return null;
  return { type: 'key', action: 'up', code };
}

export function parseSessionLink(value, origin) {
  const link = new URL(value, origin);
  if (link.origin !== origin) throw new Error('링크의 서버 주소가 현재 서버와 다릅니다. 공유받은 링크를 직접 열어주세요.');
  const params = new URLSearchParams(link.hash.slice(1));
  return validateSession(params.get('room') || '', params.get('token') || '');
}

export function validateSession(room, token) {
  room = room.trim();
  token = token.trim();
  if (!ROOM_RE.test(room) || !TOKEN_RE.test(token)) {
    throw new Error('올바른 세션 ID와 접속 키가 필요합니다. Mac에서 복사한 연결 링크를 확인해주세요.');
  }
  return { room, token };
}

// object-fit: contain leaves letterboxes. Only the rendered image is interactive.
// While dragging, clamp to the edge so a mouse-up outside the image is delivered.
export function mapPointer(clientX, clientY, rect, videoWidth, videoHeight, clamp = false) {
  if (!(videoWidth > 0 && videoHeight > 0 && rect.width > 0 && rect.height > 0)) return null;
  const scale = Math.min(rect.width / videoWidth, rect.height / videoHeight);
  const width = videoWidth * scale;
  const height = videoHeight * scale;
  const left = rect.left + (rect.width - width) / 2;
  const top = rect.top + (rect.height - height) / 2;
  const x = (clientX - left) / width;
  const y = (clientY - top) / height;
  if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
  if (!clamp && (x < 0 || x > 1 || y < 0 || y > 1)) return null;
  return { x: Math.max(0, Math.min(1, x)), y: Math.max(0, Math.min(1, y)) };
}

export function normalizeWheel(event, pageHeight = 800) {
  const factor = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? pageHeight : 1;
  const bound = value => Number.isFinite(value) ? Math.max(-1000, Math.min(1000, value * factor)) : 0;
  return { dx: bound(event.deltaX), dy: bound(event.deltaY) };
}

export function calculateMetrics(current, previous) {
  if (!previous) return null;
  const seconds = (current.timestamp - previous.timestamp) / 1000;
  if (!(seconds > 0)) return null;
  const bytes = current.bytesReceived - previous.bytesReceived;
  const frames = current.framesDecoded - previous.framesDecoded;
  const received = current.packetsReceived - previous.packetsReceived;
  const lost = Math.max(0, current.packetsLost - previous.packetsLost);
  if (bytes < 0 || frames < 0 || received < 0) return null;
  return {
    mbps: bytes * 8 / seconds / 1_000_000,
    fps: frames / seconds,
    loss: received + lost > 0 ? lost / (received + lost) * 100 : 0,
  };
}
