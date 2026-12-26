import React, { useMemo, useRef } from 'react';
import {
  Pin,
  Folder,
  Copy,
  Check,
  Code2,
  AppWindow,
  Laptop,
  Terminal,
  AlertTriangle,
  ChevronDown,
  GitBranch,
} from 'lucide-react';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { WorkspacePathActions } from '../../../components/shared/WorkspacePathActions';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import type { TranslationContext } from '../../../i18n';
import type { SessionSourceType, SessionSummary } from '../../../domain/session/types';
import { cleanDisplayTitle, sessionTitleOrFallback, workspaceFileName } from '../../../domain/session/filterAndSorter';
import { getSessionSources, resolveSourceDisplayName } from '../../../domain/session/types';
import { popElement } from '../../../components/motion/motionPrimitives';
import { formatSessionCopyText } from '../../../utils/sessionCopy';

function resolveSourceIcon(source: SessionSourceType) {
  switch (source) {
    case 'STANDALONE_APP':
      return AppWindow;
    case 'IDE':
      return Laptop;
    case 'VSCODE':
      return Code2;
    case 'CLI':
    case 'INTELLIJ_IDEA':
    case 'ANDROID_STUDIO':
    case 'JETBRAINS':
    case 'XCODE':
    case 'ZED':
      return Terminal;
    default:
      return null;
  }
}

interface SessionCopyButtonProps {
  session: SessionSummary;
  t: TranslationContext['t'];
}

function SessionCopyButton({ session, t }: SessionCopyButtonProps) {
  const { copiedKey, triggerCopy } = useCopyFeedback<'id'>();
  const copied = copiedKey === 'id';
  const copyBtnRef = useRef<HTMLButtonElement | null>(null);

  const handleCopyId = async (e: React.MouseEvent) => {
    e.stopPropagation();
    const text = formatSessionCopyText(session.id, session.directoryPath);
    if (await triggerCopy('id', text)) popElement(copyBtnRef.current, 1.08);
  };

  return (
    <StudioTooltip
      enabled={!copied}
      text={`${t('sessionsCopySessionId')}\n${session.id}`}
      className="inline-flex shrink-0"
    >
      <button
        ref={copyBtnRef}
        type="button"
        onClick={handleCopyId}
        aria-label={t('sessionsCopySessionId')}
        className={`inline-flex min-w-[74px] items-center gap-1 rounded py-[1px] font-mono text-[11px] transition-colors duration-150 cursor-pointer active:scale-95 ${
          copied
            ? 'justify-center px-1.5 studio-badge-success border font-semibold'
            : 'justify-start px-1 -ml-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]'
        }`}
      >
        <span>{copied ? t('sessionsIdCopied') : `#${session.id.slice(0, 8)}`}</span>
        {copied ? (
          <Check size={10.5} className="shrink-0 text-[var(--studio-text-success)]" />
        ) : (
          <Copy size={10} className="shrink-0 opacity-60 group-hover:opacity-90 transition-opacity" />
        )}
      </button>
    </StudioTooltip>
  );
}

interface SessionIdentityProps {
  session: SessionSummary;
  showWorkspaceBadge: boolean;
  t: TranslationContext['t'];
}

export function SessionIdentity({
  session,
  showWorkspaceBadge,
  t,
}: SessionIdentityProps) {
  const workspaceLabel =
    session.workspaceName ||
    workspaceFileName(session.workspacePath) ||
    t('sessionsGeneralWorkspace');

  const sources = getSessionSources(session);

  return (
    <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden whitespace-nowrap text-[11.5px] text-[var(--studio-text-secondary)]">
      {/* 宿主来源 */}
      {sources.map((source, idx) => {
        const Icon = resolveSourceIcon(source);
        const label = resolveSourceDisplayName(
          source,
          session.sourceType === source ? session.hostDetail : undefined
        );
        return (
          <React.Fragment key={source}>
            {idx > 0 && <span className="text-[var(--studio-text-muted)] opacity-60">·</span>}
            <span className="inline-flex items-center gap-1 shrink-0 font-medium text-[var(--studio-text-secondary)]">
              {Icon && <Icon size={11.5} className="shrink-0 text-[var(--studio-icon-muted)]" />}
              <span>{label}</span>
            </span>
          </React.Fragment>
        );
      })}

      {(session.sourceUnknown || sources.length === 0) && (
        <span className="inline-flex items-center gap-1 shrink-0 text-[var(--studio-text-muted)]">
          <span>{t('sessionsSourceUnknown')}</span>
        </span>
      )}

      {session.sourceDetectionIncomplete && (
        <>
          <span className="text-[var(--studio-text-muted)] opacity-60">·</span>
          <span className="inline-flex items-center gap-1 shrink-0 text-[var(--studio-text-warning)] font-medium">
            <AlertTriangle size={11} className="shrink-0" />
            <span>{t('sessionsSourceIncompleteBadge')}</span>
          </span>
        </>
      )}

      {/* 所属工程（平铺模式下展示，目录分组下自动消重） */}
      {showWorkspaceBadge && (
        <>
          <span className="text-[var(--studio-text-muted)] opacity-60 shrink-0">·</span>
          <span className="inline-flex items-center gap-0.5 min-w-0 max-w-[240px] @[960px]:max-w-[300px]">
            <span
              className="inline-flex items-center gap-1 min-w-0 text-[var(--studio-text-secondary)]"
              title={session.workspacePath || workspaceLabel}
            >
              <Folder size={11.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
              <span className="truncate">{workspaceLabel}</span>
            </span>
            {session.workspacePath && (
              <WorkspacePathActions
                workspacePath={session.workspacePath}
                iconSize={11}
                className="opacity-65 group-hover:opacity-100 focus-within:opacity-100 transition-opacity"
              />
            )}
          </span>
        </>
      )}

      {/* 会话短 ID 微按钮（定宽防抖，复制完成后立即收起黑底 Tooltip 避免遮挡标题） */}
      <span className="text-[var(--studio-text-muted)] opacity-60 shrink-0">·</span>
      <SessionCopyButton session={session} t={t} />
    </div>
  );
}

interface SessionTitleProps {
  session: SessionSummary;
  t: TranslationContext['t'];
  language: TranslationContext['language'];
  isActive: boolean;
  activeActionLabel: string | undefined;
  subagentsExpanded?: boolean;
  onToggleSubagents?: () => void;
  onRename?: (session: SessionSummary) => void;
}

export function SessionTitle({
  session,
  t,
  language,
  isActive,
  activeActionLabel,
  subagentsExpanded = false,
  onToggleSubagents,
  onRename,
}: SessionTitleProps) {
  const title = sessionTitleOrFallback(session, t);
  const displayTitle = useMemo(
    () => cleanDisplayTitle(title, session.id, language, session.workspacePath),
    [title, session.id, language, session.workspacePath]
  );

  const nativeTitle = onRename
    ? `${title}\n(${t('sessionsDoubleClickRenameHint')})`
    : title;

  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      {session.isPinned && (
        <StudioTooltip text={t('sessionsPinned')}>
          <Pin size={12.5} className="shrink-0 text-[var(--studio-text-accent)] fill-current" />
        </StudioTooltip>
      )}

      <span
        onDoubleClick={
          onRename
            ? (e) => {
                e.stopPropagation();
                onRename(session);
              }
            : undefined
        }
        className={`truncate text-[13.5px] leading-snug tracking-[-0.005em] ${
          isActive
            ? 'font-bold text-[var(--studio-text-accent)]'
            : 'font-semibold text-[var(--studio-text-primary)]'
        }`}
        title={nativeTitle}
      >
        {displayTitle}
      </span>

      {isActive && (
        <StatusBadge
          variant="active"
          label={activeActionLabel || t('sessionsRunning')}
          ping={true}
          size="sm"
          className="shrink-0"
        />
      )}

      {session.isAbnormal && (
        <StatusBadge
          variant="warning"
          label={t('sessionsCleanupAbnormal')}
          size="sm"
          className="shrink-0"
        />
      )}

      {(Math.max(session.subagentCount ?? 0, session.activeSubagentCount ?? 0) > 0) && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onToggleSubagents?.();
          }}
          className={`inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium transition-colors ${
            subagentsExpanded
              ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] text-[var(--studio-text-accent)]'
              : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_50%,transparent)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-primary)] hover:text-[var(--md-sys-color-on-surface)]'
          }`}
        >
          <GitBranch size={11} className="shrink-0" />
          <span className="tabular-nums">
            {t('sessionsSubagentBadge', { count: Math.max(session.subagentCount ?? 0, session.activeSubagentCount ?? 0) })}
          </span>
          {(session.activeSubagentCount ?? 0) > 0 && (
            <span className="inline-flex items-center gap-1 text-[var(--studio-status-success-fg)]">
              <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-current" />
              <span className="tabular-nums">{t('sessionsSubagentActiveSuffix', { count: session.activeSubagentCount ?? 0 })}</span>
            </span>
          )}
          <ChevronDown size={11} className={`shrink-0 transition-transform duration-150 ${subagentsExpanded ? 'rotate-180' : ''}`} />
        </button>
      )}
    </div>
  );
}
