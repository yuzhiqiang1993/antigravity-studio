import React, { useMemo } from 'react';
import { Activity, RefreshCw, Code2, FileCode2, WifiOff } from 'lucide-react';
import refresh from 'react-useanimations/lib/refresh';
import activity from 'react-useanimations/lib/activity';
import { ModernToolButton } from './ModernToolButton';
import { StudioSelect, type StudioSelectOption } from '../../../components/ui/StudioMenu';
import { ResolvedAccountTierBadge } from '../../../components/shared/ResolvedAccountTierBadge';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { isUpstreamHealthIssue, useUpstreamHealthStore } from '../../../stores/useUpstreamHealthStore';
import { fillTemplate } from '../../../i18n/interpolate';
import type { OfficialCatalogAccountStatusTone } from '../../../domain/model/officialCatalogAccounts';
import type {
  CanonicalOfficialHost,
  OfficialCatalogHostPreference,
  OfficialCatalogHostResolution,
} from '../../../domain/model/officialHost';

export interface OfficialCatalogAccountOption extends StudioSelectOption<string> {
  accountId?: string;
  showBadgeInMenu?: boolean;
  statusLabel?: string;
  statusTone?: OfficialCatalogAccountStatusTone;
}

export interface OfficialCatalogToolbarProps {
  groupedModelCount: number;
  isFetching: boolean;
  testSummary: string | null;
  isTestSuccess: boolean;
  fetchError: string | null;
  isTesting: boolean;
  hasAccounts: boolean;
  isDebugMode: boolean;
  hostResolution: OfficialCatalogHostResolution;
  isUpdatingHost?: boolean;
  onSelectHost: (host: OfficialCatalogHostPreference) => void;
  selectedAccountID: string;
  accountOptions: OfficialCatalogAccountOption[];
  onSelectAccount: (accountID: string) => void;
  onRefresh: () => void;
  onTestConnection: () => void;
  onViewRawJson: () => void;
  onViewModifiedJson: () => void;
  onOpenNetworkSettings?: () => void;
}

function useOfficialHostOptions({ hostResolution, accountOptions }: OfficialCatalogToolbarProps) {
  const { s, language } = useTranslation();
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
  }, [effectiveRunning, effectiveShort, hostResolution.installedHosts, s]);

  const accountSelectOptions = useMemo(
    () => accountOptions.map((option) => toAccountSelectOption(option, s.modelsOfficialAccountLabel)),
    [accountOptions, s.modelsOfficialAccountLabel],
  );

  return {
    s, language, hostFullLabel, renderHostDot, selectedHostValue, effectiveHostItem, effectiveRunning,
    hostSelectOptions, accountSelectOptions,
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

function OfficialCatalogStatus(props: OfficialCatalogToolbarProps) {
  const {
    groupedModelCount, isFetching, testSummary, isTestSuccess, fetchError, isTesting, hasAccounts,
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
        : groupedModelCount > 0
          ? s.modelsOfficialSynced
          : s.modelsOfficialWaitingSync);

  const statusColor = (() => {
    if (isTesting || isFetching || !hasAccounts) return 'var(--studio-badge-warning-dot)';
    if (hasError) return 'var(--studio-badge-error-dot)';
    if (groupedModelCount > 0) return 'var(--studio-badge-success-dot)';
    return 'var(--studio-badge-neutral-dot)';
  })();
  return (
    <div className="flex min-w-[148px] flex-1 items-center gap-2">
      <span
        className={`h-2 w-2 shrink-0 rounded-full ${isTesting || isFetching ? 'studio-dot-gentle' : ''}`}
        style={{ backgroundColor: statusColor }}
      />
      <span
        className="truncate text-[13px] font-medium"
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

function OfficialCatalogActions(props: OfficialCatalogToolbarProps) {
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

export const OfficialCatalogToolbar: React.FC<OfficialCatalogToolbarProps> = (props) => {
  const {
    isFetching, isTesting, hostResolution, isUpdatingHost = false, onSelectHost,
    selectedAccountID, onSelectAccount,
  } = props;
  const {
    s, language, hostFullLabel, renderHostDot, selectedHostValue, effectiveHostItem, effectiveRunning,
    hostSelectOptions, accountSelectOptions,
  } = useOfficialHostOptions(props);

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 px-0.5 py-0.5">
      <OfficialCatalogStatus {...props} />

      <div className="flex min-w-0 max-w-full flex-wrap items-center gap-1.5">
        <StudioTooltip
          text={
            !hostResolution.canSwitch && effectiveHostItem?.version
              ? language === 'en-US'
                ? `${s.modelsOfficialHostTooltip} (${effectiveHostItem.version})`
                : `${s.modelsOfficialHostTooltip}（${effectiveHostItem.version}）`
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
              triggerClassName="max-w-[196px] xl:max-w-[240px]"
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
            options={accountSelectOptions}
            onChange={onSelectAccount}
            disabled={isUpdatingHost || isFetching || isTesting}
            size="sm"
            triggerHeight={32}
            triggerClassName="max-w-[240px] lg:max-w-[350px] xl:max-w-[440px]"
            align="right"
            minWidth={288}
          />
        </StudioTooltip>
        <OfficialCatalogActions {...props} />
      </div>
    </div>
  );
};
