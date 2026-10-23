import React from 'react';
import { StudioApi } from '../ipc/bindings';
import { UpdateDialog } from '../screens/Settings/dialogs/UpdateDialog';
import { useUpdateStore } from '../stores/useUpdateStore';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioButton } from './StudioButton';

/** 全局更新弹窗宿主，保证启动静默检查、侧栏红点和关于页共享同一份状态。 */
export const UpdateDialogHost: React.FC = () => {
  const activeRelease = useUpdateStore((state) => state.activeRelease);
  const downloadState = useUpdateStore((state) => state.downloadState);
  const showUpdateDialog = useUpdateStore((state) => state.showUpdateDialog);
  const restrictedError = useUpdateStore((state) => state.updateRestrictedError);
  const showUpdateRestrictedDialog = useUpdateStore((state) => state.showUpdateRestrictedDialog);
  const setShowUpdateRestrictedDialog = useUpdateStore((state) => state.setShowUpdateRestrictedDialog);
  const dismissUpdateDialog = useUpdateStore((state) => state.dismissUpdateDialog);
  const ignoreActiveVersion = useUpdateStore((state) => state.ignoreActiveVersion);
  if (showUpdateDialog && activeRelease) {
    return (
      <UpdateDialog
        result={activeRelease}
        downloadState={downloadState}
        onDismiss={dismissUpdateDialog}
        onIgnore={() => void ignoreActiveVersion()}
      />
    );
  }

  if (!showUpdateRestrictedDialog || !restrictedError) return null;

  return (
    <StudioDialogScaffold
      title="更新检查受限"
      subtitle="GitHub 接口可能触发频率限制或网络暂时不可用。你仍可在浏览器中查看 Releases。"
      maxWidth={480}
      onDismiss={() => setShowUpdateRestrictedDialog(false)}
      actions={
        <StudioButton
          variant="outlined"
          size="sm"
          onClick={() => {
            void StudioApi.openExternalURL('https://github.com/yuzhiqiang1993/antigravity-studio/releases');
            setShowUpdateRestrictedDialog(false);
          }}
        >
          查看 Releases
        </StudioButton>
      }
    >
      <pre className="max-h-24 overflow-auto rounded-lg border p-3 font-mono text-[11px] whitespace-pre-wrap text-[var(--md-sys-color-on-surface-variant)]">
        {restrictedError}
      </pre>
    </StudioDialogScaffold>
  );
};
