import { splitSessions } from './session-notices';
import React, { useContext, useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { addDays, istanbulDateTime, money, query, time, today } from './api';
import { averageDuration, peakHours } from './visit-insights';
import { LiveChairs } from './live-chairs';
import { TrendChart } from './charts';
import { recordDiagnostic } from './diagnostics';
import { useAutoRefresh } from './navigation';
import { Banner, Box, Button, Chip, Divider, EmptyState, Label, NavigationRow, Result, Row, Screen, Section, Stack, Theme, Title, useLoad } from './ui';
import { radius, space, type } from './theme';

export function Dashboard({ prefix, business, owner, go, message, noticeRevision, shortcut, dataVersion }) {
  const palette = useContext(Theme);
  const [trendDays, setTrendDays] = useState(7);
  const day = today();
  const tomorrow = addDays(day, 1);
  const revenue = useLoad(prefix + '/revenue-summary?' + query({
    from: istanbulDateTime(day), to: istanbulDateTime(tomorrow),
  }), dataVersion);
  const statistics = useLoad(prefix + '/visit-statistics?' + query({
    from: addDays(day, 1 - trendDays), to: tomorrow, page_size: 1,
  }), dataVersion);
  const visits = useLoad(prefix + '/visits?page_size=3', dataVersion);
  const sessions = useLoad(prefix + '/service-sessions', dataVersion);
  const pending = splitSessions(sessions.data).pending.length;
  useAutoRefresh(revenue, statistics, visits, sessions);

  useEffect(() => {
    if (revenue.data && visits.data) recordDiagnostic('summary_ready');
  }, [revenue.data, visits.data]);
  const visibleLoads = [revenue, statistics, visits, sessions];
  return <Screen shortcut={shortcut} refresh={visibleLoads}>
    <View style={styles.header}>
      <View style={styles.identity}>
        <Label muted size={type.caption}>{calendarDate.format(new Date(day + 'T12:00:00Z'))}</Label>
        <Title>{business.name}</Title>
        <View style={[styles.role, { backgroundColor: palette.accentSurface }]}>
          <Label size={type.caption} style={{ color: palette.accentText }}>{owner ? 'İşletme sahibi' : 'Çalışan'}</Label>
        </View>
      </View>
    </View>
    <ConfirmationNotice key={noticeRevision} message={message} />
    <Result load={revenue}>{data => <View style={[styles.revenue, { backgroundColor: palette.hero }]}>
      <Label style={{ color: palette.heroMuted }} size={type.label}>{owner ? 'Bugünkü işletme geliri' : 'Bugünkü gelirim'}</Label>
      <Label numeric size={38} style={{ color: palette.heroText, fontWeight: '700', letterSpacing: -1.2 }}>{money(data.total_amount)}</Label>
      <View style={[styles.revenueFooter, { borderTopColor: palette.heroLine }]}>
        <Label style={{ color: palette.heroMuted }} size={type.label}>Tamamlanan ziyaret</Label>
        <Label bold numeric style={{ color: palette.heroText }}>{visitCount.format(data.visit_count)}</Label>
      </View>
    </View>}</Result>
    <View style={[styles.shortcuts, { backgroundColor: palette.surface, borderColor: palette.border }]}>
      <NavigationRow title={owner ? 'İşletme istatistikleri' : 'İstatistiklerim'} icon="bar-chart-outline" onPress={() => go('reports')} />
      <Divider />
      <NavigationRow title={pending ? 'Bekleyen oturumlar · ' + pending : 'Bekleyen oturumlar'} icon="time-outline" onPress={() => go('sessions')} />
    </View>
    <LiveChairs owner={owner} />
    <DailySummary {...{ prefix, owner, dataVersion, day }} />
    <Section title={'Son ' + trendDays + ' gün'}>
      <Row>{[7, 30].map(days => <Chip key={days} title={'Son ' + days + ' gün'}
        selected={trendDays === days} onPress={() => setTrendDays(days)} />)}</Row>
      <Result load={statistics}>{data => <WeeklyTrend daily={data.daily} period={trendDays} />}</Result>
    </Section>
    <Section title="Son ziyaretler">
      <Result load={visits} empty="Henüz ziyaret kaydı yok.">{data => <>
        {data.items.map(visit => <Box key={visit.visit_id}>
          <Label bold>{visit.customer_name}</Label>
          <Label muted numeric>{time(visit.visited_at)} · {money(visit.total_amount)}</Label>
        </Box>)}
        <Row><Button title="Tümünü gör" variant="ghost" onPress={() => go('visits-tab')} /></Row>
      </>}</Result>
    </Section>
  </Screen>;
}

function DailySummary({ prefix, owner, dataVersion, day }) {
  const [yesterday, setYesterday] = useState(false);
  const date = yesterday ? addDays(day, -1) : day;
  const summary = useLoad(prefix + '/daily-summary?date=' + date, dataVersion);
  useAutoRefresh(summary);
  return <Section title={owner ? 'Gün sonu özeti' : 'Gün sonu özetim'}>
    <Row>
      <Chip title="Bugün" selected={!yesterday} onPress={() => setYesterday(false)} />
      <Chip title="Dün" selected={yesterday} onPress={() => setYesterday(true)} />
    </Row>
    <Result load={summary}>{data => data.visits === 0
      ? <EmptyState>Bu gün için tamamlanmış ziyaret yok.</EmptyState>
      : <Box>
        <Label bold numeric size={type.section}>{money(data.total_amount)}</Label>
        <Label>{data.customers} müşteri · {data.visits} ziyaret</Label>
        <Divider />
        <Label muted size={type.caption}>Ortalama hizmet süresi · {data.timed_visits} kamera oturumu</Label>
        <Label bold numeric>{averageDuration(data.average_seconds)}</Label>
        <Label muted size={type.caption}>En yoğun kayıt saatleri · Saat başına {data.peak_count} ziyaret</Label>
        <Label bold numeric>{peakHours(data.peak_hours)}</Label>
      </Box>}</Result>
  </Section>;
}

function ConfirmationNotice({ message }) {
  const [visible, setVisible] = useState(Boolean(message));
  useEffect(() => {
    if (!message) return;
    const timeout = setTimeout(() => setVisible(false), 5000);
    return () => clearTimeout(timeout);
  }, [message]);
  return <Banner message={visible ? message : null} />;
}

const visitCount = new Intl.NumberFormat('tr-TR');
const calendarDate = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'long', weekday: 'long', timeZone: 'UTC' });

function WeeklyTrend({ daily, period }) {
  const [metric, setMetric] = useState('total_amount');
  if (!daily?.some(day => day.visit_count > 0)) return <EmptyState>Son {period} günde ziyaret kaydı yok.</EmptyState>;
  const showRevenue = metric === 'total_amount';
  const days = daily.map(day => ({ date: day.date, value: Number(day[metric]) }));
  const format = showRevenue ? money : value => visitCount.format(value) + ' ziyaret';
  const total = days.reduce((sum, day) => sum + day.value, 0);
  return <Box>
    <Stack>
      <Row>
        <Chip title="Gelir" selected={showRevenue} onPress={() => setMetric('total_amount')} />
        <Chip title="Ziyaret" selected={!showRevenue} onPress={() => setMetric('visit_count')} />
      </Row>
      <Label bold numeric>{format(total)}</Label>
      <TrendChart days={days} metric={showRevenue ? 'Günlük gelir' : 'Günlük ziyaret'} format={format} />
    </Stack>
  </Box>;
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: space.lg },
  identity: { flex: 1, gap: space.xs },
  role: { alignSelf: 'flex-start', borderRadius: radius.control, paddingHorizontal: space.sm, paddingVertical: space.xs },
  revenue: { padding: space.xl, gap: space.sm, borderRadius: radius.card },
  revenueFooter: { marginTop: space.sm, paddingTop: space.md, borderTopWidth: StyleSheet.hairlineWidth,
    flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', gap: space.sm, alignItems: 'center' },
  shortcuts: { borderRadius: radius.card, borderWidth: 1, paddingHorizontal: space.xs, paddingVertical: space.xs },
});
