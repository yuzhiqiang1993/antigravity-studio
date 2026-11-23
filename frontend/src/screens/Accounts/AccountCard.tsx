import React, { useState } from 'react';
import type { AccountQuotaSnapshot } from '../../types';
import { StudioMarqueeBorder } from '../../components/StudioMarqueeBorder';
import type {
  AccountCardActions,
  AccountCardState,
  AccountAnomaly,
  AccountCardUiModel,
} from '../../domain/quota/types';
import { useAccountCardViewModel } from './cards/useAccountCardViewModel';
import { AccountFullCardBody } from './cards/AccountFullCardBody';
import { AccountCompactCardBody } from './cards/AccountCompactCardBody';

export { AccountCardMenu } from './cards/AccountCardMenu';

export interface AccountCardProps {
  account: AccountCardUiModel;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  state: AccountCardState;
  actions: AccountCardActions;
  anomaly: AccountAnomaly | null;
  onOpenAnomaly: () => void;
  isDark: boolean;
  isCompact?: boolean;
}

function renderCardTopSheen(
  isServingNow: boolean,
  isHealthyUltra: boolean,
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
          background: isDark
            ? 'linear-gradient(90deg, transparent 6%, rgba(251, 191, 36, 0.72) 50%, transparent 94%)'
            : 'linear-gradient(90deg, transparent 6%, rgba(217, 154, 38, 0.72) 50%, transparent 94%)',
        }}
      />
      <div
        className="h-9 w-full"
        style={{
          background: isDark
            ? 'linear-gradient(180deg, rgba(245, 158, 11, 0.09) 0%, transparent 100%)'
            : 'linear-gradient(180deg, rgba(245, 158, 11, 0.06) 0%, transparent 100%)',
        }}
      />
    </div>
  );
}

/**
 * Antigravity Studio 账号卡片入口外壳（2,149 行巨型组件已按职责拆解至 `./cards/*`）。
 * 常规与精简双视图共享统一的 ViewModel 与活跃流光边框。
 */
const AccountCardComponent: React.FC<AccountCardProps> = ({
  account,
  quotaSnapshot,
  state,
  actions,
  anomaly,
  onOpenAnomaly,
  isDark,
  isCompact = false,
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

  const isHealthyUltra =
    vm.tier === 'ULTRA' && !vm.isSuspended && !vm.isAuthFailed;

  return (
    <StudioMarqueeBorder
      enabled={vm.isServingNow}
      dualComet={vm.beamCount === 2}
      fallbackBorderOnReducedMotion
      cornerRadius={isCompact ? 12 : 16}
      primaryColor={vm.primaryColor}
      secondaryColor="var(--studio-model-argon)"
      beamRatio={vm.beamCount === 2 ? 0.36 : 0.48}
      className={`group/card relative flex ${
        isCompact ? 'h-full min-h-[116px]' : 'h-full'
      } w-full flex-col ${
        isCompact ? 'rounded-xl' : 'rounded-2xl'
      } border transition-[border-color,box-shadow,background-color] duration-200 ease-out select-none ${
        menuOpen ? 'z-30' : 'z-0 hover:z-20 focus-within:z-20'
      } ${
        vm.isServingNow
          ? 'hover:shadow-[0_6px_22px_-4px_color-mix(in_srgb,var(--marquee-primary)_26%,transparent)]'
          : isHealthyUltra
            ? isDark
              ? 'shadow-[0_2px_14px_-3px_rgba(245,158,11,0.16)] hover:shadow-[0_8px_22px_-4px_rgba(245,158,11,0.28)]'
              : 'shadow-[0_2px_12px_-2px_rgba(180,120,24,0.14),0_1px_2px_rgba(15,23,42,0.05)] hover:shadow-[0_8px_22px_-4px_rgba(180,120,24,0.22),0_2px_6px_rgba(15,23,42,0.06)]'
            : vm.isAnomaly
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_72%,transparent)] shadow-[0_1px_2px_rgba(15,23,42,0.04)] hover:border-[var(--md-sys-color-outline)] hover:shadow-[0_6px_16px_-4px_rgba(15,23,42,0.1)]'
              : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] shadow-[0_1px_2px_rgba(15,23,42,0.05),0_4px_10px_-2px_rgba(15,23,42,0.07)] hover:border-[var(--md-sys-color-outline)] hover:shadow-[0_8px_20px_-4px_rgba(15,23,42,0.13),0_2px_6px_rgba(15,23,42,0.06)]'
      }`}
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container, #FFFFFF)',
        borderColor: vm.isServingNow
          ? `color-mix(in srgb, ${vm.primaryColor} 45%, transparent)`
          : vm.isSuspended
            ? `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${isDark ? 36 : 24}%, var(--md-sys-color-outline-variant))`
            : isHealthyUltra
              ? isDark
                ? 'rgba(245, 158, 11, 0.44)'
                : 'rgba(202, 148, 48, 0.56)'
              : undefined,
        boxShadow: vm.isServingNow
          ? `0 4px 16px color-mix(in srgb, ${vm.primaryColor} 18%, transparent)`
          : undefined,
      }}
    >
      {renderCardTopSheen(vm.isServingNow, isHealthyUltra, isCompact, isDark, vm.primaryColor)}
      <div
        key={isCompact ? 'compact' : 'full'}
        className="relative flex flex-1 flex-col studio-card-content-fade"
      >
        {isCompact ? (
          <AccountCompactCardBody
            vm={vm}
            state={state}
            actions={actions}
            onOpenAnomaly={onOpenAnomaly}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
          />
        ) : (
          <AccountFullCardBody
            vm={vm}
            state={state}
            actions={actions}
            onOpenAnomaly={onOpenAnomaly}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
          />
        )}
      </div>
    </StudioMarqueeBorder>
  );
};

export const AccountCard = React.memo(AccountCardComponent);
