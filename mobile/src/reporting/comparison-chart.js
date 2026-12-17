import React, { useContext, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Svg, { Circle, Line, Path } from 'react-native-svg';
import { trendPointIndex } from '../chart-selection';
import { Box, Divider, EmptyState, Label, Row, Theme } from '../ui';
import { comparisonDateIndices, comparisonPath, comparisonTicks } from './comparison-data';

export const dayLabel = day => shortDate.format(new Date(day + 'T00:00:00Z'));
const shortDate = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'short', timeZone: 'UTC' });
const month = new Intl.DateTimeFormat('tr-TR', { month: 'short', timeZone: 'UTC' });
const fullDate = new Intl.DateTimeFormat('tr-TR', { dateStyle: 'full', timeZone: 'UTC' });
const axisNumber = new Intl.NumberFormat('tr-TR');
const series = [['actual', 'Gerçekleşen'], ['forecast', 'AI tahmini']];
const width = 280;
const height = 152;
const inset = 10;
const dayActions = [{ name: 'increment', label: 'Sonraki gün' }, { name: 'decrement', label: 'Önceki gün' }];

export function ComparisonChart({ days, today, tomorrow, format, revenue, selectedDate, onSelectDate }) {
  const palette = useContext(Theme);
  const [plotWidth, setPlotWidth] = useState(0);
  const values = days.flatMap(day => series.map(([key]) => day[key])).filter(value => value != null);
  if (!values.length) return <EmptyState>Grafik için veri yok.</EmptyState>;

  const unit = revenue ? 100 : 1;
  const ticks = comparisonTicks(Math.max(...values), unit);
  const selected = days.findIndex(day => day.date === selectedDate);
  const active = days[selected];
  const todayIndex = days.findIndex(day => day.date === today);
  const colors = { actual: palette.accentText, forecast: palette.text };
  const xAt = index => (index + 0.5) * width / days.length;
  const yAt = value => height - inset - value * (height - 2 * inset) / ticks[0];
  const points = key => days.map((day, index) => day[key] == null ? null : [xAt(index), yAt(day[key])]);
  const detail = (day, key) => day[key] == null ? 'Veri yok' : format(day[key]);
  const activeDate = active && fullDate.format(new Date(active.date + 'T00:00:00Z'));
  const longRange = days.length > 8;
  const selectDay = index => {
    const day = days[index];
    if (day) onSelectDate(day.date);
  };

  return <Box>
    <Row>
      <Label bold style={{ color: colors.actual }}>━ Gerçekleşen</Label>
      <Label style={{ color: colors.forecast }}>┄ AI tahmini</Label>
    </Row>
    <View style={styles.axes}>
      <View style={styles.ticks} importantForAccessibility="no-hide-descendants" accessibilityElementsHidden>
        {ticks.map(value => <Label key={value} muted numeric size={11} style={styles.tick}>
          {revenue ? '₺' : ''}{axisNumber.format(value / unit)}
        </Label>)}
      </View>
      <View style={styles.plot}>
        <Pressable accessible accessibilityRole="adjustable"
          accessibilityLabel={revenue ? 'Günlük gelir grafiği' : 'Günlük ziyaret grafiği'}
          accessibilityHint="Günleri değiştirmek için yukarı veya aşağı kaydırın"
          accessibilityValue={active ? { text: activeDate + '. Gerçekleşen ' + detail(active, 'actual') + '. AI tahmini ' + detail(active, 'forecast') } : undefined}
          accessibilityActions={dayActions}
          onAccessibilityAction={({ nativeEvent }) => {
            const index = selected === -1 ? Math.max(0, todayIndex) :
              selected + (nativeEvent.actionName === 'increment' ? 1 : -1);
            selectDay(index);
          }}
          onLayout={event => setPlotWidth(event.nativeEvent.layout.width)}
          onPress={({ nativeEvent }) => {
            const x = nativeEvent.locationX ?? (nativeEvent.detail > 0 ? nativeEvent.offsetX : undefined);
            selectDay(trendPointIndex(x, plotWidth, days.length) ?? Math.max(0, todayIndex));
          }}>
          <View pointerEvents="none">
            <Svg width="100%" height={height} viewBox={'0 0 ' + width + ' ' + height} preserveAspectRatio="none">
              {ticks.map(value => <Line key={value} x1={0} x2={width} y1={yAt(value)} y2={yAt(value)} stroke={palette.border} />)}
              {active && <Line x1={xAt(selected)} x2={xAt(selected)} y1={inset} y2={height - inset}
                stroke={palette.muted} strokeDasharray="3 3" />}
              {series.map(([key]) => {
                const data = points(key);
                return <React.Fragment key={key}>
                  <Path d={comparisonPath(data)} fill="none" stroke={colors[key]} strokeWidth={2.5}
                    strokeDasharray={key === 'forecast' ? '5 4' : undefined} />
                  {data.map((point, index) => point && (!longRange || !data[index + 1] || !data[index - 1] || index === selected)
                    ? <Circle key={days[index].date} cx={point[0]} cy={point[1]} r={index === selected ? 4 : 2.5} fill={colors[key]} /> : null)}
                </React.Fragment>;
              })}
            </Svg>
          </View>
        </Pressable>
        <View style={[styles.dates, longRange && styles.longDates]}
          importantForAccessibility="no-hide-descendants" accessibilityElementsHidden>
          {comparisonDateIndices(days.length).map(index => {
            const { date } = days[index];
            const relative = date === today ? 'Bugün' : date === tomorrow ? 'Yarın' : null;
            const emphasized = Boolean(relative) || index === selected;
            const label = relative ?? dayLabel(date);
            const center = (index + 0.5) / days.length * 100;
            const position = !longRange ? styles.dailyDate : relative
              ? [styles.endDate, date === tomorrow && styles.lastDate]
              : [styles.weeklyDate, { left: Math.max(0, center - 8) + '%' }];
            return <View key={date} style={position}>
              <Label muted={!emphasized} bold={emphasized} size={11}
                style={[styles.dateText, index === selected && { color: palette.accentText }]}
                numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.75}>
                {longRange || relative ? label : Number(date.slice(-2))}
              </Label>
              {!longRange && <Label muted size={10} style={styles.dateText} numberOfLines={1}>
                {relative ? Number(date.slice(-2)) : month.format(new Date(date + 'T00:00:00Z'))}
              </Label>}
            </View>;
          })}
        </View>
      </View>
    </View>
    <Divider />
    {active ? <View accessibilityLiveRegion="polite" style={styles.detail}>
      <Label bold>{activeDate}</Label>
      {series.map(([key, label]) => <View key={key} style={styles.detailRow}>
        <Label muted>{label}</Label><Label bold numeric>{detail(active, key)}</Label>
      </View>)}
    </View> : <Label muted size={13}>Değerleri görmek için grafikte bir güne dokun.</Label>}
  </Box>;
}

const styles = StyleSheet.create({
  axes: { flexDirection: 'row', gap: 6 },
  ticks: { height, justifyContent: 'space-between', alignItems: 'flex-end' },
  tick: { height: inset * 2, lineHeight: inset * 2 },
  plot: { flex: 1, minWidth: 0 },
  dates: { flexDirection: 'row', paddingTop: 3 },
  dailyDate: { flex: 1, minWidth: 0 },
  dateText: { textAlign: 'center' },
  longDates: { height: 35 },
  weeklyDate: { position: 'absolute', width: '16%', top: 3 },
  endDate: { position: 'absolute', right: '2%', top: 3 },
  lastDate: { top: 19, right: 0 },
  detail: { gap: 4 },
  detailRow: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', gap: 8 },
});
