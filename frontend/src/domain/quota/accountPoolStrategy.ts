import { dictionaryFor } from '../../i18n/lookup.ts';

export const ACCOUNT_POOL_STRATEGIES = [
  'FAILOVER_RELAY',
  'RESET_FIRST',
  'STICKY_SESSION',
  'ROUND_ROBIN',
] as const;

export type AccountPoolRelayStrategy = (typeof ACCOUNT_POOL_STRATEGIES)[number];

export type AccountServingStrategy = AccountPoolRelayStrategy;

export const DEFAULT_ACCOUNT_POOL_STRATEGY: AccountPoolRelayStrategy = 'FAILOVER_RELAY';

export function canonicalAccountPoolStrategy(raw: unknown): string {
  const value = String(raw ?? '').trim().toUpperCase();
  return value === 'SWRR' ? 'ROUND_ROBIN' : value;
}

export function normalizeAccountPoolStrategy(raw: unknown): AccountPoolRelayStrategy {
  const value = canonicalAccountPoolStrategy(raw);
  return (ACCOUNT_POOL_STRATEGIES as readonly string[]).includes(value)
    ? (value as AccountPoolRelayStrategy)
    : DEFAULT_ACCOUNT_POOL_STRATEGY;
}

// 兼容后端返回的中文策略名，匹配值不能随界面翻译变化。
const STRATEGY_LABELS = {
  FAILOVER_RELAY: { legacyName: '故障转移', key: 'accountsPoolStrategyRelay' },
  RESET_FIRST: { legacyName: '重置优先', key: 'accountsPoolStrategyResetFirst' },
  STICKY_SESSION: { legacyName: '粘性会话', key: 'accountsPoolStrategySticky' },
  ROUND_ROBIN: { legacyName: '负载均衡', key: 'accountsPoolStrategyRoundRobin' },
} as const;

type StrategyLabelKey = (typeof STRATEGY_LABELS)[AccountServingStrategy]['key'];

/** 缺省显示系统默认策略；未知枚举原样显示，不修改配置。 */
export function accountPoolStrategyLabel(
  strategy: string | null | undefined,
  t?: (key: StrategyLabelKey) => string,
  language?: string,
): string {
  const value = strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY;
  const key = canonicalAccountPoolStrategy(value);
  const entry = Object.prototype.hasOwnProperty.call(STRATEGY_LABELS, key)
    ? STRATEGY_LABELS[key as AccountServingStrategy]
    : Object.values(STRATEGY_LABELS).find((item) => item.legacyName === value.trim());
  if (!entry) return value;
  return t ? t(entry.key) : dictionaryFor(language)[entry.key];
}
