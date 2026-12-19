import { CameraAlerts } from './live-chairs';
import React, { useContext, useEffect, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { addDays, query } from './api';
import { alertWeek, WeeklyForecastResult } from './reporting/weekly-summary';
import { useAutoRefresh } from './navigation';
import { Api, Box, Button, EmptyState, Feedback, Label, NavigationRow, Result, Screen, Section, Theme, Title, useLoad } from './ui';
import { radius, space } from './theme';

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

export function faceReminder(status) {
  if (status?.status === 'missing') return 'Çalışan yüz kaydını oluştur';
  if (status?.status === 'needs_refresh') return 'Çalışan yüz kaydını yenile';
  return null;
}

export function inboxCount(owner, alerts, faceStatus) {
  return (owner ? alerts?.unseen_count ?? 0 : 0) + Number(Boolean(faceReminder(faceStatus)));
}

export function Inbox({ alerts, faceStatus, owner, go }) {
  const palette = useContext(Theme);
  const { offline, unmatched } = useContext(CameraAlerts);
  const reminder = faceReminder(faceStatus.data);
  const unread = owner ? alerts.data?.items.filter(alert => !alert.seen) ?? [] : [];
  const empty = !unmatched && !offline.length && faceStatus.data && !faceStatus.error && !faceStatus.loading && !reminder &&
    (!owner || (alerts.data && !alerts.error && !alerts.loading && !unread.length));
  return <Screen refresh={owner ? [alerts, faceStatus] : [faceStatus]}>
    <Title>Bildirim kutusu</Title>
    {unmatched > 0 && <Box>
      <Label bold>{unmatched} oturumda yüz eşleşmesi bulunamadı</Label>
      <Button title="Müşteri seç" onPress={() => go('sessions')} />
    </Box>}
    {offline.map(email => <Box key={email}>
      <Label bold style={{ color: palette.warning }}>Kamera bağlantısı kesildi</Label>
      {owner && <Label>{email}</Label>}
      <Label muted>Yayın uygulamasını ve Wi-Fi bağlantısını kontrol et.</Label>
      {owner && <Button title="Kamera atamaları" onPress={() => go('cameras')} />}
    </Box>)}
    <Result load={faceStatus}>{() => reminder && <NavigationRow title={reminder}
      icon="person-circle-outline" onPress={() => go('employee-face')}>
      <View style={[styles.dot, { backgroundColor: palette.accent }]} />
    </NavigationRow>}</Result>
    {owner && <Result load={alerts}>{() => unread.map(alert => <NavigationRow key={alert.week_start}
      title={reportTitle(alert.week_start)} icon="notifications-outline"
      onPress={() => go('weekly-report', { weekStart: alert.week_start, notified: true })}>
      <View style={[styles.dot, { backgroundColor: palette.accent }]} />
    </NavigationRow>)}</Result>}
    {empty && <EmptyState>Görülmemiş bildirim yok.</EmptyState>}
  </Screen>;
}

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

const styles = StyleSheet.create({
  bell: { position: 'relative', width: 48, height: 48, borderWidth: 1, borderRadius: radius.control, alignItems: 'center', justifyContent: 'center' },
  badge: { position: 'absolute', right: -4, top: -4, minWidth: 19, minHeight: 19, paddingHorizontal: space.xs, borderRadius: 10, alignItems: 'center', justifyContent: 'center' },
  dot: { width: 8, height: 8, borderRadius: 4 },
});
