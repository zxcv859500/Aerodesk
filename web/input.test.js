import test from 'node:test';
import assert from 'node:assert/strict';
import { calculateMetrics, mapPointer, normalizeWheel, parseSessionLink, validateSession } from './input.js';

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
