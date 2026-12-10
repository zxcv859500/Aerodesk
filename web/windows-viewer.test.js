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
  const names = ["document", "window", "WebSocket", "RTCPeerConnection", "RTCRtpReceiver", "MediaStream", "devicePixelRatio", "requestAnimationFrame", "cancelAnimationFrame", "setTimeout"];
  const saved = new Map(names.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
  const messages = [];
  const sockets = [];
  const peers = [];
  let failIceGathering = false;
  let peer;
  let channel;
  class FakeElement {
    constructor(tagName) {
      this.tagName = tagName.toUpperCase();
      this.children = [];
      this.parentElement = null;
      this.attributes = new Map();
      this.handlers = new Map();
      this.dataset = {};
      this.className = "";
      this.hidden = false;
      this.videoWidth = tagName === "video" ? 640 : 0;
      this.videoHeight = tagName === "video" ? 360 : 0;
      this.clientHeight = tagName === "video" ? 360 : 600;
      this.paused = true;
      this.srcObject = null;
      this.textContent = "";
    }
    append(...items) {
      for (const item of items) {
        item.parentElement = this;
        this.children.push(item);
      }
    }
    appendChild(item) { this.append(item); return item; }
    addEventListener(type, callback) {
      const list = this.handlers.get(type) || [];
      list.push(callback);
      this.handlers.set(type, list);
    }
    dispatch(type, event) { for (const callback of this.handlers.get(type) || []) callback(event); }
    setAttribute(name, value) {
      this.attributes.set(name, value);
      if (name === "hidden") this.hidden = true;
    }
    removeAttribute(name) {
      this.attributes.delete(name);
      if (name === "hidden") this.hidden = false;
    }
    closest(selector) {
      const className = selector.startsWith(".") ? selector.slice(1) : null;
      for (let node = this; node; node = node.parentElement)
        if (className && node.className.split(/\s+/).includes(className)) return node;
      return null;
    }
    querySelector(selector) {
      const matches = (element) => selector === "video" ? element.tagName === "VIDEO" :
        selector.startsWith(".") && element.className.split(/\s+/).includes(selector.slice(1));
      const visit = (node) => {
        for (const child of node.children) {
          if (matches(child)) return child;
          const nested = visit(child);
          if (nested) return nested;
        }
        return null;
      };
      return visit(this);
    }
    getBoundingClientRect() { return { left: 0, top: 0, width: 800, height: 600 }; }
    focus() {}
    setPointerCapture() {}
    hasPointerCapture() { return true; }
    releasePointerCapture() {}
    pause() { this.paused = true; }
    play() { this.paused = false; return Promise.resolve(); }
    remove() {
      if (!this.parentElement) return;
      this.parentElement.children = this.parentElement.children.filter((child) => child !== this);
      this.parentElement = null;
    }
  }
  class FakeMediaStream {
    constructor(tracks) { this.tracks = tracks; }
    getVideoTracks() { return this.tracks.filter((track) => track.kind !== "audio"); }
    getAudioTracks() { return this.tracks.filter((track) => track.kind === "audio"); }
  }
  const video = new FakeElement("video");
  const audioToggle = new FakeElement("button");
  const primaryTile = new FakeElement("section");
  primaryTile.className = "screen-tile";
  primaryTile.dataset.screen = "0";
  const primaryTitle = new FakeElement("h2");
  primaryTitle.className = "screen-title";
  primaryTile.append(primaryTitle, video);
  const screenGrid = new FakeElement("div");
  screenGrid.append(primaryTile);
  const statusText = new FakeElement("span");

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
    transceivers = [];
    constructor() { peer = this; peers.push(this); }
    addTransceiver() {
      const receiver = { mid: String(this.transceivers.length), setCodecPreferences() {} };
      this.transceivers.push(receiver);
      return receiver;
    }
    addEventListener() {}
    removeEventListener() {}
    createDataChannel() { channel = new FakeChannel(); return channel; }
    async createOffer() { return { type: "offer", sdp: "synthetic-offer" }; }
    async setLocalDescription(description) { this.localDescription = description; }
    close() {}
  }

  Object.assign(globalThis, {
    document: {
      querySelector: (selector) => selector === "#remote-screen" ? video :
        selector === "#remote-screens" ? screenGrid : selector === "#audio-toggle" ? audioToggle : statusText,
      createElement: (tagName) => new FakeElement(tagName),
      addEventListener() {},
    },
    window: { addEventListener() {}, chrome: { webview: { postMessage: (message) => messages.push(message) } } },
    WebSocket: FakeWebSocket,
    RTCPeerConnection: FakePeerConnection,
    RTCRtpReceiver: { getCapabilities: () => ({ codecs: [{ mimeType: "video/H264" }] }) },
    MediaStream: FakeMediaStream,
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

    const screenDescriptors = [
      { index: 0, name: "Virtual primary", width: 1280, height: 720 },
      { index: 1, name: "Virtual secondary", width: 640, height: 360 },
    ];
    channel.onmessage({ data: JSON.stringify({ type: "screens", screens: screenDescriptors }) });
    channel.readyState = "open";
    channel.onopen();
    assert.deepEqual(channel.sent.map(JSON.parse).filter((message) => message.type === "resize").map((message) => message.screen), [0, 1]);
    peer.ontrack({ track: { id: "screen-0", kind: "video", readyState: "live" }, transceiver: { mid: "0" } });
    peer.ontrack({ track: { id: "opaque-track-id", readyState: "live" }, transceiver: { mid: "1" } });
    const secondTile = screenGrid.children.find((element) => element.dataset.screen === "1");
    const secondVideo = secondTile.querySelector("video");
    assert.equal(secondTile.hidden, false);
    assert.equal(secondVideo.srcObject.getVideoTracks()[0].id, "opaque-track-id");
    const audioTrack = { id: "aerodesk-audio", kind: "audio", readyState: "live" };
    peer.ontrack({ track: audioTrack, transceiver: { mid: "4" } });
    assert.equal(video.srcObject.getAudioTracks()[0], audioTrack);
    assert.equal(video.muted, true, "remote audio starts muted until the viewer opts in");
    channel.onmessage({ data: JSON.stringify({ type: "audio-state", available: true, enabled: true }) });
    assert.equal(audioToggle.disabled, false);
    assert.equal(audioToggle.textContent, "소리 켜기");
    await audioToggle.handlers.get("click")[0]();
    assert.equal(video.muted, false);
    assert.equal(audioToggle.attributes.get("aria-pressed"), "true");
    channel.onmessage({ data: JSON.stringify({ type: "audio-state", available: true, enabled: false }) });
    assert.equal(video.muted, true, "host mute immediately silences local playback");
    assert.equal(audioToggle.disabled, true);
    const peerCount = peers.length;
    const transceiverCount = peer.transceivers.length;
    channel.onmessage({ data: JSON.stringify({ type: "screens", screens: [screenDescriptors[0]] }) });
    assert.equal(secondTile.hidden, true);
    channel.onmessage({ data: JSON.stringify({ type: "screens", screens: screenDescriptors }) });
    assert.equal(secondTile.hidden, false);
    assert.equal(peers.length, peerCount, "screen selection keeps the current WebRTC peer");
    assert.equal(peer.transceivers.length, transceiverCount, "screen selection uses pre-negotiated slots");
    peer.connectionState = "connected";
    peer.onconnectionstatechange();
    viewer.setControl(true);
    secondVideo.dispatch("pointerdown", {
      pointerType: "mouse", button: 0, pointerId: 1, clientX: 200, clientY: 200,
      preventDefault() {},
    });
    secondVideo.dispatch("pointerup", {
      button: 0, pointerId: 1, clientX: 200, clientY: 200, preventDefault() {},
    });
    secondVideo.dispatch("wheel", {
      clientX: 200, clientY: 200, deltaMode: 0, deltaX: 0, deltaY: 40, preventDefault() {},
    });
    assert.ok(channel.sent.map(JSON.parse).some((message) => message.type === "pointer" && message.screen === 1));
    assert.ok(channel.sent.map(JSON.parse).some((message) => message.type === "wheel" && message.screen === 1));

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
