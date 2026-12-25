import React from 'react';
import { Network } from 'lucide-react';
import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { BrowserBrandIcon } from '../../../components/browser/BrowserBrandIcon';
import {
  resolveAccountBindingTarget,
  resolveTargetDisplay,
} from '../../../domain/browser/targetDisplay';
import { isProxyValid, type AccountProxyConfig } from '../../../domain/quota/types';
import type { AccountCardNoteMode } from '../../../domain/quota/cardViewConfig';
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

interface AccountAssetBeltProps {
  accountId: string;
  bankedResetSummary: { claimableCount: number; activeCount: number };
  proxy?: AccountProxyConfig | null;
  proxyEgress?: EgressRegionResult | null;
  customNote?: string | null;
  isDark: boolean;
  compact?: boolean;
  showBankedReset?: boolean;
  showProxy?: boolean;
  noteMode?: AccountCardNoteMode;
  onOpenBankedResets?: (() => void) | null;
  onConfigureProxy?: (() => void) | null;
  onConfigureBrowser?: (() => void) | null;
  onEditNote?: ((anchorEl?: HTMLElement | null) => void) | null;
}

function CompactProxyChip(params: {
  proxy: AccountProxyConfig;
  proxyEgress?: EgressRegionResult | null;
  isDark: boolean;
  onConfigureProxy?: (() => void) | null;
}) {
  const { proxy, proxyEgress, isDark, onConfigureProxy } = params;
  const { t, language } = useTranslation();
  const regions = useEgressRegionStore((state) => state.antigravityRegions);
  const isEn = language === 'en-US';
  const shortCode = egressShortCode(proxyEgress);
  const availability = egressAvailability(proxyEgress, regions?.countries);
  const restricted = availability === 'unlisted';
  const fullRegion = formatEgressCountryDisplay(proxyEgress, isEn);
  const style = restricted ? errorBadgeStyle(isDark) : proxyBadgeStyle(isDark);
  const baseTooltip = `${t('accountsProxyConfigTitle')}: ${proxy.protocol}://${proxy.host}:${proxy.port}`;
  const tooltip = fullRegion
    ? `${baseTooltip}${t('accountsProxyEgressTooltipSuffix', { region: fullRegion })}${
        t(
          availability === 'unknown'
            ? 'accountsEgressAvailabilityUnknown'
            : restricted
              ? 'accountsProxyEgressRestrictedHint'
              : 'accountsEgressAvailabilityListed',
        ) + (regions?.error && regions.checked_at ? t('accountsEgressCached') : '')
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
        className="inline-flex h-[19px] shrink-0 cursor-pointer items-center gap-1 rounded-[5px] px-1.5 font-mono text-[10.5px] font-semibold transition-opacity hover:opacity-85"
        style={{ backgroundColor: style.bg, color: style.text, border: `1px solid ${style.border}` }}
      >
        <Network size={10} className="shrink-0" />
        <span>
          {proxy.protocol.toUpperCase()} {proxy.port}
          {shortCode ? ` · ${shortCode}` : ''}
        </span>
      </button>
    </StudioTooltip>
  );
}

function BoundBrowserChip({
  accountId,
  onConfigureBrowser,
}: {
  accountId: string;
  onConfigureBrowser?: (() => void) | null;
}) {
  const { s } = useTranslation();
  const browserSnapshot = useBrowserProfileStore((st) => st.snapshot);
  const boundTarget = resolveAccountBindingTarget(browserSnapshot, accountId);
  if (!boundTarget) return null;
  const display = resolveTargetDisplay(browserSnapshot, boundTarget, s.browserSystemDefault);
  const tooltip = `${s.browserAccountDialogTitle}: ${display.label}${
    display.isRunning ? ` (${s.browserRunningBadge})` : ''
  }`;
  return (
    <StudioTooltip text={tooltip}>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onConfigureBrowser?.();
        }}
        className="inline-flex h-[19px] max-w-[140px] shrink-0 cursor-pointer items-center gap-1 rounded-[5px] border px-1.5 text-[10.5px] font-medium transition-opacity hover:opacity-85"
        style={{
          backgroundColor: !display.isAvailable
            ? 'color-mix(in srgb, var(--studio-status-warning-container) 45%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-primary-container) 42%, transparent)',
          borderColor: !display.isAvailable
            ? 'color-mix(in srgb, var(--studio-status-warning) 35%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent)',
          color: !display.isAvailable
            ? 'var(--studio-status-warning)'
            : 'var(--studio-text-accent)',
        }}
      >
        <BrowserBrandIcon browserId={display.browserId} size={10} />
        {display.isRunning && (
          <span
            className="h-1.5 w-1.5 shrink-0 rounded-full"
            style={{ backgroundColor: 'var(--studio-status-success)' }}
          />
        )}
        <span className="truncate">{display.shortLabel}</span>
      </button>
    </StudioTooltip>
  );
}

/**
 * 卡片元数据胶囊流（重置券、专属代理及出口）与独立账号备注条。
 *
 * 二者在视觉容器上彻底解耦：只读元数据以无大灰底框的轻量胶囊流呈现，
 * 账号备注独占整行灰底槽，确保无备注时不留空框、紧凑态下备注不被徽章挤窄。
 */
export const AccountAssetBelt: React.FC<AccountAssetBeltProps> = ({
  accountId,
  bankedResetSummary,
  proxy,
  proxyEgress,
  customNote,
  isDark,
  compact = false,
  showBankedReset = true,
  showProxy = true,
  noteMode = 'filled',
  onOpenBankedResets,
  onConfigureProxy,
  onConfigureBrowser,
  onEditNote,
}) => {
  const { t, s } = useTranslation();
  const hasBrowser = useBrowserProfileStore((st) => Boolean(resolveAccountBindingTarget(st.snapshot, accountId)));
  const hasTickets = showBankedReset && bankedResetSummary.activeCount > 0;
  const hasProxy = showProxy && isProxyValid(proxy) && proxy != null;
  const note = (customNote ?? '').trim();
  const hasNote = note.length > 0;
  const showNote = noteMode === 'always' || (noteMode === 'filled' && hasNote);

  if (!hasTickets && !hasProxy && !hasBrowser && !showNote) {
    return null;
  }

  const noteTooltip = hasNote ? note : t('accountsBeltEditNoteTooltip');

  return (
    <div className="flex w-full shrink-0 flex-col gap-1.5">
      {(hasTickets || hasProxy || hasBrowser) && (
        <div className="flex w-full flex-wrap items-center gap-1.5">
          {hasTickets && (
            <BankedResetBadge
              claimableCount={bankedResetSummary.claimableCount}
              activeCount={bankedResetSummary.activeCount}
              isDark={isDark}
              s={s}
              compact={compact}
              onClick={onOpenBankedResets}
            />
          )}
          {hasProxy && (
            compact ? (
              <CompactProxyChip
                proxy={proxy}
                proxyEgress={proxyEgress}
                isDark={isDark}
                onConfigureProxy={onConfigureProxy}
              />
            ) : (
              <ProxyConfigBadge
                protocol={proxy.protocol}
                host={proxy.host}
                port={proxy.port}
                isDark={isDark}
                egressRegion={proxyEgress}
                onConfigureProxy={onConfigureProxy}
              />
            )
          )}
          {hasBrowser && <BoundBrowserChip accountId={accountId} onConfigureBrowser={onConfigureBrowser} />}
        </div>
      )}

      {showNote && (
        <StudioTooltip text={noteTooltip} maxWidth={320} delay={150} className="w-full">
          <button
            type="button"
            data-account-note-anchor={accountId}
            onClick={(e) => {
              e.stopPropagation();
              onEditNote?.(e.currentTarget);
            }}
            className={`flex w-full min-w-0 cursor-pointer items-center border text-left transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--md-sys-color-on-surface)] ${
              compact
                ? 'h-[24px] rounded-[6px] px-2 text-[11px]'
                : 'h-[27px] rounded-[7px] px-2.5 text-[11.5px]'
            }`}
            style={{
              backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 45 : 64}%, transparent)`,
              borderColor: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 48 : 66}%, transparent)`,
              color: hasNote ? 'var(--studio-text-secondary)' : 'var(--studio-text-muted)',
            }}
          >
            <span className="w-full truncate">
              {hasNote ? note : t('accountsBeltEmptyNotePlaceholder')}
            </span>
          </button>
        </StudioTooltip>
      )}
    </div>
  );
};
