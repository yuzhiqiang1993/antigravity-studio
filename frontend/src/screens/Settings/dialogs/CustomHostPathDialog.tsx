import React, { useState } from 'react';
import { Folder, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { notify } from '../../../stores/useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../../../utils/configSave';

export interface CustomHostPathDialogProps {
  hostKey: string;
  hostTitle: string;
  initialPath: string;
  onSave: (path: string) => void | boolean | Promise<void | boolean>;
  onDismiss: () => void;
}

export const CustomHostPathDialog: React.FC<CustomHostPathDialogProps> = ({
  hostTitle,
  initialPath,
  onSave,
  onDismiss,
}) => {
  const { s } = useTranslation();
  const [pathInput, setPathInput] = useState(initialPath);
  const [isSaving, setIsSaving] = useState(false);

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
      title="自定义宿主安装路径"
      subtitle={`配置 ${hostTitle} 的可执行文件或 App Bundle 绝对路径`}
      icon={<Folder size={18} className="text-sky-500" />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <button
            type="button"
            onClick={() => setPathInput('')}
            className="text-xs text-rose-500 hover:text-rose-600 font-medium cursor-pointer transition-colors"
          >
            恢复默认检测路径
          </button>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onDismiss}
              className="px-4 py-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 text-xs font-semibold text-[var(--studio-text-secondary,#334155)] cursor-pointer transition-colors"
            >
              {s.commonCancel || '取消'}
            </button>
            <button
              type="button"
              onClick={handleSave}
              disabled={isSaving}
              className="px-4 py-1.5 rounded-xl bg-sky-600 hover:bg-sky-700 text-white text-xs font-bold flex items-center gap-1.5 cursor-pointer shadow-xs transition-colors"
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
          <label className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)]">
            可执行文件 / 应用程序路径
          </label>
          <input
            type="text"
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            placeholder="/Applications/Antigravity.app 或 C:\Program Files\..."
            className="w-full px-3 py-2 rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-white dark:bg-slate-900 text-xs font-mono font-medium outline-none focus:border-sky-500 text-[var(--studio-text-primary,#0F172A)]"
          />
          <p className="text-[11px] text-[var(--studio-text-muted,#64748B)]">
            当宿主未安装在系统默认目录（例如便携版或自选安装目录）时，在此指定可使 Studio 正常感知与调度。
          </p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
