import test from 'node:test';
import assert from 'node:assert/strict';
import { averageDuration, peakHours, servicePicks } from './visit-insights.js';

test('only currently active services are suggested at current prices', () => {
  const catalog = [{ service_id: 1, active: true, current_price: '250.00' }, { service_id: 2, active: false }];
  const history = [{ service_id: 2, uses: 4 }, { service_id: 1, uses: 3, current_price: '100' }, { service_id: 3, uses: 2 }];
  assert.deepEqual(servicePicks(history, catalog), [{ ...catalog[0], uses: 3 }]);
  assert.deepEqual(servicePicks(undefined, catalog), []);
});

test('daily summary shows tied hours, midnight rollover and missing durations', () => {
  assert.equal(peakHours([9, 23]), '09:00–10:00, 23:00–00:00');
  assert.equal(peakHours([]), '—');
  assert.equal(averageDuration(null), 'Süre kaydı yok');
  assert.equal(averageDuration(1265), '21 dk 5 sn');
});
