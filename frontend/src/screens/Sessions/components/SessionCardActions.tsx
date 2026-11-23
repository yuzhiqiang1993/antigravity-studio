import React, { useEffect, useMemo, useRef } from 'react';
import { Pin, FolderInput, Pencil, ExternalLink, Trash2, MoreHorizontal } from 'lucide-react';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';
import type { SessionSummary } from '../types';

interface SessionActionButtonsProps {
  session: SessionSummary;
  isZh: boolean;
  actionsOpen: boolean;
  onTogglePin: ((session: SessionSummary) => void) | undefined;
  firstActionRef: React.RefObject<HTMLButtonElement | null>;
  onMove: (session: SessionSummary) => void;
  onRename: (session: SessionSummary) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
}

function SessionActionButtons({
  session,
  isZh,
  actionsOpen,
  onTogglePin,
  firstActionRef,
  onMove,
  onRename,
  onReveal,
  onDelete,
}: SessionActionButtonsProps) {
  const { t } = useTranslation();
  const pinActionLabel = session.isPinned
    ? isZh ? '取消置顶' : 'Unpin'
    : t('sessionsTogglePin' as never) || '置顶会话';
  const moveLabel = t('sessionsMoveWorkspace' as never) || '迁移工作区';
  const renameLabel = t('sessionsRenameAiHint' as never) || '重命名 / AI 提炼标题';
  const revealLabel = t('sessionsOpenWorkspace' as never) || '打开所属项目目录';
  const deleteLabel = t('sessionsDelete' as never) || '删除会话';

  return (
    <div
      className={`${
        actionsOpen
          ? 'flex'
          : 'hidden group-hover:flex group-focus-within:flex'
      } h-6 items-center gap-0.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[var(--md-sys-color-surface-container-high)] px-1 shadow-2xs`}
    >
      {onTogglePin && (
        <StudioTooltip text={pinActionLabel}>
          <button
            ref={firstActionRef}
            type="button"
            aria-label={pinActionLabel}
            onClick={() => onTogglePin(session)}
            className={`flex h-5.5 w-5.5 items-center justify-center rounded transition-[scale,background-color,color] duration-150 active:scale-95 cursor-pointer ${
              session.isPinned
                ? 'text-[var(--studio-text-accent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,transparent)]'
                : 'text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]'
            }`}
          >
            <Pin size={12.5} className={session.isPinned ? 'fill-current' : undefined} />
          </button>
        </StudioTooltip>
      )}

      <StudioTooltip text={moveLabel}>
        <button
          ref={!onTogglePin ? firstActionRef : undefined}
          type="button"
          aria-label={moveLabel}
          onClick={() => onMove(session)}
          className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
        >
          <FolderInput size={13} />
        </button>
      </StudioTooltip>

      <StudioTooltip text={renameLabel}>
        <button
          type="button"
          aria-label={renameLabel}
          onClick={() => onRename(session)}
          className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
        >
          <Pencil size={12.5} />
        </button>
      </StudioTooltip>

      <StudioTooltip text={revealLabel}>
        <button
          type="button"
          aria-label={revealLabel}
          onClick={() => onReveal(session)}
          className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
        >
          <ExternalLink size={12.5} />
        </button>
      </StudioTooltip>

      <span
        aria-hidden="true"
        className="mx-0.5 h-3 w-px bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)]"
      />

      <StudioTooltip text={deleteLabel}>
        <button
          type="button"
          aria-label={deleteLabel}
          onClick={() => onDelete(session)}
          className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-error)] hover:bg-[var(--studio-badge-error-bg)] active:scale-95 cursor-pointer"
        >
          <Trash2 size={12.5} />
        </button>
      </StudioTooltip>
    </div>
  );
}

interface SessionUpdatedTimeProps {
  session: SessionSummary;
  isZh: boolean;
}

function SessionUpdatedTime({ session, isZh }: SessionUpdatedTimeProps) {
  const { t } = useTranslation();
  const { timeText, absoluteTimeText } = useMemo(() => {
    if (!session.updatedAtEpochMillis) {
      return { timeText: '--', absoluteTimeText: '' };
    }
    const now = Date.now();
    const diffMs = Math.max(0, now - session.updatedAtEpochMillis);
    const diffMin = Math.floor(diffMs / 60000);
    let rel: string;
    if (diffMin < 1) rel = t('sessionsJustNow' as never) || '刚刚';
    else if (diffMin < 60) rel = t('sessionsMinutesAgo' as never, { count: diffMin }) || `${diffMin} 分钟前`;
    else {
      const diffHour = Math.floor(diffMin / 60);
      if (diffHour < 24) rel = t('sessionsHoursAgo' as never, { count: diffHour }) || `${diffHour} 小时前`;
      else {
        const diffDay = Math.floor(diffHour / 24);
        if (diffDay < 30) rel = t('sessionsDaysAgo' as never, { count: diffDay }) || `${diffDay} 天前`;
        else {
          const d = new Date(session.updatedAtEpochMillis);
          rel = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
        }
      }
    }
    const d = new Date(session.updatedAtEpochMillis);
    const pad = (n: number) => String(n).padStart(2, '0');
    const abs = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    return {
      timeText: rel,
      absoluteTimeText: `${isZh ? '最近更新' : 'Last updated'}: ${abs}`,
    };
  }, [session.updatedAtEpochMillis, t, isZh]);

  return (
    <StudioTooltip text={absoluteTimeText} delay={380} className="inline-flex shrink-0">
      <span className="w-[64px] text-right font-mono text-[11.5px] tabular-nums text-[var(--studio-text-muted)] cursor-default whitespace-nowrap">
        {timeText}
      </span>
    </StudioTooltip>
  );
}

interface SessionCardActionsProps {
  isSelectionMode: boolean;
  setActionsOpen: React.Dispatch<React.SetStateAction<boolean>>;
  actionsOpen: boolean;
  isZh: boolean;
  session: SessionSummary;
  onTogglePin: ((session: SessionSummary) => void) | undefined;
  onMove: (session: SessionSummary) => void;
  onRename: (session: SessionSummary) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
}

export function SessionCardActions({
  isSelectionMode,
  setActionsOpen,
  actionsOpen,
  isZh,
  session,
  onTogglePin,
  onMove,
  onRename,
  onReveal,
  onDelete,
}: SessionCardActionsProps) {
  const actionsWrapRef = useRef<HTMLDivElement | null>(null);
  const firstActionRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (isSelectionMode) setActionsOpen(false);
  }, [isSelectionMode]);

  useEffect(() => {
    if (!actionsOpen) return;
    const onDocPointerDown = (e: MouseEvent) => {
      if (actionsWrapRef.current && !actionsWrapRef.current.contains(e.target as Node)) {
        setActionsOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActionsOpen(false);
    };
    document.addEventListener('mousedown', onDocPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [actionsOpen]);

  return (
    <div className="flex shrink-0 items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
      {!isSelectionMode && (
        <div ref={actionsWrapRef} className="flex items-center">
          <button
            type="button"
            aria-label={isZh ? '更多会话操作' : 'Session actions'}
            aria-expanded={actionsOpen}
            onClick={() => {
              setActionsOpen(true);
              requestAnimationFrame(() => firstActionRef.current?.focus());
            }}
            className={`${
              actionsOpen
                ? 'hidden'
                : 'flex group-hover:hidden group-focus-within:hidden'
            } h-6 w-6 items-center justify-center rounded-md text-[var(--studio-icon-muted)]/75 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] cursor-pointer transition-colors`}
          >
            <MoreHorizontal size={14} />
          </button>

          <SessionActionButtons
            session={session}
            isZh={isZh}
            actionsOpen={actionsOpen}
            onTogglePin={onTogglePin}
            firstActionRef={firstActionRef}
            onMove={onMove}
            onRename={onRename}
            onReveal={onReveal}
            onDelete={onDelete}
          />
        </div>
      )}

      <SessionUpdatedTime session={session} isZh={isZh} />
    </div>
  );
}
