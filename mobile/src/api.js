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

const duplicatePhone = 'Bu telefon numarası bu işletmede zaten kayıtlı';

const errors = {
  400: 'Bilgileri kontrol edip tekrar deneyin.',
  401: 'E-posta veya parola geçersiz.',
  403: 'Bu işlem için yetkiniz yok.',
  404: 'Kayıt bulunamadı veya erişiminiz yok.',
  409: 'Kayıt durumu değişti veya işlem mevcut kayıtlarla çakışıyor.',
  410: 'Davet artık geçerli değil. Yeni bir davet isteyin.',
  429: 'Çok fazla istek gönderildi.',
};

function retryAfterSeconds(value) {
  if (!value) return 0;
  const delay = value.trim();
  if (/^\d+$/.test(delay)) {
    const seconds = Number(delay);
    return Number.isSafeInteger(seconds) ? seconds : 0;
  }
  const retryAt = /^\w{3}, /.test(delay) ? Date.parse(delay) : NaN;
  return Number.isFinite(retryAt) ? Math.max(0, Math.ceil((retryAt - Date.now()) / 1000)) : 0;
}

export async function request(path, { method = 'GET', body, scan, signal, token, expired, diagnose, server = defaultServer } = {}) {
  if (!server) throw new Error('Önce sunucu adresini girin.');
  const multipart = body instanceof FormData;
  if ((scan || multipart) && !server.startsWith('https://')) {
    throw new Error('Yüz taraması için HTTPS kullanan bir sunucu adresi girin.');
  }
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
        ...(scan && { 'Content-Type': scan.contentType }),
        ...(body !== undefined && !multipart && { 'Content-Type': 'application/json' }),
        ...(token && { Authorization: 'Bearer ' + token }),
      },
      body: scan ? scan.bytes.buffer : multipart || body === undefined ? body : JSON.stringify(body),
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
    const retryAfter = response.status === 429 ? retryAfterSeconds(response.headers.get('Retry-After')) : 0;
    let message = errors[response.status] ?? 'Sunucu işlemi tamamlayamadı.';
    const details = [400, 409, 503].includes(response.status) ? await response.json().catch(() => null) : null;
    const conflict = response.status === 409 ? details?.error : null;
    const visionErrors = {
      invalid_camera_address: 'Telefonun yerel IP adresini veya HTTP/RTSP yayın adresini girin.',
      camera_in_use: 'Bu kamera başka bir üyeye atanmış.',
      assignment_changed: 'Kamera ataması değişti. Güncel atamayı kontrol edin.',
      employee_face_update_required: 'Yüz kaydetmek için uygulamayı güncelleyin.',
      employee_face_changed: 'Yüz kaydı başka bir işlemle değişti. Güncel durumu kontrol edin.',
      scan_unavailable: 'Yüz tarama servisine ulaşılamadı. Biraz sonra yeniden deneyin.',
      no_face: 'Yüz bulunamadı. Yüzünüzü ovalin ortasına hizalayın.',
      ambiguous_face: 'Tek başınıza olduğunuzdan emin olun ve taramayı yeniden yapın.',
      blurry_face: 'Görüntü bulanık. Telefonu sabit tutun.',
      poor_light: 'Yüzünüze önden aydınlatma sağlayın.',
      low_quality: 'Yeterli sayıda net görüntü alınamadı. Işığı ve hizalamayı ayarlayın.',
      model_unavailable: 'Yüz tarama servisi şu anda kullanılamıyor.',
      enrollment_busy: 'Bu kamera veya müşteri için yüz kaydı sürüyor.',
    };
    if (Object.hasOwn(visionErrors, details?.code)) message = visionErrors[details.code];
    if (conflict === duplicatePhone) message = duplicatePhone;
    else if (accountPasswordRejected) message = 'Mevcut parola yanlış.';
    else if (response.status === 401 && token) message = 'Oturumunuz sona erdi. Tekrar giriş yapın.';
    else if (response.status === 429 && retryAfter > 0) message = `${retryAfter} saniye sonra tekrar deneyin.`;
    else if (response.status === 503 && path === '/auth/password/reset/request') message = 'Parola sıfırlama şu anda kullanılamıyor.';
    throw Object.assign(new Error(message), { status: response.status, retryAfter, code: details?.code, duplicatePhone: conflict === duplicatePhone });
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

const istanbul = 'Europe/Istanbul';
export function visitHistoryPath(path, { page, date, period }) {
  return path + '?' + query({ page, page_size: 20, date, period });
}

const dayMilliseconds = 24 * 60 * 60 * 1000;
const istanbulClock = new Intl.DateTimeFormat('en-CA', {
  timeZone: istanbul, year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
});
const displayTime = new Intl.DateTimeFormat('tr-TR', {
  timeZone: istanbul, year: 'numeric', month: 'short', day: 'numeric',
  hour: '2-digit', minute: '2-digit',
});
const tryCurrency = new Intl.NumberFormat('tr-TR', {
  style: 'currency', currency: 'TRY',
});

function istanbulParts(date) {
  const { year, month, day, hour, minute, second } =
    Object.fromEntries(istanbulClock.formatToParts(date).map(({ type, value }) => [type, value]));
  return { day: `${year.padStart(4, '0')}-${month}-${day}`, clock: `${hour}:${minute}:${second}` };
}

export function today(now = new Date()) {
  return istanbulParts(now).day;
}

function utcDay(day) {
  return new Date(day + 'T00:00:00Z');
}

export function validDay(day) {
  if (typeof day !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(day) || day.startsWith('0000-')) return false;
  const date = utcDay(day);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === day;
}

export function validDayRange(from, to, maxDays = 366) {
  return validDay(from) && validDay(to) && from < to && utcDay(to) - utcDay(from) <= maxDays * dayMilliseconds;
}

export function addDays(day, amount) {
  const date = utcDay(day);
  date.setUTCDate(date.getUTCDate() + amount);
  return date.toISOString().slice(0, 10);
}

export function weekStart(day) {
  return addDays(day, -((utcDay(day).getUTCDay() + 6) % 7));
}

export function istanbulDateTime(day, clock = '00:00') {
  if (!validDay(day) || !/^(?:[01]\d|2[0-3]):[0-5]\d$/.test(clock)) return null;
  const wallTime = day + 'T' + clock + ':00';
  const wallMilliseconds = Date.parse(wallTime + 'Z');
  const offsetAt = milliseconds => {
    const parts = istanbulParts(new Date(milliseconds));
    return Date.parse(parts.day + 'T' + parts.clock + 'Z') - milliseconds;
  };
  let offset = offsetAt(wallMilliseconds);
  offset = offsetAt(wallMilliseconds - offset);
  const local = istanbulParts(new Date(wallMilliseconds - offset));
  if (local.day !== day || local.clock !== clock + ':00' || offset % 60000 !== 0) return null;
  const minutes = Math.abs(offset / 60000);
  const formatPart = value => String(value).padStart(2, '0');
  return wallTime + (offset < 0 ? '-' : '+') + formatPart(Math.floor(minutes / 60)) + ':' + formatPart(minutes % 60);
}

export function visitTime(value) {
  const date = value instanceof Date ? value : parseApiTime(value);
  if (!date || !Number.isFinite(date.getTime())) return '';
  const parts = istanbulParts(date);
  return parts.day + ' ' + parts.clock.slice(0, 5);
}

export const money = value => value == null ? '—' : tryCurrency.format(Number(value));

export function parseApiTime(value) {
  if (typeof value !== 'string') return null;
  // PostgreSQL text can contain a space, microseconds, and a short UTC offset.
  const timestamp = value.match(/^(\d{4}-\d{2}-\d{2})[ T](\d{2}:\d{2}:\d{2})(?:\.(\d+))?(Z|[+-]\d{2}(?::?\d{2})?)$/);
  if (!timestamp) return null;
  const [, day, clock, fraction = '', zone] = timestamp;
  if (!validDay(day) || !/^(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d$/.test(clock)) return null;
  const offset = zone.length === 3 ? zone + ':00' : zone;
  const date = new Date(day + 'T' + clock + '.' + fraction.padEnd(3, '0').slice(0, 3) + offset);
  return Number.isFinite(date.getTime()) ? date : null;
}

export function time(value) {
  const date = parseApiTime(value);
  return date ? displayTime.format(date) : '—';
}

export function formatPhone(value) {
  if (value == null || !String(value).trim()) return '';
  const digits = String(value).replace(/[^0-9]/g, '');
  const national = digits.replace(/^(?:90|0)(?=[0-9]{10}$)/, '');
  if (national.length !== 10) return String(value);
  return [national.slice(0, 3), national.slice(3, 6), national.slice(6, 8), national.slice(8)].join(' ');
}
