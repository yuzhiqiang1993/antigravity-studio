import React from 'react';
import { StudioTierBadge } from '../ui/StudioTierBadge';
import { StudioTooltip } from '../ui/StudioTooltip';
import { resolveAccountTierBadge } from '../../domain/quota/tierBadgeStyle';
import { useAccountStore } from '../../stores/useAccountStore';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import { useTranslation } from '../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';

export interface ResolvedAccountTierBadgeProps {
  accountId?: string | null;
  email?: string | null;
  account?: AccountInfo | null;
  snapshot?: AccountQuotaSnapshot | null;
  size?: 'xs' | 'sm' | 'md';
  showTooltip?: boolean;
  isDark?: boolean;
  className?: string;
}

/**
 * 跨模块通用的账号等级徽章组件：
 * - 优先按传入 account / snapshot 渲染，否则通过细粒度 Zustand selector 仅订阅目标账号与快照；
 * - 未匹配到本地官方账号或缺失层级信息时静默返回 null，避免误给第三方服务商或已删账号贴标签；
 * - 100% 复用账号模块的 resolveAccountTierBadge 与 StudioTierBadge 视觉规则。
 */
export const ResolvedAccountTierBadge: React.FC<ResolvedAccountTierBadgeProps> = ({
  accountId,
  email,
  account: directAccount,
  snapshot: directSnapshot,
  size = 'xs',
  showTooltip = false,
  isDark: explicitDark,
  className,
}) => {
  const { t } = useTranslation();
  const themeDark = useIsDarkTheme();
  const isDark = explicitDark ?? themeDark;

  const storeAccount = useAccountStore((state) => {
    if (directAccount) return directAccount;
    const id = accountId?.trim();
    if (id) {
      const matched = state.accounts.find((item) => item.id === id);
      if (matched) return matched;
    }
    const normalizedEmail = email?.trim().toLowerCase();
    if (!normalizedEmail) return undefined;
    return state.accounts.find(
      (item) => item.profile?.email?.trim().toLowerCase() === normalizedEmail,
    );
  });

  const resolvedAccount = directAccount ?? storeAccount;
  const storeSnapshot = useAccountStore((state) =>
    directSnapshot !== undefined
      ? directSnapshot
      : resolvedAccount
        ? state.quotas[resolvedAccount.id]
        : undefined,
  );

  if (!resolvedAccount) return null;
  const snapshot = directSnapshot !== undefined ? directSnapshot : storeSnapshot;
  if (!snapshot && !resolvedAccount.profile?.tier) return null;

  const badge = resolveAccountTierBadge(
    snapshot,
    resolvedAccount.profile?.tier,
    isDark,
    resolvedAccount.ultra_tier,
  );
  const tooltip = badge.tooltipKey ? t(badge.tooltipKey) : undefined;
  const pill = (
    <StudioTierBadge
      tier={badge.tier}
      label={t(badge.labelKey)}
      style={badge.style}
      size={size}
      title={tooltip}
      className={className}
    />
  );

  if (showTooltip && tooltip) {
    return (
      <StudioTooltip text={tooltip} position="above">
        {pill}
      </StudioTooltip>
    );
  }
  return pill;
};
