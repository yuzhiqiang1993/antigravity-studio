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
import { isCredentialFailureMessage } from './credentialFailure.ts';

export type ResolvedTier = 'FREE' | 'PRO' | 'ULTRA' | 'ENTERPRISE';

/** Ultra 套餐倍率档位（99 刀 5x / 199 刀 20x）。 */
export type UltraTier = '5x' | '20x';

/** 用户可提交的 Ultra 档位偏好（空串表示恢复按快照自动识别）。 */
export type UltraTierPreference = UltraTier | '';

/** Ultra 档位生效来源：手动标记、快照自动推断或默认回退。 */
export type UltraTierSource = 'manual' | 'inferred' | 'default';

export interface ResolvedUltraTier {
  tier: UltraTier;
  multiplier: 5 | 20;
  source: UltraTierSource;
}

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
  if (
    tierId === 'g1-pro-tier' ||
    tierId.includes('pro') ||
    tierId.includes('premium') ||
    tierName.includes('google ai pro') ||
    tierName.includes('ai premium')
  ) {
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
  if (current && current !== 'FREE') return current;

  // 当 paidTier 缺失或仅携带产品基础层级（currentTierId=free-tier）时，
  // 尊重后端快照已确认的付费计划判定（tier / isPro）。
  const legacy = String(snapshot.tier || '').trim().toUpperCase();
  if (legacy === 'ULTRA' || legacy === 'ENTERPRISE' || legacy === 'PRO') {
    return legacy as ResolvedTier;
  }
  if (snapshot.isPro === true) return 'PRO';

  return current ?? 'FREE';
}

/** 是否具备付费计划证据（Pro / Ultra / Enterprise）。 */
export function isPaidTier(tier: ResolvedTier | null | undefined): boolean {
  return tier === 'PRO' || tier === 'ULTRA' || tier === 'ENTERPRISE';
}

/** 规范化用户手动标记的 Ultra 档位。 */
export function normalizeUltraTier(raw?: string | null): UltraTier | null {
  const normalized = String(raw || '').trim().toLowerCase();
  if (normalized === '5x') return '5x';
  if (normalized === '20x') return '20x';
  return null;
}

/**
 * 从配额快照的订阅层级 ID / 名称自动推断 Ultra 档位：
 * - 含 lite 或 5x（如 g1-ultra-lite-tier）判为 5x；
 * - 含标准 Ultra ID（如 g1-ultra-tier、ultra-tier）或显式 20x 判为 20x；
 * - 缺少可区分线索时返回 null，交由调用方回退默认 5x。
 */
export function inferUltraTierFromSnapshot(snapshot?: TierEvidence | null): UltraTier | null {
  if (!snapshot) return null;
  const ids = [snapshot.paidTierId, snapshot.currentTierId]
    .map((v) => String(v || '').trim().toLowerCase())
    .filter(Boolean);
  for (const id of ids) {
    if (!id.includes('ultra')) continue;
    if (id.includes('lite') || id.includes('5x')) return '5x';
    return '20x';
  }
  const names = [snapshot.paidTierName, snapshot.tierName]
    .map((v) => String(v || '').trim().toLowerCase())
    .filter(Boolean);
  for (const name of names) {
    if (!name.includes('ultra')) continue;
    if (name.includes('lite') || name.includes('5x')) return '5x';
    if (name.includes('20x')) return '20x';
  }
  return null;
}

/** 解析 Ultra 账号的最终生效倍率档位：手动标记优先 > 快照 paidTierId 自动推断 > 默认 5x。 */
export function resolveUltraTier(
  snapshot?: TierEvidence | null,
  manualUltraTier?: string | null,
): ResolvedUltraTier {
  const manual = normalizeUltraTier(manualUltraTier);
  if (manual) {
    return { tier: manual, multiplier: manual === '20x' ? 20 : 5, source: 'manual' };
  }
  const inferred = inferUltraTierFromSnapshot(snapshot);
  if (inferred) {
    return { tier: inferred, multiplier: inferred === '20x' ? 20 : 5, source: 'inferred' };
  }
  return { tier: '5x', multiplier: 5, source: 'default' };
}

/**
 * 计算账号在号池额度聚合中的容量倍率（以 Pro = 1× 为基准）：
 * - Free：0.25× Pro（Pro 为 Free 的 4 倍，且 Free 仅周重置）；
 * - Pro / Enterprise：1× Pro；
 * - Ultra 5×（$99）：5× Pro；
 * - Ultra 20×（$199）：20× Pro。
 */
export function resolveAccountQuotaWeight(
  snapshot?: TierEvidence | null,
  fallbackTier?: string | null,
  manualUltraTier?: string | null,
): number {
  const resolved = resolveAccountTier(snapshot);
  const rawFallback = String(fallbackTier || '').trim().toUpperCase();
  const effectiveTier: ResolvedTier =
    resolved ??
    (rawFallback === 'ULTRA'
      ? 'ULTRA'
      : rawFallback === 'ENTERPRISE'
        ? 'ENTERPRISE'
        : rawFallback === 'PRO'
          ? 'PRO'
          : 'FREE');
  if (effectiveTier === 'ULTRA') {
    return resolveUltraTier(snapshot, manualUltraTier).multiplier;
  }
  if (effectiveTier === 'FREE') {
    return 0.25;
  }
  return 1;
}

/** 账号筛选分组：三档订阅 + 不可用 + 未拉取。 */
export type TierGroup = 'ULTRA' | 'PRO' | 'FREE' | 'UNAVAILABLE' | 'UNKNOWN';

/** 界面筛选值：全部、账号池或订阅分组。 */
export type TierFilterValue = TierGroup | 'ALL' | 'POOL';

/** 分组所需的额外证据字段（still 结构兼容 AccountQuotaSnapshot）。 */
export interface TierGroupEvidence extends TierEvidence {
  isForbidden?: boolean | null;
  errorMessage?: string | null;
  groups?: unknown[] | null;
  models?: unknown[] | null;
}

/**
 * 把账号归入「Ultra / Pro / Free / 不可用 / 未拉取」。
 *
 * 不可用的判定范围（任一命中）：
 * 1. 凭据失效（401 / EXPIRED）；
 * 2. 快照被标记 forbidden（403：无许可、地区不支持、安全验证等）；
 * 3. 既没有层级字段、也没有任何配额数据——上游没给出可用的层级。
 *
 * 还没有配额快照的新账号返回 UNKNOWN，与「不可用」区分开。
 */
export function resolveTierGroup(
  snapshot?: TierGroupEvidence | null,
  accountStatus?: string | null
): TierGroup {
  const normalizedStatus = String(accountStatus || '').trim().toUpperCase();
  if (normalizedStatus === 'EXPIRED' || normalizedStatus === 'ERROR') return 'UNAVAILABLE';
  if (!snapshot) return 'UNKNOWN';

  if (isCredentialFailureMessage(snapshot.errorMessage)) return 'UNAVAILABLE';
  if (snapshot.isForbidden) return 'UNAVAILABLE';

  const legacyTier = String(snapshot.tier || '').trim().toUpperCase();
  const hasTierEvidence = Boolean(
    String(snapshot.paidTierId || '').trim() ||
      String(snapshot.currentTierId || '').trim() ||
      legacyTier === 'PRO' ||
      legacyTier === 'ULTRA' ||
      legacyTier === 'ENTERPRISE' ||
      snapshot.isPro === true
  );
  const hasQuotaData = (snapshot.groups?.length ?? 0) > 0 || (snapshot.models?.length ?? 0) > 0;
  if (!hasTierEvidence && !hasQuotaData) return 'UNAVAILABLE';

  const tier = resolveAccountTier(snapshot);
  // 企业版同属付费档，筛选时归入 Pro。
  if (tier === 'ENTERPRISE') return 'PRO';
  return tier ?? 'UNAVAILABLE';
}
