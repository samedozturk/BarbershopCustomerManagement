import React from 'react';
import { money, weekStart } from '../api';
import { BarChart, ForecastBand } from '../charts';
import { segmentLabels } from '../customer-segments';
import { DateField } from '../date-field';
import { Box, Button, Chip, Divider, EmptyState, Label, Result, Row, Section, Stack } from '../ui';
import { reportNumber as number, reportPercent, reportShare as share } from './data';
import { alertWeek, WeeklyForecastResult } from './weekly-summary';

const sections = [['intraday', 'Gün içi'], ['business', 'İşletme'], ['weekly', 'Haftalık'], ['candidates', 'Dönüş adayları']];
const horizons = [30, 60, 120];
const predictionEmpty = <EmptyState>Bu tarih için tahmin bulunmuyor.</EmptyState>;
const cents = value => money(value / 100);

export function ForecastSections({ owner, section, setSection, day, setDay, days, setDays, horizon, setHorizon, loads, go }) {
  const selected = owner ? section : 'candidates';
  return <>
    {owner && <Row>{sections.map(([key, label]) => <Chip key={key} title={label}
      selected={selected === key} onPress={() => setSection(key)} />)}</Row>}
    {selected === 'candidates' ? <ReturnCandidates load={loads.candidates} horizon={horizon} setHorizon={setHorizon} go={go} />
      : <>
        <DateField label="Tahmin tarihi" value={day} onChange={setDay} />
        {selected === 'intraday' && <IntradayForecast load={loads.intraday} />}
        {selected === 'business' && <BusinessForecast load={loads.business} days={days} setDays={setDays} />}
        {selected === 'weekly' && <Section title="Haftalık tahmin">
          <Label muted>{alertWeek(weekStart(day))}</Label>
          <Result load={loads.weekly}>{data => <WeeklyForecastResult data={data} />}</Result>
          <Button title="Hafta raporunu aç" onPress={() => go('weekly-report', { weekStart: weekStart(day) })} />
        </Section>}
      </>}
  </>;
}

function IntradayForecast({ load }) {
  return <Section title="Gün içi yoğunluk">
    <Result load={load}>{data => {
      if (!data.forecast) return predictionEmpty;
      const periods = [['Sabah', 'morning'], ['Öğleden sonra', 'afternoon'], ['Akşam', 'evening']];
      const total = periods.reduce((sum, [, key]) => sum + Number(data.forecast[key]), 0);
      return <Box><BarChart rows={periods.map(([label, key]) => ({
        label, value: Number(data.forecast[key]),
        detail: number(data.forecast[key]) + ' beklenen ziyaret' + share(data.forecast[key], total),
      }))} /></Box>;
    }}</Result>
  </Section>;
}

function BusinessForecast({ load, days, setDays }) {
  return <Section title="İşletme tahmini">
    <Row>{[1, 30].map(period => <Chip key={period} title={period + ' gün'} selected={days === period}
      onPress={() => setDays(period)} />)}</Row>
    <Result load={load}>{data => data.forecast ? <Box>
      <Label muted>{data.start_date} – {data.end_date} (bitiş hariç)</Label>
      <ForecastBand label="Ziyaret" data={data.forecast.visit_count} format={number} />
      <ForecastBand label="Gelir" data={data.forecast.revenue_cents} format={cents} />
      {data.forecast.employee_revenue && <Stack>
        <Divider />
        <Label bold>Çalışanlara göre tahmini gelir</Label>
        <Label muted>Çalışan payları son 28 günün gelirine göre hesaplanır.</Label>
        {data.forecast.employee_revenue.length ? data.forecast.employee_revenue.map(member =>
          <ForecastBand key={member.membership_id ?? 'unassigned'}
            label={(member.email ?? (member.membership_id == null ? 'Atanmamış' : 'Silinmiş hesap')) + share(member.share, 1)}
            data={member.revenue_cents} format={cents} />,
        ) : <EmptyState>Pay dağılımı için kayıtlı gelir yok.</EmptyState>}
      </Stack>}
    </Box> : predictionEmpty}</Result>
  </Section>;
}

function ReturnCandidates({ load, horizon, setHorizon, go }) {
  return <Section title="Geri gelmesi beklenenler">
    <Label muted>Son ziyaretten itibaren</Label>
    <Row>{horizons.map(days => <Chip key={days} title={days + ' gün'}
      selected={horizon === days} onPress={() => setHorizon(days)} />)}</Row>
    <Result load={load} empty="Bu aralık için geri dönüş tahmini bulunan müşteri yok.">{items => items.map(customer => (
      <Button key={customer.customer_id} title={[
        customer.name, segmentLabels[customer.segment], reportPercent(customer.probabilities[horizon]),
      ].filter(Boolean).join(' · ')} onPress={() => go('customers', { customerID: customer.customer_id })} />
    ))}</Result>
  </Section>;
}
