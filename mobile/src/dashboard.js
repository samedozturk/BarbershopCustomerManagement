import React, { useContext, useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AlertBell, alertReasons, alertWeek } from './alerts';
import { addDays, istanbulDateTime, money, query, time, today } from './api';
import { TrendChart } from './charts';
import { recordDiagnostic } from './diagnostics';
import { Banner, Box, Button, Chip, EmptyState, Label, Result, Row, Screen, Section, Stack, StatCard, Theme, Title, useLoad } from './ui';
import { radius, space, type } from './theme';

export function Dashboard({ prefix, business, owner, go, message, noticeRevision, shortcut, dataVersion }) {
  const palette = useContext(Theme);
  const day = today();
  const tomorrow = addDays(day, 1);
  const revenue = useLoad(prefix + '/revenue-summary?' + query({
    from: istanbulDateTime(day), to: istanbulDateTime(tomorrow),
  }), dataVersion);
  const statistics = useLoad(prefix + '/visit-statistics?' + query({
    from: addDays(day, -6), to: tomorrow, page_size: 1,
  }), dataVersion);
  const visits = useLoad(prefix + '/visits?page_size=3', dataVersion);
  const sessions = useLoad(prefix + '/service-sessions', dataVersion);
  const alerts = useLoad(owner ? prefix + '/alerts?unseen=true' : null, dataVersion);
  const pending = sessions.data?.length;
  const latest = alerts.data?.items?.[0];

  useEffect(() => {
    if (revenue.data && visits.data) recordDiagnostic('summary_ready');
  }, [revenue.data, visits.data]);
  const visibleLoads = [revenue, statistics, visits, sessions, ...(owner ? [alerts] : [])];
  return <Screen shortcut={shortcut} refresh={visibleLoads}>
    <View style={styles.header}>
      <View style={styles.identity}>
        <Title>{business.name}</Title>
        <View style={[styles.role, { backgroundColor: palette.elevated }]}>
          <Label muted size={type.caption}>{owner ? 'İşletme sahibi' : 'Çalışan'}</Label>
        </View>
      </View>
      {owner && <AlertBell count={alerts.data?.unseen_count} onPress={() => go('alerts')} />}
    </View>
    <ConfirmationNotice key={noticeRevision} message={message} />
    <Section title="Bugün">
      <Result load={revenue}>{data => <StatCard
        label={owner ? 'Günlük işletme geliri' : 'Kendi ziyaretlerimden günlük gelir'}
        value={money(data.total_amount)} detail={data.visit_count + ' ziyaret'} />}</Result>
    </Section>
    <Row>
      <Button title={owner ? 'İşletme istatistikleri' : 'İstatistiklerim'} onPress={() => go('reports')} />
      <Button title={pending ? 'Bekleyen oturumlar · ' + pending : 'Bekleyen oturumlar'} onPress={() => go('sessions')} />
    </Row>
    {latest && <Box highlighted>
      <Label bold>Haftalık uyarı</Label>
      <Label muted>{alertWeek(latest.week_start)}</Label>
      {alertReasons(latest).map(reason => <Label key={reason}>{reason}</Label>)}
      <Row><Button title="Uyarıları gör" onPress={() => go('alerts')} /></Row>
    </Box>}
    <Section title="Son 7 gün">
      <Result load={statistics}>{data => <WeeklyTrend daily={data.daily} />}</Result>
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

function WeeklyTrend({ daily }) {
  const [metric, setMetric] = useState('total_amount');
  if (!daily?.some(day => day.visit_count > 0)) return <EmptyState>Son 7 günde ziyaret kaydı yok.</EmptyState>;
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
});
