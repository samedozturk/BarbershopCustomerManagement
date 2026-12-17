import React from 'react';
import { addDays, money } from '../api';
import { ForecastBand } from '../charts';
import { Box, EmptyState, Label } from '../ui';

const weekDate = new Intl.DateTimeFormat('tr-TR', { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' });
const formatDate = day => weekDate.format(new Date(day + 'T00:00:00Z'));
export const alertWeek = start => formatDate(start) + ' – ' + formatDate(addDays(start, 6));

const comparisons = { below: 'Aralığın altında', within: 'Aralık içinde', above: 'Aralığın üstünde' };
const count = new Intl.NumberFormat('tr-TR');
const cents = value => money(value / 100);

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
