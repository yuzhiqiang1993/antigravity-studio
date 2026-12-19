import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useShallow } from 'zustand/react/shallow';
import { ChevronRight, Loader2 } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../../i18n';
import { formatErrorMessage } from '../../../utils/errorMessage';
import { noDragStyle } from '../../../utils/windowControls';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { ResolvedAccountTierBadge } from '../../../components/shared/ResolvedAccountTierBadge';
import { notify } from '../../../stores/useNotificationStore';
import { isUpstreamHealthIssue, useUpstreamHealthStore } from '../../../stores/useUpstreamHealthStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useModelStore } from '../../../stores/useModelStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { CatalogHeaderPopover } from './CatalogHeaderPopover';
import {
  buildCatalogHeaderSummary,
  resolveHealthCopy,
  type CatalogHeaderSummary,
  type CatalogHealthCopy,
} from './catalogHeaderLogic';

interface UpstreamHealthHeaderControlProps {
  onOpenNetworkSettings?: () => void;
  onNavigateToModels?: () => void;
  onNavigateToAccounts?: () => void;
  className?: string;
}

function resolvePillVisual(
  summary: CatalogHeaderSummary,
  healthCopy: CatalogHealthCopy | null,
  isRefreshing: boolean,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
) {
  if (summary.hasNodeIssue && healthCopy) {
    return {
      toneClass: healthCopy.isWarning
        ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)] text-[var(--studio-badge-warning-fg)] hover:bg-[var(--studio-badge-warning-hover-bg)] shadow-2xs'
        : 'border-[var(--studio-badge-error-border)] bg-[var(--studio-badge-error-bg)] text-[var(--studio-badge-error-fg)] hover:bg-[var(--studio-badge-error-hover-bg)] shadow-2xs',
      dotColor: healthCopy.isWarning
        ? 'var(--studio-badge-warning-dot)'
        : 'var(--studio-badge-error-dot)',
      pulse: true,
      leftMain: isRefreshing ? s.upstreamHealthPillChecking : `${healthCopy.pillLabel} · ${healthCopy.pillSub}`,
      leftAccount: '',
      rightLabel: isRefreshing ? s.upstreamHealthPillCheckingSub : summary.hostShortName,
      tooltip: s.upstreamHealthTooltip,
    };
  }

  const officialCount = summary.activeOfficialCount;
  const customCount = summary.customItems.length;
  const modelCountLabel = (() => {
    if (isRefreshing) return s.upstreamHealthPillCheckingSub;
    if (summary.mode === 'unauthenticated') {
      if (summary.accountMissingReason === 'not_imported') return s.modelsOfficialAccountNotImported;
      if (summary.accountMissingReason === 'missing') return s.catalogHeaderPillAccountMissing;
      return s.modelsOfficialAccountNotLoggedIn;
    }
    if (officialCount === 0 && customCount === 0) return s.catalogHeaderPillNoModels;
    const baseCount = customCount > 0
      ? t('catalogHeaderPillCountWithCustom', { official: officialCount, custom: customCount })
      : t('catalogHeaderPillCount', { count: officialCount });
    return summary.fromDiskCache
      ? t('catalogHeaderPillCachedPrefix', { count: baseCount })
      : baseCount;
  })();

  const dotColor =
    summary.mode === 'online'
      ? 'var(--studio-badge-success-dot)'
      : summary.mode === 'unauthenticated'
        ? 'var(--studio-badge-warning-dot)'
        : 'var(--studio-badge-neutral-dot)';

  return {
    toneClass:
      'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]',
    dotColor,
    pulse: false,
    leftMain: summary.hostShortName,
    leftAccount: summary.accountDisplayEmail,
    rightLabel: modelCountLabel,
    tooltip: s.catalogHeaderTooltip,
  };
}

function useCatalogHeaderState(
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
) {
  const status = useUpstreamHealthStore((st) => st.status);
  const isRetrying = useUpstreamHealthStore((st) => st.isRetrying);
  const retrySync = useUpstreamHealthStore((st) => st.retrySync);
  const fetchHealthStatus = useUpstreamHealthStore((st) => st.fetchStatus);

  const config = useConfigStore(useShallow(({ config }) => config && ({
    official_catalog_account_id: config.official_catalog_account_id,
    official_catalog_host: config.official_catalog_host,
    disabled_official_catalog_model_ids: config.disabled_official_catalog_model_ids,
    providers: config.providers,
    provider_model_bindings: config.provider_model_bindings,
    model_route_variants: config.model_route_variants,
  })));
  const officialCatalog = useModelStore((st) => st.officialCatalog);
  const catalogRefreshing = useModelStore((st) => st.catalogRefreshing);
  const fetchOfficialCatalog = useModelStore((st) => st.fetchOfficialCatalog);
  const hosts = useOverviewStore((st) => st.hosts);
  const accounts = useAccountStore((st) => st.accounts);
  const isPrivacyMode = usePrivacyStore((st) => st.isPrivacyMode);

  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const isRefreshing = isRetrying || catalogRefreshing;

  useEffect(() => {
    if (!open) return undefined;
    void fetchHealthStatus().catch(() => {});
    if (!officialCatalog?.models?.length) {
      void fetchOfficialCatalog().catch(() => {});
    }
    const handlePointerDown = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) setOpen(false);
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [open, fetchHealthStatus, fetchOfficialCatalog, officialCatalog?.models?.length]);

  const summary = useMemo(
    () =>
      buildCatalogHeaderSummary({
        status,
        config,
        officialCatalog,
        hosts,
        accounts,
        isPrivacyMode,
        s,
      }),
    [status, config, officialCatalog, hosts, accounts, isPrivacyMode, s],
  );

  const healthCopy = useMemo(
    () => (summary.hasNodeIssue && status ? resolveHealthCopy(status, s, t) : null),
    [summary.hasNodeIssue, status, s, t],
  );

  const handleRefresh = async () => {
    try {
      const next = await retrySync();
      if (!next) return;
      if (isUpstreamHealthIssue(next)) {
        notify.warning(s.upstreamHealthStillIssueNotice);
      } else {
        notify.success(summary.hasNodeIssue ? s.upstreamHealthRecoveredNotice : s.catalogHeaderSyncedNotice);
      }
    } catch (error) {
      notify.error(formatErrorMessage(error, s.commonError));
    }
  };

  return { status, summary, healthCopy, isRefreshing, open, setOpen, containerRef, handleRefresh };
}

/**
 * 中枢顶部右侧常驻「当前模型目录来源 + 节点健康」融合胶囊（停靠于「界面增强」正左侧）。
 *
 * - 正常在线 / 磁盘缓存 / 未登录态：紧凑展示当前目录来源宿主、来源账号与模型数量；
 * - 节点异常 / 模型残缺态：原地切换为红/琥珀脉冲警示胶囊；
 * - 点击原地展开 Popover 查看完整来源信息、官方+BYOK 模型列表及刷新/排查入口。
 */
export const UpstreamHealthHeaderControl: React.FC<UpstreamHealthHeaderControlProps> = ({
  onOpenNetworkSettings,
  onNavigateToModels,
  onNavigateToAccounts,
  className,
}) => {
  const { s, t } = useTranslation();
  const { status, summary, healthCopy, isRefreshing, open, setOpen, containerRef, handleRefresh } =
    useCatalogHeaderState(s, t);
  const pill = resolvePillVisual(summary, healthCopy, isRefreshing, s, t);

  return (
    <div ref={containerRef} className={clsx('relative', className)} style={noDragStyle} data-app-region="no-drag">
      <StudioTooltip text={pill.tooltip} position="below" delay={260}>
        <button
          type="button"
          data-app-region="no-drag"
          style={noDragStyle}
          aria-expanded={open}
          aria-haspopup="dialog"
          onClick={() => setOpen((prev) => !prev)}
          className={clsx(
            'inline-flex h-[30px] cursor-pointer items-center gap-2 whitespace-nowrap rounded-lg border px-2.5 text-xs font-semibold transition-colors duration-150 select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--md-sys-color-primary)]',
            open && !summary.hasNodeIssue
              ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] shadow-2xs'
              : pill.toneClass,
          )}
        >
          <span className="inline-flex min-w-0 items-center gap-1.5">
            {isRefreshing ? (
              <Loader2 size={13} className="shrink-0 animate-spin" />
            ) : (
              <span
                className={clsx('h-1.5 w-1.5 shrink-0 rounded-full', pill.pulse && 'studio-dot-gentle')}
                style={{ backgroundColor: pill.dotColor }}
              />
            )}
            <span className={clsx('shrink-0', !summary.hasNodeIssue && 'text-[var(--studio-text-primary)]')}>
              {pill.leftMain}
            </span>
            {pill.leftAccount && (
              <>
                <span aria-hidden="true" className="opacity-35">·</span>
                <span className="max-w-[230px] truncate font-medium text-[var(--studio-text-secondary)]">
                  {pill.leftAccount}
                </span>
              </>
            )}
            {!summary.hasNodeIssue && summary.accountId && (
              <ResolvedAccountTierBadge accountId={summary.accountId} size="xs" className="shrink-0" />
            )}
          </span>
          <span aria-hidden="true" className="h-3 w-px bg-current opacity-20" />
          <span className={clsx('text-[11px] font-medium tabular-nums', open && !summary.hasNodeIssue && 'text-[var(--studio-badge-active-fg)]')}>
            {pill.rightLabel}
          </span>
          <ChevronRight
            size={13}
            className={clsx('shrink-0 opacity-70 transition-transform duration-150', open && 'rotate-90')}
          />
        </button>
      </StudioTooltip>

      {open && (
        <CatalogHeaderPopover
          summary={summary}
          status={status}
          healthCopy={healthCopy}
          isRefreshing={isRefreshing}
          onRefresh={() => {
            void handleRefresh();
          }}
          onClose={() => setOpen(false)}
          onOpenNetworkSettings={onOpenNetworkSettings}
          onNavigateToModels={onNavigateToModels}
          onNavigateToAccounts={onNavigateToAccounts}
        />
      )}
    </div>
  );
};
