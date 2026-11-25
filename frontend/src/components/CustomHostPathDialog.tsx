import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Folder, Check, TriangleAlert } from 'lucide-react';
import type { AppConfig, HostDetailedStatus } from '../types';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { useConfigStore } from '../stores/useConfigStore';
import { notify } from '../stores/useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../utils/configSave';
import { StudioApi } from '../ipc/bindings';
import { HOST_DISPLAY_NAME, normalizeHostKey, type HostKey } from '../domain/topology/types';
import { StudioTextField } from './StudioTextField';
import { StudioButton } from './StudioButton';

export interface UseCustomHostPathDialogOptions {
  config?: AppConfig | null;
  hostMap?: Record<string, HostDetailedStatus | undefined>;
  onSaved?: () => void;
}

export function useCustomHostPathDialog({
  config,
  hostMap,
  onSaved,
}: UseCustomHostPathDialogOptions = {}) {
  const { t } = useTranslation();
  const [dialogState, setDialogState] = useState<{
    key: HostKey;
    title: string;
    path: string;
    detectedPath?: string;
  } | null>(null);

  const latestRef = useRef({ config, hostMap });
  latestRef.current = { config, hostMap };

  const openHostPathDialog = useCallback((k: HostKey, title = HOST_DISPLAY_NAME[k]) => {
    const { config: curConfig, hostMap: curHostMap } = latestRef.current;
    const currentCustomPath =
      (curConfig?.custom_host_paths as Record<string, string | undefined> | undefined)?.[k] ||
      curHostMap?.[k]?.custom_path ||
      '';
    const detectedPath = curHostMap?.[k]?.install_path || '';
    setDialogState({
      key: k,
      title,
      path: currentCustomPath,
      detectedPath,
    });
  }, []);

  const hostPathDialog = dialogState && (
    <CustomHostPathDialog
      hostKey={dialogState.key}
      hostTitle={dialogState.title}
      initialPath={dialogState.path}
      detectedPath={dialogState.detectedPath}
      onSave={async (newPath) => {
        const baseConfig = latestRef.current.config ?? useConfigStore.getState().config;
        const currentPaths = { ...(baseConfig?.custom_host_paths || {}) };
        if (newPath) {
          currentPaths[dialogState.key] = newPath;
        } else {
          delete currentPaths[dialogState.key];
        }
        await useConfigStore.getState().patchAndSave(
          { custom_host_paths: currentPaths },
          baseConfig,
        );
        notify.success(t('overviewHostPathUpdated'));
        onSaved?.();
      }}
      onDismiss={() => setDialogState(null)}
    />
  );

  return { openHostPathDialog, hostPathDialog };
}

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

  const { activeDetectedPath } = useDetectedHostPath(hostKey, detectedPath);

  const { pathStatus } = useHostPathStatus(pathInput);

  const handleSave = async () => {
    if (isSaving) return;
    setIsSaving(true);
    try {
      await runConfigSave(
        async () => onSave(pathInput.trim()),
        onDismiss,
        (error) => notify.error(s.settingsHostPathSaveError.replace('$error', configSaveErrorMessage(error))),
      );
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={s.settingsHostPathDialogTitle.replace('$host', hostTitle)}
      subtitle={s.settingsHostPathDialogSubtitle.replace('$host', hostTitle)}
      icon={<Folder size={18} className="text-[var(--md-sys-color-primary)]" />}
      maxWidth={520}
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton size="sm" variant="text" className="mr-auto" onClick={() => setPathInput('')}>
            {s.settingsHostPathClear || '恢复默认检测路径'}
          </StudioButton>
          <StudioButton size="sm" variant="outlined" onClick={onDismiss}>{s.commonCancel || '取消'}</StudioButton>
          <StudioButton size="sm" variant="primary" icon={<Check size={14} />} loading={isSaving} onClick={handleSave}>
            {s.commonSave || '保存配置'}
          </StudioButton>
        </>
      }
    >
      <div className="space-y-3 pt-1">
        {/* 系统探测到的真实安装路径卡片 */}
        <DetectedHostPath activeDetectedPath={activeDetectedPath} pathInput={pathInput} setPathInput={setPathInput} />

        <div className="space-y-1.5">
          <label htmlFor="custom-host-path" className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            {s.settingsHostPathFieldLabel}
          </label>
          <StudioTextField id="custom-host-path" value={pathInput} onValueChange={setPathInput}
            onEnter={handleSave} isError={pathStatus === 'not-found'} inputClassName="font-mono"
            placeholder={
              activeDetectedPath
                ? s.settingsHostPathDetectedPlaceholder.replace('$path', activeDetectedPath)
                : s.settingsHostPathPlaceholder
            }

          />
          {!pathInput.trim() && activeDetectedPath && (
            <p className="text-[11px] font-medium" style={{ color: 'var(--studio-text-success, #064E3B)' }}>
              {s.settingsHostPathUsingDetected}
            </p>
          )}
          {pathStatus === 'valid' && (
            <p className="text-[11px] font-medium" style={{ color: 'var(--studio-text-success, #064E3B)' }}>
              {s.settingsHostPathValid}
            </p>
          )}
          {pathStatus === 'not-found' && (
            <p className="flex items-center gap-1 text-[11px]" style={{ color: 'var(--md-sys-color-error)' }}>
              <TriangleAlert size={12} />
              {s.settingsHostPathInvalid}
            </p>
          )}
          <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostPathHelperDesc}
          </p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

function useDetectedHostPath(hostKey: string, detectedPath?: string) {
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
        const targetKey = normalizeHostKey(hostKey) ?? hostKey.toLowerCase();
        const target = hosts.find((h) => (normalizeHostKey(h.type) ?? (h.type || '').toLowerCase()) === targetKey);
        if (target?.install_path) {
          setActiveDetectedPath(target.install_path);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [hostKey, detectedPath]);
  return { activeDetectedPath };
}


function useHostPathStatus(pathInput: string) {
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
  return { pathStatus };
}


function DetectedHostPath({activeDetectedPath, pathInput, setPathInput}: {
  activeDetectedPath: string;
  pathInput: string;
  setPathInput: React.Dispatch<React.SetStateAction<string>>;
}) {
  const { s } = useTranslation();
  return (
    <>
      {activeDetectedPath ? (
        <div
          className="flex items-center justify-between gap-3 p-2.5 rounded-xl border text-xs select-none"
          style={{
            backgroundColor: 'var(--studio-badge-success-bg)',
            borderColor: 'var(--studio-badge-success-border)',
          }}
        >
          <div className="min-w-0 flex-1">
            <div
              className="flex items-center gap-1.5 font-semibold text-[11px]"
              style={{ color: 'var(--studio-badge-success-fg)' }}
            >
              <span
                className="w-1.5 h-1.5 rounded-full shrink-0"
                style={{ backgroundColor: 'var(--studio-badge-success-dot)' }}
              />
              <span>{s.settingsHostPathDetectedLabel}</span>
            </div>
            <div
              className="font-mono text-[11px] text-[var(--studio-text-primary)] truncate mt-1 select-all cursor-text"
              title={activeDetectedPath}
            >
              {activeDetectedPath}
            </div>
          </div>
          {pathInput.trim() !== activeDetectedPath && (
            <button
              type="button"
              onClick={() => setPathInput(activeDetectedPath)}
              className="shrink-0 px-2.5 py-1 rounded-lg text-[11px] font-semibold border transition-colors cursor-pointer shadow-2xs hover:brightness-95"
              style={{
                backgroundColor: 'var(--md-sys-color-surface)',
                borderColor: 'var(--studio-badge-success-border)',
                color: 'var(--studio-badge-success-fg)',
              }}
              title={s.settingsHostPathFillTooltip}
            >
              {s.settingsHostPathFillBtn}
            </button>
          )}
        </div>
      ) : (
        <div
          className="flex items-center gap-1.5 p-2 rounded-xl border text-[11px] select-none"
          style={{
            backgroundColor: 'var(--studio-badge-neutral-bg)',
            borderColor: 'var(--studio-badge-neutral-border)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          <span
            className="w-1.5 h-1.5 rounded-full shrink-0"
            style={{ backgroundColor: 'var(--studio-badge-neutral-dot)' }}
          />
          <span>{s.settingsHostPathNotDetected}</span>
        </div>
      )}
    </>
  );
}
