import type {
  QuotaValueModelShare,
  QuotaWindowSampleEvidence,
} from '../../types/ipc';

export interface WindowSampleSummary {
  sampleCount: number;
  uniqueAccountCount: number;
  consumedPercents: readonly number[];
  minConsumed: number;
  maxConsumed: number;
  costLowerBound: boolean;
  totalObservedCostUsd: number;
  totalObservedTokens: number;
}

export interface QuotaSampleDisplayRow {
  key: string;
  accountIndex: number;
  rawEmail: string;
  maskedEmail: string;
  isRemovedAccount: boolean;
  source: string;
  costLowerBound: boolean;
  shortDate: string;
  consumedPercent: number;
  consumedPercentText: string;
  observedCostUsd: number;
  observedTokens: number;
  projectedFullCostUsd: number;
  projectedFullTokens: number;
  requestCount: number;
  models: readonly QuotaValueModelShare[];
}

function clampSamplePercent(value: number): number {
  if (!Number.isFinite(value)) return 0;
  return Math.max(0, Math.min(100, value));
}

function nonNegativeNumber(value: number): number {
  return Number.isFinite(value) ? Math.max(0, value) : 0;
}

/**
 * 严格脱敏样本邮箱（同时打码用户名与域名，避免截图暴露个人或企业域名）。
 * 示例：clara@gmail.com -> c***a@g***.com；空值返回空串以走「已移除账号」兜底。
 */
export function maskSampleEmail(email: string | null | undefined): string {
  const trimmed = String(email ?? '').trim();
  if (!trimmed) return '';
  const atIndex = trimmed.indexOf('@');
  if (atIndex <= 0 || atIndex >= trimmed.length - 1) return '***';

  const local = trimmed.slice(0, atIndex);
  const domain = trimmed.slice(atIndex + 1);

  const maskedLocal =
    local.length >= 3
      ? `${local[0]}***${local[local.length - 1]}`
      : `${local[0]}***`;

  const lastDot = domain.lastIndexOf('.');
  let maskedDomain: string;
  if (lastDot > 0 && lastDot < domain.length - 1) {
    const host = domain.slice(0, lastDot);
    const tld = domain.slice(lastDot);
    maskedDomain = `${host[0]}***${tld}`;
  } else {
    maskedDomain = domain.length > 0 ? `${domain[0]}***` : '***';
  }

  return `${maskedLocal}@${maskedDomain}`;
}

/** 额度变化单位已经是百分数。 */
export function formatSamplePercent(percent: number): string {
  return String(Math.round(clampSamplePercent(percent) * 100) / 100);
}

/** 已封存样本简洁日期（MM-DD），无有效时间戳时返回空串。 */
export function formatSampleShortDate(observedAtMs: number): string {
  if (!Number.isFinite(observedAtMs) || observedAtMs <= 0) return '';
  const date = new Date(observedAtMs);
  if (Number.isNaN(date.getTime())) return '';
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${month}-${day}`;
}

function resolveAccountIdentityKey(
  sample: QuotaWindowSampleEvidence,
  index: number,
): string {
  const accountId = String(sample.account_id ?? '').trim();
  if (accountId) return `id:${accountId}`;
  const email = String(sample.email ?? '').trim().toLowerCase();
  if (email) return `email:${email}`;
  return `anon:${index}`;
}

/** 计算收起态摘要条所需的纯数值统计（零邮箱信息）。 */
export function summarizeWindowSamples(
  samples?: readonly QuotaWindowSampleEvidence[] | null,
): WindowSampleSummary | null {
  if (!samples || samples.length === 0) return null;
  const accountSet = new Set<string>();
  const consumedPercents: number[] = [];
  let costLowerBound = false;
  let totalObservedCostUsd = 0;
  let totalObservedTokens = 0;

  for (const [i, item] of samples.entries()) {
    accountSet.add(resolveAccountIdentityKey(item, i));
    consumedPercents.push(clampSamplePercent(item.consumed_percent));
    costLowerBound ||= Boolean(item.cost_lower_bound);
    totalObservedCostUsd += nonNegativeNumber(item.observed_cost_usd);
    totalObservedTokens += nonNegativeNumber(item.observed_tokens);
  }

  return {
    sampleCount: samples.length,
    uniqueAccountCount: accountSet.size,
    consumedPercents,
    minConsumed: Math.min(...consumedPercents),
    maxConsumed: Math.max(...consumedPercents),
    costLowerBound,
    totalObservedCostUsd,
    totalObservedTokens,
  };
}

/** 将样本数组整理为展开明细行，同一 account_id 共享稳定编号 #1 / #2。 */
export function buildSampleDisplayRows(
  samples?: readonly QuotaWindowSampleEvidence[] | null,
): QuotaSampleDisplayRow[] {
  if (!samples || samples.length === 0) return [];
  const accountIndexMap = new Map<string, number>();

  return samples.map((item, idx) => {
    const identityKey = resolveAccountIdentityKey(item, idx);
    let accountIndex = accountIndexMap.get(identityKey);
    if (accountIndex === undefined) {
      accountIndex = accountIndexMap.size + 1;
      accountIndexMap.set(identityKey, accountIndex);
    }

    const rawEmail = String(item.email ?? '').trim();
    const isRemovedAccount = rawEmail.length === 0;
    const consumedPercent = clampSamplePercent(item.consumed_percent);

    return {
      key: `${identityKey}-${item.source}-${item.observed_at_ms}-${idx}`,
      accountIndex,
      rawEmail,
      maskedEmail: isRemovedAccount ? '' : maskSampleEmail(rawEmail),
      isRemovedAccount,
      source: item.source,
      costLowerBound: Boolean(item.cost_lower_bound),
      shortDate: formatSampleShortDate(item.observed_at_ms),
      consumedPercent,
      consumedPercentText: formatSamplePercent(consumedPercent),
      observedCostUsd: nonNegativeNumber(item.observed_cost_usd),
      observedTokens: nonNegativeNumber(item.observed_tokens),
      projectedFullCostUsd: nonNegativeNumber(item.projected_full_cost_usd),
      projectedFullTokens: nonNegativeNumber(item.projected_full_tokens),
      requestCount: Math.max(0, Math.floor(nonNegativeNumber(item.request_count))),
      models: item.models ?? [],
    };
  });
}
