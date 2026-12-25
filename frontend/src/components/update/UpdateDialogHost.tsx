import React from 'react';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { UpdateDialog } from './UpdateDialog';
import { useUpdateStore } from '../../stores/useUpdateStore';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { RELEASES_PAGE_URL } from '../../domain/update/projectLinks';
import { isRequiredUpdate } from '../../domain/update/updatePresentation';

/** 全局更新弹窗宿主，保证启动静默检查、侧栏红点和关于页共享同一份状态。 */
export const UpdateDialogHost: React.FC = () => {
  const { s } = useTranslation();
  const activeRelease = useUpdateStore((state) =>
    state.showUpdateDialog || isRequiredUpdate(state.activeRelease) ? state.activeRelease : null,
  );
  const downloadState = useUpdateStore((state) =>
    (state.showUpdateDialog || isRequiredUpdate(state.activeRelease)) && state.activeRelease
      ? state.downloadState
      : null,
  );
  const restrictedError = useUpdateStore((state) =>
    state.showUpdateRestrictedDialog &&
    !((state.showUpdateDialog || isRequiredUpdate(state.activeRelease)) && state.activeRelease)
      ? state.updateRestrictedError
      : null,
  );
  const setShowUpdateRestrictedDialog = useUpdateStore((state) => state.setShowUpdateRestrictedDialog);
  const dismissUpdateDialog = useUpdateStore((state) => state.dismissUpdateDialog);
  const ignoreActiveVersion = useUpdateStore((state) => state.ignoreActiveVersion);
  if (activeRelease && downloadState) {
    return (
      <UpdateDialog
        result={activeRelease}
        downloadState={downloadState}
        onDismiss={dismissUpdateDialog}
        onIgnore={() => void ignoreActiveVersion()}
      />
    );
  }

  if (!restrictedError) return null;

  return (
    <StudioDialogScaffold
      title={s.updateCheckRestrictedTitle}
      subtitle={s.updateCheckRestrictedHint}
      maxWidth={480}
      onDismiss={() => setShowUpdateRestrictedDialog(false)}
      actions={
        <StudioButton
          variant="outlined"
          size="sm"
          onClick={() => {
            void StudioApi.openExternalURL(RELEASES_PAGE_URL);
            setShowUpdateRestrictedDialog(false);
          }}
        >
          {s.updateDialogRestrictedOpenReleases}
        </StudioButton>
      }
    >
      <pre className="max-h-24 overflow-auto rounded-lg border p-3 font-mono text-[11px] whitespace-pre-wrap text-[var(--md-sys-color-on-surface-variant)]">
        {restrictedError}
      </pre>
    </StudioDialogScaffold>
  );
};
