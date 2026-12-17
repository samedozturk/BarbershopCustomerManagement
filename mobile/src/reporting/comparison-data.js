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
