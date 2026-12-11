import assert from "node:assert/strict";
import { createHmac, randomBytes } from "node:crypto";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const origin = process.env.AERODESK_TEST_ORIGIN || "https://localhost";
const hostKey = process.env.AERODESK_HOST_KEY || "";
const turnSecret = process.env.AERODESK_TURN_SECRET || "";
const tlsSPKI = process.env.AERODESK_TEST_TLS_SPKI || "";
assert.match(hostKey, /^[a-f0-9]{64}$/i, "test host key must be 64 hex characters");
assert.match(turnSecret, /^[a-f0-9]{64}$/i, "test TURN secret must be 64 hex characters");
assert.match(tlsSPKI, /^[A-Za-z0-9+/]{43}=$/, "test TLS certificate SPKI pin is required");

const expectedTURNURLs = new Set([
  "turn:localhost:3478?transport=udp",
  "turn:localhost:3478?transport=tcp",
]);
const now = Math.floor(Date.now() / 1000);
function verifyTURNServers(servers, label) {
  assert.ok(Array.isArray(servers), `${label} response has no ICE server list`);
  const turnServers = servers.filter((server) =>
    server.urls.some((url) => expectedTURNURLs.has(url)),
  );
  const receivedTURNURLs = new Set(
    turnServers.flatMap((server) => server.urls).filter((url) => expectedTURNURLs.has(url)),
  );
  assert.deepEqual(
    [...receivedTURNURLs].sort(),
    [...expectedTURNURLs].sort(),
    `${label} did not receive both deployment TURN URLs`,
  );
  for (const server of turnServers) {
    assert.ok(server.username && server.credential, `${label} TURN credentials are missing`);
    const [expiryText, suffix, extra] = server.username.split(":");
    const expiry = Number(expiryText);
    assert.equal(extra, undefined, `${label} TURN username has an invalid format`);
    assert.ok(Number.isSafeInteger(expiry) && expiry > now + 10 * 60, `${label} TURN credential is expired`);
    assert.match(suffix, /^[a-f0-9]{32}$/i, `${label} TURN username has an invalid nonce`);
    const expectedCredential = createHmac("sha1", turnSecret).update(server.username).digest("base64");
    if (server.credential !== expectedCredential) {
      throw new Error(`${label} TURN credential does not match the configured coturn REST secret`);
    }
  }
  return turnServers;
}

let browser;
try {
  browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH || undefined,
    headless: true,
    args: [
      "--no-sandbox",
      `--ignore-certificate-errors-spki-list=${tlsSPKI}`,
    ],
  });
  const context = await browser.newContext();
  const page = await context.newPage();
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  const response = await page.goto(origin, { waitUntil: "domcontentloaded", timeout: 15000 });
  assert.equal(response?.status(), 200, "Caddy HTTPS did not serve the AeroDesk viewer");
  assert.equal(await page.evaluate(async () => (await fetch("/healthz")).text()), "ok\n");

  const room = randomBytes(16).toString("hex");
  const token = randomBytes(32).toString("hex");
  const registrations = await page.evaluate(async ({ hostKey, room, token }) => {
    const sockets = [];
    window.__deploymentSmokeSockets = sockets;
    const readUntil = (socket, predicate, label) => new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error(`Timed out waiting for ${label}`)), 10000);
      const onMessage = (event) => {
        let message;
        try {
          message = JSON.parse(event.data);
        } catch {
          clearTimeout(timer);
          socket.removeEventListener("message", onMessage);
          reject(new Error(`${label} response was not JSON`));
          return;
        }
        if (message.type === "error") {
          clearTimeout(timer);
          socket.removeEventListener("message", onMessage);
          reject(new Error(`${label} failed: ${message.message}`));
        } else if (predicate(message)) {
          clearTimeout(timer);
          socket.removeEventListener("message", onMessage);
          resolve(message);
        }
      };
      socket.addEventListener("message", onMessage);
      socket.addEventListener("error", () => {
        clearTimeout(timer);
        socket.removeEventListener("message", onMessage);
        reject(new Error(`${label} WebSocket failed`));
      }, { once: true });
    });
    const connect = async (role) => {
      const socketURL = new URL("/ws", location.href);
      socketURL.protocol = "wss:";
      const socket = new WebSocket(socketURL);
      sockets.push(socket);
      const ready = readUntil(socket, (message) => message.type === "ready", `${role} registration`);
      await new Promise((resolve, reject) => {
        socket.addEventListener("open", resolve, { once: true });
        socket.addEventListener("error", () => reject(new Error(`${role} WSS connect failed`)), { once: true });
      });
      socket.send(JSON.stringify({ type: "hello", role, room, token, ...(role === "host" ? { hostKey } : {}) }));
      return { socket, ready: await ready };
    };
    const host = await connect("host");
    const joinedPromise = readUntil(host.socket, (message) => message.type === "peer-joined", "host peer join");
    const viewer = await connect("viewer");
    const hostJoined = await joinedPromise;
    return { hostReady: host.ready, viewerReady: viewer.ready, hostJoined };
  }, { hostKey, room, token });

  const hostTURN = verifyTURNServers(registrations.hostReady.iceServers, "host registration");
  const viewerTURN = verifyTURNServers(registrations.viewerReady.iceServers, "viewer registration");
  const refreshedHostTURN = verifyTURNServers(registrations.hostJoined.iceServers, "host peer join");
  assert.ok(registrations.hostJoined.session, "deployment did not create a session for the registered host/viewer pair");
  assert.notEqual(hostTURN[0].username, viewerTURN[0].username, "host and viewer must receive independent TURN credentials");
  assert.notEqual(hostTURN[0].username, refreshedHostTURN[0].username, "host credentials must refresh when the viewer joins");
  assert.deepEqual(pageErrors, [], "deployed viewer raised a JavaScript runtime error");

  // The caller captures this line and passes it to the coturn allocation check; never print credentials to CI logs.
  process.stdout.write(`${viewerTURN[0].username}\t${viewerTURN[0].credential}\n`);
} finally {
  await browser?.close();
}
