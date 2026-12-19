import { accountAnomalyTone } from '../../../domain/quota/accountAnomaly';
import { useEgressRegionStore } from '../../../stores/useEgressRegionStore';
import React, { useState } from 'react';
import {
  Network,
  Link2,
  Repeat,
  CircleAlert,
  Ban,
  LogIn,
  ShieldAlert,
  Ticket,
  RotateCcw,
} from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import { fillTemplate } from '../../../i18n/interpolate';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import type { AccountAnomaly, UltraTier, UltraTierPreference } from '../../../domain/quota/types';
import type { EgressRegionResult } from '../../../types/ipc';
import {
  egressShortCode,
  formatEgressCountryDisplay,
  egressAvailability,
} from '../../../domain/quota/egressRegions';
import {
  formatCompactFeatureLabel,
  formatFeatureCapabilityTooltip,
  type FeatureModelCapability,
} from '../../../domain/quota/modelCapabilities';
import type { AccountModelAvailability } from '../../../domain/quota/accountModelAvailability';
import { StudioTierBadge } from '../../../components/ui/StudioTierBadge';
import type { AccountTierBadgeMeta, TierBadgeStyle as BadgeStyle } from '../../../domain/quota/tierBadgeStyle';
import { AccountEmailCopyButton, CardActionButton } from './AccountCardActionButtons';

export { AccountEmailCopyButton, CardActionButton };

function UltraTierSwatch({ accentVar }: { accentVar: string }) {
  return (
    <span
      aria-hidden="true"
      className="h-2.5 w-2.5 shrink-0 rounded-full border border-black/15 dark:border-white/20"
      style={{ backgroundColor: accentVar }}
    />
  );
}

export function AccountTierBadge({
  badge,
  s,
  compact = false,
  inferredUltraTier,
  onSelectUltraTier,
}: {
  badge: AccountTierBadgeMeta;
  s: I18nDictionary;
  compact?: boolean;
  inferredUltraTier?: UltraTier | null;
  onSelectUltraTier?: ((ultraTier: UltraTierPreference) => void) | null;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const canSwitchUltra = badge.tier === 'ULTRA' && Boolean(onSelectUltraTier);
  const baseTooltip = badge.tooltipKey ? s[badge.tooltipKey] : undefined;
  const tooltip = canSwitchUltra
    ? [baseTooltip, s.accountsTierUltraClickToSwitchHint].filter(Boolean).join('\n')
    : baseTooltip;

  const badgeView = (
    <StudioTierBadge
      tier={badge.tier}
      label={s[badge.labelKey]}
      style={badge.style}
      size={compact ? 'sm' : 'md'}
      title={!canSwitchUltra && compact ? tooltip : undefined}
      className={canSwitchUltra ? 'transition-transform hover:brightness-110 active:scale-[0.97]' : ''}
    />
  );

  if (!canSwitchUltra) {
    return tooltip ? <StudioTooltip text={tooltip} position="below">{badgeView}</StudioTooltip> : badgeView;
  }

  const autoLabel = (inferredUltraTier ?? '5x') === '20x' ? '20×' : '5×';
  const selectTier = (tier: UltraTierPreference) => {
    setMenuOpen(false);
    onSelectUltraTier?.(tier);
  };

  return (
    <div className="relative inline-flex shrink-0">
      <StudioTooltip text={tooltip ?? ''} position="below" enabled={!menuOpen && Boolean(tooltip)}>
        <button
          type="button"
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          onClick={(e) => {
            e.stopPropagation();
            setMenuOpen((prev) => !prev);
          }}
          className="inline-flex shrink-0 cursor-pointer items-center rounded-[5.5px] p-0 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-[var(--md-sys-color-primary)]"
        >
          {badgeView}
        </button>
      </StudioTooltip>
      <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} align="right" minWidth={224}>
        <StudioMenuSectionLabel text={s.accountsUltraTierMenuTitle} />
        <StudioDropdownMenuItem
          text={s.accountsUltraTier5xOption}
          trailingText={s.accountsUltraTier5xSpec}
          leadingIcon={<UltraTierSwatch accentVar="var(--studio-tier-ultra-accent)" />}
          isSelected={badge.ultraTier === '5x'}
          showCheckSlot
          onClick={() => selectTier('5x')}
        />
        <StudioDropdownMenuItem
          text={s.accountsUltraTier20xOption}
          trailingText={s.accountsUltraTier20xSpec}
          leadingIcon={<UltraTierSwatch accentVar="var(--studio-tier-ultra-20x-accent)" />}
          isSelected={badge.ultraTier === '20x'}
          showCheckSlot
          onClick={() => selectTier('20x')}
        />
        {badge.ultraTierSource === 'manual' && (
          <>
            <StudioMenuDivider />
            <StudioDropdownMenuItem
              text={s.accountsUltraTierAutoOption}
              trailingText={fillTemplate(s.accountsUltraTierAutoSpec, { tier: autoLabel })}
              leadingIcon={<RotateCcw size={13} />}
              showCheckSlot
              onClick={() => selectTier('')}
            />
          </>
        )}
      </StudioDropdownMenu>
    </div>
  );
}

export function proxyBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--md-sys-color-primary-container) ${
      isDark ? 65 : 85
    }%, transparent)`,
    text: 'var(--md-sys-color-on-primary-container)',
    border: `color-mix(in srgb, var(--md-sys-color-primary) ${
      isDark ? 40 : 25
    }%, transparent)`,
  };
}

function suspendedBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--studio-status-warning-container) ${
      isDark ? 55 : 85
    }%, transparent)`,
    text: 'var(--studio-status-on-warning-container)',
    border: `color-mix(in srgb, var(--studio-status-warning) ${
      isDark ? 45 : 32
    }%, transparent)`,
  };
}

export function errorBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--studio-status-error-container) ${
      isDark ? 55 : 85
    }%, transparent)`,
    text: 'var(--studio-status-on-error-container)',
    border: `color-mix(in srgb, var(--studio-status-error) ${
      isDark ? 45 : 32
    }%, transparent)`,
  };
}

const ACTIVE_SERVING_BADGE_STYLE: BadgeStyle = {
  bg: 'var(--studio-badge-active-bg)',
  text: 'var(--studio-badge-active-fg)',
  border: 'var(--studio-badge-active-border)',
};

/** 通用 18px 全圆角柔光胶囊 */
const PillBadge: React.FC<{
  style: BadgeStyle;
  icon?: React.ReactNode;
  dot?: boolean;
  children: React.ReactNode;
  onClick?: () => void;
}> = ({ style, icon, dot, children, onClick }) => (
  <div
    role={onClick ? 'button' : undefined}
    onClick={onClick}
    className={`inline-flex h-[18px] items-center gap-1 rounded-full px-1.5 text-[10px] font-semibold leading-none ${
      onClick ? 'cursor-pointer' : ''
    }`}
    style={{
      backgroundColor: `color-mix(in srgb, ${style.bg} 100%, transparent)`,
      color: style.text,
      border: `1px solid ${style.border}`,
    }}
  >
    {dot && (
      <span
        className="h-[5px] w-[5px] shrink-0 rounded-full"
        style={{ backgroundColor: style.text, opacity: 0.85 }}
      />
    )}
    {icon}
    <span className="whitespace-nowrap">{children}</span>
  </div>
);

/** 挂起（让位待命）徽章 */
export const SuspendedBadge: React.FC<{
  label: string;
  tooltip: string;
  isDark: boolean;
}> = ({ label, tooltip, isDark }) => {
  const style = suspendedBadgeStyle(isDark);
  return (
    <StudioTooltip text={tooltip} position="below">
      <PillBadge style={style}>
        {label}
      </PillBadge>
    </StudioTooltip>
  );
};

type StrategyServingBadgeKind =
  | 'FAILOVER_RELAY'
  | 'RESET_FIRST'
  | 'ROUND_ROBIN';

const STRATEGY_SERVING_BADGE_META: Record<
  StrategyServingBadgeKind,
  { labelKey: keyof I18nDictionary; tooltipKey: keyof I18nDictionary; useRepeatIcon?: boolean }
> = {
  FAILOVER_RELAY: {
    labelKey: 'accountsBadgeRelayServing',
    tooltipKey: 'accountsBadgeRelayServingTooltip',
  },
  RESET_FIRST: {
    labelKey: 'accountsBadgeExpiringServing',
    tooltipKey: 'accountsBadgeExpiringServingTooltip',
  },
  ROUND_ROBIN: {
    labelKey: 'accountsBadgeRoundRobinPool',
    tooltipKey: 'accountsBadgeRoundRobinPoolTooltip',
    useRepeatIcon: true,
  },
};

/** 统一的调度策略服务中徽章 */
export const StrategyServingBadge: React.FC<{
  kind: StrategyServingBadgeKind;
}> = ({ kind }) => {
  const { t } = useTranslation();
  const meta = STRATEGY_SERVING_BADGE_META[kind];
  return (
    <StudioTooltip text={t(meta.tooltipKey)} position="below">
      <PillBadge
        style={ACTIVE_SERVING_BADGE_STYLE}
        icon={meta.useRepeatIcon ? <Repeat size={10} /> : undefined}
        dot={!meta.useRepeatIcon}
      >
        {t(meta.labelKey)}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 会话绑定徽章（支持悬浮展示会话标题与点击跳转） */
export const SessionBoundBadge: React.FC<{
  boundSessions: [string, string][];
  isDark: boolean;
  onNavigateToSession?: ((sessionId: string) => void) | null;
}> = ({ boundSessions, isDark, onNavigateToSession }) => {
  const { t } = useTranslation();
  const count = boundSessions.length;
  if (count === 0) return null;

  const tooltipText = (() => {
    if (count === 1) {
      const [sid, title] = boundSessions[0];
      const displayTitle = title.trim() !== '' ? title : sid;
      return onNavigateToSession
        ? `${displayTitle}\n${t('accountsClickToViewSession')}`
        : displayTitle;
    }
    const parts = [t('accountsBadgeSessionBoundTooltip', { count }) + ':'];
    boundSessions.slice(0, 5).forEach(([, title]) => parts.push(`• ${title.slice(0, 30)}`));
    if (count > 5) parts.push(t('accountsBadgeSessionBoundMore', { count }));
    if (onNavigateToSession) parts.push(t('accountsClickToViewSession'));
    return parts.join('\n');
  })();

  const isClickable = !!onNavigateToSession;

  return (
    <StudioTooltip text={tooltipText} position="below">
      <div
        role={isClickable ? 'button' : undefined}
        onClick={() => {
          if (isClickable) onNavigateToSession?.(boundSessions[0][0]);
        }}
        className={`inline-flex h-[18px] items-center gap-1 rounded-full px-1.5 text-[10px] font-semibold leading-none ${
          isClickable ? 'cursor-pointer' : ''
        }`}
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-secondary-container) ${
            isDark ? 42 : 60
          }%, transparent)`,
          color: 'var(--md-sys-color-on-secondary-container)',
        }}
      >
        <Link2 size={10} />
        <span className="whitespace-nowrap">{t('accountsBadgeSessionBound', { count })}</span>
      </div>
    </StudioTooltip>
  );
};

/** 专属代理微徽章（点击唤起代理配置弹窗，若探测到出口国家则一并展示） */
export const ProxyConfigBadge: React.FC<{
  protocol: string;
  host: string;
  port: number;
  isDark: boolean;
  egressRegion?: EgressRegionResult | null;
  onConfigureProxy?: (() => void) | null;
}> = ({ protocol, host, port, isDark, egressRegion, onConfigureProxy }) => {
  const { t, language } = useTranslation();
  const isEn = language === 'en-US';
  const shortCode = egressShortCode(egressRegion);
  const regions = useEgressRegionStore((state) => state.antigravityRegions);
  const availability = egressAvailability(egressRegion, regions?.countries);
  const restricted = availability === 'unlisted';
  const fullRegion = formatEgressCountryDisplay(egressRegion, isEn);
  const style = restricted ? errorBadgeStyle(isDark) : proxyBadgeStyle(isDark);
  const baseTooltip = `${t('accountsProxyConfigTitle')}: ${protocol}://${host}:${port}`;
  const tooltip = fullRegion
    ? `${baseTooltip}${t('accountsProxyEgressTooltipSuffix', { region: fullRegion })}${
        t(availability === 'unknown' ? 'accountsEgressAvailabilityUnknown' : restricted ? 'accountsProxyEgressRestrictedHint' : 'accountsEgressAvailabilityListed')
        + (regions?.error && regions.checked_at ? t('accountsEgressCached') : '')
      }`
    : baseTooltip;

  return (
    <StudioTooltip text={tooltip}>
      <PillBadge
        style={restricted ? style : { ...style, bg: `color-mix(in srgb, ${style.bg} ${isDark ? 45 : 65}%, transparent)` }}
        icon={<Network size={10} />}
        onClick={onConfigureProxy ?? undefined}
      >
        {protocol.toUpperCase()} {port}
        {shortCode ? ` · ${shortCode}` : ''}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 账号异常状态微徽章（悬浮展示简明状态说明，点击唤起诊断弹窗） */
export const AccountAnomalyBadge: React.FC<{
  anomaly: AccountAnomaly;
  isDark: boolean;
  onClick?: () => void;
}> = ({ anomaly, isDark, onClick }) => {
  const { t } = useTranslation();
  const isErrorTone = accountAnomalyTone(anomaly.kind) === 'error';
  const style = isErrorTone ? errorBadgeStyle(isDark) : suspendedBadgeStyle(isDark);
  const icon =
    anomaly.kind === 'suspended' ? (
      <Ban size={10} />
    ) : anomaly.kind === 'expired' ? (
      <LogIn size={10} />
    ) : anomaly.kind === 'verification' ? (
      <ShieldAlert size={10} />
    ) : (
      <CircleAlert size={10} />
    );
  const summaryLine = anomaly.summary || anomaly.title || anomaly.rawError;
  const tooltip = `${summaryLine}\n${t('accountsAnomalyViewMoreHint')}`;
  return (
    <StudioTooltip text={tooltip} position="below" maxWidth={320}>
      <PillBadge style={style} icon={icon} onClick={onClick}>
        {anomaly.badgeLabel}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 使用中来自真实会话；其余颜色只说明当前快照的模型状态。 */
export const ModelStatusDot: React.FC<{
  availability: AccountModelAvailability;
  modelFamily: string;
  isDark: boolean;
}> = ({ availability, modelFamily, isDark }) => {
  const { t } = useTranslation();
  const labels = {
    using: 'accountsModelUsing',
    available: 'accountsModelAvailable',
    exhausted: 'accountsModelExhausted',
    disabled: 'accountsModelDisabled',
    unknown: 'accountsModelUnknown',
    'account-error': 'accountsModelAccountError',
  } as const;
  const isActive = availability.state === 'active';
  const color =
    availability.state === 'error'
      ? 'var(--studio-status-error)'
      : isActive
        ? `var(--studio-model-${modelFamily.toLowerCase()}, var(--md-sys-color-primary))`
        : availability.state === 'available'
          ? 'var(--studio-status-success)'
          : 'var(--studio-text-muted)';
  const statusLabel = t(isActive ? 'accountsModelUsing' : labels[availability.reason]);
  const tooltip = `${modelFamily} · ${statusLabel}`;
  return (
    <StudioTooltip text={isActive ? statusLabel : tooltip} delay={100}>
      <span
        role="img"
        aria-label={tooltip}
        data-model-state={availability.state}
        className="relative ml-1 inline-flex h-5 w-5 shrink-0 items-center justify-center"
        style={{ color }}
      >
        <span
          aria-hidden="true"
          className={
            isActive
              ? 'studio-model-status-pulse absolute h-4 w-4 rounded-full border-2 border-current'
              : 'absolute h-3 w-3 rounded-full'
          }
          style={isActive ? undefined : { backgroundColor: color, opacity: isDark ? 0.25 : 0.16 }}
        />
        <span
          aria-hidden="true"
          className={`relative rounded-full ${isActive ? 'h-2 w-2' : 'h-1.5 w-1.5'}`}
          style={{
            backgroundColor: color,
            boxShadow: isActive
              ? '0 0 0 3px color-mix(in srgb, currentColor 18%, transparent), 0 0 8px color-mix(in srgb, currentColor 45%, transparent)'
              : undefined,
          }}
        />
      </span>
    </StudioTooltip>
  );
};

/** 旗舰与受限特性模型能力微徽标（自适应支持 Gemini 4+ 与 Claude 5.5+ 等） */
export const FeatureCapabilityBadges: React.FC<{
  features: FeatureModelCapability[];
  isDark: boolean;
  emptyLabel: string;
}> = ({ features, isDark, emptyLabel }) => {
  if (features.length === 0) {
    return (
      <div className="flex min-h-[22px] w-full items-center">
        <span className="truncate text-[11px] font-medium text-[var(--studio-text-muted)] select-none">
          {emptyLabel}
        </span>
      </div>
    );
  }

  return (
    <div className="flex min-h-[22px] w-full flex-wrap items-center gap-x-1.5 gap-y-1">
      {features.map((feat) => {
        const isDisabled = feat.status === 'disabled';
        const isNotice = feat.status === 'notice';
        const tooltip = formatFeatureCapabilityTooltip(feat);
        const shortLabel = formatCompactFeatureLabel(feat);

        const bg = isDisabled
          ? 'transparent'
          : `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 56 : 72}%, transparent)`;
        const text = isDisabled
          ? 'var(--studio-text-muted)'
          : 'var(--md-sys-color-on-surface)';
        const border = isDisabled
          ? `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 55 : 75}%, transparent)`
          : `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 24 : 32}%, transparent)`;
        const dotBg = isDisabled
          ? 'var(--studio-badge-error-dot)'
          : isNotice
            ? 'var(--studio-badge-warning-dot)'
            : 'var(--studio-badge-success-dot)';

        return (
          <StudioTooltip key={feat.key} text={tooltip} position="below" className="max-w-full">
            <span
              data-feature-status={feat.status}
              className={`inline-flex h-[21px] max-w-full items-center gap-1.5 rounded-md border px-1.5 text-[11px] font-medium leading-none whitespace-nowrap select-none cursor-default ${
                isDisabled ? 'border-dashed' : ''
              }`}
              style={{ backgroundColor: bg, color: text, borderColor: border }}
            >
              <span className="h-1.5 w-1.5 rounded-full shrink-0" style={{ backgroundColor: dotBg }} />
              <span className="truncate">{shortLabel}</span>
            </span>
          </StudioTooltip>
        );
      })}
    </div>
  );
};

/** 账号预存配额重置券胶囊 */
export const BankedResetBadge: React.FC<{
  claimableCount: number;
  activeCount: number;
  isDark: boolean;
  s: I18nDictionary;
  compact: boolean;
  onClick?: (() => void) | null;
}> = ({ claimableCount, activeCount, isDark, s, compact, onClick }) => {
  if (activeCount <= 0) return null;

  const hasClaimable = claimableCount > 0;
  const label = fillTemplate(s.accountsBankedResetBadge, {
    count: String(hasClaimable ? claimableCount : activeCount),
  });
  if (compact) {
    return (
      <StudioTooltip text={label}>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onClick?.();
          }}
          className="inline-flex h-[16px] shrink-0 cursor-pointer items-center gap-0.5 rounded px-1 text-[9.5px] font-semibold transition-opacity hover:opacity-85"
          style={{
            backgroundColor: `color-mix(in srgb, var(--studio-status-warning-container) ${isDark ? 55 : 85}%, transparent)`,
            color: 'var(--studio-status-on-warning-container)',
          }}
        >
          <span>{label}</span>
        </button>
      </StudioTooltip>
    );
  }

  const style: BadgeStyle = hasClaimable
    ? proxyBadgeStyle(isDark)
    : {
        bg: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 45 : 75}%, transparent)`,
        text: 'var(--studio-text-secondary)',
        border: `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 45 : 65}%, transparent)`,
      };

  return (
    <StudioTooltip text={s.accountsBankedResetAction} position="below">
      <PillBadge style={style} icon={<Ticket size={10} />} onClick={onClick ?? undefined}>
        {label}
      </PillBadge>
    </StudioTooltip>
  );
};
