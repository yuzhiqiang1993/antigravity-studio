import { afterEach, expect, spyOn, test } from 'bun:test';
import { act, createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { createHookRenderer } from './react-hook-harness.mjs';
import { StudioApi } from '../src/ipc/bindings.ts';
import { useUsageStore } from '../src/stores/useUsageStore.ts';
import { usePrivacyStore } from '../src/stores/usePrivacyStore.ts';
import {
  computeCommunityRulerLayout,
  computeHeroThreeSegmentBreakdown,
  computeWeeklyToFiveHourRatio,
  findAccountLiveWindow,
  formatAccountLiveTooltipLine,
  listOwnedTiers,
  normalizeTierList,
  pickDefaultQuotaTier,
  QUOTA_VALUE_TIER_ORDER,
  shouldShowCommunityThresholdProgress,
  summarizeTierWindowLiveActivity,
} from '../src/domain/usage/quotaValueLogic.ts';
import {
  buildSampleDisplayRows,
  formatSamplePercent,
  maskSampleEmail,
  summarizeWindowSamples,
} from '../src/domain/usage/quotaValueSamples.ts';
import { QuotaValueToolbar } from '../src/screens/Usage/components/QuotaValueToolbar.tsx';
import { QuotaValueLocalHero } from '../src/screens/Usage/components/QuotaValueLocalHero.tsx';
import { QuotaValueSampleDialog, QuotaValueSampleSummaryStrip } from '../src/screens/Usage/components/QuotaValueSampleDialog.tsx';
import * as backdrop from '../src/components/ui/StudioModalBackdrop.tsx';
import { QuotaValueCommunityBenchmarks } from '../src/screens/Usage/components/QuotaValueCommunityBenchmarks.tsx';
import { QuotaValueFooter } from '../src/screens/Usage/components/QuotaValueFooter.tsx';
import { useQuotaValueModel } from '../src/screens/Usage/components/QuotaValueView.tsx';
import { QuotaValueEntryPill, summarizeQuotaValueEntry } from '../src/components/shared/QuotaValueEntryPill.tsx';

const renderHook = createHookRenderer();
const originalApi = { ...StudioApi };
const initialUsageState = useUsageStore.getState();

afterEach(() => {
  Object.assign(StudioApi, originalApi);
  useUsageStore.setState(initialUsageState, true);
  usePrivacyStore.setState({ isPrivacyMode: false });
});

const emptyBreakdown = {
  total_tokens: 0,
  input: 0,
  output: 0,
  cache_read: 0,
  cache_write: 0,
  reasoning: 0,
  unattributed: 0,
};

const sampleCommunityMeta = {
  enabled: true,
  share_enabled: true,
  available: true,
  offline_fallback: false,
  fetched_at_ms: 0,
  generated_at: 0,
  window_days: 60,
  min_contributors: 1,
  pending_uploads: 0,
};

const sampleReport = {
  generated_at_ms: 1700000000000,
  cny_rate: 7.2,
  community_meta: sampleCommunityMeta,
  families: [
    {
      family: 'gemini',
      tiers: [
        {
          tier_key: 'FREE',
          account_count: 1,
          five_hour_supported: false,
          five_hour: {},
          weekly: {
            local: {
              status: 'insufficient_data',
              confidence: 'none',
              sample_window_count: 0,
              estimated_cost_usd: 0,
              estimated_total_tokens: 0,
              pricing_coverage_ratio: 0,
              cost_lower_bound: false,
              token_breakdown: emptyBreakdown,
              model_mix: [],
            },
            community: {
              status: 'ready',
              contributor_count: 64,
              sample_count: 180,
              cost_usd_min: 2.5,
              cost_usd_p50: 4,
              cost_usd_max: 6,
              total_tokens_p50: 9_800_000,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          accounts: [
            {
              account_id: 'acc-free-1',
              email: 'secret-free@gmail.com',
              plan_tier: 'FREE',
              tier_source: 'inferred',
              completed_window_count: 0,
            },
          ],
        },
        {
          tier_key: 'PRO',
          account_count: 2,
          five_hour_supported: true,
          five_hour: {
            local: {
              status: 'ready',
              confidence: 'high',
              sample_window_count: 6,
              includes_live_window: false,
              estimated_cost_usd: 20.55,
              estimated_total_tokens: 52_800_000,
              pricing_coverage_ratio: 1,
              cost_lower_bound: false,
              prompt_cache_hit_ratio: 0.79,
              token_breakdown: {
                total_tokens: 52_800_000,
                input: 7_400_000,
                output: 3_000_000,
                cache_read: 40_000_000,
                cache_write: 1_700_000,
                reasoning: 700_000,
                unattributed: 0,
              },
              model_mix: [],
            },
            community: {
              status: 'ready',
              contributor_count: 42,
              sample_count: 120,
              cost_usd_min: 14.58,
              cost_usd_p50: 21.66,
              cost_usd_max: 29.86,
              total_tokens_min: 35_000_000,
              total_tokens_p50: 55_400_000,
              total_tokens_max: 72_000_000,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          weekly: {
            local: {
              status: 'low_sample',
              confidence: 'low',
              sample_window_count: 2,
              includes_live_window: true,
              estimated_cost_usd: 108.33,
              estimated_total_tokens: 286_000_000,
              pricing_coverage_ratio: 0.86,
              cost_lower_bound: true,
              token_breakdown: {
                total_tokens: 286_000_000,
                input: 40_000_000,
                output: 15_000_000,
                cache_read: 226_000_000,
                cache_write: 0,
                reasoning: 5_000_000,
                unattributed: 0,
              },
              model_mix: [],
            },
            community: {
              status: 'ready',
              contributor_count: 42,
              sample_count: 68,
              cost_usd_min: 78,
              cost_usd_p50: 114,
              cost_usd_max: 155,
              total_tokens_p50: 301_000_000,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          accounts: [
            {
              account_id: 'acc-pro-1',
              email: 'private-owner@gmail.com',
              plan_tier: 'PRO',
              tier_source: 'inferred',
              completed_window_count: 5,
              current_five_hour: {
                consumed_percent: 42,
                clean_consumed_percent: 42,
                observed_tokens: 1_000_000,
                observed_cost_usd: 4,
                projected_full_tokens: 2_400_000,
                projected_full_cost_usd: 9.5,
                pricing_incomplete: false,
                suspected_off_gateway: false,
              },
            },
          ],
        },
        {
          tier_key: 'ULTRA_5X',
          account_count: 0,
          five_hour_supported: true,
          five_hour: {
            community: {
              status: 'ready',
              contributor_count: 19,
              sample_count: 45,
              cost_usd_min: 72,
              cost_usd_p50: 105.5,
              cost_usd_max: 141.6,
              total_tokens_p50: 268_000_000,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          weekly: {
            community: {
              status: 'collecting',
              contributor_count: 2,
              sample_count: 3,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          accounts: [],
        },
        {
          tier_key: 'ULTRA_20X',
          account_count: 0,
          five_hour_supported: true,
          five_hour: {
            community: {
              status: 'ready',
              contributor_count: 1,
              sample_count: 1,
              cost_usd_min: 428,
              cost_usd_p50: 428,
              cost_usd_max: 428,
              total_tokens_p50: 1_090_000_000,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          weekly: {
            community: {
              status: 'collecting',
              contributor_count: 0,
              sample_count: 0,
              token_breakdown: emptyBreakdown,
              top_models: [],
            },
          },
          accounts: [],
        },
      ],
    },
    {
      family: 'claude',
      tiers: [
        {
          tier_key: 'PRO',
          account_count: 1,
          five_hour_supported: true,
          five_hour: {
            local: {
              status: 'low_sample',
              confidence: 'low',
              sample_window_count: 1,
              includes_live_window: true,
              estimated_cost_usd: 25,
              estimated_total_tokens: 39_200_000,
              pricing_coverage_ratio: 1,
              cost_lower_bound: false,
              token_breakdown: {
                total_tokens: 39_200_000,
                input: 4_700_000,
                output: 2_360_000,
                cache_read: 32_140_000,
                cache_write: 0,
                reasoning: 0,
                unattributed: 0,
              },
              model_mix: [],
            },
          },
          weekly: {},
          accounts: [
            {
              account_id: 'acc-pro-1',
              email: 'private-owner@gmail.com',
              plan_tier: 'PRO',
              tier_source: 'inferred',
              completed_window_count: 1,
              current_five_hour: {
                consumed_percent: 42,
                clean_consumed_percent: 42,
                observed_tokens: 1_000_000,
                observed_cost_usd: 4,
                projected_full_tokens: 2_400_000,
                projected_full_cost_usd: 9.5,
                pricing_incomplete: false,
                suspected_off_gateway: false,
              },
            },
          ],
        },
      ],
    },
  ],
};

test('档位标准化、已拥有档位排序、三段 Token 归并与标尺布局计算', () => {
  const family = sampleReport.families[0];
  const normalized = normalizeTierList(family);
  expect(normalized.map((item) => item.tier_key)).toEqual([...QUOTA_VALUE_TIER_ORDER]);
  expect(listOwnedTiers(normalized).map((item) => item.tier_key)).toEqual(['PRO', 'FREE']);
  expect(pickDefaultQuotaTier(family)).toBe('PRO');
  expect(pickDefaultQuotaTier(undefined)).toBe('PRO');

  const proLocal = normalized[1].five_hour.local;
  const spec = computeHeroThreeSegmentBreakdown(proLocal.token_breakdown);
  expect(spec.hasData).toBe(true);
  expect(spec.segments.map((item) => item.key)).toEqual(['input', 'cache', 'output']);
  expect(spec.segments[0].tokens).toBe(7_400_000);
  expect(spec.segments[1].tokens).toBe(41_700_000);
  expect(spec.segments[2].tokens).toBe(3_700_000);
  expect(spec.segments.reduce((sum, item) => sum + item.percentInt, 0)).toBe(100);
  expect(computeHeroThreeSegmentBreakdown(emptyBreakdown).hasData).toBe(false);

  // 正常区间布局 + 本机游标在区间内
  const proRuler = computeCommunityRulerLayout({
    tierKey: 'PRO',
    windowKey: 'five_hour',
    community: normalized[1].five_hour.community,
    local: proLocal,
    currency: 'cny',
    cnyRate: 7.2,
  });
  expect(proRuler.isSinglePoint).toBe(false);
  expect(proRuler.showMidTick).toBe(true);
  expect(proRuler.minePct).not.toBeNull();
  expect(proRuler.minePct).toBeGreaterThan(proRuler.leftPct);
  expect(proRuler.minePct).toBeLessThan(proRuler.rightPct);

  // 老缓存只有四分位数时不能将其标为最低价、最高价或定位本机游标。
  const oldCache = computeCommunityRulerLayout({
    tierKey: 'PRO', windowKey: 'weekly', local: proLocal, currency: 'usd', cnyRate: 7,
    community: { status: 'ready', cost_usd_p25: 12, cost_usd_p50: 20, cost_usd_p75: 40 },
  });
  expect(oldCache.isSinglePoint).toBe(true);
  expect(oldCache.minePct).toBeNull();

  // 单样本（min === max）不重叠，自动进入单点模式
  const singleRuler = computeCommunityRulerLayout({
    tierKey: 'ULTRA_20X',
    windowKey: 'five_hour',
    community: normalized[3].five_hour.community,
    local: undefined,
    currency: 'cny',
    cnyRate: 7.2,
  });
  expect(singleRuler.isSinglePoint).toBe(true);
  expect(singleRuler.showMidTick).toBe(false);

  // 中位极近左端时自动隐藏底部中位刻度避免撞字；本机超界时夹紧轨道外沿
  const skewedRuler = computeCommunityRulerLayout({
    tierKey: 'PRO',
    windowKey: 'five_hour',
    community: {
      status: 'ready',
      contributor_count: 5,
      sample_count: 10,
      cost_usd_min: 10,
      cost_usd_p50: 10.5,
      cost_usd_max: 50,
      token_breakdown: emptyBreakdown,
      top_models: [],
    },
    local: { ...proLocal, estimated_cost_usd: 99 },
    currency: 'usd',
    cnyRate: 7.2,
  });
  expect(skewedRuler.isSinglePoint).toBe(false);
  expect(skewedRuler.showMidTick).toBe(false);
  expect(skewedRuler.minePct).toBeGreaterThan(skewedRuler.rightPct);
  expect(skewedRuler.minePct).toBeLessThanOrEqual(98);

  // 本机低于社区最低时：菱形夹紧在左端点外侧（leftPct - 3），且不压过左端空心圆
  const belowMinRuler = computeCommunityRulerLayout({
    tierKey: 'PRO',
    windowKey: 'five_hour',
    community: normalized[1].five_hour.community,
    local: { ...proLocal, estimated_cost_usd: 8.5 },
    currency: 'cny',
    cnyRate: 7.2,
  });
  expect(belowMinRuler.leftPct).toBeGreaterThanOrEqual(5);
  expect(belowMinRuler.minePct).toBe(belowMinRuler.leftPct - 3);
  expect(belowMinRuler.minePct).toBeGreaterThanOrEqual(2);

  expect(shouldShowCommunityThresholdProgress(0, 1)).toBe(false);
  expect(shouldShowCommunityThresholdProgress(2, 5)).toBe(true);
  const liveSum = summarizeTierWindowLiveActivity(normalized[1].accounts, 'five_hour');
  expect(liveSum?.activeAccountCount).toBe(1);
  expect(liveSum?.totalObservedCostUsd).toBe(4);
});

test('账号页实时窗口 tooltip 轻联动保持完好', () => {
  const live = findAccountLiveWindow(sampleReport, 'acc-pro-1', 'claude');
  expect(live?.fiveHour?.observed_tokens).toBe(1_000_000);
  const line = formatAccountLiveTooltipLine(live?.fiveHour, 'cny', 7.2, false, {
    observed: (tokens, cost) => `本机已计 ${tokens} (≈${cost})`,
    projectedSuffix: (cost) => ` · 推算满额 ≈${cost}`,
  });
  expect(line).toBe('本机已计 100 万 (≈¥29) · 推算满额 ≈¥68');
  expect(
    formatAccountLiveTooltipLine(
      { ...live.fiveHour, observed_tokens: 0 },
      'cny',
      7.2,
      false,
      { observed: () => 'x', projectedSuffix: () => 'y' },
    ),
  ).toBeNull();
});

test('useUsageStore 已精简废弃状态、默认 Gemini、并发去重并支持跳转聚焦', async () => {
  const st = useUsageStore.getState();
  expect(st.quotaValueFamily).toBe('gemini');
  expect('quotaValueSourceView' in st).toBe(false);
  expect('quotaValueMetric' in st).toBe(false);
  expect('quotaValueMaskEmails' in st).toBe(false);
  expect('quotaValueShareMode' in st).toBe(false);

  let calls = 0;
  StudioApi.getQuotaValueEstimates = async () => {
    calls += 1;
    return sampleReport;
  };
  const [a, b] = await Promise.all([
    useUsageStore.getState().loadQuotaValueEstimates(false),
    useUsageStore.getState().loadQuotaValueEstimates(false),
  ]);
  expect(calls).toBe(1);
  expect(a).toBe(sampleReport);
  expect(b).toBe(sampleReport);

  useUsageStore.getState().openQuotaValueView({ family: 'claude', tier: 'PRO' });
  expect(useUsageStore.getState().usageSubView).toBe('quotaValue');
  expect(useUsageStore.getState().quotaValueFamily).toBe('claude');
  expect(useUsageStore.getState().quotaValueFocusTier).toBe('PRO');
});

test('方案一顶栏轻工具条：Gemini 首位 + 已拥有档位切签，彻底移除截图/脱敏/视角/指标切换', () => {
  const tiers = normalizeTierList(sampleReport.families[0]);
  const owned = listOwnedTiers(tiers);

  const toolbarHtml = renderToStaticMarkup(
    createElement(QuotaValueToolbar, {
      family: 'gemini',
      onFamilyChange: () => {},
      ownedTiers: owned,
      selectedTierKey: 'PRO',
      onSelectTier: () => {},
      isDark: false,
      isLoading: false,
      onRefresh: () => {},
    }),
  );
  const geminiIdx = toolbarHtml.indexOf('Gemini');
  const claudeIdx = toolbarHtml.indexOf('Claude');
  expect(geminiIdx).toBeGreaterThan(-1);
  expect(claudeIdx).toBeGreaterThan(geminiIdx);
  expect(toolbarHtml).toContain('Pro (当前)');
  expect(toolbarHtml).toContain('Free');
  expect(toolbarHtml).not.toContain('role="radiogroup"');
  expect(toolbarHtml).not.toContain('截图分享');
  expect(toolbarHtml).not.toContain('隐藏邮箱');
  expect(toolbarHtml).not.toContain('本机记录');
  expect(toolbarHtml).not.toContain('按金额');
  expect(toolbarHtml).not.toContain('transition-all');

  // 本机 0 官方账号时不画空档位切签
  const zeroAcctToolbarHtml = renderToStaticMarkup(
    createElement(QuotaValueToolbar, {
      family: 'gemini',
      onFamilyChange: () => {},
      ownedTiers: [],
      selectedTierKey: 'PRO',
      onSelectTier: () => {},
      isDark: true,
      isLoading: false,
      onRefresh: () => {},
    }),
  );
  expect(zeroAcctToolbarHtml).not.toContain('(当前)');
  expect(zeroAcctToolbarHtml).not.toContain('本机档位');
  expect(zeroAcctToolbarHtml).toContain('var(--studio-tier-pro-accent)');
  expect(zeroAcctToolbarHtml).toContain('#FB923C');
});

test('方案一上半舞台 LocalHero：双翼满额估算、3 段光谱明细、进行中周期、下界标记与空态/Free 仅周重置', () => {
  const tiers = normalizeTierList(sampleReport.families[0]);
  const [freeTier, proTier] = tiers;

  // Pro 双翼：5h 已完成 6 周期 + 周含当前 2 周期且带 lower_bound ≥ + 主卡内统一币种切换器
  const proHeroHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: proTier,
      hasOwnedAccounts: true,
      currency: 'cny',
      onCurrencyChange: () => {},
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(proHeroHtml).toContain('role="radiogroup"');
  expect(proHeroHtml).toContain('我的 Pro 套餐估算');
  expect(proHeroHtml).toContain('Gemini 池');
  expect(proHeroHtml).toContain('5 小时满额');
  expect(proHeroHtml).toContain('6 个周期');
  expect(proHeroHtml).toContain('¥148');
  expect(proHeroHtml).toContain('5280 万 tok');
  expect(proHeroHtml).toContain('输入');
  expect(proHeroHtml).toContain('缓存');
  expect(proHeroHtml).toContain('输出');
  expect(proHeroHtml).toContain('2 个周期 · 含当前');
  expect(proHeroHtml).toContain('约 5.3 个 5 小时');
  expect(proHeroHtml).toContain('≥');
  expect(proHeroHtml).not.toContain('private-owner@gmail.com');
  expect(proHeroHtml).not.toContain('transition-all');

  // 单周期进行中（includes_live_window=true && sample_window_count=1）
  const claudeTiers = normalizeTierList(sampleReport.families[1]);
  const liveOnlyHeroHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'claude',
      tier: claudeTiers[1],
      hasOwnedAccounts: true,
      currency: 'usd',
      cnyRate: 7.2,
      isDark: true,
      isEnglish: false,
    }),
  );
  expect(liveOnlyHeroHtml).toContain('Claude 池');
  expect(liveOnlyHeroHtml).toContain('进行中');
  expect(liveOnlyHeroHtml).not.toContain('data-weekly-five-hour-ratio');

  // Free（five_hour_supported=false）：左翼仅周重置，右翼无估算提示
  const freeHeroHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: freeTier,
      hasOwnedAccounts: true,
      currency: 'cny',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(freeHeroHtml).toContain('无 5 小时额度');
  expect(freeHeroHtml).toContain('走本机网关后自动统计');
  expect(freeHeroHtml).not.toContain('data-weekly-five-hour-ratio');

  expect(
    computeWeeklyToFiveHourRatio({
      fiveHourSupported: true,
      fiveHourCostUsd: 20,
      weeklyCostUsd: 120,
      fiveHourTokens: 10_000_000,
      weeklyTokens: 64_000_000,
    }),
  ).toEqual({
    costRatio: 6,
    costRatioLabel: '6',
    tokenRatio: 6.4,
    tokenRatioLabel: '6.4',
  });
  expect(
    computeWeeklyToFiveHourRatio({
      fiveHourSupported: false,
      fiveHourCostUsd: 20,
      weeklyCostUsd: 120,
    }),
  ).toBeNull();
  expect(
    computeWeeklyToFiveHourRatio({
      fiveHourSupported: true,
      fiveHourCostUsd: 0,
      weeklyCostUsd: 120,
    }),
  ).toBeNull();

  // 无估算但多账号有当前消耗 + 空官方账号通用标题
  const pendingTier = {
    tier_key: 'PRO',
    account_count: 2,
    five_hour_supported: true,
    five_hour: {},
    weekly: {},
    accounts: [
      proTier.accounts[0],
      { ...proTier.accounts[0], account_id: 'acc-pro-2', email: 'second@gmail.com' },
    ],
  };
  const pendingHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: pendingTier,
      hasOwnedAccounts: false,
      currency: 'cny',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(pendingHtml).toContain('本机套餐估算');
  expect(pendingHtml).toContain('2 个账号已记录 ≈ ¥58，继续使用后估算');
  expect(pendingHtml).not.toContain('second@gmail.com');
});

test('周满额等待原因按单号展示，不累加消耗比例、不显示账号信息', () => {
  const render = (...snapshots) => renderToStaticMarkup(createElement(QuotaValueLocalHero, {
    family: 'gemini', currency: 'usd', cnyRate: 7.2, isDark: false, isEnglish: false,
    hasOwnedAccounts: true,
    tier: {
      tier_key: 'PRO', account_count: snapshots.length, five_hour_supported: true,
      five_hour: {}, weekly: {},
      accounts: snapshots.map((current_weekly, i) => ({
        account_id: `private-${i}`, email: `private-${i}@example.org`, current_weekly,
      })),
    },
  }));
  const sample = (reason, percent = 0, required_percent = 0) => ({
    consumed_percent: 22.42, observed_cost_usd: 3.5, observed_tokens: 875_000,
    pending: { reason, percent, required_percent },
  });
  const one = sample('matched_usage', 1.5, 2);
  const html = render(one);
  expect(html).toContain('已记录 ≈ $3.5');
  expect(html).toContain('已用 1.5% / 需 2%');
  expect(html).not.toContain('22.42%');
  expect(html).not.toContain('继续使用后估算');
  const two = render(one, sample('matched_usage', 3, 5));
  expect(two).toContain('2 个账号已记录');
  expect(two).toContain('单号进度 · 已用 1.5% / 需 2%');
  expect(two).not.toContain('private-');
  expect(render(sample('matched_usage', 1.999, 2))).toContain('已用 1.99% / 需 2%');
  expect(render(sample('window_usage', 2.5, 5))).toContain('本周期已用 2.5% / 需 5%');
  expect(render(sample('pricing_coverage', 79.999, 80))).toContain('已计价 79.99% / 需 80%');
  expect(render(sample('quota_change'))).toContain('等待额度刷新');
  expect(render({ ...sample('zero_cost'), observed_cost_usd: 0 })).toContain('当前单价下金额为 0');
  const unmatched = { ...sample('no_matching_logs'), observed_tokens: 0, observed_cost_usd: 0 };
  expect(render(unmatched)).toContain('暂未匹配到本机记录');
  expect(render(unmatched)).not.toContain('0 tok');
  expect(render(unmatched, one)).toContain('已用 1.5% / 需 2%');
});

test('方案一下半舞台 CommunityBenchmarks：4 行标尺、单样本不重叠、本机菱形游标、Free 周参考、深浅色与零隐私', () => {
  const tiers = normalizeTierList(sampleReport.families[0]);

  const fiveHourHtml = renderToStaticMarkup(
    createElement(QuotaValueCommunityBenchmarks, {
      tiers,
      selectedTierKey: 'PRO',
      onSelectTier: () => {},
      windowKey: 'five_hour',
      onWindowKeyChange: () => {},
      communityMeta: sampleCommunityMeta,
      currency: 'cny',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(fiveHourHtml).toContain('社区实测');
  expect(fiveHourHtml).toContain('我的');
  expect(fiveHourHtml).toContain('社区中位');
  expect(fiveHourHtml).toContain('无 5 小时额度');
  expect(fiveHourHtml).toContain('周中位');
  expect(fiveHourHtml).toContain('64 人');
  expect(fiveHourHtml).toContain('当前');
  expect(fiveHourHtml).toContain('我的 ¥148');
  expect(fiveHourHtml).toContain('data-mine-diamond="true"');
  expect(fiveHourHtml).toContain('top-[24px]');
  expect(fiveHourHtml).toContain('最低 ¥105');
  expect(fiveHourHtml).toContain('中位 ¥156');
  expect(fiveHourHtml).toContain('最高 ¥215');
  expect(fiveHourHtml).toContain('¥105 – ¥215');
  // Ultra 20x 单样本不叠放最低/最高，也不显示 ¥3,082 – ¥3,082
  expect(fiveHourHtml).toContain('¥3,082（单样本）');
  expect(fiveHourHtml).not.toContain('¥3,082 – ¥3,082');
  // 零邮箱隐私泄露
  expect(fiveHourHtml).not.toContain('private-owner@gmail.com');
  expect(fiveHourHtml).not.toContain('secret-free@gmail.com');
  expect(fiveHourHtml).not.toContain('transition-all');
  // 标尺动态元素带显式位置/尺寸过渡且遵循减少动态偏好
  expect(fiveHourHtml).toContain('transition-[left,width]');
  expect(fiveHourHtml).toContain('transition-[left,transform]');
  expect(fiveHourHtml).toContain('motion-reduce:transition-none');

  // 切到周额度且深色模式 + 门槛 > 1 时显示积累中 X/Y 人，0 人显示暂无社区数据
  const weeklyDarkHtml = renderToStaticMarkup(
    createElement(QuotaValueCommunityBenchmarks, {
      tiers,
      selectedTierKey: 'PRO',
      onSelectTier: () => {},
      windowKey: 'weekly',
      onWindowKeyChange: () => {},
      communityMeta: { ...sampleCommunityMeta, min_contributors: 5 },
      currency: 'cny',
      cnyRate: 7.2,
      isDark: true,
      isEnglish: false,
    }),
  );
  expect(weeklyDarkHtml).toContain('积累中 2/5 人');
  expect(weeklyDarkHtml).toContain('暂无社区数据');
  expect(weeklyDarkHtml).toContain('我的 ¥780');

  // 所有档位暂无社区数据时收敛为紧凑单行空态，不平铺 4 行重复空白标尺，且隐藏无意义图例
  const emptyTiers = tiers.map((t) => ({
    ...t,
    five_hour: { local: t.five_hour.local },
    weekly: { local: t.weekly.local },
  }));
  const offlineEmptyHtml = renderToStaticMarkup(
    createElement(QuotaValueCommunityBenchmarks, {
      tiers: emptyTiers,
      selectedTierKey: 'PRO',
      onSelectTier: () => {},
      windowKey: 'five_hour',
      onWindowKeyChange: () => {},
      communityMeta: { ...sampleCommunityMeta, available: false, offline_fallback: true },
      currency: 'cny',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(offlineEmptyHtml).toContain('data-community-empty-state="true"');
  expect(offlineEmptyHtml).toContain('社区汇总暂未连上');
  expect(offlineEmptyHtml).not.toContain('社区中位');
  expect(offlineEmptyHtml).not.toContain('区间（最低 / 中位 / 最高）');
});

test('底部极简注脚支持离线轻提示与匿名共享状态展示，无截图水印', () => {
  const defaultOnHtml = renderToStaticMarkup(
    createElement(QuotaValueFooter, {
      communityMeta: { ...sampleCommunityMeta, available: false },
      onShareToggled: async () => {},
      onOpenDataSettings: () => {},
    }),
  );
  expect(defaultOnHtml).toContain('匿名共享：开');

  const footerHtml = renderToStaticMarkup(
    createElement(QuotaValueFooter, {
      communityMeta: { ...sampleCommunityMeta, available: false, share_enabled: false },
      onShareToggled: async () => {},
      onOpenDataSettings: () => {},
    }),
  );
  expect(footerHtml).toContain('明细仅存本机');
  expect(footerHtml).toContain('社区未连上');
  expect(footerHtml).toContain('匿名共享：关');
  expect(footerHtml).toContain('设置');
  expect(footerHtml).not.toContain('套餐额度参考');
});

test('跨页 focusTier 消费后保持选中不被覆盖，挂载静默拉取最新报告', async () => {
  let loadCalls = 0;
  StudioApi.getQuotaValueEstimates = async () => {
    loadCalls += 1;
    return sampleReport;
  };
  useUsageStore.setState({ quotaValueReport: sampleReport });
  useUsageStore.getState().openQuotaValueView({ family: 'gemini', tier: 'FREE' });

  let latest;
  function Harness() {
    latest = useQuotaValueModel();
    return null;
  }

  await renderHook(Harness);
  expect(loadCalls).toBe(1);
  expect(useUsageStore.getState().quotaValueFocusTier).toBeNull();
  expect(latest.selectedTierKey).toBe('FREE');

  await act(async () => {
    latest.setSelectedTierKey('PRO');
  });
  expect(latest.selectedTierKey).toBe('PRO');
  await act(async () => {
    await latest.handleSoftReload();
  });
  expect(latest.selectedTierKey).toBe('PRO');
});

const dec24NoonUtcMs = Date.UTC(2026, 11, 24, 12, 0, 0);
const dec22NoonUtcMs = Date.UTC(2026, 11, 22, 12, 0, 0);

const sampleEvidencesFiveHour = [
  {
    account_id: 'acc-clara',
    email: 'clara@gmail.com',
    source: 'active',
    consumed_percent: 14.2,
    observed_cost_usd: 1.4,
    observed_tokens: 5_790_000,
    projected_full_cost_usd: 1.4 / 0.142,
    projected_full_tokens: 40_770_000,
    request_count: 18,
    observed_at_ms: dec24NoonUtcMs,
  },
  {
    account_id: 'acc-bob',
    email: 'bob.chen@acme.io',
    source: 'sealed',
    consumed_percent: 22,
    observed_cost_usd: 2.4,
    observed_tokens: 8_200_000,
    projected_full_cost_usd: 10.9,
    projected_full_tokens: 37_270_000,
    request_count: 27,
    observed_at_ms: dec24NoonUtcMs,
  },
  {
    account_id: 'acc-clara',
    email: 'clara@gmail.com',
    source: 'sealed',
    consumed_percent: 46,
    observed_cost_usd: 5.1,
    observed_tokens: 16_500_000,
    projected_full_cost_usd: 11.1,
    projected_full_tokens: 35_870_000,
    request_count: 42,
    observed_at_ms: dec22NoonUtcMs,
  },
  {
    account_id: 'acc-deleted-9',
    email: '',
    source: 'sealed',
    consumed_percent: 9,
    observed_cost_usd: 0.9,
    observed_tokens: 3_100_000,
    projected_full_cost_usd: 10.0,
    projected_full_tokens: 34_440_000,
    request_count: 9,
    observed_at_ms: dec22NoonUtcMs,
  },
];

const sampleEvidencesWeekly = [
  {
    account_id: 'acc-clara',
    email: 'clara@gmail.com',
    source: 'cold',
    consumed_percent: 14,
    observed_cost_usd: 1.4,
    observed_tokens: 5_790_000,
    projected_full_cost_usd: 10.0,
    projected_full_tokens: 41_350_000,
    request_count: 15,
    observed_at_ms: dec24NoonUtcMs,
  },
];

test('样本脱敏与汇总计算：邮箱双段打码、同账号共享编号、已移除账号兜底', () => {
  expect(maskSampleEmail('clara@gmail.com')).toBe('c***a@g***.com');
  expect(maskSampleEmail('ab@foo.org')).toBe('a***@f***.org');
  expect(maskSampleEmail('')).toBe('');
  expect(formatSamplePercent(14.2)).toBe('14.2');
  expect(formatSamplePercent(22.0)).toBe('22');
  expect(formatSamplePercent(14.287)).toBe('14.29');

  const summary = summarizeWindowSamples(sampleEvidencesFiveHour);
  expect(summary).not.toBeNull();
  expect(summary?.uniqueAccountCount).toBe(3);
  expect(summary?.sampleCount).toBe(4);
  expect(summary?.minConsumed).toBe(9);
  expect(summary?.maxConsumed).toBe(46);

  const rows = buildSampleDisplayRows(sampleEvidencesFiveHour);
  expect(rows.map((r) => r.accountIndex)).toEqual([1, 2, 1, 3]);
  expect(rows[0].maskedEmail).toBe('c***a@g***.com');
  expect(rows[0].source).toBe('active');
  expect(rows[1].source).toBe('sealed');
  expect(rows[1].shortDate).toBe('12-24');
  expect(rows[3].isRemovedAccount).toBe(true);
  expect(rows[3].maskedEmail).toBe('');
});

test('样本弹窗入口：1 条 / 2~3 条 / >3 条摘要文案准确且零邮箱泄露', () => {
  const proBase = normalizeTierList(sampleReport.families[0])[1];

  // 左翼 4 条样本（>3 条显示区间与样本条数），右翼 1 条样本
  const tierWithSamples = {
    ...proBase,
    five_hour: {
      ...proBase.five_hour,
      local: { ...proBase.five_hour.local, samples: sampleEvidencesFiveHour },
    },
    weekly: {
      ...proBase.weekly,
      local: { ...proBase.weekly.local, samples: sampleEvidencesWeekly },
    },
  };

  const collapsedHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: tierWithSamples,
      hasOwnedAccounts: true,
      currency: 'usd',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  // > 3 条样本：显示账号数、消耗区间、样本条数、实耗
  expect(collapsedHtml).toContain('3 个账号 · 已耗 9%–46% · 4 条 · 实耗 ≈ $9.8');
  // 1 条样本：显示 1 个账号 · 已耗 14% · 实耗 ≈ $1.4
  expect(collapsedHtml).toContain('1 个账号 · 已耗 14% · 实耗 ≈ $1.4');
  expect(collapsedHtml).toContain('明细');
  // 默认收起态不渲染展开区，且绝不泄露任何邮箱（连脱敏邮箱也不出现）
  expect(collapsedHtml).not.toContain('role="dialog"');
  expect(collapsedHtml).not.toContain('clara@gmail.com');
  expect(collapsedHtml).not.toContain('bob.chen@acme.io');
  expect(collapsedHtml).not.toContain('c***a@g***.com');
  expect(collapsedHtml).not.toContain('transition-all');

  // 2 条样本：清晰列出各样本消耗百分比（14.2% / 22%）
  const twoSamplesTier = {
    ...proBase,
    five_hour: {
      ...proBase.five_hour,
      local: { ...proBase.five_hour.local, samples: sampleEvidencesFiveHour.slice(0, 2) },
    },
    weekly: {
      ...proBase.weekly,
      local: { ...proBase.weekly.local, samples: [] },
    },
  };
  const twoSamplesHtml = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: twoSamplesTier,
      hasOwnedAccounts: true,
      currency: 'usd',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(twoSamplesHtml).toContain('2 个账号 · 已耗 14.2% / 22% · 实耗 ≈ $3.8');
});

const sampleProps = {
  contextLabel: 'Pro · Gemini', windowKey: 'five_hour', currency: 'usd', cnyRate: 7.2,
  isDark: false, isEnglish: false, samples: sampleEvidencesFiveHour,
};

// 只替换需要真实 DOM 的 Portal，保留标准弹窗的标题、内容和关闭按钮。
function renderSampleDialog(element) {
  const portal = spyOn(backdrop, 'StudioModalBackdrop').mockImplementation(({ children }) => children);
  try {
    return renderToStaticMarkup(element);
  } finally {
    portal.mockRestore();
  }
}

test('样本入口打开独立弹窗，关闭后还原主页面，切换周期显示各自的样本', async () => {
  let strip;
  function Harness(props) {
    strip = QuotaValueSampleSummaryStrip(props);
    return null;
  }
  for (const [windowKey, samples, title] of [
    ['five_hour', sampleEvidencesFiveHour, '5 小时明细'],
    ['weekly', sampleEvidencesWeekly, '周额度明细'],
  ]) {
    await renderHook(Harness, { ...sampleProps, windowKey, samples });
    const [button, closed] = strip.props.children;
    expect(button.props['aria-haspopup']).toBe('dialog');
    expect(button.props['aria-expanded']).toBeUndefined();
    expect(closed).toBe(false);
    await act(async () => button.props.onClick());
    const dialog = strip.props.children[1];
    const html = renderSampleDialog(dialog);
    expect(html).toContain('role="dialog"');
    expect(html).toContain('aria-modal="true"');
    expect(html).toContain(`Pro · Gemini · ${title}`);
    expect(html).not.toContain('加权中位数');
    expect(html).not.toContain('账号 #1');
    expect(html).not.toContain('初估');
    expect(html).not.toContain('clara@gmail.com');
    expect(html).toContain('c***a@g***.com');
    if (windowKey === 'five_hour') {
      expect(html).toContain('4 条 · 3 个账号');
      expect(html).toContain('已移除账号');
      expect(html).toContain('14.2%');
      expect(html).toContain('579 万');
      expect(html).toContain('$1.40');
      expect(html).toContain('$9.86');
      expect(html).toContain('4077 万');
    } else {
      expect(html).toContain('1 条 · 1 个账号');
      expect(html).not.toContain('已移除账号');
    }
    await act(async () => dialog.props.onDismiss());
    expect(strip.props.children[1]).toBe(false);
  }
});

test('样本弹窗默认脱敏。全局隐私模式强制隐藏，解除后不自动恢复明文', async () => {
  let element;
  function Harness() {
    element = QuotaValueSampleDialog({
      ...sampleProps, title: '5 小时明细', summary: summarizeWindowSamples(sampleProps.samples), onDismiss() {},
    });
    return null;
  }
  await renderHook(Harness);
  const getToggle = () => element.props.headerAccessory.props.children;
  expect(renderSampleDialog(element)).not.toContain('bob.chen@acme.io');
  await act(async () => getToggle().props.onClick());
  expect(renderSampleDialog(element)).toContain('bob.chen@acme.io');
  await act(async () => usePrivacyStore.setState({ isPrivacyMode: true }));
  expect(getToggle().props.disabled).toBe(true);
  expect(renderSampleDialog(element)).not.toContain('bob.chen@acme.io');
  await act(async () => usePrivacyStore.setState({ isPrivacyMode: false }));
  expect(renderSampleDialog(element)).not.toContain('bob.chen@acme.io');
});

test('样本超过 12 条时账号、金额、比例和明细使用同一批数据', () => {
  const samples = Array.from({ length: 14 }, (_, idx) => ({
    ...sampleEvidencesFiveHour[0], account_id: `a-${idx}`, observed_cost_usd: 1,
    consumed_percent: idx === 13 ? 95.5 : 29, cost_lower_bound: idx === 13,
  }));
  const summary = summarizeWindowSamples(samples);
  expect(summary.uniqueAccountCount).toBe(14);
  expect(summary.totalObservedCostUsd).toBe(14);
  expect(summary.costLowerBound).toBe(true);
  expect(summary.maxConsumed).toBe(95.5);
  const html = renderSampleDialog(createElement(QuotaValueSampleDialog, {
    ...sampleProps, samples, summary, title: '周额度明细', onDismiss() {},
  }));
  expect(html).toContain('14 条 · 14 个账号');
  expect(html).toContain('≥');
  expect((html.match(/data-sample-row="true"/g) ?? []).length).toBe(14);
});

test('消耗模型与推理等级：上半屏双翼与弹窗样本明细均清晰展示模型、推理档位与占比', () => {
  const proBase = normalizeTierList(sampleReport.families[0])[1];
  const modelsWithReasoning = [
    { model_id: 'gemini-4-neon', display_name: 'Gemini Neon', reasoning_level: 'x_high', share_ratio: 0.62, estimated_cost_usd: 12.8, estimated_tokens: 32_000_000 },
    { model_id: 'gemini-4-carbon', display_name: 'Gemini Carbon', reasoning_level: 'high', share_ratio: 0.24, estimated_cost_usd: 4.9, estimated_tokens: 14_000_000 },
    { model_id: 'gemini-4-neon', display_name: 'Gemini Neon', reasoning_level: 'medium', share_ratio: 0.09, estimated_cost_usd: 1.8, estimated_tokens: 4_800_000 },
    { model_id: 'gemini-3.5-flash-lite', display_name: 'Gemini 3.5 Flash Lite', reasoning_level: '', share_ratio: 0.05, estimated_cost_usd: 0.5, estimated_tokens: 2_000_000 },
  ];
  const sampleWithModels = [
    {
      ...sampleEvidencesFiveHour[0],
      models: modelsWithReasoning.slice(0, 2),
    },
  ];
  const tierWithModels = {
    ...proBase,
    five_hour: {
      ...proBase.five_hour,
      local: {
        ...proBase.five_hour.local,
        model_mix: modelsWithReasoning,
        samples: sampleWithModels,
      },
    },
  };

  const html = renderToStaticMarkup(
    createElement(QuotaValueLocalHero, {
      family: 'gemini',
      tier: tierWithModels,
      hasOwnedAccounts: true,
      currency: 'usd',
      cnyRate: 7.2,
      isDark: false,
      isEnglish: false,
    }),
  );
  expect(html).toContain('data-hero-model-mix="true"');
  expect(html).toContain('Gemini Neon');
  expect(html).toContain('XHigh');
  expect(html).toContain('62%');
  expect(html).toContain('Gemini Carbon');
  expect(html).toContain('High');
  expect(html).toContain('24%');
  expect(html).toContain('Medium');
  expect(html).toContain('共 4 个');
  expect(html).not.toContain('data-sample-row-models="true"');
  const detail = renderSampleDialog(createElement(QuotaValueSampleDialog, {
    ...sampleProps, samples: sampleWithModels, summary: summarizeWindowSamples(sampleWithModels),
    title: '5 小时样本明细', onDismiss() {},
  }));
  expect(detail).toContain('data-sample-row-models="true"');
  expect(detail).toContain('XHigh');
  expect(detail).toContain('Gemini Carbon');
  expect(detail).not.toContain('clara@gmail.com');
  expect(html).not.toContain('clara@gmail.com');
  expect(html).not.toContain('transition-all');
});

test('顶栏套餐额度直达入口：按当前池提取实测金额，支持跨池回退、无数据兜底与零隐私', () => {
  const geminiSummary = summarizeQuotaValueEntry({
    report: sampleReport,
    family: 'gemini',
    currency: 'cny',
  });
  expect(geminiSummary).toEqual({
    family: 'gemini',
    tierKey: 'PRO',
    fiveHourCostText: '¥148',
    weeklyCostText: '¥780',
  });

  // 当前池无估算且允许回退时，自动命中另一池已有估算
  const emptyGeminiReport = {
    ...sampleReport,
    families: [
      { family: 'gemini', tiers: [] },
      sampleReport.families[1],
    ],
  };
  const fallbackSummary = summarizeQuotaValueEntry({
    report: emptyGeminiReport,
    family: 'gemini',
    allowFamilyFallback: true,
    currency: 'usd',
  });
  expect(fallbackSummary).toEqual({
    family: 'claude',
    tierKey: 'PRO',
    fiveHourCostText: '$25',
    weeklyCostText: null,
  });

  // 有数据时展示 5h 与周估算且不泄露邮箱、不用 transition-all
  const readyHtml = renderToStaticMarkup(
    createElement(QuotaValueEntryPill, {
      family: 'gemini',
      report: sampleReport,
      currency: 'cny',
      isDark: false,
      onClick: () => {},
    }),
  );
  expect(readyHtml).toContain('data-quota-value-entry="true"');
  expect(readyHtml).toContain('套餐额度统计');
  expect(readyHtml).toContain('Pro');
  expect(readyHtml).toContain('5h ≈¥148');
  expect(readyHtml).toContain('周 ≈¥780');
  expect(readyHtml).not.toContain('private-owner@gmail.com');
  expect(readyHtml).not.toContain('transition-all');

  // 无数据时显示清晰 5h/周满额提示
  const emptyHtml = renderToStaticMarkup(
    createElement(QuotaValueEntryPill, {
      family: 'gemini',
      report: null,
      currency: 'cny',
      label: '查看套餐额度',
      isDark: true,
      onClick: () => {},
    }),
  );
  expect(emptyHtml).toContain('查看套餐额度');
  expect(emptyHtml).toContain('5h / 周满额');
  expect(emptyHtml).not.toContain('transition-all');
});
