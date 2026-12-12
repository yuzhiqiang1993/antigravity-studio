import assert from 'node:assert/strict';
import { test } from 'bun:test';
import {
  aggregateModelLatencyStats,
  calculateModelLatencyStats,
  formatLatencyTps,
  resolveModelPrimaryTps,
  resolveSplitTpsSummary,
  summarizeModelLatencyStats,
} from '../src/domain/model/latencyStats.ts';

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

test('latency groups keep the model name across different observed reasoning levels', () => {
  for (const nameField of ['detailed_display_name', 'display_name']) {
    const samples = ['Max', 'Low'].map((level) => log({
      model_id: 'byok-auto-slot', duration_ms: 200,
      model_identity_json: JSON.stringify({
        runtime_model_id: 'MODEL_PLACEHOLDER_SLOT', canonical_model_id: 'model-a',
        [nameField]: `Model A (${level})`, reasoning_profile: { level: level.toLowerCase() },
      }),
    }));
    const stats = calculateModelLatencyStats(samples);
    assert.equal(stats.length, 1);
    assert.equal(stats[0].modelId, 'model-a');
    assert.equal(stats[0].displayName, 'Model A');
    assert.equal(stats[0].totalRequests, 2);
  }
});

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

test('a broken identity without a fallback cannot inflate the averages or the split TPS samples', () => {
  const known = log({
    model_id: 'alpha', model_identity_json: '{', duration_ms: 500, first_token_ms: 5,
    tokens_per_second: 12, speed_metrics_version: 5, extra_metadata_json: '{"speed_precision":"exact"}',
  });
  const unknown = { ...known, model_id: null, duration_ms: 1800, first_token_ms: 105, tokens_per_second: 32 };
  const summary = summarizeModelLatencyStats(null, [known, unknown]);
  assert.deepEqual(summary, summarizeModelLatencyStats(null, [known]));
  const split = resolveSplitTpsSummary(null, summary.validStats, false, [known, unknown]);
  assert.deepEqual([split.exactSamples, split.exactP50], [1, 12]);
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

test('split P50 summary separates exact and estimated samples without mixing arithmetic means', () => {
  const splitLogs = [
    log({
      model_id: 'exact-m', first_token_ms: 200, duration_ms: 2000, tokens_per_second: 50,
      speed_metrics_version: 5, first_chunk_performance_tokens: 1,
      extra_metadata_json: '{"speed_precision":"exact","usage_complete":true}',
    }),
    log({
      model_id: 'exact-m', first_token_ms: 220, duration_ms: 2100, tokens_per_second: 70,
      speed_metrics_version: 5, first_chunk_performance_tokens: 1,
      extra_metadata_json: '{"speed_precision":"exact","usage_complete":true}',
    }),
    log({
      model_id: 'est-m', first_token_ms: 6000, duration_ms: 6900, tokens_per_second: 403,
      speed_metrics_version: 5, reasoning_tokens: 120,
      extra_metadata_json: '{"speed_precision":"estimated","usage_complete":true}',
    }),
  ];
  const stats = calculateModelLatencyStats(splitLogs);
  const split = resolveSplitTpsSummary(null, stats, false, splitLogs);
  assert.equal(split.exactSamples, 2);
  assert.equal(split.exactP50, 60);
  assert.equal(split.estimatedSamples, 1);
  assert.equal(split.estimatedP50, 403);
  assert.deepEqual(split.primary, { value: 60, isEstimated: false, sampleCount: 2 });
  assert.equal(formatLatencyTps(403.3, true), '≈403.3 t/s');
  assert.equal(formatLatencyTps(60, false), '60 t/s');
  const estModel = stats.find((s) => s.modelId === 'est-m');
  assert.deepEqual(resolveModelPrimaryTps(estModel), { value: 403, isEstimated: true, sampleCount: 1 });
});
