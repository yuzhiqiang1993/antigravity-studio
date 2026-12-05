import React from 'react';
import { StudioApi } from '../../ipc/bindings';
import { UpdateDialog } from './UpdateDialog';
import { useUpdateStore } from '../../stores/useUpdateStore';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';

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
      subtitle="暂时连不上更新服务，可能是触发了 GitHub 限流或网络波动，也可以直接去 Releases 页面看看。"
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
