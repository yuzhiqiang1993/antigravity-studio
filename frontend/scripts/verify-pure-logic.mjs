#!/usr/bin/env node
/**
 * 前端纯逻辑模块自校验脚本。
 *
 * 针对无测试运行器（vitest/jest）的现状，用 Node 原生 TS 加载直接对被 1:1 复刻的
 * 纯算法模块做断言校验，验证格式化、几何、分桶、阻尼等核心逻辑行为。
 *
 * 运行：node --experimental-strip-types frontend/scripts/verify-pure-logic.mjs
 */
import { readdirSync, statSync, readFileSync, existsSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { loadRelayDialog } from './account-dialog-harness.mjs';
import { join, dirname, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const FRONTEND = resolve(HERE, '..');

/** 收集源码树中可独立加载的纯逻辑模块（无 JSX/无 DOM 依赖）。 */
const CASES_DIRS = [
  'src/domain/usage',
  'src/screens/Activity',
  'src/components/lib',
  'src/screens/Overview',
];

let pass = 0;
let fail = 0;
const failures = [];

function check(name, got, want) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (ok) {
    pass++;
  } else {
    fail++;
    failures.push(`${name}: got=${JSON.stringify(got)} want=${JSON.stringify(want)}`);
  }
}

function close(name, got, want, eps = 1e-9) {
  const ok = typeof got === 'number' && Math.abs(got - want) <= eps;
  if (ok) pass++;
  else {
    fail++;
    failures.push(`${name}: got=${got} want=${want}`);
  }
}

async function loadModule(relPath) {
  return import(pathToFileURL(join(FRONTEND, relPath)).href);
}

async function main() {
  // ---------- usageNumberFormatter ----------
  const fmt = await loadModule('src/domain/usage/usageNumberFormatter.ts');

  check('fmt.zh 10000', fmt.formatTokens(10000), '1 万');
  check('fmt.zh 12345', fmt.formatTokens(12345), '1.23 万');
  check('fmt.zh 3052028577', fmt.formatTokens(3052028577), '30.52 亿');
  check('fmt.zh 20000 trims zero', fmt.formatTokens(20000), '2 万');
  check('fmt.zh negative', fmt.formatTokens(-5), '0');
  check('fmt.en 1000', fmt.formatTokens(1000, true), '1.0K');
  check('fmt.en 1e9', fmt.formatTokens(1000000000, true), '1.00B');
  check('fmt.en 1234567', fmt.formatTokens(1234567, true), '1.2M');
  check('count 1234567', fmt.formatCount(1234567), '1,234,567');
  check('count 22595', fmt.formatCount(22595), '22,595');
  check('usd 830.5', fmt.formatUsdAmount(830.5), '831');
  check('usd 0.5', fmt.formatUsdAmount(0.5), '0.50');
  check('usd NaN', fmt.formatUsdAmount(NaN), '0');
  check('cny 9.99', fmt.formatCnyAmount(9.99), '10.0');
  check('pct 92.34', fmt.formatPercent(92.34), '92.3');
  check('pct 2dp', fmt.formatPercent(12.345, 2), '12.35');
  check('date zh', fmt.formatShortDate('2026-10-17'), '10月17日');
  check('date en', fmt.formatShortDate('2026-10-17', true), 'Oct 17');
  check('date invalid', fmt.formatShortDate('bad'), 'bad');

  // ---------- chartGeometry ----------
  const geo = await loadModule('src/domain/usage/chartGeometry.ts');
  const set = (s) => [...s].sort((a, b) => a - b);

  check('axis empty', set(geo.calculateVisibleAxisIndices(0, 800)), []);
  check('axis single', set(geo.calculateVisibleAxisIndices(1, 800)), [0]);
  check('axis two', set(geo.calculateVisibleAxisIndices(2, 800)), [0, 1]);
  check('axis all fit', set(geo.calculateVisibleAxisIndices(8, 800)), [0, 1, 2, 3, 4, 5, 6, 7]);
  const tight = geo.calculateVisibleAxisIndices(30, 600);
  check('axis keeps ends', set(tight).includes(0) && set(tight).includes(29), true);
  check('axis width 0 safe', set(geo.calculateVisibleAxisIndices(10, 0)), [0, 9]);

  // 相邻可见刻度间距必须满足最小间距约束
  for (const [b, w] of [[30, 600], [40, 800], [60, 500], [45, 700]]) {
    const idx = set(geo.calculateVisibleAxisIndices(b, w));
    const step = w / (b - 1);
    let min = Infinity;
    for (let i = 1; i < idx.length; i++) min = Math.min(min, (idx[i] - idx[i - 1]) * step);
    if (!(min >= 70)) {
      fail++;
      failures.push(`axis spacing b=${b} w=${w} gap=${min}`);
    } else pass++;
  }

  check('path empty', geo.appendSmoothSegments([]), '');
  check('path single', geo.appendSmoothSegments([{ x: 0, y: 0 }]), 'M 0 0');
  check('path two', geo.appendSmoothSegments([{ x: 0, y: 10 }, { x: 100, y: 20 }]),
    'M 0 10 C 50 10, 50 20, 100 20');

  const pts = geo.buildPlotPoints(3, [0, 50, 100], 200, 20, 200);
  check('plot count', pts.length, 3);
  close('plot yMin', pts[0].y, 200);
  close('plot yMax', pts[2].y, 20);
  close('plot yMid', pts[1].y, 110);
  check('plot single x centered', geo.buildPlotPoints(1, [42], 200, 20, 200)[0].x, 100);
  check('plot all zero', geo.buildPlotPoints(3, [0, 0, 0], 200, 20, 200).map((p) => p.y), [200, 200, 200]);

  // ---------- downsampleBuckets ----------
  const mk = (i) => ({
    date: `2026-01-${String((i % 28) + 1).padStart(2, '0')}`,
    input_tokens: i, output_tokens: i, cache_tokens: i,
    call_count: 1, total_tokens: 3 * i,
  });
  const small = [mk(3), mk(1), mk(2)];
  check('ds small size', geo.downsampleBuckets(small).length, 3);
  check('ds small sorted', geo.downsampleBuckets(small).map((b) => b.input_tokens), [1, 2, 3]);
  const big = Array.from({ length: 120 }, (_, i) => mk(i));
  const ds = geo.downsampleBuckets(big);
  check('ds <=60', ds.length <= 60, true);
  check('ds total conserved',
    ds.reduce((a, b) => a + b.total_tokens, 0),
    big.reduce((a, b) => a + b.total_tokens, 0));
  check('ds multi chunk range', ds[0].date.includes('~'), true);
  check('ds exactly 60 untouched', geo.downsampleBuckets(Array.from({ length: 60 }, (_, i) => mk(i))).length, 60);
  check('ds 61 -> 31', geo.downsampleBuckets(Array.from({ length: 61 }, (_, i) => mk(i))).length, 31);

  // ---------- marqueeGeometry ----------
  const mq = await loadModule('src/components/lib/marqueeGeometry.ts');
  close('beam 24%', mq.calculateMarqueeBeamLength(1000, 1), 240);
  close('beam 25% cap wins', mq.calculateMarqueeBeamLength(400, 1), 100);
  close('beam max arc cap', mq.calculateMarqueeBeamLength(5000, 1), 240);
  close('beam never over 25%', mq.calculateMarqueeBeamLength(600, 1), 150);
  close('beam custom 0.5', mq.calculateMarqueeBeamLength(1000, 1, 0.5), 500);
  close('beam custom clamp low', mq.calculateMarqueeBeamLength(1000, 1, 0.01), 50);
  close('beam custom clamp high', mq.calculateMarqueeBeamLength(1000, 1, 0.99), 900);
  check('beam zero length', mq.calculateMarqueeBeamLength(0, 1), 0);
  check('beam NaN custom', mq.calculateMarqueeBeamLength(1000, 1, NaN), 0);
  close('damped equal', mq.calculateDampedMarqueeSpeed(960, 960, 4.5), Math.sqrt(960 * 960) / 4.5);
  check('damped bigger faster',
    mq.calculateDampedMarqueeSpeed(1920, 960, 4.5) > mq.calculateDampedMarqueeSpeed(960, 960, 4.5), true);
  check('damped zero base', mq.calculateDampedMarqueeSpeed(1000, 0, 4.5), 0);

  // ---------- Models 页 providerUtils ----------
  const prov = await loadModule('src/domain/model/providerUtils.ts');

  // ---------- Accounts displaySorter ----------
  const accountsSorter = await loadModule('src/screens/Accounts/displaySorter.ts');
  const account = (id, email, overrides = {}) => ({
    id,
    profile: { email, name: '', tier: 'PRO' },
    tokens: { access_token: 'at-' + id, refresh_token: 'rt-' + id },
    has_usable_credential: true,
    is_active: false,
    is_pinned: false,
    sort_order: 0,
    status: 'ACTIVE',
    added_at: 0,
    last_refreshed_at: 0,
    tags: [],
    claude_status: 'AVAILABLE',
    gemini_status: 'AVAILABLE',
    ...overrides,
  });
  const weeklyQuota = (accountId, reset, percentage = 50, family = 'gemini') => ({
    accountId,
    email: accountId + '@test.com',
    fetchedAt: 0,
    tier: 'PRO',
    isPro: true,
    proChannelTier: 'COMMERCIAL_PAID',
    models: [],
    groups: [
      {
        family,
        label: family,
        displayName: family,
        buckets: [
          {
            id: family + '-5h',
            window: '5h',
            resetTimeEpochSeconds: reset,
            percentage: 80,
            remainingFraction: 0.8,
            isExhausted: false,
            family,
          },
          {
            id: family + '-weekly',
            window: 'weekly',
            resetTimeEpochSeconds: reset,
            percentage,
            remainingFraction: percentage / 100,
            isExhausted: percentage <= 0,
            family,
          },
        ],
      },
    ],
    isForbidden: false,
    isError: false,
  });
  const { calculateDisplayAccounts, calculateAccountDiagnosis } = accountsSorter;
  const now = 1_800_000_000;

  check(
    'sorter ordinary accounts follow email ascending order',
    calculateDisplayAccounts(
      [account('a', 'b@test.com'), account('b', 'a@test.com')],
      '',
      'EMAIL_ASC',
      'ASC',
      {},
      null,
      'GEMINI',
      now,
      { pinActive: true }
    ).map((acc) => acc.id),
    ['b', 'a']
  );

  check(
    'sorter pinActive off ignores host pinning',
    calculateDisplayAccounts(
      [account('a', 'a@test.com'), account('b', 'b@test.com')],
      '',
      'EMAIL_ASC',
      'ASC',
      {},
      null,
      'GEMINI',
      now,
      {
        pinActive: false,
        activeHostEmails: ['b@test.com'],
      }
    ).map((acc) => acc.id),
    ['a', 'b']
  );

  check(
    'sorter default ties fall back to id even in descending order',
    calculateDisplayAccounts(
      [account('b', 'b@test.com'), account('a', 'a@test.com')],
      '',
      'DEFAULT',
      'DESC',
      {},
      null,
      'GEMINI',
      now,
      { pinActive: true }
    ).map((acc) => acc.id),
    ['a', 'b']
  );

  check(
    'sorter weekly reset earliest first',
    calculateDisplayAccounts(
      [account('a', 'a@test.com'), account('b', 'b@test.com')],
      '',
      'DEFAULT',
      'ASC',
      {
        a: weeklyQuota('a', now + 90000),
        b: weeklyQuota('b', now + 5000),
      },
      null,
      'GEMINI',
      now,
      {
        pinActive: true,
        candidateMinPercent: 5,
      }
    ).map((acc) => acc.id),
    ['b', 'a']
  );

  // 同一周重置时间下，5h 更紧迫（重置更近）的账号必须排前面；升降序不得反转紧迫度。
  const urgencyQuotas = () => {
    const near = weeklyQuota('near', now + 100000);
    near.groups[0].buckets[0].resetTimeEpochSeconds = now + 3600;
    const far = weeklyQuota('far', now + 100000);
    far.groups[0].buckets[0].resetTimeEpochSeconds = now + 100000;
    return { near, far };
  };
  for (const direction of ['ASC', 'DESC']) {
    check(
      `sorter higher urgency first (${direction})`,
      calculateDisplayAccounts(
        [account('far', 'far@test.com'), account('near', 'near@test.com')],
        '',
        'DEFAULT',
        direction,
        urgencyQuotas(),
        null,
        'GEMINI',
        now,
        { pinActive: true, candidateMinPercent: 5 }
      ).map((acc) => acc.id),
      ['near', 'far']
    );
  }

  check(
    'sorter restricted claude always sinks even in descending order',
    calculateDisplayAccounts(
      [
        account('a', 'a@test.com', { claude_status: 'RESTRICTED' }),
        account('b', 'b@test.com'),
      ],
      '',
      'DEFAULT',
      'DESC',
      {
        a: weeklyQuota('a', now + 5000, 50, 'claude'),
        b: weeklyQuota('b', now + 5000, 50, 'claude'),
      },
      null,
      'CLAUDE',
      now,
      { pinActive: true }
    ).map((acc) => acc.id),
    ['b', 'a']
  );

  const priorityAccounts = [
    account('normal-a', 'a@test.com', { is_active: true, is_pinned: true }),
    account('normal-b', 'b@test.com'), account('normal-y', 'y@test.com'),
    account('host', ' Z@test.com '), account('bad-host', 'bad@test.com', { status: 'EXPIRED' }),
    account('bad-empty', 'empty@test.com'),
  ];
  for (const direction of ['ASC', 'DESC']) {
    check(`sorter fixed priorities survive ${direction}`, calculateDisplayAccounts(
      priorityAccounts, '', 'EMAIL_ASC', direction,
      { 'bad-empty': weeklyQuota('bad-empty', now + 5000, 0) }, null, 'GEMINI', now,
      { ideActiveEmail: 'z@test.com', appCliActiveEmail: 'bad@test.com' }
    ).map((acc) => acc.id), ['host', 'bad-host',
      ...(direction === 'ASC' ? ['normal-a', 'normal-b', 'normal-y'] : ['normal-y', 'normal-b', 'normal-a']), 'bad-empty']);
  }
  check('sorter primary without host login is ordinary', calculateDisplayAccounts(
    [account('primary', 'z@test.com', { is_active: true }), account('idle', 'a@test.com')],
    '', 'EMAIL_ASC', 'ASC', {}, null, 'GEMINI', now
  ).map((acc) => acc.id), ['idle', 'primary']);
  check('sorter fallback host account pins to top', calculateDisplayAccounts(
    [account('primary', 'z@test.com', { is_active: true }), account('idle', 'a@test.com')],
    '', 'EMAIL_ASC', 'ASC', {}, null, 'GEMINI', now,
    { fallbackHostAccountId: 'primary' }
  ).map((acc) => acc.id), ['primary', 'idle']);

  const scoredQuota = weeklyQuota('score', now + 86400);
  scoredQuota.groups[0].buckets[0].resetTimeEpochSeconds = now + 7200;
  scoredQuota.models = [{ ...scoredQuota.groups[0].buckets[0], remainingFraction: 0.1 }];
  const claudeQuota = weeklyQuota('score', now + 172800, 50, 'claude');
  scoredQuota.groups.push(...claudeQuota.groups);
  const geminiScore = calculateAccountDiagnosis(scoredQuota, 'gemini', now);
  const claudeScore = calculateAccountDiagnosis(scoredQuota, 'claude', now);
  check('urgency uses real group windows and Go formulas', [geminiScore.weeklyScore, geminiScore.fiveHourScore], [50, 40]);
  check('urgency is scoped to model family', [claudeScore.weeklyScore, claudeScore.fiveHourScore], [25, 80 * 3600 / 172800]);
  check('sorter consumes higher remaining weekly quota first at equal reset', calculateDisplayAccounts(
    [account('low', 'low@test.com'), account('high', 'high@test.com')], '', 'DEFAULT', 'ASC',
    { low: weeklyQuota('low', now + 86400, 3), high: weeklyQuota('high', now + 86400, 98) },
    null, 'GEMINI', now, { pinActive: false }
  ).map((acc) => acc.id), ['high', 'low']);
  check('urgency without evidence is unknown', calculateAccountDiagnosis(null, 'gemini', now).formattedWeeklyScore, '—');
  check('urgency does not score forbidden snapshots', calculateAccountDiagnosis({ ...scoredQuota, isForbidden: true }, 'gemini', now).formattedFiveHourScore, '—');
  check('urgency does not rank expired windows as urgent', calculateAccountDiagnosis(scoredQuota, 'gemini', now + 172800).formattedWeeklyScore, '—');

  // 候选资格先于紧迫分；1% / 3% 阈值均采用真实余额，边界为严格大于。
  for (const [threshold, fraction, eligible] of [[1, .01, false], [1, .0101, true],
    [1, .03, true], [3, .03, false], [3, .0301, true], [0, .03, false]]) {
    const subject = weeklyQuota('subject', now + 3600);
    subject.groups[0].buckets[0].remainingFraction = fraction;
    subject.groups[0].buckets[0].percentage = Math.round(fraction * 100);
    const reference = weeklyQuota('reference', now + 86400);
    for (const direction of ['ASC', 'DESC']) {
      check(`sorter threshold ${threshold}, true balance ${fraction}, ${direction}`, calculateDisplayAccounts(
        [account('subject', 'subject@test'), account('reference', 'reference@test')], '', 'DEFAULT', direction,
        { subject, reference }, null, 'GEMINI', now, { candidateMinPercent: threshold }
      ).map((acc) => acc.id), eligible ? ['subject', 'reference'] : ['reference', 'subject']);
    }
  }
  for (const family of ['gemini', 'claude']) {
    const subject = weeklyQuota('subject', now + 3600, 50, family);
    subject.groups[0].buckets = subject.groups[0].buckets.filter((bucket) => bucket.window === 'weekly');
    const reference = weeklyQuota('reference', now + 86400, 50, family);
    const order = (snapshot, clock = now) => calculateDisplayAccounts(
      [account('reference', 'reference@test'), account('subject', 'subject@test')], '', 'DEFAULT', 'DESC',
      { subject: snapshot, reference }, null, family === 'claude' ? 'CLAUDE' : 'GEMINI', clock,
      { candidateMinPercent: 1 }
    ).map((acc) => acc.id);
    check(`weekly-only ${family} is eligible`, order(subject), ['subject', 'reference']);
    check(`weekly expiry ${family} reorders unchanged snapshots`, order(subject, now + 3600), ['reference', 'subject']);
    for (const reset of [undefined, NaN, Infinity, now]) {
      const invalid = structuredClone(subject);
      invalid.groups[0].buckets[0].resetTimeEpochSeconds = reset;
      check(`weekly-only ${family} invalid reset ${reset} cannot gain priority`, order(invalid), ['reference', 'subject']);
    }
    const multiple = weeklyQuota('subject', now + 3600, 50, family);
    multiple.groups.push({ family, buckets: [{ ...multiple.groups[0].buckets[0], id: `${family}-second-5h`, remainingFraction: .01, percentage: 1 }] });
    check(`every ${family} 5h bucket must exceed threshold`, order(multiple), ['reference', 'subject']);
  }
  const tiedEarly = weeklyQuota('early', now + 3600, 25);
  const tiedLate = weeklyQuota('late', now + 7200, 50);
  tiedLate.groups[0].buckets[0].remainingFraction = .8;
  tiedEarly.groups[0].buckets[0].remainingFraction = .4;
  for (const direction of ['ASC', 'DESC']) {
    check(`direction breaks urgency ties by reset priority ${direction}`, calculateDisplayAccounts(
      [account('late', 'late@test'), account('early', 'early@test')], '', 'DEFAULT', direction,
      { early: tiedEarly, late: tiedLate }, null, 'GEMINI', now
    ).map((acc) => acc.id), direction === 'ASC' ? ['early', 'late'] : ['late', 'early']);
  }

  // 运行态热滞留稳定分区：宿主保持第一层固定置顶，活跃/热滞留账号（含普通周配额 0% 但正在跑 Argon 的活跃账号）按 FIFO 顺序紧随其后，闲置耗尽/不可用账号沉底
  const { applyActivePromotionOrder } = accountsSorter;
  const promoAccounts = [
    account('host', 'host@test.com'),
    account('a-idle', 'a@test.com'),
    account('b-second', 'b@test.com'),
    account('c-first', 'c@test.com'),
    account('d-argon-active', 'd@test.com'),
    account('e-exhausted', 'e@test.com'),
  ];
  const promoQuotas = {
    'd-argon-active': weeklyQuota('d-argon-active', now + 5000, 0),
    'e-exhausted': weeklyQuota('e-exhausted', now + 5000, 0),
  };
  check(
    'applyActivePromotionOrder keeps host at #1, promotes all active accounts (including 0% standard weekly running Argon) in FIFO order right after host, and keeps idle exhausted at tail',
    applyActivePromotionOrder(
      promoAccounts,
      new Map([['c-first', 1], ['b-second', 2], ['d-argon-active', 3]]),
      promoQuotas,
      'GEMINI',
      { activeHostEmails: ['host@test.com'], pinActive: true }
    ).map((acc) => acc.id),
    ['host', 'c-first', 'b-second', 'd-argon-active', 'a-idle', 'e-exhausted'],
  );
  check(
    'applyActivePromotionOrder preserves reference when no promoted accounts change order',
    applyActivePromotionOrder(promoAccounts, new Map(), promoQuotas, 'GEMINI', { activeHostEmails: ['host@test.com'] }) === promoAccounts,
    true,
  );

  // 超时解析遵守下限钳制语义（0/负数被下限吸收，而非回落默认值）
  close('connect default', prov.resolveTimeoutMs('', 30, 1), 30000);
  close('connect garbage', prov.resolveTimeoutMs('abc', 30, 1), 30000);
  close('connect 0 -> floor 1', prov.resolveTimeoutMs('0', 30, 1), 1000);
  close('connect neg -> floor 1', prov.resolveTimeoutMs('-5', 30, 1), 1000);
  close('connect 15', prov.resolveTimeoutMs('15', 30, 1), 15000);
  close('stream 0 -> floor 5', prov.resolveTimeoutMs('0', 600, 5), 5000);
  close('stream 2 -> floor 5', prov.resolveTimeoutMs('2', 600, 5), 5000);
  close('stream 6', prov.resolveTimeoutMs('6', 600, 5), 6000);
  close('request 0 -> floor 1', prov.resolveTimeoutMs('0', 600, 1), 1000);
  close('request 300', prov.resolveTimeoutMs('300', 600, 1), 300000);

  // 重试次数钳制到 0..10，默认 2
  check('retries empty', prov.resolveMaxRetries(''), 2);
  check('retries garbage', prov.resolveMaxRetries('xyz'), 2);
  check('retries 0', prov.resolveMaxRetries('0'), 0);
  check('retries 10 boundary', prov.resolveMaxRetries('10'), 10);
  check('retries 99 cap', prov.resolveMaxRetries('99'), 10);
  check('retries neg floor', prov.resolveMaxRetries('-4'), 0);

  // Base URL 规范化
  check('nb openai', prov.normalizeBaseUrl('api.openai.com/v1'), 'https://api.openai.com/v1');
  check('nb localhost', prov.normalizeBaseUrl('localhost:8000/v1'), 'http://localhost:8000/v1');
  check('nb 127', prov.normalizeBaseUrl('127.0.0.1:9000'), 'http://127.0.0.1:9000');
  check('nb keeps http', prov.normalizeBaseUrl('http://a.com'), 'http://a.com');
  check('nb blank', prov.normalizeBaseUrl('   '), '');
  check('nb trims', prov.normalizeBaseUrl('  api.x.com  '), 'https://api.x.com');

  // 端点推断
  check('se gemini bare', prov.suggestedEndpoints('api.x.com', 'gemini_generate_content'),
    { models: 'https://api.x.com/v1beta/models', generate: 'https://api.x.com/v1beta/models/{model}:generateContent' });
  check('se gemini v1beta kept', prov.suggestedEndpoints('https://api.x.com/v1beta', 'gemini_generate_content'),
    { models: 'https://api.x.com/v1beta/models', generate: 'https://api.x.com/v1beta/models/{model}:generateContent' });
  check('se openai chat', prov.suggestedEndpoints('api.openai.com', 'openai_chat_completions'),
    { models: 'https://api.openai.com/v1/models', generate: 'https://api.openai.com/v1/chat/completions' });
  check('se anthropic', prov.suggestedEndpoints('api.anthropic.com', 'anthropic_messages'),
    { models: 'https://api.anthropic.com/v1/models', generate: 'https://api.anthropic.com/v1/messages' });
  check('se openai responses', prov.suggestedEndpoints('api.openai.com', 'openai_responses'),
    { models: 'https://api.openai.com/v1/models', generate: 'https://api.openai.com/v1/responses' });
  check('se trailing slash', prov.suggestedEndpoints('https://api.x.com/', 'openai_chat_completions'),
    { models: 'https://api.x.com/v1/models', generate: 'https://api.x.com/v1/chat/completions' });
  check('se blank', prov.suggestedEndpoints('', 'openai_chat_completions'), { models: '', generate: '' });

  // 预设反查
  check('host with scheme', prov.extractHost('https://API.openai.com/v1'), 'api.openai.com');
  check('host blank', prov.extractHost('   '), '');
  const provPresets = [
    { id: 'p1', default_base_url: 'https://api.openai.com/v1' },
    { id: 'p2', default_base_url: 'https://api.deepseek.com' },
  ];
  check('preset hit', prov.detectPresetId('https://api.deepseek.com/v1', provPresets), 'p2');
  check('preset miss', prov.detectPresetId('https://unknown.com', provPresets), null);
  check('preset blank', prov.detectPresetId('', provPresets), null);

  // ---------- endpointClassifier ----------
  const ep = await loadModule('src/domain/activity/endpointClassifier.ts');
  check('ep grep_search', ep.classifyAgentAction('grep_search'), 'code_search');
  check('ep run_command', ep.classifyAgentAction('run_command'), 'command_exec');
  check('ep invoke_subagent', ep.classifyAgentAction('invoke_subagent'), 'subagent');
  check('ep unknown', ep.classifyAgentAction('brand_new'), 'custom_tool');
  check('ep blank', ep.classifyAgentAction('  '), 'chat_response');
  check('ep uppercase', ep.classifyAgentAction('RUN_COMMAND'), 'command_exec');
  check('ep root display', ep.resolveActivityEndpoint('/').displayName, '服务连通性探测');
  check('ep stream display', ep.resolveActivityEndpoint('/v1internal/x:streamGenerateContent').displayName, '流式内容生成');
  check('ep stream category', ep.resolveActivityEndpoint('/x:streamGenerateContent').category, 'ai_chat');
  check('ep models category', ep.resolveActivityEndpoint('/v1/models').category, 'system');
  check('ep quotas display', ep.resolveActivityEndpoint('/x:retrieveUserQuotaSummary').displayName, '账号配额同步');
  check('ep clean path', ep.cleanEndpointDisplayPath('/v1internal/abc:streamGenerateContent'), 'streamGenerateContent');
  check('ep cs task', ep.parseCompressionState('compression_task'), 'compression_task');
  check('ep cs unknown', ep.parseCompressionState('bogus'), 'none');
  check('ep phase compression', ep.resolveEndpointPhaseLabel({ path: '/x', compression_state: 'compression_task' }), '上下文压缩');
  check('ep phase tool edit', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'replace_file_content' }), '编辑文件');
  check('ep phase tool edit_file', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'edit_file' }), '编辑文件');
  check('ep phase tool create_file', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'write_to_file' }), '创建文件');
  check('ep phase tool delete_file', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'delete_file' }), '删除文件');
  check('ep phase tool read_file', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'read_file' }), '查看文件');
  check('ep phase tool view_terminal', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'manage_task' }), '查看终端');
  check('ep phase tool fetch_page', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'read_url_content' }), '读取网页');
  check('ep phase tool browser', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'open_browser_url' }), '操作浏览器');
  check('ep phase tool confirm', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'ask_question' }), '等待确认');
  check('ep phase tool subagent', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'invoke_subagent' }), '唤起子代理');
  check('ep phase tool unknown', ep.resolveEndpointPhaseLabel({ path: '/x', tool_call_name: 'unknown_mcp' }), '调用工具');
  check('ep phase chat', ep.resolveEndpointPhaseLabel({ path: '/v1/chat/completions' }), '会话回复');
  check('ep compression wins',
    ep.resolveEndpointPhaseLabel({ path: '/x', compression_state: 'web_search', tool_call_name: 'replace_file_content' }), '联网搜索');
  check('ep visual compression', ep.resolveEndpointVisualCategory({ path: '/x', compression_state: 'compression_task' }), 'compression_task');
  check('ep visual title', ep.resolveEndpointVisualCategory({ path: '/x', compression_state: 'title_generation' }), 'title_generation');
  check('ep visual tool edit', ep.resolveEndpointVisualCategory({ path: '/x', tool_call_name: 'write_to_file' }), 'code_edit');
  check('ep visual tool read', ep.resolveEndpointVisualCategory({ path: '/x', tool_call_name: 'view_file' }), 'file_read');
  check('ep visual subagent', ep.resolveEndpointVisualCategory({ path: '/x', tool_call_name: 'invoke_subagent' }), 'subagent');
  check('ep visual ai chat', ep.resolveEndpointVisualCategory({ path: '/x:streamGenerateContent' }), 'ai_chat');
  check('ep visual default', ep.resolveEndpointVisualCategory({ path: '/v1/health' }), 'default');
  check('ep visual compression wins over tool',
    ep.resolveEndpointVisualCategory({ path: '/x', compression_state: 'terminal_classifier', tool_call_name: 'run_command' }), 'terminal_classifier');

  // ---------- 拓扑会话配色 ----------
  const sc = await loadModule('src/screens/Overview/components/sessionColors.ts');
  const colorEntries = ['s1', 's2', 's3', 's4', 's5', 's6'].map((key) => ({ key }));
  const lightColors = sc.resolveSessionColorMap(colorEntries, false);
  const darkColors = sc.resolveSessionColorMap(colorEntries, true);
  check('session colors cover all sessions', lightColors.size, 6);
  check('session colors are unique', new Set(lightColors.values()).size, 6);
  check('session colors are stable across order',
    JSON.stringify([...sc.resolveSessionColorMap([...colorEntries].reverse(), false).entries()].sort()),
    JSON.stringify([...lightColors.entries()].sort()));
  check('session dark palette differs',
    [...lightColors.values()].some((color) => [...darkColors.values()].includes(color)), false);
  check('session lighten keeps hue family', sc.lightenColor('#2563EB', 0.2), '#5182ef');

  // ---------- i18n 键完整性 ----------
  // 解析 zh/en 字典与代码中引用的键，确保：1) 双向无缺失 2) 代码引用无悬空键
  const dictKeys = (rel) => {
    const text = readFileSync(join(FRONTEND, rel), 'utf8');
    return new Set([...text.matchAll(/^\s{2}([a-zA-Z][a-zA-Z0-9_]*):/gm)].map((m) => m[1]));
  };
  const zhKeys = dictKeys('src/i18n/zh_CN.ts');
  const enKeys = dictKeys('src/i18n/en_US.ts');
  const domainLocales = ['common', 'overview', 'accounts', 'models', 'sessions', 'activity', 'usage', 'settings', 'tray', 'global'];
  for (const domain of domainLocales) {
    for (const key of dictKeys(`src/i18n/locales/zh-CN/${domain}.ts`)) zhKeys.add(key);
    for (const key of dictKeys(`src/i18n/locales/en-US/${domain}.ts`)) enKeys.add(key);
  }

  const onlyZh = [...zhKeys].filter((k) => !enKeys.has(k));
  const onlyEn = [...enKeys].filter((k) => !zhKeys.has(k));
  check('i18n zh/en 无单向缺失', [onlyZh.length, onlyEn.length], [0, 0]);

  // 扫描源码中真实引用字典键的形态：
  //   str.<key> / (s as any).<key> / dict.<key>
  //   t('<key>' ...) / t("<key>" ...)
  // 只匹配紧跟这些前缀的标识符，避免把 s.notice / str.Motion 等对象成员误判为键。
  const KEY_ACCESS = /(?:\bstr|\bs\s+as\s+any|\bdict)\.([a-zA-Z][a-zA-Z0-9_]*)/g;
  const KEY_CALL = /\bt\(\s*['"]([a-zA-Z][a-zA-Z0-9_]*)['"]/g;
  const scanDir = (dir) => {
    const found = new Set();
    const walk = (rel) => {
      for (const name of readdirSync(join(FRONTEND, rel))) {
        const child = rel + '/' + name;
        if (statSync(join(FRONTEND, child)).isDirectory()) {
          walk(child);
        } else if (/\.(ts|tsx)$/.test(name) && !child.includes('/i18n/')) {
          // 去掉注释，避免把注释里提到的 t('k') 之类示例当成真实引用
          const text = readFileSync(join(FRONTEND, child), 'utf8')
            .replace(/\/\*[\s\S]*?\*\//g, '')
            .replace(/(^|[^:])\/\/.*$/gm, '$1');
          for (const m of text.matchAll(KEY_ACCESS)) found.add(m[1]);
          for (const m of text.matchAll(KEY_CALL)) found.add(m[1]);
        }
      }
    };
    walk(dir);
    return found;
  };
  // 排除 JS 内建 String/Array 方法名（源码里 `str` 也被用作颜色解析的字符串变量）
  const BUILTIN = new Set([
    'startsWith', 'endsWith', 'slice', 'substring', 'substr', 'indexOf', 'lastIndexOf',
    'match', 'replace', 'replaceAll', 'split', 'trim', 'trimStart', 'trimEnd', 'padStart',
    'padEnd', 'toLowerCase', 'toUpperCase', 'at', 'charAt', 'charCodeAt', 'codePointAt',
    'concat', 'includes', 'repeat', 'normalize', 'localeCompare', 'search', 'length',
    'map', 'filter', 'forEach', 'find', 'findIndex', 'some', 'every', 'reduce', 'reduceRight',
    'join', 'sort', 'reverse', 'flat', 'flatMap', 'push', 'pop', 'shift', 'unshift',
    'keys', 'values', 'entries', 'assign', 'freeze', 'from', 'isArray', 'stringify', 'parse',
    'now', 'random', 'floor', 'ceil', 'round', 'abs', 'max', 'min', 'sqrt', 'pow',
  ]);
  const referenced = scanDir('src');
  const dangling = [...referenced].filter((k) => k.length > 2 && !zhKeys.has(k) && !BUILTIN.has(k));
  if (dangling.length > 0) {
    fail++;
    failures.push(`i18n 悬空键 (${dangling.length}): ${dangling.slice(0, 15).join(', ')}`);
  } else {
    pass++;
  }

  // ---------- 拓扑卡片聚合键 ----------
  const topo = await loadModule('src/domain/topology/types.ts');
  const mkSession = (over) => ({
    sessionId: 'sess-1',
    sourceHost: 'app',
    isOfficial: true,
    accountEmailOrProvider: 'a@example.com',
    quotaBadgeText: 'BYOK',
    fiveHourQuotaPercent: 90,
    modelName: 'gemini-3-flash',
    inferenceTier: '',
    elapsedSeconds: 1,
    tokenCount: 10,
    exitAlpha: 1,
    startedAtMs: 0,
    phase: 'THINKING',
    clientSourceName: 'Antigravity App',
    requestId: 'req-1',
    isSubagent: false,
    isActivelyWorking: true,
    ...over,
  });

  // 同宿主 + 同账号 + 同模型 → 聚合成一张卡片
  check('card same -> 1', topo.aggregateByAccountAndModel([
    mkSession({ sessionId: 's1', requestId: 'r1' }),
    mkSession({ sessionId: 's2', requestId: 'r2' }),
  ]).length, 1);
  // 模型不同 → 两张卡片
  check('card model differs', topo.aggregateByAccountAndModel([
    mkSession({}),
    mkSession({ sessionId: 's2', requestId: 'r2', modelName: 'gemini-3-pro' }),
  ]).length, 2);
  // 账号（供应商）不同 → 两张卡片
  check('card account differs', topo.aggregateByAccountAndModel([
    mkSession({}),
    mkSession({ sessionId: 's2', requestId: 'r2', accountEmailOrProvider: 'b@example.com' }),
  ]).length, 2);
  // 子代理标记不同 → 两张卡片
  check('card subagent differs', topo.aggregateByAccountAndModel([
    mkSession({}),
    mkSession({ sessionId: 's2', requestId: 'r2', isSubagent: true }),
  ]).length, 2);
  // 宿主不同 → 两张卡片
  check('card host differs', topo.aggregateByAccountAndModel([
    mkSession({}),
    mkSession({ sessionId: 's2', requestId: 'r2', sourceHost: 'cli' }),
  ]).length, 2);
  // 并发聚合时 activeSessionCount 按 sessionId 去重
  check('card concurrent count', topo.aggregateByAccountAndModel([
    mkSession({ sessionId: 's1', requestId: 'r1' }),
    mkSession({ sessionId: 's1', requestId: 'r2' }),
  ])[0].activeSessionCount, 1);
  // 同宿主不同客户端别名（如 Antigravity for VS Code、Cockpit 与 VS Code）合并去重，避免重复展示
  check('card deduplicates host client aliases', topo.aggregateByAccountAndModel([
    mkSession({ sessionId: 's1', requestId: 'r1', sourceHost: 'extension', clientSourceName: 'Antigravity for VS Code' }),
    mkSession({ sessionId: 's2', requestId: 'r2', sourceHost: 'extension', clientSourceName: 'VS Code' }),
    mkSession({ sessionId: 's3', requestId: 'r3', sourceHost: 'extension', clientSourceName: 'Cockpit' }),
  ])[0].clientSourceNames, ['VS Code']);

  // ---------- 目标模型配额解析（Argon 周配额、5h 优先、三方模型不显示） ----------
  const sampleAccounts = [{ id: 'acc-1', profile: { email: 'a@example.com' } }];
  const sampleQuotas = {
    'acc-1': {
      accountId: 'acc-1',
      email: 'a@example.com',
      groups: [
        {
          id: 'gemini',
          family: 'gemini',
          buckets: [
            { id: 'gemini-5h', window: '5h', percentage: 91, disabled: false },
            { id: 'gemini-weekly', window: 'weekly', percentage: 70, disabled: false },
          ],
        },
        {
          id: 'gemini-argon',
          family: 'gemini',
          buckets: [
            { id: 'gemini-4-argon', window: 'weekly', percentage: 85, disabled: false },
          ],
        },
      ],
      models: [],
    },
  };

  // 普通 Gemini 模型：优先命中 5h 91.00%
  const geminiQuota = topo.resolveAccountModelQuota(sampleAccounts, sampleQuotas, 'a@example.com', 'gemini-3.8-flash-high');
  check('gemini model uses 5h quota', geminiQuota?.window, '5h');
  check('gemini model 5h percentage', geminiQuota?.percent, 91);
  check('gemini model badge text', geminiQuota?.badgeText, '5h 91.00%');

  // Argon 模型：命中 Argon 周额度（85.00%），不再错误获取普通 Gemini 的 5h
  const argonQuota = topo.resolveAccountModelQuota(sampleAccounts, sampleQuotas, 'a@example.com', 'gemini-4-argon-medium');
  check('argon model uses weekly quota', argonQuota?.window, 'weekly');
  check('argon model weekly percentage', argonQuota?.percent, 85);
  check('argon model badge text', argonQuota?.badgeText, '周 85.00%');

  // 非 literal argon ID 的模型通过快照 displayName / family 动态识别为 Argon 池
  const opaqueQuotas = {
    'acc-1': {
      ...sampleQuotas['acc-1'],
      models: [
        { id: 'orch-tier-custom', runtimeModelId: 'orch-tier-custom', displayName: 'Agent Mode (Argon)', family: 'gemini-argon', window: 'weekly', percentage: 85, disabled: false },
      ],
    },
  };
  const opaqueArgonQuota = topo.resolveAccountModelQuota(sampleAccounts, opaqueQuotas, 'a@example.com', 'orch-tier-custom');
  check('opaque argon model uses weekly quota via snapshot metadata', opaqueArgonQuota?.window, 'weekly');
  check('opaque argon model weekly percentage', opaqueArgonQuota?.percent, 85);

  // 聚合到卡片：Argon 节点显示周配额
  const argonCard = topo.aggregateByAccountAndModel(
    [mkSession({ modelName: 'gemini-4-argon-medium' })],
    sampleAccounts,
    sampleQuotas
  )[0];
  check('argon card quota window is weekly', argonCard.quotaWindow, 'weekly');
  check('argon card quota percent is 85', argonCard.quotaPercent, 85);
  check('argon card badge text is 周 85.00%', argonCard.quotaBadgeText, '周 85.00%');

  // 三方模型（非官方）：配额徽标都获取不到或者是三方模型就不显示
  const byokCard = topo.aggregateByAccountAndModel(
    [mkSession({ isOfficial: false, quotaBadgeText: 'BYOK' })],
    sampleAccounts,
    sampleQuotas
  )[0];
  check('byok card quotaBadgeText is empty', byokCard.quotaBadgeText, '');
  check('byok card quotaPercent is null', byokCard.quotaPercent, null);

  // 展示名必须能归一化成宿主键（后端 source_host 现下发 "Antigravity App"，历史数据仍可能是 "Antigravity 2.0"）
  check('hostkey display app', topo.normalizeHostKey('Antigravity App'), 'app');
  check('hostkey legacy app display', topo.normalizeHostKey('Antigravity 2.0'), 'app');
  check('hostkey standalone_app alias', topo.normalizeHostKey('standalone_app'), 'app');
  check('hostkey display cli', topo.normalizeHostKey('Antigravity CLI'), 'cli');
  check('hostkey display ide', topo.normalizeHostKey('Antigravity IDE'), 'ide');
  check('hostkey codeium ua feature', topo.normalizeHostKey('Codeium Language Server'), 'ide');
  check('hostkey display vscode', topo.normalizeHostKey('Antigravity for VS Code'), 'extension');
  check('hostkey antigravity extension', topo.normalizeHostKey('Antigravity Extension'), 'extension');
  check('hostkey vscode alias', topo.normalizeHostKey('vscode'), 'extension');
  check('hostkey rejects cursor', topo.normalizeHostKey('cursor'), null);
  check('hostkey rejects windsurf', topo.normalizeHostKey('windsurf'), null);
  check('hostkey rejects jetbrains', topo.normalizeHostKey('jetbrains'), null);
  check('hostkey rejects zed', topo.normalizeHostKey('zed'), null);
  check('hostkey rejects xcode', topo.normalizeHostKey('xcode'), null);
  for (const thirdParty of [
    'my_cursor_ide',
    'cursor-ide',
    'Cursor IDE',
    'windsurf ide',
    'jetbrains_ide',
    'zed_cli',
    'chrome-extension',
    'browser_extension',
    'foo-extension',
    'antigravity-cursor',
    'trae-ide',
    'vscodium',
  ]) {
    check(`hostkey rejects compound ${thirdParty}`, topo.normalizeHostKey(thirdParty), null);
  }
  check('hostkey does not confuse customized with zed', topo.normalizeHostKey('customized antigravity'), 'app');
  check('hostkey other', topo.normalizeHostKey('Other Client'), null);

  const emptySourceHostSessions = topo.normalizeTopologySessions(
    [
      { session_id: 's-empty-1', source_host: '', source_type: 'cli', client: 'Antigravity CLI' },
      { session_id: 's-blank-2', source_host: '   ', client: 'VS Code' },
      { session_id: 's-fallback-3', source_host: '', sourceHost: 'ide' },
    ],
    () => 0,
  );
  check(
    'normalizeTopologySessions falls back past empty source_host',
    emptySourceHostSessions.map((item) => item.sourceHost),
    ['cli', 'extension', 'ide'],
  );

  // ---------- 配置保存：失败不发布/不提示成功/不关闭，成功链只在确认后执行 ----------
  const { runConfigSave, configSaveErrorMessage } = await loadModule('src/utils/configSave.ts');
  const saveError = new Error('disk full');
  const saveEffects = [];
  let publishedConfig = { enabled: false };
  let rejectSave;
  const rejectedSave = runConfigSave(
    () => new Promise((_, reject) => { rejectSave = reject; }),
    () => { publishedConfig = { enabled: true }; saveEffects.push('publish', 'success', 'refresh', 'dismiss'); },
    (error) => saveEffects.push(configSaveErrorMessage(error)),
  );
  check('save pending keeps old config', publishedConfig.enabled, false);
  check('save pending has no success effects', saveEffects, []);
  rejectSave(saveError);
  check('save rejection resolves false for UI events', await rejectedSave, false);
  check('save rejection keeps old config', publishedConfig.enabled, false);
  check('save rejection only reports error', saveEffects, ['disk full']);
  let resolveSave;
  const acceptedSave = runConfigSave(
    () => new Promise((resolve) => { resolveSave = resolve; }),
    () => { publishedConfig = { enabled: true }; saveEffects.push('publish', 'success', 'refresh', 'dismiss'); },
    () => saveEffects.push('unexpected error'),
  );
  check('save success also waits for persistence', publishedConfig.enabled, false);
  resolveSave();
  check('save success resolves true', await acceptedSave, true);
  check('save success publishes new config', publishedConfig.enabled, true);
  check('save success keeps follow-up order', saveEffects, ['disk full', 'publish', 'success', 'refresh', 'dismiss']);
  const cancelledEffects = [];
  check('handled save failure propagates false to dialog', await runConfigSave(
    async () => false,
    () => cancelledEffects.push('dismiss'),
    () => cancelledEffects.push('duplicate error'),
  ), false);
  check('handled save failure does not dismiss or duplicate notice', cancelledEffects, []);
  check('save catches synchronous throw', await runConfigSave(
    () => { throw saveError; },
    () => cancelledEffects.push('success'),
    () => cancelledEffects.push('error'),
  ), false);
  check('save synchronous error has no success effects', cancelledEffects, ['error']);
  check('save formats native string error', configSaveErrorMessage('permission denied'), 'permission denied');
  check('save formats native object error', configSaveErrorMessage({ message: 'read only' }), 'read only');
  check('save formats unknown error', configSaveErrorMessage(null), '未知错误');

  // 复用真实 UsageStatsController 专项，保留 error/stale/unmount 覆盖；
  // 独立进程隔离 mock timers 与后续 IPC 加载钩子，测试失败或超时直接使本脚本失败。
  {
    const { execFileSync } = await import('node:child_process');
    execFileSync(process.execPath, [
      '--experimental-strip-types', '--test',
      join(FRONTEND, 'scripts/verify-usage-presentation.test.mjs'),
    ], { stdio: 'inherit', timeout: 60_000 });
    execFileSync('bun', ['test', join(FRONTEND, 'scripts/verify-store-snapshots.test.mjs')],
      { stdio: 'inherit', timeout: 60_000, cwd: FRONTEND });
  }

  // 加载真实 IPC/store，用内存 MyGo runtime 代替宿主；TS 转译仅在内存中进行。
  const { default: ts } = await import('typescript');
  const sourceRoot = pathToFileURL(join(FRONTEND, 'src') + '/').href;
  const hooks = registerHooks({
    resolve(specifier, context, nextResolve) {
      if (context.parentURL?.startsWith(sourceRoot) && specifier.startsWith('.')) {
        const url = new URL(specifier + '.ts', context.parentURL);
        if (existsSync(url)) return nextResolve(url.href, context);
      }
      return nextResolve(specifier, context);
    },
    load(url, context, nextLoad) {
      if (url.startsWith(sourceRoot) && url.endsWith('.ts')) {
        return {
          format: 'module',
          shortCircuit: true,
          source: ts.transpileModule(readFileSync(new URL(url), 'utf8'), {
            compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
          }).outputText,
        };
      }
      return nextLoad(url, context);
    },
  });
  const originalRuntime = Object.getOwnPropertyDescriptor(globalThis, 'mygo');
  const originalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, 'window');
  const unhandledSaves = [];
  const recordUnhandledSave = (error) => unhandledSaves.push(String(error));
  process.on('unhandledRejection', recordUnhandledSave);
  try {
    // 只执行页面的保存回调，不加载 React 页面或连接桌面 RPC。
    const modelMapper = await loadModule('src/screens/Models/configMapper.ts');
    let saveInitializer;
    for (const relPath of [
      'src/screens/Models/ModelsScreen.tsx',
      'src/screens/Models/hooks/useProviderCrudActions.ts',
    ]) {
      const modelsSource = ts.createSourceFile(relPath,
        readFileSync(join(FRONTEND, relPath), 'utf8'),
        ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
      const findSaveHandler = (node) => {
        if (ts.isVariableDeclaration(node) && node.name.getText(modelsSource) === 'handleSaveProvider') {
          saveInitializer = node.initializer.getText(modelsSource);
        }
        ts.forEachChild(node, findSaveHandler);
      };
      findSaveHandler(modelsSource);
    }
    if (!saveInitializer) throw new Error('ModelsScreen.handleSaveProvider not found');
    const saveHandlerCode = ts.transpileModule(`const handler = ${saveInitializer};`, {
      compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
    }).outputText;
    const makeSaveHandler = new Function('context', `
      const { useCallback, StudioApi, applyConfig, onSaveConfig, setSelectedTabId,
        editingSingleModel, providerModelBindings, resolveProviderBindingsForSave } = context;
      ${saveHandlerCode}
      return handler;
    `);
    const binding = (id, providerId, enabled) => ({
      binding_id: id, provider_config_id: providerId, provider_model_id: 'model-' + id,
      display_name: id, enabled, source: 'byok',
      capabilities: { roles: ['agent'], input_modalities: ['text'], output_modalities: ['text'],
        tools: true, reasoning: { supported: false } },
      token_limits: { context_window: 131072, output_token_limit: 4096 },
      compression_policy: { enabled: true, token_threshold: 32000, max_token_limit: 64000, max_output_tokens: 4096 },
    });
    // 使用供应商向导实际调用的两个 mapper，而不是直接构造能力过滤器的输入。
    const discoverAndSave = (info, prior = []) => {
      const { models } = modelMapper.mergeDiscoveredCatalogModels(
        [info], modelMapper.createManualCatalogConfigs(prior), 'openai_chat_completions');
      return modelMapper.buildFinalProviderModelBindings(models, [info.id], prior, 'p', 'openai_chat_completions')[0];
    };
    const reports = (input, output) => ({ id: 'model-a', input_modalities: input, output_modalities: output,
      input_token_limit: 4096, output_token_limit: 512 });
    for (const [input, output, expectedRoles] of [
      [['text'], ['image'], ['image_generation']], [['IMAGE'], ['TEXT'], ['agent']],
      [['text', 'image'], ['text'], ['agent']], [['audio'], ['audio'], []],
    ]) {
      const info = reports(input, output);
      const first = discoverAndSave(info);
      const again = discoverAndSave(info, [first]);
      for (const saved of [first, again]) {
        check('provider editor round trip ' + JSON.stringify([input, output]),
          [saved.capabilities.input_modalities, saved.capabilities.output_modalities, saved.capabilities.roles,
            saved.token_limits.context_window, saved.token_limits.output_token_limit],
          [input.map(v => v.toLowerCase()), output.map(v => v.toLowerCase()), expectedRoles, 4096, 512]);
      }
    }
    const legacyTextBinding = binding('a', 'p', false);
    for (const [info, input, output, roles] of [
      [reports(['image'], ['text']), ['image'], ['text'], ['agent']],
      [reports(['text'], ['image']), ['text'], ['image'], ['image_generation']],
      [reports(['text', 'image'], ['text']), ['text'], ['text'], ['agent']], // 手动关闭视觉
      [{ id: 'model-a' }, ['text'], ['text'], ['agent']],
    ]) {
      const fixed = discoverAndSave(info, [legacyTextBinding]);
      check('rediscovery corrects conflicting legacy capabilities only',
        [fixed.capabilities.input_modalities, fixed.capabilities.output_modalities, fixed.capabilities.roles,
          fixed.binding_id, fixed.enabled, fixed.compression_policy, fixed.token_limits.context_window],
        [input, output, roles, 'a', false, legacyTextBinding.compression_policy, 131072]);
    }
    const target = binding('a', 'p', false);
    const sibling = binding('b', 'p', false);
    const enabledSibling = binding('d', 'p', true);
    const otherProvider = { ...binding('c', 'q', true), provider_model_id: target.provider_model_id };
    const currentBindings = [sibling, otherProvider, target, enabledSibling];
    const beforeBindings = JSON.stringify(currentBindings);
    const draft = { ...modelMapper.toCatalogModelConfig(target), name: 'Edited A', inputTokenLimit: 262144 };
    const submitted = modelMapper.buildFinalProviderModelBindings(
      [draft], [target.provider_model_id], currentBindings, 'p', 'openai_chat_completions');
    check('single model dialog submits only edited binding', submitted.map((item) => item.binding_id), ['a']);
    const runModelSave = async (editingSingleModel, bindings, providerModelBindings = currentBindings, reject = false) => {
      const calls = [];
      const effects = [];
      const handler = makeSaveHandler({
        useCallback: (callback) => callback,
        StudioApi: {
          saveProviderWithBindings: async (provider, savedBindings) => {
            calls.push({ provider, bindings: savedBindings });
            if (reject) throw new Error('model save failed');
          },
          getConfig: async () => { effects.push('refresh'); return { provider_model_bindings: calls[0].bindings }; },
        },
        applyConfig: () => effects.push('apply'),
        onSaveConfig: () => effects.push('publish'),
        setSelectedTabId: () => effects.push('select'),
        editingSingleModel, providerModelBindings,
        resolveProviderBindingsForSave: modelMapper.resolveProviderBindingsForSave,
      });
      const error = await handler({ id: 'p', name: 'Provider P' }, bindings);
      return { error, calls, effects };
    };
    const singleSave = await runModelSave(target, submitted);
    check('single model save succeeds', singleSave.error, null);
    check('single model save uses one synchronized provider write', singleSave.calls.length, 1);
    const singleBindings = singleSave.calls[0].bindings;
    check('single model save retains siblings in provider order', singleBindings.map((item) => item.binding_id), ['b', 'a', 'd']);
    check('single model save preserves disabled sibling object', singleBindings.find((item) => item.binding_id === 'b') === sibling, true);
    check('single model save preserves enabled sibling object', singleBindings.find((item) => item.binding_id === 'd') === enabledSibling, true);
    check('single model save keeps edited binding identity and enabled state',
      singleBindings.find((item) => item.binding_id === 'a'), submitted[0]);
    check('single model mapper preserves original identity, disabled state and policy',
      [submitted[0].binding_id, submitted[0].enabled, submitted[0].compression_policy],
      [target.binding_id, target.enabled, target.compression_policy]);
    check('single model save excludes other provider with same upstream model ID',
      singleBindings.some((item) => item.provider_config_id !== 'p'), false);
    check('single model save updates name and token limits',
      [submitted[0].display_name, submitted[0].token_limits.context_window], ['Edited A', 262144]);
    const latestSibling = { ...sibling, enabled: true, compression_policy: { ...sibling.compression_policy, token_threshold: 40000 } };
    const latestSave = await runModelSave(target, submitted,
      currentBindings.map((item) => item === sibling ? latestSibling : item));
    check('single model save uses latest sibling state rather than dialog snapshot',
      latestSave.calls[0].bindings.find((item) => item.binding_id === 'b') === latestSibling, true);
    const extraEdits = await runModelSave(target, [...submitted, { ...sibling, enabled: true }]);
    check('single model save ignores unrelated submitted sibling changes',
      extraEdits.calls[0].bindings.find((item) => item.binding_id === 'b') === sibling, true);
    for (const [name, edited, bindings, current] of [
      ['missing edit result', target, [], currentBindings],
      ['deleted target', target, submitted, currentBindings.filter((item) => item.binding_id !== 'a')],
      ['wrong provider target', otherProvider, submitted, currentBindings],
      ['mismatched upstream model', target, [{ ...submitted[0], provider_model_id: sibling.provider_model_id }], currentBindings],
    ]) {
      const rejected = await runModelSave(edited, bindings, current);
      check('single model save rejects ' + name, typeof rejected.error === 'string' && rejected.error.length > 0, true);
      check('single model save skips write for ' + name, rejected.calls, []);
      check('single model save skips success effects for ' + name, rejected.effects, []);
    }
    const fullSave = await runModelSave(null, submitted);
    check('full provider save still deletes unselected siblings', fullSave.calls[0].bindings, submitted);
    const emptyFullSave = await runModelSave(null, []);
    check('full provider save does not restore intentionally removed bindings', emptyFullSave.calls[0].bindings, []);
    const newSave = await runModelSave(null, submitted, []);
    check('new provider save keeps submitted bindings', newSave.calls[0].bindings, submitted);
    const failedModelSave = await runModelSave(target, submitted, currentBindings, true);
    check('single model save failure returns error', failedModelSave.error, 'model save failed');
    check('single model save failure has no success effects', failedModelSave.effects, []);
    check('model saves do not mutate input bindings or sibling policies', JSON.stringify(currentBindings), beforeBindings);

    const { StudioApi } = await loadModule('src/ipc/bindings.ts');
    const probeError = new Error('fake model RPC rejected');
    globalThis.mygo = { call: async () => { throw probeError; } };
    for (const [name, action] of [
      ['single', () => StudioApi.testModelConnection({ binding_id: 'a' })],
      ['batch', () => StudioApi.testProviderModels('p')],
    ]) {
      let caught;
      try { await action(); } catch (error) { caught = error; }
      check('model IPC preserves original ' + name + ' rejection', caught === probeError, true);
    }

    // Relay：执行真实 IPC、页面保存入口和弹窗组件；只替换 runtime、hooks 和叶子 UI。
    {
      const sourceFile = (path) => ts.createSourceFile(path,
        readFileSync(join(FRONTEND, path), 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
      const screen = sourceFile('src/screens/Accounts/AccountsScreen.tsx');
      const screenSources = [
        screen,
        sourceFile('src/screens/Accounts/hooks/useRelayConfigActions.ts'),
      ];
      const compileDeclarations = (sourceOrSources, names, context) => {
        const sources = Array.isArray(sourceOrSources) ? sourceOrSources : [sourceOrSources];
        const declarations = new Map();
        for (const source of sources) {
          const visit = (node) => {
            if (ts.isVariableDeclaration(node) && names.includes(node.name.getText(source))) {
              declarations.set(node.name.getText(source), `const ${node.name.getText(source)} = ${node.initializer.getText(source)};`);
            }
            if (ts.isFunctionDeclaration(node) && names.includes(node.name?.text)) {
              declarations.set(node.name.text, node.getText(source).replace(/^export\s+/, ''));
            }
            ts.forEachChild(node, visit);
          };
          visit(source);
        }
        const code = names.map((name) => {
          if (!declarations.has(name)) throw new Error('Relay declaration not found: ' + name);
          return declarations.get(name);
        }).join('\n');
        const js = ts.transpileModule(code, { compilerOptions: {
          module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020, jsx: ts.JsxEmit.React,
        } }).outputText;
        return new Function(...Object.keys(context), js + `\nreturn { ${names.join(', ')} };`)(...Object.values(context));
      };
      const relayTypes = await loadModule('src/domain/quota/types.ts');
      const relayLogic = await loadModule('src/domain/quota/accountPoolRelayLogic.ts');
      const modelDispatchLogic = await loadModule('src/domain/quota/modelDispatchLogic.ts');
      const strategies = await loadModule('src/utils/accountPoolStrategy.ts');
      const relayError = new Error('fake relay disk full');
      const initial = { enabled: true, strategy: 'FAILOVER_RELAY', candidate_min_percent: 5,
        rate_limit_cooldown_seconds: 60, excluded_account_ids: ['keep'] };
      let published = initial;
      let configRevision = 7;
      let saving = false;
      let completeRPC;
      let rejectRPC;
      const writes = [];
      const effects = [];
      const notices = [];
      const relaySavePending = { current: false };
      let rejectRefresh = false;
      globalThis.mygo = {
        call: (method, ...args) => {
          if (method !== 'StudioService.SetRelayConfig') throw new Error('Unexpected relay fake RPC: ' + method);
          writes.push(args);
          return new Promise((resolve, reject) => { completeRPC = resolve; rejectRPC = reject; });
        },
      };
      let caught;
      const ipcRejection = StudioApi.setRelayConfig(initial, configRevision).catch((error) => { caught = error; });
      rejectRPC(relayError);
      await ipcRejection;
      check('relay IPC preserves original runtime rejection', caught === relayError, true);
      check('relay IPC forwards the caller revision', writes[0], [initial, configRevision]);
      writes.length = 0;
      const t = (key, args) => args?.error ? `${key}: ${args.error}` : key;
      const renderScreenHandlers = () => compileDeclarations(screenSources, [
        'saveRelayConfig', 'handleQuickRelaySave', 'handleSelectStrategy',
        'handleToggleModelDispatch', 'handleToggleRelayEnabled', 'handleUpdateCandidateMinPercent',
      ], {
        StudioApi, runConfigSave, configSaveErrorMessage, relaySavePending, relayConfig: published, configRevision, t,
        accounts: [{ id: 'a' }, { id: 'b' }],
        relayDisableReason: null,
        hasModelDispatchRules: modelDispatchLogic.hasModelDispatchRules,
        openModelDispatchDialog: (focusId) => effects.push(['openModelDispatch', focusId]),
        setRelayDialogDraft: (draft) => effects.push(['draft', draft]),
        setShowRelayConfigModal: (open) => effects.push(['modal', open]),
        accountPoolStrategyLabel: strategies.accountPoolStrategyLabel,
        language: 'zh-CN',
        useConfigStore: {
          getState: () => ({
            fetchConfig: async () => {
              const lastWrite = writes.at(-1);
              if (lastWrite?.[0]) {
                published = lastWrite[0];
                configRevision++;
                effects.push('publish');
              }
            },
          }),
        },
        setRelaySaving: (value) => { saving = value; },
        setRelayConfig: (value) => { published = value; effects.push('publish'); },
        refreshServingState: async () => { effects.push('refresh'); if (rejectRefresh) throw new Error('fake refresh failed'); },
        notify: Object.fromEntries(['success', 'error', 'info'].map((kind) => [kind, (message) => {
          notices.push({ kind, message }); effects.push(kind);
        }])),
        console: { warn: () => effects.push('refresh-warning') },
      });
      for (const [name, value] of [
        ['handleSelectStrategy', 'ROUND_ROBIN'],
        ['handleToggleModelDispatch', false],
        ['handleToggleRelayEnabled', false],
        ['handleUpdateCandidateMinPercent', 15],
      ]) {
        const before = writes.length;
        const handlers = renderScreenHandlers();
        const pending = handlers[name](value);
        check('relay quick pending locks ' + name, [saving, relaySavePending.current], [true, true]);
        check('relay quick pending does not publish ' + name, published === initial, true);
        check('relay quick pending has no success/refresh ' + name, effects, []);
        check('relay quick concurrent save rejected ' + name, await handlers.handleToggleRelayEnabled(false), false);
        check('relay quick concurrent save sends no extra RPC ' + name, writes.length, before + 1);
        rejectRPC(name === 'handleToggleRelayEnabled' ? 'fake permission denied' : relayError);
        check('relay quick rejection handled ' + name, await pending, false);
        check('relay quick failure does not publish ' + name, published === initial, true);
        check('relay quick failure only reports error ' + name, effects, ['error']);
        check('relay quick error is readable ' + name, notices.at(-1).message.includes('fake '), true);
        check('relay quick failure unlocks ' + name, [saving, relaySavePending.current], [false, false]);
        effects.length = 0;
      }

      // 小型 hooks/element harness：渲染真实组件，不创建 DOM、不启动应用。
      const slots = [];
      let cursor = 0;
      const useState = (initialValue) => {
        const index = cursor++;
        if (!(index in slots)) slots[index] = typeof initialValue === 'function' ? initialValue() : initialValue;
        return [slots[index], (value) => { slots[index] = typeof value === 'function' ? value(slots[index]) : value; }];
      };
      const useRef = (value) => useState(() => ({ current: value }))[0];
      const useReducer = (reducer, initArg, init) => {
        const [state, setState] = useState(() => (init ? init(initArg) : initArg));
        return [state, (action) => setState((prev) => reducer(prev, action))];
      };
      const React = {
        useEffect: () => {},
        createElement: (type, props, ...children) => {
          const flatChildren = children.flat(Infinity);
          if (typeof type === 'function' && !['FilterChip', 'RankBadge', 'QuotaPill', 'EmptyCandidate'].includes(type.name)) {
            return type({ ...props, children: flatChildren });
          }
          return { type, props: { ...props, children: flatChildren } };
        },
      };
      const Dialog = loadRelayDialog({ ...React, useState, useReducer, useRef, useMemo: (factory) => factory() }, () => ({ t }));
      let closes = 0;
      const props = { open: true, config: { ...initial, rate_limit_cooldown_seconds: undefined }, configRevision,
        onRefreshConfig: async () => ({ config: published, revision: configRevision }),
        previewGroup: 'gemini', onPreviewGroupChange: () => {},
        accounts: [], quotas: {}, topRelayAccounts: [], isPrivacyMode: false, isDark: false,
        onClose: () => { closes++; effects.push('close'); }, onSave: renderScreenHandlers().saveRelayConfig };
      const renderDialog = () => { cursor = 0; return Dialog(props); };
      const findElement = (root, predicate) => {
        if (!root || typeof root !== 'object') return undefined;
        if (predicate(root)) return root;
        return root.props?.children?.map((child) => findElement(child, predicate)).find(Boolean);
      };
      const saveButton = (root) => findElement(root.props.actions, (node) => node.type === 'StudioButton' && 'loading' in node.props);
      const cancelButton = (root) => findElement(root.props.actions, (node) => node.type === 'StudioButton' && node.props.variant === 'outlined');
      const alert = (root) => findElement(root.props.actions, (node) => node.props?.role === 'alert');
      let tree = renderDialog();
      check('relay default cooldown shared with backend', relayTypes.DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS, 60);
      const threshold = findElement(tree, (node) => (node.type === 'StudioSelect' || node.type === 'select') && node.props.value === 5);
      if (threshold.type === 'StudioSelect') {
        threshold.props.onChange(15);
      } else {
        threshold.props.onChange({ target: { value: '15' } });
      }
      tree = renderDialog();
      const pendingDialog = saveButton(tree).props.onClick();
      tree.props.onDismiss(); // 同一 tick，ref 必须已阻止关闭和重复提交。
      cancelButton(tree).props.onClick();
      const beforeDuplicate = writes.length;
      await saveButton(tree).props.onClick();
      check('relay dialog duplicate submit sends no extra RPC', writes.length, beforeDuplicate);
      check('relay dialog immediate dismiss is blocked', closes, 0);
      tree = renderDialog();
      check('relay dialog edits disabled during save', findElement(tree, (node) => node.type === 'fieldset').props.disabled, true);
      check('relay dialog cancel/backdrop blocked during save',
        [cancelButton(tree).props.disabled, tree.props.disableBackdropClose, saveButton(tree).props.loading], [true, true, true]);
      check('relay dialog pending does not publish or close', effects, []);
      rejectRPC(relayError);
      await pendingDialog;
      tree = renderDialog();
      check('relay dialog failure preserves page config', published === initial, true);
      check('relay dialog failure stays open', closes, 0);
      check('relay dialog failure has no success/refresh effects', effects, []);
      check('relay dialog failure displays readable inline error', alert(tree)?.props.children.join('').includes(relayError.message), true);
      check('relay dialog failure preserves draft threshold', !!findElement(tree, (node) => (node.type === 'StudioSelect' || node.type === 'select') && node.props.value === 15), true);
      check('relay dialog failure re-enables editing', findElement(tree, (node) => node.type === 'fieldset').props.disabled, false);

      rejectRefresh = true;
      const retry = saveButton(tree).props.onClick();
      tree = renderDialog();
      check('relay dialog retry clears old error', alert(tree), undefined);
      completeRPC();
      await retry;
      check('relay dialog success publishes edited draft and default cooldown',
        [published.candidate_min_percent, published.rate_limit_cooldown_seconds, published.excluded_account_ids], [15, 60, ['keep']]);
      check('relay dialog committed save closes despite refresh failure', closes, 1);
      check('relay dialog refresh failure is not save failure', alert(renderDialog()), undefined);
      check('relay dialog success effects occur after commit', effects, ['publish', 'success', 'refresh', 'refresh-warning', 'close']);
      check('relay dialog success unlocks caller', [saving, relaySavePending.current], [false, false]);
      effects.length = 0;
      props.onSave = async () => false;
      await saveButton(renderDialog()).props.onClick();
      check('relay dialog honors handled false without closing or success', [closes, effects], [1, []]);
      renderDialog().props.onDismiss();
      check('relay dialog can dismiss once saving finishes', closes, 2);
      for (const [name, value, field] of [
        ['handleSelectStrategy', 'ROUND_ROBIN', 'strategy'], ['handleToggleRelayEnabled', false, 'enabled'],
        ['handleUpdateCandidateMinPercent', 20, 'candidate_min_percent'],
      ]) {
        const pending = renderScreenHandlers()[name](value);
        completeRPC();
        check('relay quick success survives refresh failure ' + name, await pending, true);
        check('relay quick success publishes only committed value ' + name, published[field], value);
      }

      check('relay pool disable reason: 0/1 accounts', [
        relayLogic.resolveRelayPoolDisableReason([], {}, new Set(), new Set()),
        relayLogic.resolveRelayPoolDisableReason([{ id: 'a', has_usable_credential: true }], {}, new Set(), new Set()),
      ], ['no_accounts', 'single_account']);
      check('relay pool disable reason: empty pool & host-only pool', [
        relayLogic.resolveRelayPoolDisableReason(
          [{ id: 'a', has_usable_credential: true }, { id: 'b', has_usable_credential: true }],
          {},
          new Set(['a', 'b']),
          new Set(['a'])
        ),
        relayLogic.resolveRelayPoolDisableReason(
          [{ id: 'a', has_usable_credential: true }, { id: 'b', has_usable_credential: true }],
          {},
          new Set(['b']),
          new Set(['a'])
        ),
      ], ['empty_pool', 'host_only_pool']);
      check('relay pool disable reason: backup-only and multi-member remain enabled', [
        relayLogic.resolveRelayPoolDisableReason(
          [{ id: 'a', has_usable_credential: true }, { id: 'b', has_usable_credential: true }],
          {},
          new Set(['a']),
          new Set(['a'])
        ),
        relayLogic.resolveRelayPoolDisableReason(
          [{ id: 'a', has_usable_credential: true }, { id: 'b', has_usable_credential: true }],
          {},
          new Set(),
          new Set(['a'])
        ),
      ], [null, null]);

      // 无运行态宿主邮箱时，页面与弹窗均不得回退过期的 is_active 主账号误锁单号代跑。
      {
        const stalePrimaryAccounts = [
          { id: 'acc-a', is_active: false, has_usable_credential: true, status: 'ACTIVE', profile: { email: 'host-a@example.invalid' } },
          { id: 'acc-b', is_active: true, has_usable_credential: true, status: 'ACTIVE', profile: { email: 'backup-b@example.invalid' } },
        ];
        const { useRelayMembership } = compileDeclarations(screenSources, ['useRelayMembership'], {
          useMemo: (fn) => fn(),
          relayCandidateSelectionState: relayLogic.relayCandidateSelectionState,
          resolveRelayPoolDisableReason: relayLogic.resolveRelayPoolDisableReason,
        });
        const { useRelayHosts } = compileDeclarations(
          sourceFile('src/screens/Accounts/dialogs/relayConfig/useRelayCandidates.ts'),
          ['useRelayHosts'],
          { useMemo: (fn) => fn() }
        );
        const offlineMembership = useRelayMembership(
          { accounts: stalePrimaryAccounts, quotas: {}, resolvedHostEmails: { ide: '', app: '', cli: '', vscode: '', app_cli: '' } },
          { relayConfig: { excluded_account_ids: ['acc-a'] }, excludedAccountSet: new Set(['acc-a']) }
        );
        const confirmedHostMembership = useRelayMembership(
          { accounts: stalePrimaryAccounts, quotas: {}, resolvedHostEmails: { app: 'backup-b@example.invalid' } },
          { relayConfig: { excluded_account_ids: ['acc-a'] }, excludedAccountSet: new Set(['acc-a']) }
        );
        const offlineDialogHosts = useRelayHosts({ accounts: stalePrimaryAccounts, activeHostEmails: ['', ''] });
        const confirmedDialogHosts = useRelayHosts({ accounts: stalePrimaryAccounts, activeHostEmails: ['backup-b@example.invalid'] });
        check('relay membership ignores stale is_active when no running host email is confirmed', [
          offlineMembership.relayDisableReason,
          confirmedHostMembership.relayDisableReason,
          offlineDialogHosts.relayDisableHostIDs.size,
          [...confirmedDialogHosts.relayDisableHostIDs],
        ], [null, 'host_only_pool', 0, ['acc-b']]);
      }
    }

    // 执行真实 hook 测试回调和 IPC 包装；所有 RPC 都由内存 runtime 控制。
    const connectionTestsSource = ts.createSourceFile('useModelConnectionTests.ts',
      readFileSync(join(FRONTEND, 'src/screens/Models/useModelConnectionTests.ts'), 'utf8'),
      ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const statusMapper = connectionTestsSource.statements.find((node) =>
      ts.isFunctionDeclaration(node) && node.name?.text === 'toModelTestStatus');
    if (!statusMapper) throw new Error('useModelConnectionTests.toModelTestStatus not found');
    const makeModelTestHandler = (name, context) => {
      let initializer;
      const findHandler = (node) => {
        if (ts.isVariableDeclaration(node) && node.name.getText(connectionTestsSource) === name) {
          initializer = node.initializer.getText(connectionTestsSource);
        }
        ts.forEachChild(node, findHandler);
      };
      findHandler(connectionTestsSource);
      if (!initializer) throw new Error('useModelConnectionTests.' + name + ' not found');
      const code = ts.transpileModule(`${statusMapper.getText(connectionTestsSource)}\nconst ${name} = ${initializer};`, {
        compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2020 },
      }).outputText;
      return new Function(...Object.keys(context), code + `\nreturn ${name};`)(...Object.values(context));
    };
    const runModelTest = async (batch, result, reject = false, pendingBindingIds = []) => {
      const notices = [];
      let statuses = { unrelated: { status: 'SUCCESS', latencyMs: 42 } };
      let testingIds = new Set(['other']);
      let failureDetail = null;
      const rpcCalls = [];
      let now = 0;
      globalThis.mygo = {
        call: async (method, request) => {
          const expected = batch ? 'StudioService.TestProviderModels' : 'StudioService.TestModelConnection';
          if (method !== expected) throw new Error('Unexpected fake RPC: ' + method);
          rpcCalls.push([method, request]);
          if (batch) check('batch marks requested bindings pending',
            pendingBindingIds.map((id) => statuses[id]?.status), pendingBindingIds.map(() => 'PENDING'));
          if (reject) throw probeError;
          return result;
        },
      };
      const handler = makeModelTestHandler(batch ? 'handleTestProvider' : 'handleTestSingleModel', {
        useCallback: (callback) => callback,
        performance: { now: () => { now += 1234; return now; } },
        StudioApi,
        notify: Object.fromEntries(['info', 'success', 'warning', 'error'].map((kind) =>
          [kind, (message) => notices.push({ kind, message })])),
        setModelTestStatuses: (update) => { statuses = update(statuses); },
        setProviderTestingIds: (update) => { testingIds = update(testingIds); },
        setFailureDetail: (detail) => { failureDetail = detail; },
      });
      await handler(batch ? 'p' : target, pendingBindingIds);
      check('model test uses only expected fake RPC', rpcCalls.length, 1);
      check('model test preserves unrelated status', statuses.unrelated, { status: 'SUCCESS', latencyMs: 42 });
      if (batch) check('batch clears only its own busy state', [...testingIds], ['other']);
      if (!batch && failureDetail) {
        await failureDetail.onRetry();
        check('single failure detail retries the same binding', rpcCalls[1],
          ['StudioService.TestModelConnection', { binding_id: target.binding_id, model_id: target.provider_model_id }]);
        check('single failure detail retries exactly once', rpcCalls.length, 2);
      }
      return { statuses, notices, failureDetail };
    };
    for (const [name, result, want] of [
      ['explicit success', { status: 'success', latency_ms: 12 }, 'SUCCESS'],
      ['zero latency falls back', { status: 'success', latency_ms: 0, error: 'ignored on success' }, 'SUCCESS'],
      ['explicit error', { status: 'error', error: 'fake HTTP 503', status_code: 503 }, 'ERROR'],
      ['null', null, 'ERROR'],
      ['undefined', undefined, 'ERROR'],
      ['missing status', {}, 'ERROR'],
      ['unknown status', { status: 'pending' }, 'ERROR'],
    ]) {
      const tested = await runModelTest(false, result);
      check('single test requires explicit success: ' + name, tested.statuses.a?.status, want);
      check('single success notice matches result: ' + name,
        tested.notices.some((notice) => notice.kind === 'success'), want === 'SUCCESS');
      check('single latency fallback: ' + name, tested.statuses.a?.latencyMs, result?.latency_ms || 1234);
      check('single error fallback: ' + name, tested.statuses.a?.error,
        want === 'SUCCESS' ? undefined : result?.error || '测试未返回明确成功结果');
      if (want === 'ERROR') check('single failure detail provided: ' + name, tested.failureDetail !== null, true);
    }
    const rejectedSingle = await runModelTest(false, undefined, true);
    check('single RPC rejection publishes error', rejectedSingle.statuses.a?.status, 'ERROR');
    check('single RPC rejection retains error message', rejectedSingle.statuses.a?.error, probeError.message);
    check('single RPC rejection has no success notice', rejectedSingle.notices.some((notice) => notice.kind === 'success'), false);
    for (const result of [[], null, undefined]) {
      const emptyBatch = await runModelTest(true, result, false, ['a', 'unrelated']);
      check('empty batch never reports success', emptyBatch.notices.some((notice) => notice.kind === 'success'), false);
      check('empty batch explains no testable models', emptyBatch.notices.some((notice) => notice.message.includes('无可测试模型')), true);
      check('empty batch creates no model statuses', Object.keys(emptyBatch.statuses), ['unrelated']);
    }
    const rejectedBatch = await runModelTest(true, undefined, true, ['a', 'unrelated']);
    check('batch rejection recovers pending entries', Object.keys(rejectedBatch.statuses), ['unrelated']);
    check('batch RPC rejection reports failure', rejectedBatch.notices.some((notice) => notice.kind === 'error' && notice.message.includes(probeError.message)), true);
    check('batch RPC rejection has no success notice', rejectedBatch.notices.some((notice) => notice.kind === 'success'), false);
    const batchResults = [
      { binding_id: 'a', status: 'success', latency_ms: 12 },
      { binding_id: 'b', status: 'error', error: 'fake HTTP 503' },
      { binding_id: 'd', status: 'unknown' },
    ];
    const mixedBatch = await runModelTest(true, batchResults, false, ['a', 'b', 'd', 'unrelated', 'missing']);
    check('partial batch removes unreturned pending entries', Object.keys(mixedBatch.statuses), ['unrelated', 'a', 'b', 'd']);
    check('batch classifies only explicit success',
      ['a', 'b', 'd'].map((id) => mixedBatch.statuses[id]?.status), ['SUCCESS', 'ERROR', 'ERROR']);
    check('batch reports actual success and failure counts',
      mixedBatch.notices.some((notice) => notice.kind === 'warning' && notice.message.includes('1 款成功，2 款异常')), true);
    const successfulBatch = await runModelTest(true,
      [{ binding_id: 'a', status: 'success', latency_ms: 0, error: 'raw upstream field' }]);
    check('batch preserves raw latency and error without single-test fallbacks', successfulBatch.statuses.a,
      { bindingId: 'a', status: 'SUCCESS', latencyMs: 0, error: 'raw upstream field' });
    check('non-empty successful batch still reports pass',
      successfulBatch.notices.some((notice) => notice.kind === 'success' && notice.message.includes('全部 1 款')), true);

    // 失败批量重试：同时发出请求，逐项更新进度，拒绝也结算并保留其他服务商状态。
    {
      let statuses = { unrelated: { status: 'SUCCESS', latencyMs: 42 } };
      let testingIds = new Set(['other']);
      let progress = { other: { done: 1, total: 3 } };
      const progressHistory = [];
      const requests = new Map();
      const notices = [];
      let now = 0;
      globalThis.mygo = {
        call: (method, request) => {
          if (method !== 'StudioService.TestModelConnection') throw new Error('Unexpected retry RPC: ' + method);
          return new Promise((resolve, reject) => requests.set(request.binding_id, { resolve, reject }));
        },
      };
      const retry = makeModelTestHandler('handleRetryFailedModels', {
        useCallback: (callback) => callback,
        performance: { now: () => now },
        StudioApi,
        notify: Object.fromEntries(['success', 'warning'].map((kind) =>
          [kind, (message) => notices.push({ kind, message })])),
        setModelTestStatuses: (update) => { statuses = update(statuses); },
        setProviderTestingIds: (update) => { testingIds = update(testingIds); },
        setProviderRetryProgress: (update) => {
          progress = update(progress);
          if (progress.p) progressHistory.push(progress.p.done);
        },
      });
      await retry('p', []);
      check('empty retry has no requests or progress changes', [requests.size, progressHistory], [0, []]);
      const pending = retry('p', [target, sibling]);
      await new Promise(setImmediate);
      check('retry starts every model concurrently', [...requests.keys()], ['a', 'b']);
      check('retry marks every model pending', [statuses.a?.status, statuses.b?.status], ['PENDING', 'PENDING']);
      check('retry initializes progress and its own busy state', [progress.p, [...testingIds]], [{ done: 0, total: 2 }, ['other', 'p']]);
      now = 1234;
      requests.get('a').resolve({ status: 'success', latency_ms: 0, error: 'ignored on success' });
      await new Promise(setImmediate);
      check('retry advances while another model remains pending', [progress.p, statuses.a, statuses.b?.status],
        [{ done: 1, total: 2 }, { bindingId: 'a', status: 'SUCCESS', latencyMs: 1234 }, 'PENDING']);
      now = 1500;
      requests.get('b').reject(probeError);
      await pending;
      check('retry rejection publishes elapsed time and original error', statuses.b,
        { bindingId: 'b', status: 'ERROR', latencyMs: 1500, error: probeError.message });
      check('retry counts each settled model exactly once', progressHistory, [0, 1, 2]);
      check('retry clears only its own busy state and progress', [[...testingIds], progress], [['other'], { other: { done: 1, total: 3 } }]);
      check('retry preserves unrelated status', statuses.unrelated, { status: 'SUCCESS', latencyMs: 42 });
      check('retry reports recovered and failed counts', notices,
        [{ kind: 'warning', message: '重试完成：1 款恢复，1 款仍异常' }]);
    }

    delete globalThis.mygo;
    check('IPC save keeps no-native no-op', await StudioApi.saveConfig({}), undefined);
    let failNativeSave = true;
    let configReads = 0;
    let backendConfig = {
      theme_mode: 'light', theme_palette: 'red', language: 'zh-CN', reduce_motion: false,
      providers: [{ id: 'existing' }],
    };
    globalThis.mygo = {
      call: async (method, cfg) => {
        if (method === 'StudioService.GetConfig') { configReads++; return backendConfig; }
        if (method === 'StudioService.SaveConfig') {
          if (failNativeSave) throw saveError;
          backendConfig = cfg;
          return;
        }
        throw new Error('Unexpected native call: ' + method);
      },
    };
    const expectSaveRejection = async (name, action) => {
      let caught;
      try { await action(); } catch (error) { caught = error; }
      check(name, caught === saveError, true);
    };
    await expectSaveRejection('IPC save preserves original native rejection', () => StudioApi.saveConfig(backendConfig));
    const memoryStorage = new Map();
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: (key) => memoryStorage.get(key) ?? null,
        setItem: (key, value) => memoryStorage.set(key, value),
        removeItem: (key) => memoryStorage.delete(key),
      },
    });
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: { localStorage: globalThis.localStorage },
    });
    const { useThemeStore } = await loadModule('src/stores/useThemeStore.ts');
    const { useConfigStore } = await loadModule('src/stores/useConfigStore.ts');
    const { useNotificationStore, notify } = await loadModule('src/stores/useNotificationStore.ts');
    const { runConfigSave: runStoreConfigSave, configSaveErrorMessage: formatConfigSaveError } =
      await loadModule('src/utils/configSave.ts');
    useConfigStore.setState({ config: backendConfig });
    useThemeStore.getState().syncFromConfig(backendConfig);
    for (const [field, key, value, previous] of [
      ['theme_mode', 'themeMode', 'dark', 'light'],
      ['theme_palette', 'palette', 'blue', 'red'],
      ['language', 'language', 'en-US', 'zh-CN'],
    ]) {
      useNotificationStore.getState().reset();
      const pending = runStoreConfigSave(
        () => useConfigStore.getState().patchAndSave({ [field]: value }),
        () => {},
        (error) => notify.error(formatConfigSaveError(error)),
      );
      check('theme pending does not publish ' + key, useThemeStore.getState()[key], previous);
      await pending;
      check('theme save rejection preserves ' + key, useThemeStore.getState()[key], previous);
      check('theme save rejection preserves local storage ' + key,
        JSON.parse(memoryStorage.get('antigravity_studio_theme')).state[key], previous);
      check('theme save rejection reports error ' + key, useNotificationStore.getState().notice?.kind, 'ERROR');
    }
    const readsBeforeFailedSaves = configReads;
    for (const [name, action] of [
      ['config.saveConfig', () => useConfigStore.getState().saveConfig({ ...backendConfig, theme_mode: 'dark' })],
      ['config.patchAndSave', () => useConfigStore.getState().patchAndSave({ theme_mode: 'dark' })],
      ['config.saveProvider', () => useConfigStore.getState().saveProvider({ id: 'new' })],
      ['config.deleteProvider', () => useConfigStore.getState().deleteProvider('existing')],
    ]) {
      await expectSaveRejection(name + ' propagates rejection', action);
      check(name + ' does not publish failed config',
        useConfigStore.getState().config === backendConfig, true);
    }
    check('store rejection skips success refresh', configReads, readsBeforeFailedSaves);
    failNativeSave = false;
    for (const [field, key, value] of [
      ['theme_mode', 'themeMode', 'dark'],
      ['theme_palette', 'palette', 'blue'],
      ['language', 'language', 'en-US'],
    ]) {
      useNotificationStore.getState().reset();
      await runStoreConfigSave(
        () => useConfigStore.getState().patchAndSave({ [field]: value }),
        () => {},
        (error) => notify.error(formatConfigSaveError(error)),
      );
      check('theme successful save publishes ' + key, useThemeStore.getState()[key], value);
      check('theme successful save persists ' + key, backendConfig[field], value);
      check('theme successful save updates local storage ' + key,
        JSON.parse(memoryStorage.get('antigravity_studio_theme')).state[key], value);
      check('theme successful save has no error ' + key, useNotificationStore.getState().notice, null);
    }
    const savedConfig = { ...backendConfig, theme_mode: 'system' };
    const readsBeforeSuccess = configReads;
    await useConfigStore.getState().saveConfig(savedConfig);
    check('config store refreshes after success', configReads, readsBeforeSuccess + 1);
    check('config store adopts saved config', useConfigStore.getState().config === savedConfig, true);
    await new Promise(setImmediate);
    check('save paths leave no unhandled rejections', unhandledSaves, []);

    // ---------- Quota refresh failures preserve cached data and follow snapshot versions ----------
    {
      const { useAccountStore } = await loadModule('src/stores/useAccountStore.ts');
      const previousAccountState = useAccountStore.getState();
      const cached = { ...weeklyQuota('a', now + 86400), fetchedAt: 0 };
      let cache = { a: cached, b: { ...cached, accountId: 'b' } };
      const reply = (id, success, fetchedAt = 0) => ({ accountId: id, success, fetchedAt, isForbidden: false });
      let singleReply = reply('a', false);
      let batchReply = { a: reply('a', false), b: reply('b', false) };
      const transportError = new Error('isolated quota transport failure');
      let rejectSingle = false;
      let rejectBatch = false;
      let singleCalls = 0;
      let batchCalls = 0;
      let deferRead = false;
      let finishRead;
      globalThis.mygo = {
        call: async (method, id) => {
          if (method === 'StudioService.GetAccounts') return [account('a', 'a@test'), account('b', 'b@test')];
          if (method === 'StudioService.GetQuotas') return deferRead
            ? new Promise((resolve) => { finishRead = resolve; }) : structuredClone(cache);
          if (method === 'StudioService.RefreshAccountQuota') {
            singleCalls++;
            if (rejectSingle) throw transportError;
            return { ...singleReply, accountId: id };
          }
          if (method === 'StudioService.RefreshQuotas') {
            batchCalls++;
            if (rejectBatch) throw transportError;
            return batchReply;
          }
          throw new Error('Unexpected quota test call: ' + method);
        },
      };
      try {
        useAccountStore.setState({ accounts: [account('a', 'a@test'), account('b', 'b@test')], quotas: cache, quotaRefreshFailures: {} });
        const state = () => useAccountStore.getState();
        const failedSingle = state().refreshAccountQuota('a');
        check('quota refresh keeps same-account dedup', state().refreshAccountQuota('a') === failedSingle, true);
        await failedSingle;
        check('failed quota result preserves cached snapshot', state().quotas.a === cached, true);
        check('failed quota result records zero fetchedAt version', state().quotaRefreshFailures, { a: 0 });
        await state().fetchQuotas();
        check('cached quota read does not clear refresh failure', state().quotaRefreshFailures, { a: 0 });
        rejectSingle = true;
        let rejection;
        try { await state().refreshAccountQuota('a'); } catch (error) { rejection = error; }
        check('rejected quota request preserves rejection and marks failure', [rejection === transportError, state().quotaRefreshFailures.a, singleCalls], [true, 0, 2]);
        check('rejected quota request preserves cached balance', state().quotas.a.groups, cached.groups);
        rejectSingle = false;
        cache = { ...cache, a: { ...cached, fetchedAt: 10 } };
        await state().fetchQuotas();
        check('newer healthy merged quota clears refresh failure', state().quotaRefreshFailures, {});
        await state().refreshAccountQuota('a');
        state().applyQuotaSnapshot('a', { ...cache.a, fetchedAt: 11, isForbidden: true });
        check('newer forbidden snapshot does not clear refresh failure', state().quotaRefreshFailures, { a: 10 });
        state().applyQuotaSnapshot('a', { ...cache.a, fetchedAt: 20 });
        check('newer healthy pushed snapshot clears refresh failure', state().quotaRefreshFailures, {});
        cache = { ...cache, a: state().quotas.a };
        await state().refreshAccountQuota('a');
        await state().fetchQuotas();
        check('same-ms cached snapshot alone cannot clear failure', state().quotaRefreshFailures, { a: 20 });
        singleReply = reply('a', true, 20);
        await state().refreshAccountQuota('a');
        check('explicit matching same-ms refresh success clears failure', state().quotaRefreshFailures, {});
        singleReply = reply('a', false);
        await state().refreshAccountQuota('a');
        deferRead = true;
        const lateRead = state().fetchQuotas();
        await new Promise(setImmediate);
        state().applyQuotaSnapshot('a', { ...cache.a, fetchedAt: 30 });
        finishRead(structuredClone(cache));
        await lateRead;
        deferRead = false;
        check('late cached quota read preserves newer pushed snapshot and recovery', [state().quotas.a.fetchedAt, state().quotaRefreshFailures], [30, {}]);
        cache = { a: state().quotas.a, b: state().quotas.b };
        const failedBatch = state().refreshQuotas();
        check('quota refresh keeps batch dedup', state().refreshQuotas() === failedBatch, true);
        await failedBatch;
        check('batch failure marks every cached version without single IPCs', [state().quotaRefreshFailures, batchCalls, singleCalls], [{ a: 30, b: 0 }, 1, 6]);
        check('batch failure preserves cached quota versions', Object.values(state().quotas).map((value) => value.fetchedAt), [30, 0]);
        rejectBatch = true;
        rejection = undefined;
        try { await state().refreshQuotas(); } catch (error) { rejection = error; }
        check('batch transport rejection also marks every member and preserves rejection', [rejection === transportError, state().quotaRefreshFailures], [true, { a: 30, b: 0 }]);
        rejectBatch = false;
        cache = { a: { ...cache.a, fetchedAt: 31 }, b: { ...cache.b, fetchedAt: 1 } };
        batchReply = { a: reply('a', true, 31), b: reply('b', true, 1) };
        await state().refreshQuotas();
        check('newer successful batch snapshots clear failure metadata', state().quotaRefreshFailures, {});
        const overlapSingles = singleCalls, overlapBatches = batchCalls;
        const singleFirst = state().refreshAccountQuota('a');
        const batch = state().refreshQuotas();
        const singleDuringBatch = state().refreshAccountQuota('b');
        const [first, second, results] = await Promise.all([singleFirst, singleDuringBatch, batch]);
        check('overlap keeps batch results and uses one batch plus only explicit single RPCs',
          [first.success, second.success, results, batchCalls - overlapBatches, singleCalls - overlapSingles],
          [false, false, batchReply, 1, 2]);
      } finally {
        useAccountStore.setState(previousAccountState);
      }
    }

    // ---------- 会话刷新：跨挂载缓存、共享在途请求、完成后计时 ----------
    {
      const { useSessionStore } = await loadModule('src/stores/useSessionStore.ts');
      const { getSessionRefreshDelay } = await loadModule('src/screens/Sessions/autoRefresh.ts');
      const previousState = useSessionStore.getState();
      const originalGetSessions = StudioApi.getSessionsWithStatus;
      const originalNow = Date.now;
      const originalConsoleError = console.error;
      let now = 1000;
      let calls = 0;
      let finish;
      let rejectRead;
      try {
        Date.now = () => now;
        StudioApi.getSessionsWithStatus = () => {
          calls++;
          return new Promise((resolve, reject) => {
            finish = (items, incomplete = false) => resolve({ items, source_detection_incomplete: incomplete });
            rejectRead = reject;
          });
        };
        const state = () => useSessionStore.getState();
        const pending = state().fetchSessions();
        check('session concurrent callers share pending promise', state().fetchSessions() === pending, true);
        await Promise.resolve();
        check('session only one request while pending', [calls, state().loading, state().lastFinishedAt], [1, true, null]);
        now = 5000;
        const cachedSessions = [{ id: 'cached-session', title: 'Cached' }];
        finish(cachedSessions, true);
        await pending;
        check('session completion publishes cache, detection status and timestamp',
          [state().sessions === cachedSessions, state().sourceDetectionIncomplete, state().loading, state().lastFinishedAt], [true, true, false, 5000]);
        check('session remount waits only remaining interval', getSessionRefreshDelay(state().lastFinishedAt, 60, 15000), 50000);

        // 手动刷新不受自动刷新关闭/未到期限制，完成后重置下一轮截止时间。
        const manual = state().fetchSessions();
        await Promise.resolve();
        now = 20000;
        finish(cachedSessions);
        await manual;
        check('session manual refresh makes another request', calls, 2);
        check('complete refresh clears detection warning', state().sourceDetectionIncomplete, false);
        check('session manual completion restarts interval', getSessionRefreshDelay(state().lastFinishedAt, 60, now), 60000);

        // mutation 完成时旧读取尚未结束：等待旧结果，再合并补读，不依赖自动刷新。
        const staleRead = state().fetchSessions();
        await Promise.resolve();
        const afterMutation = state().fetchSessionsAfterMutation();
        let mutationRefreshFinished = false;
        void afterMutation.then(() => { mutationRefreshFinished = true; });
        check('concurrent mutation refreshes share queued read', state().fetchSessionsAfterMutation() === afterMutation, true);
        check('ordinary refresh still joins old in-flight read', state().fetchSessions() === staleRead, true);
        check('mutation refresh does not start parallel read', calls, 3);
        finish(cachedSessions);
        await staleRead;
        await new Promise(setImmediate);
        check('mutation refresh starts one read after old completion', [calls, mutationRefreshFinished, state().loading], [4, false, true]);

        // 补读开始后又完成一次 mutation，不能复用已开始的补读，必须再读取一次。
        const followUpRead = state().fetchSessions();
        const laterMutation = state().fetchSessionsAfterMutation();
        check('mutation during follow-up queues a distinct refresh', laterMutation !== afterMutation, true);
        check('concurrent later mutations share next read', state().fetchSessionsAfterMutation() === laterMutation, true);
        const renamedSessions = [{ ...cachedSessions[0], title: 'Renamed' }];
        finish(renamedSessions);
        await followUpRead;
        await afterMutation;
        await new Promise(setImmediate);
        check('first mutation caller waits for fresh data', [mutationRefreshFinished, state().sessions === renamedSessions], [true, true]);
        check('later mutation starts exactly one more read', [calls, state().loading], [5, true]);
        const latestSessions = [];
        now = 30000;
        finish(latestSessions, true);
        await laterMutation;
        check('empty mutation result preserves incomplete status even with polling off',
          [state().sessions === latestSessions, state().sourceDetectionIncomplete, state().loading, getSessionRefreshDelay(state().lastFinishedAt, 0, now)], [true, true, false, null]);

        const idleMutation = state().fetchSessionsAfterMutation();
        await Promise.resolve();
        check('mutation without in-flight read starts immediately', calls, 6);
        finish(latestSessions, true);
        await idleMutation;

        const failingOldRead = state().fetchSessions();
        await Promise.resolve();
        const afterFailedRead = state().fetchSessionsAfterMutation();
        console.error = () => {};
        rejectRead(new Error('isolated old session read failure'));
        await failingOldRead;
        await new Promise(setImmediate);
        check('failed old read does not block mutation follow-up', [calls, state().loading], [8, true]);
        finish(latestSessions, true);
        await afterFailedRead;

        StudioApi.getSessionsWithStatus = async () => { throw new Error('isolated session failure'); };
        now = 90000;
        await state().fetchSessions();
        check('session failure retains cache and detection status', [state().sessions === latestSessions, state().sourceDetectionIncomplete, state().loading, state().sessionsError], [true, true, false, 'isolated session failure']);
        check('session failure waits full interval instead of tight retry', getSessionRefreshDelay(state().lastFinishedAt, 60, now), 60000);
        check('session failure with auto refresh off does not retry', getSessionRefreshDelay(state().lastFinishedAt, 0, now), null);
        StudioApi.getSessionsWithStatus = async () => ({ items: [], source_detection_incomplete: false });
        await state().fetchSessions();
        check('successful session read clears error and incomplete status', [state().sessionsError, state().sourceDetectionIncomplete], [null, false]);
      } finally {
        StudioApi.getSessionsWithStatus = originalGetSessions;
        Date.now = originalNow;
        console.error = originalConsoleError;
        useSessionStore.setState(previousState);
        useNotificationStore.getState().reset();
      }
    }

    let revisionedConfig = { config_revision: 4, theme_mode: 'light' };
    const conflictError = new Error('configuration changed; reload before saving');
    globalThis.mygo = {
      call: async (method, cfg) => {
        if (method === 'StudioService.GetConfig') return structuredClone(revisionedConfig);
        if (method === 'StudioService.SaveConfig') {
          if ((cfg.config_revision ?? 0) !== revisionedConfig.config_revision) throw conflictError;
          revisionedConfig = { ...structuredClone(cfg), config_revision: revisionedConfig.config_revision + 1 };
          return;
        }
        throw new Error('Unexpected revision test call: ' + method);
      },
    };
    const consecutiveDraft = await StudioApi.getConfig();
    const staleDraft = structuredClone(consecutiveDraft);
    consecutiveDraft.theme_mode = 'dark';
    await StudioApi.saveConfig(consecutiveDraft);
    check('full save advances the local draft to its own committed revision', consecutiveDraft.config_revision, 5);
    consecutiveDraft.theme_mode = 'system';
    await StudioApi.saveConfig(consecutiveDraft);
    check('consecutive full saves do not conflict with their own stale metadata', [consecutiveDraft.config_revision, revisionedConfig.config_revision, revisionedConfig.theme_mode], [6, 6, 'system']);
    let staleRejected = false;
    try { await StudioApi.saveConfig(staleDraft); } catch (error) { staleRejected = error === conflictError; }
    check('full save still rejects a genuinely stale caller', staleRejected, true);
    check('rejected full save does not advance draft metadata', staleDraft.config_revision, 4);
    check('rejected full save preserves the latest committed configuration', revisionedConfig, { config_revision: 6, theme_mode: 'system' });
  // ---------- 会话清理规则（空壳会话必须被带走） ----------
  const { matchesCleanupRule } = await loadModule('src/screens/Sessions/filterAndSorter.ts');
  const emptyRule = {
    isCustomActive: true,
    inactiveDaysEnabled: false,
    inactiveDays: 30,
    lowInteractionEnabled: false,
    maxInteractions: 3,
    abnormalEnabled: false,
    emptySessionsEnabled: true,
  };
  const mkCleanupSession = (overrides = {}) => ({
    id: 'session-1',
    title: '会话 session-1',
    preview: '',
    stepCount: 1,
    sizeBytes: 57344,
    updatedAtEpochMillis: Date.now(),
    workspacePath: '/tmp/proj',
    workspacePaths: ['/tmp/proj'],
    workspaceName: 'proj',
    sourceType: 'IDE',
    isSubagent: false,
    isAbnormal: false,
    isPinned: false,
    isEmpty: false,
    ...overrides,
  });
  const nowMs = Date.now();

  check('empty session matches empty rule', matchesCleanupRule(mkCleanupSession({ isEmpty: true }), emptyRule, nowMs), true);
  check('normal session skipped by empty rule', matchesCleanupRule(mkCleanupSession(), emptyRule, nowMs), false);
  check(
    'empty session skipped when condition off',
    matchesCleanupRule(mkCleanupSession({ isEmpty: true }), { ...emptyRule, emptySessionsEnabled: false }, nowMs),
    false
  );
  check(
    'inactive rule still matches low-interaction shell',
    matchesCleanupRule(
      mkCleanupSession({ isEmpty: true }),
      { ...emptyRule, emptySessionsEnabled: false, lowInteractionEnabled: true, maxInteractions: 5 },
      nowMs
    ),
    true
  );
  check(
    'inactive rule passes everything',
    matchesCleanupRule(mkCleanupSession(), { ...emptyRule, isCustomActive: false, emptySessionsEnabled: false }, nowMs),
    true
  );

  // 浅交互判定以模型调用次数为主，并具备高价值防误杀护栏、置顶保护与且/或模式切换
  const lowCallRule = {
    ...emptyRule,
    emptySessionsEnabled: false,
    lowInteractionEnabled: true,
    maxInteractions: 3,
  };
  check(
    'single-turn heavy model-call session is not flagged as low interaction',
    matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 60 }), lowCallRule, nowMs),
    false
  );
  check(
    'session with subagents is exempt from low-interaction cleanup',
    matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, subagentCount: 1 }), lowCallRule, nowMs),
    false
  );
  check(
    'high-token or high-context single-turn session is exempt from low-interaction cleanup',
    [
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, totalTokens: 60_000 }), lowCallRule, nowMs),
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, contextTokens: 35_000 }), lowCallRule, nowMs),
    ],
    [false, false]
  );
  check(
    'large-size session without call telemetry is exempt from low-interaction cleanup',
    matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 0, sizeBytes: 2 * 1024 * 1024 }), lowCallRule, nowMs),
    false
  );
  check(
    'partial call telemetry falls back to max(modelCallCount, stepCount)',
    matchesCleanupRule(mkCleanupSession({ stepCount: 6, modelCallCount: 1 }), lowCallRule, nowMs),
    false
  );
  check(
    'non-empty session with missing zero telemetry is skipped conservatively',
    matchesCleanupRule(mkCleanupSession({ stepCount: 0, modelCallCount: 0, isEmpty: false }), lowCallRule, nowMs),
    false
  );
  check(
    'genuine shallow test session matches low-interaction rule',
    matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, totalTokens: 3_000, sizeBytes: 40_000 }), lowCallRule, nowMs),
    true
  );
  check(
    'pinned and active-subagent sessions are excluded by default and included when protection is off',
    [
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 1, isPinned: true }), lowCallRule, nowMs),
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 1, activeSubagentCount: 1 }), lowCallRule, nowMs),
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 1, isPinned: true }), { ...lowCallRule, excludeProtected: false }, nowMs),
    ],
    [false, false, true]
  );
  const staleAndShallowRule = {
    ...lowCallRule,
    matchMode: 'all',
    inactiveDaysEnabled: true,
    inactiveDays: 30,
  };
  check(
    'AND matchMode requires both stale and shallow conditions',
    [
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, updatedAtEpochMillis: nowMs }), staleAndShallowRule, nowMs),
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 2, updatedAtEpochMillis: nowMs - 31 * 86_400_000 }), staleAndShallowRule, nowMs),
      matchesCleanupRule(mkCleanupSession({ stepCount: 1, modelCallCount: 40, updatedAtEpochMillis: nowMs - 31 * 86_400_000 }), staleAndShallowRule, nowMs),
    ],
    [false, true, false]
  );

  // ---------- 多宿主引用、旧载荷及刷新复用 ----------
  const { mapSessionItemToSummary, mapSessionItems } = await loadModule('src/screens/Sessions/sessionMapping.ts');
  const { computeSourceCounts, applyFilterAndSort, isSameSessionSummary } = await loadModule('src/screens/Sessions/filterAndSorter.ts');
  const { DEFAULT_SESSION_FILTER, isSessionSourceInferred } = await loadModule('src/screens/Sessions/types.ts');
  const payload = { id: 'multi', title: 'Multi', source_type: 'ide', updated_at_epoch_millis: 1 };
  const multi = mapSessionItemToSummary({ ...payload, source_hosts: ['vscode', 'ide', 'cli', 'ide'] });
  check('multi-host list is deduplicated and ordered', multi.sourceHosts, ['IDE', 'CLI', 'VSCODE']);
  check('new hosts take priority over legacy source', multi.sourceType, null);
  check('each referenced host counts once', [computeSourceCounts([multi]).ideCount, computeSourceCounts([multi]).cliCount, computeSourceCounts([multi]).vscodeCount], [1, 1, 1]);
  check('same session matches multiple host tabs', ['IDE', 'CLI', 'VSCODE', 'STANDALONE_APP'].map((host) => applyFilterAndSort([multi], host, DEFAULT_SESSION_FILTER).length), [1, 1, 1, 0]);
  const unknown = mapSessionItemToSummary({ ...payload, source_hosts: [] });
  check('empty new hosts do not fall back to legacy IDE', [unknown.sourceHosts, unknown.sourceUnknown], [[], true]);
  const unsupported = mapSessionItemToSummary({ ...payload, source_hosts: ['ide', 'cursor', '__proto__'] });
  check('unrecognized new hosts remain unknown', [unsupported.sourceHosts, unsupported.sourceUnknown], [['IDE'], true]);
  const inferred = mapSessionItemToSummary({ ...payload, source_hosts: ['cli'], source_inferred: true, source_detection_incomplete: true });
  check('inferred and incomplete flags preserved', [inferred.sourceInferred, inferred.sourceDetectionIncomplete], [true, true]);
  check('legacy boolean marks each host as inferred', isSessionSourceInferred(inferred, 'CLI'), true);
  const mixed = mapSessionItemToSummary({ ...payload, source_hosts: ['ide', 'vscode', 'standalone_app'], source_inferred_hosts: ['standalone_app'], source_inferred: true });
  check('per-host inference overrides the legacy boolean', mixed.sourceHosts.map((host) => [host, isSessionSourceInferred(mixed, host)]), [['STANDALONE_APP', true], ['IDE', false], ['VSCODE', false]]);
  check('inferred App is included in filtering and counts', [applyFilterAndSort([mixed], 'STANDALONE_APP', DEFAULT_SESSION_FILTER).length, computeSourceCounts([mixed]).appCount], [1, 1]);
  const separate = mapSessionItemToSummary({ ...payload, source_hosts: ['ide'], source_inferred_hosts: ['standalone_app', 'standalone_app'] });
  check('inferred-only hosts join the references once', [separate.sourceHosts, separate.sourceInferredHosts], [['STANDALONE_APP', 'IDE'], ['STANDALONE_APP']]);
  check('explicit empty per-host inference overrides legacy boolean', isSessionSourceInferred(mapSessionItemToSummary({ ...payload, source_hosts: ['ide'], source_inferred_hosts: [], source_inferred: true }), 'IDE'), false);
  check('unknown inferred host is not mislabeled', mapSessionItemToSummary({ ...payload, source_inferred_hosts: ['cursor'] }).sourceUnknown, true);
  check('legacy summaries without inferred host list use the boolean', isSessionSourceInferred(mkCleanupSession({ sourceInferred: true }), 'IDE'), true);
  check('flags without hosts do not fall back to legacy IDE', mapSessionItemToSummary({ ...payload, source_inferred: true }).sourceHosts, []);
  const legacy = mapSessionItemToSummary({ ...payload, source_type: 'extension', host_detail: 'VS Code Insiders' });
  check('legacy alias and label preserved', [legacy.sourceHosts, legacy.hostDetail], [['VSCODE'], 'VS Code Insiders']);
  check('unrecognized legacy source is unknown, not IDE', mapSessionItemToSummary({ ...payload, source_type: 'unknown' }).sourceHosts, []);
  check('prototype keys are not legacy sources', mapSessionItemToSummary({ ...payload, source_type: '__proto__' }).sourceHosts, []);
  const merged = mapSessionItems([{ ...payload, source_hosts: ['ide'] }, { ...payload, source_hosts: ['cli'], source_detection_incomplete: true }]);
  check('duplicate IDs share one row with all references', [merged.length, merged[0].sourceHosts, merged[0].sourceDetectionIncomplete], [1, ['IDE', 'CLI'], true]);
  const mixedDuplicates = mapSessionItems([
    { ...payload, source_hosts: ['standalone_app'], source_inferred: true },
    { ...payload, source_hosts: ['ide', 'standalone_app'], source_inferred_hosts: ['standalone_app'] },
    { ...payload, source_hosts: ['ide'], source_inferred: true },
  ]);
  check('duplicate rows preserve per-host certainty', [mixedDuplicates.length, mixedDuplicates[0].sourceInferredHosts], [1, ['STANDALONE_APP']]);
  const confirmedDuplicate = mapSessionItems([
    { ...payload, source_hosts: ['standalone_app'], source_inferred: true },
    { ...payload, source_hosts: ['standalone_app'], source_inferred_hosts: [] },
  ]);
  check('confirmed evidence wins over inferred duplicate', isSessionSourceInferred(confirmedDuplicate[0], 'STANDALONE_APP'), false);
  check('changed hosts invalidate reuse', isSameSessionSummary(multi, { ...multi, sourceHosts: ['IDE'] }), false);
  check('changed inference invalidates reuse', isSameSessionSummary(multi, { ...multi, sourceInferred: true }), false);
  check('per-host inference change invalidates reuse', isSameSessionSummary(mixed, { ...mixed, sourceInferredHosts: [] }), false);
  check('unchanged inferred host arrays reuse objects', isSameSessionSummary(mixed, { ...mixed, sourceInferredHosts: [...mixed.sourceInferredHosts] }), true);
  check('changed incomplete status invalidates reuse', isSameSessionSummary(multi, { ...multi, sourceDetectionIncomplete: true }), false);
  check('unchanged host arrays reuse objects', isSameSessionSummary(multi, { ...multi, sourceHosts: [...multi.sourceHosts] }), true);

  // ---------- 刷新时的会话复用判定 ----------
  const reuseBase = mkCleanupSession();
  check('same summary is reused', isSameSessionSummary(reuseBase, { ...reuseBase }), true);
  check('title change invalidates reuse', isSameSessionSummary(reuseBase, { ...reuseBase, title: 'x' }), false);
  check('step change invalidates reuse', isSameSessionSummary(reuseBase, { ...reuseBase, stepCount: 9 }), false);
  check('size change invalidates reuse', isSameSessionSummary(reuseBase, { ...reuseBase, sizeBytes: 1 }), false);
  check(
    'timestamp change invalidates reuse',
    isSameSessionSummary(reuseBase, { ...reuseBase, updatedAtEpochMillis: reuseBase.updatedAtEpochMillis + 1 }),
    false
  );

  } finally {
    process.off('unhandledRejection', recordUnhandledSave);
    if (originalRuntime) Object.defineProperty(globalThis, 'mygo', originalRuntime);
    else delete globalThis.mygo;
    if (originalStorage) Object.defineProperty(globalThis, 'localStorage', originalStorage);
    else delete globalThis.localStorage;
    if (originalWindow) Object.defineProperty(globalThis, 'window', originalWindow);
    else delete globalThis.window;
    hooks.deregister();
  }

  // ---------- 宿主接管状态事件解析 ----------
  const hostState = await loadModule('src/utils/hostIntegrationState.ts');
  check('host state reads value', hostState.resolveHostIntegrationState({ integration_state: 'MANAGED' }), 'MANAGED');
  check('host state missing stays null', hostState.resolveHostIntegrationState({ host_type: 'ide' }), null);
  check('host state empty stays null', hostState.resolveHostIntegrationState({ integration_state: '' }), null);
  check('host state null event stays null', hostState.resolveHostIntegrationState(null), null);

  // ---------- gatewayPort（端口口径唯一权威来源） ----------
  const gw = await loadModule('src/utils/gatewayPort.ts');
  check('gateway default port', gw.DEFAULT_GATEWAY_PORT, 8321);
  check('gateway actual wins', gw.resolveGatewayPort(9000, 8888), 9000);
  check('gateway config fallback', gw.resolveGatewayPort(0, 8888), 8888);
  check('gateway default fallback', gw.resolveGatewayPort(undefined, undefined), 8321);
  check('gateway rejects negative', gw.resolveGatewayPort(-1, 0), 8321);
  check('gateway rejects NaN', gw.resolveGatewayPort(NaN, NaN), 8321);

  // ---------- Models 官方模型分组（M2 同名跨家族复合键隔离） ----------
  const grouping = await loadModule('src/domain/model/grouping.ts');
  const isolatedGroups = grouping.groupOfficialModels([
    {
      catalogModelId: 'gemini-alpha-low',
      displayName: 'Alpha (Low)',
      providerVendor: 'MODEL_PROVIDER_GOOGLE',
      isRecommended: true,
      roles: ['agent'],
    },
    {
      catalogModelId: 'gemini-alpha-high',
      displayName: 'Alpha (High)',
      providerVendor: 'MODEL_PROVIDER_GOOGLE',
      isRecommended: true,
      roles: ['agent'],
    },
    {
      catalogModelId: 'claude-alpha-high',
      displayName: 'Alpha (High)',
      providerVendor: 'MODEL_PROVIDER_ANTHROPIC',
      isRecommended: true,
      roles: ['agent'],
    },
  ]);
  check('grouping isolates same baseName across vendors', isolatedGroups.length, 2);
  check('grouping preserves baseName', isolatedGroups[0].baseName, 'Alpha');
  check('grouping preserves baseName 2', isolatedGroups[1].baseName, 'Alpha');

  // 受控推理档位括号拆分：身份括号保留在 baseName 中，仅思考档位拆分为变体
  check('splitModelName keeps Argon identity bracket', grouping.splitModelName('Agent Mode (Argon)'), { baseName: 'Agent Mode (Argon)', variantLabel: null });
  check('splitModelName keeps Carbon identity bracket', grouping.splitModelName('Agent Mode (Carbon)'), { baseName: 'Agent Mode (Carbon)', variantLabel: null });
  check('splitModelName keeps Preview identity bracket', grouping.splitModelName('Model V3 (Preview)'), { baseName: 'Model V3 (Preview)', variantLabel: null });
  check('splitModelName splits trailing effort bracket after identity', grouping.splitModelName('Agent Mode (Argon) (High)'), { baseName: 'Agent Mode (Argon)', variantLabel: 'High' });
  check('splitModelName splits X-High effort bracket', grouping.splitModelName('Gemini Synth (X-High)'), { baseName: 'Gemini Synth', variantLabel: 'X-High' });

  const distinctProductGroups = grouping.groupOfficialModels([
    {
      catalogModelId: 'agent-mode-argon',
      displayName: 'Agent Mode (Argon)',
      providerVendor: 'MODEL_PROVIDER_GOOGLE',
      supportsReasoning: true,
      isRecommended: true,
      roles: ['agent'],
      agentSortOrder: 0,
    },
    {
      catalogModelId: 'agent-mode-carbon',
      displayName: 'Agent Mode (Carbon)',
      providerVendor: 'MODEL_PROVIDER_GOOGLE',
      supportsReasoning: true,
      isRecommended: true,
      roles: ['agent'],
      agentSortOrder: 1,
    },
  ]);
  check('distinct product parentheses stay separate cards', distinctProductGroups.map((g) => g.baseName), ['Agent Mode (Argon)', 'Agent Mode (Carbon)']);

  // ---------- subagentModelUtils（策略候选与官方档位解析） ----------
  const subagent = await loadModule('src/screens/Settings/subagentModelUtils.ts');
  const cfg = {
    disabled_official_catalog_model_ids: ['disabled-model'],
    providers: [
      { id: 'p1', name: 'Magpie' },
      { id: 'p-off', name: 'OffProvider', enabled: false },
    ],
    provider_model_bindings: [
      { binding_id: 'b1', provider_config_id: 'p1', display_name: 'Bound Model', enabled: true },
      { binding_id: 'b2', provider_config_id: 'p1', display_name: 'Disabled', enabled: false },
      { binding_id: 'b3', provider_config_id: 'p-off', display_name: 'Off Provider Model', enabled: true },
    ],
    model_route_variants: [
      { binding_id: 'b1', catalog_model_id: 'custom-a', display_name: '', kind: 'direct', enabled: true },
      { binding_id: 'b2', catalog_model_id: 'disabled-binding', display_name: '', kind: 'direct', enabled: true },
      { binding_id: 'b3', catalog_model_id: 'disabled-provider-model', display_name: '', kind: 'direct', enabled: true },
      { binding_id: 'b1', catalog_model_id: 'tiered', display_name: '', kind: 'tiered', enabled: true },
      { binding_id: 'b1', catalog_model_id: 'missing-provider', display_name: '', kind: 'direct', enabled: true },
    ],
  };
  const officialModels = [
    { catalogModelId: 'enabled-model', displayName: 'Enabled', roles: ['agent'], isRecommended: true, isDeprecated: false, supportsReasoning: false, tierGroupIds: [] },
    { catalogModelId: 'disabled-model', displayName: 'Disabled', roles: ['agent'], isRecommended: true, isDeprecated: false, supportsReasoning: false, tierGroupIds: [] },
    { catalogModelId: 'tier-target', displayName: 'Tier Model', roles: [], isRecommended: false, isDeprecated: false, supportsReasoning: false, tierGroupIds: ['Pro'] },
  ];
  const dict = { modelsOfficialDefault: 'Official models', settingsSubagentSourceCustom: 'Custom providers' };
  const gotCandidates = subagent.resolveHostVisibleSubagentCandidates(cfg, officialModels, dict);
  check('subagent official enabled', gotCandidates.some((c) => c.id === 'enabled-model'), true);
  check('subagent official disabled filtered', gotCandidates.some((c) => c.id === 'disabled-model'), false);
  check('subagent custom bound', gotCandidates.some((c) => c.id === 'custom-a' && c.sourceName === 'Magpie'), true);
  check('subagent disabled binding filtered', gotCandidates.some((c) => c.id === 'disabled-binding'), false);
  check('subagent disabled provider filtered', gotCandidates.some((c) => c.id === 'disabled-provider-model'), false);
  check('subagent tiered filtered', gotCandidates.some((c) => c.id === 'tiered'), false);
  check('subagent same provider variants included', gotCandidates.some((c) => c.id === 'missing-provider'), true);
  check('subagent tier names', subagent.resolveOfficialTierModelNames(officialModels), ['Tier Model']);

  // ---------- Accounts 唤醒后端进度映射 ----------
  const wakeDefaults = await loadModule('src/screens/Accounts/dialogs/accountWakeDefaults.ts');
  const mappedProgress = wakeDefaults.mapBackendWakeProgress({
    is_running: true,
    total_count: 2,
    finished_count: 1,
    success_count: 1,
    failed_count: 0,
    states: {
      a: {
        account_id: 'a',
        email: 'a@test.com',
        status: 'SUCCESS',
        is_selected: true,
        gemini_success: true,
        gemini_assigned_status: 'AVAILABLE',
      },
    },
  });
  check('wake progress running mapped', mappedProgress.isRunning, true);
  check('wake progress count mapped', [mappedProgress.totalCount, mappedProgress.finishedCount, mappedProgress.successCount], [2, 1, 1]);
  check('wake progress item mapped', mappedProgress.states.a.isSelected && mappedProgress.states.a.geminiSuccess, true);
  check('wake progress status mapped', mappedProgress.states.a.geminiAssignedStatus, 'AVAILABLE');

  // ---------- Accounts 接力池候选逻辑 ----------
  const relay = await loadModule('src/domain/quota/accountPoolRelayLogic.ts');
  const quotaSnapshot = (accountId, {
    geminiFive = 80,
    geminiWeekly = 80,
    claudeFive = 80,
    claudeWeekly = 80,
    isPro = true,
  } = {}) => ({
    accountId,
    email: accountId + '@test.com',
    fetchedAt: 0,
    tier: isPro ? 'PRO' : 'FREE',
    isPro,
    proChannelTier: 'COMMERCIAL_PAID',
    models: [],
    groups: [
      {
        family: 'gemini',
        label: 'Gemini',
        displayName: 'Gemini',
        buckets: [
          { id: 'g5', displayName: 'g5', family: 'gemini', window: '5h', remainingFraction: geminiFive / 100, percentage: geminiFive, isExhausted: geminiFive <= 0 },
          { id: 'gw', displayName: 'gw', family: 'gemini', window: 'weekly', remainingFraction: geminiWeekly / 100, percentage: geminiWeekly, isExhausted: geminiWeekly <= 0 },
        ],
      },
      ...(isPro ? [{
        family: 'claude',
        label: 'Claude',
        displayName: 'Claude',
        buckets: [
          { id: 'c5', displayName: 'c5', family: 'claude', window: '5h', remainingFraction: claudeFive / 100, percentage: claudeFive, isExhausted: claudeFive <= 0 },
          { id: 'cw', displayName: 'cw', family: 'claude', window: 'weekly', remainingFraction: claudeWeekly / 100, percentage: claudeWeekly, isExhausted: claudeWeekly <= 0 },
        ],
      }] : []),
    ],
    isForbidden: false,
    isError: false,
  });
  const relayContext = {
    quotas: {
      primary: quotaSnapshot('primary', { geminiWeekly: 90 }),
      low: quotaSnapshot('low', { geminiFive: 3, geminiWeekly: 80 }),
      rank1: quotaSnapshot('rank1', { geminiFive: 50, geminiWeekly: 50 }),
      rank2: quotaSnapshot('rank2', { geminiFive: 60, geminiWeekly: 60 }),
    },
    excludedIDs: new Set(),
    servingIDs: new Set(['primary']),
    topRelayAccountIDs: ['rank2', 'rank1'],
    schedulingGroup: 'gemini',
    candidateMinPercent: 5,
  };
  check(
    'relay standby priority still excludes displayed host accounts',
    relay.relayCandidateIDsInPriority(
      [account('primary', 'p@test.com'), account('rank1', 'r1@test.com')],
      relayContext
    ),
    ['rank1']
  );
  check('relay rank identifies included host', relay.relayCandidateRank(account('primary', 'p@test.com'), relayContext, 'rank1'), 'SERVING');
  check('relay rank respects excluded host', relay.relayCandidateRank(account('primary', 'p@test.com'),
    { ...relayContext, excludedIDs: new Set(['primary']) }, 'rank1'), 'EXCLUDED');
  check('relay rank does not infer exhaustion from absence in preview', relay.relayCandidateRank(account('low', 'l@test.com'), relayContext, 'rank1'), 'STANDBY');
  check('relay rank primary standby', relay.relayCandidateRank(account('rank1', 'r1@test.com'), relayContext, 'rank1'), 'PRIMARY');
  check(
    'relay top relay order',
    relay.relayCandidateIDsInPriority(
      [account('rank1', 'r1@test.com'), account('rank2', 'r2@test.com')],
      relayContext
    ),
    ['rank2', 'rank1']
  );
  const claudeConstrainedContext = {
    ...relayContext,
    quotas: {
      rank1: quotaSnapshot('rank1', { geminiWeekly: 90, claudeWeekly: 0 }),
      rank2: quotaSnapshot('rank2', { geminiWeekly: 80, claudeWeekly: 90 }),
    },
    topRelayAccountIDs: [],
  };
  check(
    'relay missing authoritative preview does not invent standby ordering',
    relay.relayCandidateIDsInPriority(
      [account('rank1', 'r1@test.com'), account('rank2', 'r2@test.com')],
      claudeConstrainedContext
    ),
    []
  );
  check('relay explicit Gemini preview is not reordered by exhausted Claude quota',
    relay.relayCandidateIDsInPriority(
      [account('rank1', 'r1@test.com'), account('rank2', 'r2@test.com')],
      { ...claudeConstrainedContext, topRelayAccountIDs: ['rank1', 'rank2'] }
    ), ['rank1', 'rank2']);
  check('relay missing scheduling group cannot promote a standby',
    relay.relayCandidateIDsInPriority(
      [account('rank1', 'r1@test.com')], { ...relayContext, schedulingGroup: undefined }
    ), []);
  check(
    'relay invalid token detected',
    relay.isRelayTokenInvalid(account('bad', 'bad@test.com', { has_usable_credential: false }), undefined),
    true
  );

  check('relay redacted account remains selectable',
    relay.isRelayTokenInvalid(account('redacted', 'r@test.com', { tokens: undefined }), undefined), false);
  check('relay never falls back to plaintext tokens when credential flag is missing',
    relay.isRelayTokenInvalid(account('legacy', 'l@test.com', { has_usable_credential: undefined }), undefined), true);

  const selectionAccounts = [
    account('selected', 'selected@test.com'),
    account('excluded', 'excluded@test.com'),
    account('invalid', 'invalid@test.com', { has_usable_credential: false }),
    account('expired', 'expired@test.com', { status: 'EXPIRED' }),
  ];
  const selectionExclusions = new Set(['excluded']);
  check('relay mixed selection excludes invalid credentials from selected count',
    relay.relayCandidateSelectionState(selectionAccounts, {}, selectionExclusions),
    { selectedCount: 1, selectableCount: 2, allSelected: false, noneSelected: false });
  check('relay filtered selection ignores hidden excluded accounts',
    relay.relayCandidateSelectionState([selectionAccounts[0], selectionAccounts[2]], {}, selectionExclusions),
    { selectedCount: 1, selectableCount: 1, allSelected: true, noneSelected: false });
  check('relay all-selected state skips invalid credentials',
    relay.relayCandidateSelectionState(selectionAccounts, {}, new Set()),
    { selectedCount: 2, selectableCount: 2, allSelected: true, noneSelected: false });
  check('relay deselected state reflects all valid accounts excluded',
    relay.relayCandidateSelectionState(selectionAccounts, {}, new Set(['selected', 'excluded'])),
    { selectedCount: 0, selectableCount: 2, allSelected: false, noneSelected: true });
  check('relay empty search has no active bulk-selection action',
    relay.relayCandidateSelectionState([], {}, selectionExclusions),
    { selectedCount: 0, selectableCount: 0, allSelected: false, noneSelected: false });
  check('relay invalid-only results disable both bulk-selection actions',
    relay.relayCandidateSelectionState(selectionAccounts.slice(2), {}, new Set()),
    { selectedCount: 0, selectableCount: 0, allSelected: false, noneSelected: false });
  check('relay failed quota credentials are not counted as selected',
    relay.relayCandidateSelectionState([selectionAccounts[0]], {
      selected: { ...quotaSnapshot('selected'), isError: true, errorMessage: 'invalid_grant' },
    }, new Set()),
    { selectedCount: 0, selectableCount: 0, allSelected: false, noneSelected: false });
  check('relay selection calculation does not mutate exclusions', [...selectionExclusions], ['excluded']);

  // ---------- 会话自动刷新时钟与失败回滚 ----------
  const autoRefresh = await loadModule('src/screens/Sessions/autoRefresh.ts');
  for (const [name, last, interval, now, expected] of [
    ['first visible load', null, 60, 10000, 0],
    ['first load even when polling disabled', null, 0, 10000, 0],
    ['return before due waits remaining time', 10000, 60, 25000, 45000],
    ['return exactly due refreshes', 10000, 60, 70000, 0],
    ['return overdue refreshes', 10000, 60, 90000, 0],
    ['disabled polling never restores automatically', 10000, 0, 90000, null],
    ['longer interval keeps original completion time', 10000, 120, 25000, 105000],
    ['shorter interval may already be due', 10000, 10, 25000, 0],
  ]) {
    check('session refresh ' + name, autoRefresh.getSessionRefreshDelay(last, interval, now), expected);
  }
  check(
    'session auto refresh keeps previous value on failure',
    autoRefresh.resolveAutoRefreshAfterSaveFailure(60, 10, false),
    60
  );
  check(
    'session auto refresh keeps attempted value on success',
    autoRefresh.resolveAutoRefreshAfterSaveFailure(60, 10, true),
    10
  );

  // ---------- 活动隐私展示 ----------
  const activityPrivacy = await loadModule('src/domain/activity/displayPrivacy.ts');
  check(
    'activity email visible when privacy off',
    activityPrivacy.displayActivityEmail('alice@example.com', false, '默认账号'),
    'alice@example.com'
  );
  check(
    'activity email masked when privacy on',
    activityPrivacy.displayActivityEmail('alice@example.com', true, '默认账号'),
    'ali***@example.com'
  );
  check(
    'activity email fallback when empty',
    activityPrivacy.displayActivityEmail('', true, '默认账号'),
    '默认账号'
  );

  // ---------- 模型分流纯逻辑与策略校验 ----------
  const dispatchLogic = await loadModule('src/domain/quota/modelDispatchLogic.ts');
  const poolStrategies = await loadModule('src/utils/accountPoolStrategy.ts');
  check(
    'account pool strategies are strictly 4-choose-1 and exclude MODEL_DISPATCH',
    poolStrategies.ACCOUNT_POOL_STRATEGIES,
    ['FAILOVER_RELAY', 'RESET_FIRST', 'STICKY_SESSION', 'ROUND_ROBIN']
  );
  check(
    'model dispatch base strategies match the 4 core pool strategies',
    poolStrategies.MODEL_DISPATCH_BASE_STRATEGIES,
    ['FAILOVER_RELAY', 'RESET_FIRST', 'STICKY_SESSION', 'ROUND_ROBIN']
  );
  check(
    'resolveCorePoolStrategy migrates legacy MODEL_DISPATCH and rejects unknown values',
    [
      dispatchLogic.resolveCorePoolStrategy({ strategy: 'MODEL_DISPATCH', model_dispatch_fallback_strategy: 'RESET_FIRST' }),
      dispatchLogic.resolveCorePoolStrategy({ strategy: 'MODEL_DISPATCH' }),
      dispatchLogic.resolveCorePoolStrategy({ strategy: 'unknown' }),
      dispatchLogic.resolveCorePoolStrategy({ strategy: 'ROUND_ROBIN' }),
    ],
    ['RESET_FIRST', 'FAILOVER_RELAY', 'FAILOVER_RELAY', 'ROUND_ROBIN']
  );
  check(
    'resolveModelDispatchEnabled honors independent flag and legacy MODEL_DISPATCH strategy',
    [
      dispatchLogic.resolveModelDispatchEnabled(undefined),
      dispatchLogic.resolveModelDispatchEnabled({ model_dispatch_enabled: false, strategy: 'RESET_FIRST' }),
      dispatchLogic.resolveModelDispatchEnabled({ model_dispatch_enabled: true, strategy: 'FAILOVER_RELAY' }),
      dispatchLogic.resolveModelDispatchEnabled({ model_dispatch_enabled: false, strategy: 'MODEL_DISPATCH' }),
    ],
    [false, false, true, true]
  );
  check(
    'modelSeriesKey normalizes prefixes, context tags, tiered & reasoning suffixes',
    dispatchLogic.modelSeriesKey('models/Claude-4.6-Opus-Thinking-Tiered[200k]'),
    'claude-4.6-opus'
  );
  check(
    'modelSeriesKey keeps Gemini flash series distinct from pro',
    [
      dispatchLogic.modelSeriesKey('gemini-2.5-flash-high'),
      dispatchLogic.modelSeriesKey('gemini-3.1-pro-low'),
    ],
    ['gemini-2.5-flash', 'gemini-3.1-pro']
  );
  check(
    'resolveModelPriorityFallback defaults to true and honors explicit false',
    [
      dispatchLogic.resolveModelPriorityFallback(undefined),
      dispatchLogic.resolveModelPriorityFallback({}),
      dispatchLogic.resolveModelPriorityFallback({ model_priority_fallback: true }),
      dispatchLogic.resolveModelPriorityFallback({ model_priority_fallback: false }),
    ],
    [true, true, true, false]
  );
  check(
    'hasModelDispatchRules honors explicit model_preferred_accounts only',
    [
      dispatchLogic.hasModelDispatchRules(undefined),
      dispatchLogic.hasModelDispatchRules({}),
      dispatchLogic.hasModelDispatchRules({ model_preferred_accounts: { 'gemini-4-argon': [] } }),
      dispatchLogic.hasModelDispatchRules({
        model_preferred_accounts: { 'gemini-4-argon': ['a1'] },
      }),
    ],
    [false, false, false, true]
  );
  check(
    'normalizeModelPreferredAccountsMap merges series aliases, deduplicates account IDs, and drops empty entries',
    dispatchLogic.normalizeModelPreferredAccountsMap({
      'models/gemini-2.5-flash-high': ['a1', ' a1 ', 'a2'],
      'gemini-2.5-flash': ['a2', 'a3'],
      'gemini-4-argon': [''],
      '': ['a4'],
    }),
    { 'gemini-2.5-flash': ['a1', 'a2', 'a3'] }
  );
  const aggregatedSeries = dispatchLogic.aggregateDispatchModelSeries(
    [
      { catalog_model_id: 'gemini-2.5-flash-high', runtime_model_id: 'gemini-2.5-flash-high', display_name: 'Gemini 2.5 Flash High' },
      { catalog_model_id: 'tab_autocomplete', runtime_model_id: 'tab_autocomplete', display_name: 'Tab Autocomplete' },
    ],
    {
      a1: {
        models: [
          { id: 'claude-4.6-opus-thinking-tiered', displayName: 'Claude 4.6 Opus (Thinking)', family: 'claude' },
        ],
      },
    },
    ['custom-carbon']
  );
  check(
    'aggregateDispatchModelSeries merges catalog, snapshots & configured series while filtering aux models',
    aggregatedSeries.map((s) => s.seriesKey).sort(),
    ['claude-4.6-opus', 'custom-carbon', 'gemini-2.5-flash']
  );
  check(
    'modelSeriesKey strips @default tag suffixes cleanly',
    [
      dispatchLogic.modelSeriesKey('claude-opus-5-5@default'),
      dispatchLogic.modelSeriesKey('claude-sonnet-5-5-high@default'),
    ],
    ['claude-opus-5-5', 'claude-sonnet-5-5']
  );
  const realFilteredSeries = dispatchLogic.aggregateDispatchModelSeries(
    [
      { catalog_model_id: 'gemini-4-argon', runtime_model_id: 'gemini-4-argon', display_name: 'Gemini 4 Argon', roles: ['agent'], is_recommended: true, is_deprecated: false, agent_sort_order: 0 },
      { catalog_model_id: 'gpt-oss-120b', runtime_model_id: 'model_openai_gpt_oss_120b_medium', display_name: 'GPT-OSS 120B (Medium)', roles: ['agent'], is_recommended: true, is_deprecated: false, agent_sort_order: 5 },
      { catalog_model_id: 'gemini-3.1-flash-image', runtime_model_id: 'gemini-3.1-flash-image', display_name: 'Gemini 3.1 Flash Image', roles: ['image_generation'], is_recommended: true, is_deprecated: false },
      { catalog_model_id: 'claude-opus-4-6', runtime_model_id: 'claude-opus-4-6', display_name: 'Claude Opus 4.6', roles: ['agent'], is_recommended: true, is_deprecated: true },
      { catalog_model_id: 'claude-sonnet-4-6', runtime_model_id: 'claude-sonnet-4-6', display_name: 'Claude Sonnet 4.6', roles: ['agent'], is_recommended: false, is_deprecated: false },
    ],
    {
      pro: {
        models: [
          { id: 'gemini-4-argon', displayName: 'Gemini 4 Argon', disabled: false, agentSortOrder: 0 },
          { id: 'gemini-4-carbon', displayName: 'Gemini 4 Carbon', disabled: true, agentSortOrder: 1 },
          { id: 'claude-opus-5-5', displayName: 'Claude Opus 5.5', disabled: false, agentSortOrder: 3 },
          { id: 'claude-opus-5-5@default', displayName: 'Claude Opus 5.5', disabled: false, agentSortOrder: 4 },
          { id: 'gpt-oss-120b', runtimeModelId: 'model_openai_gpt_oss_120b_medium', displayName: 'GPT-OSS 120B (Medium)', disabled: false, agentSortOrder: 5 },
          { id: 'claude-opus-4-6', displayName: 'Claude Opus 4.6', disabled: false, isDeprecated: true, agentSortOrder: 99 },
          { id: 'claude-sonnet-4-6', displayName: 'Claude Sonnet 4.6', disabled: false, agentSortOrder: 98 },
          { id: 'gemini-2.5-flash', displayName: 'Gemini 3.5 Flash Lite', disabled: false },
          { id: 'model_google_gemini_2_5_flash', displayName: 'Gemini 3.5 Flash Lite', disabled: false },
          { id: 'gemini-3.1-flash-image', displayName: 'Gemini 3.1 Flash Image', disabled: false },
          { id: 'future-all-disabled', displayName: 'Future Disabled', disabled: true, agentSortOrder: 6 },
        ],
      },
      ultra: {
        models: [
          { id: 'gemini-4-argon', displayName: 'Gemini 4 Argon', disabled: false, agentSortOrder: 0 },
          { id: 'gemini-4-carbon', displayName: 'Gemini 4 Carbon', disabled: false, agentSortOrder: 1 },
          { id: 'future-all-disabled', displayName: 'Future Disabled', disabled: true, agentSortOrder: 6 },
        ],
      },
    }
  );
  check(
    'aggregateDispatchModelSeries shows only real Antigravity selectable Agent models without duplicates or internal/deprecated aliases',
    realFilteredSeries.map((s) => `${s.seriesKey}:${s.displayName}`),
    [
      'gemini-4-argon:Gemini 4 Argon',
      'gemini-4-carbon:Gemini 4 Carbon',
      'claude-opus-5-5:Claude Opus 5.5',
      'gpt-oss-120b:GPT-OSS 120B',
    ]
  );
  const byAccount = dispatchLogic.buildPreferredModelsByAccountMap({
    'models/gemini-2.5-flash-high': ['a1', 'a2'],
    'gemini-4-argon': ['a1'],
  });
  check(
    'buildPreferredModelsByAccountMap inverts normalized preferred accounts into per-account model lists',
    byAccount,
    {
      a1: ['gemini-2.5-flash', 'gemini-4-argon'],
      a2: ['gemini-2.5-flash'],
    }
  );

  // 后端权威 EvaluateModelDispatch 原因码消费（真实准入与冷却规则已下沉 Go pkg/pool/model_dispatch_eval.go）
  const backendAvail = {
    'gemini-3.8-flash': {
      ok: { available: true },
      cd: { available: false, reason_code: 'rate_limited' },
      ex: { available: false, reason_code: 'quota_exhausted' },
      unsup: { available: false, reason_code: 'model_unsupported' },
      unknown: { available: false, reason_code: 'unexpected_future_code' },
    },
  };
  check(
    'resolveBackendDispatchUnavailableReason reads authoritative backend codes and honors local excluded draft',
    [
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'ok'),
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'ok', new Set(['ok'])),
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'cd'),
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'ex'),
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'unsup'),
      dispatchLogic.resolveBackendDispatchUnavailableReason(backendAvail, 'gemini-3.8-flash', 'unknown'),
      dispatchLogic.resolveBackendDispatchUnavailableReason(null, 'gemini-3.8-flash', 'ok'),
    ],
    [null, 'excluded', 'rate_limited', 'quota_exhausted', 'model_unsupported', 'model_unsupported', null]
  );

  const tierBadge = await loadModule('src/screens/Accounts/tierBadge.ts');
  check(
    'resolveAccountTierBadge distinguishes advanced PRO (champagne), commercial PRO (sapphire), Gemini-only PRO (titanium), FREE (mica) and ULTRA (obsidian-gold)',
    [
      tierBadge.resolveAccountTierBadge(
        { paidTierId: 'g1-pro-tier', models: [{ id: 'gemini-4-argon-high' }, { id: 'claude-opus-5-5-high' }] },
        'PRO',
        false,
      ).style.variant,
      tierBadge.resolveAccountTierBadge(
        { paidTierId: 'g1-pro-tier', models: [{ id: 'gemini-2.5-pro' }, { id: 'claude-sonnet-4-5' }] },
        'PRO',
        false,
      ).style.variant,
      tierBadge.resolveAccountTierBadge(
        { paidTierId: 'g1-pro-tier', proChannelTier: 'PROMO_GEMINI_ONLY', models: [{ id: 'gemini-2.5-pro' }] },
        'PRO',
        false,
      ).style.variant,
      tierBadge.resolveAccountTierBadge({ paidTierId: 'free-tier', models: [] }, 'FREE', false).style.variant,
      tierBadge.resolveAccountTierBadge({ paidTierId: 'g1-ultra-tier', models: [] }, 'ULTRA', false).style.variant,
    ],
    ['pro-advanced', 'pro-standard', 'pro-gemini', 'free', 'ultra']
  );

  // 汇总
  console.log(`\n纯逻辑自校验: PASS=${pass} FAIL=${fail}`);
  if (fail > 0) {
    console.log('\n失败项：');
    for (const f of failures) console.log('  - ' + f);
    process.exit(1);
  }
}

main().catch((err) => {
  console.error('自校验脚本执行失败:', err);
  process.exit(1);
});
