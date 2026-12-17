import React, { useState } from 'react';
import { money, time } from '../api';
import { segmentLabels } from '../customer-segments';
import { BarChart, TrendChart } from '../charts';
import { Box, Chip, Divider, EmptyState, Label, Pagination, Result, Row, Section, Stack, StatCard } from '../ui';
import { reportNumber as count, reportShare as share } from './data';

export function ActivityOverview({ data }) {
  const { current_period: period, comparison_period: previous, change, daily } = data;
  return <>
    <Section title="Gelir özeti">
      <StatCard label="Toplam gelir" value={money(period.total_amount)} detail={count(period.visit_count) + ' ziyaret'} />
      <Label numeric>Ortalama ziyaret · {money(period.average_amount)}</Label>
    </Section>
    <Section title="Önceki dönemle karşılaştırma">
      <Label muted>{previous.from} – {previous.to} (bitiş hariç)</Label>
      <Label numeric>{count(previous.visit_count)} ziyaret · {money(previous.total_amount)}</Label>
      <Label numeric>Değişim · {count(change.visit_count)} ziyaret · {money(change.total_amount)}</Label>
      <Label numeric>Ortalama tutar değişimi · {money(change.average_amount)}</Label>
    </Section>
    <Section title="Günlük değişim"><ActivityTrend key={period.from + ':' + period.to} daily={daily} /></Section>
  </>;
}

function ActivityTrend({ daily }) {
  const [revenue, setRevenue] = useState(true);
  if (!daily?.some(day => day.visit_count > 0)) return <EmptyState>Bu dönemde ziyaret kaydı yok.</EmptyState>;
  const metric = revenue ? 'total_amount' : 'visit_count';
  return <Box>
    <Row>
      <Chip title="Gelir" selected={revenue} onPress={() => setRevenue(true)} />
      <Chip title="Ziyaret" selected={!revenue} onPress={() => setRevenue(false)} />
    </Row>
    <TrendChart days={daily.map(day => ({ date: day.date, value: Number(day[metric]) }))}
      metric={revenue ? 'Günlük gelir' : 'Günlük ziyaret'} format={revenue ? money : count} />
  </Box>;
}

export function RevenueBreakdown({ data, owner }) {
  const total = Number(data.current_period.total_amount);
  return <>
    {owner && <Section title="Çalışanlara göre gelir">
      <BarChart empty="Bu dönemde ziyaret kaydı yok." rows={(data.employees ?? []).map(member => ({
        id: member.membership_id ?? 'unassigned',
        label: member.email ?? (member.membership_id == null ? 'Atanmamış' : 'Silinmiş hesap'),
        value: Number(member.total_amount),
        detail: count(member.visit_count) + ' ziyaret · ' + money(member.total_amount) + share(member.total_amount, total)
          + ' · Ortalama ' + money(member.average_amount),
      }))} />
    </Section>}
    <Section title="Hizmetler">
      <BarChart empty="Bu dönemde hizmet kaydı yok." rows={(data.services ?? []).map(service => ({
        id: service.service_id, label: service.name, value: Number(service.total_amount),
        detail: count(service.use_count) + ' işlem · ' + money(service.total_amount) + share(service.total_amount, total),
      }))} />
    </Section>
  </>;
}

export function CustomerActivity({ data, segments, setPage }) {
  const { new_count, returning_count, median_visit_gap_days, inactive } = data.customers;
  return <>
    <Section title="Müşteri davranışı">
      <Label numeric>Yeni müşteri · {count(new_count)}</Label>
      <Label numeric>Tekrar gelen · {count(returning_count)}</Label>
      <Label numeric>Tipik ziyaret aralığı · {median_visit_gap_days == null ? '—' : count(median_visit_gap_days) + ' gün'}</Label>
    </Section>
    <Section title="Güncel müşteri segmentleri">
      <Label muted>Segmentler seçilen dönemden bağımsızdır.</Label>
      <Result load={segments}>{counts => {
        const total = Object.values(counts).reduce((sum, value) => sum + value, 0);
        const rows = Object.entries(segmentLabels).filter(([key]) => counts[key] > 0).map(([key, label]) => ({
          label, value: counts[key], detail: count(counts[key]) + ' müşteri' + share(counts[key], total),
        }));
        return <BarChart rows={rows} empty="Henüz müşteri kaydı yok." />;
      }}</Result>
    </Section>
    <Section title={count(inactive.threshold_days) + ' gündür gelmeyenler'}>
      {inactive.items?.length ? inactive.items.map(customer => <Stack key={customer.customer_id}>
        <Label bold>{customer.name}</Label>
        <Label muted>Son ziyaret · {time(customer.last_visit_at)} · {count(customer.days_since_last_visit)} gün önce</Label>
        <Divider />
      </Stack>) : <EmptyState>Bu grupta müşteri yok.</EmptyState>}
      <Pagination data={inactive} setPage={setPage} />
    </Section>
  </>;
}
