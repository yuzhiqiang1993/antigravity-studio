import React, { useState } from 'react';
import type { AccountQuotaSnapshot } from '../../../types';
import { StudioMarqueeBorder } from '../../../components/ui/StudioMarqueeBorder';
import type {
  AccountCardActions,
  AccountCardState,
  AccountAnomaly,
  AccountCardUiModel,
} from '../../../domain/quota/types';
import {
  DEFAULT_ACCOUNT_CARD_VIEW_CONFIG,
  type AccountCardViewConfig,
} from '../../../domain/quota/cardViewConfig';
import { useAccountCardViewModel } from '../cards/useAccountCardViewModel';
import { AccountCardFooter } from '../cards/AccountCardFooter';
import { AccountCardBody } from '../cards/AccountCardBody';

interface AccountCardProps {
  account: AccountCardUiModel;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  state: AccountCardState;
  actions: AccountCardActions;
  anomaly: AccountAnomaly | null;
  onOpenAnomaly: () => void;
  isDark: boolean;
  viewConfig?: AccountCardViewConfig;
}

function renderCardTopSheen(
  isServingNow: boolean,
  isHealthyUltra: boolean,
  isUltra20x: boolean,
  isCompact: boolean,
  isDark: boolean,
  primaryColor: string,
) {
  if (isServingNow) {
    return (
      <div
        className="pointer-events-none absolute inset-0 rounded-2xl transition-opacity"
        style={{
          background: `linear-gradient(to bottom, color-mix(in srgb, ${primaryColor} ${
            isDark ? 8 : 5
          }%, transparent), transparent 60%)`,
        }}
      />
    );
  }
  if (!isHealthyUltra) return null;
  const accentVar = isUltra20x
    ? 'var(--studio-tier-ultra-20x-accent)'
    : 'var(--studio-tier-ultra-accent)';
  return (
    <div
      aria-hidden="true"
      className={`pointer-events-none absolute inset-0 overflow-hidden ${
        isCompact ? 'rounded-xl' : 'rounded-2xl'
      }`}
    >
      <div
        className="h-[1.5px] w-full"
        style={{
          background: `linear-gradient(90deg, transparent 6%, color-mix(in srgb, ${accentVar} ${
            isUltra20x ? 82 : 72
          }%, transparent) 50%, transparent 94%)`,
        }}
      />
      <div
        className="h-9 w-full"
        style={{
          background: isDark
            ? `linear-gradient(180deg, color-mix(in srgb, ${accentVar} ${isUltra20x ? 12 : 9}%, transparent) 0%, transparent 100%)`
            : `linear-gradient(180deg, color-mix(in srgb, ${accentVar} ${isUltra20x ? 8 : 6}%, transparent) 0%, transparent 100%)`,
        }}
      />
    </div>
  );
}

function AccountCardFrame({ vm, isCompact, menuOpen, children }: {
  vm: ReturnType<typeof useAccountCardViewModel>;
  isCompact: boolean;
  menuOpen: boolean;
  children: React.ReactNode;
}) {
  const { isDark } = vm;
  const isHealthyUltra =
    vm.tierBadge?.tier === 'ULTRA' && !vm.isSuspended && !vm.isAuthFailed;
  const isUltra20x = isHealthyUltra && vm.tierBadge?.ultraTier === '20x';
  const ultraAccentVar = isUltra20x
    ? 'var(--studio-tier-ultra-20x-accent)'
    : 'var(--studio-tier-ultra-accent)';

  return (
    <StudioMarqueeBorder
      enabled={vm.isServingNow}
      fallbackBorderOnReducedMotion
      cornerRadius={isCompact ? 12 : 16}
      primaryColor={vm.primaryColor}
      beamRatio={0.48}
      className={`group/card relative flex ${
        isCompact ? 'h-full min-h-[112px]' : 'h-full'
      } w-full flex-col ${
        isCompact ? 'rounded-xl' : 'rounded-2xl'
      } border transition-[border-color,box-shadow,background-color] duration-200 ease-out select-none ${
        menuOpen ? 'z-30' : 'z-0 hover:z-20 focus-within:z-20'
      } ${
        vm.isServingNow
          ? 'hover:shadow-[0_6px_22px_-4px_color-mix(in_srgb,var(--marquee-primary)_26%,transparent)]'
          : isUltra20x
            ? isDark
              ? 'shadow-[0_2px_16px_-3px_rgba(168,85,247,0.22)] hover:shadow-[0_8px_24px_-4px_rgba(168,85,247,0.34)]'
              : 'shadow-[0_2px_14px_-2px_rgba(124,58,237,0.16),0_1px_2px_rgba(15,23,42,0.05)] hover:shadow-[0_8px_24px_-4px_rgba(124,58,237,0.26),0_2px_6px_rgba(15,23,42,0.06)]'
            : isHealthyUltra
              ? isDark
                ? 'shadow-[0_2px_14px_-3px_rgba(245,158,11,0.16)] hover:shadow-[0_8px_22px_-4px_rgba(245,158,11,0.28)]'
                : 'shadow-[0_2px_12px_-2px_rgba(180,120,24,0.14),0_1px_2px_rgba(15,23,42,0.05)] hover:shadow-[0_8px_22px_-4px_rgba(180,120,24,0.22),0_2px_6px_rgba(15,23,42,0.06)]'
              : vm.isAnomaly
                ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_72%,transparent)] shadow-[0_1px_2px_rgba(15,23,42,0.04)] hover:border-[var(--md-sys-color-outline)] hover:shadow-[0_6px_16px_-4px_rgba(15,23,42,0.1)]'
                : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] shadow-[0_1px_2px_rgba(15,23,42,0.05),0_4px_10px_-2px_rgba(15,23,42,0.07)] hover:border-[var(--md-sys-color-outline)] hover:shadow-[0_8px_20px_-4px_rgba(15,23,42,0.13),0_2px_6px_rgba(15,23,42,0.06)]'
      }`}
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container)',
        borderColor: vm.isServingNow
          ? `color-mix(in srgb, ${vm.primaryColor} 45%, transparent)`
          : vm.isSuspended
            ? `color-mix(in srgb, var(--studio-status-error) ${isDark ? 36 : 24}%, var(--md-sys-color-outline-variant))`
            : isHealthyUltra
              ? `color-mix(in srgb, ${ultraAccentVar} ${isDark ? 46 : 56}%, transparent)`
              : undefined,
        boxShadow: vm.isServingNow
          ? `0 4px 16px color-mix(in srgb, ${vm.primaryColor} 18%, transparent)`
          : undefined,
      }}
    >
      {renderCardTopSheen(vm.isServingNow, isHealthyUltra, isUltra20x, isCompact, isDark, vm.primaryColor)}
      {children}
    </StudioMarqueeBorder>
  );
}

/**
 * Antigravity Studio 账号卡片入口外壳。
 * 统一消费配置驱动的 `AccountCardBody` 与 `AccountCardFooter`，切换显示项零卸载闪烁。
 */
const AccountCardComponent: React.FC<AccountCardProps> = ({
  account,
  quotaSnapshot,
  state,
  actions,
  anomaly,
  onOpenAnomaly,
  isDark,
  viewConfig = DEFAULT_ACCOUNT_CARD_VIEW_CONFIG,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const vm = useAccountCardViewModel({
    account,
    quotaSnapshot,
    state,
    actions,
    anomaly,
    isDark,
  });

  const isCompact = viewConfig.density === 'compact';

  return (
    <AccountCardFrame vm={vm} isCompact={isCompact} menuOpen={menuOpen}>
      <div
        data-account-card-id={account.id}
        className="relative flex flex-1 flex-col"
      >
        <div
          className={
            isCompact
              ? 'flex w-full flex-1 flex-col gap-1.5 px-3 py-2.5'
              : 'flex w-full flex-1 flex-col gap-2 px-4 py-3.5'
          }
        >
          <AccountCardBody
            vm={vm}
            state={state}
            actions={actions}
            viewConfig={viewConfig}
            onOpenAnomaly={onOpenAnomaly}
          />
          <AccountCardFooter
            vm={vm}
            state={state}
            actions={actions}
            compact={isCompact}
            viewConfig={viewConfig}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
          />
        </div>
      </div>
    </AccountCardFrame>
  );
};

export const AccountCard = React.memo(AccountCardComponent);
