import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { clsx } from 'clsx';
import {
  Activity,
  Blocks,
  Cast,
  Cookie,
  ExternalLink,
  EyeOff,
  FileCode2,
  FileText,
  FlaskConical,
  FolderInput,
  FolderTree,
  Import,
  Inbox,
  Keyboard,
  Languages,
  MonitorSmartphone,
  Power,
  PowerOff,
  RefreshCw,
  ScrollText,
  Search,
  Sparkles,
  Split,
  TerminalSquare,
  X,
} from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { HostExperimentsConfig, HostExperimentsStatus } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { type I18nDictionary, useTranslation } from '../../../i18n';
import { SettingsCard } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { fillTemplate } from '../../../i18n/interpolate';
import { configSaveErrorMessage } from '../../../utils/configSave';
import { createLatestRequestGuard } from '../../../utils/latestRequestGuard';
import {
  HOST_EXPERIMENT_GROUPS,
  HOST_EXPERIMENT_ITEMS,
  buildBatchHostExperimentsConfig,
  buildNextHostExperimentsConfig,
  isHostExperimentItemEnabled,
  matchesHostExperimentQuery,
  type HostExperimentGroup,
  type HostExperimentIconId,
  type HostExperimentItem,
} from '../lib/hostExperimentCatalog';

type ExperimentFilterMode = 'all' | 'enabled' | 'disabled';

function renderExperimentIcon(icon: HostExperimentIconId, size = 17): React.ReactNode {
  switch (icon) {
    case 'flask': return <FlaskConical size={size} />;
    case 'languages': return <Languages size={size} />;
    case 'cua': return <MonitorSmartphone size={size} />;
    case 'cookie': return <Cookie size={size} />;
    case 'terminal': return <TerminalSquare size={size} />;
    case 'folderTree': return <FolderTree size={size} />;
    case 'activity': return <Activity size={size} />;
    case 'folderInput': return <FolderInput size={size} />;
    case 'split': return <Split size={size} />;
    case 'inbox': return <Inbox size={size} />;
    case 'externalLink': return <ExternalLink size={size} />;
    case 'keyboard': return <Keyboard size={size} />;
    case 'fileCode': return <FileCode2 size={size} />;
    case 'sparkles': return <Sparkles size={size} />;
    case 'scrollText': return <ScrollText size={size} />;
    case 'eyeOff': return <EyeOff size={size} />;
    case 'blocks': return <Blocks size={size} />;
    case 'fileText': return <FileText size={size} />;
    case 'cast': return <Cast size={size} />;
    case 'import': return <Import size={size} />;
  }
}

function formatExperimentsTelemetry(
  status: HostExperimentsStatus | null,
  anyEnabled: boolean,
  s: I18nDictionary,
): string | null {
  if (!status) return null;
  if (!status.relay_proxy_running) return s.settingsHostDevModeGatewayStopped;
  if (status.last_intercepted_at_ms > 0) {
    const formattedTime = new Date(status.last_intercepted_at_ms).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
    return fillTemplate(s.settingsHostDevModeSynced, {
      time: formattedTime,
      count: String(status.intercept_count),
    });
  }
  return anyEnabled ? s.settingsHostDevModeWaitingSync : null;
}

interface ExperimentGridCellProps {
  item: HostExperimentItem;
  enabled: boolean;
  saving: boolean;
  s: I18nDictionary;
  onToggle: (item: HostExperimentItem, next: boolean) => void;
}

function ExperimentGridCell({ item, enabled, saving, s, onToggle }: ExperimentGridCellProps) {
  const title = s[item.titleKey];
  const description = s[item.descKey];
  const flagHint = `${s.settingsHostFlagsFlagTooltipPrefix}${item.flags.join(', ')}`;

  return (
    <div
      role="group"
      aria-label={title}
      onClick={() => {
        if (!saving) onToggle(item, !enabled);
      }}
      className={clsx(
        'group flex items-start justify-between gap-3 rounded-xl px-3 py-2.5 transition-colors duration-150',
        saving ? 'cursor-not-allowed opacity-70' : 'cursor-pointer',
        enabled
          ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,transparent)]'
          : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_4%,transparent)]',
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        <StudioTooltip text={flagHint} position="above" delay={240}>
          <span
            className="mt-0.5 shrink-0 transition-colors duration-150"
            style={{
              color: enabled
                ? 'var(--md-sys-color-primary)'
                : 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {renderExperimentIcon(item.icon)}
          </span>
        </StudioTooltip>
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-semibold leading-snug text-[var(--md-sys-color-on-surface)]">
            {title}
          </div>
          <p className="mt-0.5 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
            {description}
          </p>
        </div>
      </div>

      <div
        className="shrink-0 pt-0.5"
        onClick={(e) => e.stopPropagation()}
      >
        <StudioSwitch
          checked={enabled}
          disabled={saving}
          onCheckedChange={(checked) => onToggle(item, checked)}
        />
      </div>
    </div>
  );
}

interface ExperimentGroupCardProps {
  group: HostExperimentGroup;
  visibleItems: readonly HostExperimentItem[];
  config: AppConfig | null;
  saving: boolean;
  s: I18nDictionary;
  onToggleItem: (item: HostExperimentItem, next: boolean) => void;
  onToggleGroup: (group: HostExperimentGroup, next: boolean) => void;
}

function ExperimentGroupCard({
  group,
  visibleItems,
  config,
  saving,
  s,
  onToggleItem,
  onToggleGroup,
}: ExperimentGroupCardProps) {
  const groupTitle = s[group.titleKey];
  const groupEnabledCount = group.items.filter((item) => isHostExperimentItemEnabled(config, item)).length;
  const allGroupEnabled = groupEnabledCount === group.items.length;

  return (
    <SettingsCard
      title={groupTitle}
      icon={renderExperimentIcon(group.icon, 18)}
      trailing={
        <div className="flex items-center gap-2.5">
          <span
            className="text-xs font-medium tabular-nums"
            style={{
              color: groupEnabledCount > 0
                ? 'var(--studio-text-accent)'
                : 'var(--md-sys-color-on-surface-variant)',
            }}
          >
            {groupEnabledCount} / {group.items.length}
          </span>
          <StudioTooltip
            text={fillTemplate(s.settingsHostFlagsGroupToggleTooltip, { group: groupTitle })}
            position="above"
            delay={260}
          >
            <span className="inline-flex">
              <StudioSwitch
                checked={allGroupEnabled}
                disabled={saving}
                onCheckedChange={(checked) => onToggleGroup(group, checked)}
              />
            </span>
          </StudioTooltip>
        </div>
      }
    >
      <div className="grid grid-cols-1 gap-x-4 gap-y-1.5 py-1 md:grid-cols-2">
        {visibleItems.map((item) => (
          <ExperimentGridCell
            key={item.id}
            item={item}
            enabled={isHostExperimentItemEnabled(config, item)}
            saving={saving}
            s={s}
            onToggle={onToggleItem}
          />
        ))}
      </div>
    </SettingsCard>
  );
}

interface ExperimentsCommandBarProps {
  activeCount: number;
  totalCount: number;
  anyEnabled: boolean;
  allEnabled: boolean;
  telemetryText: string | null;
  query: string;
  filter: ExperimentFilterMode;
  saving: boolean;
  s: I18nDictionary;
  onQueryChange: (value: string) => void;
  onFilterChange: (mode: ExperimentFilterMode) => void;
  onEnableAll: () => void;
  onDisableAll: () => void;
  onRefresh: () => void;
}

function ExperimentsCommandBar({
  activeCount,
  totalCount,
  anyEnabled,
  allEnabled,
  telemetryText,
  query,
  filter,
  saving,
  s,
  onQueryChange,
  onFilterChange,
  onEnableAll,
  onDisableAll,
  onRefresh,
}: ExperimentsCommandBarProps) {
  return (
    <section
      className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-5 py-4 shadow-xs"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-baseline gap-2.5">
            <h2 className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
              {s.settingsHostDevModeCardTitle}
            </h2>
            <span className="text-xs font-medium tabular-nums text-[var(--studio-text-accent)]">
              {fillTemplate(s.settingsHostFlagsActiveSummary, {
                count: String(activeCount),
                total: String(totalCount),
              })}
            </span>
          </div>
          <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostFlagsScopeHint}
            {telemetryText ? (
              <span className="ml-2 tabular-nums opacity-80">· {telemetryText}</span>
            ) : null}
          </p>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {anyEnabled && (
            <StudioButton
              variant="destructive-outline"
              size="xs"
              icon={<PowerOff size={11.5} />}
              disabled={saving}
              onClick={onDisableAll}
            >
              {s.settingsHostFlagsDisableAll}
            </StudioButton>
          )}
          {!allEnabled && (
            <StudioButton
              variant="primary"
              size="xs"
              icon={<Power size={11.5} />}
              disabled={saving}
              onClick={onEnableAll}
            >
              {s.settingsHostFlagsEnableAll}
            </StudioButton>
          )}
          <StudioIconButton
            icon={<RefreshCw size={13} />}
            size="xs"
            variant="outlined"
            className="!h-[26px] !w-[26px]"
            tooltip={s.commonRefresh}
            onClick={onRefresh}
          />
        </div>
      </div>

      <div
        className="my-3 h-px w-full"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <label
          className="flex h-8 min-w-[220px] flex-1 items-center gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_32%,transparent)] px-3 transition-colors duration-150 focus-within:border-[var(--md-sys-color-primary)]"
        >
          <Search size={14} className="shrink-0 text-[var(--md-sys-color-on-surface-variant)]" />
          <input
            type="text"
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder={s.settingsHostFlagsSearchPlaceholder}
            className="w-full min-w-0 bg-transparent text-[13px] text-[var(--md-sys-color-on-surface)] outline-none placeholder:text-[var(--md-sys-color-on-surface-variant)]/75"
          />
          {query && (
            <button
              type="button"
              onClick={() => onQueryChange('')}
              className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--md-sys-color-on-surface-variant)] transition-colors duration-150 hover:text-[var(--md-sys-color-on-surface)]"
              aria-label={s.settingsHostFlagsClearFilter}
            >
              <X size={13} />
            </button>
          )}
        </label>

        <StudioSegmented<ExperimentFilterMode>
          size="sm"
          value={filter}
          onChange={onFilterChange}
          options={[
            { value: 'all', label: s.settingsHostFlagsFilterAll, count: totalCount },
            { value: 'enabled', label: s.settingsHostFlagsFilterEnabled, count: activeCount },
            { value: 'disabled', label: s.settingsHostFlagsFilterDisabled, count: totalCount - activeCount },
          ]}
        />
      </div>
    </section>
  );
}

function useHostExperimentsController(config: AppConfig | null, s: I18nDictionary) {
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState<HostExperimentsStatus | null>(null);
  const [statusReads] = useState(createLatestRequestGuard);

  const enabledMask = HOST_EXPERIMENT_ITEMS.map((item) => isHostExperimentItemEnabled(config, item)).join(',');
  const activeCount = HOST_EXPERIMENT_ITEMS.filter((item) => isHostExperimentItemEnabled(config, item)).length;
  const totalCount = HOST_EXPERIMENT_ITEMS.length;
  const anyEnabled = Boolean(
    config?.host_experiments?.enabled && Object.keys(config.host_experiments.overrides ?? {}).length > 0,
  );

  const refreshStatus = useCallback(async () => {
    const token = statusReads.next();
    try {
      const next = await StudioApi.getHostExperimentsStatus();
      if (statusReads.isCurrent(token)) setStatus(next);
    } catch {
      // 忽略单次遥测查询失败，不影响配置展示。
    }
  }, [statusReads]);

  useEffect(() => {
    void refreshStatus();
    return () => { statusReads.invalidate(); };
  }, [refreshStatus, statusReads, enabledMask]);

  const commitConfig = async (
    nextConfig: HostExperimentsConfig,
    verify: (latest: AppConfig | null) => boolean,
    successNotice: string,
  ) => {
    if (saving) return;
    setSaving(true);
    try {
      await StudioApi.saveHostExperimentsConfig(nextConfig);
      const store = useConfigStore.getState();
      const receivedUpdate = (store.config?.config_revision ?? 0) > (config?.config_revision ?? 0);
      if (!receivedUpdate || !verify(store.config)) {
        await store.fetchConfig();
      }
      notify.success(successNotice);
    } catch (error) {
      notify.error(fillTemplate(s.settingsHostDevModeSaveFailed, { error: configSaveErrorMessage(error) }));
    } finally {
      setSaving(false);
    }
  };

  const toggleItem = (item: HostExperimentItem, next: boolean) => {
    const noticeTemplate = item.requiresRestart
      ? (next ? s.settingsHostFlagRestartEnabledNotice : s.settingsHostFlagRestartDisabledNotice)
      : (next ? s.settingsHostFlagEnabledNotice : s.settingsHostFlagDisabledNotice);
    void commitConfig(
      buildNextHostExperimentsConfig(config, item, next),
      (latest) => isHostExperimentItemEnabled(latest, item) === next,
      fillTemplate(noticeTemplate, { name: s[item.titleKey] }),
    );
  };

  const toggleGroup = (group: HostExperimentGroup, next: boolean) => {
    const noticeTemplate = next
      ? s.settingsHostFlagsGroupEnabledNotice
      : s.settingsHostFlagsGroupDisabledNotice;
    void commitConfig(
      buildBatchHostExperimentsConfig(config, group.items, next),
      (latest) => group.items.every((item) => isHostExperimentItemEnabled(latest, item) === next),
      fillTemplate(noticeTemplate, { group: s[group.titleKey], count: String(group.items.length) }),
    );
  };

  const enableAll = () => {
    void commitConfig(
      buildBatchHostExperimentsConfig(config, HOST_EXPERIMENT_ITEMS, true),
      (latest) => HOST_EXPERIMENT_ITEMS.every((item) => isHostExperimentItemEnabled(latest, item)),
      fillTemplate(s.settingsHostFlagsEnableAllNotice, { count: String(totalCount) }),
    );
  };

  const disableAll = () => {
    void commitConfig(
      { enabled: false, overrides: {} },
      (latest) => !latest?.host_experiments?.enabled,
      s.settingsHostFlagsResetNotice,
    );
  };

  return {
    saving,
    activeCount,
    totalCount,
    allEnabled: activeCount === totalCount,
    anyEnabled,
    telemetryText: formatExperimentsTelemetry(status, anyEnabled, s),
    refreshStatus,
    toggleItem,
    toggleGroup,
    enableAll,
    disableAll,
  };
}

interface ExperimentsEmptyStateProps {
  s: I18nDictionary;
  onClear: () => void;
}

function ExperimentsEmptyState({ s, onClear }: ExperimentsEmptyStateProps) {
  return (
    <section className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-6 py-10 text-center">
      <div className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
        {s.settingsHostFlagsEmptyTitle}
      </div>
      <p className="text-xs text-[var(--md-sys-color-on-surface-variant)]">
        {s.settingsHostFlagsEmptyDesc}
      </p>
      <StudioButton variant="outlined" size="xs" className="mt-1" onClick={onClear}>
        {s.settingsHostFlagsClearFilter}
      </StudioButton>
    </section>
  );
}

export interface HostDeveloperModeCardProps {
  config: AppConfig | null;
}

/** 宿主实验开关控制台：支持一键全开/全关、按组批量切换、即时搜索筛选与双列高密度网格浏览。 */
export const HostDeveloperModeCard: React.FC<HostDeveloperModeCardProps> = ({ config }) => {
  const { s } = useTranslation();
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<ExperimentFilterMode>('all');
  const ctrl = useHostExperimentsController(config, s);

  const filteredGroups = useMemo(
    () =>
      HOST_EXPERIMENT_GROUPS.map((group) => ({
        group,
        items: group.items.filter((item) => {
          const isOn = isHostExperimentItemEnabled(config, item);
          if (filter === 'enabled' && !isOn) return false;
          if (filter === 'disabled' && isOn) return false;
          return matchesHostExperimentQuery(item, query, s[item.titleKey], s[item.descKey]);
        }),
      })).filter((entry) => entry.items.length > 0),
    [config, filter, query, s],
  );

  return (
    <div className="flex w-full flex-col gap-4">
      <ExperimentsCommandBar
        activeCount={ctrl.activeCount}
        totalCount={ctrl.totalCount}
        anyEnabled={ctrl.anyEnabled}
        allEnabled={ctrl.allEnabled}
        telemetryText={ctrl.telemetryText}
        query={query}
        filter={filter}
        saving={ctrl.saving}
        s={s}
        onQueryChange={setQuery}
        onFilterChange={setFilter}
        onEnableAll={ctrl.enableAll}
        onDisableAll={ctrl.disableAll}
        onRefresh={() => void ctrl.refreshStatus()}
      />

      {filteredGroups.length > 0 ? (
        filteredGroups.map(({ group, items }) => (
          <ExperimentGroupCard
            key={group.id}
            group={group}
            visibleItems={items}
            config={config}
            saving={ctrl.saving}
            s={s}
            onToggleItem={ctrl.toggleItem}
            onToggleGroup={ctrl.toggleGroup}
          />
        ))
      ) : (
        <ExperimentsEmptyState
          s={s}
          onClear={() => {
            setQuery('');
            setFilter('all');
          }}
        />
      )}
    </div>
  );
};
