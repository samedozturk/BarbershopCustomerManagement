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

import { dismissalSelection, reviewKey } from './session-notices.js';

test('batch rejects only explicitly selected flagged revisions, at most 100', () => {
  const rows = Array.from({ length: 105 }, (_, i) => ({
    ...row(i + 1), session_revision: 0, review_reason: 'standing',
  }));
  const keys = rows.map(reviewKey);
  assert.equal(dismissalSelection(rows, keys).length, 100);
  const changed = [{ ...rows[0], session_revision: 1 }, { ...rows[1], review_reason: null }, rows[2], rows[3]];
  assert.deepEqual(dismissalSelection(changed, keys.slice(0, 3)), [{ session_id: 3, session_revision: 0 }]);
});
