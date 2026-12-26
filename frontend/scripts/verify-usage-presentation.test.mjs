import assert from 'node:assert/strict';
import test from 'node:test';
import {
  UsageStatsController,
  usageQueryKey,
  resolveUsageDisplayState,
  toggleMultiFilterItem,
  toggleMultiFilterBatch,
} from '../src/domain/usage/usageStatsController.ts';
import { usageCostCoverage, modelCostCoverage, usageCostLabel, formatUsdAmount, formatUsageAxisLabel, formatTokens } from '../src/domain/usage/usageNumberFormatter.ts';
import { resolveDisplayCurrency, formatUsageTimestampBrief } from '../src/domain/usage/usageWorkbench.ts';
import { downsampleBuckets, prepareUsageTrendBuckets } from '../src/domain/usage/chartGeometry.ts';
import {
  derivePricingSearchHint,
  candidateToCustomDraft,
  summarizePricingOverride,
  stripProviderScopePrefix,
} from '../src/domain/usage/pricingOverrideUtils.ts';
import { zhCN } from '../src/i18n/locales/zh-CN/index.ts';
import { enUS } from '../src/i18n/locales/en-US/index.ts';

test('汇总与模型计价区分缺价、明确零价和部分命中', () => {
  for (const [status, matched, incomplete] of [['unpriced', false, true], ['partial', true, true], ['complete', true, false]]) {
    const bucket = { pricing_status: status, pricing_matched: matched, cost_lower_bound: incomplete, cost_usd: 0 };
    const expected = { pricingMatched: matched, incomplete };
    assert.deepEqual(modelCostCoverage(bucket), expected);
    assert.deepEqual(usageCostCoverage({
      total_calls: 1, unpriced_calls: incomplete ? 1 : 0, estimated_cost_usd: 0, model_buckets: [bucket],
    }), expected);
  }
});

for (const [locale, dict, known] of [
  ['zh-CN', zhCN, '已知费用'],
  ['en-US', enUS, 'Known cost'],
]) {
  test(`${locale}: unknown price, explicit zero and incomplete costs stay distinct`, () => {
    assert.equal(usageCostLabel(0, false, true, dict), dict.usageCostUnavailable);
    assert.equal(usageCostLabel(0, true, false, dict), '$0');
    // A matched zero rate does not make the unpriced portion free.
    assert.equal(usageCostLabel(0, true, true, dict), `${known} $0`);
    assert.equal(usageCostLabel(1.5, true, true, dict), `${known} $1.5`);
    // Identity/usage uncertainty is incomplete even when a price matched.
    assert.notEqual(usageCostLabel(1.5, true, true, dict), '$1.5');
    assert.equal(usageCostLabel(1.5, true, false, dict), '$1.5');
    assert.notEqual(formatUsdAmount(0.000001), '0');
  });
}

test('long-range downsampling preserves cache writes, unattributed tokens and composition totals', () => {
  const buckets = Array.from({ length: 65 }, (_, i) => ({
    date: new Date(Date.UTC(2026, 0, i + 1)).toISOString().slice(0, 10),
    input_tokens: 10,
    output_tokens: 20,
    cache_tokens: 30,
    cache_write_tokens: i + 1,
    reasoning_tokens: 5,
    unattributed_tokens: i + 2,
    total_tokens: 68 + 2 * i,
    call_count: 1,
    cost_usd: 0.25,
  }));
  const result = downsampleBuckets(buckets);
  assert.equal(result.length, 33);
  for (const key of ['cache_write_tokens', 'unattributed_tokens', 'total_tokens', 'call_count', 'cost_usd']) {
    const sum = (rows) => rows.reduce((n, row) => n + row[key], 0);
    assert.equal(sum(result), sum(buckets), key);
  }
  for (const row of result) {
    assert.equal(row.total_tokens, row.input_tokens + row.output_tokens + row.cache_tokens
      + row.cache_write_tokens + row.reasoning_tokens + row.unattributed_tokens);
  }
  assert.deepEqual(buckets[0], downsampleBuckets(buckets.slice(0, 1))[0]);
});

test('hour axes use short labels without changing full dates and offsets', () => {
  assert.equal(formatUsageAxisLabel('2026-11-01 01:00 -0400', true, 'zh-CN'), '01:00');
  assert.equal(formatUsageAxisLabel('2026-11-01 01:00 -0500', true, 'en-US'), '01:00');
  assert.equal(formatUsageAxisLabel('2026-10-23 15:00 +0530', true, 'zh-CN'), '15:00');
  assert.equal(formatUsageAxisLabel('09:00', true, 'zh-CN'), '09:00');
  assert.equal(formatUsageAxisLabel('2026-10-23', false, 'zh-CN'), '10月23日');
  assert.equal(formatUsageAxisLabel('2026-10-23', false, 'en-US'), 'Oct 23');
  assert.equal(formatUsageAxisLabel('2024-02-29', false, 'en-US'), 'Feb 29');
});

test('用量单位、默认币种和跨日时间跟随语言，手动指定的币种优先', () => {
  const time = new Date(2020, 9, 23, 8, 5).getTime();
  for (const [language, tokens, currency, stamp] of [
    ['zh-CN', '123.46 万', 'cny', '10月23日 08:05'],
    ['en-US', '1.2M', 'usd', '10/23 08:05'],
  ]) {
    assert.equal(formatTokens(1234567, language), tokens);
    assert.equal(resolveDisplayCurrency(null, language), currency);
    assert.equal(resolveDisplayCurrency('usd', language), 'usd');
    assert.equal(resolveDisplayCurrency('cny', language), 'cny');
    assert.equal(formatUsageTimestampBrief(time, language), stamp);
  }
});

test('rolling 24h keeps all 25 buckets in backend order across midnight', () => {
  const buckets = Array.from({ length: 25 }, (_, i) => ({
    date: `${new Date(Date.UTC(2026, 9, 22, 15 + i)).toISOString().slice(0, 16).replace('T', ' ')} +0800`,
    total_tokens: i + 1,
  }));
  for (const range of ['1d', '24h']) {
    const result = prepareUsageTrendBuckets(buckets, range, new Date('2026-10-23T07:30:00Z'));
    assert.deepEqual(result, buckets);
    assert.equal(result.length, 25);
    assert.equal(formatUsageAxisLabel(result[0].date, true), '15:00');
    assert.equal(formatUsageAxisLabel(result[24].date, true), '15:00');
    assert.notEqual(result[0].date, result[24].date);
  }
});

test('DST repeated hours remain separate and today filters by offset, not browser hour', () => {
  const buckets = [
    { date: '2026-11-01 00:00 -0400', total_tokens: 1 },
    { date: '2026-11-01 01:00 -0400', total_tokens: 2 },
    { date: '2026-11-01 01:00 -0500', total_tokens: 3 },
    { date: '2026-11-01 02:00 -0500', total_tokens: 4 },
  ];
  assert.deepEqual(prepareUsageTrendBuckets(buckets, '24h'), buckets);
  assert.deepEqual(prepareUsageTrendBuckets(buckets, 'today', new Date('2026-11-01T05:30:00Z')), buckets.slice(0, 2));
  assert.deepEqual(prepareUsageTrendBuckets(buckets, 'today', new Date('2026-11-01T06:30:00Z')), buckets.slice(0, 3));
  const ordinary = [{ date: '00:00' }, { date: '09:00' }, { date: '10:00' }];
  assert.deepEqual(prepareUsageTrendBuckets(ordinary, 'today', new Date(2026, 9, 23, 9, 30)), ordinary.slice(0, 2));
});

const query = (timeRange = 'today', filter = null) => ({ timeRange, custom: null, filter });
const summary = (cost = 42, revision = 'price-1') => ({ estimated_cost_usd: cost, pricing_revision: revision });

function usageHarness(t) {
  const requests = [];
  const views = [];
  const controller = new UsageStatsController((query, force) =>
    new Promise((resolve, reject) => requests.push({ query, force, resolve, reject })));
  controller.connect((view) => views.push(view));
  t.after(() => controller.dispose());
  return {
    controller, requests, views,
    get state() { return views.at(-1); },
    async complete(query, stats = summary()) {
      const done = controller.request(query);
      requests.at(-1).resolve(stats);
      await done;
    },
  };
}

test('Usage refresh retains same-query numbers and price errors until a successful validation', async (t) => {
  const h = usageHarness(t);
  const q = query();
  await h.complete(q);
  const failed = h.controller.request(q);
  assert.equal(h.state.stats.estimated_cost_usd, 42);
  assert.equal(h.state.loading, true);
  h.requests.at(-1).reject(new Error('Invalid custom pricing file'));
  await failed;
  assert.equal(h.state.stats.estimated_cost_usd, 42);
  assert.equal(h.state.error, 'Invalid custom pricing file');
  assert.equal(h.state.loading, false);

  const retry = h.controller.request(q);
  assert.equal(h.state.error, 'Invalid custom pricing file');
  assert.equal(h.state.loading, true);
  h.requests.at(-1).resolve(summary(12));
  await retry;
  assert.equal(h.state.stats.estimated_cost_usd, 12);
  assert.equal(h.state.error, null);

  const empty = h.controller.request(q);
  h.requests.at(-1).resolve(null);
  await empty;
  assert.equal(h.state.stats.estimated_cost_usd, 12);
  assert.equal(h.state.error, ''); // Empty detail still renders the localized error banner.
  assert.equal(h.state.loading, false);
});

for (const failStale of [false, true]) {
  test(`Usage serializes switches, settles superseded callers and ignores stale ${failStale ? 'errors' : 'results'}`, async (t) => {
    const h = usageHarness(t);
    await h.complete(query());
    const stale = h.controller.request(query());
    const skipped = h.controller.request(query('7d'));
    const latest = h.controller.request(query('30d', { sources: ['cli'], model: 'model-a' }));
    await skipped;
    assert.equal(h.requests.length, 2); // No intermediate selection reached the backend.
    assert.equal(h.state.stats, null);
    assert.equal(h.state.error, null);
    assert.equal(h.state.loading, true);
    if (failStale) h.requests[1].reject(new Error('obsolete failure'));
    else h.requests[1].resolve(summary(99, 'obsolete-price'));
    await stale;
    assert.equal(h.requests.length, 3);
    assert.equal(h.requests[2].query.timeRange, '30d');
    assert.equal(h.state.stats, null);
    assert.equal(h.state.error, null);
    assert.equal(h.state.loading, true);
    h.requests[2].resolve(summary(13));
    await latest;
    assert.equal(h.state.stats.estimated_cost_usd, 13);
    assert.equal(h.state.error, null);
    assert.equal(h.state.loading, false);
  });
}

test('Usage cache displays exact-query summaries immediately, validates again and evicts by LRU', async (t) => {
  const h = usageHarness(t);
  const a = { ...query('custom'), custom: {
    start_date: '2026-01-01', end_date: '2026-01-02', start_time: '01:00', end_time: '02:00', follow_now: false,
  } };
  const b = query('7d');
  const c = query('14d');
  await h.complete(a, summary(1));
  await h.complete(b, summary(2));
  await h.complete(c, summary(3));
  assert.equal(h.controller.peek(usageQueryKey(a)).estimated_cost_usd, 1); // Available during render, before effects.
  const cached = h.controller.request(a);
  assert.equal(h.state.stats.estimated_cost_usd, 1);
  assert.equal(h.state.loading, true);
  assert.equal(h.requests.length, 4); // A hit never skips price validation.
  h.requests.at(-1).reject('price file invalid');
  await cached;
  assert.equal(h.state.stats.estimated_cost_usd, 1);
  assert.equal(h.state.error, 'price file invalid');
  await h.complete(query('30d'), summary(4));
  const evicted = h.controller.request(b);
  assert.equal(h.state.stats, null); // Accessing A made B the least recently used.
  assert.equal(h.controller.peek(usageQueryKey(b)), null);
  h.requests.at(-1).resolve(summary(2));
  await evicted;
});

test('Usage cache respects the combined 1 MiB estimate and does not cache an oversized summary', async (t) => {
  const h = usageHarness(t);
  const large = { ...summary(), available_models: [{ id: 'x'.repeat(180_000) }] };
  await h.complete(query('7d'), large);
  await h.complete(query('14d'), large);
  await h.complete(query('30d'), large);
  const evicted = h.controller.request(query('7d'));
  assert.equal(h.state.stats, null); // Three entries fit the count limit, but not the byte limit.
  h.requests.at(-1).resolve(summary());
  await evicted;
  await h.complete(query('custom'), { ...summary(), available_models: [{ id: 'x'.repeat(600_000) }] });
  assert.ok(h.state.stats); // Oversized results can be displayed, just not retained in the cache.
  await h.complete(query());
  h.controller.request(query('custom'));
  assert.equal(h.state.stats, null);
});

test('Usage price revision changes invalidate other cached queries', async (t) => {
  const h = usageHarness(t);
  await h.complete(query('7d'));
  await h.complete(query('14d'));
  await h.complete(query(), summary(50, 'price-2'));
  h.controller.request(query('7d'));
  assert.equal(h.state.stats, null);
});

test('Usage force clears all cached queries and cannot be downgraded by polling or later selections', async (t) => {
  const h = usageHarness(t);
  await h.complete(query('7d'));
  await h.complete(query());
  const ordinary = h.controller.request(query());
  assert.equal(h.controller.request(query()), ordinary); // Polling joins an identical in-flight request.
  const forced = h.controller.request(query(), true);
  assert.equal(h.state.stats.estimated_cost_usd, 42);
  assert.equal(h.controller.request(query()), forced);
  const latest = h.controller.request(query('7d'));
  await forced; // The replaced pending promise must settle, even while IPC is blocked.
  assert.equal(h.state.stats, null); // Force also cleared the cached 7d summary.
  assert.equal(h.controller.request(query('7d')), latest);
  assert.equal(h.requests.length, 3);
  h.requests[2].resolve(summary(99));
  await ordinary;
  assert.equal(h.state.stats, null); // The pre-force response did not repopulate the cache.
  assert.equal(h.requests.length, 4);
  assert.equal(h.requests[3].force, true);
  assert.equal(h.requests[3].query.timeRange, '7d');
  h.requests[3].resolve(summary(12));
  await latest;
  assert.equal(h.state.stats.estimated_cost_usd, 12);
  h.controller.request(query());
  assert.equal(h.state.stats, null);
});

test('Usage releases hidden data after 30s, ignores late results, and cancels release on short hides', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const h = usageHarness(t);
  await h.complete(query('7d'));
  await h.complete(query());
  h.controller.setVisible(false);
  t.mock.timers.tick(29_999);
  assert.equal(h.state.stats.estimated_cost_usd, 42);
  h.controller.setVisible(true);
  t.mock.timers.tick(30_000);
  assert.ok(h.state.stats);
  const cached = h.controller.request(query('7d'));
  assert.ok(h.state.stats);
  h.requests.at(-1).resolve(summary(7));
  await cached;

  const late = h.controller.request(query('7d'));
  const pending = h.controller.request(query());
  h.controller.setVisible(false);
  await Promise.all([late, pending]);
  t.mock.timers.tick(30_000);
  assert.equal(h.state.stats, null);
  const count = h.requests.length;
  await h.controller.request(query());
  assert.equal(h.requests.length, count);
  h.requests.at(-1).resolve(summary(99));
  await Promise.resolve();
  assert.equal(h.state.stats, null);
  assert.equal(h.requests.length, count);
  h.controller.setVisible(true);
  const resumed = h.controller.request(query('7d'));
  assert.equal(h.state.stats, null);
  h.requests.at(-1).resolve(summary(8));
  await resumed;
  assert.equal(h.state.stats.estimated_cost_usd, 8);
});

test('Usage disposal settles queued promises and never writes state or starts queued work afterwards', async (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const h = usageHarness(t);
  await h.complete(query());
  const running = h.controller.request(query());
  const queued = h.controller.request(query('7d'));
  h.controller.setVisible(false);
  h.controller.dispose();
  await Promise.all([running, queued]);
  const viewCount = h.views.length;
  t.mock.timers.tick(30_000);
  h.requests.at(-1).reject(new Error('late failure'));
  await Promise.resolve();
  await h.controller.request(query());
  assert.equal(h.views.length, viewCount);
  assert.equal(h.requests.length, 2);
});

test('Usage effect cleanup/setup replay retains one in-flight slot and discards the old response', async (t) => {
  const h = usageHarness(t);
  const original = h.controller.request(query());
  h.controller.dispose();
  await original;
  h.controller.connect((view) => h.views.push(view));
  const remounted = h.controller.request(query());
  assert.equal(h.requests.length, 1);
  h.requests[0].resolve(summary(99));
  await Promise.resolve();
  assert.equal(h.state.stats, null);
  assert.equal(h.requests.length, 2);
  h.requests[1].resolve(summary(12));
  await remounted;
  assert.equal(h.state.stats.estimated_cost_usd, 12);
});

test('Usage preload warms cache and disconnect preserves cached view across tab switches', async (t) => {
  const requests = [];
  const controller = new UsageStatsController((q, force) =>
    new Promise((resolve) => requests.push({ query: q, force, resolve })));
  t.after(() => controller.dispose());
  const q = query('today');
  const preloading = controller.preload(q);
  assert.equal(controller.isBusy(), true);
  assert.equal(requests.length, 1);
  requests[0].resolve(summary(88));
  await preloading;
  assert.equal(controller.isBusy(), false);
  assert.equal(controller.getView().stats.estimated_cost_usd, 88);
  assert.equal(controller.peek(usageQueryKey(q)).estimated_cost_usd, 88);

  const views = [];
  const listener = (view) => views.push(view);
  controller.connect(listener);
  assert.equal(views.at(-1).stats.estimated_cost_usd, 88);
  controller.disconnect(listener);
  assert.equal(controller.getView().stats.estimated_cost_usd, 88);
  assert.equal(controller.peek(usageQueryKey(q)).estimated_cost_usd, 88);
});

test('Usage keys include full custom bounds, follow-now, sorted sources, model, local day and timezone boundaries', () => {
  const custom = { start_date: '2026-01-01', end_date: '2026-01-02', start_time: '01:00', end_time: '02:00', follow_now: false };
  const q = { ...query('custom', { sources: ['ide', 'cli'], model: 'a' }), custom };
  const now = new Date(2026, 9, 23, 12);
  const key = usageQueryKey(q, now);
  assert.equal(key, usageQueryKey({ ...q, filter: { ...q.filter, sources: ['cli', 'ide', 'cli'] } }, now));
  assert.equal(key, usageQueryKey({ ...q, filter: { sources: ['ide', 'cli'], models: [' A '] } }, now));
  const multiModelKey = usageQueryKey({ ...q, filter: { sources: ['ide'], models: ['gemini-4-argon-c', 'Gemini-4-Argon'] } }, now);
  assert.equal(multiModelKey, usageQueryKey({ ...q, filter: { sources: ['ide'], models: ['gemini-4-argon', 'GEMINI-4-ARGON-C', 'gemini-4-argon'] } }, now));
  assert.equal(
    usageQueryKey(query('today', null), now),
    usageQueryKey(query('today', { sources: ['all'], models: ['all'] }), now)
  );
  assert.deepEqual(toggleMultiFilterItem(['all'], 'm1'), ['m1']);
  assert.deepEqual(toggleMultiFilterItem(['m1'], 'm2'), ['m1', 'm2']);
  assert.deepEqual(toggleMultiFilterItem(['m1', 'm2'], 'm1'), ['m2']);
  assert.deepEqual(toggleMultiFilterItem(['m2'], 'm2'), ['all']);
  assert.deepEqual(toggleMultiFilterBatch(['all'], ['a', 'b']), ['a', 'b']);
  assert.deepEqual(toggleMultiFilterBatch(['c'], ['a', 'b']), ['c', 'a', 'b']);
  assert.deepEqual(toggleMultiFilterBatch(['c', 'a', 'b'], ['a', 'b']), ['c']);
  assert.deepEqual(toggleMultiFilterBatch(['a', 'b'], ['a', 'b']), ['all']);
  for (const [field, value] of Object.entries({ start_date: '2026-01-02', end_date: '2026-01-03', start_time: '01:01', end_time: '02:01', follow_now: true })) {
    assert.notEqual(key, usageQueryKey({ ...q, custom: { ...custom, [field]: value } }, now), field);
  }
  assert.notEqual(key, usageQueryKey({ ...q, timeRange: 'today' }, now));
  assert.notEqual(key, usageQueryKey({ ...q, filter: { ...q.filter, model: 'b' } }, now));
  assert.notEqual(key, usageQueryKey({ ...q, filter: { ...q.filter, sources: ['cli'] } }, now));
  assert.notEqual(key, usageQueryKey(q, new Date(2026, 9, 24, 12)));
  assert.equal(key, usageQueryKey(q, new Date(2026, 9, 23, 13))); // Not a new cache entry every second.

  const oldTZ = process.env.TZ;
  try {
    process.env.TZ = 'America/New_York';
    const beforeFallback = new Date('2026-11-01T05:30:00Z');
    const afterFallback = new Date('2026-11-01T06:30:00Z');
    assert.notEqual(usageQueryKey(q, beforeFallback), usageQueryKey(q, afterFallback));
    const easternKey = usageQueryKey(q, beforeFallback);
    process.env.TZ = 'UTC';
    assert.notEqual(easternKey, usageQueryKey(q, beforeFallback));
  } finally {
    if (oldTZ === undefined) delete process.env.TZ;
    else process.env.TZ = oldTZ;
  }
});

test('resolveUsageDisplayState bridges loading without locking switched ranges onto today after settle', () => {
  const todayStats = summary(10);
  const weekStats = summary(70);
  const todayKey = usageQueryKey(query('today'));
  const weekKey = usageQueryKey(query('7d'));

  // 1. Initial 'today' settled
  const step1 = resolveUsageDisplayState(
    todayKey,
    'today',
    { key: todayKey, stats: todayStats, error: null, loading: false },
    todayStats,
    true,
    null
  );
  assert.equal(step1.stats, todayStats);
  assert.equal(step1.chartTimeRange, 'today');
  assert.equal(step1.isLoading, false);

  // 2. Switch to '7d' while request is in-flight: temporarily bridges previous display
  const step2 = resolveUsageDisplayState(
    weekKey,
    '7d',
    { key: weekKey, stats: null, error: null, loading: true },
    null,
    true,
    step1.nextDisplay
  );
  assert.equal(step2.stats, todayStats);
  assert.equal(step2.chartTimeRange, 'today');
  assert.equal(step2.isLoading, true);

  // 3. If '7d' fails/settles without stats, it must NOT stay locked on 'today'
  const step3 = resolveUsageDisplayState(
    weekKey,
    '7d',
    { key: weekKey, stats: null, error: 'refresh usage cache failed', loading: false },
    null,
    true,
    step2.nextDisplay
  );
  assert.equal(step3.stats, null);
  assert.equal(step3.chartTimeRange, '7d');
  assert.equal(step3.loadError, 'refresh usage cache failed');
  assert.equal(step3.isLoading, false);
  assert.equal(step3.nextDisplay, null);

  // 4. When '7d' succeeds, stats and chartTimeRange reflect '7d'
  const step4 = resolveUsageDisplayState(
    weekKey,
    '7d',
    { key: weekKey, stats: weekStats, error: null, loading: false },
    weekStats,
    true,
    step3.nextDisplay
  );
  assert.equal(step4.stats, weekStats);
  assert.equal(step4.chartTimeRange, '7d');
  assert.equal(step4.isLoading, false);
});

test('pricing override helpers derive clean search hints, custom drafts, and concise rule summaries', () => {
  assert.equal(derivePricingSearchHint('raccoon/sn-deepseek-v4-1-flash'), 'deepseek-v4-1-flash');
  assert.equal(derivePricingSearchHint('byok-gemini-4-carbon-8f073563-high'), 'gemini-4-carbon');
  assert.equal(stripProviderScopePrefix('p_mvm7111v/group/auto-deepseek'), 'group/auto-deepseek');
  assert.equal(stripProviderScopePrefix('gemini-flash-worker-agy'), 'gemini-flash-worker-agy');

  const draft = candidateToCustomDraft({
    key: 'deepseek/deepseek-v4-flash',
    provider: 'deepseek',
    model_id: 'deepseek-v4-flash',
    input: 0.15,
    output: 0.6,
    cache_read: 0.003,
    cache_write: 0,
    reasoning: 0.6,
    has_input: true,
    has_output: true,
    has_cache_read: true,
    has_cache_write: false,
    has_reasoning: true,
    reasoning_from_output: false,
    has_tiers: false,
  });
  assert.deepEqual(draft, {
    input: '0.15',
    output: '0.6',
    cacheRead: '0.003',
    cacheWrite: '',
    reasoning: '0.6',
  });

  assert.equal(summarizePricingOverride({ mode: 'free' }, 'zh-CN'), '免费 ($0)');
  assert.equal(
    summarizePricingOverride({ mode: 'alias', alias_key: 'google/gemini-4-hydrogen' }, 'zh-CN'),
    '关联 → google/gemini-4-hydrogen'
  );
  assert.equal(
    summarizePricingOverride({ mode: 'custom', input: 0.3, output: 1.2, cache_read: 0 }, 'zh-CN'),
    '输入 $0.3 · 输出 $1.2 · 缓存 $0'
  );
  assert.equal(
    summarizePricingOverride({ mode: 'custom', input: 0.3, output: 1.2 }, 'en-US'),
    'In $0.3 · Out $1.2'
  );
});
