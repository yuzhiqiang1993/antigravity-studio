import React from 'react';
import { X } from 'lucide-react';
import { StudioApi } from '../ipc/bindings';
import { UpdateDialog } from '../screens/Settings/dialogs/UpdateDialog';
import { useUpdateStore } from '../stores/useUpdateStore';
import { StudioModalBackdrop } from './StudioModalBackdrop';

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
    <StudioModalBackdrop onDismiss={() => setShowUpdateRestrictedDialog(false)}>
      <div
        className="w-full rounded-[22px] border p-6 shadow-2xl"
        style={{
          width: 'min(480px, 94vw)',
          backgroundColor: 'var(--md-sys-color-surface-container-high)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-base font-bold text-[var(--md-sys-color-on-surface)]">更新检查受限</h2>
            <p className="mt-1 text-sm leading-5 text-[var(--md-sys-color-on-surface-variant)]">
              GitHub 接口可能触发频率限制或网络暂时不可用。你仍可在浏览器中查看 Releases。
            </p>
          </div>
          <button
            type="button"
            onClick={() => setShowUpdateRestrictedDialog(false)}
            className="rounded-full p-1.5 text-[var(--md-sys-color-on-surface-variant)] hover:bg-[var(--md-sys-color-surface-variant)]"
            aria-label="关闭"
          >
            <X size={17} />
          </button>
        </div>
        <pre className="mt-4 max-h-24 overflow-auto rounded-lg border p-3 font-mono text-[11px] whitespace-pre-wrap text-[var(--md-sys-color-on-surface-variant)]">
          {restrictedError}
        </pre>
        <div className="mt-4 flex justify-end gap-2">
          <button
            type="button"
            onClick={() => {
              void StudioApi.openExternalURL('https://github.com/yuzhiqiang1993/antigravity-studio/releases');
              setShowUpdateRestrictedDialog(false);
            }}
            className="rounded-lg border px-3 py-1.5 text-xs"
            style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
          >
            查看 Releases
          </button>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};
