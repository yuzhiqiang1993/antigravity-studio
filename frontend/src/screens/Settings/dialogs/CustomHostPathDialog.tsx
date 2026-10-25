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
  detectedPath?: string;
  onSave: (path: string) => void | boolean | Promise<void | boolean>;
  onDismiss: () => void;
}

type PathStatus = 'empty' | 'checking' | 'valid' | 'not-found';

export const CustomHostPathDialog: React.FC<CustomHostPathDialogProps> = ({
  hostKey,
  hostTitle,
  initialPath,
  detectedPath,
  onSave,
  onDismiss,
}) => {
  const { s } = useTranslation();
  const [pathInput, setPathInput] = useState(initialPath);
  const [isSaving, setIsSaving] = useState(false);
  const [pathStatus, setPathStatus] = useState<PathStatus>('empty');
  const [activeDetectedPath, setActiveDetectedPath] = useState(detectedPath || '');

  // 探测到的真实安装路径感知：优先使用传入的 detectedPath，缺少时主动从 hosts 状态拉取
  useEffect(() => {
    if (detectedPath) {
      setActiveDetectedPath(detectedPath);
      return;
    }
    let cancelled = false;
    StudioApi.getHosts()
      .then((hosts) => {
        if (cancelled) return;
        const target = hosts.find((h) => {
          const type = (h.type || '').toLowerCase();
          if (hostKey === 'app' && (type === 'app' || type === 'standalone_app')) return true;
          if (hostKey === 'extension' && (type === 'extension' || type === 'vscode')) return true;
          return type === hostKey;
        });
        if (target?.install_path) {
          setActiveDetectedPath(target.install_path);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [hostKey, detectedPath]);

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
        {/* 系统探测到的真实安装路径卡片 */}
        {activeDetectedPath ? (
          <div className="flex items-center justify-between gap-3 p-2.5 rounded-xl border border-emerald-500/25 bg-emerald-500/5 dark:bg-emerald-950/20 text-xs select-none">
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400 font-semibold text-[11px]">
                <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" />
                <span>系统已探测到本机安装位置</span>
              </div>
              <div
                className="font-mono text-[11px] text-slate-700 dark:text-slate-200 truncate mt-1 select-all cursor-text"
                title={activeDetectedPath}
              >
                {activeDetectedPath}
              </div>
            </div>
            {pathInput.trim() !== activeDetectedPath && (
              <button
                type="button"
                onClick={() => setPathInput(activeDetectedPath)}
                className="shrink-0 px-2.5 py-1 rounded-lg text-[11px] font-semibold bg-white dark:bg-slate-800 border border-slate-200 dark:border-slate-700 hover:border-emerald-500 text-emerald-600 dark:text-emerald-400 transition-colors cursor-pointer shadow-2xs"
                title="将已探测到的默认路径填入上方输入框"
              >
                填入此路径
              </button>
            )}
          </div>
        ) : (
          <div className="flex items-center gap-1.5 p-2 rounded-xl border border-slate-200/80 dark:border-slate-700/80 bg-slate-50/60 dark:bg-slate-800/40 text-[11px] text-slate-500 dark:text-slate-400 select-none">
            <span className="w-1.5 h-1.5 rounded-full bg-slate-400 shrink-0" />
            <span>未在系统默认目录检测到安装位置，可手动指定或保持留空由系统自动查找</span>
          </div>
        )}

        <div className="space-y-1.5">
          <label className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            自定义可执行文件 / 应用程序覆盖路径
          </label>
          <input
            type="text"
            value={pathInput}
            onChange={(e) => setPathInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void handleSave();
            }}
            placeholder={
              activeDetectedPath
                ? `留空使用默认探测: ${activeDetectedPath}`
                : (s.settingsHostPathPlaceholder || '留空则自动探测安装位置')
            }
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
          {!pathInput.trim() && activeDetectedPath && (
            <p className="text-[11px] text-emerald-600 dark:text-emerald-400 font-medium">
              当前留空：正在直接使用上述系统已探测到的默认路径
            </p>
          )}
          {pathStatus === 'valid' && (
            <p className="text-[11px]" style={{ color: 'var(--studio-status-success, #047857)' }}>
              路径存在，保存后将覆盖系统默认探测路径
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
