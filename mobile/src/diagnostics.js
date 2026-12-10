import * as SecureStore from 'expo-secure-store';

const key = 'barber-diagnostics-v1';
const limit = 12;
const codes = new Set([
  'app_started', 'business_selected', 'workspace_ready', 'summary_ready',
  'businesses_response', 'summary_response', 'visits_response',
  'network_failed', 'invalid_response', 'render_error', 'fatal_js_error',
]);
let pending = Promise.resolve();
let cached;

async function loadEntries() {
  if (cached) return cached;
  try {
    const value = JSON.parse(await SecureStore.getItemAsync(key));
    if (Array.isArray(value)) {
      cached = value.filter(entry => entry && codes.has(entry.code)
        && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/.test(entry.at))
        .slice(-limit).map(entry => ({
          at: entry.at, code: entry.code,
          ...(httpStatus(entry.status) && { status: entry.status }),
          ...(errorTypes.has(entry.kind) && { kind: entry.kind }),
          ...(errorReasons.has(entry.reason) && { reason: entry.reason }),
          ...(positionPattern.test(entry.position) && { position: entry.position }),
        }));
      return cached;
    }
  } catch {
    // Diagnostics must remain available when local storage is unavailable.
  }
  cached = [];
  return cached;
}

function httpStatus(value) {
  return Number.isInteger(value) && value >= 100 && value <= 599;
}

const errorTypes = new Set(['Error', 'RangeError', 'TypeError', 'ReferenceError', 'SyntaxError']);
const errorReasons = new Set(['invalid_time', 'intl_unavailable', 'invalid_react_child', 'other']);
const positionPattern = /^\d{1,8}:\d{1,8}$/;

export function recordDiagnostic(code, { status, error } = {}) {
  if (!codes.has(code)) return pending;
  const entry = { at: new Date().toISOString(), code };
  if (httpStatus(status)) entry.status = status;
  if (error) {
    entry.kind = errorTypes.has(error.name) ? error.name : 'Error';
    const message = typeof error.message === 'string' ? error.message : '';
    if (/invalid time value|invalid date/i.test(message)) entry.reason = 'invalid_time';
    else if (/Intl|formatToParts|toLocaleString|time zone/i.test(message)) entry.reason = 'intl_unavailable';
    else if (/text strings must be rendered|objects are not valid as a react child/i.test(message)) entry.reason = 'invalid_react_child';
    else entry.reason = 'other';
    const position = typeof error.stack === 'string' && error.stack.match(/\.bundle:(\d{1,8}:\d{1,8})\b/)?.[1];
    if (position) entry.position = position;
  }
  pending = pending.then(async () => {
    const entries = await loadEntries();
    cached = [...entries, entry].slice(-limit);
    await SecureStore.setItemAsync(key, JSON.stringify(cached));
  }).catch(() => {});
  return pending;
}

export async function getDiagnostics() {
  await pending;
  return loadEntries();
}

export function clearDiagnostics() {
  pending = pending.then(async () => {
    cached = [];
    await SecureStore.deleteItemAsync(key);
  }).catch(() => {});
  return pending;
}
