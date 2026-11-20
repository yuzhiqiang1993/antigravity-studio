import React, { useMemo, useState } from 'react';
import {
  Key,
  Zap,
  Network,
  Trash2,
  Tags,
  Link2,
  Repeat,
  Check,
  TriangleAlert,
  CircleAlert,
  Pin,
  Braces,
  GitBranch,
} from 'lucide-react';
import type { AccountQuotaSnapshot, QuotaGroup, ModelQuotaInfo } from '../../types';
import type { QuotaRefreshState, AccountProxyConfig } from '../../mygo';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioMarqueeBorder } from '../../components/StudioMarqueeBorder';
import { StudioCircularGauge, useAnimatedQuotaPercentage } from './StudioCircularGauge';
import { QuotaRefreshCountdown } from './QuotaRefreshCountdown';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../components/StudioMenu';
import { calculateAccountDiagnosis, type AccountUrgencyDiagnosis } from './displaySorter';
import { argonQuotaDisplay } from './argonQuota';
import {
  accountCapabilities,
  extractFeatureCapabilities,
  formatCompactFeatureLabel,
  formatFeatureCapabilityTooltip,
  runtimeSchedulingGroup,
  type FeatureModelCapability,
  type SchedulingGroup,
} from './modelCapabilities';
import { accountSessionStrategy, isWorkingAccountSession } from './accountActivity';
import { resolveAccountModelAvailability, type AccountModelAvailability } from './accountModelAvailability';
import { RefreshIcon, MoreVertIcon } from '../../components/icons/StudioIcons';
import repeat from 'react-useanimations/lib/repeat';
import refresh from 'react-useanimations/lib/refresh';
import moreVertical from 'react-useanimations/lib/moreVertical';
import bookmark from 'react-useanimations/lib/bookmark';
import tag from 'react-useanimations/lib/tag';
import key from 'react-useanimations/lib/key';
import zap from 'react-useanimations/lib/zap';
import globe from 'react-useanimations/lib/globe';
import trash2 from 'react-useanimations/lib/trash2';
import code from 'react-useanimations/lib/code';
import type { Animation, Interaction } from 'react-useanimations';
import { StudioAnimatedIcon } from '../../components/StudioAnimatedIcon';
import { useTranslation } from '../../i18n';
import {
  AccountCardActions,
  AccountCardState,
  AccountAnomaly,
  AccountCardUiModel,
  AccountOperationFeedback,
  effectiveProChannelTier,
  formatAccountCardDate,
  formatQuotaPercent,
  isQuotaTrulyExhausted,
  isSnapshotCredentialExpired,
  isProxyValid,
  isServingInCurrentTab,
  accountMarqueeBeamCount,
  effectiveGeminiActive,
  effectiveArgonActive,
  effectiveClaudeActive,
  maskEmail,
  normalizedDisplayGroups,
  resolveAccountTier,
  resolveQuotaPercent,
  quotaColorVar,
  resetDisplayText,
  type AccountModelTab,
} from './types';
import { familyQuotaBuckets, lowestQuota } from './quotaBuckets.ts';
import { resolveAccountTierStyle, type TierBadgeStyle } from './tierBadge';

// ============================================================================
// 徽章配色（1:1 对齐 StudioBadgeColors）
// ============================================================================

type BadgeStyle = TierBadgeStyle;

function proxyBadgeStyle(isDark: boolean): BadgeStyle {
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

function suspendedBadgeStyle(isDark: boolean): BadgeStyle {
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

function errorBadgeStyle(isDark: boolean): BadgeStyle {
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

// ============================================================================
// 微徽章组件
// ============================================================================

/** 通用 18px 全圆角柔光胶囊 */
const PillBadge: React.FC<{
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
const SuspendedBadge: React.FC<{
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

/** 负载均衡池成员徽章 */
const RoundRobinPoolBadge: React.FC<{ isDark: boolean }> = ({ isDark }) => {
  const { t } = useTranslation();
  return (
    <StudioTooltip text={t('accountsBadgeRoundRobinPoolTooltip')} position="below">
      <PillBadge
        style={{
          bg: 'var(--studio-badge-active-bg)',
          text: 'var(--studio-badge-active-fg, #075985)',
          border: 'var(--studio-badge-active-border)',
        }}
        icon={<Repeat size={10} />}
        isDark={isDark}
      >
        {t('accountsBadgeRoundRobinPool')}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 接力服务中徽章 */
const RelayServingBadge: React.FC<{ isDark: boolean }> = ({ isDark }) => {
  const { t } = useTranslation();
  return (
    <StudioTooltip text={t('accountsBadgeRelayServingTooltip')} position="below">
      <PillBadge
        style={{
          bg: 'var(--studio-badge-active-bg)',
          text: 'var(--studio-badge-active-fg, #075985)',
          border: 'var(--studio-badge-active-border)',
        }}
        dot
        isDark={isDark}
      >
        {t('accountsBadgeRelayServing')}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 临期优先代跑服务中徽章 */
const ExpiringServingBadge: React.FC<{ isDark: boolean }> = ({ isDark }) => {
  const { t } = useTranslation();
  return (
    <StudioTooltip text={t('accountsBadgeExpiringServingTooltip')} position="below">
      <PillBadge
        style={{
          bg: 'var(--studio-badge-active-bg)',
          text: 'var(--studio-badge-active-fg, #075985)',
          border: 'var(--studio-badge-active-border)',
        }}
        dot
        isDark={isDark}
      >
        {t('accountsBadgeExpiringServing')}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 模型分流服务中徽章 */
const ModelDispatchServingBadge: React.FC<{ isDark: boolean }> = ({ isDark }) => {
  const { t } = useTranslation();
  return (
    <StudioTooltip text={t('relayDialogStrategyModelDispatchTooltip')} position="below">
      <PillBadge
        style={{
          bg: 'var(--studio-badge-active-bg)',
          text: 'var(--studio-badge-active-fg, #075985)',
          border: 'var(--studio-badge-active-border)',
        }}
        dot
        isDark={isDark}
      >
        {t('accountsPoolStrategyModelDispatch')}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 会话绑定徽章（支持悬浮展示会话标题与点击跳转） */
const SessionBoundBadge: React.FC<{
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
const ProxyConfigBadge: React.FC<{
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

/** 账号异常状态微徽章（悬浮展示原始报错，点击唤起诊断弹窗） */
const AccountAnomalyBadge: React.FC<{
  anomaly: AccountAnomaly;
  isDark: boolean;
  onClick?: () => void;
}> = ({ anomaly, isDark, onClick }) => {
  const { t } = useTranslation();
  const style = errorBadgeStyle(isDark);
  const tooltip = `${anomaly.rawError}\n${t('accountsAnomalyViewMoreHint')}`;
  return (
    <StudioTooltip text={tooltip} position="below" maxWidth={360}>
      <PillBadge style={style} icon={<CircleAlert size={10} />} onClick={onClick} isDark={isDark}>
        {anomaly.badgeLabel}
      </PillBadge>
    </StudioTooltip>
  );
};

/** 使用中来自真实会话；其余颜色只说明当前快照的模型状态。 */
const ModelStatusDot: React.FC<{
  availability: AccountModelAvailability;
  modelFamily: string;
  isDark: boolean;
}> = ({ availability, modelFamily, isDark }) => {
  const { t } = useTranslation();
  const labels = {
    using: 'accountsModelUsing', available: 'accountsModelAvailable', exhausted: 'accountsModelExhausted',
    disabled: 'accountsModelDisabled', unknown: 'accountsModelUnknown', 'account-error': 'accountsModelAccountError',
  } as const;
  const isActive = availability.state === 'active';
  const color = availability.state === 'error' ? 'var(--studio-status-error, #B91C1C)'
    : isActive ? `var(--studio-model-${modelFamily.toLowerCase()}, var(--md-sys-color-primary))`
    : availability.state === 'available' ? 'var(--studio-status-success, #065F46)'
    : 'var(--studio-text-muted, #4B5B70)';
  const statusLabel = t(isActive ? 'accountsModelUsing' : labels[availability.reason]);
  const tooltip = `${modelFamily} · ${statusLabel}`;
  return (
    <StudioTooltip text={isActive ? statusLabel : tooltip} delay={100}>
      <span role="img" aria-label={tooltip} data-model-state={availability.state}
        className="relative ml-1 inline-flex h-5 w-5 shrink-0 items-center justify-center"
        style={{ color }}>
        <span aria-hidden="true"
          className={isActive ? 'studio-model-status-pulse absolute h-4 w-4 rounded-full border-2 border-current' : 'absolute h-3 w-3 rounded-full'}
          style={isActive ? undefined : { backgroundColor: color, opacity: isDark ? 0.25 : 0.16 }} />
        <span aria-hidden="true"
          className={`relative rounded-full ${isActive ? 'h-2 w-2' : 'h-1.5 w-1.5'}`}
          style={{
            backgroundColor: color,
            boxShadow: isActive ? '0 0 0 3px color-mix(in srgb, currentColor 18%, transparent), 0 0 8px color-mix(in srgb, currentColor 45%, transparent)' : undefined,
          }} />
      </span>
    </StudioTooltip>
  );
};

// ============================================================================
// 单条环形配额行（1:1 对齐 RingQuotaRow）
// ============================================================================

const RingQuotaRow: React.FC<{
  title: string;
  percentage: number;
  resetTimeEpochSeconds?: number;
  isExhausted: boolean;
  isBlockedByWeekly: boolean;
  weeklyResetCountdown?: string | null;
  unavailable?: boolean;
  prominentTitle?: boolean;
  titleTrailing?: React.ReactNode;
  descriptionOverride?: string;
  isDark: boolean;
}> = ({
  title,
  percentage,
  resetTimeEpochSeconds,
  isExhausted,
  isBlockedByWeekly,
  weeklyResetCountdown,
  unavailable = false,
  prominentTitle = false,
  titleTrailing,
  descriptionOverride,
  isDark,
}) => {
  const { t, s } = useTranslation();
  const pct = unavailable || isExhausted ? 0 : Math.min(Math.max(percentage ?? 0, 0), 100);
  const barColor = unavailable || isBlockedByWeekly
    ? 'var(--studio-text-muted, #4B5B70)'
    : quotaColorVar(pct);

  const [description, formattedDate] = unavailable
    ? [descriptionOverride || t('accountsQuotaUnknown'), null]
    : descriptionOverride ? [descriptionOverride, null] : resetDisplayText(
    {
      id: '',
      displayName: '',
      window: '5h',
      remainingFraction: pct / 100,
      percentage: pct,
      isExhausted,
      resetTimeEpochSeconds,
    },
    s as unknown as Record<string, string>
  );

  const descText =
    isBlockedByWeekly && !formattedDate
      ? t('accountsQuotaWaitWeeklyReset', { countdown: weeklyResetCountdown ?? '' })
      : description;

  const animatedPct = useAnimatedQuotaPercentage(pct, 400);

  return (
    <div className="flex h-11 w-full items-center justify-between">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-1">
        <div className="flex items-center gap-1">
          <span
            title={title}
            className={prominentTitle ? 'truncate text-[14px] font-bold' : 'text-[12px] font-medium'}
            style={{ color: prominentTitle && !unavailable
              ? 'var(--md-sys-color-on-surface)'
              : 'var(--md-sys-color-on-surface-variant, #475569)' }}
          >
            {title}
          </span>
          {titleTrailing}
          {isBlockedByWeekly && (
            <span
              className="rounded-[3px] border px-1 text-[10px] font-medium leading-[14px]"
              style={{
                backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${
                  isDark ? 50 : 80
                }%, transparent)`,
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
                color: 'var(--studio-text-muted, #4B5B70)',
              }}
            >
              {s.accountsQuotaWeeklyExhaustedBadge}
            </span>
          )}
        </div>
        <span
          className="truncate text-[11px] leading-tight"
          style={{
            color: unavailable || isBlockedByWeekly
              ? 'var(--studio-text-muted, #4B5B70)'
              : 'var(--md-sys-color-on-surface-variant, #475569)',
          }}
        >
          {descText}
          {formattedDate && (
            <span className="font-mono" style={{ color: 'var(--studio-text-muted, #4B5B70)' }}>
              {' '}
              ({formattedDate})
            </span>
          )}
        </span>
      </div>

      <div className="flex shrink-0 items-center gap-1.5">
        <span
          className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap"
          style={{ color: barColor }}
        >
          {unavailable ? '—' : `${formatQuotaPercent(animatedPct)}%`}
        </span>
        <StudioCircularGauge percentage={pct} barColor={barColor} size={24} strokeWidth={4} />
      </div>
    </div>
  );
};

const MissingQuotaRow: React.FC<{ label: string; description: string }> = ({ label, description }) => {
  return (
    <div className="flex h-11 w-full items-center justify-between">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
        <span className="text-[12px] font-semibold text-[var(--studio-text-tertiary)]">
          {label}
        </span>
        <span className="text-[11px] text-[var(--studio-text-muted)]">
          {description}
        </span>
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        <span className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap text-[var(--studio-text-muted)]">--%</span>
        <StudioCircularGauge percentage={0} barColor="transparent" size={24} strokeWidth={4} />
      </div>
    </div>
  );
};

/** 环形配额矩阵区块（1:1 对齐 RingQuotaMatrixBlock） */
const RingQuotaMatrixBlock: React.FC<{
  groups: QuotaGroup[];
  isDark: boolean;
  modelTab: AccountModelTab;
  isRefreshing: boolean;
  availability: AccountModelAvailability;
  isForbidden: boolean;
  isError: boolean;
  /** 配额区状态文案覆盖（优先使用异常徽章文案，如「无可用许可」） */
  statusLabel?: string | null;
  headerTrailing?: React.ReactNode;
  features?: FeatureModelCapability[];
  onScreenClaude?: (() => void) | null;
}> = ({
  groups,
  isDark,
  modelTab,
  isRefreshing,
  availability,
  isForbidden,
  isError,
  statusLabel,
  headerTrailing,
  features,
  onScreenClaude,
}) => {
  const { t } = useTranslation();
  const family = modelTab === 'GEMINI' ? 'gemini' : 'claude';
  const familyLabel = modelTab === 'GEMINI' ? 'Gemini' : 'Claude';
  const group = groups.find((g) => (g.family || '').toLowerCase() === family);

  const fiveHour = lowestQuota(familyQuotaBuckets(groups, family, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, family, 'weekly'));

  const isWeeklyExhausted = isQuotaTrulyExhausted(weekly);

  const header = (
    <div className="flex h-6 w-full items-center justify-between">
      <div className="flex items-center gap-1.5">
        <span
          className="text-[14px] font-bold"
          style={{
            color: group
              ? 'var(--md-sys-color-on-surface, #0F172A)'
              : 'var(--studio-text-muted, #4B5B70)',
          }}
        >
          {t('accountsModelFamily', { label: familyLabel })}
        </span>
        <button
          type="button"
          onClick={(e) => {
            if (modelTab === 'CLAUDE' && onScreenClaude) {
              e.stopPropagation();
              onScreenClaude();
            }
          }}
          className={`inline-flex items-center ${
            modelTab === 'CLAUDE' && onScreenClaude
              ? 'cursor-pointer transition-transform hover:scale-105 active:scale-95'
              : 'cursor-default'
          }`}
          title={modelTab === 'CLAUDE' && onScreenClaude ? t('claudeScreeningTitle') : undefined}
        >
          <ModelStatusDot availability={availability} modelFamily={familyLabel} isDark={isDark} />
        </button>

      </div>
      {headerTrailing && <div className="flex items-center gap-1">{headerTrailing}</div>}
    </div>
  );

  if (!group) {
    const statusText = statusLabel || (isForbidden
      ? t('accountsQuotaRestricted')
      : isError
        ? t('accountsQuotaFetchFailed')
        : t('accountsNoQuotaData'));
    return (
      <div className="flex w-full flex-col gap-1.5 py-0.5">
        {header}
        {[t('accountsQuotaFiveHour'), t('accountsQuotaWeekly')].map((label) => (
          <div key={label} className="flex h-11 w-full items-center justify-between">
            <div className="flex min-w-0 flex-1 flex-col gap-0.5 pr-2">
              <span
                className="text-[12px] font-semibold"
                style={{
                  color: 'var(--studio-text-muted, #4B5B70)',
                }}
              >
                {label}
              </span>
              <span
                className="truncate text-[11px]"
                style={{
                  color:
                    isForbidden || isError
                      ? 'var(--studio-text-error, #7F1D1D)'
                      : 'var(--md-sys-color-on-surface-variant, #475569)',
                }}
              >
                {isRefreshing ? t('accountsFetchingQuota') : statusText}
              </span>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              <span
                className="min-w-[64px] text-right font-mono text-[15.5px] font-bold tabular-nums whitespace-nowrap"
                style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
              >
                --%
              </span>
              <StudioCircularGauge
                percentage={0}
                barColor="transparent"
                size={24}
                strokeWidth={4}
              />
            </div>
          </div>
        ))}
        <div className="pt-0.5">
          <FeatureCapabilityBadges
            features={features ?? []}
            isDark={isDark}
            emptyLabel={t('accountsNoFeatureModels')}
          />
        </div>
      </div>
    );
  }

  return (
    <div className="flex w-full flex-col gap-1.5 py-0.5">
      {header}
      {fiveHour ? (
        <RingQuotaRow
          title={t('accountsQuotaFiveHour')}
          percentage={resolveQuotaPercent(fiveHour)}
          resetTimeEpochSeconds={fiveHour.resetTimeEpochSeconds}
          isExhausted={isQuotaTrulyExhausted(fiveHour)}
          isBlockedByWeekly={isWeeklyExhausted}
          weeklyResetCountdown={weekly ? String(weekly.resetTimeEpochSeconds ?? '') : null}
          isDark={isDark}
        />
      ) : (
        <MissingQuotaRow label={t('accountsQuotaFiveHour')} description={t('accountsNoQuotaData')} />
      )}
      {weekly ? (
        <RingQuotaRow
          title={t('accountsQuotaWeekly')}
          percentage={resolveQuotaPercent(weekly)}
          resetTimeEpochSeconds={weekly.resetTimeEpochSeconds}
          isExhausted={isQuotaTrulyExhausted(weekly)}
          isBlockedByWeekly={false}
          isDark={isDark}
        />
      ) : (
        <MissingQuotaRow label={t('accountsQuotaWeekly')} description={t('accountsNoQuotaData')} />
      )}
      <div className="pt-0.5">
        <FeatureCapabilityBadges
          features={features ?? []}
          isDark={isDark}
          emptyLabel={t('accountsNoFeatureModels')}
        />
      </div>
    </div>
  );
};

// ============================================================================
// 卡片操作按钮（1:1 对齐 StudioCardActionButton）
// ============================================================================

const CardActionButton: React.FC<{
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
      onMouseEnter={(e) => {
        events.onMouseEnter?.(e);
        setHovered(true);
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

  const buttonElement = animation ? (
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

// ============================================================================
// 紧凑配额横条（精简模式专用）
// ============================================================================

const CompactQuotaBar: React.FC<{
  label: string;
  percentage?: number;
  resetTimeEpochSeconds?: number;
  isExhausted?: boolean;
  unavailable?: boolean;
  descriptionOverride?: string;
  isBlockedByWeekly?: boolean;
  activeColor?: string;
  activeStatusLabel?: string;
}> = ({
  label,
  percentage,
  resetTimeEpochSeconds,
  isExhausted = false,
  unavailable = false,
  descriptionOverride,
  isBlockedByWeekly = false,
  activeColor,
  activeStatusLabel,
}) => {
  const { t, s } = useTranslation();
  const pct = unavailable || isExhausted ? 0 : Math.min(Math.max(percentage ?? 0, 0), 100);
  const barColor = unavailable || isBlockedByWeekly
    ? 'var(--studio-text-muted, #4B5B70)'
    : quotaColorVar(pct);

  const [description, formattedDate] = unavailable
    ? [descriptionOverride || t('accountsQuotaUnknown'), null]
    : descriptionOverride
    ? [descriptionOverride, null]
    : resetDisplayText(
        {
          id: '',
          displayName: '',
          window: '5h',
          remainingFraction: pct / 100,
          percentage: pct,
          isExhausted,
          resetTimeEpochSeconds,
        },
        s as unknown as Record<string, string>
      );

  const tooltipText = `${label}: ${description}${formattedDate ? ` (${formattedDate})` : ''} · ${
    unavailable ? '--%' : `${formatQuotaPercent(pct)}%`
  }${activeStatusLabel ? ` · ${activeStatusLabel}` : ''}`;

  return (
    <StudioTooltip text={tooltipText} position="below">
      <div className="flex h-4 w-full cursor-pointer items-center gap-2">
        <span
          className={`flex w-11 shrink-0 items-center gap-1 text-[11px] ${
            activeColor ? 'font-semibold' : 'font-medium'
          }`}
          style={{
            color: activeColor ?? 'var(--studio-text-secondary,#334155)',
          }}
        >
          <span className="truncate">{label}</span>
          {activeColor && (
            <span
              aria-hidden="true"
              className="relative inline-flex h-2 w-2 shrink-0 items-center justify-center"
              style={{ color: activeColor }}
            >
              <span className="studio-model-status-pulse absolute h-2 w-2 rounded-full border border-current" />
              <span
                className="relative h-1.5 w-1.5 rounded-full"
                style={{ backgroundColor: activeColor }}
              />
            </span>
          )}
        </span>
        <div className="relative h-1.5 flex-1 overflow-hidden rounded-full bg-[var(--md-sys-color-surface-container-highest)]">
          <div
            className="h-full rounded-full transition-all duration-300"
            style={{
              width: unavailable ? '0%' : `${pct}%`,
              backgroundColor: barColor,
            }}
          />
        </div>
        <span
          className="min-w-[44px] shrink-0 text-right font-mono text-[11px] font-bold tabular-nums whitespace-nowrap"
          style={{ color: barColor }}
        >
          {unavailable ? '--%' : `${formatQuotaPercent(pct)}%`}
        </span>
      </div>
    </StudioTooltip>
  );
};

// ============================================================================
// 旗舰与受限特性模型能力微徽标（自适应支持 Argon, Hydrogen, Carbon, Claude 5.5+ 等）
// ============================================================================

const FeatureCapabilityBadges: React.FC<{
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
        const shortLabel = formatCompactFeatureLabel(feat);

        // 统一芯片外观：可用与即将停供共用浅中性底（不单独铺警告底色），不可用统一虚线弱化；语义由前置圆点区分
        const bg = isDisabled
          ? 'transparent'
          : `color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) ${isDark ? 72 : 88}%, transparent)`;

        const text = isDisabled
          ? 'var(--studio-text-muted, #4B5B70)'
          : 'var(--md-sys-color-on-surface, #0F172A)';

        const border = isDisabled
          ? `color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) ${isDark ? 60 : 80}%, transparent)`
          : 'transparent';

        const dotBg = isDisabled
          ? 'var(--studio-badge-error-dot, #B91C1C)'
          : isNotice
          ? 'var(--studio-badge-warning-dot, #92400E)'
          : 'var(--studio-badge-success-dot, #065F46)';

        return (
          <StudioTooltip key={feat.key} text={tooltip} position="below" className="max-w-full">
            <span
              data-feature-status={feat.status}
              className={`inline-flex h-[21px] max-w-full items-center gap-1.5 rounded-[5px] border px-[7px] text-[11px] font-semibold leading-none whitespace-nowrap select-none cursor-default transition-all hover:brightness-95 ${
                isDisabled ? 'border-dashed' : ''
              }`}
              style={{
                backgroundColor: bg,
                color: text,
                borderColor: border,
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full shrink-0"
                style={{
                  backgroundColor: dotBg,
                }}
              />
              <span className="truncate">{shortLabel}</span>
            </span>
          </StudioTooltip>
        );
      })}
    </div>
  );
};

// ============================================================================
// 卡片下拉菜单（常规与精简模式共享）
// ============================================================================

const AccountCardMenu: React.FC<{
  open: boolean;
  onClose: () => void;
  actions: AccountCardActions;
  state: AccountCardState;
  s: any;
  t: any;
  includeActions?: boolean;
}> = ({ open, onClose, actions, state, s, t, includeActions = false }) => {
  const isIdeActive = state.isIdeActive ?? false;
  const isAppCliActive = state.isAppCliActive ?? false;
  const isAppActive = state.isAppActive ?? false;
  const isAnyActive = isIdeActive || isAppCliActive || isAppActive;
  const isSwitching = state.isSwitching ?? false;
  const isRefreshing = state.isRefreshing ?? false;

  return (
    <StudioDropdownMenu open={open} onClose={onClose} align="right" minWidth={200}>
      {includeActions && (
        <>
          <StudioDropdownMenuItem
            text={isAnyActive ? t('accountsSyncToOtherHost') : t('accountsSetAsActiveTooltip')}
            animation={repeat}
            leadingIcon={<Repeat size={16} />}
            disabled={isSwitching}
            onClick={() => {
              onClose();
              actions.onSetActive();
            }}
          />
          <StudioDropdownMenuItem
            text={isRefreshing ? t('accountsRefreshingTooltip') : t('accountsRefreshThisTooltip')}
            animation={isRefreshing ? undefined : refresh}
            leadingIcon={
              <RefreshIcon
                size={16}
                className={isRefreshing ? 'animate-spin' : undefined}
                style={{
                  color: isRefreshing ? 'var(--md-sys-color-primary, #0284C7)' : undefined,
                }}
              />
            }
            disabled={isRefreshing}
            onClick={() => {
              onClose();
              actions.onRefresh();
            }}
          />
          <StudioMenuDivider />
        </>
      )}
      {actions.onTogglePin && (
      <StudioDropdownMenuItem
        text={t(state.isPinned ? 'accountsUnpinAccount' : 'accountsPinAccount')}
        animation={bookmark}
        interaction="hover"
        active={state.isPinned}
        leadingIcon={<Pin size={16} />}
        onClick={() => {
          onClose();
          actions.onTogglePin?.();
        }}
      />
    )}
    {actions.onManageTags && (
      <StudioDropdownMenuItem
        text={s.accountsTagManage}
        animation={tag}
        leadingIcon={<Tags size={16} />}
        onClick={() => {
          onClose();
          actions.onManageTags?.();
        }}
      />
    )}
    <StudioDropdownMenuItem
      text={s.accountsCopyToken}
      animation={key}
      leadingIcon={<Key size={16} />}
      onClick={() => {
        onClose();
        actions.onCopyToken();
      }}
    />
    {actions.onWake && (
      <StudioDropdownMenuItem
        text={s.accountsWakeMenuLabel}
        animation={zap}
        leadingIcon={<Zap size={16} />}
        onClick={() => {
          onClose();
          actions.onWake?.();
        }}
      />
    )}
    {actions.onConfigureProxy && (
      <StudioDropdownMenuItem
        text={s.accountsProxyConfigTitle}
        animation={globe}
        leadingIcon={<Network size={16} />}
        onClick={() => {
          onClose();
          actions.onConfigureProxy?.();
        }}
      />
    )}
    {state.isDebugMode && actions.onDebugAPI && (
      <StudioDropdownMenuItem
        text={t('accountsDebugApiMenu')}
        animation={code}
        leadingIcon={<Braces size={16} />}
        onClick={() => {
          onClose();
          actions.onDebugAPI?.();
        }}
      />
    )}
    <StudioMenuDivider />
    <StudioDropdownMenuItem
      text={s.accountsDeleteThisTooltip}
      isDestructive
      animation={trash2}
      leadingIcon={<Trash2 size={16} />}
      onClick={() => {
        onClose();
        actions.onDelete();
      }}
    />
  </StudioDropdownMenu>
  );
};

// ============================================================================
// 主卡片
// ============================================================================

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

/**
 * Antigravity Studio 现代化账号卡片（1:1 对齐 CMP `components/StudioAccountCard.kt`）
 *
 * 结构：身份行（邮箱 + 备注 + 订阅徽章）→ 环形配额矩阵（含运行时状态徽章）→ 底部时间戳与操作栏。
 * 活跃服务时叠加跑马灯流光边框与呼吸光晕。
 */
interface AccountFullCardBodyProps {
  displayEmail: string;
  account: AccountCardUiModel;
  actions: AccountCardActions;
  isAnyActive: boolean;
  hostTooltip: string;
  isAuthFailed: boolean;
  tier: string | null;
  tierStyle: BadgeStyle | null;
  tierTooltip: string | null;
  tierLabelMap: Record<string, string>;
  groups: QuotaGroup[];
  isDark: boolean;
  modelTab: AccountModelTab;
  isRefreshing: boolean;
  geminiAvailability: AccountModelAvailability;
  claudeAvailability: AccountModelAvailability;
  isRestricted: boolean;
  isAnomaly: boolean;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  anomaly: AccountAnomaly | null;
  hasRuntimeBadges: boolean | React.ReactNode;
  currentRuntimeBadges: React.ReactNode;
  proxy: AccountProxyConfig | null | undefined;
  onOpenAnomaly?: () => void;
  argonAvailability: AccountModelAvailability;
  relayBadges: (group: SchedulingGroup, active: boolean) => React.ReactNode;
  argonWeekly: ModelQuotaInfo | null | undefined;
  argon: ReturnType<typeof argonQuotaDisplay>;
  effectiveArgonActive: boolean;
  features: FeatureModelCapability[];
  isDebugMode?: boolean;
  diagnosis: AccountUrgencyDiagnosis | null;
  argonDiagnosis: AccountUrgencyDiagnosis | null;
  operationFeedback: AccountOperationFeedback | null;
  timeStr: string;
  feedbackColor: string;
  quotaRefreshState?: QuotaRefreshState;
  isRefreshingNow: boolean;
  switchFeedback: AccountOperationFeedback | null;
  isSwitching: boolean;
  refreshFeedback: AccountOperationFeedback | null;
  menuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
  state: AccountCardState;
  feedbackIcon: (fb: AccountOperationFeedback | null) => React.ReactNode;
  s: any;
  t: (key: any, params?: any) => string;
}

const AccountFullCardBody: React.FC<AccountFullCardBodyProps> = ({
  displayEmail,
  account,
  actions,
  isAnyActive,
  hostTooltip,
  isAuthFailed,
  tier,
  tierStyle,
  tierTooltip,
  tierLabelMap,
  groups,
  isDark,
  modelTab,
  isRefreshing,
  geminiAvailability,
  claudeAvailability,
  isRestricted,
  isAnomaly,
  quotaSnapshot,
  anomaly,
  hasRuntimeBadges,
  currentRuntimeBadges,
  proxy,
  onOpenAnomaly,
  argonAvailability,
  relayBadges,
  argonWeekly,
  argon,
  effectiveArgonActive,
  features,
  isDebugMode,
  diagnosis,
  argonDiagnosis,
  operationFeedback,
  timeStr,
  feedbackColor,
  quotaRefreshState,
  isRefreshingNow,
  switchFeedback,
  isSwitching,
  refreshFeedback,
  menuOpen,
  setMenuOpen,
  state,
  feedbackIcon,
  s,
  t,
}) => {
  const standardGeminiFeatures = useMemo(
    () => features.filter((f) => f.family === 'gemini' && f.quotaPool === 'standard'),
    [features]
  );
  const advancedGeminiFeatures = useMemo(
    () => features.filter((f) => f.family === 'gemini' && f.quotaPool === 'advanced'),
    [features]
  );
  const claudeFeatures = useMemo(
    () => features.filter((f) => f.family === 'claude'),
    [features]
  );

  return (
    <div className="flex w-full flex-1 flex-col gap-2 px-4 py-3.5">
      {/* 1. 身份行：邮箱 + 备注（左） + 订阅徽章（右） */}
      <div className="flex h-6 w-full items-center justify-between">
        <div className="flex min-w-0 flex-1 items-center pr-1.5">
          <StudioTooltip text={t('accountsEmailTooltip', { email: displayEmail })} position="below">
            <button
              type="button"
              onClick={() => actions.onCopyEmail?.()}
              className="flex min-w-0 max-w-full cursor-pointer items-center gap-1 rounded px-0.5 py-0.5 text-left transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <span
                className="truncate text-[14px] font-semibold"
                style={{ color: 'var(--studio-text-primary, #0F172A)' }}
              >
                {displayEmail}
              </span>
              {account.customNote && account.customNote.trim() !== '' && (
                <span
                  className="truncate text-[12px] font-medium"
                  style={{ color: 'var(--studio-text-secondary, #334155)' }}
                >
                  ({account.customNote.trim()})
                </span>
              )}
            </button>
          </StudioTooltip>
          {isAnyActive && (
            <StudioTooltip text={hostTooltip} position="below">
              <span
                className="ml-1.5 inline-flex h-5 shrink-0 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide whitespace-nowrap select-none"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--studio-status-success-container, #E6F2EC) 85%, transparent)',
                  color: 'var(--studio-status-on-success-container, #064E3B)',
                  borderColor: 'color-mix(in srgb, var(--studio-status-success, #065F46) 30%, transparent)',
                }}
              >
                {t('accountsHostBadgeCurrent')}
              </span>
            </StudioTooltip>
          )}
        </div>

        {((state.preferredModels?.length ?? 0) > 0 || (!isAuthFailed && tier != null && tierStyle)) && (
          <div className="flex shrink-0 items-center gap-1.5">
            {(state.preferredModels?.length ?? 0) > 0 && (
              <StudioTooltip
                text={t('accountsModelRestrictedBadgeTooltip', { models: state.preferredModels!.join(' · ') })}
                position="below"
              >
                <button
                  type="button"
                  onClick={() => actions.onConfigureModelDispatch?.()}
                  className="inline-flex h-5 cursor-pointer items-center gap-1 rounded border px-1.5 text-[10px] font-semibold leading-none whitespace-nowrap transition-opacity hover:opacity-85"
                  style={{
                    backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container, #E0F2FE) 72%, transparent)',
                    color: 'var(--md-sys-color-on-secondary-container, #0369A1)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-secondary, #0284C7) 30%, transparent)',
                  }}
                >
                  <GitBranch size={10} />
                  <span>{t('accountsModelRestrictedBadge', { count: state.preferredModels!.length })}</span>
                </button>
              </StudioTooltip>
            )}
            {!isAuthFailed && tier != null && tierStyle && (
              tierTooltip ? (
                <StudioTooltip text={tierTooltip} position="below">
                  <span
                    className="inline-flex h-5 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide"
                    style={{
                      backgroundColor: tierStyle.bg,
                      color: tierStyle.text,
                      borderColor: tierStyle.border,
                    }}
                  >
                    {tierLabelMap[tier]}
                  </span>
                </StudioTooltip>
              ) : (
                <span
                  className="inline-flex h-5 items-center rounded border px-1.5 text-[11px] font-bold leading-none tracking-wide"
                  style={{
                    backgroundColor: tierStyle.bg,
                    color: tierStyle.text,
                    borderColor: tierStyle.border,
                  }}
                >
                  {tierLabelMap[tier]}
                </span>
              )
            )}
          </div>
        )}
      </div>

      {/* 2. 环形配额矩阵 + 运行时状态徽章 */}
      <RingQuotaMatrixBlock
        groups={groups}
        isDark={isDark}
        modelTab={modelTab}
        isRefreshing={isRefreshing}
        availability={modelTab === 'GEMINI' ? geminiAvailability : claudeAvailability}
        isForbidden={isRestricted}
        isError={!!quotaSnapshot?.isError || (isAnomaly && !isRestricted)}
        statusLabel={anomaly?.badgeLabel ?? null}
        features={modelTab === 'GEMINI' ? standardGeminiFeatures : claudeFeatures}
        onScreenClaude={actions.onScreenClaude}
        headerTrailing={
          hasRuntimeBadges ? (
            <>
              {currentRuntimeBadges}
              {isProxyValid(proxy) && proxy && (
                <ProxyConfigBadge
                  protocol={proxy.protocol}
                  host={proxy.host}
                  port={proxy.port}
                  isDark={isDark}
                  onConfigureProxy={actions.onConfigureProxy}
                />
              )}
              {anomaly != null && (
                <AccountAnomalyBadge anomaly={anomaly} isDark={isDark} onClick={onOpenAnomaly || (() => {})} />
              )}
            </>
          ) : null
        }
      />

      {modelTab === 'GEMINI' && (
        <div
          className="w-full shrink-0 border-t py-2"
          style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
        >
          <RingQuotaRow
            title={t('accountsArgonWeekly')}
            titleTrailing={
              <>
                <ModelStatusDot availability={argonAvailability} modelFamily="Argon" isDark={isDark} />
                {relayBadges('gemini-argon', effectiveArgonActive)}
              </>
            }
            percentage={resolveQuotaPercent(argonWeekly)}
            resetTimeEpochSeconds={argonWeekly?.resetTimeEpochSeconds}
            isExhausted={isQuotaTrulyExhausted(argonWeekly)}
            isBlockedByWeekly={false}
            unavailable={!argonWeekly}
            prominentTitle
            descriptionOverride={argon?.state === 'shared' ? t('accountsArgonShared') : undefined}
            isDark={isDark}
          />
          <div className="pt-1.5">
            <FeatureCapabilityBadges
              features={advancedGeminiFeatures}
              isDark={isDark}
              emptyLabel={t('accountsNoAdvancedFeatureModels')}
            />
          </div>
        </div>
      )}

      {/* 分组诊断不跨额度池相加，也不代表实际 SWRR 权重。 */}
      {isDebugMode && diagnosis && (
        <div
          className="mt-auto w-full border-t pt-2"
          title={t('accountsQuotaUrgencyHint')}
          style={{ borderColor: 'var(--md-sys-color-outline-variant)', color: 'var(--md-sys-color-on-surface-variant)' }}
        >
          <table className="w-full table-fixed text-[11px] leading-5">
            <caption className="mb-1 text-left text-[10px] font-medium tracking-wide">
              {t('accountsQuotaDebugScores')}
            </caption>
            <thead>
              <tr className="text-right">
                <th scope="col" className="text-left font-normal">{t('accountsQuotaScoreGroup')}</th>
                <th scope="col" className="font-normal">{t('accountsWeeklyUrgencyScore')}</th>
                <th scope="col" className="font-normal">{t('accountsFiveHourUrgencyScore')}</th>
                <th scope="col" className="font-normal">{t('accountsCombinedUrgencyScore')}</th>
              </tr>
            </thead>
            <tbody className="text-right font-mono tabular-nums">
              <tr>
                <th scope="row" className="text-left font-sans font-medium">{modelTab === 'CLAUDE' ? 'Claude' : 'Gemini'}</th>
                <td>{diagnosis.formattedWeeklyScore}</td>
                <td>{diagnosis.formattedFiveHourScore}</td>
                <td className="font-bold">{diagnosis.formattedCombinedScore}</td>
              </tr>
              {argonDiagnosis && (
                <tr>
                  <th scope="row" className="text-left font-sans font-medium">Argon</th>
                  {argon?.state === 'shared' ? (
                    <td colSpan={3} className="font-sans">{t('accountsQuotaScoreShared')}</td>
                  ) : argon?.state === 'disabled' ? (
                    <td colSpan={3} className="font-sans">{t('accountsModelDisabled')}</td>
                  ) : (
                    <>
                      <td>{argonDiagnosis.formattedWeeklyScore}</td>
                      <td>{argonDiagnosis.formattedFiveHourScore}</td>
                      <td className="font-bold">{argonDiagnosis.formattedCombinedScore}</td>
                    </>
                  )}
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      {/* 3. 底部元数据与操作栏 */}
      <div className="mt-auto flex h-[34px] w-full shrink-0 items-center justify-between">
        <div className="flex min-w-0 flex-1 items-center gap-2 pr-1">
          <StudioTooltip
            text={operationFeedback?.message ?? t('accountsLastSyncTime', { time: timeStr })}
            className="min-w-0"
          >
            <span
              className="block truncate font-mono text-[11px] font-medium"
              style={{ color: feedbackColor }}
            >
              {operationFeedback?.message ?? timeStr}
            </span>
          </StudioTooltip>
          {isDebugMode && <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} />}
        </div>

        <div className="flex shrink-0 items-center gap-1">
          <CardActionButton
            animation={switchFeedback ? undefined : repeat}
            interaction="click-replay"
            icon={
              switchFeedback ? (
                feedbackIcon(switchFeedback)
              ) : (
                <Repeat size={14} />
              )
            }
            playing={isSwitching}
            rotating={switchFeedback?.kind == null && switchFeedback != null}
            tooltip={
              switchFeedback?.message ??
              (isAnyActive ? t('accountsSyncToOtherHost') : t('accountsSetAsActiveTooltip'))
            }
            enabled={!isSwitching}
            onClick={actions.onSetActive}
          />

          <CardActionButton
            animation={isRefreshingNow || refreshFeedback ? undefined : refresh}
            interaction="click-replay"
            icon={refreshFeedback ? feedbackIcon(refreshFeedback) : <RefreshIcon size={14} />}
            playing={isRefreshingNow}
            tooltip={
              refreshFeedback?.message ??
              (isRefreshingNow ? t('accountsRefreshingTooltip') : t('accountsRefreshThisTooltip'))
            }
            enabled={!isRefreshingNow}
            rotating={isRefreshingNow}
            onClick={() => {
              if (!isRefreshingNow) actions.onRefresh();
            }}
          />

          <div className="relative">
            <CardActionButton
              animation={moreVertical}
              interaction="hover"
              icon={<MoreVertIcon size={14} />}
              tooltip={menuOpen ? '' : t('accountsMoreActionsTooltip')}
              onClick={() => setMenuOpen(true)}
            />
            <AccountCardMenu
              open={menuOpen}
              onClose={() => setMenuOpen(false)}
              actions={actions}
              state={state}
              s={s}
              t={t}
            />
          </div>
        </div>
      </div>
    </div>
  );
};

interface AccountCompactCardBodyProps {
  dotTooltip: string;
  isAnyActive: boolean;
  isServingNow: boolean;
  isGeminiServing: boolean;
  isArgonServing: boolean;
  isClaudeServing: boolean;
  primaryColor: string;
  isAnomaly: boolean;
  displayEmail: string;
  account: AccountCardUiModel;
  actions: AccountCardActions;
  isAuthFailed: boolean;
  tier: string | null;
  tierStyle: BadgeStyle | null;
  tierTooltip: string | null;
  tierLabelMap: Record<string, string>;
  fiveHour: ModelQuotaInfo | null | undefined;
  weekly: ModelQuotaInfo | null | undefined;
  argonWeekly: ModelQuotaInfo | null | undefined;
  argon: ReturnType<typeof argonQuotaDisplay>;
  anomaly: AccountAnomaly | null;
  onOpenAnomaly?: () => void;
  proxy: AccountProxyConfig | null | undefined;
  effectiveBoundCount: number;
  isDebugMode?: boolean;
  quotaRefreshState?: QuotaRefreshState;
  isRefreshingNow: boolean;
  timeStr: string;
  menuOpen: boolean;
  setMenuOpen: (open: boolean) => void;
  state: AccountCardState;
  s: any;
  t: (key: any, params?: any) => string;
}

const AccountCompactCardBody: React.FC<AccountCompactCardBodyProps> = ({
  dotTooltip,
  isAnyActive,
  isServingNow,
  isGeminiServing,
  isArgonServing,
  isClaudeServing,
  primaryColor,
  isAnomaly,
  displayEmail,
  account,
  actions,
  isAuthFailed,
  tier,
  tierStyle,
  tierTooltip,
  tierLabelMap,
  fiveHour,
  weekly,
  argonWeekly,
  argon,
  anomaly,
  onOpenAnomaly,
  proxy,
  effectiveBoundCount,
  isDebugMode,
  quotaRefreshState,
  isRefreshingNow,
  timeStr,
  menuOpen,
  setMenuOpen,
  state,
  s,
  t,
}) => {
  return (
    <div className="flex w-full flex-1 flex-col justify-between gap-1.5 px-3 py-2.5">
      {/* 1. Header: 状态指示点(含当前登录Tooltip) + 邮箱/备注 + Tier + 右侧更多菜单 */}
      <div className="flex h-6 w-full items-center justify-between gap-1.5">
        <div className="flex min-w-0 flex-1 items-center gap-1.5">
          {/* 状态指示点（带 Tooltip 提示当前登录状态） */}
          <StudioTooltip text={dotTooltip} position="below">
            <span
              className="relative flex h-2.5 w-2.5 shrink-0 cursor-pointer items-center justify-center rounded-full transition-transform hover:scale-125"
              style={{
                backgroundColor: isAnyActive
                  ? 'var(--studio-badge-success-dot, #065F46)'
                  : isServingNow
                  ? primaryColor
                  : isAnomaly
                  ? 'var(--studio-badge-warning-dot, #92400E)'
                  : 'var(--studio-icon-muted, #4B5B70)',
                boxShadow: isAnyActive
                  ? '0 0 0 2px color-mix(in srgb, var(--studio-badge-success-dot, #065F46) 24%, transparent)'
                  : isServingNow
                  ? `0 0 0 2px color-mix(in srgb, ${primaryColor} 24%, transparent)`
                  : undefined,
              }}
            />
          </StudioTooltip>

          <StudioTooltip text={t('accountsEmailTooltip', { email: displayEmail })} position="below">
            <button
              type="button"
              onClick={() => actions.onCopyEmail?.()}
              className="flex min-w-0 shrink cursor-pointer items-center gap-1 rounded px-0.5 py-0.5 text-left transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            >
              <span
                className="truncate text-[13px] font-semibold"
                style={{ color: 'var(--studio-text-primary, #0F172A)' }}
              >
                {displayEmail}
              </span>
              {account.customNote && account.customNote.trim() !== '' && (
                <span
                  className="hidden truncate text-[11px] font-medium sm:inline"
                  style={{ color: 'var(--studio-text-secondary, #334155)' }}
                >
                  ({account.customNote.trim()})
                </span>
              )}
            </button>
          </StudioTooltip>

          {(state.preferredModels?.length ?? 0) > 0 && (
            <button
              type="button"
              onClick={() => actions.onConfigureModelDispatch?.()}
              className="inline-flex h-[18px] shrink-0 cursor-pointer items-center gap-0.5 rounded border px-1 text-[10px] font-semibold leading-none whitespace-nowrap"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-secondary-container, #E0F2FE) 72%, transparent)',
                color: 'var(--md-sys-color-on-secondary-container, #0369A1)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-secondary, #0284C7) 30%, transparent)',
              }}
              title={t('accountsModelRestrictedBadgeTooltip', { models: state.preferredModels!.join(' · ') })}
            >
              <GitBranch size={9} />
              <span>{t('accountsModelRestrictedBadge', { count: state.preferredModels!.length })}</span>
            </button>
          )}

          {!isAuthFailed && tier != null && tierStyle && (
            <span
              className="inline-flex h-[18px] shrink-0 items-center rounded border px-1.5 text-[10px] font-bold leading-none whitespace-nowrap select-none"
              style={{
                backgroundColor: tierStyle.bg,
                color: tierStyle.text,
                borderColor: tierStyle.border,
              }}
              title={tierTooltip || undefined}
            >
              {tierLabelMap[tier]}
            </span>
          )}
        </div>

        {/* 右侧微操作栏：精简模式下全部收拢在更多菜单内 */}
        <div className="relative shrink-0">
          <CardActionButton
            animation={moreVertical}
            icon={<MoreVertIcon size={16} />}
            size="sm"
            tooltip={menuOpen ? '' : t('accountsMoreActionsTooltip')}
            onClick={() => setMenuOpen(true)}
          />
          <AccountCardMenu
            open={menuOpen}
            onClose={() => setMenuOpen(false)}
            actions={actions}
            state={state}
            s={s}
            t={t}
            includeActions={true}
          />
        </div>
      </div>

      {/* 2. 紧凑配额条列表 */}
      <div className="flex flex-col gap-1 py-0.5">
        <CompactQuotaBar
          label={t('accountsQuotaFiveHourShort')}
          percentage={resolveQuotaPercent(fiveHour)}
          resetTimeEpochSeconds={fiveHour?.resetTimeEpochSeconds}
          isExhausted={isQuotaTrulyExhausted(fiveHour)}
          unavailable={!fiveHour}
          activeColor={
            isGeminiServing
              ? 'var(--studio-model-gemini)'
              : isClaudeServing
              ? 'var(--studio-model-claude)'
              : undefined
          }
          activeStatusLabel={
            isGeminiServing
              ? t('accountsServingGroupTooltip', { group: 'Gemini' })
              : isClaudeServing
              ? t('accountsServingGroupTooltip', { group: 'Claude' })
              : undefined
          }
        />
        <CompactQuotaBar
          label={t('accountsQuotaWeeklyShort')}
          percentage={resolveQuotaPercent(weekly)}
          resetTimeEpochSeconds={weekly?.resetTimeEpochSeconds}
          isExhausted={isQuotaTrulyExhausted(weekly)}
          unavailable={!weekly}
        />
        {state.modelTab === 'GEMINI' && (
          <CompactQuotaBar
            label={t('accountsQuotaArgonShort')}
            percentage={resolveQuotaPercent(argonWeekly)}
            resetTimeEpochSeconds={argonWeekly?.resetTimeEpochSeconds}
            isExhausted={isQuotaTrulyExhausted(argonWeekly)}
            unavailable={!argonWeekly}
            descriptionOverride={argon?.state === 'shared' ? t('accountsArgonShared') : undefined}
            activeColor={isArgonServing ? 'var(--studio-model-argon)' : undefined}
            activeStatusLabel={
              isArgonServing
                ? t('accountsServingGroupTooltip', { group: t('accountsPoolArgonWeeklyLabel') })
                : undefined
            }
          />
        )}
      </div>

      {/* 3. Footer: 微状态（活跃模型组、异常、代理、会话） + 最后更新时间 */}
      <div className="flex h-4 w-full items-center justify-between text-[10px]">
        <div className="flex min-w-0 items-center gap-1.5 overflow-hidden">
          {isServingNow && (isGeminiServing || isArgonServing || isClaudeServing) && (
            <div className="flex shrink-0 items-center gap-1.5 font-semibold">
              {isGeminiServing && (
                <span
                  className="inline-flex items-center gap-1"
                  style={{ color: 'var(--studio-model-gemini)' }}
                >
                  <span
                    className="h-1.5 w-1.5 rounded-full"
                    style={{ backgroundColor: 'var(--studio-model-gemini)' }}
                  />
                  <span>Gemini</span>
                </span>
              )}
              {isArgonServing && (
                <span
                  className="inline-flex items-center gap-1"
                  style={{ color: 'var(--studio-model-argon)' }}
                >
                  <span
                    className="h-1.5 w-1.5 rounded-full"
                    style={{ backgroundColor: 'var(--studio-model-argon)' }}
                  />
                  <span>{t('accountsPoolArgonWeeklyLabel')}</span>
                </span>
              )}
              {isClaudeServing && (
                <span
                  className="inline-flex items-center gap-1"
                  style={{ color: 'var(--studio-model-claude)' }}
                >
                  <span
                    className="h-1.5 w-1.5 rounded-full"
                    style={{ backgroundColor: 'var(--studio-model-claude)' }}
                  />
                  <span>Claude</span>
                </span>
              )}
            </div>
          )}
          {anomaly != null && (
            <button
              type="button"
              onClick={onOpenAnomaly}
              className="flex items-center gap-1 font-medium text-[var(--studio-text-warning)] truncate cursor-pointer hover:underline"
            >
              <TriangleAlert size={11} className="shrink-0" />
              <span className="truncate">{anomaly.badgeLabel || anomaly.title}</span>
            </button>
          )}
          {proxy && isProxyValid(proxy) && (
            <button
              type="button"
              onClick={() => actions.onConfigureProxy?.()}
              className="inline-flex cursor-pointer items-center gap-0.5 font-medium text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
            >
              <Network size={10} className="shrink-0" />
              <span>{proxy.protocol}:{proxy.port}</span>
            </button>
          )}
          {isServingNow && effectiveBoundCount > 0 && (
            <span className="text-[var(--studio-text-secondary)]">
              {t('accountsBadgeSessionBound', { count: effectiveBoundCount })}
            </span>
          )}
        </div>
        {isDebugMode && <QuotaRefreshCountdown state={quotaRefreshState} isRefreshing={isRefreshingNow} />}
        <span
          className="shrink-0 font-mono text-[10px] text-[var(--studio-text-muted,#4B5B70)]"
          title={t('accountsLastSyncTime', { time: timeStr })}
        >
          {timeStr.split(' ')[1] || timeStr}
        </span>
      </div>
    </div>
  );
};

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
  const { t, s } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  const isPrivacyMode = state.isPrivacyMode ?? false;
  const isIdeActive = state.isIdeActive ?? false;
  const isAppCliActive = state.isAppCliActive ?? false;
  const isAppActive = state.isAppActive ?? false;
  const isSwitching = state.isSwitching ?? false;
  const isRefreshing = state.isRefreshing ?? false;

  const refreshFeedback: AccountOperationFeedback | null = state.refreshFeedback ?? null;
  const switchFeedback: AccountOperationFeedback | null = state.switchFeedback ?? null;

  const effectiveAppCliActive = isAppCliActive || isAppActive;
  const isAnyActive = isIdeActive || effectiveAppCliActive;

  const hostTooltip =
    isIdeActive && effectiveAppCliActive
      ? t('accountsHostTooltipCurrent')
      : isIdeActive
      ? t('accountsHostTooltipIde')
      : t('accountsHostTooltipAppCli');

  const isServingNow = isServingInCurrentTab(state);
  const beamCount = accountMarqueeBeamCount(state);
  const currentFamily = state.modelTab === 'GEMINI' ? 'gemini' : 'claude';
  const activeSessions = (state.activeSessions ?? []).filter(isWorkingAccountSession);
  const sessionLabels = (sessions: typeof activeSessions): [string, string][] => sessions.map((session) =>
    [String(session.session_id || session.id || ''), String(session.title || session.session_id || session.id || '')]);
  const effectiveBoundCount = activeSessions.filter((session) => accountSessionStrategy(session) === 'STICKY_SESSION').length;
  const relayBadges = (group: SchedulingGroup, active: boolean) => {
    const status = state.relayByGroup?.[group];
    const sessions = activeSessions.filter((session) => runtimeSchedulingGroup(session) === group);
    const servingStrategies = active && status?.isServing ? status.servingStrategies ?? [] : [];
    const roundRobin = active && sessions.some((session) => accountSessionStrategy(session) === 'ROUND_ROBIN');
    const stickySessions = active ? sessionLabels(sessions.filter((session) => accountSessionStrategy(session) === 'STICKY_SESSION')) : [];
    const suspended = status?.suspendedBadgeLabel && status.suspendedTooltip;
    if (!suspended && servingStrategies.length === 0 && !roundRobin && stickySessions.length === 0) return null;
    return (
      <>
        {status?.suspendedBadgeLabel && status.suspendedTooltip && (
          <SuspendedBadge label={status.suspendedBadgeLabel} tooltip={status.suspendedTooltip} isDark={isDark} />
        )}
        {servingStrategies.includes('FAILOVER_RELAY') && <RelayServingBadge isDark={isDark} />}
        {servingStrategies.includes('RESET_FIRST') && <ExpiringServingBadge isDark={isDark} />}
        {servingStrategies.includes('MODEL_DISPATCH') && <ModelDispatchServingBadge isDark={isDark} />}
        {roundRobin && <RoundRobinPoolBadge isDark={isDark} />}
        {stickySessions.length > 0 && (
          <SessionBoundBadge boundSessions={stickySessions} boundSessionCount={stickySessions.length}
            isDark={isDark} onNavigateToSession={actions.onNavigateToSession} />
        )}
      </>
    );
  };
  const currentRuntimeBadges = relayBadges(currentFamily,
    currentFamily === 'gemini' ? effectiveGeminiActive(state) : effectiveClaudeActive(state));

  // 订阅层级：以配额快照的付费计划 (paidTier) 为准；无快照时不显示徽章。
  const tier = useMemo(() => resolveAccountTier(quotaSnapshot), [quotaSnapshot]);

  const isRestricted = quotaSnapshot?.isForbidden === true;
  const isAnomaly = anomaly != null;

  const proxy = account.proxyConfig;
  const hasRuntimeBadges = currentRuntimeBadges || isProxyValid(proxy) || anomaly != null;

  const displayEmail = isPrivacyMode ? maskEmail(account.email) : account.email;
  const groups = useMemo(() => normalizedDisplayGroups(quotaSnapshot), [quotaSnapshot]);
  const argon = useMemo(() => argonQuotaDisplay(quotaSnapshot), [quotaSnapshot]);
  const capabilities = accountCapabilities(quotaSnapshot);
  const availability = (group: SchedulingGroup, active: boolean): AccountModelAvailability => {
    const result = resolveAccountModelAvailability(account, quotaSnapshot, group, active, state.availabilityNowSeconds);
    return state.quotaRefreshFailed && result.state !== 'active' && result.state !== 'error'
      ? { state: 'unknown', reason: 'unknown' } : result;
  };
  const geminiAvailability = availability('gemini', effectiveGeminiActive(state));
  const argonAvailability = availability('gemini-argon', effectiveArgonActive(state));
  const claudeAvailability = availability('claude', effectiveClaudeActive(state));
  const argonWeekly = argon?.weekly ?? (argon?.state === 'shared'
    ? lowestQuota(familyQuotaBuckets(groups, 'gemini', 'weekly'))
    : undefined);

  const fiveHour = lowestQuota(familyQuotaBuckets(groups, currentFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, currentFamily, 'weekly'));

  const scoreSnapshot = state.quotaRefreshFailed ? null : quotaSnapshot;
  // availabilityNowSeconds 只在过期边界推进；评分使用本次渲染时间。
  const scoreNowSeconds = Math.floor(Date.now() / 1000);
  const diagnosis = state.isDebugMode ? calculateAccountDiagnosis(
    scoreSnapshot,
    state.modelTab === 'CLAUDE' ? 'claude' : 'gemini',
    scoreNowSeconds
  ) : null;
  const argonDiagnosis = state.isDebugMode && state.modelTab === 'GEMINI'
    ? calculateAccountDiagnosis(scoreSnapshot, 'gemini-argon', scoreNowSeconds)
    : null;

  const primaryColor = state.modelTab === 'CLAUDE'
    ? 'var(--studio-model-claude)'
    : effectiveArgonActive(state) && !effectiveGeminiActive(state)
      ? 'var(--studio-model-argon)'
      : 'var(--studio-model-gemini)';

  // 认证失败时隐藏订阅徽章（无法准确获取真实订阅状态）
  const isAuthFailed =
    account.status === 'EXPIRED' ||
    (quotaSnapshot != null && isSnapshotCredentialExpired(quotaSnapshot)) ||
    anomaly?.badgeLabel === s.accountsBadgeExpired;

  const channelTier = effectiveProChannelTier(quotaSnapshot) ?? account.proChannelTier;

  const tierLabelMap: Record<string, string> = {
    ULTRA: t('accountsTierUltra'),
    PRO: t('accountsTierPro'),
    ENTERPRISE: t('accountsTierEnterprise'),
    FREE: t('accountsTierFree'),
  };

  const tierStyle = tier == null
    ? null
    : resolveAccountTierStyle(tier, isDark, {
        cohortEnabled: capabilities.cohort === 'enabled',
        proChannelTier: channelTier,
      });

  const features = useMemo(() => extractFeatureCapabilities(quotaSnapshot), [quotaSnapshot]);

  const tierTooltip =
    tier === 'PRO' && capabilities.cohort === 'enabled'
      ? t('accountsNewModelsHint')
      : tier === 'PRO' && channelTier === 'PROMO_GEMINI_ONLY'
      ? t('accountsTierProGeminiOnlyTooltip')
      : null;

  const operationFeedback =
    [switchFeedback, refreshFeedback]
      .filter((f): f is AccountOperationFeedback => f != null)
      .sort((a, b) => b.id - a.id)[0] ?? null;

  const isRefreshingNow = isRefreshing || (refreshFeedback != null && refreshFeedback.kind == null);
  const lastUpdated = quotaSnapshot?.fetchedAt || account.lastUpdated;
  const timeStr = formatAccountCardDate(lastUpdated);

  const feedbackColor = (() => {
    switch (operationFeedback?.kind) {
      case 'SUCCESS':
        return 'var(--studio-text-success, #064E3B)';
      case 'WARNING':
        return 'var(--studio-text-warning, #78350F)';
      case 'ERROR':
        return 'var(--studio-text-error, #7F1D1D)';
      default:
        return 'var(--md-sys-color-on-surface-variant, #475569)';
    }
  })();

  const feedbackIcon = (fb: AccountOperationFeedback | null): React.ReactNode => {
    if (!fb) return null;
    switch (fb.kind) {
      case 'SUCCESS':
        return <Check size={16} />;
      case 'WARNING':
        return <TriangleAlert size={16} />;
      case 'ERROR':
        return <CircleAlert size={16} />;
      default:
        return <RefreshIcon size={16} />;
    }
  };

  const isGeminiServing = state.modelTab === 'GEMINI' && effectiveGeminiActive(state);
  const isArgonServing = state.modelTab === 'GEMINI' && effectiveArgonActive(state);
  const isClaudeServing = state.modelTab === 'CLAUDE' && effectiveClaudeActive(state);
  const activeServingGroups: string[] = [];
  if (isGeminiServing) activeServingGroups.push('Gemini');
  if (isArgonServing) activeServingGroups.push(t('accountsPoolArgonWeeklyLabel'));
  if (isClaudeServing) activeServingGroups.push('Claude');
  const servingTooltip =
    activeServingGroups.length > 0
      ? t('accountsServingGroupTooltip', { group: activeServingGroups.join(' · ') })
      : t('accountsServingDotTooltip');

  const dotTooltip = isAnyActive
    ? isServingNow
      ? `${hostTooltip} · ${servingTooltip}`
      : hostTooltip
    : isServingNow
    ? servingTooltip
    : anomaly != null
    ? (anomaly.badgeLabel || anomaly.title || '')
    : t('accountsStandbyDotTooltip');

  return (
    <StudioMarqueeBorder
      enabled={isServingNow}
      dualComet={beamCount === 2}
      fallbackBorderOnReducedMotion
      cornerRadius={isCompact ? 12 : 16}
      primaryColor={primaryColor}
      secondaryColor="var(--studio-model-argon)"
      beamRatio={beamCount === 2 ? 0.36 : 0.48}
      className={`group/card relative flex ${
        isCompact ? 'min-h-[116px]' : 'h-full'
      } w-full flex-col ${
        isCompact ? 'rounded-xl' : 'rounded-2xl'
      } border transition-all duration-200 select-none ${
        menuOpen ? 'z-30' : 'z-0'
      } ${
        isServingNow
          ? 'hover:-translate-y-0.5'
          : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] hover:border-[var(--md-sys-color-outline)] shadow-[0_1px_2px_rgba(15,23,42,0.06),0_4px_10px_-2px_rgba(15,23,42,0.08)] hover:-translate-y-0.5'
      }`}
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container, #FFFFFF)',
        borderColor: isServingNow
          ? `color-mix(in srgb, ${primaryColor} 45%, transparent)`
          : undefined,
        boxShadow: isServingNow
          ? `0 4px 16px color-mix(in srgb, ${primaryColor} 18%, transparent)`
          : undefined,
      }}
    >
      {isServingNow && (
        <div
          className="pointer-events-none absolute inset-0 rounded-2xl transition-opacity"
          style={{
            background: `linear-gradient(to bottom, color-mix(in srgb, ${primaryColor} ${
              isDark ? 8 : 5
            }%, transparent), transparent 60%)`,
          }}
        />
      )}
      <div
        key={isCompact ? 'compact' : 'full'}
        className="relative flex flex-1 flex-col studio-card-content-fade"
      >
        {isCompact ? (
          <AccountCompactCardBody
            dotTooltip={dotTooltip}
            isAnyActive={isAnyActive}
            isServingNow={isServingNow}
            isGeminiServing={isGeminiServing}
            isArgonServing={isArgonServing}
            isClaudeServing={isClaudeServing}
            primaryColor={primaryColor}
            isAnomaly={isAnomaly}
            displayEmail={displayEmail}
            account={account}
            actions={actions}
            isAuthFailed={isAuthFailed}
            tier={tier}
            tierStyle={tierStyle}
            tierTooltip={tierTooltip}
            tierLabelMap={tierLabelMap}
            fiveHour={fiveHour}
            weekly={weekly}
            argonWeekly={argonWeekly}
            argon={argon}
            anomaly={anomaly}
            onOpenAnomaly={onOpenAnomaly}
            proxy={proxy}
            effectiveBoundCount={effectiveBoundCount}
            isDebugMode={state.isDebugMode}
            quotaRefreshState={state.quotaRefreshState}
            isRefreshingNow={isRefreshingNow}
            timeStr={timeStr}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
            state={state}
            s={s}
            t={t}
          />
        ) : (
          <AccountFullCardBody
            displayEmail={displayEmail}
            account={account}
            actions={actions}
            isAnyActive={isAnyActive}
            hostTooltip={hostTooltip}
            isAuthFailed={isAuthFailed}
            tier={tier}
            tierStyle={tierStyle}
            tierTooltip={tierTooltip}
            tierLabelMap={tierLabelMap}
            groups={groups}
            isDark={isDark}
            modelTab={state.modelTab}
            isRefreshing={isRefreshing}
            geminiAvailability={geminiAvailability}
            claudeAvailability={claudeAvailability}
            isRestricted={isRestricted}
            isAnomaly={isAnomaly}
            quotaSnapshot={quotaSnapshot}
            anomaly={anomaly}
            hasRuntimeBadges={hasRuntimeBadges}
            currentRuntimeBadges={currentRuntimeBadges}
            proxy={proxy}
            onOpenAnomaly={onOpenAnomaly}
            argonAvailability={argonAvailability}
            relayBadges={relayBadges}
            argonWeekly={argonWeekly}
            argon={argon}
            effectiveArgonActive={effectiveArgonActive(state)}
            features={features}
            isDebugMode={state.isDebugMode}
            diagnosis={diagnosis}
            argonDiagnosis={argonDiagnosis}
            operationFeedback={operationFeedback}
            timeStr={timeStr}
            feedbackColor={feedbackColor}
            quotaRefreshState={state.quotaRefreshState}
            isRefreshingNow={isRefreshingNow}
            switchFeedback={switchFeedback}
            isSwitching={isSwitching}
            refreshFeedback={refreshFeedback}
            menuOpen={menuOpen}
            setMenuOpen={setMenuOpen}
            state={state}
            feedbackIcon={feedbackIcon}
            s={s}
            t={t}
          />
        )}
      </div>
    </StudioMarqueeBorder>
  );
};

export const AccountCard = React.memo(AccountCardComponent);
