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
export function formatPricingRateNumber(value: number): string {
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
export function summarizePricingOverride(
  override: ModelPricingOverride,
  labels: {
    aliasSummary: string;
    freeSummary: string;
    customSummary: string;
  },
): string {
  if (override.mode === 'free') {
    return labels.freeSummary;
  }
  if (override.mode === 'alias') {
    return labels.aliasSummary.replace('$key', override.alias_key || '');
  }
  const parts: string[] = [];
  if (override.input !== undefined) parts.push(`In $${formatPricingRateNumber(override.input)}`);
  if (override.output !== undefined) parts.push(`Out $${formatPricingRateNumber(override.output)}`);
  if (override.cache_read !== undefined) parts.push(`Cache $${formatPricingRateNumber(override.cache_read)}`);
  return parts.length > 0 ? parts.join(' · ') : labels.customSummary;
}

/** 剥离 provider_config_id/ 前缀得到人类可读的模型标识（若不含 / 则原样返回）。 */
export function stripProviderScopePrefix(key: string): string {
  const idx = key.indexOf('/');
  return idx >= 0 ? key.slice(idx + 1) : key;
}
