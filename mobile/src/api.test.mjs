import assert from 'node:assert/strict';
import test from 'node:test';
import { parseApiTime, request, time } from './api.js';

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

test('a connection failure can be retried without expiring the stored session', async t => {
  t.mock.method(globalThis, 'fetch', async () => { throw new TypeError('Connection unavailable'); });
  const expired = t.mock.fn();

  await assert.rejects(request('/auth/me', {
    server: 'https://example.test', token: 'test-token', expired,
  }), { network: true, uncertain: false });
  assert.equal(expired.mock.callCount(), 0);
});

test('an unreadable success response leaves a write result uncertain', async t => {
  t.mock.method(globalThis, 'fetch', async () => new Response('invalid JSON', { status: 201 }));
  const server = 'https://example.test';

  await assert.rejects(request('/businesses', { server, method: 'POST', body: { name: 'Test' } }), { uncertain: true });
  await assert.rejects(request('/businesses', { server }), { uncertain: false });
});
