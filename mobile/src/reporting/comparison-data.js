export function comparisonPoints(series, metric) {
  return series.map(({ date, actual, forecast }) => ({
    date,
    actual: actual?.[metric] ?? null,
    forecast: forecast?.[metric] ?? null,
  }));
}

export function comparisonPath(points) {
  let connected = false;
  return points.map(point => {
    if (!point) {
      connected = false;
      return '';
    }
    const command = connected ? 'L' : 'M';
    connected = true;
    return command + point.join(',');
  }).join(' ');
}

export function comparisonTicks(max, unit) {
  const target = Math.max(1, max / unit / 4);
  const magnitude = 10 ** Math.floor(Math.log10(target));
  const step = Math.ceil([1, 2, 2.5, 5, 10].find(factor => factor * magnitude >= target) * magnitude) * unit;
  const intervals = Math.max(1, Math.ceil(max / step));
  return Array.from({ length: intervals + 1 }, (_, index) => (intervals - index) * step);
}

export function comparisonDateIndices(dayCount) {
  if (dayCount <= 8) return Array.from({ length: dayCount }, (_, index) => index);
  const history = [];
  for (let index = 0; index <= dayCount - 6; index += 7) history.push(index);
  return [...history, dayCount - 2, dayCount - 1];
}
