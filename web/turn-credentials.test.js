import test from 'node:test';
import assert from 'node:assert/strict';
import { turnCredentialRenewalDelay, usesRelayCandidatePair } from './turn-credentials.js';

const nonce = 'a'.repeat(32);

test('renews TURN credentials five minutes before the default lifetime ends', () => {
  const now = 1_700_000_000_000;
  const expiry = Math.floor(now / 1000) + 12 * 60 * 60;
  assert.equal(
    turnCredentialRenewalDelay(
      [{ urls: ['turn:relay.example:3478'], username: `${expiry}:${nonce}` }],
      now,
    ),
    11 * 60 * 60 * 1000 + 55 * 60 * 1000,
  );
});

test('uses the earliest TURN credential and ignores STUN entries', () => {
  const now = 1_700_000_000_000;
  const base = Math.floor(now / 1000);
  assert.equal(
    turnCredentialRenewalDelay([
      { urls: 'stun:stun.example:3478' },
      { urls: ['turns:one.example:5349'], username: `${base + 600}:${nonce}` },
      { urls: 'turn:two.example:3478', username: `${base + 1200}:${nonce}` },
    ], now),
    9 * 60 * 1000,
  );
});

test('short credential lifetimes retain a bounded renewal margin', () => {
  const now = 1_700_000_000_000;
  const expiry = Math.floor(now / 1000) + 60;
  assert.equal(
    turnCredentialRenewalDelay(
      [{ urls: 'turn:relay.example:3478', username: `${expiry}:${nonce}` }],
      now,
    ),
    54_000,
  );
});

test('expired credentials, malformed data, and STUN-only configs do not schedule renewal', () => {
  const now = 1_700_000_000_000;
  const past = Math.floor(now / 1000) - 1;
  assert.equal(
    turnCredentialRenewalDelay(
      [{ urls: 'turn:relay.example:3478', username: `${past}:${nonce}` }],
      now,
    ),
    null,
  );
  assert.equal(turnCredentialRenewalDelay([{ urls: 'stun:stun.example:3478' }], now), null);
  assert.equal(turnCredentialRenewalDelay([
    { urls: 'turn:relay.example:3478', username: 'not-an-expiry' },
    { urls: 'turn:relay.example:3478', username: `${past}:bad` },
  ], now), null);
  assert.equal(turnCredentialRenewalDelay(null, now), null);
});

test('renews only when the selected ICE candidate pair uses TURN', () => {
  const candidate = (id, type, candidateType) => ({ id, type, candidateType });
  const pair = (id, localCandidateId, remoteCandidateId, selected) => ({
    id, type: 'candidate-pair', localCandidateId, remoteCandidateId,
    selected, nominated: true, state: 'succeeded',
  });
  assert.equal(usesRelayCandidatePair(new Map([
    ['local', candidate('local', 'local-candidate', 'host')],
    ['remote', candidate('remote', 'remote-candidate', 'relay')],
    ['pair', pair('pair', 'local', 'remote', false)],
    ['transport', { id: 'transport', type: 'transport', selectedCandidatePairId: 'pair' }],
  ])), true);
  assert.equal(usesRelayCandidatePair(new Map([
    ['old-local', candidate('old-local', 'local-candidate', 'relay')],
    ['old-remote', candidate('old-remote', 'remote-candidate', 'host')],
    ['stale-relay', pair('stale-relay', 'old-local', 'old-remote', false)],
    ['direct-local', candidate('direct-local', 'local-candidate', 'host')],
    ['direct-remote', candidate('direct-remote', 'remote-candidate', 'host')],
    ['selected-direct', pair('selected-direct', 'direct-local', 'direct-remote', true)],
    ['transport', { id: 'transport', type: 'transport', selectedCandidatePairId: 'selected-direct' }],
  ])), false);
  assert.equal(usesRelayCandidatePair(new Map([
    ['local', candidate('local', 'local-candidate', 'relay')],
    ['remote', candidate('remote', 'remote-candidate', 'host')],
    ['pair', pair('pair', 'local', 'remote', false)],
  ])), false);
  assert.equal(usesRelayCandidatePair(new Map([
    ['local', candidate('local', 'local-candidate', 'host')],
    ['remote', candidate('remote', 'remote-candidate', 'host')],
    ['pair', pair('pair', 'local', 'remote', true)],
  ])), false);
  assert.equal(usesRelayCandidatePair(null), false);
});
