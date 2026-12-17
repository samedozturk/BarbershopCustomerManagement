import React, { useContext, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path, Rect } from 'react-native-svg';
import { Box, EmptyState, Label, Stack, Theme } from './ui';
import { space } from './theme';

const weekday = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', weekday: 'short' });
const shortDate = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'short' });

export function TrendChart({ days, metric, format }) {
  const palette = useContext(Theme);
  const [plotWidth, setPlotWidth] = useState(0);
  const [selected, setSelected] = useState(null);
  if (!days.length) return <EmptyState>Grafik için günlük veri yok.</EmptyState>;
  const values = days.map(item => item.value);
  const minimum = Math.min(...values);
  const maximum = Math.max(...values);
  const scale = Math.max(1, maximum);
  const width = 280;
  const step = width / days.length;
  const bottom = 102;
  const points = days.map(({ value }, index) => {
    const x = (index + 0.5) * step;
    return [x, bottom - value / scale * 90];
  });
  const line = points.map(([x, y], index) => (index ? 'L' : 'M') + x + ',' + y).join(' ');
  const area = line + ' L' + points.at(-1)[0] + ',' + bottom + ' L' + points[0][0] + ',' + bottom + ' Z';
  const dates = days.map(({ date }) => new Date(date + 'T00:00:00Z'));
  const datesToLabel = Math.min(dates.length, dates.length <= 7 ? 4 : 3);
  const labelIndexes = Array.from({ length: datesToLabel }, (_, index) =>
    datesToLabel === 1 ? 0 : Math.round(index * (dates.length - 1) / (datesToLabel - 1)));
  const summary = 'Günlük en düşük ' + format(minimum) + ' · En yüksek ' + format(maximum);
  const description = [metric, summary, ...labelIndexes.map(index => shortDate.format(dates[index]) + ' ' + format(days[index].value))].join(', ');

  const highlighted = selected == null ? null : points[selected];
  return <View accessible accessibilityRole="image" accessibilityLabel={description}>
    <View onLayout={event => setPlotWidth(event.nativeEvent.layout.width)}>
      <Svg width="100%" height={112} viewBox={'0 0 ' + width + ' 112'} preserveAspectRatio="none">
        {[12, 57, bottom].map(y => <Line key={y} x1={0} x2={width} y1={y} y2={y} stroke={palette.border} strokeWidth={1} />)}
        <Path d={area} fill={palette.accentSurface} />
        <Path d={line} stroke={palette.accentText} strokeWidth={2.5} strokeLinecap="round" strokeLinejoin="round" fill="none" />
        {days.length <= 14 && points.map(([x, y]) => <Circle key={x} cx={x} cy={y} r={3} fill={palette.accentText} />)}
        {highlighted && <Circle cx={highlighted[0]} cy={highlighted[1]} r={5} fill={palette.accentText} />}
      </Svg>
      {highlighted && <View style={styles.tooltip} pointerEvents="none">
        <Box><Label bold numeric size={12}>{shortDate.format(dates[selected])} · {format(days[selected].value)}</Label></Box>
      </View>}
      <Pressable accessible={false} style={StyleSheet.absoluteFill} onPressIn={event => {
        if (!plotWidth) return;
        const index = Math.floor(event.nativeEvent.locationX / plotWidth * days.length);
        setSelected(Math.min(days.length - 1, Math.max(0, index)));
      }} onPressOut={() => setSelected(null)} />
    </View>
    <View style={styles.days}>
      {labelIndexes.map(index => <Label key={days[index].date} muted size={12} style={styles.day}>
        {days.length <= 7 ? weekday.format(dates[index]) : shortDate.format(dates[index])}
      </Label>)}
    </View>
    <Label muted numeric style={styles.summary}>{summary}</Label>
  </View>;
}

export function BarChart({ rows, empty }) {
  const maximum = Math.max(0, ...rows.map(row => row.value));
  if (!rows.length) return <EmptyState>{empty}</EmptyState>;
  return <Stack>{rows.map(row => <Stack key={row.id ?? row.label}>
    <Label bold>{row.label}</Label>
    <Label muted numeric>{row.detail}</Label>
    {maximum > 0 && <BarTrack fraction={row.value / maximum} />}
  </Stack>)}</Stack>;
}

function BarTrack({ fraction }) {
  const palette = useContext(Theme);
  return <Svg width="100%" height={7} viewBox="0 0 100 7" preserveAspectRatio="none" accessible={false}>
    <Rect x={0} y={0} width={100} height={7} rx={2} fill={palette.border} />
    <Rect x={0} y={0} width={fraction * 100} height={7} rx={2} fill={palette.accentText} />
  </Svg>;
}

export function ProbabilityChart({ rows }) {
  return <Stack>{rows.map(({ label, value, detail }) => <Stack key={label}>
    <Label numeric>{label} · {detail}</Label>
    <BarTrack fraction={value} />
  </Stack>)}</Stack>;
}

export function ForecastBand({ label, data, actual, format }) {
  const palette = useContext(Theme);
  if (!data) return null;
  const { low, high, point } = data;
  const maximum = Math.max(1, high, point ?? 0, actual ?? 0);
  const x = value => 8 + value / maximum * 244;
  return <Stack>
    <Label bold>{label}</Label>
    <Label muted numeric>Beklenen aralık · {format(low)} – {format(high)}</Label>
    {point != null && <Label numeric>Tahmin · {format(point)}</Label>}
    {actual != null && <Label numeric>Gerçekleşen · {format(actual)}</Label>}
    <Svg width="100%" height={28} viewBox="0 0 260 28" preserveAspectRatio="none" accessible={false}>
      <Line x1={8} x2={252} y1={14} y2={14} stroke={palette.border} strokeWidth={2} />
      <Line x1={x(low)} x2={x(high)} y1={14} y2={14} stroke={palette.accentText} strokeWidth={7} strokeLinecap="round" />
      {point != null && <Circle cx={x(point)} cy={14} r={5} fill={palette.surface} stroke={palette.text} strokeWidth={1.5} />}
      {actual != null && <Line x1={x(actual)} x2={x(actual)} y1={4} y2={24} stroke={palette.text} strokeWidth={2} />}
    </Svg>
  </Stack>;
}

const styles = StyleSheet.create({
  tooltip: { position: 'absolute', top: 0, alignSelf: 'center' },
  days: { flexDirection: 'row', marginTop: space.xs },
  day: { flex: 1, textAlign: 'center' },
  summary: { marginTop: space.sm },
});
