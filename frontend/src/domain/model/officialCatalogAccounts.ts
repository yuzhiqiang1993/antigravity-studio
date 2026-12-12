import type { I18nDictionary } from '../../i18n/types.ts';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { displayMaskedEmail } from '../../utils/privacy.ts';
import { resolveAccountAnomaly, type AccountAnomalyKind } from '../quota/accountAnomaly.ts';
import { sortAccountsByTier } from '../quota/tierBadgeStyle.ts';
import { toUiModel } from '../quota/types.ts';
import { fillTemplate } from '../../i18n/interpolate.ts';

export type OfficialCatalogAccountStatusTone = 'error' | 'warning';

export interface OfficialCatalogAccountAvailability {
  available: boolean;
  selectable: boolean;
  anomalyKind: AccountAnomalyKind | null;
  statusLabel: string | null;
  statusTone: OfficialCatalogAccountStatusTone | null;
  statusTooltip: string | null;
}

export interface OfficialCatalogAccountOptionItem {
  value: string;
  label: string;
  description?: string;
  accountId?: string;
  showBadgeInMenu?: boolean;
  disabled?: boolean;
  statusLabel?: string;
  statusTone?: OfficialCatalogAccountStatusTone;
  title?: string;
  dividerBefore?: boolean;
  sectionLabel?: string;
}

export interface BuildOfficialCatalogAccountOptionsParams {
  accounts: readonly AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot | undefined>;
  currentEmail?: string | null;
  selectedAccountID: string;
  isPrivacyMode: boolean;
  s: I18nDictionary;
}

const ERROR_TONE_ANOMALIES = new Set<AccountAnomalyKind>(['suspended', 'no_license', 'region']);

/**
 * 判定账号在「模型管理 → 官方默认 → 使用账号」选择器中的可用性与状态徽章。
 * 复用 Accounts 卡片异常诊断规则；凭据不可用即使仅有普通同步错误也按过期禁用，
 * 而仅有临时同步失败且凭据仍可用的账号允许点击重试。
 */
export function resolveOfficialCatalogAccountAvailability(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  s: I18nDictionary,
): OfficialCatalogAccountAvailability {
  const anomaly = resolveAccountAnomaly(toUiModel(account), snapshot, s);
  const credentialMissing = account.has_usable_credential === false;

  if ((!anomaly && credentialMissing) || (anomaly?.kind === 'error' && credentialMissing)) {
    return {
      available: false,
      selectable: false,
      anomalyKind: 'expired',
      statusLabel: s.accountsBadgeExpired,
      statusTone: 'warning',
      statusTooltip: s.accountsAnomalyExpiredSummary,
    };
  }

  if (!anomaly) {
    return {
      available: true,
      selectable: true,
      anomalyKind: null,
      statusLabel: null,
      statusTone: null,
      statusTooltip: null,
    };
  }

  return {
    available: false,
    selectable: anomaly.kind === 'error',
    anomalyKind: anomaly.kind,
    statusLabel: anomaly.badgeLabel,
    statusTone: ERROR_TONE_ANOMALIES.has(anomaly.kind) ? 'error' : 'warning',
    statusTooltip: anomaly.summary || anomaly.title,
  };
}

/**
 * 构建官方模型目录的账号选择器选项列表：
 * 1. 「当前应用」固定置顶且始终可选（若命中本地异常账号则同步附带状态标记）；
 * 2. 健康账号按订阅等级排序留在上方可用区；
 * 3. 不可用账号沉底归入「不可用 (N)」分区，临时同步失败排在确认不可用之前且仍可点击重试。
 */
export function buildOfficialCatalogAccountOptions({
  accounts,
  quotas,
  currentEmail,
  selectedAccountID,
  isPrivacyMode,
  s,
}: BuildOfficialCatalogAccountOptionsParams): OfficialCatalogAccountOptionItem[] {
  const normalizedEmail = String(currentEmail || '').trim().toLowerCase();
  const hostMatchedAccount = normalizedEmail
    ? accounts.find((account) => account.profile.email.trim().toLowerCase() === normalizedEmail)
    : undefined;
  const hostAvailability = hostMatchedAccount
    ? resolveOfficialCatalogAccountAvailability(hostMatchedAccount, quotas[hostMatchedAccount.id], s)
    : null;

  const availableItems: OfficialCatalogAccountOptionItem[] = [];
  const retryableUnavailable: OfficialCatalogAccountOptionItem[] = [];
  const disabledUnavailable: OfficialCatalogAccountOptionItem[] = [];

  for (const account of sortAccountsByTier(accounts, quotas)) {
    const availability = resolveOfficialCatalogAccountAvailability(account, quotas[account.id], s);
    const label = displayMaskedEmail(account.profile.email, isPrivacyMode);
    if (availability.available) {
      availableItems.push({
        value: account.id,
        label,
        accountId: account.id,
        showBadgeInMenu: true,
      });
      continue;
    }

    const item: OfficialCatalogAccountOptionItem = {
      value: account.id,
      label,
      accountId: account.id,
      showBadgeInMenu: true,
      disabled: !availability.selectable,
      statusLabel: availability.statusLabel ?? undefined,
      statusTone: availability.statusTone ?? undefined,
      title: availability.statusTooltip ?? undefined,
    };
    if (availability.selectable) {
      retryableUnavailable.push(item);
    } else {
      disabledUnavailable.push(item);
    }
  }

  const unavailableItems = [...retryableUnavailable, ...disabledUnavailable];
  if (unavailableItems.length > 0) {
    unavailableItems[0] = {
      ...unavailableItems[0],
      dividerBefore: true,
      sectionLabel: fillTemplate(s.modelsOfficialAccountUnavailableSection, {
        count: unavailableItems.length,
      }),
    };
  }

  const currentHostOption: OfficialCatalogAccountOptionItem = {
    value: '',
    label: `${s.modelsOfficialAccountCurrent} · ${displayMaskedEmail(
      normalizedEmail,
      isPrivacyMode,
      s.modelsOfficialAccountNotLoggedIn,
    )}${normalizedEmail && !hostMatchedAccount ? ` · ${s.modelsOfficialAccountNotImported}` : ''}`,
    description: s.modelsOfficialAccountFollowHost,
    accountId: hostMatchedAccount?.id,
    showBadgeInMenu: false,
    ...(hostAvailability && !hostAvailability.available
      ? {
          statusLabel: hostAvailability.statusLabel ?? undefined,
          statusTone: hostAvailability.statusTone ?? undefined,
          title: hostAvailability.statusTooltip ?? undefined,
        }
      : {}),
  };

  const hasSelectedAccount = selectedAccountID
    ? accounts.some((account) => account.id === selectedAccountID)
    : true;

  return [
    currentHostOption,
    ...availableItems,
    ...unavailableItems,
    ...(!hasSelectedAccount
      ? [{ value: selectedAccountID, label: s.modelsOfficialAccountMissing, dividerBefore: true }]
      : []),
  ];
}
