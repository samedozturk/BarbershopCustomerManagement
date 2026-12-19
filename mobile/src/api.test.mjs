import assert from 'node:assert/strict';
import test from 'node:test';
import { formatPhone, addDays, istanbulDateTime, money, normalizeServer, parseApiTime, query, request, time,
  today, validDay, validDayRange, visitTime, weekStart } from './api.js';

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
  assert.equal(parseApiTime('2026-02-30T18:00:00Z'), null);
  assert.equal(parseApiTime('2026-12-10T24:00:00Z'), null);
});

test('Istanbul days and dates do not depend on the phone time zone', () => {
  const instant = new Date('2026-12-14T22:30:00Z');
  assert.equal(today(instant), '2026-12-15');
  assert.equal(visitTime(instant), '2026-12-15 01:30');
  assert.equal(visitTime('2026-12-10 23:12:43.123456+00'), '2026-12-11 02:12');
  assert.equal(istanbulDateTime('2026-12-15'), '2026-12-15T00:00:00+03:00');
  assert.equal(istanbulDateTime('2026-12-15', '23:59'), '2026-12-15T23:59:00+03:00');
  assert.equal(istanbulDateTime('2015-01-01'), '2015-01-01T00:00:00+02:00');
  assert.equal(istanbulDateTime('2015-03-29', '03:30'), null);
  assert.equal(istanbulDateTime('2026-12-15', '24:00'), null);
});

test('report periods follow real calendar days and an exclusive end', () => {
  assert.ok(validDay('2024-02-29'));
  assert.equal(validDay('2026-02-29'), false);
  assert.equal(validDay('0000-01-01'), false);
  assert.equal(validDay('2026-1-01'), false);
  assert.equal(addDays('2024-02-28', 1), '2024-02-29');
  assert.equal(weekStart('2026-01-01'), '2025-12-29');
  assert.ok(validDayRange('2024-01-01', '2025-01-01'));
  assert.equal(validDayRange('2024-01-01', '2025-01-02'), false);
  assert.equal(validDayRange('2026-12-15', '2026-12-15'), false);
});

test('visit and forecast amounts use Turkish currency formatting', () => {
  assert.equal(money('1234.50'), '₺1.234,50');
  assert.equal(money(0), '₺0,00');
  assert.equal(money(null), '—');
});

test('server addresses and optional query parameters retain validation', () => {
  assert.equal(normalizeServer(' http://192.168.1.42:8080/ '), 'http://192.168.1.42:8080');
  assert.equal(normalizeServer('https://example.test'), 'https://example.test');
  assert.throws(() => normalizeServer('https://example.test/path'));
  assert.throws(() => normalizeServer('http://example.test'));
  assert.equal(query({ q: 'saç', page: 1, from: null, segment: '' }), 'q=sa%C3%A7&page=1');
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

test('rate limits respect Retry-After in seconds and as an HTTP date', async t => {
  const server = 'https://example.test';
  const now = Date.parse('2026-12-15T12:00:00Z');
  t.mock.method(Date, 'now', () => now);
  let header = '30';
  t.mock.method(globalThis, 'fetch', async () => new Response(null, {
    status: 429, headers: { 'Retry-After': header },
  }));
  await assert.rejects(request('/auth/login', { server, method: 'POST' }), { status: 429, retryAfter: 30 });
  header = new Date(now + 15000).toUTCString();
  await assert.rejects(request('/auth/login', { server, method: 'POST' }), { status: 429, retryAfter: 15 });
  header = 'invalid';
  await assert.rejects(request('/auth/login', { server, method: 'POST' }), { status: 429, retryAfter: 0 });
});

test('auth distinguishes session expiry from a wrong account deletion password', async t => {
  const expired = t.mock.fn();
  const options = { server: 'https://example.test', token: 'test-token', expired };
  t.mock.method(globalThis, 'fetch', async () => new Response('{"error":"invalid credentials"}', { status: 401 }));

  await assert.rejects(request('/auth/me', { ...options, method: 'DELETE' }), { status: 401, message: 'Mevcut parola yanlış.' });
  assert.equal(expired.mock.callCount(), 0);
  await assert.rejects(request('/auth/me', options), { status: 401 });
  assert.equal(expired.mock.callCount(), 1);
});

test('formats Turkish phone numbers and preserves incomplete values', () => {
  for (const phone of ['5555555555', '05555555555', '+905555555555']) {
    assert.equal(formatPhone(phone), '555 555 55 55');
  }
  assert.equal(formatPhone('55-12'), '55-12');
  assert.equal(formatPhone(''), '');
  assert.equal(formatPhone(null), '');
});

test('duplicate phone conflicts stay distinct from closed service sessions', async t => {
  const duplicatePhone = 'Bu telefon numarası bu işletmede zaten kayıtlı';
  t.mock.method(globalThis, 'fetch', async () => new Response(JSON.stringify({ error: duplicatePhone }), { status: 409 }));
  const options = { method: 'POST', server: 'https://example.test' };
  await assert.rejects(request('/businesses/1/service-sessions/1/confirm', options), {
    status: 409, message: duplicatePhone, duplicatePhone: true,
  });
  globalThis.fetch.mock.mockImplementation(async () => new Response(JSON.stringify({
    error: 'service session is no longer pending',
  }), { status: 409 }));
  await assert.rejects(request('/businesses/1/service-sessions/1/confirm', options), {
    status: 409, duplicatePhone: false,
  });
});

test('camera assignment conflicts preserve the code used to refresh a draft', async () => {
  const original = globalThis.fetch;
  try {
    globalThis.fetch = async () => new Response(JSON.stringify({
      code: 'assignment_changed', error: 'assignment_changed',
    }), { status: 409, headers: { 'Content-Type': 'application/json' } });
    await assert.rejects(request('/businesses/1/service-chairs/3', {
      method: 'PUT', server: 'http://192.168.1.1',
    }), { status: 409, code: 'assignment_changed' });
  } finally {
    globalThis.fetch = original;
  }
});

test('employee face scans send multipart only over HTTPS', async () => {
  const body = new FormData();
  body.append('revision', '0');
  await assert.rejects(
    request('/businesses/1/employees/me/face-scan', { server: 'http://192.168.1.42', method: 'POST', body }),
    /HTTPS/,
  );
  const original = globalThis.fetch;
  globalThis.fetch = async (_url, options) => {
    assert.equal(options.body, body);
    assert.equal(options.headers['Content-Type'], undefined);
    assert.equal(options.headers.Authorization, 'Bearer session');
    return new Response(JSON.stringify({ status: 'ready', has_record: true, revision: 1 }));
  };
  try {
    const state = await request('/businesses/1/employees/me/face-scan', {
      server: 'https://example.test', method: 'POST', body, token: 'session',
    });
    assert.equal(state.status, 'ready');
  } finally {
    globalThis.fetch = original;
  }
});
