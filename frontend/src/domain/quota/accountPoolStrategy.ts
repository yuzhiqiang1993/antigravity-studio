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

const STRATEGY_LABELS = {
  FAILOVER_RELAY: { label: '故障转移', english: 'Failover', key: 'accountsPoolStrategyRelay' },
  RESET_FIRST: { label: '重置优先', english: 'Reset First', key: 'accountsPoolStrategyResetFirst' },
  STICKY_SESSION: { label: '粘性会话', english: 'Sticky Session', key: 'accountsPoolStrategySticky' },
  ROUND_ROBIN: { label: '负载均衡', english: 'Round Robin', key: 'accountsPoolStrategyRoundRobin' },
} as const;

type StrategyLabelKey = (typeof STRATEGY_LABELS)[AccountServingStrategy]['key'];

/** 缺省显示系统默认策略；未知枚举原样显示，不修改配置。 */
export function accountPoolStrategyLabel(
  strategy: string | null | undefined,
  t?: (key: StrategyLabelKey) => string,
  language = 'zh-CN',
): string {
  const value = strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY;
  const key = canonicalAccountPoolStrategy(value);
  const entry = Object.prototype.hasOwnProperty.call(STRATEGY_LABELS, key)
    ? STRATEGY_LABELS[key as AccountServingStrategy]
    : Object.values(STRATEGY_LABELS).find((item) => item.label === value.trim());
  return entry ? (t ? t(entry.key) : language === 'en-US' ? entry.english : entry.label) : value;
}
