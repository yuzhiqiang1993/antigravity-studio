import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import React from 'react';
import { Network } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../domain/model/providerUtils';
import { isProxyValid, type AccountProxyConfig } from '../../../domain/quota/types';
import type { EgressRegionResult } from '../../../types/ipc';
import {
  egressShortCode,
  formatEgressCountryDisplay,
  egressAvailability,
} from '../../../domain/quota/egressRegions';
import { useTranslation } from '../../../i18n';
import {
  BankedResetBadge,
  ProxyConfigBadge,
  errorBadgeStyle,
  proxyBadgeStyle,
} from './AccountCardBadges';

export interface AccountAssetBeltProps {
  accountId: string;
  bankedResetSummary: { claimableCount: number; activeCount: number };
  proxy?: AccountProxyConfig | null;
  proxyEgress?: EgressRegionResult | null;
  customNote?: string | null;
  isDark: boolean;
  compact?: boolean;
  onOpenBankedResets?: (() => void) | null;
  onConfigureProxy?: (() => void) | null;
  onEditNote?: ((anchorEl?: HTMLElement | null) => void) | null;
}

function BeltProxyChip(params: {
  proxy: AccountProxyConfig;
  proxyEgress?: EgressRegionResult | null;
  isDark: boolean;
  compact: boolean;
  onConfigureProxy?: (() => void) | null;
}) {
  const { proxy, proxyEgress, isDark, compact, onConfigureProxy } = params;
  const { t, language } = useTranslation();
  const regions = useEgressRegionStore((state) => state.antigravityRegions);
  if (!compact) {
    return (
      <ProxyConfigBadge
        protocol={proxy.protocol}
        host={proxy.host}
        port={proxy.port}
        isDark={isDark}
        egressRegion={proxyEgress}
        onConfigureProxy={onConfigureProxy}
      />
    );
  }
  const isEn = language === 'en-US';
  const shortCode = egressShortCode(proxyEgress);
  const availability = egressAvailability(proxyEgress, regions?.countries);
  const restricted = availability === 'unlisted';
  const fullRegion = formatEgressCountryDisplay(proxyEgress, isEn);
  const style = restricted ? errorBadgeStyle(isDark) : proxyBadgeStyle(isDark);
  const baseTooltip = `${t('accountsProxyConfigTitle')}: ${proxy.protocol}://${proxy.host}:${proxy.port}`;
  const tooltip = fullRegion
    ? `${baseTooltip}${t('accountsProxyEgressTooltipSuffix', { region: fullRegion })}${
        t(availability === 'unknown' ? 'accountsEgressAvailabilityUnknown' : restricted ? 'accountsProxyEgressRestrictedHint' : 'accountsEgressAvailabilityListed')
        + (regions?.error && regions.checked_at ? t('accountsEgressCached') : '')
      }`
    : baseTooltip;

  return (
    <StudioTooltip text={tooltip}>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onConfigureProxy?.();
        }}
        className="inline-flex h-[16px] shrink-0 cursor-pointer items-center gap-0.5 rounded px-1 font-mono text-[9.5px] font-semibold transition-opacity hover:opacity-85"
        style={{ backgroundColor: style.bg, color: style.text, border: `1px solid ${style.border}` }}
      >
        <Network size={9} className="shrink-0" />
        <span>
          {proxy.port}
          {shortCode ? ` · ${shortCode}` : ''}
        </span>
      </button>
    </StudioTooltip>
  );
}

/** 方案 C 底部资产与元信息腰带：统一展示重置券、专属代理（含出口地区）与单行备注 */
export const AccountAssetBelt: React.FC<AccountAssetBeltProps> = ({
  accountId,
  bankedResetSummary,
  proxy,
  proxyEgress,
  customNote,
  isDark,
  compact = false,
  onOpenBankedResets,
  onConfigureProxy,
  onEditNote,
}) => {
  const { t, s } = useTranslation();
  const hasTickets = bankedResetSummary.activeCount > 0;
  const hasProxy = isProxyValid(proxy) && proxy != null;
  const note = (customNote ?? '').trim();
  const hasNote = note.length > 0;

  if (compact && !hasTickets && !hasProxy && !hasNote) {
    return null;
  }

  const noteTooltip = hasNote ? note : t('accountsBeltEditNoteTooltip');
  const compactTicketLabel = hasTickets
    ? fillTemplate(s.accountsBankedResetBadge, {
        count: String(
          bankedResetSummary.claimableCount > 0
            ? bankedResetSummary.claimableCount
            : bankedResetSummary.activeCount,
        ),
      })
    : '';

  return (
    <div
      className={`flex w-full shrink-0 items-center border ${
        compact
          ? 'h-[20px] gap-1 rounded-[5px] px-1.5'
          : 'mt-auto h-[26px] gap-1.5 rounded-[7px] px-2'
      }`}
      style={{
        backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 42 : 62}%, transparent)`,
        borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 45 : 70}%, transparent)`,
      }}
    >
      {hasTickets && (
        compact ? (
          <StudioTooltip text={compactTicketLabel}>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onOpenBankedResets?.();
              }}
              className="inline-flex h-[16px] shrink-0 cursor-pointer items-center gap-0.5 rounded px-1 text-[9.5px] font-semibold transition-opacity hover:opacity-85"
              style={{
                backgroundColor: `color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) ${isDark ? 55 : 85}%, transparent)`,
                color: 'var(--studio-status-on-warning-container, #78350F)',
              }}
            >
              <span>{compactTicketLabel}</span>
            </button>
          </StudioTooltip>
        ) : (
          <BankedResetBadge
            claimableCount={bankedResetSummary.claimableCount}
            activeCount={bankedResetSummary.activeCount}
            isDark={isDark}
            onClick={onOpenBankedResets}
          />
        )
      )}

      {hasProxy && <BeltProxyChip {...{ proxy, proxyEgress, isDark, compact, onConfigureProxy }} />}

      {(hasNote || !compact) && (
        <StudioTooltip text={noteTooltip} maxWidth={320} delay={150} className="min-w-0 flex-1">
          <button
            type="button"
            data-account-note-anchor={accountId}
            onClick={(e) => {
              e.stopPropagation();
              onEditNote?.(e.currentTarget);
            }}
            className={`flex w-full min-w-0 cursor-pointer items-center text-left transition-colors hover:text-[var(--md-sys-color-on-surface,#0F172A)] ${
              compact ? 'text-[10px]' : 'text-[11px]'
            }`}
            style={{
              color: hasNote
                ? 'var(--studio-text-secondary, #475569)'
                : 'var(--studio-text-muted, #94A3B8)',
            }}
          >
            <span className="truncate">
              {hasNote ? note : t('accountsBeltEmptyNotePlaceholder')}
            </span>
          </button>
        </StudioTooltip>
      )}
    </div>
  );
};
