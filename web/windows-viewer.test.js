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
