import React, { useMemo } from 'react';
import { Activity, RefreshCw, Code2, FileCode2, CircleUserRound, Layers, LogIn, WifiOff } from 'lucide-react';
import refresh from 'react-useanimations/lib/refresh';
import activity from 'react-useanimations/lib/activity';
import { ModernToolButton } from './ModernToolButton';
import { ModelCardGrid, UniversalModelCard } from './UniversalModelCard';
import { SkeletonCard } from '../../../components/ui/StudioDialogScaffold';
import { StudioSelect, type StudioSelectOption } from '../../../components/ui/StudioMenu';
import { ResolvedAccountTierBadge } from '../../../components/shared/ResolvedAccountTierBadge';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { isUpstreamHealthIssue, useUpstreamHealthStore } from '../../../stores/useUpstreamHealthStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { indexOfficialCompressionAssignments } from '../../../domain/model/grouping';
import { resolveGroupCongestionState } from '../../../domain/quota/bankedResetUtils';
import { fillTemplate } from '../../../i18n/interpolate';
import type { OfficialCatalogAccountStatusTone } from '../../../domain/model/officialCatalogAccounts';
import { createOfficialCardState, buildOfficialMetaInfo } from '../lib/stateFactory';
import type {
  CanonicalOfficialHost,
  OfficialCatalogHostPreference,
  OfficialCatalogHostResolution,
} from '../../../domain/model/officialHost';
import type { ModelCompressionPolicyAssignment } from '../../../types/ipc';
import type {
  GroupedOfficialModel,
  ModelMetaInfo,
  ModelTestStatus,
} from '../../../domain/model/types';

export interface OfficialCatalogAccountOption extends StudioSelectOption<string> {
  accountId?: string;
  showBadgeInMenu?: boolean;
  statusLabel?: string;
  statusTone?: OfficialCatalogAccountStatusTone;
}

export interface OfficialModelsViewProps {
  groupedModels: GroupedOfficialModel[];
  isFetching: boolean;
  disabledCatalogModelIds: string[];
  compressionPolicyAssignments: ModelCompressionPolicyAssignment[];
  /** 测试汇总文案（由页面在测试完成后写入） */
  testSummary: string | null;
  isTestSuccess: boolean;
  fetchError: string | null;
  isTesting: boolean;
  hasAccounts: boolean;
  isDebugMode: boolean;
  modelTestStatuses: Record<string, ModelTestStatus>;
  hostResolution: OfficialCatalogHostResolution;
  isUpdatingHost?: boolean;
  onSelectHost: (host: OfficialCatalogHostPreference) => void;
  selectedAccountID: string;
  accountOptions: OfficialCatalogAccountOption[];
  onSelectAccount: (accountID: string) => void;
  onTestConnection: () => void;
  onRefresh: () => void;
  onViewRawJson: () => void;
  onViewModifiedJson: () => void;
  onToggleGroup: (group: GroupedOfficialModel) => void;
  onEditPolicy: (catalogModelId: string) => void;
  onOpenVisionDetail: (name: string, supportsVision: boolean) => void;
  onOpenReasoningDetail: (name: string, levels: string[]) => void;
  onOpenInfoDetail: (meta: ModelMetaInfo) => void;
  onNavigateToAccounts?: () => void;
  onOpenNetworkSettings?: () => void;
  className?: string;
}

/**
 * 官方默认模型视图。
 *
 * - 顶部状态灯：同步中 / 同步成功 / 同步失败 / 无账号 / 待同步；
 * - 工具栏：测试连接 / 刷新 / 原始 JSON / 修改后 JSON（后两者仅调试模式可见）；
 * - 骨架屏：首次拉取且无数据时展示 6 张 SkeletonCard；
 * - 空态：无账号引导跳转账号页，有账号引导刷新；
 * - 网格：以 310px 最小卡宽按容器自适应列数，卡片经状态工厂派生。
 */

function useOfficialModelCards(props: OfficialModelsViewProps) {
  const {
    groupedModels, disabledCatalogModelIds, compressionPolicyAssignments, modelTestStatuses,
    onToggleGroup, onEditPolicy, onOpenVisionDetail, onOpenReasoningDetail, onOpenInfoDetail,
  } = props;

  const { s } = useTranslation();
  const quotas = useAccountStore((st) => st.quotas);
  const quotaSnapshots = useMemo(() => Object.values(quotas), [quotas]);
  const disabledIds = useMemo(() => new Set(disabledCatalogModelIds), [disabledCatalogModelIds]);
  const policyIndex = useMemo(
    () => indexOfficialCompressionAssignments(compressionPolicyAssignments),
    [compressionPolicyAssignments],
  );
  const cards = useMemo(
    () =>
      groupedModels.map((group) => ({
        key: group.baseItem.catalogModelId,
        state: createOfficialCardState(
          {
            group,
            disabledCatalogModelIds: disabledIds,
            policyIndex,
            availabilityState: resolveGroupCongestionState(
              [
                group.baseItem.catalogModelId,
                group.baseItem.runtimeModelId,
                group.baseItem.canonicalModelId,
                group.baseItem.providerModelId,
                ...group.variants.flatMap((v) => [
                  v.model.catalogModelId,
                  v.model.runtimeModelId,
                  v.model.canonicalModelId,
                  v.model.providerModelId,
                ]),
              ],
              quotaSnapshots,
            ),
            onToggle: () => onToggleGroup(group),
            onEditPolicy: () => onEditPolicy(group.baseItem.catalogModelId),
            onOpenVisionDetail: () => onOpenVisionDetail(group.baseName, group.baseItem.supportsVision),
            onOpenReasoningDetail: () =>
              onOpenReasoningDetail(group.baseName, group.variants.map((variant) => variant.label)),
            onOpenInfoDetail: () => onOpenInfoDetail(buildOfficialMetaInfo(group)),
          },
          s,
        ),
        testStatus: modelTestStatuses[group.baseItem.catalogModelId] ?? null,
      })),
    [
      groupedModels,
      disabledIds,
      policyIndex,
      quotaSnapshots,
      modelTestStatuses,
      onToggleGroup,
      onEditPolicy,
      onOpenVisionDetail,
      onOpenReasoningDetail,
      onOpenInfoDetail,
      s,
    ],
  );

  return cards;
}

function useOfficialHostOptions(props: OfficialModelsViewProps) {
  const { hostResolution } = props;

  const { s } = useTranslation();
  const hostFullLabel = (hostType: CanonicalOfficialHost): string => {
    switch (hostType) {
      case 'app':
        return s.modelsOfficialHostApp;
      case 'cli':
        return s.modelsOfficialHostCli;
      case 'extension':
        return s.modelsOfficialHostExtension;
      case 'ide':
        return s.modelsOfficialHostIde;
    }
  };

  const hostShortLabel = (hostType: CanonicalOfficialHost): string => {
    switch (hostType) {
      case 'app':
        return s.modelsOfficialHostAppShort;
      case 'cli':
        return s.modelsOfficialHostCliShort;
      case 'extension':
        return s.modelsOfficialHostExtensionShort;
      case 'ide':
        return s.modelsOfficialHostIdeShort;
    }
  };

  const renderHostDot = (isRunning: boolean) => (
    <span
      className="h-2 w-2 shrink-0 rounded-full"
      style={{
        backgroundColor: isRunning
          ? 'var(--studio-badge-success-dot)'
          : 'var(--studio-text-muted)',
        opacity: isRunning ? 1 : 0.5,
      }}
    />
  );

  const selectedHostValue: OfficialCatalogHostPreference = hostResolution.isManual
    ? hostResolution.effectiveHost
    : 'auto';

  const effectiveHostItem = hostResolution.installedHosts.find(
    (item) => item.type === hostResolution.effectiveHost,
  );
  const effectiveRunning = Boolean(effectiveHostItem?.isRunning);
  const effectiveShort = hostShortLabel(hostResolution.effectiveHost);

  const hostSelectOptions = useMemo<StudioSelectOption<OfficialCatalogHostPreference>[]>(() => {
    const opts: StudioSelectOption<OfficialCatalogHostPreference>[] = [
      {
        value: 'auto',
        icon: renderHostDot(effectiveRunning),
        triggerLabel: `${s.modelsOfficialHostLabel}: ${s.modelsOfficialHostAutoShort} · ${effectiveShort}`,
        label: s.modelsOfficialHostAuto,
        description: `${effectiveShort} · ${effectiveRunning ? s.modelsOfficialHostRunning : s.modelsOfficialHostStopped}`,
      },
    ];
    for (const item of hostResolution.installedHosts) {
      const fullName = hostFullLabel(item.type);
      const stateLabel = item.isRunning ? s.modelsOfficialHostRunning : s.modelsOfficialHostStopped;
      opts.push({
        value: item.type,
        icon: renderHostDot(item.isRunning),
        triggerLabel: `${s.modelsOfficialHostLabel}: ${fullName}`,
        label: fullName,
        description: item.version ? `${item.version} · ${stateLabel}` : stateLabel,
      });
    }
    return opts;
  }, [
    effectiveRunning,
    effectiveShort,
    hostResolution.installedHosts,
    s,
  ]);

  return {
    s, hostFullLabel, renderHostDot, selectedHostValue, effectiveHostItem, effectiveRunning,
    hostSelectOptions,
  };
}

function renderAccountStatusPill(label: string, tone: OfficialCatalogAccountStatusTone = 'warning') {
  return (
    <span
      className={`inline-flex h-[18px] shrink-0 items-center rounded-full border px-1.5 text-[10px] font-semibold leading-none whitespace-nowrap ${
        tone === 'error' ? 'studio-badge-error' : 'studio-badge-warning'
      }`}
    >
      {label}
    </span>
  );
}

function toAccountSelectOption(
  option: OfficialCatalogAccountOption,
  accountLabelPrefix: string,
): StudioSelectOption<string> {
  const statusPill = option.statusLabel
    ? renderAccountStatusPill(option.statusLabel, option.statusTone)
    : null;
  const tierBadge = option.accountId
    ? <ResolvedAccountTierBadge accountId={option.accountId} size="xs" />
    : null;
  const triggerTrailing = statusPill || tierBadge ? (
    <span className="inline-flex shrink-0 items-center gap-1">
      {statusPill}
      {tierBadge}
    </span>
  ) : undefined;
  const menuTrailing = option.showBadgeInMenu
    ? triggerTrailing
    : statusPill
      ? (
          <span className="inline-flex shrink-0 items-center gap-1.5">
            {statusPill}
            {option.description && (
              <span className="font-mono text-[11px]" style={{ color: 'var(--studio-text-muted)' }}>
                {option.description}
              </span>
            )}
          </span>
        )
      : undefined;
  return {
    ...option,
    triggerLabel: `${accountLabelPrefix}: ${option.label}`,
    triggerTrailing,
    trailing: menuTrailing,
  };
}

function renderSourceSelectors(props: OfficialModelsViewProps, host: ReturnType<typeof useOfficialHostOptions>) {
  const {
    isFetching, isTesting, hostResolution, isUpdatingHost = false, onSelectHost,
    selectedAccountID, accountOptions, onSelectAccount,
  } = props;
  const {
    s, hostFullLabel, renderHostDot, selectedHostValue, effectiveHostItem, effectiveRunning,
    hostSelectOptions,
  } = host;

  return (
    <>
      <StudioTooltip
        text={
          !hostResolution.canSwitch && effectiveHostItem?.version
            ? `${s.modelsOfficialHostTooltip}（${effectiveHostItem.version}）`
            : s.modelsOfficialHostTooltip
        }
        position="above"
      >
        {hostResolution.canSwitch ? (
          <StudioSelect<OfficialCatalogHostPreference>
            value={selectedHostValue}
            options={hostSelectOptions}
            onChange={onSelectHost}
            disabled={isUpdatingHost || isFetching || isTesting}
            size="sm"
            triggerHeight={32}
            align="right"
            minWidth={240}
          />
        ) : (
          <span
            className="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium select-none"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 80%, transparent)',
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--studio-text-primary)',
            }}
          >
            {renderHostDot(effectiveRunning)}
            <span>{`${s.modelsOfficialHostLabel}: ${hostFullLabel(hostResolution.effectiveHost)}`}</span>
          </span>
        )}
      </StudioTooltip>
      <StudioTooltip text={s.modelsOfficialAccountTooltip} position="above">
        <StudioSelect<string>
          value={selectedAccountID}
          options={accountOptions.map((option) => toAccountSelectOption(option, s.modelsOfficialAccountLabel))}
          onChange={onSelectAccount}
          disabled={isUpdatingHost || isFetching || isTesting}
          size="sm"
          triggerHeight={32}
          align="right"
          minWidth={288}
        />
      </StudioTooltip>
    </>
  );
}

function OfficialCatalogStatus(props: OfficialModelsViewProps) {
  const {
    groupedModels, isFetching, testSummary, isTestSuccess, fetchError, isTesting, hasAccounts,
    onOpenNetworkSettings,
  } = props;

  const { s } = useTranslation();
  const upstreamHealth = useUpstreamHealthStore((st) => st.status);
  const hasNodeIssue = isUpstreamHealthIssue(upstreamHealth);
  const hasError = fetchError !== null || (testSummary !== null && !isTestSuccess) || hasNodeIssue;
  const statusText = (fetchError !== null ? fillTemplate(s.modelsOfficialSyncFailed, { error: fetchError }) : null)
    ?? testSummary
    ?? (hasNodeIssue && upstreamHealth?.message ? fillTemplate(s.modelsOfficialSyncFailed, { error: upstreamHealth.message }) : null)
    ?? (isFetching
      ? s.modelsOfficialSyncing
      : !hasAccounts
        ? s.modelsNoAccountTitle
        : groupedModels.length > 0
          ? s.modelsOfficialSynced
          : s.modelsOfficialWaitingSync);

  const statusColor = (() => {
    if (isTesting || isFetching || !hasAccounts) return 'var(--studio-badge-warning-dot)';
    if (hasError) return 'var(--studio-badge-error-dot)';
    if (groupedModels.length > 0) return 'var(--studio-badge-success-dot)';
    return 'var(--studio-badge-neutral-dot)';
  })();
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <span
        className={`h-2 w-2 shrink-0 rounded-full ${isTesting || isFetching ? 'studio-dot-gentle' : ''}`}
        style={{ backgroundColor: statusColor }}
      />
      <span
        className="truncate text-[14px]"
        style={{ color: hasError ? 'var(--studio-text-error)' : 'var(--studio-text-primary)' }}
        title={statusText}
      >
        {statusText}
      </span>
      {hasNodeIssue && onOpenNetworkSettings && (
        <button
          type="button"
          onClick={onOpenNetworkSettings}
          className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-lg border px-2 py-0.5 text-xs font-semibold transition-colors studio-badge-warning hover:bg-[var(--studio-badge-warning-hover-bg)]"
        >
          <WifiOff size={12} />
          <span>{s.modelsCheckNetwork}</span>
        </button>
      )}
    </div>
  );
}

function OfficialCatalogActions(props: OfficialModelsViewProps) {
  const {
    isFetching, isTesting, hasAccounts, isDebugMode, isUpdatingHost = false, onTestConnection,
    onRefresh, onViewRawJson, onViewModifiedJson,
  } = props;

  const { s } = useTranslation();
  return (
    <>
      <ModernToolButton
        icon={<Activity size={14} />}
        animation={activity}
        text={s.modelsTestConnection}
        onClick={onTestConnection}
        enabled={!isTesting && !isFetching && !isUpdatingHost && hasAccounts}
        isLoading={isTesting}
      />
      <StudioTooltip text={s.modelsRefreshOfficial} position="above">
        <ModernToolButton
          icon={<RefreshCw size={14} />}
          animation={refresh}
          text={s.commonRefresh}
          onClick={onRefresh}
          enabled={!isFetching && !isUpdatingHost && !isTesting}
          isLoading={isFetching}
        />
      </StudioTooltip>
      {isDebugMode && (
        <>
          <ModernToolButton
            icon={<Code2 size={14} />}
            text={s.modelsRawJson}
            onClick={onViewRawJson}
          />
          <ModernToolButton
            icon={<FileCode2 size={14} />}
            text={s.modelsModifiedJson}
            onClick={onViewModifiedJson}
          />
        </>
      )}
    </>
  );
}

export const OfficialModelsView: React.FC<OfficialModelsViewProps> = (props) => {
  const { groupedModels, isFetching, hasAccounts, onRefresh, onNavigateToAccounts, className } = props;

  const cards = useOfficialModelCards(props);
  const host = useOfficialHostOptions(props);
  const { s } = host;
  return (
    <div className={`flex w-full flex-col gap-4 ${className ?? ''}`}>
      {/* 状态条 + 工具栏 */}
      <div className="flex flex-wrap items-center justify-between gap-3 px-1 py-0.5">
        <OfficialCatalogStatus {...props} />

        <div className="flex shrink-0 flex-wrap items-center gap-2">
          {renderSourceSelectors(props, host)}
          <OfficialCatalogActions {...props} />
        </div>
      </div>

      {/* 内容区 */}
      {groupedModels.length === 0 && isFetching ? (
        <ModelCardGrid>
          {Array.from({ length: 6 }).map((_, index) => (
            <SkeletonCard key={index} height={180} />
          ))}
        </ModelCardGrid>
      ) : groupedModels.length === 0 ? (
        <div
          className="flex w-full flex-col items-center gap-3 rounded-2xl border px-8 py-12"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
          }}
        >
          {hasAccounts ? (
            <Layers size={44} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
          ) : (
            <CircleUserRound size={44} style={{ color: 'var(--md-sys-color-primary)' }} />
          )}
          <span className="text-base font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
            {hasAccounts ? s.modelsNoOfficialDetected : s.modelsNoAccountTitle}
          </span>
          <span className="text-xs" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {hasAccounts ? s.modelsNoOfficialHint : s.modelsNoAccountHint}
          </span>

          <div className="mt-1 flex items-center gap-2">
            {!hasAccounts && onNavigateToAccounts && (
              <button
                type="button"
                onClick={onNavigateToAccounts}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                <LogIn size={14} />
                <span>{s.modelsGoToAccounts}</span>
              </button>
            )}
            {hasAccounts ? (
              <button
                type="button"
                disabled={isFetching}
                onClick={onRefresh}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                <RefreshCw size={14} />
                <span>{s.modelsRefreshOfficial}</span>
              </button>
            ) : (
              <button
                type="button"
                disabled={isFetching}
                onClick={onRefresh}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.03] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55"
                style={{
                  borderColor: 'var(--md-sys-color-outline-variant)',
                  color: 'var(--md-sys-color-on-surface)',
                }}
              >
                <RefreshCw size={14} />
                <span>{s.commonRefresh}</span>
              </button>
            )}
          </div>
        </div>
      ) : (
        <ModelCardGrid>
          {cards.map((card) => (
            <UniversalModelCard key={card.key} state={card.state} testStatus={card.testStatus} />
          ))}
        </ModelCardGrid>
      )}
    </div>
  );
};
