import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
import { argonQuotaDisplay, isArgonQuota, standardQuotaGroups } from '../../domain/quota/argonQuota.ts';
import { accountCapabilities, type SchedulingGroup } from '../../domain/quota/modelCapabilities.ts';
import { isSnapshotCredentialExpired, isSnapshotNetworkError, type AccountCardUiModel } from '../../domain/quota/types.ts';

export interface AccountModelAvailability {
  state: 'active' | 'available' | 'unavailable' | 'unknown' | 'error';
  reason: 'using' | 'available' | 'exhausted' | 'disabled' | 'unknown' | 'account-error';
}

function quotaAvailability(buckets: ModelQuotaInfo[], nowSeconds: number): AccountModelAvailability {
  if (buckets.length === 0 || !Number.isFinite(nowSeconds)) return { state: 'unknown', reason: 'unknown' };
  const states = buckets.map((bucket) => {
    const reset = bucket.resetTimeEpochSeconds ?? (bucket.resetTimeIso ? Date.parse(bucket.resetTimeIso) / 1000 : undefined);
    if (!['5h', 'weekly', 'daily'].includes(bucket.window) ||
        !Number.isFinite(bucket.percentage) || bucket.percentage < 0 || bucket.percentage > 100 ||
        !Number.isFinite(bucket.remainingFraction) || bucket.remainingFraction < 0 || bucket.remainingFraction > 1 ||
        (reset !== undefined && (!Number.isFinite(reset) || reset <= nowSeconds))) return 'unknown';
    return bucket.isExhausted || bucket.remainingFraction === 0 ? 'exhausted' : 'available';
  });
  // A stale/malformed window cannot prove either a healthy balance or exhaustion.
  if (states.includes('unknown')) return { state: 'unknown', reason: 'unknown' };
  if (states.includes('exhausted')) return { state: 'unavailable', reason: 'exhausted' };
  return { state: 'available', reason: 'available' };
}

/** Snapshot availability only: no historical screening statuses, scheduling thresholds or cooldown inference. */
export function resolveAccountModelAvailability(
  account: AccountCardUiModel,
  snapshot: AccountQuotaSnapshot | null | undefined,
  group: SchedulingGroup,
  active: boolean,
  nowSeconds = Date.now() / 1000,
): AccountModelAvailability {
  if (active) return { state: 'active', reason: 'using' };
  // ERROR also covers transport and persistence failures; require explicit account-level evidence.
  const lastErr =
    account.lastErrorMessage ||
    (account as unknown as { last_error_message?: string | null }).last_error_message ||
    '';
  const bannedAccount = /\b(?:account|service|project) (?:banned|disabled|suspended|revoked)|tos_violation|terms of service|violation of terms\b/i;
  const confirmedAccountError = account.status === 'ERROR' &&
    (/\b401\b|unauthorized|invalid_grant|token (?:expired|revoked)|Token 已失效/i.test(lastErr) ||
      bannedAccount.test(lastErr));
  // isForbidden is account-wide (including license/region rejection), not a model denial.
  // A bare 403/forbidden message without that flag cannot establish account-wide failure.
  if (account.has_usable_credential !== true || account.status === 'EXPIRED' || isSnapshotCredentialExpired(snapshot) || confirmedAccountError ||
      (snapshot?.isError && bannedAccount.test(snapshot.errorMessage || '')) ||
      (snapshot?.isForbidden && !isSnapshotNetworkError(snapshot))) {
    return { state: 'error', reason: 'account-error' };
  }

  if (!snapshot || snapshot.isError || snapshot.isForbidden || account.status === 'ERROR') {
    return { state: 'unknown', reason: 'unknown' };
  }

  if (group === 'gemini-argon') {
    const permission = accountCapabilities(snapshot).argon;
    const display = argonQuotaDisplay(snapshot);
    if (permission === 'disabled' || display?.state === 'disabled') return { state: 'unavailable', reason: 'disabled' };
    if (permission !== 'supported') return { state: 'unknown', reason: 'unknown' };
    if (display?.state === 'independent' && display.weekly) return quotaAvailability([display.weekly], nowSeconds);
    if (display?.state !== 'shared') return { state: 'unknown', reason: 'unknown' };
    return quotaAvailability(standardQuotaGroups(snapshot.groups || [])
      .filter((entry) => entry.family.toLowerCase() === 'gemini').flatMap((entry) => entry.buckets), nowSeconds);
  }

  const models = (snapshot.models || []).filter((model) => !isArgonQuota(model) &&
    (model.family ? model.family.toLowerCase() === group : model.id.toLowerCase().includes(group)));
  if (models.some((model) => model.disabled && model.id.toLowerCase() === `${group}-disabled`) ||
      (models.length > 0 && models.every((model) => model.disabled))) {
    return { state: 'unavailable', reason: 'disabled' };
  }
  // Use real summary windows, or legacy model windows only when there is no summary at all.
  // normalizedDisplayGroups intentionally synthesizes display windows, so is unsuitable here.
  const buckets = (snapshot.groups || []).length > 0
    ? standardQuotaGroups(snapshot.groups).filter((entry) => entry.family.toLowerCase() === group).flatMap((entry) => entry.buckets)
    : models.filter((model) => !model.disabled);
  return quotaAvailability(buckets, nowSeconds);
}
