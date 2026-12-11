// Real WebRTC integration test using generated video, not a Mac screen.
// Prerequisites: build/aerodesk-engine, ffmpeg with libx264, Playwright Chromium.
import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { mkdtemp, readFile, mkdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import net from "node:net";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");
const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const artifacts = join(root, "artifacts");
const processes = [];
const forceTURN = process.env.E2E_TURN === "1";
const turnCredentialTTL = process.env.E2E_TURN_CREDENTIAL_TTL || "";
const shortTurnCredentialTTL = turnCredentialTTL !== "";
const renewalCycleInput = process.env.E2E_TURN_RENEWAL_CYCLES;
const shortTurnRenewalCycles = renewalCycleInput === undefined ? 1 : Number(renewalCycleInput);
const externalTurnURL = process.env.E2E_TURN_URL || "";
const externalTurnMatch = externalTurnURL.match(/^(turns?):((?:\d{1,3}\.){3}\d{1,3}):(\d+)\?transport=(udp|tcp)$/);
const externalTurnTLS = externalTurnMatch?.[1] === "turns";
const externalTurnTransport = externalTurnTLS ? "tls" : externalTurnMatch?.[4] || "";
const blockDirectUDP = process.env.E2E_BLOCK_DIRECT_UDP === "1";
const turnTLSSPKI = process.env.E2E_TURN_TLS_SPKI || "";
if (externalTurnURL && !forceTURN)
  throw new Error("E2E_TURN_URL requires E2E_TURN=1");
if (shortTurnCredentialTTL && !forceTURN)
  throw new Error("E2E_TURN_CREDENTIAL_TTL requires E2E_TURN=1");
if (shortTurnCredentialTTL && turnCredentialTTL !== "1m")
  throw new Error("E2E_TURN_CREDENTIAL_TTL currently supports only 1m");
if (!Number.isInteger(shortTurnRenewalCycles) || shortTurnRenewalCycles < 1 || shortTurnRenewalCycles > 12)
  throw new Error("E2E_TURN_RENEWAL_CYCLES must be an integer between 1 and 12");
if (renewalCycleInput !== undefined && (!forceTURN || !shortTurnCredentialTTL))
  throw new Error("E2E_TURN_RENEWAL_CYCLES requires E2E_TURN=1 and E2E_TURN_CREDENTIAL_TTL=1m");
if (externalTurnURL) {
  const address = externalTurnMatch?.[2]?.split(".").map(Number) || [];
  const port = Number(externalTurnMatch?.[3]);
  if (!externalTurnMatch || !net.isIPv4(externalTurnMatch[2]) || address[0] !== 127 || port < 1 || port > 65535)
    throw new Error("E2E_TURN_URL must use a loopback IPv4 address");
  if (externalTurnTLS && externalTurnMatch[4] !== "tcp")
    throw new Error("TURN/TLS test URLs must use TCP transport");
}
if (blockDirectUDP && !(externalTurnTLS || externalTurnTransport === "tcp"))
  throw new Error("E2E_BLOCK_DIRECT_UDP requires a TURN/TCP or TURN/TLS URL");
if (externalTurnTLS && !/^[a-zA-Z0-9+/]{43}=$/.test(turnTLSSPKI))
  throw new Error("TURN/TLS requires an SPKI pin for the temporary test certificate");
if (!externalTurnTLS && turnTLSSPKI)
  throw new Error("E2E_TURN_TLS_SPKI is only valid with a turns: URL");
const temp = await mkdtemp(join(tmpdir(), "aerodesk-e2e-"));
let browser;
let frameTimer;
let audioTimer;
let childLogs = "";
let testPage;
let hostGateProxy;
const hostEvents = [];
const signalEvents = [];
const turnCredentialFingerprints = [];
let turnCredentialRenewalFrames = null;
const turnCredentialRenewalResults = [];
const binarySuffix = process.platform === "win32" ? ".exe" : "";

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function until(predicate, label, timeout = 15000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    if (await predicate()) return;
    await sleep(50);
  }
  throw new Error(`Timed out: ${label}`);
}
async function waitForStoppedProcess(child, label) {
  assert.ok(child.pid, "host process has a PID");
  await until(async () => {
    if (child.exitCode !== null || child.signalCode !== null) return false;
    try {
      const status = await readFile(`/proc/${child.pid}/status`, "utf8");
      return /^State:\s+T(?:\s|$)/m.test(status);
    } catch (error) {
      if (error.code === "ENOENT") return false;
      throw error;
    }
  }, label, 5000);
}
async function unusedPort() {
  const socket = net.createServer();
  await new Promise((resolve) => socket.listen(0, "127.0.0.1", resolve));
  const port = socket.address().port;
  await new Promise((resolve) => socket.close(resolve));
  return port;
}
async function startHostGateProxy(targetPort) {
  let paused = false;
  const connections = new Set();
  const server = net.createServer((client) => {
    const state = { client, upstream: null, connecting: false, pending: [] };
    connections.add(state);
    state.connect = () => {
      if (paused || state.connecting || state.upstream || client.destroyed)
        return;
      state.connecting = true;
      const upstream = net.connect(targetPort, "127.0.0.1");
      state.upstream = upstream;
      upstream.on("connect", () => {
        state.connecting = false;
        for (const chunk of state.pending) upstream.write(chunk);
        state.pending = [];
      });
      upstream.on("data", (chunk) => {
        if (!client.destroyed) client.write(chunk);
      });
      upstream.on("end", () => client.end());
      upstream.on("error", () => {
        state.connecting = false;
        if (state.upstream === upstream) state.upstream = null;
        client.destroy();
      });
      upstream.on("close", () => {
        state.connecting = false;
        if (state.upstream === upstream) state.upstream = null;
        if (!client.destroyed) client.destroy();
      });
    };
    client.on("data", (chunk) => {
      if (state.upstream && !state.connecting) state.upstream.write(chunk);
      else {
        state.pending.push(Buffer.from(chunk));
        if (state.pending.reduce((size, part) => size + part.length, 0) > 65536)
          client.destroy();
      }
    });
    client.on("end", () => state.upstream?.end());
    client.on("error", () => state.upstream?.destroy());
    client.on("close", () => {
      connections.delete(state);
      state.upstream?.destroy();
    });
    state.connect();
  });
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  return {
    port: server.address().port,
    pause() {
      paused = true;
      for (const state of connections) {
        state.upstream?.destroy();
        state.upstream = null;
        state.connecting = false;
      }
    },
    resume() {
      paused = false;
      for (const state of connections) state.connect();
    },
    close() {
      for (const state of connections) {
        state.client.destroy();
        state.upstream?.destroy();
      }
      return new Promise((resolve) => server.close(resolve));
    },
  };
}
function start(args, env, binary = "aerodesk-engine") {
  const child = spawn(join(root, "build", `${binary}${binarySuffix}`), args, {
    cwd: root,
    env: { ...process.env, ...env },
    stdio: ["pipe", "pipe", "pipe"],
  });
  processes.push(child);
  child.stderr.on("data", (chunk) => {
    childLogs += chunk.toString();
  });
  child.on("error", (error) => {
    childLogs += error.message;
  });
  return child;
}
function accessUnits(data) {
  const boundaries = [];
  for (let i = 0; i < data.length - 4; i++) {
    let prefix = 0;
    if (data[i] === 0 && data[i + 1] === 0) {
      if (data[i + 2] === 1) prefix = 3;
      else if (data[i + 2] === 0 && data[i + 3] === 1) prefix = 4;
    }
    if (prefix) {
      if ((data[i + prefix] & 31) === 9) boundaries.push(i);
      i += prefix - 1;
    }
  }
  assert.ok(boundaries.length > 30, "fixture has frame access unit delimiters");
  return boundaries.map((offset, i) =>
    data.subarray(offset, boundaries[i + 1] ?? data.length),
  );
}
async function waitForVideo(page) {
  await page.waitForFunction(
    () => {
      const video = document.querySelector("#remote-video");
      return (
        video &&
        video.videoWidth > 0 &&
        video.readyState >= 2 &&
        video.getVideoPlaybackQuality().totalVideoFrames >= 5
      );
    },
    null,
    { timeout: 25000 },
  );
}
async function waitForDecodedFrames(page, minimum = 5, peerIndex = null) {
  await page.waitForFunction(
    async ({ requiredFrames, peerIndex: targetPeerIndex }) => {
      const pc = targetPeerIndex === null
        ? window.__testPeers.at(-1)
        : window.__testPeers[targetPeerIndex];
      if (!pc) return false;
      const stats = await pc.getStats();
      return Array.from(stats.values()).some(
        (stat) =>
          stat.type === "inbound-rtp" &&
          (stat.kind === "video" || stat.mediaType === "video") &&
          stat.framesDecoded >= requiredFrames,
      );
    },
    { requiredFrames: minimum, peerIndex },
    { timeout: 25000 },
  );
  return page.evaluate(async (targetPeerIndex) => {
    const pc = targetPeerIndex === null
      ? window.__testPeers.at(-1)
      : window.__testPeers[targetPeerIndex];
    const stats = await pc.getStats();
    return Array.from(stats.values())
      .filter(
        (stat) =>
          stat.type === "inbound-rtp" &&
          (stat.kind === "video" || stat.mediaType === "video"),
      )
      .reduce((total, stat) => total + (stat.framesDecoded ?? 0), 0);
  }, peerIndex);
}
async function writeHostCommand(hostProcess, command) {
  const payload = Buffer.from(JSON.stringify(command));
  const packet = Buffer.alloc(5 + payload.length);
  packet.writeUInt32BE(1 + payload.length, 0);
  packet[4] = 2;
  payload.copy(packet, 5);
  if (!hostProcess.stdin.write(packet))
    await new Promise((resolve) => hostProcess.stdin.once("drain", resolve));
}
function audioPacket(frameIndex) {
  const packet = Buffer.alloc(5 + 3_840);
  packet.writeUInt32BE(1 + 3_840, 0);
  packet[4] = 3;
  for (let sampleIndex = 0; sampleIndex < 960; sampleIndex++) {
    const sample = Math.round(Math.sin(2 * Math.PI * 440 * (frameIndex * 960 + sampleIndex) / 48_000) * 12_000);
    const offset = 5 + sampleIndex * 4;
    packet.writeInt16LE(sample, offset);
    packet.writeInt16LE(sample, offset + 2);
  }
  return packet;
}
async function waitForAudio(page, minimumPackets = 20) {
  await page.waitForFunction(async (required) => {
    const pc = window.__testPeers.at(-1);
    if (!pc) return false;
    const stats = await pc.getStats();
    return Array.from(stats.values()).some((stat) =>
      stat.type === "inbound-rtp" && (stat.kind === "audio" || stat.mediaType === "audio") &&
      (stat.packetsReceived ?? 0) >= required && (stat.bytesReceived ?? 0) > 1000);
  }, minimumPackets, { timeout: 15000 });
}
async function waitForDecodedAudio(page, previousPeerCount) {
  const result = await page.waitForFunction((minimumPeers) => {
    const peers = window.__testPeers;
    if (!peers || peers.length <= minimumPeers) return false;
    const pc = peers.at(-1);
    const track = pc
      .getReceivers()
      .find((receiver) => receiver.track?.kind === "audio")?.track;
    const context = window.__audioProbe?.context;
    if (!track || track.readyState !== "live" || context?.state !== "running")
      return false;
    window.__audioRecoveryProbes ??= new WeakMap();
    let probe = window.__audioRecoveryProbes.get(track);
    if (!probe) {
      try {
        const source = context.createMediaStreamSource(new MediaStream([track]));
        const analyser = context.createAnalyser();
        const silentMonitor = context.createGain();
        analyser.fftSize = 2048;
        silentMonitor.gain.value = 0;
        source.connect(analyser);
        analyser.connect(silentMonitor);
        silentMonitor.connect(context.destination);
        probe = { analyser };
        window.__audioRecoveryProbes.set(track, probe);
      } catch {
        return false;
      }
    }
    const samples = new Float32Array(probe.analyser.fftSize);
    probe.analyser.getFloatTimeDomainData(samples);
    const rms = Math.sqrt(
      samples.reduce((sum, value) => sum + value * value, 0) / samples.length,
    );
    return rms > 0.002 ? { peerCount: peers.length, trackId: track.id, rms } : false;
  }, previousPeerCount, { timeout: 15000 });
  return result.jsonValue();
}
async function startTurnFixture(secret, port = 0) {
  let assignedPort = null;
  let startupError;
  let output = "";
  const child = start(
    ["--listen", `127.0.0.1:${port}`],
    { AERODESK_TURN_SECRET: secret },
    "turn-fixture",
  );
  child.stdout.on("data", (chunk) => {
    output += chunk.toString();
    const newline = output.indexOf("\n");
    if (newline < 0 || assignedPort !== null || startupError) return;
    try {
      const value = JSON.parse(output.slice(0, newline));
      if (!Number.isInteger(value.port) || value.port < 1 || value.port > 65535)
        throw new Error("invalid local TURN fixture port");
      assignedPort = value.port;
    } catch (error) {
      startupError = error;
    }
  });
  await until(() => {
    if (startupError) throw startupError;
    if (child.exitCode !== null || child.signalCode !== null)
      throw new Error("local TURN fixture exited before readiness");
    return assignedPort !== null;
  }, "local test TURN listener");
  return { child, port: assignedPort };
}
async function selectedCandidate(page) {
  return page.evaluate(async () => {
    const pc = window.__testPeers.at(-1);
    const stats = await pc.getStats();
    let pair;
    for (const stat of stats.values()) {
      if (stat.type === "transport" && stat.selectedCandidatePairId) {
        pair = stats.get(stat.selectedCandidatePairId);
      }
    }
    if (!pair) return null;
    return {
      local: stats.get(pair.localCandidateId)?.candidateType,
      remote: stats.get(pair.remoteCandidateId)?.candidateType,
    };
  });
}
async function selectedCandidateDetails(page) {
  return page.evaluate(async () => {
    const pc = window.__testPeers.at(-1);
    const stats = await pc.getStats();
    let pair;
    for (const stat of stats.values()) {
      if (stat.type === "transport" && stat.selectedCandidatePairId) {
        pair = stats.get(stat.selectedCandidatePairId);
      }
    }
    if (!pair) return null;
    const local = stats.get(pair.localCandidateId);
    return {
      local: local?.candidateType,
      remote: stats.get(pair.remoteCandidateId)?.candidateType,
      localProtocol: local?.protocol,
      relayProtocol: local?.relayProtocol,
      url: local?.url,
    };
  });
}

try {
  await mkdir(artifacts, { recursive: true });
  const framesBySize = new Map();
  for (const [name, size] of [["small", "640x360"], ["large", "1280x720"]]) {
    const fixture = join(temp, `pattern-${name}.h264`);
    execFileSync("ffmpeg", [
      "-hide_banner",
      "-loglevel",
      "error",
      "-f",
      "lavfi",
      "-i",
      `testsrc2=size=${size}:rate=30`,
      "-t",
      "3",
      "-an",
      "-c:v",
      "libx264",
      "-profile:v",
      "baseline",
      "-level",
      "3.1",
      "-pix_fmt",
      "yuv420p",
      "-preset",
      "ultrafast",
      "-tune",
      "zerolatency",
      "-x264-params",
      "aud=1:repeat-headers=1:keyint=30:scenecut=0",
      "-f",
      "h264",
      fixture,
    ]);
    framesBySize.set(name, accessUnits(await readFile(fixture)));
  }
  const port = await unusedPort();
  const base = `http://127.0.0.1:${port}`;
  const hostKey = randomBytes(32).toString("hex");
  const room = randomBytes(16).toString("hex");
  const token = randomBytes(32).toString("hex");
  const turnSecret = process.env.E2E_TURN_SECRET || randomBytes(32).toString("hex");
  if (forceTURN && !/^[a-f0-9]{64}$/i.test(turnSecret))
    throw new Error("E2E_TURN_SECRET must be 64 hex characters");
  let turnFixture;
  let turnPort;
  if (forceTURN && !externalTurnURL) {
    turnFixture = await startTurnFixture(turnSecret);
    turnPort = turnFixture.port;
  }
  const relayArgs = ["relay", "--listen", `127.0.0.1:${port}`];
  const relayEnv = {
    AERODESK_HOST_KEY: hostKey,
    AERODESK_STUN_URLS: "",
    AERODESK_TURN_URLS: forceTURN
      ? externalTurnURL || `turn:127.0.0.1:${turnPort}?transport=udp`
      : "",
    AERODESK_TURN_SECRET: forceTURN ? turnSecret : "",
    AERODESK_TURN_CREDENTIAL_TTL: turnCredentialTTL,
  };
  let relay = start(relayArgs, relayEnv);
  await until(async () => {
    try {
      return (await fetch(base)).ok;
    } catch {
      return false;
    }
  }, "relay HTTP listener");
  assert.equal(relay.exitCode, null);
  hostGateProxy = await startHostGateProxy(port);
  const host = start(["host"], {
    AERODESK_RELAY_URL: `ws://127.0.0.1:${hostGateProxy.port}/ws`,
    AERODESK_HOST_KEY: hostKey,
    AERODESK_ROOM: room,
    AERODESK_TOKEN: token,
    AERODESK_FORCE_RELAY: forceTURN ? "1" : "0",
  });
  const events = hostEvents;
  const resizeRequests = [];
  const activeFrameSets = new Map([[0, "small"], [1, "small"]]);
  const frameSequences = [0, 0];
  const writeHostPipeCommand = (command) => {
    const payload = Buffer.from(JSON.stringify(command));
    const packet = Buffer.alloc(5 + payload.length);
    packet.writeUInt32BE(payload.length + 1, 0);
    packet[4] = 2;
    payload.copy(packet, 5);
    host.stdin.write(packet);
  };
  let partial = "";
  host.stdout.on("data", (chunk) => {
    partial += chunk;
    const lines = partial.split("\n");
    partial = lines.pop();
    for (const line of lines) {
      try {
        const event = { ...JSON.parse(line), observedAt: Date.now() };
        events.push(event);
        if (event.type === "resize") {
          resizeRequests.push(event);
          const screen = Number.isInteger(event.screen) ? event.screen : 0;
          if (screen === 0) activeFrameSets.set(screen, event.width >= 500 ? "large" : "small");
        }
      } catch {
        throw new Error("Non-JSON engine stdout");
      }
    }
  });
  host.stdin.on("error", () => {});
  await until(
    () => events.some((e) => e.type === "status" && e.state === "ready"),
    "host registration",
  );
  writeHostPipeCommand({
    type: "screens",
    screens: [
      { index: 0, name: "Synthetic primary", width: 1280, height: 720 },
      { index: 1, name: "Synthetic secondary", width: 640, height: 360 },
    ],
  });
  writeHostPipeCommand({ type: "audio-state", available: true, enabled: true });
  let writePending = false;
  frameTimer = setInterval(() => {
    if (writePending || host.stdin.destroyed) return;
    for (let screen = 0; screen < 2; screen++) {
      const frames = framesBySize.get(activeFrameSets.get(screen));
      const frame = ++frameSequences[screen];
      const sample = frames[frame % frames.length];
      const packet = Buffer.alloc(34 + sample.length);
      packet.writeUInt32BE(30 + sample.length, 0);
      packet[4] = 1;
      packet[5] = screen;
      packet.writeUInt32BE(33333, 6);
      packet.writeBigUInt64BE(BigInt(frame), 10);
      packet.writeBigUInt64BE(500_000n, 18);
      packet.writeBigUInt64BE(200_000n, 26);
      sample.copy(packet, 34);
      if (!host.stdin.write(packet)) {
        if (!writePending) {
          writePending = true;
          host.stdin.once("drain", () => {
            writePending = false;
          });
        }
      }
    }
  }, 1000 / 30);
  let audioWritePending = false;
  let audioFrameIndex = 0;
  audioTimer = setInterval(() => {
    if (audioWritePending || host.stdin.destroyed) return;
    if (!host.stdin.write(audioPacket(audioFrameIndex++))) {
      audioWritePending = true;
      host.stdin.once("drain", () => { audioWritePending = false; });
    }
  }, 20);

  browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH || undefined,
    headless: true,
    args: [
      "--no-sandbox",
      "--autoplay-policy=no-user-gesture-required",
      ...(blockDirectUDP ? ["--force-webrtc-ip-handling-policy=disable_non_proxied_udp"] : []),
      ...(turnTLSSPKI ? [`--ignore-certificate-errors-spki-list=${turnTLSSPKI}`] : []),
    ],
  });
  const context = await browser.newContext({
    viewport: { width: 1920, height: 1080 },
  });
  await context.addInitScript(
    ({ forceTURN, renewalCaptureThresholdMs, renewalCaptureMaxDelayMs }) => {
      const OriginalWebSocket = window.WebSocket;
      window.__testSockets = [];
      window.__testTurnCredentialExpirySeconds = null;
      window.WebSocket = new Proxy(OriginalWebSocket, {
        construct(target, args, newTarget) {
          const socket = Reflect.construct(target, args, newTarget);
          window.__testSockets.push(socket);
          socket.addEventListener("message", (event) => {
            if (typeof event.data !== "string") return;
            try {
              const message = JSON.parse(event.data);
              if (message.type !== "ready" || !Array.isArray(message.iceServers)) return;
              const expiries = message.iceServers.flatMap((server) => {
                const urls = Array.isArray(server?.urls) ? server.urls : [server?.urls];
                if (!urls.some((url) => typeof url === "string" && /^turns?:/i.test(url)))
                  return [];
                const match = typeof server.username === "string"
                  ? /^(\d{1,12}):[a-f0-9]{32}$/i.exec(server.username)
                  : null;
                return match ? [Number(match[1])] : [];
              });
              if (expiries.length > 0)
                window.__testTurnCredentialExpirySeconds = Math.min(...expiries);
            } catch {}
          });
          return socket;
        },
      });
      const Original = window.RTCPeerConnection;
      window.__testPeers = [];
      window.__testTurnRenewalPeerEvents = [];
      window.__testChannels = [];
      window.__testTracks = [];
      window.__testStates = [];
      window.__testCandidates = [];
      const originalSetTimeout = window.setTimeout.bind(window);
      const originalClearTimeout = window.clearTimeout.bind(window);
      window.__testHoldNextRecoveryTimer = false;
      window.__testHeldRecoveryTimer = null;
      window.__testCaptureTurnRenewal = forceTURN;
      window.__testTurnRenewal = null;
      window.__testTurnRenewalFired = false;
      window.__testTurnRenewalSequence = 0;
      window.__testTurnRenewalFiredToken = null;
      window.__testRunTurnRenewal = () => {
        const renewal = window.__testTurnRenewal;
        if (!renewal) throw new Error("scheduled TURN credential renewal was not found");
        window.__testTurnRenewal = null;
        originalClearTimeout(renewal.id);
        renewal.callback();
      };
      window.__testAccelerateTurnRenewal = (delay = 10) => {
        const renewal = window.__testTurnRenewal;
        if (!renewal) throw new Error("scheduled TURN credential renewal was not found");
        window.__testTurnRenewal = null;
        originalClearTimeout(renewal.id);
        originalSetTimeout(() => {
          window.__testTurnRenewalFired = true;
          renewal.callback();
        }, delay);
      };
      window.clearTimeout = (id) => {
        if (window.__testTurnRenewal?.id === id)
          window.__testTurnRenewal = null;
        return originalClearTimeout(id);
      };
      window.setTimeout = (callback, delay, ...args) => {
        if (window.__testHoldNextRecoveryTimer && delay === 1000) {
          window.__testHoldNextRecoveryTimer = false;
          const id = originalSetTimeout(() => {}, 60000);
          window.__testHeldRecoveryTimer = {
            id,
            callback: () => callback(...args),
          };
          return id;
        }
        const expirySeconds = window.__testTurnCredentialExpirySeconds;
        let expectedRenewalDelay = null;
        if (Number.isSafeInteger(expirySeconds)) {
          const remaining = expirySeconds * 1000 - Date.now();
          if (remaining > 0) {
            const lead = Math.min(5 * 60 * 1000, Math.max(1000, remaining * 0.1));
            expectedRenewalDelay = Math.min(
              2_147_483_647,
              Math.max(0, Math.floor(remaining - lead)),
            );
          }
        }
        const isRenewalTimer =
          window.__testCaptureTurnRenewal &&
          delay > renewalCaptureThresholdMs &&
          (renewalCaptureMaxDelayMs === null || delay < renewalCaptureMaxDelayMs) &&
          expectedRenewalDelay !== null &&
          Math.abs(delay - expectedRenewalDelay) <= 25;
        const renewalToken = isRenewalTimer ? ++window.__testTurnRenewalSequence : null;
        let id;
        id = originalSetTimeout(() => {
          if (renewalToken !== null && window.__testTurnRenewal?.token === renewalToken) {
            window.__testTurnRenewal = null;
            window.__testTurnRenewalFired = true;
            window.__testTurnRenewalFiredToken = renewalToken;
          }
          callback(...args);
        }, delay);
        if (isRenewalTimer) {
          window.__testTurnRenewal = {
            id,
            token: renewalToken,
            delay,
            expectedRenewalDelay,
            credentialExpirySeconds: expirySeconds,
            peerIndex: window.__testPeers.length - 1,
            callback: () => callback(...args),
          };
        }
        return id;
      };
      window.__testReleaseHeldRecoveryTimer = () => {
        const held = window.__testHeldRecoveryTimer;
        if (!held) throw new Error("held recovery timer was not found");
        originalClearTimeout(held.id);
        window.__testHeldRecoveryTimer = null;
        held.callback();
      };
      window.RTCPeerConnection = new Proxy(Original, {
        construct(target, args) {
          const config = { ...args[0] };
          if (forceTURN) config.iceTransportPolicy = "relay";
          const pc = new target(config);
          const peerIndex = window.__testPeers.length;
          window.__testPeers.push(pc);
          if (Number.isSafeInteger(window.__testTurnRenewalFiredToken)) {
            window.__testTurnRenewalPeerEvents.push({
              token: window.__testTurnRenewalFiredToken,
              peerIndex,
            });
          }
          pc.addEventListener("track", (event) => window.__testTracks.push({
            id: event.track.id,
            kind: event.track.kind,
            mid: event.transceiver?.mid,
            streamIds: event.streams.map((stream) => stream.id),
          }));
          const createDataChannel = pc.createDataChannel.bind(pc);
          pc.createDataChannel = (...channelArgs) => {
            const channel = createDataChannel(...channelArgs);
            window.__testChannels.push(channel);
            return channel;
          };
          pc.addEventListener("icecandidate", (event) => {
            if (event.candidate)
              window.__testCandidates.push({
                type: event.candidate.type,
                protocol: event.candidate.protocol,
              });
          });
          for (const name of [
            "connectionstatechange",
            "iceconnectionstatechange",
            "icecandidateerror",
          ]) {
            pc.addEventListener(name, (event) =>
              window.__testStates.push({
                event: name,
                connection: pc.connectionState,
                ice: pc.iceConnectionState,
                code: event.errorCode,
                text: event.errorText,
              }),
            );
          }
          return pc;
        },
      });
    },
    {
      forceTURN,
      renewalCaptureThresholdMs: shortTurnCredentialTTL ? 50_000 : 60 * 60 * 1000,
      renewalCaptureMaxDelayMs: shortTurnCredentialTTL ? 60_000 : null,
    },
  );
  await context.addInitScript(() => {
    window.__testClipboard = { text: "" };
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: {
        readText: async () => window.__testClipboard.text,
        writeText: async (text) => {
          window.__testClipboard.text = text;
        },
      },
    });
  });
  const storagePage = await context.newPage();
  const storagePageErrors = [];
  storagePage.on("pageerror", (error) => storagePageErrors.push(error.message));
  const assertNoPersistentBrowserStorage = async (targetPage) => {
    assert.deepEqual(await targetPage.evaluate(async () => ({
      localStorage: Object.keys(localStorage),
      sessionStorage: Object.keys(sessionStorage),
      indexedDB: (await indexedDB.databases()).map((database) => database.name),
      caches: await caches.keys(),
    })), {
      localStorage: [],
      sessionStorage: [],
      indexedDB: [],
      caches: [],
    });
    assert.deepEqual(await context.cookies(), []);
  };
  await storagePage.goto(base);
  await storagePage.locator("#add-pc").click();
  await storagePage.locator("#pc-name").fill("Virtual Test Mac");
  await storagePage.locator("#manual-fields summary").click();
  await storagePage.locator("#room").fill("a".repeat(32));
  await storagePage.locator("#token").fill("b".repeat(64));
  await storagePage.locator("#save-pc").click();
  assert.equal(await storagePage.locator(".pc-card").count(), 1);
  await assertNoPersistentBrowserStorage(storagePage);
  await until(async () =>
    (await storagePage.locator("#room").inputValue()) === "" &&
    (await storagePage.locator("#token").inputValue()) === "",
  "manual credential inputs cleared after dialog close");
  await storagePage.reload();
  assert.equal(await storagePage.locator(".pc-card").count(), 0);
  assert.equal(await storagePage.locator("#pc-count").textContent(), "0");

  await storagePage.locator("#add-pc").click();
  await storagePage.locator("#pc-name").fill("Link Test Mac");
  await storagePage.locator("#session-link").fill(`${base}/#room=${"c".repeat(32)}&token=${"d".repeat(64)}`);
  await storagePage.locator("#save-pc").click();
  assert.equal(await storagePage.locator(".pc-card").count(), 1);
  await assertNoPersistentBrowserStorage(storagePage);
  await until(async () =>
    (await storagePage.locator("#session-link").inputValue()) === "",
  "session-link input cleared after dialog close");
  assert(!storagePage.url().includes("d".repeat(64)));
  await storagePage.reload();
  assert.equal(await storagePage.locator(".pc-card").count(), 0);

  const hashPage = await context.newPage();
  const hashPageErrors = [];
  hashPage.on("pageerror", (error) => hashPageErrors.push(error.message));
  const hashRoom = "e".repeat(32);
  const hashToken = "f".repeat(64);
  await hashPage.goto(`${base}/?before=1`);
  await hashPage.goto(`${base}/index.html#room=${hashRoom}&token=${hashToken}`);
  assert.equal(await hashPage.locator(".pc-card").count(), 1);
  assert.equal(new URL(hashPage.url()).hash, "");
  assert(!hashPage.url().includes(hashRoom));
  assert(!hashPage.url().includes(hashToken));
  await assertNoPersistentBrowserStorage(hashPage);
  await hashPage.reload();
  assert.equal(await hashPage.locator(".pc-card").count(), 0);
  await hashPage.goBack();
  assert(!hashPage.url().includes(hashRoom));
  assert(!hashPage.url().includes(hashToken));
  await hashPage.goForward();
  assert(!hashPage.url().includes(hashRoom));
  assert(!hashPage.url().includes(hashToken));
  assert.deepEqual(hashPageErrors, []);
  await hashPage.close();
  assert.deepEqual(storagePageErrors, []);
  await storagePage.close();
  console.log("Manual, session-link, and hash credentials stay out of browser storage, cookies, and history.");

  const page = await context.newPage();
  testPage = page;
  page.on("websocket", (socket) => {
    for (const direction of ["framereceived", "framesent"]) {
      socket.on(direction, (frame) => {
        try {
          const message = JSON.parse(frame.payload);
          if (direction === "framereceived" && message.type === "ready") {
            const turn = message.iceServers?.find((server) =>
              (Array.isArray(server.urls) ? server.urls : [server.urls]).some(
                (url) => typeof url === "string" && /^turns?:/.test(url),
              ),
            );
            if (typeof turn?.username === "string") {
              turnCredentialFingerprints.push(
                createHash("sha256").update(turn.username).digest("hex"),
              );
            }
          }
          const sdpLines = message.sdp?.split("\r\n");
          // Keep TURN usernames only as SHA-256 fingerprints; never retain raw tokens,
          // credentials or SDP bodies.
          signalEvents.push({
            direction,
            type: message.type,
            observedAt: Date.now(),
            viewerMissingHost:
              direction === "framereceived" &&
              message.type === "error" &&
              message.message === "authentication failed",
            sdpBytes: message.sdp?.length,
            candidateCount: sdpLines?.filter((line) =>
              line.startsWith("a=candidate:"),
            ).length,
            sdpMeta: sdpLines?.filter((line) =>
              /^(m=|a=mid|a=group|a=inactive|a=recvonly|a=sendonly)/.test(line),
            ),
            sessionPresent: Boolean(message.session),
          });
        } catch {
          /* Ignore non-JSON diagnostic frames. */
        }
      });
    }
  });
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await page.goto(`${base}/#room=${room}&token=${token}`);
  await page.waitForFunction(() => location.hash === "");
  await page.screenshot({
    path: join(artifacts, "viewer-ready.png"),
    fullPage: true,
  });
  await page.locator("#connect").click();
  await waitForVideo(page);
  await page.waitForFunction(() => {
    const button = document.querySelector("#audio-toggle");
    return button && !button.disabled && button.textContent === "소리 켜기" &&
      document.querySelector("#remote-video")?.srcObject?.getAudioTracks?.().length === 1;
  }, null, { timeout: 15000 });
  const audioVideoStreamIDs = await page.evaluate(() => {
    const tracks = window.__testTracks;
    return {
      audio: tracks.find((track) => track.kind === "audio")?.streamIds?.[0],
      video: tracks.find((track) => track.kind === "video")?.streamIds?.[0],
    };
  });
  assert.ok(audioVideoStreamIDs.audio && audioVideoStreamIDs.audio === audioVideoStreamIDs.video,
    "audio and video tracks share a WebRTC media stream for synchronized playback");
  await page.locator("#audio-toggle").click();
  await waitForAudio(page);
  await page.evaluate(async () => {
    const video = document.querySelector("#remote-video");
    const context = new AudioContext();
    const source = context.createMediaStreamSource(new MediaStream([video.srcObject.getAudioTracks()[0]]));
    const analyser = context.createAnalyser();
    const silentMonitor = context.createGain();
    analyser.fftSize = 2048;
    silentMonitor.gain.value = 0;
    source.connect(analyser);
    analyser.connect(silentMonitor);
    silentMonitor.connect(context.destination);
    await context.resume();
    window.__audioProbe = { context, analyser, silentMonitor };
  });
  await until(async () => page.evaluate(() => {
    const analyser = window.__audioProbe?.analyser;
    if (!analyser) return false;
    const samples = new Float32Array(analyser.fftSize);
    analyser.getFloatTimeDomainData(samples);
    const rms = Math.sqrt(samples.reduce((sum, value) => sum + value * value, 0) / samples.length);
    return rms > 0.002;
  }), "decoded synthetic audio reaches the viewer track through a silent monitor");
  await page.locator("#audio-toggle").click();
  await page.waitForFunction(() => document.querySelector("#remote-video")?.muted === true &&
    document.querySelector("#audio-toggle")?.textContent === "소리 켜기");
  await page.locator("#audio-toggle").click();
  await writeHostCommand(host, { type: "audio-state", available: true, enabled: false });
  await page.waitForFunction(() => document.querySelector("#remote-video")?.muted === true &&
    document.querySelector("#audio-toggle")?.textContent === "호스트 음소거");
  await until(() => page.evaluate(() => {
    const analyser = window.__audioProbe?.analyser;
    if (!analyser) return false;
    const samples = new Float32Array(analyser.fftSize);
    analyser.getFloatTimeDomainData(samples);
    const rms = Math.sqrt(samples.reduce((sum, value) => sum + value * value, 0) / samples.length);
    return rms < 0.0005;
  }), "host mute sends silence over the audio track");
  await writeHostCommand(host, { type: "audio-state", available: true, enabled: true });
  await page.waitForFunction(() => document.querySelector("#remote-video")?.muted === false &&
    document.querySelector("#audio-toggle")?.textContent === "소리 끄기");
  await until(() => page.evaluate(() => {
    const analyser = window.__audioProbe?.analyser;
    if (!analyser) return false;
    const samples = new Float32Array(analyser.fftSize);
    analyser.getFloatTimeDomainData(samples);
    const rms = Math.sqrt(samples.reduce((sum, value) => sum + value * value, 0) / samples.length);
    return rms > 0.002;
  }), "host audio resumes after unmute");

  if (forceTURN && shortTurnCredentialTTL) {
    for (let cycle = 0; cycle < shortTurnRenewalCycles; cycle += 1) {
      await page.waitForFunction(
        () => Number.isSafeInteger(window.__testTurnRenewal?.token),
        null,
        { timeout: 10000 },
      );
      const renewalTimer = await page.evaluate(() => ({
        token: window.__testTurnRenewal.token,
        delay: window.__testTurnRenewal.delay,
        expectedRenewalDelay: window.__testTurnRenewal.expectedRenewalDelay,
        credentialExpirySeconds: window.__testTurnRenewal.credentialExpirySeconds,
        peerIndex: window.__testTurnRenewal.peerIndex,
        peerCount: window.__testPeers.length,
      }));
      const peersBeforeRenewal = renewalTimer.peerCount;
      const hostConnectionsBeforeRenewal = events.filter(
        (event) => event.type === "status" && event.state === "connected",
      ).length;
      const credentialsBeforeRenewal = turnCredentialFingerprints.length;
      const previousCredential = turnCredentialFingerprints.at(-1);
      const scheduledDelay = renewalTimer.delay;
      assert.ok(
        scheduledDelay > 0 && scheduledDelay < 60_000,
        "short-lived TURN credentials schedule renewal before the one-minute expiry",
      );
      assert.ok(
        Math.abs(scheduledDelay - renewalTimer.expectedRenewalDelay) <= 25,
        "captured timer matches the delay computed from TURN credential expiry",
      );
      assert.equal(
        renewalTimer.peerIndex,
        peersBeforeRenewal - 1,
        "captured TURN expiry timer belongs to the current peer",
      );
      assert.ok(
        renewalTimer.credentialExpirySeconds * 1000 > Date.now(),
        "captured TURN expiry timer belongs to a current credential",
      );
      const timerWaitStarted = Date.now();
      await page.waitForFunction(
        (token) => window.__testTurnRenewalFiredToken === token,
        renewalTimer.token,
        { timeout: 90_000 },
      );
      const timerWaitElapsed = Date.now() - timerWaitStarted;
      assert.ok(
        timerWaitElapsed >= scheduledDelay - 2000,
        "natural browser renewal timer is not accelerated by the E2E harness",
      );
      await page.waitForFunction(
        ({ token, replacementPeerIndex }) =>
          document.body.dataset.state === "connected" &&
          window.__testTurnRenewalPeerEvents.some(
            (event) => event.token === token && event.peerIndex === replacementPeerIndex,
          ) &&
          window.__testPeers[replacementPeerIndex]?.connectionState === "connected",
        { token: renewalTimer.token, replacementPeerIndex: peersBeforeRenewal },
        { timeout: 30000 },
      );
      await page.waitForFunction(
        (previousPeerIndex) =>
          window.__testPeers[previousPeerIndex]?.connectionState === "closed",
        peersBeforeRenewal - 1,
        { timeout: 5000 },
      );
      await waitForVideo(page);
      await waitForAudio(page);
      turnCredentialRenewalFrames = await waitForDecodedFrames(
        page,
        10,
        peersBeforeRenewal,
      );
      await until(
        () =>
          events.filter((event) => event.type === "status" && event.state === "connected")
            .length > hostConnectionsBeforeRenewal,
        `host renegotiates after automatic short-TTL TURN renewal ${cycle + 1}`,
      );
      await until(
        () => turnCredentialFingerprints.length > credentialsBeforeRenewal,
        `viewer receives fresh credentials after short-TTL renewal ${cycle + 1}`,
      );
      const renewedCredential = turnCredentialFingerprints.at(-1);
      assert.notEqual(
        renewedCredential,
        previousCredential,
        `automatic short-TTL renewal ${cycle + 1} replaces the TURN credentials`,
      );
      assert.deepEqual(await selectedCandidate(page), { local: "relay", remote: "relay" });
      turnCredentialRenewalResults.push({
        cycle: cycle + 1,
        timerToken: renewalTimer.token,
        scheduledDelayMs: scheduledDelay,
        timerWaitElapsedMs: timerWaitElapsed,
        decodedFrames: turnCredentialRenewalFrames,
      });
    }
  }

  const secondaryVideo = page.locator('.remote-screen-tile[data-screen="1"] video');
  await secondaryVideo.waitFor({ state: "visible" });
  await page.waitForFunction(() => {
    const screen = document.querySelector('.remote-screen-tile[data-screen="1"] video');
    return screen?.videoWidth === 640 && screen.videoHeight === 360 &&
      screen.getVideoPlaybackQuality().totalVideoFrames >= 5;
  });
  const negotiatedPeerCount = await page.evaluate(() => window.__testPeers.length);
  const negotiatedTransceiverCount = await page.evaluate(() => window.__testPeers[0].getTransceivers().length);
  const removeSecondScreen = [
    { index: 0, name: "Synthetic primary", width: 1280, height: 720 },
  ];
  writeHostPipeCommand({ type: "screens", screens: removeSecondScreen });
  await page.waitForFunction(() =>
    document.querySelector('.remote-screen-tile[data-screen="1"]')?.hidden === true);
  assert.equal(await page.evaluate(() => window.__testPeers.length), negotiatedPeerCount,
    "removing a selected screen keeps the negotiated session active");
  assert.equal(await page.evaluate(() => window.__testPeers[0].getTransceivers().length), negotiatedTransceiverCount);
  writeHostPipeCommand({ type: "screens", screens: [
    ...removeSecondScreen,
    { index: 1, name: "Synthetic secondary", width: 640, height: 360 },
  ] });
  await page.waitForFunction(() =>
    document.querySelector('.remote-screen-tile[data-screen="1"]')?.hidden === false);
  assert.equal(await page.evaluate(() => window.__testPeers.length), negotiatedPeerCount,
    "adding a pre-negotiated screen keeps the negotiated session active");
  assert.equal(await page.evaluate(() => window.__testPeers[0].getTransceivers().length), negotiatedTransceiverCount);

  const video = page.locator("#remote-video");
  const initialPointers = events.filter((e) => e.type === "pointer").length;
  await video.click();
  await sleep(150);
  assert.equal(
    events.filter((e) => e.type === "pointer").length,
    initialPointers,
    "viewer must start view-only",
  );
  await page.locator("#control-toggle").check();
  let resizeIndex = resizeRequests.length;
  await page.setViewportSize({ width: 480, height: 900 });
  await until(
    () => resizeRequests.slice(resizeIndex).some((event) => (event.screen ?? 0) === 0 && event.width < 500),
    "viewer sends a bounded resize request after the stage shrinks",
  );
  await page.waitForFunction(() => {
    const video = document.querySelector("#remote-video");
    return video.videoWidth === 640 && video.videoHeight === 360;
  });
  resizeIndex = resizeRequests.length;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await until(
    () => resizeRequests.slice(resizeIndex).some((event) => (event.screen ?? 0) === 0 && event.width >= 500),
    "viewer sends a larger resize request after the stage grows",
  );
  await page.waitForFunction(() => {
    const video = document.querySelector("#remote-video");
    return video.videoWidth === 1280 && video.videoHeight === 720;
  });
  const mappedPoint = await video.evaluate((video) => {
    const rect = video.getBoundingClientRect();
    const scale = Math.min(rect.width / video.videoWidth, rect.height / video.videoHeight);
    const width = video.videoWidth * scale;
    const height = video.videoHeight * scale;
    return {
      x: rect.left + (rect.width - width) / 2 + width * 0.25,
      y: rect.top + (rect.height - height) / 2 + height * 0.65,
    };
  });
  await page.mouse.move(mappedPoint.x, mappedPoint.y);
  await until(
    () => events.some((event) => event.type === "pointer" && event.action === "move" &&
      Math.abs(event.x - 0.25) < 0.03 && Math.abs(event.y - 0.65) < 0.03),
    "pointer mapping follows the new decoded video size",
  );
  const screenOneBox = await secondaryVideo.boundingBox();
  assert.ok(screenOneBox);
  await page.mouse.click(screenOneBox.x + screenOneBox.width * 0.4, screenOneBox.y + screenOneBox.height * 0.6);
  await until(() => events.some((event) => event.type === "pointer" && event.screen === 1 && event.action === "down"),
    "input is tagged for the second screen");
  await page.locator("#session-options > summary").click();
  const clipboardText = "virtual clipboard 가\nline two";
  await page.evaluate((text) => {
    window.__testClipboard.text = text;
  }, clipboardText);
  await page.locator("#paste-clipboard").click();
  await until(
    () =>
      events.some(
        (event) => event.type === "clipboard-set" && event.text === clipboardText,
      ),
    "browser clipboard text reaches the host data channel",
  );
  const clipboardBoundary = "x".repeat(8 * 1024);
  await page.evaluate((text) => {
    window.__testClipboard.text = text;
  }, clipboardBoundary);
  await page.locator("#paste-clipboard").click();
  await until(
    () =>
      events.some(
        (event) => event.type === "clipboard-set" && event.text === clipboardBoundary,
      ),
    "8 KiB browser clipboard reaches the host data channel",
  );
  const clipboardEventsBeforeOversize = events.filter(
    (event) => event.type === "clipboard-set",
  ).length;
  await page.evaluate((text) => {
    window.__testClipboard.text = text;
  }, "x".repeat(8 * 1024 + 1));
  await page.locator("#paste-clipboard").click();
  await until(
    () =>
      page
        .locator("#message")
        .textContent()
        .then((text) => text.includes("너무 깁니다")),
    "oversized clipboard rejection message",
  );
  assert.equal(
    events.filter((event) => event.type === "clipboard-set").length,
    clipboardEventsBeforeOversize,
    "oversized browser clipboard is not sent to the host",
  );
  let clipboardGetEvents = events.filter(
    (event) => event.type === "clipboard-get",
  ).length;
  await page.locator("#copy-clipboard").click();
  await until(
    () =>
      events.filter((event) => event.type === "clipboard-get").length >
      clipboardGetEvents,
    "browser requests the host clipboard",
  );
  const hostClipboardText = "host clipboard 가\nline two";
  await writeHostCommand(host, {
    type: "clipboard-text",
    text: hostClipboardText,
  });
  await until(
    () => page.evaluate(() => window.__testClipboard.text === "host clipboard 가\nline two"),
    "host clipboard text reaches the browser clipboard adapter",
  );
  clipboardGetEvents = events.filter(
    (event) => event.type === "clipboard-get",
  ).length;
  await page.locator("#copy-clipboard").click();
  await until(
    () =>
      events.filter((event) => event.type === "clipboard-get").length >
      clipboardGetEvents,
    "browser requests the host clipboard for the boundary case",
  );
  const hostClipboardBoundary = "y".repeat(8 * 1024);
  await writeHostCommand(host, {
    type: "clipboard-text",
    text: hostClipboardBoundary,
  });
  await until(
    () => page.evaluate((text) => window.__testClipboard.text === text, hostClipboardBoundary),
    "8 KiB host clipboard reaches the browser clipboard adapter",
  );
  await video.click();
  await page.keyboard.press("a");
  await page.mouse.wheel(0, 80);
  await until(
    () =>
      events.some(
        (e) => e.type === "key" && e.code === "KeyA" && e.action === "down",
      ),
    "encrypted data channel keyboard input",
  );
  assert.ok(events.some((e) => e.type === "pointer" && e.action === "down"));
  await until(() => events.some((e) => e.type === "wheel"), "wheel input");
  const releases = events.filter((e) => e.type === "release").length;
  await page.evaluate(() => window.dispatchEvent(new Event("blur")));
  await until(
    () => events.filter((e) => e.type === "release").length > releases,
    "release on blur",
  );
  await sleep(1500);
  const decoded = await video.evaluate((video) => ({
    width: video.videoWidth,
    height: video.videoHeight,
    frames: video.getVideoPlaybackQuality().totalVideoFrames,
  }));
  assert.deepEqual({ width: decoded.width, height: decoded.height }, { width: 1280, height: 720 });
  assert.ok(decoded.frames > 10);
  const correlatedFrames = await page.evaluate(() =>
    window.__aerodeskDiagnostics().events.filter(
      (event) =>
        event.type === "video-frame" &&
        Number.isInteger(event.rtpTimestamp) &&
        Number.isSafeInteger(event.frameId) &&
        event.frameCorrelationMatched === true,
    ).length,
  );
  assert.ok(correlatedFrames > 0, "viewer callback RTP timestamps map to host frame IDs");
  const correlatedScreens = await page.evaluate(() => {
    const counts = new Map();
    for (const event of window.__aerodeskDiagnostics().events) {
      if (event.type === "video-frame" && Number.isSafeInteger(event.frameId) && event.frameCorrelationMatched === true)
        counts.set(event.screen, (counts.get(event.screen) || 0) + 1);
    }
    return Object.fromEntries(counts);
  });
  assert.ok(correlatedScreens[0] > 0 && correlatedScreens[1] > 0,
    "both synthetic screen tracks retain independent frame correlation");
  const candidate = await selectedCandidate(page);
  assert.ok(candidate, "selected ICE candidate pair exists");
  if (forceTURN)
    assert.deepEqual(candidate, { local: "relay", remote: "relay" });
  if (externalTurnURL) {
    const details = await selectedCandidateDetails(page);
    assert.equal(details?.local, "relay", "external coturn test uses a TURN relay candidate");
    assert.equal(details?.relayProtocol, externalTurnTransport, "selected relay protocol matches TURN transport");
    assert.equal(details?.url, externalTurnURL);
  }
  await page.screenshot({
    path: join(artifacts, "viewer-connected.png"),
    fullPage: true,
  });
  const beforeDisconnect = events.length;
  await page.locator("#disconnect").click();
  await until(
    () =>
      events.slice(beforeDisconnect).some((e) => e.type === "release") &&
      events
        .slice(beforeDisconnect)
        .some((e) => e.type === "status" && e.state === "ready"),
    "disconnect",
  );
  assert.equal(await page.locator("#paste-clipboard").isDisabled(), true);
  assert.equal(await page.locator("#copy-clipboard").isDisabled(), true);
  await page.locator("#connect").click();
  await waitForVideo(page);
  await waitForAudio(page);

  const peersBeforeRecovery = await page.evaluate(() => window.__testPeers.length);
  const hostConnectionsBeforeRecovery = events.filter(
    (event) => event.type === "status" && event.state === "connected",
  ).length;
  const hostReadyBeforeRecovery = events.filter(
    (event) => event.type === "status" && event.state === "ready",
  ).length;
  const controlToggle = page.locator("#control-toggle");
  if (!(await controlToggle.isChecked())) await controlToggle.check();
  await video.click();
  const inputEventsBeforeRecovery = events.length;
  await page.keyboard.down("b");
  await until(
    () =>
      events.slice(inputEventsBeforeRecovery).some(
        (event) =>
          event.type === "key" &&
          event.code === "KeyB" &&
          event.action === "down",
      ),
    "host receives a held key before signaling interruption",
  );
  const releaseProbeID = 987654321;
  await page.evaluate((telemetryId) => {
    const channel = window.__testChannels.at(-1);
    if (!channel || channel.readyState !== "open")
      throw new Error("active control data channel was not found");
    const originalSend = channel.send;
    const send = originalSend.bind(channel);
    const probe = { telemetryId, patched: false, tagged: false };
    window.__testReleaseProbe = probe;
    let marked = false;
    const wrappedSend = (payload) => {
      if (!marked && typeof payload === "string") {
        const message = JSON.parse(payload);
        if (message.type === "release") {
          message.telemetryId = telemetryId;
          marked = true;
          const result = send(JSON.stringify(message));
          probe.tagged = true;
          probe.readyStateAtSend = channel.readyState;
          return result;
        }
      }
      return send(payload);
    };
    channel.send = wrappedSend;
    probe.patched = channel.send === wrappedSend && channel.send !== originalSend;
  }, releaseProbeID);
  const recoveryEventStart = events.length;
  const turnCredentialsBeforeRecovery = turnCredentialFingerprints.length;
  const previousTurnCredential = turnCredentialFingerprints.at(-1);
  await page.evaluate(() => {
    const socket = window.__testSockets.at(-1);
    if (!socket || socket.readyState !== WebSocket.OPEN)
      throw new Error("active signaling socket was not found");
    socket.close(1000, "virtual signaling interruption");
  });
  await page.waitForFunction(
    () => document.body.dataset.state === "recovering",
    null,
    { timeout: 5000 },
  );
  await page.waitForFunction(
    () => window.__testReleaseProbe?.tagged === true,
    null,
    { timeout: 5000 },
  );
  const releaseProbe = await page.evaluate(() => window.__testReleaseProbe);
  assert.equal(releaseProbe.readyStateAtSend, "open");
  await until(
    () =>
      events.filter((event) => event.type === "status" && event.state === "ready")
        .length > hostReadyBeforeRecovery,
    "host releases the interrupted signaling session",
  );
  await until(
    () =>
      events.some(
        (event, index) =>
          index >= recoveryEventStart &&
          event.type === "release" &&
          event.telemetryId === undefined,
      ),
    "host teardown releases input after signaling interruption",
  );
  const viewerReleaseDelivered = events.some(
    (event) =>
      event.type === "release" && event.telemetryId === releaseProbeID,
  );
  await page.waitForFunction(
    (previousPeers) =>
      document.body.dataset.state === "connected" &&
      window.__testPeers.length > previousPeers,
    peersBeforeRecovery,
    { timeout: 25000 },
  );
  await waitForVideo(page);
  await waitForAudio(page);
  const recoveryFrames = await waitForDecodedFrames(page);
  await until(
    () =>
      events.filter((event) => event.type === "status" && event.state === "connected")
        .length > hostConnectionsBeforeRecovery,
    "host renegotiates after viewer signaling recovery",
  );
  await page.keyboard.up("b");
  assert.equal(
    await controlToggle.isChecked(),
    false,
    "remote control is disabled after signaling recovery",
  );
  let turnCredentialsRefreshed = null;
  if (forceTURN) {
    await until(
      () => turnCredentialFingerprints.length > turnCredentialsBeforeRecovery,
      "viewer receives refreshed TURN credentials",
    );
    assert.notEqual(
      turnCredentialFingerprints.at(-1),
      previousTurnCredential,
      "TURN credentials change when the viewer rejoins",
    );
    const recoveredCandidate = await selectedCandidate(page);
    assert.deepEqual(recoveredCandidate, { local: "relay", remote: "relay" });
    turnCredentialsRefreshed = true;
  }
  const peersBeforeWebSocketError = await page.evaluate(
    () => window.__testPeers.length,
  );
  const hostConnectionsBeforeWebSocketError = events.filter(
    (event) => event.type === "status" && event.state === "connected",
  ).length;
  await page.evaluate(() => {
    const socket = window.__testSockets.at(-1);
    if (!socket || socket.readyState !== WebSocket.OPEN)
      throw new Error("active signaling socket was not found");
    if (typeof socket.onerror !== "function")
      throw new Error("signaling error handler was not installed");
    socket.onerror(new Event("error"));
    socket.close(1000, "virtual signaling error");
  });
  await page.waitForFunction(
    () => document.body.dataset.state === "recovering",
    null,
    { timeout: 5000 },
  );
  await page.waitForFunction(
    (previousPeers) =>
      document.body.dataset.state === "connected" &&
      window.__testPeers.length > previousPeers,
    peersBeforeWebSocketError,
    { timeout: 25000 },
  );
  await waitForVideo(page);
  const webSocketErrorRecoveryFrames = await waitForDecodedFrames(page);
  await until(
    () =>
      events.filter((event) => event.type === "status" && event.state === "connected")
        .length > hostConnectionsBeforeWebSocketError,
    "host renegotiates after an established signaling WebSocket error",
  );
  if (forceTURN)
    assert.deepEqual(await selectedCandidate(page), {
      local: "relay",
      remote: "relay",
    });
  assert.equal(
    await controlToggle.isChecked(),
    false,
    "remote control remains disabled after signaling error recovery",
  );
  let suspendedHostRecoveryFrames = null;
  let suspendedHostRecoveryAudio = null;
  if (process.platform === "linux") {
    const peersBeforeSuspend = await page.evaluate(() => window.__testPeers.length);
    const hostReadyBeforeSuspend = events.filter(
      (event) => event.type === "status" && event.state === "ready",
    ).length;
    const hostConnectionsBeforeSuspend = events.filter(
      (event) => event.type === "status" && event.state === "connected",
    ).length;
    const signalEventsBeforeSuspend = signalEvents.length;
    const hostCredentialCountBeforeSuspend = turnCredentialFingerprints.length;
    const previousHostCredential = turnCredentialFingerprints.at(-1);
    assert.ok(host.kill("SIGSTOP"), "host process enters virtual suspend");
    try {
      await waitForStoppedProcess(host, "host process reaches SIGSTOP state");
      hostGateProxy.pause();
      await page.waitForFunction(
        () => document.body.dataset.state === "recovering",
        null,
        { timeout: 10000 },
      );
      await until(
        () =>
          signalEvents.slice(signalEventsBeforeSuspend).some(
            (event) => event.direction === "framesent" && event.type === "hello",
          ),
        "viewer retries signaling while host process is suspended",
      );
      await until(
        () =>
          signalEvents.slice(signalEventsBeforeSuspend).some(
            (event) => event.viewerMissingHost,
          ),
        "relay confirms viewer retried before host re-authentication",
      );
      await waitForStoppedProcess(host, "host remains stopped through viewer retry");
      assert.equal(host.exitCode, null, "host process remains suspended, not exited");
    } finally {
      hostGateProxy.resume();
      if (host.exitCode === null && host.signalCode === null) host.kill("SIGCONT");
    }
    await page.waitForFunction(
      (previousPeers) =>
        document.body.dataset.state === "connected" &&
        window.__testPeers.length > previousPeers,
      peersBeforeSuspend,
      { timeout: 25000 },
    );
    await waitForVideo(page);
    await waitForAudio(page);
    suspendedHostRecoveryAudio = await waitForDecodedAudio(page, peersBeforeSuspend);
    suspendedHostRecoveryFrames = await waitForDecodedFrames(page);
    await until(
      () => events.filter(
        (event) => event.type === "status" && event.state === "ready",
      ).length > hostReadyBeforeSuspend,
      "host re-authenticates after virtual suspend and signaling network loss",
    );
    await until(
      () => events.filter(
        (event) => event.type === "status" && event.state === "connected",
      ).length > hostConnectionsBeforeSuspend,
      "host renegotiates after virtual suspend and signaling network loss",
    );
    if (forceTURN) {
      await until(
        () => turnCredentialFingerprints.length > hostCredentialCountBeforeSuspend,
        "TURN credentials are reissued after virtual suspend recovery",
      );
      assert.notEqual(
        turnCredentialFingerprints.at(-1),
        previousHostCredential,
        "virtual suspend recovery uses fresh TURN credentials",
      );
      assert.deepEqual(await selectedCandidate(page), { local: "relay", remote: "relay" });
    } else {
      const directCandidate = await selectedCandidate(page);
      assert.ok(
        directCandidate &&
          directCandidate.local !== "relay" &&
          directCandidate.remote !== "relay",
        "direct recovery does not select a relayed ICE candidate",
      );
    }
    assert.equal(
      await controlToggle.isChecked(),
      false,
      "remote control remains disabled after virtual suspend recovery",
    );
  }
  const peersBeforeRelayRestart = await page.evaluate(
    () => window.__testPeers.length,
  );
  const hostConnectionsBeforeRelayRestart = events.filter(
    (event) => event.type === "status" && event.state === "connected",
  ).length;
  const hostReadyBeforeRelayRestart = events.filter(
    (event) => event.type === "status" && event.state === "ready",
  ).length;
  const hostDisconnectsBeforeRelayRestart = events.filter(
    (event) => event.type === "status" && event.state === "disconnected",
  ).length;
  const turnCredentialsBeforeRestart = turnCredentialFingerprints.length;
  const previousTurnCredentialBeforeRestart = turnCredentialFingerprints.at(-1);
  const previousRelay = relay;
  await page.evaluate(() => {
    window.__testHoldNextRecoveryTimer = true;
  });
  previousRelay.kill("SIGTERM");
  await until(
    () => previousRelay.exitCode !== null || previousRelay.signalCode !== null,
    "local relay shutdown",
    5000,
  );
  await page.waitForFunction(
    () =>
      document.body.dataset.state === "recovering" &&
      window.__testHeldRecoveryTimer !== null,
    null,
    { timeout: 10000 },
  );
  await until(
    () =>
      events.filter(
        (event) => event.type === "status" && event.state === "disconnected",
      ).length > hostDisconnectsBeforeRelayRestart,
    "host observes the relay outage before viewer retry",
  );
  const relayOutageEvent = events
    .filter((event) => event.type === "status" && event.state === "disconnected")
    .at(-1);
  hostGateProxy.pause();
  relay = start(relayArgs, relayEnv);
  await until(async () => {
    try {
      return (await fetch(base)).ok;
    } catch {
      return false;
    }
  }, "restarted relay HTTP listener");
  await page.evaluate(() => window.__testReleaseHeldRecoveryTimer());
  await until(
    () =>
      signalEvents.filter(
        (event) =>
          event.viewerMissingHost && event.observedAt > relayOutageEvent.observedAt,
      ).length > 0,
    "viewer registers first and receives a transient missing-host error",
  );
  const viewerFirstRelayError = signalEvents.find(
    (event) =>
      event.viewerMissingHost && event.observedAt > relayOutageEvent.observedAt,
  );
  assert.equal(viewerFirstRelayError.direction, "framereceived");
  hostGateProxy.resume();
  assert.equal(
    events.some(
      (event) =>
        event.type === "status" &&
        event.state === "ready" &&
        event.observedAt > relayOutageEvent.observedAt &&
        event.observedAt <= viewerFirstRelayError.observedAt,
    ),
    false,
    "viewer retry reaches the relay before host re-authentication",
  );
  await until(
    () =>
      events.filter((event) => event.type === "status" && event.state === "ready")
        .length > hostReadyBeforeRelayRestart,
    "host re-authenticates after active-session relay restart",
  );
  const hostReauthenticatedAfterViewerError = events.find(
    (event) =>
      event.type === "status" &&
      event.state === "ready" &&
      event.observedAt > viewerFirstRelayError.observedAt,
  );
  assert.ok(
    hostReauthenticatedAfterViewerError,
    "host re-authenticates after the viewer's transient registration error",
  );
  await page.waitForFunction(
    (previousPeers) =>
      document.body.dataset.state === "connected" &&
      window.__testPeers.length > previousPeers,
    peersBeforeRelayRestart,
    { timeout: 25000 },
  );
  await waitForVideo(page);
  const relayRestartFrames = await waitForDecodedFrames(page);
  await until(
    () =>
      events.filter((event) => event.type === "status" && event.state === "connected")
        .length > hostConnectionsBeforeRelayRestart,
    "host renegotiates after active-session relay restart",
  );
  const restartCandidate = await selectedCandidate(page);
  assert.ok(restartCandidate, "ICE pair is selected after active-session relay restart");
  if (forceTURN) {
    assert.deepEqual(restartCandidate, { local: "relay", remote: "relay" });
    await until(
      () => turnCredentialFingerprints.length > turnCredentialsBeforeRestart,
      "TURN credentials are reissued after relay restart",
    );
    assert.notEqual(
      turnCredentialFingerprints.at(-1),
      previousTurnCredentialBeforeRestart,
      "TURN credentials change after relay restart",
    );
  } else {
    assert.deepEqual(restartCandidate, { local: "host", remote: "host" });
  }
  let turnRestartFrames = null;
  if (turnFixture) {
    const peersBeforeTurnRestart = await page.evaluate(
      () => window.__testPeers.length,
    );
    const hostConnectionsBeforeTurnRestart = events.filter(
      (event) => event.type === "status" && event.state === "connected",
    ).length;
    const credentialsBeforeTurnRestart = turnCredentialFingerprints.length;
    const previousTurnCredentialBeforeTurnRestart =
      turnCredentialFingerprints.at(-1);
    turnFixture.child.kill("SIGTERM");
    await until(
      () =>
        turnFixture.child.exitCode !== null ||
        turnFixture.child.signalCode !== null,
      "local TURN fixture shutdown",
    );
    await page.waitForFunction(
      () => document.body.dataset.state === "recovering",
      null,
      { timeout: 20000 },
    );
    turnFixture = await startTurnFixture(turnSecret, turnPort);
    await page.waitForFunction(
      (previousPeers) =>
        document.body.dataset.state === "connected" &&
        window.__testPeers.length > previousPeers,
      peersBeforeTurnRestart,
      { timeout: 25000 },
    );
    await waitForVideo(page);
    turnRestartFrames = await waitForDecodedFrames(page);
    await until(
      () =>
        events.filter(
          (event) => event.type === "status" && event.state === "connected",
        ).length > hostConnectionsBeforeTurnRestart,
      "host renegotiates after local TURN fixture restart",
    );
    await until(
      () => turnCredentialFingerprints.length > credentialsBeforeTurnRestart,
      "TURN credentials are reissued after local TURN fixture restart",
    );
    assert.notEqual(
      turnCredentialFingerprints.at(-1),
      previousTurnCredentialBeforeTurnRestart,
      "TURN credentials change after local TURN fixture restart",
    );
    const turnRestartCandidate = await selectedCandidate(page);
    assert.deepEqual(turnRestartCandidate, { local: "relay", remote: "relay" });
  }
  if (forceTURN && !shortTurnCredentialTTL) {
    const peersBeforeDirectRoute = await page.evaluate(() => window.__testPeers.length);
    const scheduledDelay = await page.evaluate(
      () => window.__testTurnRenewal?.delay ?? null,
    );
    assert.ok(scheduledDelay > 0, "viewer schedules renewal before TURN credentials expire");
    await page.evaluate(async () => {
      const pc = window.__testPeers.at(-1);
      const originalGetStats = pc.getStats.bind(pc);
      const report = await originalGetStats();
      const directReport = new Map(
        Array.from(report.values(), (stat) => [stat.id, { ...stat }]),
      );
      for (const stat of directReport.values()) {
        if (stat.type === "candidate-pair") stat.selected = false;
        if (stat.type === "transport") stat.selectedCandidatePairId = "test-direct-pair";
      }
      directReport.set("test-direct-local", {
        id: "test-direct-local", type: "local-candidate", candidateType: "host",
      });
      directReport.set("test-direct-remote", {
        id: "test-direct-remote", type: "remote-candidate", candidateType: "host",
      });
      directReport.set("test-direct-pair", {
        id: "test-direct-pair", type: "candidate-pair", state: "succeeded",
        nominated: true, selected: true,
        localCandidateId: "test-direct-local",
        remoteCandidateId: "test-direct-remote",
      });
      window.__testRestoreTurnStats = () => { pc.getStats = originalGetStats; };
      pc.getStats = async () => directReport;
      window.__testRunTurnRenewal();
    });
    await page.waitForTimeout(1200);
    assert.deepEqual(
      await page.evaluate(() => ({
        state: document.body.dataset.state,
        peers: window.__testPeers.length,
      })),
      { state: "connected", peers: peersBeforeDirectRoute },
      "a stale relay pair does not renew after the active route changes to direct",
    );
    await page.evaluate(() => window.__testRestoreTurnStats());
    await page.waitForFunction(
      () => (window.__testTurnRenewal?.delay ?? 0) > 0,
      null,
      { timeout: 5000 },
    );

    const peersBeforeRenewal = await page.evaluate(() => window.__testPeers.length);
    const hostConnectionsBeforeRenewal = events.filter(
      (event) => event.type === "status" && event.state === "connected",
    ).length;
    const credentialsBeforeRenewal = turnCredentialFingerprints.length;
    const previousCredential = turnCredentialFingerprints.at(-1);
    await page.evaluate(() => window.__testAccelerateTurnRenewal());
    await page.waitForFunction(
      () => window.__testTurnRenewalFired,
      null,
      { timeout: 5000 },
    );
    await page.waitForFunction(
      (previousPeers) =>
        document.body.dataset.state === "connected" &&
        window.__testPeers.length > previousPeers,
      peersBeforeRenewal,
      { timeout: 25000 },
    );
    await waitForVideo(page);
    await waitForAudio(page);
    turnCredentialRenewalFrames = await waitForDecodedFrames(page, 10);
    await until(
      () =>
        events.filter((event) => event.type === "status" && event.state === "connected")
          .length > hostConnectionsBeforeRenewal,
      "host renegotiates after planned TURN credential renewal",
    );
    await until(
      () => turnCredentialFingerprints.length > credentialsBeforeRenewal,
      "viewer receives credentials after planned TURN renewal",
    );
    assert.notEqual(
      turnCredentialFingerprints.at(-1),
      previousCredential,
      "planned TURN renewal replaces the credentials",
    );
    assert.deepEqual(await selectedCandidate(page), { local: "relay", remote: "relay" });
  }
  await page.locator("#control-toggle").check();
  await page.locator("#session-options > summary").click();
  let hostClipboardRequests = events.filter(
    (event) => event.type === "clipboard-get",
  ).length;
  await page.locator("#copy-clipboard").click();
  await until(
    () =>
      events.filter((event) => event.type === "clipboard-get").length >
      hostClipboardRequests,
    "browser requests host clipboard before oversized response test",
  );
  const clipboardSentinel = "preserve existing browser clipboard";
  await page.evaluate((text) => {
    window.__testClipboard.text = text;
  }, clipboardSentinel);
  await writeHostCommand(host, {
    type: "clipboard-text",
    text: "z".repeat(8 * 1024 + 1),
  });
  await until(
    () => host.exitCode !== null || host.signalCode !== null,
    "host rejects an oversized clipboard command",
  );
  assert.equal(host.exitCode, 1, "invalid host clipboard command fails closed");
  await sleep(100);
  assert.equal(
    await page.evaluate(() => window.__testClipboard.text),
    clipboardSentinel,
    "oversized host clipboard command is not forwarded to the browser",
  );

  const mobile = await context.newPage();
  await mobile.setViewportSize({ width: 390, height: 844 });
  await mobile.goto(base);
  assert.ok(
    await mobile.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
    "mobile layout has no horizontal overflow",
  );
  await mobile.screenshot({
    path: join(artifacts, "viewer-mobile.png"),
    fullPage: true,
  });
  assert.deepEqual(pageErrors, [], "no browser runtime errors");
  console.log(
    JSON.stringify(
      {
        result: "PASS",
        fixture: "synthetic H.264, not Mac capture",
        path: externalTurnURL
          ? `coturn TURN/${externalTurnTransport.toUpperCase()}${blockDirectUDP ? " with browser direct UDP blocked" : ""}`
          : forceTURN ? "forced local TURN relay" : "direct local connection",
        candidate,
        ...(externalTurnURL ? { turnTransport: await selectedCandidateDetails(page) } : {}),
        automaticRecovery: true,
        viewerReleaseDelivered,
        turnCredentialsRefreshed,
        turnCredentialRenewalFrames,
        turnCredentialRenewalResults,
        suspendedHostRecoveryFrames,
        suspendedHostRecoveryAudio,
        recoveryFrames,
        webSocketErrorRecoveryFrames,
        relayRestartFrames,
        viewerFirstRecovery:
          viewerFirstRelayError.observedAt <
          hostReauthenticatedAfterViewerError.observedAt,
        turnRestartFrames,
        decoded,
        checks: [
          "encrypted WebRTC video decode",
          "synthetic 48 kHz PCM is encoded as Opus and received by the viewer",
          "AudioContext confirms decoded samples on the viewer track through a silent monitor",
          "audio and primary video use the same WebRTC stream ID",
          "viewer starts muted; local mute and host mute/unmute update playback",
          "host mute sends silence and audio resumes after host unmute",
          "audio packets resume after viewer disconnect and signaling recovery",
          "two synthetic screens decode in the same negotiated session",
          "screen add/remove reuses pre-negotiated video transceivers",
          "per-screen input, resize, and RTP frame correlation",
          "viewer RTP timestamps correlate with host frame IDs",
          "view-only default",
          "clipboard text transfer and 8 KiB limits",
          "oversized host clipboard command rejected before browser delivery",
          "clipboard actions disabled after disconnect",
          "keyboard/pointer/wheel",
          "viewer resize switches synthetic H.264 geometry and pointer mapping",
          "release on blur",
          "disconnect/reconnect",
          "automatic recovery after viewer signaling socket closes",
          "automatic recovery after an established signaling WebSocket error",
          ...(suspendedHostRecoveryFrames !== null
            ? [
                "Linux process suspend and loopback signaling loss followed by host/viewer/video recovery",
              ]
            : []),
          ...(suspendedHostRecoveryAudio !== null
            ? ["AudioContext confirms decoded samples from the recovered Linux suspend peer"]
            : []),
          "host teardown releases held input; viewer message delivery tracked separately",
          "viewer retries before host re-authentication after active relay restart",
          "host re-registration gated until viewer retry is observed",
          ...(turnFixture
            ? [
                "viewer recovery after local TURN fixture restart",
              ]
            : []),
          ...(forceTURN
            ? [
                ...(shortTurnCredentialTTL
                  ? []
                  : ["stale relay candidate stats do not trigger renewal after selected direct-pair stats"]),
                shortTurnCredentialTTL
                  ? `${turnCredentialRenewalResults.length} natural one-minute TURN credential renewals recover video with fresh credentials`
                  : "accelerated browser renewal timer fires and recovers video with fresh TURN credentials",
              ]
            : []),
          "mobile layout",
          "no JS runtime errors",
        ],
      },
      null,
      2,
    ),
  );
} catch (error) {
  console.error(error);
  if (testPage) {
    const diagnostics = await testPage
      .evaluate(async () => {
        const video = document.querySelector("#remote-video");
        const pc = window.__testPeers?.at(-1);
        const stats = pc ? Array.from((await pc.getStats()).values()) : [];
        return {
          state: document.body.dataset.state,
          message: document.querySelector("#message")?.textContent,
          width: video?.videoWidth,
          ready: video?.readyState,
          remoteTracks: window.__testTracks,
          screens: Array.from(document.querySelectorAll(".remote-screen-tile")).map((tile) => ({
            screen: tile.dataset.screen, hidden: tile.hidden,
            width: tile.querySelector("video")?.videoWidth,
            ready: tile.querySelector("video")?.readyState,
            currentTime: tile.querySelector("video")?.currentTime,
            paused: tile.querySelector("video")?.paused,
            sourceTracks: tile.querySelector("video")?.srcObject?.getVideoTracks?.().map((track) => ({
              id: track.id, readyState: track.readyState, muted: track.muted,
            })),
            bounds: (() => { const rect = tile.getBoundingClientRect(); return [rect.width, rect.height]; })(),
          })),
          videoFrameTelemetry: window.__aerodeskDiagnostics?.().events.filter((event) => event.type === "video-frame").length,
          channels: window.__testChannels.map((channel) => channel.readyState),
          codecs: RTCRtpReceiver.getCapabilities("video").codecs.map(
            (c) => c.mimeType,
          ),
          connection: pc?.connectionState,
          ice: pc?.iceConnectionState,
          transitions: window.__testStates,
          candidates: window.__testCandidates,
          releaseProbe: window.__testReleaseProbe,
          inbound: stats
            .filter((s) => s.type === "inbound-rtp")
            .map((s) => ({
              packetsReceived: s.packetsReceived,
              bytesReceived: s.bytesReceived,
              framesDecoded: s.framesDecoded,
              keyFramesDecoded: s.keyFramesDecoded,
            })),
        };
      })
      .catch(() => ({ unavailable: true }));
    console.error(JSON.stringify(diagnostics));
  }
  console.error(JSON.stringify(signalEvents));
  console.error(JSON.stringify(hostEvents.filter((event) => event.type === "resize").slice(-10)));
  console.error(
    JSON.stringify(hostEvents.filter((e) => e.type === "status").slice(-10)),
  );
  // Never emit child logs: they may include a secret if an implementation regresses.
  console.error(
    `Child diagnostics captured (${childLogs.length} bytes); not printed to protect credentials.`,
  );
  process.exitCode = 1;
} finally {
  clearInterval(frameTimer);
  clearInterval(audioTimer);
  await browser?.close();
  await hostGateProxy?.close();
  for (const child of processes.reverse()) {
    child.stdin?.end();
    child.kill("SIGTERM");
    await Promise.race([
      new Promise((resolve) => child.once("exit", resolve)),
      sleep(1000),
    ]);
    if (child.exitCode === null) child.kill("SIGKILL");
  }
  await rm(temp, { recursive: true, force: true });
}
