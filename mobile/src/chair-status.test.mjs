import test from 'node:test';
import assert from 'node:assert/strict';
import { describeChair, reviewRate } from './chair-status.js';

test('chair status shows minutes and seconds only for a running session', () => {
  for (const state of ['active', 'break', 'obscured']) {
    assert.equal(describeChair({ state, seconds: 3671 }).duration, '61:11');
  }
  for (const state of ['offline', 'unknown', 'empty', 'starting', 'arming']) {
    assert.equal(describeChair({ state, seconds: 46 }).duration, null);
  }
});

test('camera review rates distinguish missing feedback from zero mistakes', () => {
  assert.equal(reviewRate(0, 0), 'Veri yok');
  assert.equal(reviewRate(0, 3), '0/3 · %0');
  assert.equal(reviewRate(1, 3), '1/3 · %33,3');
});
