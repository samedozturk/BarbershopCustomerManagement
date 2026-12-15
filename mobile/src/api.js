export const defaultServer = process.env.EXPO_PUBLIC_API_URL?.trim().replace(/\/+$/, '');

export function normalizeServer(value) {
  let url;
  try {
    url = new URL(value.trim());
  } catch {
    throw new Error('Tam bir sunucu adresi girin. Örnek: http://192.168.1.42:8080');
  }
  if (url.username || url.password || url.search || url.hash || url.pathname !== '/') {
    throw new Error('Sadece sunucu adresini ve varsa portu girin.');
  }
  if (url.protocol === 'https:') return url.origin;
  if (url.protocol === 'http:' && /^(?:10\.\d+|192\.168|172\.(?:1[6-9]|2[0-9]|3[01]))\.\d+\.\d+$/.test(url.hostname)) {
    return url.origin;
  }
  throw new Error('HTTP için yerel ağdaki bir IPv4 adresi kullanın. Diğer adresler HTTPS gerektirir.');
}

const errors = {
  400: 'Bilgileri kontrol edip tekrar deneyin.',
  401: 'E-posta veya parola geçersiz.',
  403: 'Bu işlem için yetkiniz yok.',
  404: 'Kayıt bulunamadı veya erişiminiz yok.',
  409: 'Kayıt durumu değişti veya işlem mevcut kayıtlarla çakışıyor.',
  410: 'Davet artık geçerli değil. Yeni bir davet isteyin.',
  429: 'Çok fazla istek gönderildi.',
};

export async function request(path, { method = 'GET', body, signal, token, expired, diagnose, server = defaultServer } = {}) {
  if (!server) throw new Error('Önce sunucu adresini girin.');
  const resource = path.split('?')[0];
  const event = method === 'GET' && (resource === '/businesses' ? 'businesses_response'
    : /^\/businesses\/\d+\/revenue-summary$/.test(resource) ? 'summary_response'
      : /^\/businesses\/\d+\/visits$/.test(resource) ? 'visits_response' : null);
  let response;
  try {
    response = await fetch(server + '/api' + path, {
      method, signal, redirect: 'error',
      headers: {
        Accept: 'application/json',
        ...(body !== undefined && { 'Content-Type': 'application/json' }),
        ...(token && { Authorization: 'Bearer ' + token }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    diagnose?.('network_failed');
    throw Object.assign(new Error(method === 'GET'
      ? 'API bağlantısı kurulamadı.'
      : 'Bağlantı kesildi. İşlemin sonucu doğrulanamadı.'), { network: true, uncertain: method !== 'GET' });
  }
  if (event) diagnose?.(event, { status: response.status });
  if (!response.ok) {
    const accountPasswordRejected = response.status === 401 && path === '/auth/me' && method === 'DELETE'
      && (await response.json().catch(() => null))?.error === 'invalid credentials';
    if (response.status === 401 && token && !accountPasswordRejected && !signal?.aborted) expired?.();
    const retryAfter = Number(response.headers.get('Retry-After'));
    let message = errors[response.status] ?? 'Sunucu işlemi tamamlayamadı.';
    if (accountPasswordRejected) message = 'Mevcut parola yanlış.';
    else if (response.status === 401 && token) message = 'Oturumunuz sona erdi. Tekrar giriş yapın.';
    else if (response.status === 429 && retryAfter > 0) message = `${retryAfter} saniye sonra tekrar deneyin.`;
    else if (response.status === 503 && path === '/auth/password/reset/request') message = 'Parola sıfırlama şu anda kullanılamıyor.';
    throw Object.assign(new Error(message), { status: response.status, retryAfter });
  }
  if (response.status === 204) return undefined;
  try {
    return await response.json();
  } catch (error) {
    if (!signal?.aborted) diagnose?.('invalid_response', { status: response.status, error });
    throw Object.assign(new Error('Sunucudan gelen yanıt okunamadı.'), { uncertain: method !== 'GET' });
  }
}

export function query(values) {
  return Object.entries(values)
    .filter(([, value]) => value !== '' && value != null)
    .map(([key, value]) => encodeURIComponent(key) + '=' + encodeURIComponent(value))
    .join('&');
}

const dayFormatter = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Europe/Istanbul', year: 'numeric', month: '2-digit', day: '2-digit',
});

export function today() {
  const parts = Object.fromEntries(dayFormatter.formatToParts(new Date()).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day}`;
}

export function addDays(day, amount) {
  const date = new Date(day + 'T00:00:00Z');
  date.setUTCDate(date.getUTCDate() + amount);
  return date.toISOString().slice(0, 10);
}

export function weekStart(day) {
  return addDays(day, -((new Date(day + 'T00:00:00Z').getUTCDay() + 6) % 7));
}

export const money = value => value == null ? '—' : new Intl.NumberFormat('tr-TR', {
  style: 'currency', currency: 'TRY',
}).format(Number(value));

export function parseApiTime(value) {
  if (typeof value !== 'string') return null;
  // PostgreSQL text can contain a space, microseconds, and a short UTC offset.
  const timestamp = value.match(/^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2}:\d{2})(?:\.(\d+))?(Z|[+-]\d{2}(?::?\d{2})?)$/);
  if (!timestamp) return null;
  const [, day, clock, fraction = '', zone] = timestamp;
  const offset = zone.length === 3 ? zone + ':00' : zone;
  const date = new Date(day + 'T' + clock + '.' + fraction.padEnd(3, '0').slice(0, 3) + offset);
  return Number.isFinite(date.getTime()) ? date : null;
}

export function time(value) {
  const date = parseApiTime(value);
  return date ? new Intl.DateTimeFormat('tr-TR', {
    timeZone: 'Europe/Istanbul', year: 'numeric', month: 'short', day: 'numeric',
    hour: '2-digit', minute: '2-digit',
  }).format(date) : '—';
}
