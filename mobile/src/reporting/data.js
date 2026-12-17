import { addDays, query, validDayRange, weekStart } from '../api.js';

export function reportPeriod(day, preset) {
  const from = preset === 'week' ? weekStart(day)
    : preset === 'month' ? day.slice(0, 7) + '-01' : addDays(day, -6);
  return { from, to: addDays(day, 1) };
}

export function periodError({ from, to, compare_from, compare_to }) {
  if (!validDayRange(from, to) || ((compare_from != null || compare_to != null) && !validDayRange(compare_from, compare_to))) {
    return 'Geçerli bir başlangıç ve hariç bitiş tarihi seçin. Bir dönem en fazla 366 gün olabilir.';
  }
  if (compare_to > from) return 'Karşılaştırma dönemi, seçilen dönem başlamadan bitmeli.';
  return null;
}

export function reportPaths({ prefix, owner, category, period, page, day, days, horizon, forecastSection }) {
  if (category === 'forecast') {
    if (!owner || forecastSection === 'candidates') {
      return { candidates: prefix + '/customers/return-candidates?' + query({ horizon }) };
    }
    switch (forecastSection) {
      case 'intraday':
        return { intraday: prefix + '/forecasts/intraday?' + query({ date: day }) };
      case 'business':
        return { business: prefix + '/forecasts/business?' + query({ start_date: day, days }) };
      case 'weekly':
        return { weekly: prefix + '/forecasts/weekly?' + query({ week_start: weekStart(day) }) };
      default:
        return {};
    }
  }

  return {
    activity: prefix + '/visit-statistics?' + query({ ...period, page: category === 'customers' ? page : 1 }),
    segments: category === 'customers' ? prefix + '/customers/segment-counts' : null,
  };
}

export function reportScopeKey(prefix, owner) {
  return prefix + ':' + (owner ? 'owner' : 'employee');
}

export const reportNumber = value => value == null ? '—' : number.format(value);
export const reportPercent = value => percent.format(value);
export const reportShare = (value, total) => total > 0 ? ' · ' + reportPercent(value / total) : '';

const number = new Intl.NumberFormat('tr-TR', { maximumFractionDigits: 2 });
const percent = new Intl.NumberFormat('tr-TR', { style: 'percent', maximumFractionDigits: 1 });
