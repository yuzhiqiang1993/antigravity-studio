import { dictionaryFor, translateMessage } from '../../i18n/lookup.ts';
import type { I18nDictionary } from '../../i18n/types.ts';
import type { ModelPricingOverride, PricingCatalogCandidate } from '../../types/ipc';

export interface ModelPricingTarget {
  title: string;
  modelId: string;
  targetKey: string;
  responseKey?: string;
  matchedKey?: string;
  overrideKey?: string;
}

/** 格式化单价数字（美元/百万 Token），保留精度同时去除末尾多余 0。 */
function formatPricingRateNumber(value: number): string {
  if (!Number.isFinite(value) || value < 0) return '0';
  if (value === 0) return '0';
  return Number(value.toFixed(6)).toString();
}

/** 根据模型 ID / 展示名生成目录检索初始关键词（优先保留模型本体词元，剔除中转前缀与推理档位后缀）。 */
export function derivePricingSearchHint(modelId: string, displayName?: string): string {
  const source = (modelId || displayName || '').trim();
  if (!source) return '';
  const leaf = source.includes('/') ? source.slice(source.lastIndexOf('/') + 1) : source;
  let cleaned = leaf
    .replace(/^models\//i, '')
    .replace(/^byok-/i, '')
    .replace(/^sn-/i, '')
    .replace(/-[0-9a-f]{8}(?:-(?:high|medium|low|xhigh|max|minimal|off))?$/i, '')
    .replace(/-(?:high|medium|low|x-?high|max|minimal|thinking|tiered|disabled|default)$/i, '')
    .replace(/\s*\([^)]*\)\s*$/g, '')
    .trim();
  if (!cleaned) cleaned = leaf;
  return cleaned;
}

/** 从候选条目拆出 5 项单价字符串，供「填入自定义单价」使用。 */
export function candidateToCustomDraft(candidate: PricingCatalogCandidate): {
  input: string;
  output: string;
  cacheRead: string;
  cacheWrite: string;
  reasoning: string;
} {
  return {
    input: candidate.has_input ? formatPricingRateNumber(candidate.input) : '',
    output: candidate.has_output ? formatPricingRateNumber(candidate.output) : '',
    cacheRead: candidate.has_cache_read ? formatPricingRateNumber(candidate.cache_read) : '',
    cacheWrite: candidate.has_cache_write ? formatPricingRateNumber(candidate.cache_write) : '',
    reasoning:
      candidate.has_reasoning && !candidate.reasoning_from_output
        ? formatPricingRateNumber(candidate.reasoning)
        : '',
  };
}

/** 提炼计费覆盖规则的短标签摘要，用于设置页与排行卡片提示。 */
export function summarizePricingOverride(override: ModelPricingOverride, language: string): string {
  if (override.mode === 'free') return dictionaryFor(language).usagePricingRuleFreeSummary;
  if (override.mode === 'alias') {
    return translateMessage(language, 'usagePricingRuleAliasSummary', { key: override.alias_key || '' });
  }
  return pricingRateSummary(override, language) || dictionaryFor(language).usagePricingBadgeCustom;
}

export function pricingRateSummary(rates: Pick<ModelPricingOverride, 'input' | 'output' | 'cache_read'>, language: string) {
  const s = dictionaryFor(language);
  const parts: string[] = [];
  if (rates.input !== undefined) parts.push(`${s.topologyTickerInput} $${formatPricingRateNumber(rates.input)}`);
  if (rates.output !== undefined) parts.push(`${s.topologyTickerOutput} $${formatPricingRateNumber(rates.output)}`);
  if (rates.cache_read !== undefined) parts.push(`${s.topologyTickerCache} $${formatPricingRateNumber(rates.cache_read)}`);
  return parts.join(' · ');
}

/** 剥离 provider_config_id/ 前缀得到人类可读的模型标识（若不含 / 则原样返回）。 */
export function stripProviderScopePrefix(key: string): string {
  const idx = key.indexOf('/');
  return idx >= 0 ? key.slice(idx + 1) : key;
}

export type OverrideMode = 'alias' | 'custom' | 'free';

export type Rates = ReturnType<typeof candidateToCustomDraft>;
export type PricingDraft = { mode: OverrideMode; selectedAliasKey: string; searchQuery: string; rates: Rates };

export function pricingDraft(target: ModelPricingTarget, override?: ModelPricingOverride): PricingDraft {
  const rate = (v?: number) => v === undefined ? '' : formatPricingRateNumber(v);
  return {
    mode: override?.mode === 'free' || override?.mode === 'custom' ? override.mode : 'alias',
    selectedAliasKey: override ? override.alias_key || '' : target.matchedKey || '',
    searchQuery: override?.alias_key || derivePricingSearchHint(target.modelId, target.title),
    rates: {
      input: rate(override?.input),
      output: rate(override?.output),
      cacheRead: rate(override?.cache_read),
      cacheWrite: rate(override?.cache_write),
      reasoning: rate(override?.reasoning),
    },
  };
}

export function pricingPayload({ mode, selectedAliasKey, rates }: PricingDraft, s: I18nDictionary): ModelPricingOverride | string {
  if (mode === 'free') return { mode };
  if (mode === 'alias') {
    const key = selectedAliasKey.trim();
    return key ? { mode, alias_key: key } : s.usagePricingValidationAliasRequired;
  }
  const fields = {
    input: rates.input,
    output: rates.output,
    cache_read: rates.cacheRead,
    cache_write: rates.cacheWrite,
    reasoning: rates.reasoning,
  };
  const payload: ModelPricingOverride = { mode };
  let hasRate = false;
  for (const key of Object.keys(fields) as (keyof typeof fields)[]) {
    const raw = fields[key].trim();
    if (!raw) continue;
    const value = Number(raw);
    if (!Number.isFinite(value) || value < 0) return s.usagePricingValidationNegative;
    payload[key] = value;
    hasRate = true;
  }
  return hasRate ? payload : s.usagePricingValidationCustomRequired;
}
