import React, { useContext, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { addDays, money, query } from './api';
import { ForecastBand } from './charts';
import { useAutoRefresh } from './navigation';
import { Api, Box, Button, EmptyState, Feedback, Label, NavigationRow, Result, Screen, Section, Theme, Title, useLoad } from './ui';
import { radius, space } from './theme';

const weekDate = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' });
const formatDate = day => weekDate.format(new Date(day + 'T00:00:00Z'));
export const alertWeek = start => formatDate(start) + ' – ' + formatDate(addDays(start, 6));

const shortWeekDay = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric' });
const weekMonth = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'long' });

function reportTitle(start) {
  const finish = addDays(start, 6);
  const from = new Date(start + 'T00:00:00Z');
  const to = new Date(finish + 'T00:00:00Z');
  const first = start.slice(0, 7) === finish.slice(0, 7) ? shortWeekDay.format(from) : weekMonth.format(from);
  return first + '–' + weekMonth.format(to) + ' hafta raporu';
}

export function AlertBell({ count, onPress }) {
  const palette = useContext(Theme);
  return <Pressable accessibilityRole="button"
    accessibilityLabel={count > 0 ? 'Bildirim kutusu, ' + count + ' görülmemiş' : 'Bildirim kutusu'}
    onPress={onPress} style={({ pressed }) => [styles.bell, {
      backgroundColor: pressed ? palette.accentSurface : palette.surface, borderColor: palette.border,
    }]}>
    <Ionicons name="notifications-outline" size={23} color={palette.text} />
    {count > 0 && <View style={[styles.badge, { backgroundColor: palette.accent }]}>
      <Label bold size={10} style={{ color: palette.inverse }}>{count > 99 ? '99+' : count}</Label>
    </View>}
  </Pressable>;
}

export function WeeklyAlerts({ alerts, go }) {
  const palette = useContext(Theme);
  return <Screen refresh={[alerts]}>
    <Title>Bildirim kutusu</Title>
    <Result load={alerts}>{data => {
      const unread = data.items.filter(alert => !alert.seen);
      return unread.length ? unread.map(alert => <NavigationRow key={alert.week_start}
        title={reportTitle(alert.week_start)} icon="notifications-outline"
        onPress={() => go('weekly-report', { weekStart: alert.week_start, notified: true })}>
        <View style={[styles.dot, { backgroundColor: palette.accent }]} />
      </NavigationRow>) : <EmptyState>Görülmemiş bildirim yok.</EmptyState>;
    }}</Result>
  </Screen>;
}

const comparisons = { below: 'Aralığın altında', within: 'Aralık içinde', above: 'Aralığın üstünde' };
const count = new Intl.NumberFormat('tr-TR');
const cents = value => money(value / 100);

export function WeeklyReport({ prefix, weekStart, notified, alerts, dataVersion, refreshWorkspace }) {
  const api = useContext(Api);
  const weekly = useLoad(prefix + '/forecasts/weekly?' + query({ week_start: weekStart }), dataVersion);
  const alert = alerts.data?.items.find(item => item.week_start === weekStart);
  const unread = alert ? !alert.seen : Boolean(notified);
  const [markError, setMarkError] = useState(null);
  const [attempt, setAttempt] = useState(0);
  useAutoRefresh(weekly);

  useEffect(() => {
    if (!unread) return;
    let active = true;
    api(prefix + '/alerts/' + encodeURIComponent(weekStart) + '/seen', { method: 'POST' }).then(
      () => refreshWorkspace(),
      error => { if (active && error.status !== 404) setMarkError(error); },
    );
    return () => { active = false; };
  }, [api, prefix, weekStart, unread, attempt, refreshWorkspace]);

  return <Screen refresh={[weekly]}>
    <Title>Haftalık tahmin raporu</Title>
    <Section title={alertWeek(weekStart)}>
      {markError && <>
        <Feedback error={markError} />
        <Button title="Tekrar dene" onPress={() => { setMarkError(null); setAttempt(value => value + 1); }} />
      </>}
      <Result load={weekly}>{data => <WeeklyForecastResult data={data} />}</Result>
    </Section>
  </Screen>;
}

export function WeeklyForecastResult({ data }) {
  if (!data.forecast) return <EmptyState>Bu hafta için tahmin bulunmuyor.</EmptyState>;
  return <Box>
    <ForecastBand label="Ziyaret" data={{ low: data.forecast.visit_low, high: data.forecast.visit_high }}
      actual={data.actual?.visit_count} format={value => count.format(value)} />
    {data.actual && <Label muted>{comparisons[data.actual.visits_vs_forecast]}</Label>}
    <ForecastBand label="Gelir" data={{ low: data.forecast.revenue_low_cents, high: data.forecast.revenue_high_cents }}
      actual={data.actual?.revenue_cents} format={cents} />
    <Label muted>{data.actual ? comparisons[data.actual.revenue_vs_forecast] : 'Hafta kapanışı bekleniyor.'}</Label>
  </Box>;
}

const styles = StyleSheet.create({
  bell: { position: 'relative', width: 48, height: 48, borderWidth: 1, borderRadius: radius.control, alignItems: 'center', justifyContent: 'center' },
  badge: { position: 'absolute', right: -4, top: -4, minWidth: 19, minHeight: 19, paddingHorizontal: space.xs, borderRadius: 10, alignItems: 'center', justifyContent: 'center' },
  dot: { width: 8, height: 8, borderRadius: 4 },
});
