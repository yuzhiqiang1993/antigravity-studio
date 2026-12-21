import React, { useEffect, useMemo, useRef } from 'react';
import { Pin, FolderInput, Terminal, MonitorUp, Pencil, ExternalLink, Trash2, MoreHorizontal, Loader2 } from 'lucide-react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { TranslationContext } from '../../../i18n';
import type { SessionSummary } from '../../../domain/session/types';

interface SessionActionButtonsProps {
  session: SessionSummary;
  t: TranslationContext['t'];
  actionsOpen: boolean;
  onTogglePin: ((session: SessionSummary) => void) | undefined;
  firstActionRef: React.RefObject<HTMLButtonElement | null>;
  onMove: (session: SessionSummary) => void;
  onHandoff?: (session: SessionSummary) => void;
  onRename: (session: SessionSummary) => void;
  onReveal: (session: SessionSummary) => void;
  onDelete: (session: SessionSummary) => void;
}

function SessionAction({ label, firstActionRef, children, onClick }: {
  label: string;
  firstActionRef?: SessionActionButtonsProps['firstActionRef'];
  children: React.ReactNode;
  onClick: () => void;
}) {
  return (
    <StudioTooltip text={label}>
      <button
        ref={firstActionRef}
        type="button"
        aria-label={label}
        onClick={onClick}
        className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
      >
        {children}
      </button>
    </StudioTooltip>
  );
}

function SessionActionButtons({
  session,
  t,
  actionsOpen,
  onTogglePin,
  firstActionRef,
  onMove,
  onHandoff,
  onRename,
  onReveal,
  onDelete,
}: SessionActionButtonsProps) {
  const pinActionLabel = t(session.isPinned ? 'sessionsUnpin' : 'sessionsTogglePin');
  const moveLabel = t('sessionsMoveWorkspace');
  const toApp = session.handoffTarget === 'shared_app';
  const handoffLabel = t(toApp ? 'sessionsHandoffToApp' : 'sessionsHandoffToCLI');
  const renameLabel = t('sessionsRenameAiHint');
  const revealLabel = t('sessionsOpenWorkspace');
  const deleteLabel = t('sessionsDelete');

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

      <SessionAction label={moveLabel} firstActionRef={!onTogglePin ? firstActionRef : undefined} onClick={() => onMove(session)}>
        <FolderInput size={13} />
      </SessionAction>

      {onHandoff && (
        <StudioTooltip text={handoffLabel}>
          <button
            type="button"
            aria-label={handoffLabel}
            onClick={() => onHandoff(session)}
            className="flex h-5.5 w-5.5 items-center justify-center rounded text-[var(--studio-icon-muted)] transition-[scale,background-color,color] duration-150 hover:text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] active:scale-95 cursor-pointer"
          >
            {toApp ? <MonitorUp size={12.5} /> : <Terminal size={12.5} />}
          </button>
        </StudioTooltip>
      )}

      <SessionAction label={renameLabel} onClick={() => onRename(session)}>
        <Pencil size={12.5} />
      </SessionAction>

      <SessionAction label={revealLabel} onClick={() => onReveal(session)}>
        <ExternalLink size={12.5} />
      </SessionAction>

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
  updatedAt: number;
  t: TranslationContext['t'];
}

function SessionUpdatedTime({ updatedAt, t }: SessionUpdatedTimeProps) {
  const { timeText, absoluteTimeText } = useMemo(() => {
    if (!updatedAt) return { timeText: '--', absoluteTimeText: '' };

    const minutes = Math.floor(Math.max(0, Date.now() - updatedAt) / 60_000);
    const hours = Math.floor(minutes / 60);
    const days = Math.floor(hours / 24);
    const date = new Date(updatedAt);
    const pad = (n: number) => String(n).padStart(2, '0');
    const day = `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
    const time = `${day} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;

    let timeText = day;
    if (minutes < 1) timeText = t('sessionsJustNow');
    else if (minutes < 60) timeText = t('sessionsMinutesAgo', { count: minutes });
    else if (hours < 24) timeText = t('sessionsHoursAgo', { count: hours });
    else if (days < 30) timeText = t('sessionsDaysAgo', { count: days });

    return { timeText, absoluteTimeText: t('sessionsUpdatedAt', { time }) };
  }, [updatedAt, t]);

  return (
    <StudioTooltip text={absoluteTimeText} delay={380} className="inline-flex shrink-0">
      <span className="w-[64px] text-right font-mono text-[11.5px] tabular-nums text-[var(--studio-text-muted)] cursor-default whitespace-nowrap">
        {timeText}
      </span>
    </StudioTooltip>
  );
}

interface SessionCardActionsProps extends Omit<SessionActionButtonsProps, 'firstActionRef'> {
  isSelectionMode: boolean;
  isDeleting?: boolean;
  isAnyDeleting?: boolean;
  setActionsOpen: React.Dispatch<React.SetStateAction<boolean>>;
}

export function SessionCardActions({
  isSelectionMode,
  isDeleting = false,
  isAnyDeleting = false,
  setActionsOpen,
  ...actions
}: SessionCardActionsProps) {
  const { actionsOpen, session, t } = actions;
  const actionsWrapRef = useRef<HTMLDivElement | null>(null);
  const firstActionRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (isSelectionMode || isAnyDeleting) setActionsOpen(false);
  }, [isSelectionMode, isAnyDeleting, setActionsOpen]);

  useEffect(() => {
    if (!actionsOpen || isSelectionMode || isAnyDeleting) return;
    const focusFrame = requestAnimationFrame(() => firstActionRef.current?.focus());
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
      cancelAnimationFrame(focusFrame);
      document.removeEventListener('mousedown', onDocPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [actionsOpen, isSelectionMode, isAnyDeleting, setActionsOpen]);

  return (
    <div className="flex shrink-0 items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
      {isDeleting ? (
        <span className="inline-flex h-6 items-center gap-1 rounded-full border border-[color-mix(in_srgb,var(--md-sys-color-error)_35%,transparent)] bg-[var(--studio-badge-error-bg)] px-2 text-[11px] font-medium text-[var(--studio-text-error)]">
          <Loader2 size={11} className="shrink-0 animate-spin" />
          <span>{t('sessionsDeleting')}</span>
        </span>
      ) : !isSelectionMode && !isAnyDeleting && (
        <div ref={actionsWrapRef} className="flex items-center">
          <button
            type="button"
            aria-label={t('sessionsActions')}
            aria-expanded={actionsOpen}
            onClick={() => setActionsOpen(true)}
            className={`${
              actionsOpen
                ? 'hidden'
                : 'flex group-hover:hidden group-focus-within:hidden'
            } h-6 w-6 items-center justify-center rounded-md text-[var(--studio-icon-muted)]/75 hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] cursor-pointer transition-colors`}
          >
            <MoreHorizontal size={14} />
          </button>

          <SessionActionButtons {...actions} firstActionRef={firstActionRef} />
        </div>
      )}

      <SessionUpdatedTime updatedAt={session.updatedAtEpochMillis} t={t} />
    </div>
  );
}
