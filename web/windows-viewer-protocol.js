const SESSION_ID_RE = /^[a-f0-9]{32}$/;

export function sessionHello(sessionId, authorization) {
  if (!SESSION_ID_RE.test(sessionId) || typeof authorization !== "string" ||
      authorization.length === 0 || authorization.length > 8192 ||
      /[\r\n]/.test(authorization) || authorization.split(".").length !== 2) {
    throw new Error("승인된 세션 자격 증명의 형식이 올바르지 않습니다.");
  }
  return { type: "session", role: "viewer", room: sessionId, authorization };
}

export function viewerWebSocketURL(directoryURL) {
  const url = new URL(directoryURL);
  if (url.protocol !== "https:" && url.protocol !== "http:")
    throw new Error("저장된 디렉터리 주소가 HTTP 또는 HTTPS가 아닙니다.");
  if (url.protocol === "http:" && !["localhost", "127.0.0.1", "::1", "[::1]"].includes(url.hostname))
    throw new Error("원격 연결에는 HTTPS 디렉터리 주소가 필요합니다.");
  if (url.username || url.password || url.search || url.hash)
    throw new Error("디렉터리 주소에 자격 증명, 쿼리 또는 조각을 포함할 수 없습니다.");
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.pathname = "/ws";
  return url.href;
}
