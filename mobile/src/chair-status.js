const states = {
  offline: ['Bağlantı yok', 'muted'],
  unknown: ['Belirsiz', 'warning'],
  empty: ['Boş', 'success'],
  arming: ['Boş koltuk bekleniyor', 'warning'],
  starting: ['Müşteri algılandı', 'warning'],
  active: ['Hizmet sürüyor', 'danger'],
  break: ['Dönüş bekleniyor', 'warning'],
  obscured: ['Görüş kapalı', 'warning'],
};

export function describeChair({ state, seconds }) {
  const [label, color] = states[state] ?? states.unknown;
  const running = ['active', 'break', 'obscured'].includes(state);
  const duration = running
    ? [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2, '0')).join(':')
    : null;
  return { label, color, duration };
}

export function reviewRate(count, total) {
  if (!total) return 'Veri yok';
  return count + '/' + total + ' · %' + (100 * count / total).toLocaleString('tr-TR', { maximumFractionDigits: 1 });
}

// Keep one reminder per uninterrupted outage. Missing API data is not a camera outage.
export function cameraOutages(previous, chairs, now) {
  const since = new Map();
  const offline = [];
  for (const chair of chairs) {
    if (chair.state !== 'offline') continue;
    const start = previous.get(chair.membership_id) ?? now;
    since.set(chair.membership_id, start);
    if (now - start >= 20000) offline.push(chair.email);
  }
  return { since, offline };
}

export function quickApproval(session) {
  const items = session.quick_services;
  if (session.match_reason !== 'strong' || session.boundary_review !== 'none' ||
      !session.suggested_customer_id || !session.suggested_customer_name || !items?.length) return null;
  const cents = items.reduce((sum, item) => sum + Math.round(Number(item.price) * 100), 0);
  if (!Number.isSafeInteger(cents) || cents < 0) return null;
  return {
    total: cents / 100,
    body: {
      customer_id: session.suggested_customer_id, session_revision: session.session_revision,
      service_ids: items.map(item => item.service_id), quick_services: items,
    },
  };
}
