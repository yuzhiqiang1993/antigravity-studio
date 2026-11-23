import React, { useState } from 'react';
import {
  Network,
  Link2,
  Repeat,
  CircleAlert,
  Ban,
  LogIn,
  ShieldAlert,
  Check,
} from 'lucide-react';
import type { Animation, Interaction } from 'react-useanimations';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
import { useTranslation } from '../../../i18n';
import type { AccountAnomaly } from '../../../domain/quota/types';
import {
  formatCompactFeatureLabel,
  formatFeatureCapabilityTooltip,
  type FeatureModelCapability,
} from '../../../domain/quota/modelCapabilities';
import type { AccountModelAvailability } from '../accountModelAvailability';
import type { TierBadgeStyle } from '../tierBadge';

export type BadgeStyle = TierBadgeStyle;

export function proxyBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--md-sys-color-primary-container, #E0F2FE) ${
      isDark ? 65 : 85
    }%, transparent)`,
    text: 'var(--md-sys-color-on-primary-container, #075985)',
    border: `color-mix(in srgb, var(--md-sys-color-primary, #0284C7) ${
      isDark ? 40 : 25
    }%, transparent)`,
  };
}

export function suspendedBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) ${
      isDark ? 55 : 85
    }%, transparent)`,
    text: 'var(--studio-status-on-warning-container, #78350F)',
    border: `color-mix(in srgb, var(--studio-status-warning, #92400E) ${
      isDark ? 45 : 32
    }%, transparent)`,
  };
}

export function errorBadgeStyle(isDark: boolean): BadgeStyle {
  return {
    bg: `color-mix(in srgb, var(--studio-status-error-container, #FDECEC) ${
      isDark ? 55 : 85
    }%, transparent)`,
    text: 'var(--studio-status-on-error-container, #7F1D1D)',
    border: `color-mix(in srgb, var(--studio-status-error, #B91C1C) ${
      isDark ? 45 : 32
    }%, transparent)`,
  };
}

const ACTIVE_SERVING_BADGE_STYLE: BadgeStyle = {
  bg: 'var(--studio-badge-active-bg)',
  text: 'var(--studio-badge-active-fg, #075985)',
  border: 'var(--studio-badge-active-border)',
};

/** 通用 18px 全圆角柔光胶囊 */
export const PillBadge: React.FC<{
  style: BadgeStyle;
  icon?: React.ReactNode;
  dot?: boolean;
  children: React.ReactNode;
  onClick?: () => void;
  isDark: boolean;
}> = ({ style, icon, dot, children, onClick, isDark }) => (
  <div
    role={onClick ? 'button' : undefined}
    onClick={onClick}
    className={`inline-flex h-[18px] items-center gap-1 rounded-full px-1.5 text-[10px] font-semibold leading-none ${
      onClick ? 'cursor-pointer' : ''
    }`}
    style={{
      backgroundColor: `color-mix(in srgb, ${style.bg} ${isDark ? 100 : 100}%, transparent)`,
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
      <PillBadge style={style} isDark={isDark}>
        {label}
      </PillBadge>
    </StudioTooltip>
  );
};

export type StrategyServingBadgeKind =
  | 'FAILOVER_RELAY'
  | 'RESET_FIRST'
  | 'MODEL_DISPATCH'
  | 'ROUND_ROBIN';

const STRATEGY_SERVING_BADGE_META: Record<
  StrategyServingBadgeKind,
  { labelKey: any; tooltipKey: any; useRepeatIcon?: boolean }
> = {
  FAILOVER_RELAY: {
    labelKey: 'accountsBadgeRelayServing',
    tooltipKey: 'accountsBadgeRelayServingTooltip',
  },
  RESET_FIRST: {
    labelKey: 'accountsBadgeExpiringServing',
    tooltipKey: 'accountsBadgeExpiringServingTooltip',
  },
  MODEL_DISPATCH: {
    labelKey: 'accountsPoolStrategyModelDispatch',
    tooltipKey: 'relayDialogStrategyModelDispatchTooltip',
  },
  ROUND_ROBIN: {
    labelKey: 'accountsBadgeRoundRobinPool',
    tooltipKey: 'accountsBadgeRoundRobinPoolTooltip',
    useRepeatIcon: true,
  },
};

/** 统一的调度策略服务中徽章（合并原 4 份重复徽章组件） */
export const StrategyServingBadge: React.FC<{
  kind: StrategyServingBadgeKind;
  isDark: boolean;
}> = ({ kind, isDark }) => {
  const { t } = useTranslation();
  const meta = STRATEGY_SERVING_BADGE_META[kind];
  return (
    <StudioTooltip text={t(meta.tooltipKey)} position="below">
      <PillBadge
        style={ACTIVE_SERVING_BADGE_STYLE}
        icon={meta.useRepeatIcon ? <Repeat size={10} /> : undefined}
        dot={!meta.useRepeatIcon}
        isDark={isDark}
      >
        {t(meta.labelKey)}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 会话绑定徽章（支持悬浮展示会话标题与点击跳转） */
export const SessionBoundBadge: React.FC<{
  boundSessions: [string, string][];
  boundSessionCount: number;
  isDark: boolean;
  onNavigateToSession?: ((sessionId: string) => void) | null;
}> = ({ boundSessions, boundSessionCount, isDark, onNavigateToSession }) => {
  const { t } = useTranslation();
  const count = boundSessions.length > 0 ? boundSessions.length : boundSessionCount;
  if (count <= 0) return null;

  const tooltipText = (() => {
    if (boundSessions.length === 0) return t('accountsBadgeSessionBoundTooltip', { count });
    if (boundSessions.length === 1) {
      const [sid, title] = boundSessions[0];
      const displayTitle = title.trim() !== '' ? title : sid;
      return onNavigateToSession
        ? `${displayTitle}\n${t('accountsClickToViewSession')}`
        : displayTitle;
    }
    const parts = [t('accountsBadgeSessionBoundTooltip', { count }) + ':'];
    boundSessions.slice(0, 5).forEach(([, title]) => parts.push(`• ${title.slice(0, 30)}`));
    if (boundSessions.length > 5) parts.push(t('accountsBadgeSessionBoundMore', { count: boundSessions.length }));
    if (onNavigateToSession) parts.push(t('accountsClickToViewSession'));
    return parts.join('\n');
  })();

  const isClickable = !!onNavigateToSession && boundSessions.length > 0;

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
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-secondary-container, #E0E7FF) ${
            isDark ? 42 : 60
          }%, transparent)`,
          color: 'var(--md-sys-color-on-secondary-container, #3730A3)',
        }}
      >
        <Link2 size={10} />
        <span className="whitespace-nowrap">{t('accountsBadgeSessionBound', { count })}</span>
      </div>
    </StudioTooltip>
  );
};

/** 专属代理微徽章（点击唤起代理配置弹窗） */
export const ProxyConfigBadge: React.FC<{
  protocol: string;
  host: string;
  port: number;
  isDark: boolean;
  onConfigureProxy?: (() => void) | null;
}> = ({ protocol, host, port, isDark, onConfigureProxy }) => {
  const { t } = useTranslation();
  const style = proxyBadgeStyle(isDark);
  return (
    <StudioTooltip text={`${t('accountsProxyConfigTitle')}: ${protocol}://${host}:${port}`}>
      <PillBadge
        style={{ ...style, bg: `color-mix(in srgb, ${style.bg} ${isDark ? 45 : 65}%, transparent)` }}
        icon={<Network size={10} />}
        onClick={onConfigureProxy ?? undefined}
        isDark={isDark}
      >
        {protocol.toUpperCase()} {port}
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
  const isErrorTone =
    anomaly.kind === 'suspended' || anomaly.kind === 'no_license' || anomaly.kind === 'region';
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
      <PillBadge style={style} icon={icon} onClick={onClick} isDark={isDark}>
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
  const color = availability.state === 'error'
    ? 'var(--studio-status-error, #B91C1C)'
    : isActive
      ? `var(--studio-model-${modelFamily.toLowerCase()}, var(--md-sys-color-primary))`
      : availability.state === 'available'
        ? 'var(--studio-status-success, #065F46)'
        : 'var(--studio-text-muted, #4B5B70)';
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
          className={isActive ? 'studio-model-status-pulse absolute h-4 w-4 rounded-full border-2 border-current' : 'absolute h-3 w-3 rounded-full'}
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

/** 旗舰与受限特性模型能力微徽标（自适应支持 Argon, Hydrogen, Carbon, Claude 5.5+ 等） */
export const FeatureCapabilityBadges: React.FC<{
  features: FeatureModelCapability[];
  isDark: boolean;
  emptyLabel: string;
}> = ({ features, isDark, emptyLabel }) => {
  const { language, t } = useTranslation();
  const resolvedLanguage: 'zh-CN' | 'en-US' =
    language === 'en-US' || (!language && t('navAccounts') === 'Accounts') ? 'en-US' : 'zh-CN';

  if (features.length === 0) {
    return (
      <div className="flex min-h-[22px] w-full items-center">
        <span className="truncate text-[11px] font-medium text-[var(--studio-text-muted,#4B5B70)] select-none">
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
        const tooltip = formatFeatureCapabilityTooltip(feat, resolvedLanguage);
        const shortLabel = formatCompactFeatureLabel(feat, features);

        const bg = isDisabled
          ? 'transparent'
          : `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 56 : 72}%, transparent)`;
        const text = isDisabled
          ? 'var(--studio-text-muted, #4B5B70)'
          : 'var(--md-sys-color-on-surface, #0F172A)';
        const border = isDisabled
          ? `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 55 : 75}%, transparent)`
          : `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 24 : 32}%, transparent)`;
        const dotBg = isDisabled
          ? 'var(--studio-badge-error-dot, #B91C1C)'
          : isNotice
            ? 'var(--studio-badge-warning-dot, #92400E)'
            : 'var(--studio-badge-success-dot, #065F46)';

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

/** 卡片操作按钮 */
export const CardActionButton: React.FC<{
  icon?: React.ReactNode;
  animation?: Animation;
  animationSize?: number;
  interaction?: Interaction;
  playing?: boolean;
  tooltip: string;
  onClick?: () => void;
  enabled?: boolean;
  rotating?: boolean;
  isDestructive?: boolean;
  size?: 'sm' | 'md';
}> = ({
  icon,
  animation,
  animationSize,
  interaction = 'click-replay',
  playing = false,
  tooltip,
  onClick,
  enabled = true,
  rotating = false,
  isDestructive = false,
  size = 'md',
}) => {
  const [hovered, setHovered] = useState(false);
  const [everHovered, setEverHovered] = useState(false);
  const baseTint = isDestructive
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--studio-icon-base, #334155)';
  const hoverTint = isDestructive
    ? 'var(--studio-status-error, #B91C1C)'
    : 'var(--studio-icon-hover, #0284C7)';

  const sizeClass = size === 'sm' ? 'h-6.5 w-6.5' : 'h-8 w-8';
  const effectiveStrokeColor = hovered && enabled ? hoverTint : baseTint;
  const defaultSize = size === 'sm' ? 10 : 12;

  const renderContent = (events: any = {}, animatedIconNode?: React.ReactNode) => (
    <button
      type="button"
      disabled={!enabled}
      aria-label={tooltip}
      aria-busy={playing || rotating || undefined}
      onClick={(e) => {
        events.onClick?.(e);
        onClick?.();
      }}
      onFocus={() => {
        if (animation && !everHovered) setEverHovered(true);
      }}
      onMouseEnter={(e) => {
        events.onMouseEnter?.(e);
        setHovered(true);
        if (animation && !everHovered) setEverHovered(true);
      }}
      onMouseLeave={(e) => {
        events.onMouseLeave?.(e);
        setHovered(false);
      }}
      className={`flex ${sizeClass} items-center justify-center rounded-lg transition-all hover:bg-black/5 dark:hover:bg-white/10 active:scale-95 cursor-pointer disabled:cursor-not-allowed disabled:opacity-45`}
      style={{ color: effectiveStrokeColor }}
    >
      <span className={`inline-flex ${rotating ? 'animate-spin motion-reduce:animate-none' : ''}`}>
        {animatedIconNode ?? icon}
      </span>
    </button>
  );

  const buttonElement = animation && (playing || everHovered) ? (
    <StudioAnimatedIcon
      animation={animation}
      fallback={icon}
      size={animationSize ?? defaultSize}
      strokeColor={effectiveStrokeColor}
      interaction={interaction}
      disabled={!enabled}
      playing={playing}
      render={renderContent}
    />
  ) : (
    renderContent()
  );

  return <StudioTooltip text={tooltip}>{buttonElement}</StudioTooltip>;
};

/** 账号邮箱复制微按钮（全视图与精简视图共用：悬停显露复制提示，点击即刻反馈） */
export const AccountEmailCopyButton: React.FC<{
  displayEmail: string;
  customNote?: string | null;
  tooltip: string;
  onCopy?: () => void;
  compact?: boolean;
}> = ({ displayEmail, customNote, tooltip, onCopy, compact = false }) => {
  const [copied, setCopied] = useState(false);
  const timerRef = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  React.useEffect(() => () => {
    if (timerRef.current) clearTimeout(timerRef.current);
  }, []);

  const handleClick = () => {
    onCopy?.();
    setCopied(true);
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => setCopied(false), 1200);
  };

  const trimmedNote = customNote?.trim() ?? '';
  const iconSize = compact ? 10.5 : 11.5;

  return (
    <StudioTooltip text={tooltip} position="below">
      <button
        type="button"
        onClick={handleClick}
        className="group/email flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 -ml-1 text-left transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)] focus-visible:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
      >
        <span
          className={`truncate font-semibold ${compact ? 'text-[13px]' : 'text-[14px]'}`}
          style={{ color: 'var(--studio-text-primary, #0F172A)' }}
        >
          {displayEmail}
        </span>
        {trimmedNote !== '' && (
          <span
            className={`${compact ? 'hidden truncate text-[11px] sm:inline' : 'truncate text-[12px]'} font-medium`}
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
            ({trimmedNote})
          </span>
        )}
        <span
          aria-hidden="true"
          className={`inline-flex shrink-0 items-center transition-opacity duration-150 ${
            copied
              ? 'opacity-100 text-[var(--studio-status-success,#065F46)]'
              : 'opacity-0 text-[var(--studio-icon-muted,#4B5B70)] group-hover/email:opacity-85 group-focus-visible/email:opacity-85'
          }`}
        >
          {copied ? (
            <Check size={compact ? 11 : 12} />
          ) : (
            <svg width={iconSize} height={iconSize} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
              <path d="M10.5 5.5V4a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" />
            </svg>
          )}
        </span>
      </button>
    </StudioTooltip>
  );
};
