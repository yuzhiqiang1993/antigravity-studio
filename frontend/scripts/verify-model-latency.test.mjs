import assert from 'node:assert/strict';
import { test } from 'bun:test';
import {
  aggregateModelLatencyStats,
  calculateModelLatencyStats,
  summarizeModelLatencyStats,
} from '../src/screens/Models/latencyStats.ts';

const log = (patch) => ({ status_code: 200, duration_ms: 0, stall_count: 0, ...patch });
const logs = [
  log({ model_id: 'alpha', first_token_ms: 100, duration_ms: 2000, tokens_per_second: 20, speed_metrics_version: 5 }),
  log({ model_id: 'alpha', first_token_ms: 300, duration_ms: 4000, tokens_per_second: 40, speed_metrics_version: 4 }),
  log({ model_id: 'beta', first_token_ms: 900, duration_ms: 6000, tokens_per_second: 70, speed_metrics_version: 5 }),
  log({ model_id: 'gamma', status_code: 500, first_token_ms: 9000, duration_ms: 9000 }),
  log({ first_token_ms: 8000, duration_ms: 8000, tokens_per_second: 100, speed_metrics_version: 5 }),
];

const emptySummary = {
  validStats: [],
  totalCompletedRequests: 0,
  activeModelCount: 0,
  overallAvgTtft: null,
  overallAvgTps: null,
  overallAvgDuration: 0,
  maxAvgTtft: 1,
  maxAvgTps: 100,
  maxAvgDuration: 1,
};

test('empty summaries retain their missing-value and scale defaults', () => {
  assert.deepEqual(summarizeModelLatencyStats(null), emptySummary);
  assert.deepEqual(summarizeModelLatencyStats(null, []), emptySummary);
  assert.deepEqual(aggregateModelLatencyStats([]), {
    activeModelCount: 0, totalCompletedRequests: 0,
    overallAvgTtft: null, overallAvgTps: null, overallAvgDuration: 0,
    maxAvgTtft: 1, maxAvgTps: 1, maxAvgDuration: 1,
  });
});

test('backend overview takes precedence over local logs and hides models without samples', () => {
  const [alpha] = calculateModelLatencyStats(logs);
  const noSamples = { ...alpha, modelId: 'empty', sampleCount: 0, completedCount: 0 };
  const overview = {
    models: [noSamples, alpha], activeModelCount: 8, totalCompletedRequests: 12,
    overallAvgTtft: 321, overallAvgTps: 7.5, overallAvgDuration: 456,
    maxAvgTtft: 654, maxAvgTps: 100, maxAvgDuration: 987,
  };
  assert.deepEqual(summarizeModelLatencyStats(overview, logs), {
    validStats: [alpha], activeModelCount: 8, totalCompletedRequests: 12,
    overallAvgTtft: 321, overallAvgTps: 7.5, overallAvgDuration: 456,
    maxAvgTtft: 654, maxAvgTps: 100, maxAvgDuration: 987,
  });
});

test('local log summary excludes failed and unidentified requests and invalid speed samples', () => {
  const summary = summarizeModelLatencyStats(null, logs);
  assert.deepEqual(summary.validStats.map((stat) => stat.modelId), ['alpha', 'beta']);
  assert.deepEqual({ ...summary, validStats: [] }, {
    validStats: [], activeModelCount: 2, totalCompletedRequests: 3,
    overallAvgTtft: 433, overallAvgTps: 45, overallAvgDuration: 4000,
    maxAvgTtft: 900, maxAvgTps: 100, maxAvgDuration: 6000,
  });
});

test('filtered summaries weight each metric by its own valid sample count', () => {
  const [alpha, beta] = calculateModelLatencyStats(logs);
  assert.deepEqual(aggregateModelLatencyStats([alpha, beta]), {
    activeModelCount: 2, totalCompletedRequests: 3,
    overallAvgTtft: 433, overallAvgTps: 45, overallAvgDuration: 4000,
    maxAvgTtft: 900, maxAvgTps: 70, maxAvgDuration: 6000,
  });
  assert.deepEqual(aggregateModelLatencyStats([{ ...beta, averageTps: null, throughputSampleCount: 0 }]), {
    activeModelCount: 1, totalCompletedRequests: 1,
    overallAvgTtft: 900, overallAvgTps: null, overallAvgDuration: 6000,
    maxAvgTtft: 900, maxAvgTps: 1, maxAvgDuration: 6000,
  });
});
