import React, { useContext } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path } from 'react-native-svg';
import { Label, Theme } from './ui';
import { space } from './theme';

const weekday = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', weekday: 'short' });
const shortDate = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'short' });

export function TrendChart({ days, metric, format }) {
  const palette = useContext(Theme);
  if (!days.length) return null;
  const maximum = Math.max(1, ...days.map(item => item.value));
  const width = 280;
  const step = width / days.length;
  const bottom = 102;
  const points = days.map(({ value }, index) => {
    const x = (index + 0.5) * step;
    return [x, bottom - value / maximum * 90];
  });
  const line = points.map(([x, y], index) => (index ? 'L' : 'M') + x + ',' + y).join(' ');
  const area = line + ' L' + points.at(-1)[0] + ',' + bottom + ' L' + points[0][0] + ',' + bottom + ' Z';
  const dates = days.map(({ date }) => new Date(date + 'T00:00:00Z'));
  const description = [metric, ...days.map(({ value }, index) => shortDate.format(dates[index]) + ' ' + format(value))].join(', ');

  return <View accessible accessibilityRole="image" accessibilityLabel={description}>
    <Svg width="100%" height={112} viewBox={'0 0 ' + width + ' 112'} preserveAspectRatio="none">
      {[12, 57, bottom].map(y => <Line key={y} x1={0} x2={width} y1={y} y2={y} stroke={palette.border} strokeWidth={1} />)}
      <Path d={area} fill={palette.accentSurface} />
      <Path d={line} stroke={palette.accentText} strokeWidth={2.5} strokeLinecap="round" strokeLinejoin="round" fill="none" />
      {points.map(([x, y]) => <Circle key={x} cx={x} cy={y} r={3} fill={palette.accentText} />)}
    </Svg>
    <View style={styles.days}>
      {dates.map((date, index) => <Label key={days[index].date} muted size={12} style={styles.day}>{weekday.format(date)}</Label>)}
    </View>
  </View>;
}

const styles = StyleSheet.create({
  days: { flexDirection: 'row', marginTop: space.xs },
  day: { flex: 1, textAlign: 'center' },
});
