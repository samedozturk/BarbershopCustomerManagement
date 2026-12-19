import test from 'node:test';
import assert from 'node:assert/strict';
import { cameraOutages, describeChair, quickApproval, reviewRate } from './chair-status.js';

test('chair status shows minutes and seconds only for a running session', () => {
  for (const state of ['active', 'break', 'obscured']) {
    assert.equal(describeChair({ state, seconds: 3671 }).duration, '61:11');
  }
  for (const state of ['offline', 'unknown', 'empty', 'starting', 'arming']) {
    assert.equal(describeChair({ state, seconds: 46 }).duration, null);
  }
});

test('camera review rates distinguish missing feedback from zero mistakes', () => {
  assert.equal(reviewRate(0, 0), 'Veri yok');
  assert.equal(reviewRate(0, 3), '0/3 · %0');
  assert.equal(reviewRate(1, 3), '1/3 · %33,3');
});

test('camera reminders wait through short outages and clear on recovery', () => {
  const chairs = [{ membership_id: 1, email: 'assigned', state: 'offline' }];
  const first = cameraOutages(new Map(), chairs, 0);
  assert.deepEqual(cameraOutages(first.since, chairs, 19999).offline, []);
  assert.deepEqual(cameraOutages(first.since, chairs, 20000).offline, ['assigned']);
  const restored = cameraOutages(first.since, [{ ...chairs[0], state: 'empty' }], 21000);
  assert.deepEqual(restored.offline, []);
  assert.deepEqual(cameraOutages(restored.since, chairs, 22000).offline, []);
});

test('approval preserves preview prices, revision and exact service set', () => {
  const quick_services = [{ service_id: 7, name: 'A', price: '12.01' }, { service_id: 9, name: 'B', price: '0.23' }];
  const session = { suggested_customer_id: 5, suggested_customer_name: 'A', match_reason: 'strong',
    boundary_review: 'none', session_revision: 2, quick_services };
  assert.deepEqual(quickApproval(session), {
    total: 12.24, body: { customer_id: 5, session_revision: 2, service_ids: [7, 9], quick_services },
  });
  for (const override of [{ match_reason: 'ambiguous' }, { boundary_review: 'waiting' }, { quick_services: [] },
    { suggested_customer_id: null }, { quick_services: undefined }]) {
    assert.equal(quickApproval({ ...session, ...override }), null);
  }
});
