import React, { useEffect, useState } from 'react';
import { recordDiagnostic } from './diagnostics';
import { addDays, money, query, time, today, weekStart } from './api';
import { Banner, Box, Button, Divider, Feedback, Field, Label, Pagination, Result, Row, Screen, Section, Stack, StatCard, Title, useLoad } from './ui';
import { ReturnCandidates } from './visits';

function midnight(date) {
  return date + 'T00:00:00+03:00';
}

export function Dashboard({ prefix, business, go, message, shortcut, dataVersion }) {
  const day = today();
  const revenue = useLoad(prefix + '/revenue-summary?' + query({ from: midnight(day), to: midnight(addDays(day, 1)) }), dataVersion);
  const visits = useLoad(prefix + '/visits?page_size=3', dataVersion);
  const sessions = useLoad(prefix + '/service-sessions', dataVersion);
  const pending = sessions.data?.length;
  useEffect(() => {
    if (revenue.data && visits.data) recordDiagnostic('summary_ready');
  }, [revenue.data, visits.data]);
  return <Screen shortcut={shortcut} refresh={[revenue, visits, sessions]}>
    <Title>{business.name}</Title>
    <Banner message={message} />
    <Label muted>{business.role === 'owner' ? 'İşletme sahibi' : 'Çalışan'}</Label>
    <Section title="Bugün">
      <Result load={revenue}>{data => <StatCard
        label={business.role === 'owner' ? 'Günlük işletme geliri' : 'Kendi ziyaretlerimden günlük gelir'}
        value={money(data.total_amount)} detail={data.visit_count + ' ziyaret'} />}</Result>
    </Section>
    <Row>
      <Button title={business.role === 'owner' ? 'İşletme istatistikleri' : 'İstatistiklerim'} onPress={() => go('reports')} />
      <Button title={pending ? 'Bekleyen oturumlar · ' + pending : 'Bekleyen oturumlar'} onPress={() => go('sessions')} />
    </Row>
    <Section title="Son ziyaretler">
      <Result load={visits} empty="Henüz ziyaret kaydı yok.">{data => data.items?.map(visit => <Box key={visit.visit_id}>
        <Label bold>{visit.customer_name}</Label>
        <Label muted>{time(visit.visited_at)} · {money(visit.total_amount)}</Label>
      </Box>)}</Result>
    </Section>
  </Screen>;
}

function validDay(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(value + 'T00:00:00Z');
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value;
}

function DateField({ label, value, onChangeText }) {
  return <Field {...{ label, value, onChangeText }} placeholder="YYYY-AA-GG" autoCapitalize="none" autoCorrect={false} />;
}

export function Reports({ prefix, owner, message, go, dataVersion }) {
  const [tab, setTab] = useState('statistics');
  const header = <>
    <Title>{owner ? 'İşletme istatistikleri' : 'İstatistiklerim'}</Title>
    <Banner message={message} />
    <Row>
      <Button title="İstatistikler" selected={tab === 'statistics'} onPress={() => setTab('statistics')} />
      {owner && <Button title="Tahminler" selected={tab === 'forecast'} onPress={() => setTab('forecast')} />}
    </Row>
  </>;
  return tab === 'statistics' ? <Statistics prefix={prefix} owner={owner} dataVersion={dataVersion} header={header} />
    : <Forecasts prefix={prefix} owner={owner} go={go} dataVersion={dataVersion} header={header} />;
}

function Statistics({ prefix, owner, dataVersion, header }) {
  const day = today();
  const [from, setFrom] = useState(addDays(day, -6));
  const [to, setTo] = useState(addDays(day, 1));
  const [compareFrom, setCompareFrom] = useState('');
  const [compareTo, setCompareTo] = useState('');
  const [custom, setCustom] = useState(false);
  const [filter, setFilter] = useState({ from, to });
  const [page, setPage] = useState(1);
  const [error, setError] = useState(null);
  const statistics = useLoad(prefix + '/visit-statistics?' + query({ ...filter, page }), dataVersion);
  const revenue = useLoad(prefix + '/revenue-summary?' + query({ from: midnight(filter.from), to: midnight(filter.to) }), dataVersion);
  useEffect(() => {
    if (revenue.data && statistics.data) recordDiagnostic('summary_ready');
  }, [revenue.data, statistics.data]);
  const validRange = (start, end) => validDay(start) && validDay(end) && end > start && Date.parse(end) - Date.parse(start) <= 366 * 86400000;

  function apply() {
    if (!validRange(from, to) || custom && !validRange(compareFrom, compareTo)) {
      setError('Geçerli bir başlangıç ve hariç bitiş tarihi girin. Bir dönem en fazla 366 gün olabilir.');
      return;
    }
    setError(null);
    setPage(1);
    setFilter({ from, to, ...(custom && { compare_from: compareFrom, compare_to: compareTo }) });
    statistics.reload();
    revenue.reload();
  }

  return <Screen refresh={[statistics, revenue]}>
    {header}
    <DateField label="Başlangıç" value={from} onChangeText={setFrom} />
    <DateField label="Bitiş (hariç)" value={to} onChangeText={setTo} />
    <Row><Button title="Özel karşılaştırma dönemi" selected={custom} onPress={() => setCustom(!custom)} /></Row>
    {custom && <>
      <DateField label="Karşılaştırma başlangıcı" value={compareFrom} onChangeText={setCompareFrom} />
      <DateField label="Karşılaştırma bitişi (hariç)" value={compareTo} onChangeText={setCompareTo} />
    </>}
    <Feedback error={error} />
    <Button title="Dönemi göster" primary onPress={apply} />
    <Section title="Gelir özeti">
      <Result load={revenue}>{data => <Box>
        <Label bold>{money(data.total_amount)}</Label>
        <Label muted>{data.visit_count} ziyaret · {filter.from} – {filter.to}</Label>
      </Box>}</Result>
    </Section>
    <Result load={statistics}>{data => {
      const comparison = data.comparison_period;
      const customers = data.customers;
      const total = Number(data.current_period.total_amount);
      return <>
        <Section title="Dönem karşılaştırması">
            <Label muted>{comparison.from} – {comparison.to} (bitiş hariç)</Label>
            <Label>Önceki dönem · {comparison.visit_count} ziyaret · {money(comparison.total_amount)}</Label>
            <Label>Değişim · {data.change.visit_count} ziyaret · {money(data.change.total_amount)}</Label>
            <Label>Ortalama ziyaret tutarı · {money(data.current_period.average_amount)}</Label>
            <Label>Ortalama tutar değişimi · {money(data.change.average_amount)}</Label>
        </Section>
        {owner && data.employees && <Section title="Çalışanlara göre gelir">
          {data.employees.length ? data.employees.map(employee => {
            const name = employee.email ?? (employee.membership_id == null ? 'Atanmamış' : 'Silinmiş hesap');
            const share = total > 0 ? ' · %' + number(100 * Number(employee.total_amount) / total) : '';
            return <Stack key={employee.membership_id ?? 'unassigned'}>
              <Label bold>{name}</Label>
              <Label>{employee.visit_count} ziyaret · {money(employee.total_amount)}{share}</Label>
              <Label muted>Ziyaret ortalaması · {money(employee.average_amount)}</Label>
              <Divider />
            </Stack>;
          }) : <Label muted>Bu dönemde ziyaret kaydı yok.</Label>}
        </Section>}
        <Section title="Günlük kayıtlar">
          {data.daily?.map(day => <Stack key={day.date}>
            <Label bold>{day.date}</Label><Label>{day.visit_count} ziyaret · {money(day.total_amount)}</Label>
          <Divider /></Stack>)}
        </Section>
        <Section title="Hizmetler">
          {data.services?.length ? data.services.map(service => <Stack key={service.service_id}>
            <Label bold>{service.name}</Label><Label>{service.use_count} işlem · {money(service.total_amount)}</Label>
          <Divider /></Stack>) : <Label muted>Bu dönemde hizmet kaydı yok.</Label>}
        </Section>
        <Section title="Müşteri davranışı">
            <Label>Yeni müşteri · {customers.new_count}</Label>
            <Label>Tekrar gelen · {customers.returning_count}</Label>
            <Label>Tipik ziyaret aralığı · {customers.median_visit_gap_days == null ? '—' : customers.median_visit_gap_days + ' gün'}</Label>
        </Section>
        <Section title={customers.inactive.threshold_days + ' gündür gelmeyenler'}>
          {customers.inactive.items?.length ? customers.inactive.items.map(customer => <Stack key={customer.customer_id}>
            <Label bold>{customer.name}</Label><Label muted>Son ziyaret · {time(customer.last_visit_at)} · {customer.days_since_last_visit} gün önce</Label>
          <Divider /></Stack>) : <Label muted>Bu grupta müşteri yok.</Label>}
          <Pagination data={customers.inactive} setPage={setPage} />
        </Section>
      </>;
    }}</Result>
  </Screen>;
}

const comparisons = { below: 'Aralığın altında', within: 'Aralık içinde', above: 'Aralığın üstünde' };
const number = value => Number(value).toLocaleString('tr-TR', { maximumFractionDigits: 2 });
const cents = value => money(value / 100);

function Bounds({ label, data, format }) {
  return data ? <Label>{label} · {format(data.point)} ({format(data.low)} – {format(data.high)})</Label> : null;
}

function Forecasts({ prefix, owner, go, dataVersion, header }) {
  const [date, setDate] = useState(today);
  const [day, setDay] = useState(date);
  const [days, setDays] = useState(1);
  const [error, setError] = useState(null);
  const daily = useLoad(prefix + '/forecasts/intraday?' + query({ date: day }));
  const weekly = useLoad(owner ? prefix + '/forecasts/weekly?' + query({ week_start: weekStart(day) }) : null);
  const business = useLoad(owner ? prefix + '/forecasts/business?' + query({ start_date: day, days }) : null);
  const empty = <Label muted>Bu tarih için tahmin bulunmuyor.</Label>;

  return <Screen refresh={owner ? [daily, weekly, business] : [daily]}>
    {header}
    <DateField label="Tahmin tarihi" value={date} onChangeText={setDate} />
    <Feedback error={error} />
    <Button title="Tahminleri göster" primary onPress={() => {
      if (!validDay(date)) { setError('Geçerli bir tarih girin.'); return; }
      setError(null);
      setDay(date);
      daily.reload();
      weekly.reload();
      business.reload();
    }} />
    <Section title="Gün içi yoğunluk">
      <Result load={daily}>{data => data.forecast ? <Box>
        <Label muted>{data.date} · Beklenen ziyaret</Label>
        <Label>Sabah · {number(data.forecast.morning)}</Label>
        <Label>Öğleden sonra · {number(data.forecast.afternoon)}</Label>
        <Label>Akşam · {number(data.forecast.evening)}</Label>
      </Box> : empty}</Result>
    </Section>
    {owner && <>
      <Section title="İşletme tahmini">
        <Row>{[1, 30].map(period => <Button key={period} title={period + ' gün'} selected={days === period} onPress={() => setDays(period)} />)}</Row>
        <Result load={business}>{data => data.forecast ? <Box>
          <Label muted>{data.start_date} – {data.end_date} (bitiş hariç)</Label>
          <Bounds label="Ziyaret" data={data.forecast.visit_count} format={number} />
          <Bounds label="Gelir" data={data.forecast.revenue_cents} format={cents} />
          {data.forecast.employee_revenue && <Stack>
            <Divider />
            <Label bold>Çalışanlara göre gelir tahmini</Label>
            <Label muted>Son 28 günün gelir payına göre</Label>
            {data.forecast.employee_revenue.length ? data.forecast.employee_revenue.map(employee => (
              <Stack key={employee.membership_id ?? 'unassigned'}>
                <Label bold>{employee.email ?? (employee.membership_id == null ? 'Atanmamış' : 'Silinmiş hesap')}</Label>
                <Bounds label={'Pay %' + number(employee.share * 100)} data={employee.revenue_cents} format={cents} />
              </Stack>
            )) : <Label muted>Bu dönemde dağıtım için kayıtlı gelir yok.</Label>}
          </Stack>}
        </Box> : empty}</Result>
      </Section>
      <Section title="Haftalık tahmin">
        <Result load={weekly}>{data => data.forecast ? <Box>
          <Label muted>{data.week_start} – {data.week_end} (bitiş hariç)</Label>
          <Label>Ziyaret · {data.forecast.visit_low} – {data.forecast.visit_high}</Label>
          <Label>Gelir · {cents(data.forecast.revenue_low_cents)} – {cents(data.forecast.revenue_high_cents)}</Label>
          {data.actual ? <>
            <Label>Gerçekleşen ziyaret · {data.actual.visit_count} · {comparisons[data.actual.visits_vs_forecast]}</Label>
            <Label>Gerçekleşen gelir · {cents(data.actual.revenue_cents)} · {comparisons[data.actual.revenue_vs_forecast]}</Label>
          </> : <Label muted>Hafta kapanışı bekleniyor.</Label>}
        </Box> : empty}</Result>
      </Section>
      <ReturnCandidates prefix={prefix} go={go} dataVersion={dataVersion} />
    </>}
  </Screen>;
}
