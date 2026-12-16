import React, { useContext } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import Ionicons from '@expo/vector-icons/Ionicons';
import { addDays, money } from './api';
import { useAutoRefresh } from './navigation';
import { ActionFeedback, Api, Box, Button, EmptyState, Label, Result, Row, Screen, Stack, Theme, Title, useAction, useLoad } from './ui';
import { radius, space, type } from './theme';

const weekDate = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' });
const formatDate = day => weekDate.format(new Date(day + 'T00:00:00Z'));
export const alertWeek = start => formatDate(start) + ' – ' + formatDate(addDays(start, 6));

export function alertReasons(alert) {
  return [
    alert.visits_below_expected && 'Ziyaret sayısı tahmin aralığının altında.',
    alert.visits_above_expected && 'Ziyaret sayısı tahmin aralığının üstünde.',
    alert.revenue_below_expected && 'Gelir tahmin aralığının altında.',
    alert.revenue_above_expected && 'Gelir tahmin aralığının üstünde.',
  ].filter(Boolean);
}

export function AlertBell({ count, onPress }) {
  const palette = useContext(Theme);
  return <Pressable accessibilityRole="button"
    accessibilityLabel={count > 0 ? 'Uyarılar, ' + count + ' görülmemiş' : 'Uyarılar'}
    onPress={onPress} style={({ pressed }) => [styles.bell, {
      backgroundColor: pressed ? palette.accentSurface : palette.surface, borderColor: palette.border,
    }]}>
    <Ionicons name="notifications-outline" size={23} color={palette.text} />
    {count > 0 && <View style={[styles.badge, { backgroundColor: palette.accent }]}>
      <Label bold size={10} style={{ color: palette.inverse }}>{count > 99 ? '99+' : count}</Label>
    </View>}
  </Pressable>;
}

export function WeeklyAlerts({ prefix, dataVersion, refreshWorkspace }) {
  const api = useContext(Api);
  const list = useLoad(prefix + '/alerts', dataVersion);
  useAutoRefresh(list);
  const action = useAction();
  return <Screen refresh={[list]}>
    <Title>Haftalık uyarılar</Title>
    <ActionFeedback action={action} checkTitle="Uyarıları kontrol et" onCheck={() => {
      action.clearError();
      refreshWorkspace();
    }} />
    <Result load={list}>{data => data.items.length ? data.items.map(alert =>
      <AlertCard key={alert.week_start} alert={alert}
        disabled={action.busy || action.uncertain || list.loading} seen={() => action.run(async () => {
          await api(prefix + '/alerts/' + encodeURIComponent(alert.week_start) + '/seen', { method: 'POST' });
          refreshWorkspace();
        })} />,
    ) : <EmptyState>Yeni uyarı yok.</EmptyState>}</Result>
  </Screen>;
}

function AlertCard({ alert, seen, disabled }) {
  const palette = useContext(Theme);
  const bounds = alert.forecast;
  return <Box highlighted={!alert.seen}>
    <Stack>
      <View style={styles.cardHeader}>
        <Label bold style={styles.week}>{alertWeek(alert.week_start)}</Label>
        {!alert.seen && <Label size={type.caption} style={{ color: palette.accentText }}>Görülmedi</Label>}
      </View>
      {alertReasons(alert).map(reason => <Label key={reason}>{reason}</Label>)}
      <Label muted numeric>Beklenen ziyaret · {bounds.visit_low} – {bounds.visit_high}</Label>
      <Label numeric>Gerçekleşen ziyaret · {alert.actual.visit_count}</Label>
      <Label muted numeric>Beklenen gelir · {money(bounds.revenue_low_cents / 100)} – {money(bounds.revenue_high_cents / 100)}</Label>
      <Label numeric>Gerçekleşen gelir · {money(alert.actual.revenue_cents / 100)}</Label>
      {!alert.seen && <Row><Button title="Görüldü olarak işaretle" disabled={disabled} onPress={seen} /></Row>}
    </Stack>
  </Box>;
}

const styles = StyleSheet.create({
  bell: { position: 'relative', width: 48, height: 48, borderWidth: 1, borderRadius: radius.control, alignItems: 'center', justifyContent: 'center' },
  badge: { position: 'absolute', right: -4, top: -4, minWidth: 19, minHeight: 19, paddingHorizontal: space.xs, borderRadius: 10, alignItems: 'center', justifyContent: 'center' },
  cardHeader: { flexDirection: 'row', alignItems: 'center', gap: space.sm },
  week: { flex: 1 },
});
