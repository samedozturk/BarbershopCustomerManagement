import assert from 'node:assert/strict';
import test from 'node:test';
import { parseApiTime, time } from './api.js';

test('PostgreSQL timestamps work in visit history', () => {
  const legacy = '2026-12-10 08:22:43.123456+00';
  const canonical = '2026-12-10T08:22:43.123Z';
  assert.equal(parseApiTime(legacy).toISOString(), canonical);
  assert.equal(time(legacy), time(canonical));
});

test('invalid timestamps do not break a screen', () => {
  assert.equal(parseApiTime('unknown'), null);
  assert.equal(time(null), '—');
  assert.equal(time('2026-12-10 25:22:43+00'), '—');
});
