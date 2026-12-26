import { formatMessage } from '../../../i18n/lookup.ts';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Info, Search, X } from 'lucide-react';
import type { AppConfig } from '../../../types';
import type { HostExperimentsConfig, HostExperimentsStatus } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useConfigStore } from '../../../stores/useConfigStore';
import { notify } from '../../../stores/useNotificationStore';
import { type I18nDictionary, useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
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
  type HostExperimentItem,
} from '../lib/hostExperimentCatalog';
import { ExperimentGroupCard } from './HostExperimentGroupCard';

type ExperimentFilterMode = 'all' | 'enabled' | 'disabled';

interface ExperimentsCommandBarProps {
  activeCount: number;
  totalCount: number;
  anyEnabled: boolean;
  allEnabled: boolean;
  gatewayStopped: boolean;
  query: string;
  filter: ExperimentFilterMode;
  saving: boolean;
  s: I18nDictionary;
  onQueryChange: (value: string) => void;
  onFilterChange: (mode: ExperimentFilterMode) => void;
  onEnableAll: () => void;
  onDisableAll: () => void;
  onRetryStatus: () => void;
}

function ExperimentsScopeHint({ s }: { s: I18nDictionary }) {
  return (
    <div className="flex shrink-0 items-center gap-1 text-[12px] text-[var(--studio-text-muted)]">
      <span>{s.settingsHostFlagsScopeHint}</span>
      <StudioTooltip text={s.settingsHostFlagsScopeTooltip} position="below" delay={180} maxWidth={300}>
        <button
          type="button"
          aria-label={s.settingsHostFlagsScopeTooltip}
          className="inline-flex h-4 w-4 cursor-help items-center justify-center rounded-full text-[var(--studio-text-muted)]/85 transition-colors hover:text-[var(--studio-text-primary)]"
        >
          <Info size={12.5} />
        </button>
      </StudioTooltip>
    </div>
  );
}

function ExperimentsSearchInput({
  query,
  s,
  onQueryChange,
}: Pick<ExperimentsCommandBarProps, 'query' | 's' | 'onQueryChange'>) {
  return (
    <label className="flex h-8 min-w-0 flex-1 items-center gap-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] px-2.5 transition-[width,border-color] duration-200 focus-within:border-[var(--md-sys-color-primary)] @4xl:w-[220px] @4xl:flex-initial @4xl:focus-within:w-[252px]">
      <Search size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
      <input
        type="text"
        value={query}
        onChange={(e) => onQueryChange(e.target.value)}
        placeholder={s.settingsHostFlagsSearchPlaceholder}
        className="w-full min-w-0 bg-transparent text-[12px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]"
      />
      {query && (
        <button
          type="button"
          onClick={() => onQueryChange('')}
          className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)]"
          aria-label={s.settingsHostFlagsClearFilter}
        >
          <X size={12} />
        </button>
      )}
    </label>
  );
}

function ExperimentsCommandBar({
  activeCount,
  totalCount,
  anyEnabled,
  allEnabled,
  gatewayStopped,
  query,
  filter,
  saving,
  s,
  onQueryChange,
  onFilterChange,
  onEnableAll,
  onDisableAll,
  onRetryStatus,
}: ExperimentsCommandBarProps) {
  return (
    <div className="flex flex-col gap-3">
      <div className="flex min-h-[38px] flex-wrap items-center gap-x-2.5 gap-y-2">
        <div className="order-1 max-w-full shrink-0 overflow-x-auto">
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

        <div className="order-3 flex w-full min-w-0 items-center gap-3 @4xl:contents">
          <div className="hidden @4xl:order-2 @4xl:ml-0.5 @4xl:flex">
            <ExperimentsScopeHint s={s} />
          </div>

          <div className="flex min-w-0 flex-1 items-center @4xl:order-3 @4xl:ml-auto @4xl:flex-initial">
            <ExperimentsSearchInput query={query} s={s} onQueryChange={onQueryChange} />
          </div>

          <div className="flex shrink-0 @4xl:hidden">
            <ExperimentsScopeHint s={s} />
          </div>
        </div>

        <span
          aria-hidden="true"
          className="hidden h-4 w-px shrink-0 bg-[var(--md-sys-color-outline-variant)]/75 @4xl:order-4 @4xl:block"
        />

        <div className="order-2 ml-auto flex shrink-0 items-center gap-1.5 @4xl:order-5 @4xl:ml-0">
          {anyEnabled && (
            <StudioButton variant="outlined" size="sm" disabled={saving} onClick={onDisableAll}>
              {s.settingsHostFlagsDisableAll}
            </StudioButton>
          )}
          {!allEnabled && (
            <StudioButton variant="outlined" size="sm" disabled={saving} onClick={onEnableAll}>
              {s.settingsHostFlagsEnableAll}
            </StudioButton>
          )}
        </div>
      </div>

      {gatewayStopped && (
        <StudioInlineAlert
          variant="warning"
          className="items-center"
          action={
            <button
              type="button"
              onClick={onRetryStatus}
              className="inline-flex h-7 cursor-pointer items-center rounded-lg px-2.5 text-[12px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,currentColor_10%,transparent)]"
            >
              {s.settingsHostFlagsRecheck}
            </button>
          }
        >
          {s.settingsHostDevModeGatewayStopped}
        </StudioInlineAlert>
      )}
    </div>
  );
}

function useExperimentStatus(enabledMask: string) {
  const [status, setStatus] = useState<HostExperimentsStatus | null>(null);
  const [statusReads] = useState(createLatestRequestGuard);

  const refreshStatus = useCallback(async () => {
    const token = statusReads.next();
    try {
      const next = await StudioApi.getHostExperimentsStatus();
      if (statusReads.isCurrent(token)) setStatus(next);
    } catch {
      // 忽略单次状态检查失败，不阻断开关浏览。
    }
  }, [statusReads]);

  useEffect(() => {
    void refreshStatus();
    return () => { statusReads.invalidate(); };
  }, [refreshStatus, statusReads, enabledMask]);

  return { status, refreshStatus };
}

function useHostExperimentsController(config: AppConfig | null, s: I18nDictionary) {
  const [saving, setSaving] = useState(false);
  const enabledItems = useMemo(
    () => new Set(HOST_EXPERIMENT_ITEMS.filter((item) => isHostExperimentItemEnabled(config, item))),
    [config],
  );
  const { status, refreshStatus } = useExperimentStatus(Array.from(enabledItems, (item) => item.id).join(','));
  const activeCount = enabledItems.size;
  const totalCount = HOST_EXPERIMENT_ITEMS.length;
  const anyEnabled = Boolean(
    config?.host_experiments?.enabled && Object.keys(config.host_experiments.overrides ?? {}).length > 0,
  );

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
      notify.error(fillTemplate(s.settingsHostDevModeSaveFailed, { error: configSaveErrorMessage(error, s.commonUnknownError) }));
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
    const hasRestartItem = group.items.some((item) => item.requiresRestart);
    const noticeKey = next
      ? (hasRestartItem ? 'settingsHostFlagsGroupRestartEnabledNotice' : 'settingsHostFlagsGroupEnabledNotice')
      : 'settingsHostFlagsGroupDisabledNotice';
    void commitConfig(
      buildBatchHostExperimentsConfig(config, group.items, next),
      (latest) => group.items.every((item) => isHostExperimentItemEnabled(latest, item) === next),
      formatMessage(s, noticeKey, { group: s[group.titleKey], count: group.items.length }),
    );
  };

  const enableAll = () => {
    void commitConfig(
      buildBatchHostExperimentsConfig(config, HOST_EXPERIMENT_ITEMS, true),
      (latest) => HOST_EXPERIMENT_ITEMS.every((item) => isHostExperimentItemEnabled(latest, item)),
      formatMessage(s, 'settingsHostFlagsEnableAllNotice', { count: String(totalCount) }),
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
    enabledItems,
    activeCount,
    totalCount,
    allEnabled: activeCount === totalCount,
    anyEnabled,
    gatewayStopped: status !== null && !status.relay_proxy_running,
    refreshStatus,
    toggleItem,
    toggleGroup,
    enableAll,
    disableAll,
  };
}

function ExperimentsEmptyState({ s, onClear }: { s: I18nDictionary; onClear: () => void }) {
  return (
    <section
      className="flex flex-col items-center justify-center gap-1.5 rounded-2xl px-6 py-12 text-center"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 42%, var(--md-sys-color-surface))',
      }}
    >
      <div className="text-[13.5px] font-medium text-[var(--studio-text-primary)]">
        {s.settingsHostFlagsEmptyTitle}
      </div>
      <p className="text-[12px] text-[var(--studio-text-muted)]">
        {s.settingsHostFlagsEmptyDesc}
      </p>
      <StudioButton variant="outlined" size="xs" className="mt-2" onClick={onClear}>
        {s.settingsHostFlagsClearFilter}
      </StudioButton>
    </section>
  );
}

interface HostDeveloperModeCardProps {
  config: AppConfig | null;
}

/** 宿主实验开关控制台：单行命令栏 + 置顶聚焦面块与通透双列分组列表，支持即时搜索、筛选与按组批量启停。 */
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
          const isOn = ctrl.enabledItems.has(item);
          if (filter === 'enabled' && !isOn) return false;
          if (filter === 'disabled' && isOn) return false;
          return matchesHostExperimentQuery(item, query, s[item.titleKey], s[item.descKey]);
        }),
      })).filter((entry) => entry.items.length > 0),
    [ctrl.enabledItems, filter, query, s],
  );

  return (
    <div className="flex w-full flex-col gap-7">
      <ExperimentsCommandBar
        activeCount={ctrl.activeCount}
        totalCount={ctrl.totalCount}
        anyEnabled={ctrl.anyEnabled}
        allEnabled={ctrl.allEnabled}
        gatewayStopped={ctrl.gatewayStopped}
        query={query}
        filter={filter}
        saving={ctrl.saving}
        s={s}
        onQueryChange={setQuery}
        onFilterChange={setFilter}
        onEnableAll={ctrl.enableAll}
        onDisableAll={ctrl.disableAll}
        onRetryStatus={() => void ctrl.refreshStatus()}
      />

      {filteredGroups.length > 0 ? (
        filteredGroups.map(({ group, items }) => (
          <ExperimentGroupCard
            key={group.id}
            group={group}
            visibleItems={items}
            enabledItems={ctrl.enabledItems}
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
