import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { calculateMetrics, isControlMessageWithinLimit, isSupportedKeyCode, keyReleaseEvent, mapPointer, normalizeWheel, parseSessionLink, validateClipboardText, validateSession } from './input.js';
import { recoveryDecision, shouldRetryRelayError } from './recovery.js';
import { createTelemetry, setBoundedMapEntry, summarizeTelemetry } from './telemetry.js';
import { MAX_RESOLUTION_HEIGHT, MAX_RESOLUTION_WIDTH, MIN_RESOLUTION_HEIGHT, MIN_RESOLUTION_WIDTH, resolutionRequest } from './resolution.js';

test('resolution requests use backing pixels and stay inside protocol bounds', () => {
  assert.deepEqual(resolutionRequest(640, 360, 2), { width: 1280, height: 720 });
  assert.deepEqual(resolutionRequest(6000, 3000, 1), { width: 3840, height: 1920 });
  assert.deepEqual(resolutionRequest(100, 100, 1), { width: 320, height: 180 });
  assert.equal(resolutionRequest(0, 100), null);
  assert.equal(resolutionRequest(100, 100, Infinity), null);
});

test('viewer resize bounds match the host protocol', () => {
  const protocol = readFileSync(new URL('../internal/protocol/input.go', import.meta.url), 'utf8');
  for (const [name, expected] of [
    ['MinResizeWidth', MIN_RESOLUTION_WIDTH],
    ['MinResizeHeight', MIN_RESOLUTION_HEIGHT],
    ['MaxResizeWidth', MAX_RESOLUTION_WIDTH],
    ['MaxResizeHeight', MAX_RESOLUTION_HEIGHT],
  ]) {
    const value = protocol.match(new RegExp(`const ${name} = ([0-9_]+)`))?.[1];
    assert.equal(Number(value?.replaceAll('_', '')), expected, name);
  }
});

test('supports only keys understood by both host protocol and native Mac input', () => {
  const protocol = readFileSync(new URL('../internal/protocol/input.go', import.meta.url), 'utf8');
  const backendKeys = new RegExp(protocol.match(/keyPattern = regexp.MustCompile\(`([^`]+)`\)/)[1]);
  const native = readFileSync(new URL('../macos/Sources/AeroDesk/InputController.swift', import.meta.url), 'utf8');
  const nativeMap = native.split('private static let keyCodes:')[1];
  const nativeKeys = new Set([...nativeMap.matchAll(/"([A-Za-z0-9]+)": \d+/g)].map(match => match[1]));
  assert.ok(nativeKeys.size > 100, 'the native physical key map was found');
  for (const code of nativeKeys) assert.equal(isSupportedKeyCode(code), backendKeys.test(code), code);
  for (const code of ['KeyA', 'Digit9', 'F20', 'IntlYen', 'IntlRo', 'MetaLeft', 'NumpadEnter', 'ArrowDown']) {
    assert.equal(isSupportedKeyCode(code), true, code);
  }
  for (const code of ['AudioVolumeUp', 'MediaPlayPause', 'NumLock', 'NumpadComma', 'CapsLock', 'Lang1', 'Lang2', 'F21', 'F24', 'F25', 'Unidentified', '', undefined]) {
    assert.equal(isSupportedKeyCode(code), false, String(code));
  }
});

test('Command keyup releases keys whose keyup Chrome suppressed', () => {
  for (const meta of ['MetaLeft', 'MetaRight']) {
    const held = new Set([meta, 'ShiftLeft', 'KeyA']);
    assert.deepEqual(keyReleaseEvent(held, meta), { type: 'release' });
    assert.equal(held.size, 0);
    assert.equal(keyReleaseEvent(held, 'KeyA'), null, 'a late keyup is harmless');
    held.add('KeyB');
    assert.deepEqual(keyReleaseEvent(held, 'KeyB'), { type: 'key', action: 'up', code: 'KeyB' });
    assert.equal(held.size, 0);
  }
});

test('regular keyup preserves other held keys and ignores unrelated keys', () => {
  const held = new Set(['ControlLeft', 'KeyC']);
  assert.equal(keyReleaseEvent(held, 'AudioVolumeUp'), null);
  assert.deepEqual(keyReleaseEvent(held, 'KeyC'), { type: 'key', action: 'up', code: 'KeyC' });
  assert.deepEqual([...held], ['ControlLeft']);
  assert.equal(keyReleaseEvent(new Set(), 'MetaLeft'), null);
});

test('contains video coordinates and rejects letterbox bars', () => {
  const rect = { left: 50, top: 20, width: 1000, height: 800 };
  assert.deepEqual(mapPointer(550, 420, rect, 1920, 1080), { x: 0.5, y: 0.5 });
  assert.equal(mapPointer(100, 30, rect, 1920, 1080), null);
  assert.deepEqual(mapPointer(-50, 1200, rect, 1920, 1080, true), { x: 0, y: 1 });
  assert.equal(mapPointer(100, 100, rect, 0, 1080), null);
});

test('portrait video letterboxes horizontally', () => {
  const rect = { left: 0, top: 0, width: 800, height: 600 };
  assert.equal(mapPointer(100, 300, rect, 1080, 1920), null);
  assert.deepEqual(mapPointer(400, 300, rect, 1080, 1920), { x: 0.5, y: 0.5 });
});

test('parses fragment credentials without permitting origin confusion', () => {
  const room = 'a'.repeat(32), token = 'b'.repeat(64);
  assert.deepEqual(parseSessionLink(`https://relay.test/#room=${room}&token=${token}`, 'https://relay.test'), { room, token });
  assert.throws(() => parseSessionLink(`https://evil.test/#room=${room}&token=${token}`, 'https://relay.test'));
  assert.throws(() => validateSession('bad', token));
  assert.throws(() => validateSession(room, `${token}\nextra`));
});

test('normalizes wheel units and limits abnormal input', () => {
  assert.deepEqual(normalizeWheel({ deltaMode: 1, deltaX: -2, deltaY: 3 }), { dx: -32, dy: 48 });
  assert.deepEqual(normalizeWheel({ deltaMode: 2, deltaX: 0, deltaY: 10 }), { dx: 0, dy: 1000 });
  assert.deepEqual(normalizeWheel({ deltaMode: 0, deltaX: NaN, deltaY: Infinity }), { dx: 0, dy: 0 });
});

test('uses interval metrics, including loss, instead of cumulative averages', () => {
  const previous = { timestamp: 1000, bytesReceived: 100, framesDecoded: 5, packetsReceived: 100, packetsLost: 2 };
  const current = { timestamp: 3000, bytesReceived: 1500100, framesDecoded: 125, packetsReceived: 198, packetsLost: 4 };
  assert.deepEqual(calculateMetrics(current, previous), { mbps: 6, fps: 60, loss: 2 });
  assert.equal(calculateMetrics(current, current), null);
  assert.equal(calculateMetrics(previous, current), null);
  assert.equal(calculateMetrics(current, null), null);
});

test('bounds clipboard text by UTF-8 bytes', () => {
  assert.equal(validateClipboardText('한글\nline'), '한글\nline');
  assert.throws(() => validateClipboardText(''), /비어/);
  assert.equal(validateClipboardText('', true), '');
  assert.throws(() => validateClipboardText('😀'.repeat(2049)), /너무 깁니다/);
});

test('bounds escaped control messages without dropping valid maximum clipboard text', () => {
  const text = '"'.repeat(8 * 1024);
  validateClipboardText(text);
  const message = JSON.stringify({ type: 'clipboard-text', text });
  assert.ok(message.length > 16 * 1024);
  assert.equal(isControlMessageWithinLimit(message), true);
  assert.equal(isControlMessageWithinLimit(`${message}${' '.repeat(64 * 1024 - message.length + 1)}`), false);
  assert.equal(isControlMessageWithinLimit('😀'.repeat(16 * 1024 + 1)), false);
  assert.equal(isControlMessageWithinLimit({ type: 'clipboard-text' }), false);
});

test('limits automatic recovery and uses bounded backoff', () => {
  assert.deepEqual(recoveryDecision(0), { retry: true, delayMs: 1000 });
  assert.deepEqual(recoveryDecision(1), { retry: true, delayMs: 2000 });
  assert.deepEqual(recoveryDecision(2), { retry: true, delayMs: 4000 });
  assert.deepEqual(recoveryDecision(3), { retry: false, delayMs: 0 });
  assert.deepEqual(recoveryDecision(-1), { retry: false, delayMs: 0 });
});

test('retries transient relay registration errors only within the recovery budget', () => {
  for (const message of ['authentication failed', 'session unavailable']) {
    assert.equal(shouldRetryRelayError(message, 0), false, message);
    assert.equal(shouldRetryRelayError(message, 1), true, message);
    assert.equal(shouldRetryRelayError(message, 2), true, message);
    assert.equal(shouldRetryRelayError(message, 3), false, message);
  }
  assert.equal(shouldRetryRelayError('relay unavailable', 1), false);
  assert.equal(shouldRetryRelayError('authentication failed', -1), false);
});

test('keeps viewer telemetry monotonic and summarizes measured samples', () => {
  let now = 100;
  const telemetry = createTelemetry(() => now);
  telemetry.record('input-sent', { telemetryId: 1 });
  now = 120;
  telemetry.record('input-ack', { telemetryId: 1, valueMs: 20 });
  now = 180;
  telemetry.record('input-ack', { telemetryId: 2, valueMs: 60 });
  const snapshot = telemetry.snapshot();
  assert.equal(snapshot.schema, 1);
  assert.deepEqual(snapshot.events.map((event) => event.atMs), [100, 120, 180]);
  assert.deepEqual(summarizeTelemetry(snapshot.events), { samples: 2, p50Ms: 20, p95Ms: 60 });
});

test('evicts the oldest pending telemetry correlation when its map reaches the limit', () => {
  const pending = new Map();
  setBoundedMapEntry(pending, 1, 10, 2);
  setBoundedMapEntry(pending, 2, 20, 2);
  setBoundedMapEntry(pending, 1, 11, 2);
  assert.deepEqual([...pending], [[1, 11], [2, 20]]);

  setBoundedMapEntry(pending, 3, 30, 2);
  assert.deepEqual([...pending], [[2, 20], [3, 30]]);
  assert.throws(() => setBoundedMapEntry(pending, 4, 40, 0), /positive integer limit/);
});

test('bounds long-session telemetry and summarizes the retained window', () => {
  let now = 0;
  const telemetry = createTelemetry(() => now++);
  for (let valueMs = 1; valueMs <= 10_020; valueMs++)
    telemetry.record('input-ack', { valueMs });

  const events = telemetry.snapshot().events;
  assert.equal(events.length, 10_000);
  for (const [index, event] of events.entries()) {
    assert.equal(event.sequence, index + 21);
    assert.equal(event.atMs, index + 20);
  }
  assert.deepEqual(
    [events[0].sequence, events[0].atMs, events[0].valueMs],
    [21, 20, 21],
  );
  assert.deepEqual(
    [events.at(-1).sequence, events.at(-1).atMs, events.at(-1).valueMs],
    [10_020, 10_019, 10_020],
  );
  assert.deepEqual(summarizeTelemetry(events), {
    samples: 10_000,
    p50Ms: 5_020,
    p95Ms: 9_520,
  });
});
