import React, { useContext, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path } from 'react-native-svg';
import { trendPointIndex } from '../chart-selection';
import { Box, EmptyState, Label, Row, Theme } from '../ui';
import { comparisonPath } from './comparison-data';

export const dayLabel = day => shortDate.format(new Date(day + 'T00:00:00Z'));
const shortDate = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const series = [['actual', 'Gerçekleşen'], ['forecast', 'AI tahmini']];
const width = 280;
const height = 112;

export function ComparisonChart({ days, format, metric }) {
  const palette = useContext(Theme);
  const [plotWidth, setPlotWidth] = useState(0);
  const [selected, setSelected] = useState(null);
  const values = days.flatMap(day => series.map(([key]) => day[key])).filter(value => value != null);
  if (!values.length) return <EmptyState>Grafik için veri yok.</EmptyState>;

  const max = Math.max(1, ...values);
  const points = key => days.map((day, index) => day[key] == null ? null : [
    (index + 0.5) * width / days.length,
    height - 10 - day[key] * 90 / max,
  ]);
  const active = days[selected];
  const colors = { actual: palette.accentText, forecast: palette.text };
  function detail(day) {
    return series.map(([key, label]) => label + ': ' + (day?.[key] == null ? 'Veri yok' : format(day[key]))).join(' · ');
  }

  const last = days.length - 1;
  return <Box>
    <Row>
      <Label bold style={{ color: colors.actual }}>━ Gerçekleşen</Label>
      <Label style={{ color: colors.forecast }}>┄ AI tahmini</Label>
    </Row>
    <View accessible accessibilityRole="image"
      accessibilityLabel={metric + '. ' + dayLabel(days[last].date) + '. ' + detail(days[last])}
      onLayout={event => setPlotWidth(event.nativeEvent.layout.width)}>
      <Svg width="100%" height={height} viewBox={'0 0 ' + width + ' ' + height} preserveAspectRatio="none">
        {[12, 57, 102].map(y => <Line key={y} x1={0} x2={width} y1={y} y2={y} stroke={palette.border} />)}
        {series.map(([key]) => {
          const data = points(key);
          return <React.Fragment key={key}>
            <Path d={comparisonPath(data)} fill="none" stroke={colors[key]} strokeWidth={2.5}
              strokeDasharray={key === 'forecast' ? '5 4' : undefined} />
            {data.map((point, index) => point && (data.length <= 8 || !data[index + 1] || !data[index - 1] || index === selected)
              ? <Circle key={days[index].date} cx={point[0]} cy={point[1]} r={index === selected ? 4 : 2.5} fill={colors[key]} /> : null)}
          </React.Fragment>;
        })}
      </Svg>
      {active && <View pointerEvents="none" style={styles.tooltip}>
        <Box><Label size={12}>{dayLabel(active.date)} · {detail(active)}</Label></Box>
      </View>}
      <Pressable accessible={false} style={StyleSheet.absoluteFill}
        onPressIn={event => setSelected(trendPointIndex(event.nativeEvent.locationX, plotWidth, days.length))}
        onPressOut={() => setSelected(null)} />
    </View>
    <View style={styles.dates}>
      {[0, Math.floor(last / 2), last].filter((value, index, all) => all.indexOf(value) === index).map(index =>
        <Label key={days[index].date} muted size={12}>{dayLabel(days[index].date)}</Label>)}
    </View>
  </Box>;
}

const styles = StyleSheet.create({
  tooltip: { position: 'absolute', top: 0, alignSelf: 'center' },
  dates: { flexDirection: 'row', justifyContent: 'space-between' },
});
