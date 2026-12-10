import assert from "node:assert/strict";
import test from "node:test";
import { sessionHello, viewerWebSocketURL } from "./windows-viewer-protocol.js";

const sessionId = "a".repeat(32);
const authorization = "signed-payload.signature";

test("paired viewer signaling uses the signed native session envelope", () => {
  assert.deepEqual(sessionHello(sessionId, authorization), {
    type: "session",
    role: "viewer",
    room: sessionId,
    authorization,
  });
});

test("paired viewer rejects malformed or oversized session authorization", () => {
  for (const [room, grant] of [
    ["A".repeat(32), authorization],
    [sessionId.slice(1), authorization],
    [sessionId, ""],
    [sessionId, "payload.signature.extra"],
    [sessionId, "payload.\nsignature"],
    [sessionId, `x.${"s".repeat(8192)}`],
  ]) {
    assert.throws(() => sessionHello(room, grant));
  }
});

test("paired viewer signaling requires HTTPS except for loopback development", () => {
  assert.equal(viewerWebSocketURL("https://remote.example.test/api/directory"), "wss://remote.example.test/ws");
  assert.equal(viewerWebSocketURL("http://127.0.0.1:4100"), "ws://127.0.0.1:4100/ws");
  assert.equal(viewerWebSocketURL("http://[::1]:4100"), "ws://[::1]:4100/ws");
  for (const url of [
    "http://remote.example.test",
    "ftp://remote.example.test",
    "https://user:pass@remote.example.test",
    "https://remote.example.test/?secret=value",
    "https://remote.example.test/#grant",
  ]) {
    assert.throws(() => viewerWebSocketURL(url));
  }
});

test("Windows viewer preserves clipboard limits and retries initial, ICE, signaling, and backpressure failures", async () => {
  const names = ["document", "window", "WebSocket", "RTCPeerConnection", "RTCRtpReceiver", "devicePixelRatio", "requestAnimationFrame", "cancelAnimationFrame", "setTimeout"];
  const saved = new Map(names.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
  const messages = [];
  const sockets = [];
  let failIceGathering = false;
  let peer;
  let channel;
  const video = {
    srcObject: null,
    hidden: false,
    addEventListener() {},
    focus() {},
  };
  const statusText = { textContent: "" };

  class FakeChannel {
    readyState = "connecting";
    bufferedAmount = 0;
    sent = [];
    send(message) { this.sent.push(message); }
    close() { this.readyState = "closed"; }
  }
  class FakeWebSocket {
    static OPEN = 1;
    static instances = sockets;
    readyState = 0;
    sent = [];
    constructor(url) {
      this.url = url;
      sockets.push(this);
      queueMicrotask(() => {
        this.readyState = 1;
        this.onopen?.();
      });
    }
    send(message) { this.sent.push(message); }
    close() {
      this.readyState = 3;
      this.onclose?.();
    }
  }
  class FakePeerConnection {
    iceGatheringState = failIceGathering ? "gathering" : "complete";
    connectionState = "new";
    localDescription = null;
    constructor() { peer = this; }
    addTransceiver() { return { setCodecPreferences() {} }; }
    addEventListener() {}
    removeEventListener() {}
    createDataChannel() { channel = new FakeChannel(); return channel; }
    async createOffer() { return { type: "offer", sdp: "synthetic-offer" }; }
    async setLocalDescription(description) { this.localDescription = description; }
    close() {}
  }

  Object.assign(globalThis, {
    document: { querySelector: (selector) => selector === "#remote-screen" ? video : statusText, addEventListener() {} },
    window: { addEventListener() {}, chrome: { webview: { postMessage: (message) => messages.push(message) } } },
    WebSocket: FakeWebSocket,
    RTCPeerConnection: FakePeerConnection,
    RTCRtpReceiver: { getCapabilities: () => ({ codecs: [{ mimeType: "video/H264" }] }) },
    devicePixelRatio: 1,
    requestAnimationFrame: () => 1,
    cancelAnimationFrame() {},
  });

  let viewer;
  try {
    await import(`./windows-viewer.js?contract=${Date.now()}`);
    viewer = globalThis.window.aeroDeskViewer;
    await viewer.start("http://127.0.0.1:4100", sessionId, authorization);
    await new Promise((resolve) => setImmediate(resolve));
    const socket = sockets.at(-1);
    socket.close();
    const initialRetryDeadline = Date.now() + 2500;
    while (sockets.length < 2 && Date.now() < initialRetryDeadline)
      await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(sockets.length, 2, "an initial signaling failure retries the approved session");
    assert.equal(JSON.parse(sockets.at(-1).sent[0]).room, sessionId);
    await sockets.at(-1).onmessage({ data: JSON.stringify({ type: "ready", iceServers: [] }) });

    const text = '"'.repeat(8 * 1024);
    const incoming = JSON.stringify({ type: "clipboard-text", text });
    assert.ok(incoming.length > 16 * 1024);
    channel.onmessage({ data: incoming });
    assert.deepEqual(messages.at(-1), { type: "clipboard-text", text });

    peer.connectionState = "connected";
    peer.onconnectionstatechange();
    channel.readyState = "open";
    channel.bufferedAmount = 300 * 1024;
    assert.equal(viewer.sendClipboardText("text"), false);
    assert.ok(messages.some((message) => message.type === "status" && message.state === "recovering"));
    const retryDeadline = Date.now() + 2500;
    while (sockets.length < 3 && Date.now() < retryDeadline)
      await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(sockets.length, 3, "the approved session retries without requesting approval again");
    await sockets.at(-1).onmessage({ data: JSON.stringify({ type: "ready", iceServers: [] }) });
    assert.equal(channel.readyState, "connecting");
    assert.equal(JSON.parse(sockets.at(-1).sent[0]).room, sessionId);
    peer.connectionState = "connected";
    peer.onconnectionstatechange();
    sockets.at(-1).close();
    const secondRetryDeadline = Date.now() + 2500;
    while (sockets.length < 4 && Date.now() < secondRetryDeadline)
      await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(sockets.length, 4, "transient signaling loss reconnects within the approved session");

    failIceGathering = true;
    const originalSetTimeout = globalThis.setTimeout;
    globalThis.setTimeout = (callback, delay, ...args) =>
      originalSetTimeout(callback, delay === 15000 ? 10 : delay, ...args);
    await sockets.at(-1).onmessage({ data: JSON.stringify({ type: "ready", iceServers: [] }) });
    const iceRetryDeadline = Date.now() + 2500;
    while (sockets.length < 5 && Date.now() < iceRetryDeadline)
      await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(sockets.length, 5, "ICE gathering timeout retries the same approved session");
  } finally {
    viewer?.stop();
    for (const name of names) {
      const descriptor = saved.get(name);
      if (descriptor) Object.defineProperty(globalThis, name, descriptor);
      else delete globalThis[name];
    }
  }
});
