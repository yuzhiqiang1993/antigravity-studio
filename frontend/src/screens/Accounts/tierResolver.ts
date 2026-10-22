/**
 * 账号订阅层级解析（纯函数，便于回归测试）。
 *
 * 上游 `loadCodeAssist` 的层级语义：
 * - `currentTier.id`：产品当前层级（free-tier / standard-tier），付费用户也可能仍是 free-tier；
 * - `paidTier.id`：当前生效的付费计划（g1-pro-tier = Google AI Pro），这才是订阅判据；
 * - 所有层级的 `name` 都可能叫 "Antigravity"，不能用名称判断套餐。
 *
 * 契约：
 * 1. 没有任何配额快照时不显示层级徽章（返回 null）；
 * 2. 有快照时以快照为准，绝不回退账号资料里的静态猜测；
 * 3. 快照里没有付费计划证据时视为 Free。
 */
export type ResolvedTier = 'FREE' | 'PRO' | 'ULTRA' | 'ENTERPRISE';

/** 解析所需的快照证据字段（结构兼容 AccountQuotaSnapshot）。 */
export interface TierEvidence {
  paidTierId?: string | null;
  paidTierName?: string | null;
  currentTierId?: string | null;
  tierName?: string | null;
  tier?: string | null;
  isPro?: boolean;
}

function tierFromEvidence(id?: string | null, name?: string | null): ResolvedTier | null {
  const tierId = String(id || '').trim().toLowerCase();
  const tierName = String(name || '').trim().toLowerCase();
  if (tierId.includes('ultra') || tierName.includes('ultra')) return 'ULTRA';
  if (tierId.includes('enterprise') || tierName.includes('enterprise')) return 'ENTERPRISE';
  if (tierId === 'g1-pro-tier' || tierId.includes('pro') || tierName.includes('google ai pro')) {
    return 'PRO';
  }
  if (tierId === 'free-tier' || tierName.includes('starter') || tierName.includes('free')) {
    return 'FREE';
  }
  // 需要付费许可的 standard / basic 层级。
  if (tierId.includes('standard') || tierId.includes('basic')) return 'PRO';
  return null;
}

/**
 * 从配额快照解析订阅层级。
 *
 * @returns 层级；无快照时返回 null（表示「未知」，调用方应不显示徽章）。
 */
export function resolveAccountTier(snapshot?: TierEvidence | null): ResolvedTier | null {
  if (!snapshot) return null;

  const paid = tierFromEvidence(snapshot.paidTierId, snapshot.paidTierName);
  if (paid) return paid;

  const current = tierFromEvidence(snapshot.currentTierId, snapshot.tierName);
  if (current) return current;

  // 兼容旧快照：仅当后端已判定为付费时才采信。
  const legacy = String(snapshot.tier || '').trim().toUpperCase();
  if (legacy === 'ULTRA' || legacy === 'ENTERPRISE' || legacy === 'PRO') {
    return legacy as ResolvedTier;
  }
  if (snapshot.isPro === true) return 'PRO';

  return 'FREE';
}

/** 是否具备付费计划证据（Pro / Ultra / Enterprise）。 */
export function isPaidTier(tier: ResolvedTier | null | undefined): boolean {
  return tier === 'PRO' || tier === 'ULTRA' || tier === 'ENTERPRISE';
}
