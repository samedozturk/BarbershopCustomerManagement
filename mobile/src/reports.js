import React, { useContext, useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { DateField } from './date-field';
import { alertWeek, WeeklyForecastResult } from './alerts';
import { recordDiagnostic } from './diagnostics';
import { useAutoRefresh } from './navigation';
import { addDays, money, query, time, today, validDayRange, weekStart } from './api';
import { BarChart, ForecastBand, TrendChart } from './charts';
import { Banner, Box, Button, Chip, Divider, EmptyState, Feedback, Label, Pagination, Result, Row, Screen, Section, Stack, StatCard, Theme, Title, useLoad } from './ui';
import { ReturnCandidates, segmentLabels } from './visits';
import { radius, space } from './theme';

const numberFormatter = new Intl.NumberFormat('tr-TR', { maximumFractionDigits: 2 });
const shareFormatter = new Intl.NumberFormat('tr-TR', { style: 'percent', maximumFractionDigits: 1 });
const number = value => value == null ? '—' : numberFormatter.format(value);
const share = (value, total) => total > 0 ? ' · ' + shareFormatter.format(value / total) : '';
const cents = value => money(value / 100);
const memberName = member => member.email ?? (member.membership_id == null ? 'Atanmamış' : 'Silinmiş hesap');
const predictionEmpty = <EmptyState>Bu tarih için tahmin bulunmuyor. Ziyaret verisi biriktikçe tahminler hazırlanır.</EmptyState>;

const categories = [
  ['overview', 'Genel'], ['distribution', 'Dağılım'], ['customers', 'Müşteriler'], ['forecast', 'Tahminler'],
];

export function Reports({ prefix, owner, message, go, dataVersion }) {
  const palette = useContext(Theme);
  const [category, setCategory] = useState('overview');
  const [forecastDate, setForecastDate] = useState(today);
  const [forecastDays, setForecastDays] = useState(1);
  const selected = !owner && category === 'forecast' ? 'overview' : category;
  const header = <>
    <Title>{owner ? 'İşletme istatistikleri' : 'İstatistiklerim'}</Title>
    <Banner message={message} />
    <View style={[reportStyles.tabs, { backgroundColor: palette.elevated }]}>
      {categories.filter(([id]) => owner || id !== 'forecast').map(([id, label]) =>
        <Chip key={id} title={label} selected={selected === id} onPress={() => setCategory(id)} />)}
    </View>
  </>;
  return <>
    <Statistics prefix={prefix} owner={owner} dataVersion={dataVersion} header={header} category={selected} />
    {selected === 'forecast' && <Forecasts prefix={prefix} go={go} dataVersion={dataVersion} header={header}
      day={forecastDate} setDay={setForecastDate} days={forecastDays} setDays={setForecastDays} />}
  </>;
}

function Statistics({ prefix, owner, dataVersion, header, category }) {
  const day = today();
  const tomorrow = addDays(day, 1);
  const [from, setFrom] = useState(addDays(day, -6));
  const [to, setTo] = useState(tomorrow);
  const [compareFrom, setCompareFrom] = useState(addDays(day, -13));
  const [compareTo, setCompareTo] = useState(addDays(day, -6));
  const [custom, setCustom] = useState(false);
  const [filter, setFilter] = useState({ from, to });
  const [page, setPage] = useState(1);
  const [error, setError] = useState(null);
  const showing = category !== 'forecast';
  const statistics = useLoad(showing ? prefix + '/visit-statistics?' + query({ ...filter, page }) : null, dataVersion);
  const segments = useLoad(category === 'customers' ? prefix + '/customers/segment-counts' : null, dataVersion);
  useAutoRefresh(statistics, segments);
  useEffect(() => {
    if (statistics.data) recordDiagnostic('summary_ready');
  }, [statistics.data]);

  function load(next) {
    setError(null);
    setPage(1);
    setFilter(next);
    statistics.reload();
  }

  function preset(start) {
    setFrom(start);
    setTo(tomorrow);
    setCustom(false);
    load({ from: start, to: tomorrow });
  }

  function apply() {
    if (!validDayRange(from, to) || custom && !validDayRange(compareFrom, compareTo)) {
      setError('Geçerli bir başlangıç ve hariç bitiş tarihi seçin. Bir dönem en fazla 366 gün olabilir.');
      return;
    }
    if (custom && compareTo > from) {
      setError('Karşılaştırma dönemi, seçilen dönem başlamadan bitmeli.');
      return;
    }
    load({ from, to, ...(custom && { compare_from: compareFrom, compare_to: compareTo }) });
  }

  if (!showing) return null;
  return <Screen refresh={category === 'customers' ? [statistics, segments] : [statistics]}>
    {header}
    <Box><Section title="Dönem">
      <Row>
        <Chip title="Bu hafta" onPress={() => preset(weekStart(day))} />
        <Chip title="Son 7 gün" onPress={() => preset(addDays(day, -6))} />
        <Chip title="Bu ay" onPress={() => preset(day.slice(0, 7) + '-01')} />
      </Row>
      <Row>
        <DateField label="Başlangıç" value={from} onChange={setFrom} />
        <DateField label="Bitiş (hariç)" value={to} onChange={setTo} />
      </Row>
      <Row><Button variant="ghost" title="Özel karşılaştırma dönemi" selected={custom} onPress={() => setCustom(!custom)} /></Row>
      {custom && <Row>
        <DateField label="Karşılaştırma başlangıcı" value={compareFrom} onChange={setCompareFrom} />
        <DateField label="Karşılaştırma bitişi (hariç)" value={compareTo} onChange={setCompareTo} />
      </Row>}
      <Feedback error={error} />
      <Button title="Dönemi göster" primary onPress={apply} />
    </Section></Box>
    <Result load={statistics}>{data => <StatisticsContent data={data} owner={owner} segments={segments} setPage={setPage} category={category} />}</Result>
  </Screen>;
}

const reportStyles = StyleSheet.create({
  tabs: { flexDirection: 'row', alignSelf: 'flex-start', flexWrap: 'wrap', gap: space.xs, borderRadius: radius.control, padding: space.xs },
});

function StatisticsContent({ data, owner, segments, setPage, category }) {
  const period = data.current_period;
  const comparison = data.comparison_period;
  const customers = data.customers;
  const total = Number(period.total_amount);
  const services = data.services ?? [];
  if (category === 'overview') return <Section title="Gelir özeti">
      <StatCard label={period.from + ' – ' + period.to + ' (bitiş hariç)'}
        value={money(period.total_amount)} detail={number(period.visit_count) + ' ziyaret'} />
      <Label numeric>Ortalama ziyaret tutarı · {money(period.average_amount)}</Label>
      <Label muted>Karşılaştırma · {comparison.from} – {comparison.to} (bitiş hariç)</Label>
      <Label numeric>Önceki dönem · {number(comparison.visit_count)} ziyaret · {money(comparison.total_amount)}</Label>
      <Label numeric>Değişim · {number(data.change.visit_count)} ziyaret · {money(data.change.total_amount)}</Label>
      <Label numeric>Ortalama tutar değişimi · {money(data.change.average_amount)}</Label>
      <DailyTrend daily={data.daily} />
    </Section>;
  if (category === 'distribution') return <>
    {owner && data.employees && <Section title="Çalışanlara göre gelir">
      <BarChart empty="Bu dönemde ziyaret kaydı yok." rows={data.employees.map(employee => ({
        id: employee.membership_id ?? 'unassigned', label: memberName(employee), value: Number(employee.total_amount),
        detail: number(employee.visit_count) + ' ziyaret · ' + money(employee.total_amount) + share(employee.total_amount, total)
          + ' · Ortalama ' + money(employee.average_amount),
      }))} />
    </Section>}
    <Section title="Hizmetler">
      <BarChart empty="Bu dönemde hizmet kaydı yok." rows={services.map(service => ({
        id: service.service_id, label: service.name, value: Number(service.total_amount),
        detail: number(service.use_count) + ' işlem · ' + money(service.total_amount) + share(service.total_amount, total),
      }))} />
    </Section>
  </>;
  return <>
    <Section title="Müşteri davranışı">
      <Label numeric>Yeni müşteri · {number(customers.new_count)}</Label>
      <Label numeric>Tekrar gelen · {number(customers.returning_count)}</Label>
      <Label numeric>Tipik ziyaret aralığı · {customers.median_visit_gap_days == null ? '—' : number(customers.median_visit_gap_days) + ' gün'}</Label>
      <Label bold>Güncel müşteri segmentleri</Label>
      <Label muted>Segmentler bugünkü müşteri durumunu gösterir ve seçilen dönemden bağımsızdır.</Label>
      <Result load={segments}>{counts => {
        const totalCustomers = Object.values(counts).reduce((sum, count) => sum + count, 0);
        const rows = Object.entries(segmentLabels).filter(([key]) => counts[key] > 0).map(([key, label]) => ({
          label, value: counts[key], detail: number(counts[key]) + ' müşteri' + share(counts[key], totalCustomers),
        }));
        return <BarChart rows={rows} empty="Henüz müşteri kaydı yok." />;
      }}</Result>
    </Section>
    <Section title={number(customers.inactive.threshold_days) + ' gündür gelmeyenler'}>
      {customers.inactive.items?.length ? customers.inactive.items.map(customer => <Stack key={customer.customer_id}>
        <Label bold>{customer.name}</Label>
        <Label muted>Son ziyaret · {time(customer.last_visit_at)} · {number(customer.days_since_last_visit)} gün önce</Label>
        <Divider />
      </Stack>) : <EmptyState>Bu grupta müşteri yok.</EmptyState>}
      <Pagination data={customers.inactive} setPage={setPage} />
    </Section>
  </>;
}

function DailyTrend({ daily }) {
  const [showRevenue, setShowRevenue] = useState(true);
  if (!daily?.some(day => day.visit_count > 0)) return <EmptyState>Bu dönemde ziyaret kaydı yok.</EmptyState>;
  const metric = showRevenue ? 'total_amount' : 'visit_count';
  return <Box>
    <Label bold>Günlük değişim</Label>
    <Row>
      <Chip title="Gelir" selected={showRevenue} onPress={() => setShowRevenue(true)} />
      <Chip title="Ziyaret" selected={!showRevenue} onPress={() => setShowRevenue(false)} />
    </Row>
    <TrendChart days={daily.map(day => ({ date: day.date, value: Number(day[metric]) }))}
      metric={showRevenue ? 'Günlük gelir' : 'Günlük ziyaret'} format={showRevenue ? money : number} />
  </Box>;
}

function Forecasts({ prefix, go, dataVersion, header, day, setDay, days, setDays }) {
  const daily = useLoad(prefix + '/forecasts/intraday?' + query({ date: day }), dataVersion);
  const weekly = useLoad(prefix + '/forecasts/weekly?' + query({ week_start: weekStart(day) }), dataVersion);
  const business = useLoad(prefix + '/forecasts/business?' + query({ start_date: day, days }), dataVersion);
  useAutoRefresh(daily, weekly, business);

  return <Screen refresh={[daily, weekly, business]}>
    {header}
    <DateField label="Tahmin tarihi" value={day} onChange={setDay} />
    <Section title="Gün içi yoğunluk">
      <Result load={daily}>{data => {
        if (!data.forecast) return predictionEmpty;
        const periods = [['Sabah', 'morning'], ['Öğleden sonra', 'afternoon'], ['Akşam', 'evening']];
        const total = periods.reduce((sum, [, key]) => sum + Number(data.forecast[key]), 0);
        const rows = periods.map(([label, key]) => ({
          label, value: Number(data.forecast[key]), detail: number(data.forecast[key]) + ' beklenen ziyaret' + share(data.forecast[key], total),
        }));
        return <Box><Label muted>{data.date}</Label><BarChart rows={rows} /></Box>;
      }}</Result>
    </Section>
    <Section title="İşletme tahmini">
      <Row>{[1, 30].map(period => <Chip key={period} title={period + ' gün'} selected={days === period} onPress={() => setDays(period)} />)}</Row>
      <Result load={business}>{data => data.forecast ? <Box>
        <Label muted>{data.start_date} – {data.end_date} (bitiş hariç)</Label>
        <ForecastBand label="Ziyaret" data={data.forecast.visit_count} format={number} />
        <ForecastBand label="Gelir" data={data.forecast.revenue_cents} format={cents} />
        {data.forecast.employee_revenue && <Stack>
          <Divider />
          <Label bold>Çalışanlara göre tahmini gelir</Label>
          <Label muted>Çalışan payları son 28 günün gelirine göre hesaplanır.</Label>
          {data.forecast.employee_revenue.length ? data.forecast.employee_revenue.map(employee =>
            <ForecastBand key={employee.membership_id ?? 'unassigned'}
              label={memberName(employee) + share(employee.share, 1)} data={employee.revenue_cents} format={cents} />,
          ) : <EmptyState>Pay dağılımı için kayıtlı gelir yok.</EmptyState>}
        </Stack>}
      </Box> : predictionEmpty}</Result>
    </Section>
    <Section title="Haftalık tahmin">
      <Label muted>{alertWeek(weekStart(day))}</Label>
      <Result load={weekly}>{data => <WeeklyForecastResult data={data} />}</Result>
      <Button title="Hafta raporunu aç" onPress={() => go('weekly-report', { weekStart: weekStart(day) })} />
    </Section>
    <ReturnCandidates prefix={prefix} go={go} dataVersion={dataVersion} />
  </Screen>;
}
