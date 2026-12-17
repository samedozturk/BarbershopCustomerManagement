import React, { useState } from 'react';
import { money, visitTime, weekStart } from '../api';
import { BarChart } from '../charts';
import { DateField } from '../date-field';
import { Box, Button, Chip, EmptyState, Label, ListItem, Result, Row, Section } from '../ui';
import { ComparisonChart, dayLabel } from './comparison-chart';
import { comparisonPoints } from './comparison-data';
import { reportNumber as number, reportShare as share } from './data';
import { alertWeek, WeeklyForecastResult } from './weekly-summary';

const sections = [
  ['intraday', 'Gün içi'], ['business', 'Gelir ve ziyaret'], ['weekly', 'Haftalık'], ['candidates', 'Dönüş adayları'],
];
const cents = value => money(value / 100);

export function ForecastSections({ owner, section, setSection, day, setDay, historyDays, setHistoryDays, loads, go }) {
  return <>
    <Row>{sections.filter(([key]) => owner || key !== 'weekly').map(([key, label]) => <Chip key={key} title={label}
      selected={section === key} onPress={() => setSection(key)} />)}</Row>
    {section === 'intraday' && <IntradayForecast load={loads.activityForecast} />}
    {section === 'business' && <BusinessForecast load={loads.activityForecast} historyDays={historyDays} setHistoryDays={setHistoryDays} />}
    {section === 'candidates' && <ReturnCandidates load={loads.candidates} go={go} />}
    {owner && section === 'weekly' && <>
      <DateField label="Hafta seç" value={day} onChange={setDay} />
      <Section title="Haftalık tahmin">
        <Label muted>{alertWeek(weekStart(day))}</Label>
        <Result load={loads.weekly}>{data => <WeeklyForecastResult data={data} />}</Result>
        <Button title="Hafta raporunu aç" onPress={() => go('weekly-report', { weekStart: weekStart(day) })} />
      </Section>
    </>}
  </>;
}

function IntradayForecast({ load }) {
  return <Result load={load}>{data => <Section title={'Yarın · ' + dayLabel(data.tomorrow)}>
    {data.intraday ? <Box><BarChart rows={intradayRows(data.intraday)} /></Box>
      : <EmptyState>Yarın için yoğunluk tahmini henüz hazır değil.</EmptyState>}
  </Section>}</Result>;
}

function intradayRows(forecast) {
  const periods = [['Sabah', 'morning'], ['Öğleden sonra', 'afternoon'], ['Akşam', 'evening']];
  const total = periods.reduce((sum, [, key]) => sum + forecast[key], 0);
  return periods.map(([label, key]) => ({
    label, value: forecast[key],
    detail: number(forecast[key]) + ' beklenen ziyaret' + share(forecast[key], total),
  }));
}

function BusinessForecast({ load, historyDays, setHistoryDays }) {
  const [metric, setMetric] = useState('revenue_cents');
  const [selectedDate, setSelectedDate] = useState(null);
  const revenue = metric === 'revenue_cents';
  const format = revenue ? cents : number;
  return <Section title="Günlük gerçekleşen ve tahmin">
    <Row>
      <Chip title="Gelir" selected={revenue} onPress={() => setMetric('revenue_cents')} />
      <Chip title="Ziyaret" selected={!revenue} onPress={() => setMetric('visit_count')} />
    </Row>
    <Row>{[7, 30].map(days => <Chip key={days} title={'Son ' + days + ' gün'} selected={days === historyDays}
      onPress={() => setHistoryDays(days)} />)}</Row>
    <Result load={load}>{data => {
      const points = comparisonPoints(data.series, metric);
      const today = points.find(point => point.date === data.today);
      const tomorrow = points.find(point => point.date === data.tomorrow);
      return <>
        <ComparisonChart days={points} today={data.today} tomorrow={data.tomorrow} format={format} revenue={revenue}
          selectedDate={selectedDate} onSelectDate={setSelectedDate} />
        {today?.actual != null && <Label numeric>Bugün şu ana kadar · {format(today.actual)}</Label>}
        <Label numeric>Yarın · {tomorrow?.forecast == null ? 'Tahmin henüz hazır değil' : format(tomorrow.forecast)}</Label>
      </>;
    }}</Result>
  </Section>;
}

function ReturnCandidates({ load, go }) {
  return <Result load={load}>{data => <>
    <CandidateGroup title="Önümüzdeki 7 gün" customers={data.next_week} go={go} />
    <CandidateGroup title="8–30 gün içinde" customers={data.later_this_month} go={go} />
  </>}</Result>;
}

function CandidateGroup({ title, customers, go }) {
  return <Section title={title}>
    {customers.length ? customers.map(customer => {
      const lastVisit = visitTime(customer.last_visit_at).slice(0, 10);
      const range = customer.from === customer.through ? dayLabel(customer.from)
        : dayLabel(customer.from) + ' – ' + dayLabel(customer.through);
      return <ListItem key={customer.customer_id} title={customer.name}
        onPress={() => go('customers', { customerID: customer.customer_id })}>
        <Label muted>Beklenen dönüş · {range}</Label>
        <Label muted>{lastVisit ? 'Son ziyaret · ' + dayLabel(lastVisit) : 'Son ziyaret kaydı yok.'}</Label>
      </ListItem>;
    }) : <EmptyState>Bu dönem için dönüş tahmini yok.</EmptyState>}
  </Section>;
}
