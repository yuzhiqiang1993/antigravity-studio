import React, { useEffect, useMemo, useState } from 'react';
import { ArrowLeft, ExternalLink, Globe, Power } from 'lucide-react';
import type {
  AccountInfo,
  BrowserLaunchTarget,
  ManagedBrowserProfileView,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import {
  SYSTEM_DEFAULT_TARGET,
  findEmailMatchedSystemProfile,
  findManagedProfileById,
  resolveAccountBindingTarget,
  resolveTargetDisplay,
  sameBrowserTarget,
} from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { displayMaskedEmail } from '../../utils/privacy';
import {
  BrowserProfileConfigForm,
  buildCreateProfileRequest,
  buildUpdateProfileRequest,
  createBrowserProfileFormDraft,
  isBrowserProfileDraftValid,
  type BrowserProfileFormDraft,
} from './BrowserProfileConfigForm';
import { AccountBrowserViewSection } from './AccountBrowserBindingSections';

type DialogViewMode = 'view' | 'edit' | 'create';

interface AccountBrowserBindingDialogProps {
  account: AccountInfo;
  onDismiss: () => void;
  onManageProfiles?: () => void;
}

async function submitAccountBrowserAction(params: {
  viewMode: DialogViewMode;
  accountId: string;
  bindingChanged: boolean;
  selectedTarget: BrowserLaunchTarget;
  formValid: boolean;
  formDraft: BrowserProfileFormDraft;
  editingProfile: ManagedBrowserProfileView | null;
  s: ReturnType<typeof useTranslation>['s'];
  t: ReturnType<typeof useTranslation>['t'];
  onDoneView: () => void;
  onCreated: (profileId: string) => void;
  onUpdated: () => void;
}) {
  const { viewMode, accountId, bindingChanged, selectedTarget, formValid, formDraft, editingProfile, s, t, onDoneView, onCreated, onUpdated } = params;
  const st = useBrowserProfileStore.getState();
  if (viewMode === 'view') {
    if (!bindingChanged) return;
    await st.bindAccountTarget(accountId, selectedTarget);
    notify.success(s.browserToastBound);
    onDoneView();
    return;
  }
  if (!formValid) return;
  if (viewMode === 'edit' && editingProfile) {
    const updated = await st.updateManagedProfile(buildUpdateProfileRequest(editingProfile.id, formDraft, false));
    notify.success(t('browserToastUpdated', { name: updated.name }));
    onUpdated();
  } else if (viewMode === 'create') {
    const created = await st.createManagedProfile(buildCreateProfileRequest({ ...formDraft, bindAccountId: accountId }));
    notify.success(t('browserToastCreated', { name: created.name }));
    onCreated(created.id);
  }
}

function useAccountBrowserDialogState(account: AccountInfo, onDismiss: () => void) {
  const { s, t } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureLoaded = useBrowserProfileStore((st) => st.ensureLoaded);

  useEffect(() => { void ensureLoaded(); }, [ensureLoaded]);

  const email = (account.profile?.email || '').trim() || account.id;
  const initialTarget = resolveAccountBindingTarget(snapshot, account.id) ?? SYSTEM_DEFAULT_TARGET;
  const globalDisplay = resolveTargetDisplay(snapshot, snapshot?.default_target, s.browserSystemDefault);
  const matchedSys = useMemo(() => findEmailMatchedSystemProfile(snapshot, email), [snapshot, email]);
  const profileBrowsers = useMemo(() => (snapshot?.browsers ?? []).filter((b) => b.available && b.supports_profiles), [snapshot]);

  const [viewMode, setViewMode] = useState<DialogViewMode>('view');
  const [selection, setSelectedTarget] = useState<BrowserLaunchTarget | null>(null);
  const selectedTarget = selection ?? initialTarget;
  const [editingProfileId, setEditingProfileId] = useState<string | null>(null);
  const [formDraft, setFormDraft] = useState<BrowserProfileFormDraft>(() =>
    createBrowserProfileFormDraft({ mode: 'create', defaultBrowserId: profileBrowsers[0]?.id ?? '', initialAccount: account }),
  );
  const [saving, setSaving] = useState(false);
  const [closingWindow, setClosingWindow] = useState(false);

  const editingProfile = useMemo(
    () => (editingProfileId ? findManagedProfileById(snapshot, editingProfileId) : null),
    [snapshot, editingProfileId],
  );
  const effectiveViewTarget = selectedTarget.mode === 'system_default'
    ? (snapshot?.default_target ?? SYSTEM_DEFAULT_TARGET)
    : selectedTarget;
  const activeManaged = effectiveViewTarget.mode === 'managed_profile'
    ? findManagedProfileById(snapshot, effectiveViewTarget.profile_id)
    : null;
  const bindingChanged = Boolean(initialTarget.needs_confirmation) || !sameBrowserTarget(selectedTarget, initialTarget);
  const formBrowser = snapshot?.browsers.find((b) => b.id === formDraft.browserId) ?? null;
  const formValid = isBrowserProfileDraftValid(viewMode === 'edit' ? 'edit' : 'create', formDraft, formBrowser?.engine === 'gecko');

  const enterCreate = () => {
    setEditingProfileId(null);
    setFormDraft(createBrowserProfileFormDraft({ mode: 'create', defaultBrowserId: profileBrowsers[0]?.id ?? '', initialAccount: account }));
    setViewMode('create');
  };
  const enterEdit = (profile: ManagedBrowserProfileView) => {
    setEditingProfileId(profile.id);
    setFormDraft(createBrowserProfileFormDraft({ mode: 'edit', editingProfile: profile, defaultBrowserId: profile.browser_id }));
    setViewMode('edit');
  };
  const patchForm = (patch: Partial<BrowserProfileFormDraft>) => setFormDraft((prev) => ({ ...prev, ...patch }));

  const closeRunning = (profile: ManagedBrowserProfileView) => {
    if (closingWindow || !profile.is_running) return;
    setClosingWindow(true);
    void useBrowserProfileStore.getState().closeManagedProfile(profile.id)
      .then(() => notify.success(t('browserToastClosed', { name: profile.name })))
      .catch((err: unknown) => notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError })))
      .finally(() => setClosingWindow(false));
  };

  const submitPrimary = async () => {
    if (saving) return;
    setSaving(true);
    try {
      await submitAccountBrowserAction({
        viewMode, accountId: account.id, bindingChanged, selectedTarget, formValid, formDraft, editingProfile, s, t,
        onDoneView: onDismiss,
        onUpdated: () => setViewMode('view'),
        onCreated: (profileId) => { setSelectedTarget({ mode: 'managed_profile', profile_id: profileId }); setViewMode('view'); },
      });
    } catch (err: unknown) {
      notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    } finally {
      setSaving(false);
    }
  };

  return {
    snapshot, email, globalDisplay, matchedSys, viewMode, setViewMode,
    selectedTarget, setSelectedTarget, activeManaged,
    editingProfile, formDraft, patchForm, bindingChanged, formValid,
    saving, closingWindow, enterCreate, enterEdit, closeRunning, submitPrimary,
  };
}

function DialogFooterBar({
  viewMode,
  bindingChanged,
  formValid,
  saving,
  closingWindow,
  runningManaged,
  onBack,
  onOpenBrowser,
  onCloseBrowser,
  onManageProfiles,
  onDismiss,
  onPrimary,
}: {
  viewMode: DialogViewMode;
  bindingChanged: boolean;
  formValid: boolean;
  saving: boolean;
  closingWindow: boolean;
  runningManaged: ManagedBrowserProfileView | null;
  onBack: () => void;
  onOpenBrowser: () => void;
  onCloseBrowser: () => void;
  onManageProfiles?: () => void;
  onDismiss: () => void;
  onPrimary: () => void;
}) {
  const { s } = useTranslation();
  if (viewMode !== 'view') {
    return (
      <>
        <StudioButton type="button" variant="text" size="sm" icon={<ArrowLeft size={13} />} onClick={onBack}>
          {s.browserFormBack}
        </StudioButton>
        <div className="flex items-center gap-2">
          <StudioButton type="button" variant="outlined" size="sm" onClick={onBack}>{s.commonCancel}</StudioButton>
          <StudioButton type="button" variant="primary" size="sm" loading={saving} disabled={!formValid} onClick={onPrimary}>
            {viewMode === 'create' ? s.browserAccountActionCreateBind : s.browserActionSave}
          </StudioButton>
        </div>
      </>
    );
  }
  return (
    <>
      <div>
        {onManageProfiles && (
          <StudioButton type="button" variant="text" size="sm" onClick={() => { onDismiss(); onManageProfiles(); }}>
            {s.browserAccountManageAllLink}
          </StudioButton>
        )}
      </div>
      <div className="flex items-center gap-2">
        {bindingChanged ? (
          <>
            <StudioButton type="button" variant="outlined" size="sm" onClick={onDismiss}>{s.commonCancel}</StudioButton>
            <StudioButton type="button" variant="primary" size="sm" loading={saving} onClick={onPrimary}>
              {s.browserAccountActionSaveBind}
            </StudioButton>
          </>
        ) : runningManaged ? (
          <StudioButton
            type="button"
            variant="destructive-outline"
            size="sm"
            loading={closingWindow}
            icon={<Power size={13} />}
            onClick={onCloseBrowser}
          >
            {s.browserActionCloseInstance}
          </StudioButton>
        ) : (
          <StudioButton type="button" variant="primary" size="sm" icon={<ExternalLink size={13} />} onClick={onOpenBrowser}>
            {s.browserActionOpenBrowser}
          </StudioButton>
        )}
      </div>
    </>
  );
}

export const AccountBrowserBindingDialog: React.FC<AccountBrowserBindingDialogProps> = ({
  account,
  onDismiss,
  onManageProfiles,
}) => {
  const { s } = useTranslation();
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const launchBrowserSession = useBrowserProfileStore((st) => st.launchBrowserSession);
  const st = useAccountBrowserDialogState(account, onDismiss);
  const runningManaged = st.activeManaged?.is_running ? st.activeManaged : null;
  const headerIcon = st.activeManaged ? (
    <BrowserBrandIcon browserId={st.activeManaged.browser_id} engine={st.activeManaged.browser_engine} size={18} />
  ) : (
    <Globe size={18} />
  );

  return (
    <StudioDialogScaffold
      title={displayMaskedEmail(st.email, privacy)}
      subtitle={
        st.viewMode === 'edit'
          ? s.browserEditManagedTitle
          : st.viewMode === 'create'
            ? s.browserCreateManagedTitle
            : s.browserAccountDialogSubtitle
      }
      icon={headerIcon}
      maxWidth={560}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <DialogFooterBar
          viewMode={st.viewMode}
          bindingChanged={st.bindingChanged}
          formValid={st.formValid}
          saving={st.saving}
          closingWindow={st.closingWindow}
          runningManaged={runningManaged}
          onBack={() => st.setViewMode('view')}
          onOpenBrowser={() => {
            void launchBrowserSession({ accountId: account.id });
          }}
          onCloseBrowser={() => { if (runningManaged) st.closeRunning(runningManaged); }}
          onManageProfiles={onManageProfiles}
          onDismiss={onDismiss}
          onPrimary={() => void st.submitPrimary()}
        />
      }
    >
      <div className="py-1">
        {st.viewMode === 'view' && st.selectedTarget.needs_confirmation && (
          <p className="mb-3 text-xs text-[var(--studio-badge-warning-fg)]">{s.backupBrowserConfirmLocal}</p>
        )}
        {st.viewMode === 'view' ? (
          <AccountBrowserViewSection
            snapshot={st.snapshot}
            email={st.email}
            globalLabel={st.globalDisplay.label}
            selectedTarget={st.selectedTarget}
            matchedSys={st.matchedSys}
            onSelect={st.setSelectedTarget}
            onCreateNew={st.enterCreate}
            onEditManaged={st.enterEdit}
          />
        ) : (
          <BrowserProfileConfigForm
            mode={st.viewMode === 'edit' ? 'edit' : 'create'}
            draft={st.formDraft}
            editingProfile={st.editingProfile}
            browsers={st.snapshot?.browsers ?? []}
            accounts={[account]}
            fixedAccount={account}
            localProxyHints={st.snapshot?.local_proxy_hints ?? []}
            showAccountPicker={false}
            onChange={st.patchForm}
          />
        )}
      </div>
    </StudioDialogScaffold>
  );
};
