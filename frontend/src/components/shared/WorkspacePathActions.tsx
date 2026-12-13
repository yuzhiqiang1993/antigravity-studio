import React from 'react';
import { Check, Copy, FolderOpen } from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioTooltip } from '../ui/StudioTooltip';
import { useTranslation } from '../../i18n';

function detectDesktopOS(): 'mac' | 'windows' | 'linux' {
  if (typeof navigator === 'undefined') return 'linux';
  const hint = `${navigator.platform ?? ''} ${navigator.userAgent ?? ''}`;
  if (/\b(?:mac|darwin)\b/i.test(hint)) return 'mac';
  if (/\bwin(?:dows|32|64)?\b/i.test(hint)) return 'windows';
  return 'linux';
}

export interface WorkspacePathActionsProps {
  workspacePath?: string | null;
  iconSize?: number;
  className?: string;
}

/**
 * 项目路径通用操作组：一键复制绝对路径 + 按操作系统（访达 / 资源管理器 / 文件管理器）打开对应目录。
 */
export const WorkspacePathActions: React.FC<WorkspacePathActionsProps> = ({
  workspacePath,
  iconSize = 12,
  className = '',
}) => {
  const { s } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'path'>();
  const cleanPath = (workspacePath ?? '').trim();

  if (!cleanPath) return null;

  const os = detectDesktopOS();
  const revealLabel =
    os === 'mac'
      ? s.usageWbProjectRevealMac
      : os === 'windows'
        ? s.usageWbProjectRevealWindows
        : s.usageWbProjectRevealLinux;
  const isCopied = copiedKey === 'path';

  const handleReveal = async (e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await StudioApi.revealInFileManager(cleanPath);
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || s.usageWbProjectRevealFailed);
    }
  };

  return (
    <span className={`inline-flex items-center gap-0.5 shrink-0 ${className}`}>
      <StudioTooltip text={isCopied ? s.usageWbProjectPathCopied : s.usageWbProjectCopyPath}>
        <button
          type="button"
          aria-label={s.usageWbProjectCopyPath}
          onClick={(e) => {
            e.stopPropagation();
            void triggerCopy('path', cleanPath, s.usageWbProjectPathCopied);
          }}
          className="p-1 rounded-md text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-colors cursor-pointer"
        >
          {isCopied ? (
            <Check size={iconSize} className="text-[var(--studio-text-success)]" />
          ) : (
            <Copy size={iconSize} />
          )}
        </button>
      </StudioTooltip>

      <StudioTooltip text={revealLabel}>
        <button
          type="button"
          aria-label={revealLabel}
          onClick={(e) => void handleReveal(e)}
          className="p-1 rounded-md text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] transition-colors cursor-pointer"
        >
          <FolderOpen size={iconSize} />
        </button>
      </StudioTooltip>
    </span>
  );
};

export interface WorkspacePathBarProps {
  workspacePath?: string | null;
  fallbackText?: string;
  className?: string;
}

/**
 * 项目绝对路径展示栏：左侧单行展示路径，右侧紧跟复制与按系统打开目录按钮。
 */
export const WorkspacePathBar: React.FC<WorkspacePathBarProps> = ({
  workspacePath,
  fallbackText,
  className = '',
}) => {
  const cleanPath = (workspacePath ?? '').trim();

  if (!cleanPath) {
    if (!fallbackText) return null;
    return (
      <div className={`text-[11px] font-mono text-[var(--studio-text-secondary)] break-all leading-snug ${className}`}>
        {fallbackText}
      </div>
    );
  }

  return (
    <div className={`flex items-center gap-1.5 min-w-0 ${className}`}>
      <span
        className="text-[11px] font-mono text-[var(--studio-text-secondary)] truncate min-w-0"
        title={cleanPath}
      >
        {cleanPath}
      </span>
      <WorkspacePathActions workspacePath={cleanPath} />
    </div>
  );
};
