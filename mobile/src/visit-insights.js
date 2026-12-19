export function servicePicks(history = [], catalog = []) {
  return history.flatMap(({ service_id, uses }) => {
    const item = catalog.find(service => service.service_id === service_id && service.active);
    return item ? [{ ...item, uses }] : [];
  });
}

export function peakHours(hours) {
  const label = h => String(h).padStart(2, '0') + ':00';
  return hours.map(h => label(h) + '–' + label((h + 1) % 24)).join(', ') || '—';
}

export function averageDuration(seconds) {
  if (seconds == null) return 'Süre kaydı yok';
  return Math.floor(seconds / 60) + ' dk ' + seconds % 60 + ' sn';
}
