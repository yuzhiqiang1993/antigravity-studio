import React, { useEffect, useMemo, useState } from 'react';
import { Globe, Search } from 'lucide-react';
import type {
  AccountInfo,
  BrowserEnvironmentSnapshot,
  ManagedBrowserProfileView,
  SystemBrowserProfile,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { BROWSER_REFRESH_INTERVAL_MS, useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import {
  SYSTEM_DEFAULT_TARGET,
  formatProfileBytes,
  type BrowserEngine,
} from '../../domain/browser/targetDisplay';
import { BrowserManagedTab } from './BrowserManagedTab';
import { BrowserSystemTab } from './BrowserSystemTab';
import { BrowserKernelsTab } from './BrowserKernelsTab';
import { BrowserDialogHeaderTools, SharedStorageFooter } from './BrowserDialogChrome';
import { BrowserLaunchUrlsBar } from './BrowserLaunchUrlsBar';
import { ManagedProfileEditorPanel, type ManagedProfileEditorSubmit } from './ManagedProfileEditorPanel';
import { buildCreateProfileRequest, buildUpdateProfileRequest } from './BrowserProfileConfigForm';

type BrowserDialogTab = 'managed' | 'system' | 'kernels';

interface BrowserProfilesDialogProps {
  onClose: () => void;
  initialTab?: BrowserDialogTab;
  initialCreateForAccountId?: string;
}

function filterManagedProfiles(
  list: ManagedBrowserProfileView[],
  query: string,
  accountsById: Map<string, AccountInfo>,
): ManagedBrowserProfileView[] {
  if (!query) return list;
  return list.filter((p) => {
    const bound = (p.bound_account_ids ?? []).map((id) => accountsById.get(id)?.profile?.email || id).join(' ');
    return (
      p.name.toLowerCase().includes(query) ||
      p.browser_name.toLowerCase().includes(query) ||
      (p.detected_email ?? '').toLowerCase().includes(query) ||
      (p.note ?? '').toLowerCase().includes(query) ||
      bound.toLowerCase().includes(query)
    );
  });
}

function filterSystemProfiles(list: SystemBrowserProfile[], query: string): SystemBrowserProfile[] {
  if (!query) return list;
  return list.filter(
    (p) =>
      p.display_name.toLowerCase().includes(query) ||
      p.browser_name.toLowerCase().includes(query) ||
      p.profile_directory.toLowerCase().includes(query) ||
      (p.detected_email ?? '').toLowerCase().includes(query),
  );
}

function useDialogLiveRefresh(refresh: () => Promise<BrowserEnvironmentSnapshot | null>) {
  useEffect(() => {
    void refresh();
    const onFocus = () => void refresh();
    window.addEventListener('focus', onFocus);
    const timer = window.setInterval(() => {
      if (!document.hidden) void refresh();
    }, BROWSER_REFRESH_INTERVAL_MS);
    return () => {
      window.removeEventListener('focus', onFocus);
      window.clearInterval(timer);
    };
  }, [refresh]);
}

function useBrowserDialogActions(
  setBusyId: (id: string | null) => void,
  setSubmitting: (v: boolean) => void,
  onEditorClosed: () => void,
  onSwitchManagedTab: () => void,
) {
  const { s, t } = useTranslation();
  const store = useBrowserProfileStore;

  const failToast = (err: unknown) =>
    notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));

  const runManaged = async (profileId: string, fn: () => Promise<void>) => {
    setBusyId(profileId);
    try {
      await fn();
    } catch (err: unknown) {
      failToast(err);
    } finally {
      setBusyId(null);
    }
  };

  const submitEditor = async (
    mode: 'create' | 'edit',
    editing: ManagedBrowserProfileView | null,
    payload: ManagedProfileEditorSubmit,
  ) => {
    setSubmitting(true);
    try {
      if (mode === 'create') {
        const created = await store.getState().createManagedProfile(buildCreateProfileRequest(payload.draft));
        notify.success(t('browserToastCreated', { name: created.name }));
        onEditorClosed();
        onSwitchManagedTab();
        if (payload.openImmediately) {
          await store.getState().launchBrowserSession({
            accountId: payload.draft.bindAccountId,
            overrideTarget: { mode: 'managed_profile', profile_id: created.id },
          });
        }
      } else if (editing) {
        const updated = await store.getState().updateManagedProfile(
          buildUpdateProfileRequest(editing.id, payload.draft, payload.draft.bindAccountId !== (editing.bound_account_ids?.[0] ?? '')),
        );
        notify.success(t('browserToastUpdated', { name: updated.name }));
        onEditorClosed();
      }
    } catch (err: unknown) {
      failToast(err);
    } finally {
      setSubmitting(false);
    }
  };

  const addCustom = async (payload: {
    name: string;
    engine: BrowserEngine;
    executable_path: string;
    extra_args: string;
  }) => {
    setSubmitting(true);
    try {
      await store.getState().addCustomBrowser(payload);
      notify.success(t('browserToastCustomAdded', { name: payload.name }));
      return true;
    } catch (err: unknown) {
      failToast(err);
      return false;
    } finally {
      setSubmitting(false);
    }
  };

  return { runManaged, submitEditor, addCustom, failToast };
}

function ManagedTabView({
  snapshot,
  accountsById,
  query,
  busyId,
  actions,
  onCreateNew,
  onEdit,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  accountsById: Map<string, AccountInfo>;
  query: string;
  busyId: string | null;
  actions: ReturnType<typeof useBrowserDialogActions>;
  onCreateNew: () => void;
  onEdit: (profile: ManagedBrowserProfileView) => void;
}) {
  const { s, t } = useTranslation();
  const st = useBrowserProfileStore.getState();
  const managed = useMemo(
    () => filterManagedProfiles(snapshot?.managed_profiles ?? [], query, accountsById),
    [snapshot, query, accountsById],
  );
  return (
    <BrowserManagedTab
      profiles={managed}
      defaultTarget={snapshot?.default_target ?? SYSTEM_DEFAULT_TARGET}
      accountsById={accountsById}
      hasQuery={query.length > 0}
      busyId={busyId}
      onCreateNew={onCreateNew}
      onOpen={(p) => {
        void st.launchBrowserSession({
          accountId: p.bound_account_ids?.[0] ?? '',
          overrideTarget: { mode: 'managed_profile', profile_id: p.id },
        });
      }}
      onCloseInstance={(p) => {
        void actions.runManaged(p.id, async () => {
          await st.closeManagedProfile(p.id);
          notify.success(t('browserToastClosed', { name: p.name }));
        });
      }}
      onEdit={onEdit}
      onSetDefault={(p) => {
        void actions.runManaged(p.id, async () => {
          await st.setDefaultTarget({ mode: 'managed_profile', profile_id: p.id });
          notify.success(s.browserToastDefaultSaved);
        });
      }}
      onClearCache={(p) => {
        void actions.runManaged(p.id, async () => {
          const freed = await st.clearManagedProfileCache(p.id);
          notify.success(t('browserToastCacheCleared', { size: formatProfileBytes(freed) }));
        });
      }}
      onDelete={(p) => {
        void actions.runManaged(p.id, async () => {
          await st.deleteManagedProfile(p.id);
          notify.success(t('browserToastDeleted', { name: p.name }));
        });
      }}
    />
  );
}

function BrowserDialogTabContent({
  tab,
  snapshot,
  accounts,
  accountsById,
  query,
  busyId,
  submitting,
  actions,
  onCreateNew,
  onEdit,
}: {
  tab: BrowserDialogTab;
  snapshot: BrowserEnvironmentSnapshot | null;
  accounts: AccountInfo[];
  accountsById: Map<string, AccountInfo>;
  query: string;
  busyId: string | null;
  submitting: boolean;
  actions: ReturnType<typeof useBrowserDialogActions>;
  onCreateNew: () => void;
  onEdit: (profile: ManagedBrowserProfileView) => void;
}) {
  const { s } = useTranslation();
  const st = useBrowserProfileStore.getState();
  const sysProfiles = useMemo(
    () => filterSystemProfiles(snapshot?.system_profiles ?? [], query),
    [snapshot, query],
  );

  if (tab === 'managed') {
    return (
      <ManagedTabView
        snapshot={snapshot}
        accountsById={accountsById}
        query={query}
        busyId={busyId}
        actions={actions}
        onCreateNew={onCreateNew}
        onEdit={onEdit}
      />
    );
  }
  if (tab === 'system') {
    return (
      <BrowserSystemTab
        profiles={sysProfiles}
        defaultTarget={snapshot?.default_target ?? SYSTEM_DEFAULT_TARGET}
        accountBindings={snapshot?.account_bindings ?? {}}
        accounts={accounts}
        hasQuery={query.length > 0}
        onOpen={(p) => {
          void st.launchBrowserSession({
            overrideTarget: { mode: 'system_profile', browser_id: p.browser_id, profile_directory: p.profile_directory },
          });
        }}
        onSetDefault={(p) => {
          void st
            .setDefaultTarget({ mode: 'system_profile', browser_id: p.browser_id, profile_directory: p.profile_directory })
            .then(() => notify.success(s.browserToastDefaultSaved))
            .catch(actions.failToast);
        }}
        onBindAccount={(accId, p) => {
          void st
            .bindAccountTarget(accId, { mode: 'system_profile', browser_id: p.browser_id, profile_directory: p.profile_directory })
            .then(() => notify.success(s.browserToastBound))
            .catch(actions.failToast);
        }}
      />
    );
  }
  return (
    <BrowserKernelsTab
      browsers={snapshot?.browsers ?? []}
      submitting={submitting}
      onAddCustom={actions.addCustom}
      onRemoveCustom={(id) => {
        void st
          .removeCustomBrowser(id)
          .then(() => notify.success(s.browserToastCustomRemoved))
          .catch(actions.failToast);
      }}
    />
  );
}

function BrowserTabsToolbar({
  tab,
  snapshot,
  searchQuery,
  onChangeTab,
  onChangeQuery,
}: {
  tab: BrowserDialogTab;
  snapshot: BrowserEnvironmentSnapshot | null;
  searchQuery: string;
  onChangeTab: (next: BrowserDialogTab) => void;
  onChangeQuery: (next: string) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5">
      <StudioSegmented<BrowserDialogTab>
        value={tab}
        onChange={onChangeTab}
        size="sm"
        height={32}
        options={[
          { value: 'managed', label: `${s.browserTabManaged} (${snapshot?.managed_profiles.length ?? 0})` },
          { value: 'system', label: `${s.browserTabSystem} (${snapshot?.system_profiles.length ?? 0})` },
          { value: 'kernels', label: `${s.browserTabKernels} (${snapshot?.browsers.length ?? 0})` },
        ]}
      />
      {tab !== 'kernels' && (
        <StudioTextField
          value={searchQuery}
          onValueChange={onChangeQuery}
          placeholder={s.browserSearchPlaceholder}
          leadingIcon={<Search size={13} className="text-[var(--studio-text-muted)]" />}
          clearable
          onClear={() => onChangeQuery('')}
          height={32}
          fontSize={12}
          className="w-full sm:w-[230px]"
        />
      )}
    </div>
  );
}

export const BrowserProfilesDialog: React.FC<BrowserProfilesDialogProps> = ({
  onClose,
  initialTab = 'managed',
  initialCreateForAccountId,
}) => {
  const { s, t } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const loading = useBrowserProfileStore((st) => st.loading);
  const refresh = useBrowserProfileStore((st) => st.refresh);
  const accounts = useAccountStore((st) => st.accounts);

  const [tab, setTab] = useState<BrowserDialogTab>(initialTab);
  const [searchQuery, setSearchQuery] = useState('');
  const [editorMode, setEditorMode] = useState<'none' | 'create' | 'edit'>(initialCreateForAccountId ? 'create' : 'none');
  const [editingProfile, setEditingProfile] = useState<ManagedBrowserProfileView | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [closingAll, setClosingAll] = useState(false);

  useDialogLiveRefresh(refresh);

  const accountsById = useMemo(() => new Map(accounts.map((acc) => [acc.id, acc])), [accounts]);
  const actions = useBrowserDialogActions(
    setBusyId,
    setSubmitting,
    () => { setEditorMode('none'); setEditingProfile(null); },
    () => setTab('managed'),
  );
  const openCreator = () => { setEditingProfile(null); setEditorMode('create'); };
  const runningCount = useMemo(
    () => (snapshot?.managed_profiles ?? []).filter((p) => p.is_running).length,
    [snapshot],
  );
  const handleCloseAll = async () => {
    setClosingAll(true);
    try {
      const closed = await useBrowserProfileStore.getState().closeAllManagedProfiles();
      notify.success(t('browserToastClosedAll', { count: closed }));
    } catch (err: unknown) {
      actions.failToast(err);
    } finally {
      setClosingAll(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={s.browserDialogTitle}
      subtitle={s.browserDialogSubtitle}
      icon={<Globe size={18} />}
      maxWidth={840}
      maxHeight="86vh"
      onDismiss={onClose}
      headerAccessory={
        editorMode === 'none' ? (
          <BrowserDialogHeaderTools
            loading={loading}
            runningCount={runningCount}
            closingAll={closingAll}
            onCloseAll={() => void handleCloseAll()}
            onRefresh={() => void refresh()}
            onCreate={openCreator}
          />
        ) : undefined
      }
      actions={editorMode === 'none' ? <SharedStorageFooter snapshot={snapshot} onClose={onClose} onFail={actions.failToast} /> : undefined}
    >
      {editorMode !== 'none' ? (
        <ManagedProfileEditorPanel
          mode={editorMode}
          editingProfile={editingProfile}
          browsers={snapshot?.browsers ?? []}
          accounts={accounts}
          localProxyHints={snapshot?.local_proxy_hints ?? []}
          initialAccountId={editorMode === 'create' ? initialCreateForAccountId : undefined}
          submitting={submitting}
          onCancel={() => { setEditorMode('none'); setEditingProfile(null); }}
          onSubmit={(payload) => actions.submitEditor(editorMode, editingProfile, payload)}
        />
      ) : (
        <div className="flex flex-col gap-3.5 py-1">
          <BrowserTabsToolbar tab={tab} snapshot={snapshot} searchQuery={searchQuery} onChangeTab={setTab} onChangeQuery={setSearchQuery} />
          {tab !== 'kernels' && <BrowserLaunchUrlsBar compact />}
          <BrowserDialogTabContent
            tab={tab}
            snapshot={snapshot}
            accounts={accounts}
            accountsById={accountsById}
            query={searchQuery.trim().toLowerCase()}
            busyId={busyId}
            submitting={submitting}
            actions={actions}
            onCreateNew={openCreator}
            onEdit={(p) => { setEditingProfile(p); setEditorMode('edit'); }}
          />
        </div>
      )}
    </StudioDialogScaffold>
  );
};
