import type { DispatchAccountAvailability } from '../../types/ipc';
import {
  MODEL_DISPATCH_BASE_STRATEGIES,
  type ModelDispatchBaseStrategy,
} from '../../utils/accountPoolStrategy.ts';
import type { AccountPoolRelayConfig } from './types.ts';
import { modelSeriesKey } from './dispatchModelIdentity.ts';
export * from './dispatchModelIdentity.ts';
export * from './dispatchModelSeries.ts';

function normalizeBaseStrategy(raw: unknown): ModelDispatchBaseStrategy | null {
  const normalized = String(raw ?? '').trim().toUpperCase();
  for (const s of MODEL_DISPATCH_BASE_STRATEGIES) {
    if (normalized === s) return s;
  }
  return null;
}

export function resolveCorePoolStrategy(
  cfg:
    | {
      strategy?: string | null;
      model_dispatch_fallback_strategy?: string | null;
    }
    | null
    | undefined,
): ModelDispatchBaseStrategy {
  const direct = normalizeBaseStrategy(cfg?.strategy);
  if (direct) return direct;
  return normalizeBaseStrategy(cfg?.model_dispatch_fallback_strategy) ?? 'FAILOVER_RELAY';
}

export function resolveModelDispatchEnabled(
  cfg:
    | {
      model_dispatch_enabled?: boolean | null;
      strategy?: string | null;
    }
    | null
    | undefined,
): boolean {
  if (Boolean(cfg?.model_dispatch_enabled)) return true;
  return String(cfg?.strategy ?? '').trim().toUpperCase() === 'MODEL_DISPATCH';
}

export function resolveModelPriorityFallback(
  cfg: Pick<AccountPoolRelayConfig, 'model_priority_fallback'> | null | undefined,
): boolean {
  return cfg?.model_priority_fallback !== false;
}

/**
 * 1:1 对齐后端 `AccountPoolRelayConfig.HasModelDispatchRules`：至少为一个模型配置了优先账号即有效。
 */
export function hasModelDispatchRules(
  cfg:
    | Pick<AccountPoolRelayConfig, 'model_preferred_accounts'>
    | null
    | undefined,
): boolean {
  if (!cfg?.model_preferred_accounts) return false;
  for (const [rawModel, list] of Object.entries(cfg.model_preferred_accounts)) {
    if (!modelSeriesKey(rawModel) || !Array.isArray(list)) continue;
    if (list.some((id) => String(id ?? '').trim() !== '')) {
      return true;
    }
  }
  return false;
}

export function normalizeModelPreferredAccountsMap(
  src: Record<string, string[]> | undefined,
): Record<string, string[]> {
  if (!src) return {};
  const merged = new Map<string, Set<string>>();
  for (const [rawModel, rawAccounts] of Object.entries(src)) {
    const key = modelSeriesKey(rawModel);
    if (!key || !Array.isArray(rawAccounts)) continue;
    let seen = merged.get(key);
    for (const rawAccount of rawAccounts) {
      const accId = String(rawAccount ?? '').trim();
      if (!accId) continue;
      if (!seen) {
        seen = new Set<string>();
        merged.set(key, seen);
      }
      seen.add(accId);
    }
  }
  const out: Record<string, string[]> = {};
  for (const [key, set] of merged.entries()) {
    if (set.size > 0) {
      out[key] = Array.from(set);
    }
  }
  return out;
}

/** 将「模型 -> 优先账号列表」反转为「账号 ID -> 优先承担的模型系列列表」，用于账号卡片展示。 */
export function buildPreferredModelsByAccountMap(
  preferredByModel: Record<string, string[]> | undefined,
): Record<string, string[]> {
  const normalized = normalizeModelPreferredAccountsMap(preferredByModel);
  const byAccount = new Map<string, string[]>();
  for (const [seriesKey, accountIds] of Object.entries(normalized)) {
    for (const accId of accountIds) {
      const list = byAccount.get(accId);
      if (list) {
        list.push(seriesKey);
      } else {
        byAccount.set(accId, [seriesKey]);
      }
    }
  }
  const out: Record<string, string[]> = {};
  for (const [accId, list] of byAccount.entries()) {
    out[accId] = list;
  }
  return out;
}

export type DispatchAccountUnavailableReason =
  | 'excluded'
  | 'invalid_credential'
  | 'forbidden'
  | 'error'
  | 'rate_limited'
  | 'model_unsupported'
  | 'quota_exhausted';

const KNOWN_UNAVAILABLE_REASONS = new Set<DispatchAccountUnavailableReason>([
  'excluded',
  'invalid_credential',
  'forbidden',
  'error',
  'rate_limited',
  'model_unsupported',
  'quota_exhausted',
]);

/**
 * 纯查表读取后端 `EvaluateModelDispatch` 返回的权威不可用原因码（前端不再镜像后端准入规则）。
 * 若草稿刚勾选排除某账号且异步评估尚未返回，优先即时响应草稿的 excludedIDs。
 */
export function resolveBackendDispatchUnavailableReason(
  availabilityBySeries: Record<string, Record<string, DispatchAccountAvailability>> | null | undefined,
  seriesKey: string,
  accountId: string,
  excludedIDs?: Set<string>,
): DispatchAccountUnavailableReason | null {
  if (excludedIDs?.has(accountId)) {
    return 'excluded';
  }
  const entry = availabilityBySeries?.[seriesKey]?.[accountId];
  if (!entry || entry.available) {
    return null;
  }
  const code = String(entry.reason_code || '').trim() as DispatchAccountUnavailableReason;
  return KNOWN_UNAVAILABLE_REASONS.has(code) ? code : 'model_unsupported';
}
