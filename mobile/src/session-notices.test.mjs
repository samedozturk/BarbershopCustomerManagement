import { test } from 'node:test';
import assert from 'node:assert/strict';
import { newSessionIDs, splitSessions } from './session-notices.js';

const row = (session_id, boundary_review = 'none') => ({ session_id, boundary_review });

test('skip backlog, repeated and temporarily hidden sessions', () => {
  const seen = new Set(newSessionIDs(new Set(), [row(1)]));
  assert.deepEqual(newSessionIDs(seen, []), []);
  assert.deepEqual(newSessionIDs(seen, [row(1), row(2), row(3), row(3)]), [2, 3]);
  seen.add(2);
  assert.deepEqual(newSessionIDs(seen, [row(2), row(1)]), []);
});

test('wait for held sessions to become actionable', () => {
  const seen = new Set();
  assert.deepEqual(newSessionIDs(seen, [row(1, 'return_waiting'), row(2, 'waiting')]), []);
  assert.deepEqual(newSessionIDs(seen, [row(1), row(2, 'review'), row(null)]), [1, 2]);
});

test('flagged cards stay accessible without increasing normal counts or ringing', () => {
  const rows = [row(1), { ...row(2), review_reason: 'standing' }, { ...row(3), review_reason: 'break' }];
  assert.deepEqual(splitSessions(rows), { pending: rows.slice(0, 1), review: rows.slice(1) });
  assert.deepEqual(newSessionIDs(new Set(), rows), [1]);
  assert.deepEqual(splitSessions([row(2)]).pending, [row(2)]);
});
