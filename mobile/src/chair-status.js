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
