import React, { useEffect, useState } from 'react';
import { Folder, Check, TriangleAlert } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { notify } from '../../../stores/useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';
import { StudioApi } from '../../../ipc/bindings';

export interface CustomHostPathDialogProps {
  hostKey: string;
  hostTitle: string;
  initialPath: string;
  onSave: (path: string) => void | boolean | Promise<void | boolean>;
  onDismiss: () => void;
}

type PathStatus = 'empty' | 'checking' | 'valid' | 'not-found';

export const CustomHostPathDialog: React.FC<CustomHostPathDialogProps> = ({
  hostTitle,
  initialPath,
  onSave,
  onDismiss,
}) => {
  const { s } = useTranslation();
  const [pathInput, setPathInput] = useState(initialPath);
  const [isSaving, setIsSaving] = useState(false);
  const [pathStatus, setPathStatus] = useState<PathStatus>('empty');

  // 即时存在性校验：手输路径最容易出错，保存前给出明确反馈。
  useEffect(() => {
    const trimmed = pathInput.trim();
    if (!trimmed) {
      setPathStatus('empty');
      return undefined;
    }
    let cancelled = false;
    setPathStatus('checking');
    StudioApi.hostPathExists(trimmed)
      .then((exists) => {
        if (!cancelled) setPathStatus(exists ? 'valid' : 'not-found');
      })
      .catch(() => {
        if (!cancelled) setPathStatus('not-found');
      });
    return () => {
      cancelled = true;
    };
  }, [pathInput]);

  const handleSave = async () => {
    if (isSaving) return;
    setIsSaving(true);
    try {
      await runConfigSave(
        async () => onSave(pathInput.trim()),
        onDismiss,
        (error) => notify.error(`保存宿主路径失败: ${configSaveErrorMessage(error)}`),
      );
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={`配置 ${hostTitle} 路径`}
      subtitle={`配置 ${hostTitle} 的可执行文件或 App Bundle 绝对路径`}
      icon={<Folder size={18} className="text-[var(--md-sys-color-primary)]" />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <button
            type="button"
            onClick={() => setPathInput('')}
            className="text-xs font-medium cursor-pointer transition-colors"
            style={{ color: 'var(--md-sys-color-error)' }}
          >
            {s.settingsHostPathClear || '恢复默认检测路径'}
          </button>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onDismiss}
              className="px-4 py-1.5 rounded-xl border text-xs font-semibold cursor-pointer transition-colors"
              style={{
                borderColor: 'var(--md-sys-color-outline-variant)',
                color: 'var(--md-sys-color-on-surface)',
              }}
            >
              {s.commonCancel || '取消'}
            </button>
            <button
              type="button"
              onClick={handleSave}
              disabled={isSaving}
              className="px-4 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 cursor-pointer disabled:opacity-60"
              style={{
                backgroundColor: 'var(--md-sys-color-primary)',
                color: 'var(--md-sys-color-on-primary)',
              }}
            >
              <Check size={14} />
              <span>{s.commonSave || '保存配置'}</span>
            </button>
          </div>
        </div>
      }
    >
      <div className="space-y-3 pt-1">
        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            可执行文件 / 应用程序路径
          </label>
          <input
            type="text"
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void handleSave();
            }}
            placeholder={s.settingsHostPathPlaceholder || '/Applications/Antigravity.app'}
            className="w-full px-3 py-2 rounded-xl border text-xs font-mono font-medium outline-none"
            style={{
              borderColor:
                pathStatus === 'not-found'
                  ? 'var(--md-sys-color-error)'
                  : 'var(--md-sys-color-outline-variant)',
              backgroundColor: 'var(--md-sys-color-surface-variant)',
              color: 'var(--md-sys-color-on-surface)',
            }}
          />
          {pathStatus === 'valid' && (
            <p className="text-[11px]" style={{ color: 'var(--studio-status-success, #047857)' }}>
              路径存在，保存后立即生效
            </p>
          )}
          {pathStatus === 'not-found' && (
            <p className="flex items-center gap-1 text-[11px]" style={{ color: 'var(--md-sys-color-error)' }}>
              <TriangleAlert size={12} />
              路径不存在，请确认后重试（留空将恢复自动探测）
            </p>
          )}
          <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            当宿主未安装在系统默认目录（例如便携版或自选安装目录）时，在此指定可使 Studio 正常感知与调度。
          </p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
