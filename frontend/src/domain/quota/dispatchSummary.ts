import type { AccountInfo, AccountQuotaSnapshot, ModelQuotaInfo } from '../../types';
import { representativeQuotaWindows } from './quotaBuckets.ts';
import { normalizedDisplayGroups } from './types.ts';

interface DispatchLabels {
  credentialExpired: string;
  forbidden403: string;
  pendingFetch: string;
  fiveHourPrefix: string;
  weeklyPrefix: string;
  fetchError: string;
}

// 托盘保留旧版整数口径，真实正余量至少显示 1%，历史 percentage 仍按整数四舍五入。
function formatSlotPercent(slot: ModelQuotaInfo): number {
  if (slot.isExhausted) return 0;
  if (typeof slot.remainingFraction === 'number' && Number.isFinite(slot.remainingFraction)) {
    const clamped = Math.max(0, Math.min(1, slot.remainingFraction));
    const pct = Math.round(clamped * 100);
    return pct === 0 && clamped > 0 ? 1 : pct;
  }
  if (typeof slot.percentage === 'number' && Number.isFinite(slot.percentage)) {
    return Math.round(Math.max(0, Math.min(100, slot.percentage)));
  }
  return 0;
}

interface QuotaSummaryDisplay {
  text: string;
  tone: 'error' | 'warn' | 'muted' | 'normal';
}

export function buildAccountQuotaDisplay(
  acc: AccountInfo,
  quotaSnap: AccountQuotaSnapshot | undefined,
  copy: { dispatch: DispatchLabels },
): QuotaSummaryDisplay {
  const isClaudeRep =
    acc.gemini_status === 'RESTRICTED' && acc.claude_status !== 'RESTRICTED';
  const repFamily = isClaudeRep ? 'claude' : 'gemini';

  if (
    acc.has_usable_credential === false ||
    String(acc.status || '').trim().toUpperCase() === 'EXPIRED'
  ) {
    return { text: copy.dispatch.credentialExpired, tone: 'error' };
  }

  const isForbidden = Boolean(
    quotaSnap?.isForbidden ||
      (quotaSnap as { is_forbidden?: boolean } | undefined)?.is_forbidden,
  );
  if (isForbidden) {
    return { text: copy.dispatch.forbidden403, tone: 'error' };
  }

  if (!quotaSnap) {
    return { text: copy.dispatch.pendingFetch, tone: 'muted' };
  }

  const { fiveHour, weekly } = representativeQuotaWindows(normalizedDisplayGroups(quotaSnap), repFamily);

  const parts: string[] = [];
  let minPct = 100;
  for (const [slot, prefix] of [[fiveHour, copy.dispatch.fiveHourPrefix], [weekly, copy.dispatch.weeklyPrefix]] as const) {
    if (!slot) continue;
    const pct = formatSlotPercent(slot);
    minPct = Math.min(minPct, pct);
    parts.push(prefix + ' ' + pct + '%');
  }

  if (parts.length === 0) {
    return {
      text: quotaSnap.isError ? copy.dispatch.fetchError : '—',
      tone: quotaSnap.isError ? 'warn' : 'muted',
    };
  }

  return {
    text: parts.join(' · '),
    tone: minPct <= 5 ? 'error' : minPct <= 15 ? 'warn' : 'normal',
  };
}
