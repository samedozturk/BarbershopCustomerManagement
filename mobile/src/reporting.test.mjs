import assert from 'node:assert/strict';
import test from 'node:test';
import { today, visitHistoryPath } from './api.js';
import { comparisonDateIndices, comparisonPath, comparisonPoints, comparisonTicks } from './reporting/comparison-data.js';
import { trendPointIndex } from './chart-selection.js';
import { resultStatus, selectLoadState } from './load-state.js';
import { periodError, reportPaths, reportPeriod, reportScopeKey } from './reporting/data.js';

test('role and business determine report identity and allowed forecast requests', () => {
  const prefix = '/businesses/7';
  const input = { prefix, category: 'forecast', day: '2026-12-17', historyDays: 30 };
  const scopes = [reportScopeKey(prefix, true), reportScopeKey(prefix, false), reportScopeKey('/businesses/8', true)];
  assert.equal(new Set(scopes).size, 3);
  for (const owner of [false, true]) {
    assert.deepEqual(reportPaths({ ...input, forecastSection: 'candidates', owner }), {
      candidates: prefix + '/customers/upcoming-returns',
    });
    assert.deepEqual(reportPaths({ ...input, forecastSection: 'intraday', owner }), {
      activityForecast: prefix + '/forecasts/activity?history_days=7',
    });
    assert.deepEqual(reportPaths({ ...input, forecastSection: 'business', owner }), {
      activityForecast: prefix + '/forecasts/activity?history_days=30',
    });
  }
  assert.deepEqual(reportPaths({ ...input, forecastSection: 'weekly', owner: false }), {});
  assert.deepEqual(reportPaths({ ...input, forecastSection: 'weekly', owner: true }), {
    weekly: prefix + '/forecasts/weekly?week_start=2026-12-14',
  });
});

test('report periods use exclusive ends and keep customer pagination scoped', () => {
  const period = reportPeriod('2026-12-17', 'week');
  assert.deepEqual(period, { from: '2026-12-14', to: '2026-12-18' });
  assert.deepEqual(reportPeriod('2026-12-17', 'month'), { from: '2026-12-01', to: '2026-12-18' });
  assert.equal(periodError(period), null);
  assert.ok(periodError({ ...period, compare_from: '2026-12-01' }));
  assert.ok(periodError({ ...period, compare_from: '2026-12-10', compare_to: '2026-12-15' }));

  const params = { prefix: '/businesses/8', period, page: 3 };
  assert.deepEqual(reportPaths({ ...params, category: 'customers' }), {
    activity: '/businesses/8/visit-statistics?from=2026-12-14&to=2026-12-18&page=3',
    segments: '/businesses/8/customers/segment-counts',
  });
  assert.deepEqual(reportPaths({ ...params, category: 'overview' }), {
    activity: '/businesses/8/visit-statistics?from=2026-12-14&to=2026-12-18&page=1',
    segments: null,
  });
});

test('report resource transitions hide earlier businesses, periods and sessions', () => {
  const api = () => {};
  const current = { api, path: '/businesses/7/visit-statistics?from=2026-12-14', version: 0, refreshKey: 0 };
  const state = { ...current, data: ['visible'] };
  assert.equal(resultStatus(selectLoadState(state, current)), 'ready');
  for (const transition of [
    { path: '/businesses/8/visit-statistics?from=2026-12-14' },
    { path: '/businesses/7/visit-statistics?from=2026-12-01' },
    { api: () => {} },
  ]) {
    const load = selectLoadState(state, { ...current, ...transition });
    assert.equal(load.data, undefined);
    assert.equal(resultStatus(load), 'loading');
  }
  assert.equal(resultStatus(selectLoadState(state, { ...current, path: undefined })), 'idle');
  assert.equal(resultStatus(selectLoadState({ ...current, error: new Error('API') }, current)), 'error');
  assert.equal(resultStatus(selectLoadState({ ...current, data: [] }, current), 'Empty'), 'empty');
});

test('daily chart touches select the nearest displayed day', () => {
  assert.equal(trendPointIndex(0, 280, 7), 0);
  assert.equal(trendPointIndex(40, 280, 7), 1);
  assert.equal(trendPointIndex(140, 280, 30), 15);
  assert.equal(trendPointIndex(280, 280, 30), 29);
  assert.equal(trendPointIndex(0, 0, 7), null);
});

test('visit filters preserve the selected Istanbul day or customer period', () => {
  const date = today(new Date('2026-12-16T21:00:00Z'));
  assert.equal(visitHistoryPath('/businesses/7/visits', { page: 1, date }),
    '/businesses/7/visits?page=1&page_size=20&date=2026-12-17');
  assert.equal(visitHistoryPath('/businesses/7/visits', { page: 1, date: '' }),
    '/businesses/7/visits?page=1&page_size=20');
  assert.equal(visitHistoryPath('/businesses/7/customers/3/visits', { page: 1, period: '2026-12' }),
    '/businesses/7/customers/3/visits?page=1&page_size=20&period=2026-12');
});

test('comparison lines preserve zero actuals and leave gaps for missing forecasts', () => {
  const points = comparisonPoints([
    { date: '2026-12-16', actual: { visit_count: 0 }, forecast: null },
    { date: '2026-12-17', actual: { visit_count: 2 }, forecast: { visit_count: 3 } },
    { date: '2026-12-18', actual: null, forecast: { visit_count: 4 } },
  ], 'visit_count');
  assert.deepEqual(points.map(point => point.actual), [0, 2, null]);
  assert.deepEqual(points.map(point => point.forecast), [null, 3, 4]);
  assert.equal(comparisonPath([[1, 3], null, [3, 5], [4, 6]]), 'M1,3  M3,5 L4,6');
});

test('comparison axes cover currency and whole visits with readable intervals', () => {
  assert.deepEqual(comparisonTicks(740000, 100), [800000, 600000, 400000, 200000, 0]);
  assert.deepEqual(comparisonTicks(9, 1), [9, 6, 3, 0]);
  assert.deepEqual(comparisonTicks(0, 1), [1, 0]);
  assert.deepEqual(comparisonTicks(135, 100), [200, 100, 0]);
});

test('comparison dates show each short-range day and space out long-range history', () => {
  assert.deepEqual(comparisonDateIndices(8), [0, 1, 2, 3, 4, 5, 6, 7]);
  assert.deepEqual(comparisonDateIndices(31), [0, 7, 14, 21, 29, 30]);
});
