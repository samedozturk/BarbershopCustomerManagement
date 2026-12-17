export function trendPointIndex(x, width, count) {
  if (!(width > 0) || !count || !Number.isFinite(x)) return null;
  return Math.min(count - 1, Math.max(0, Math.floor(x / width * count)));
}
