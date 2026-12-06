import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { NotebookPen, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  buildNoteDisplaySnippet,
  computeAnchoredPopoverPosition,
  splitNoteHighlightSegments,
} from '../lib/accountNoteUtils';

export interface AccountNoteFooterSlotProps {
  accountId: string;
  customNote?: string | null;
  searchQuery?: string;
  compact?: boolean;
  isDark: boolean;
  isEditing?: boolean;
  onEditNote?: ((anchorEl?: HTMLElement | null) => void) | null;
  onDeleteNote?: (() => void) | null;
}

const PREVIEW_OPEN_DELAY_MS = 220;
const PREVIEW_CLOSE_DELAY_MS = 180;

function NotePreviewPortal({
  note,
  anchorRect,
  isDark,
  onMouseEnter,
  onMouseLeave,
  onCopy,
  onEdit,
}: {
  note: string;
  anchorRect: DOMRect;
  isDark: boolean;
  onMouseEnter: () => void;
  onMouseLeave: () => void;
  onCopy: () => void;
  onEdit: () => void;
}) {
  const { t } = useTranslation();
  const popRef = useRef<HTMLDivElement | null>(null);
  const [pos, setPos] = useState<{ left: number; top: number }>({
    left: Math.max(12, anchorRect.left),
    top: Math.max(12, anchorRect.top - 120),
  });

  useLayoutEffect(() => {
    const el = popRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    setPos(
      computeAnchoredPopoverPosition(
        anchorRect,
        rect.width,
        rect.height,
        window.innerWidth,
        window.innerHeight,
        false,
      ),
    );
  }, [anchorRect, note]);

  const portalRoot =
    (typeof document !== 'undefined' &&
      (document.getElementById('studio-dialog-root') || document.body)) ||
    null;
  if (!portalRoot) return null;

  return createPortal(
    <div
      ref={popRef}
      role="tooltip"
      onMouseEnter={onMouseEnter}
      onMouseLeave={onMouseLeave}
      className="fixed z-[9200] w-[288px] max-w-[calc(100vw-24px)] rounded-xl border p-3 select-text"
      style={{
        left: pos.left,
        top: pos.top,
        backgroundColor: isDark
          ? 'var(--md-sys-color-surface-container-high, #1E293B)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 85%, transparent)',
        boxShadow: isDark
          ? '0 20px 44px -12px rgba(0, 0, 0, 0.65), 0 4px 12px -2px rgba(0, 0, 0, 0.45)'
          : '0 18px 40px -12px rgba(15, 23, 42, 0.2), 0 4px 12px -2px rgba(15, 23, 42, 0.08)',
      }}
    >
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <span
          className="text-[11px] font-medium"
          style={{ color: 'var(--studio-text-muted, #4B5B70)' }}
        >
          {t('accountsNoteFullLabel')}
        </span>
        <div className="flex items-center gap-0.5">
          <button
            type="button"
            onClick={onCopy}
            className="h-6 cursor-pointer rounded-md px-2 text-[11px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]"
            style={{ color: 'var(--studio-text-secondary, #334155)' }}
          >
            {t('accountsNoteCopyAction')}
          </button>
          <button
            type="button"
            onClick={onEdit}
            className="h-6 cursor-pointer rounded-md px-2 text-[11px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)]"
            style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
          >
            {t('accountsNoteEditShort')}
          </button>
        </div>
      </div>
      <p
        className="m-0 max-h-[136px] overflow-y-auto whitespace-pre-wrap break-words text-[12.5px] leading-[1.6]"
        style={{ color: 'var(--studio-text-primary, #0F172A)' }}
      >
        {note}
      </p>
    </div>,
    portalRoot,
  );
}

function HighlightedNoteText({ text, query }: { text: string; query: string }) {
  const segments = splitNoteHighlightSegments(text, query);
  return (
    <>
      {segments.map((seg, idx) =>
        seg.highlighted ? (
          <mark
            key={idx}
            className="rounded-[3px] px-[1px]"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 18%, transparent)',
              color: 'var(--md-sys-color-on-primary-container, #075985)',
            }}
          >
            {seg.text}
          </mark>
        ) : (
          <React.Fragment key={idx}>{seg.text}</React.Fragment>
        ),
      )}
    </>
  );
}

function EmptyNoteTrigger({
  accountId,
  compact,
  isEditing,
  label,
  onEditNote,
}: {
  accountId: string;
  compact: boolean;
  isEditing: boolean;
  label: string;
  onEditNote?: ((anchorEl?: HTMLElement | null) => void) | null;
}) {
  return (
    <StudioTooltip text={label} className="shrink-0">
      <button
        type="button"
        data-account-note-anchor={accountId}
        aria-label={label}
        onClick={(e) => {
          e.stopPropagation();
          onEditNote?.(e.currentTarget);
        }}
        className={`flex shrink-0 cursor-pointer items-center justify-center rounded-md transition-all duration-150 hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] hover:text-[var(--md-sys-color-primary,#0284C7)] active:scale-90 ${
          compact ? 'h-[22px] w-[22px]' : 'h-6 w-6'
        } ${
          isEditing
            ? 'opacity-100 text-[var(--md-sys-color-primary,#0284C7)]'
            : 'opacity-35 text-[var(--studio-text-muted,#4B5B70)] group-hover/card:opacity-90 group-focus-within/card:opacity-90 hover:!opacity-100'
        }`}
      >
        <NotebookPen size={compact ? 11.5 : 12.5} />
      </button>
    </StudioTooltip>
  );
}

function useNotePreviewHover(
  pillRef: React.RefObject<HTMLDivElement | null>,
  enabled: boolean,
) {
  const openTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const closeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [previewAnchorRect, setPreviewAnchorRect] = useState<DOMRect | null>(null);

  const clearTimers = useCallback(() => {
    if (openTimerRef.current !== null) {
      clearTimeout(openTimerRef.current);
      openTimerRef.current = null;
    }
    if (closeTimerRef.current !== null) {
      clearTimeout(closeTimerRef.current);
      closeTimerRef.current = null;
    }
  }, []);

  const hideNow = useCallback(() => {
    clearTimers();
    setPreviewAnchorRect(null);
  }, [clearTimers]);

  useEffect(() => {
    if (!enabled) hideNow();
  }, [enabled, hideNow]);

  useEffect(() => () => clearTimers(), [clearTimers]);

  const scheduleOpen = useCallback(() => {
    if (!enabled) return;
    clearTimers();
    openTimerRef.current = setTimeout(() => {
      openTimerRef.current = null;
      const rect = pillRef.current?.getBoundingClientRect();
      if (rect) setPreviewAnchorRect(rect);
    }, PREVIEW_OPEN_DELAY_MS);
  }, [clearTimers, enabled, pillRef]);

  const scheduleClose = useCallback(() => {
    clearTimers();
    closeTimerRef.current = setTimeout(() => {
      closeTimerRef.current = null;
      setPreviewAnchorRect(null);
    }, PREVIEW_CLOSE_DELAY_MS);
  }, [clearTimers]);

  return { previewAnchorRect, clearTimers, hideNow, scheduleOpen, scheduleClose };
}

function FilledNotePill({
  accountId,
  pillRef,
  snippetText,
  searchQuery,
  compact,
  isDark,
  pillActive,
  onMouseEnter,
  onMouseLeave,
  onEditClick,
  onDeleteClick,
}: {
  accountId: string;
  pillRef: React.RefObject<HTMLDivElement | null>;
  snippetText: string;
  searchQuery: string;
  compact: boolean;
  isDark: boolean;
  pillActive: boolean;
  onMouseEnter: () => void;
  onMouseLeave: () => void;
  onEditClick: (el: HTMLElement) => void;
  onDeleteClick?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      ref={pillRef}
      data-account-note-anchor={accountId}
      onMouseEnter={onMouseEnter}
      onMouseLeave={onMouseLeave}
      className={`group/note relative inline-flex min-w-0 max-w-full items-center gap-1 rounded-[7px] border transition-colors duration-150 ${
        compact ? 'h-[22px] px-1.5' : 'h-6 px-[7px]'
      }`}
      style={{
        backgroundColor: pillActive
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, var(--md-sys-color-surface-variant, #F1F5F9))'
          : isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-variant, #1E293B) 82%, transparent)'
            : 'var(--md-sys-color-surface-variant, #F1F5F9)',
        borderColor: pillActive
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 44%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
      }}
    >
      <button
        type="button"
        title={t('accountsNoteTooltipClickEdit')}
        onClick={(e) => {
          e.stopPropagation();
          onEditClick(pillRef.current ?? e.currentTarget);
        }}
        className="flex min-w-0 flex-1 cursor-pointer items-center gap-1 text-left"
      >
        <NotebookPen
          size={compact ? 11 : 12}
          className="shrink-0 transition-colors duration-150"
          style={{
            color: pillActive
              ? 'var(--md-sys-color-primary, #0284C7)'
              : 'var(--studio-text-muted, #4B5B70)',
          }}
        />
        <span
          className={`min-w-0 truncate leading-tight ${compact ? 'text-[10.5px]' : 'text-[11.5px]'}`}
          style={{ color: 'var(--studio-text-secondary, #334155)' }}
        >
          <HighlightedNoteText text={snippetText} query={searchQuery} />
        </span>
      </button>

      {onDeleteClick && (
        <button
          type="button"
          aria-label={t('accountsNoteDeleteAction')}
          title={t('accountsNoteDeleteAction')}
          onClick={(e) => {
            e.stopPropagation();
            onDeleteClick();
          }}
          className="pointer-events-none absolute right-[2px] top-1/2 flex h-[18px] w-[18px] -translate-y-1/2 cursor-pointer items-center justify-center rounded opacity-0 transition-all duration-150 group-hover/note:pointer-events-auto group-hover/note:opacity-100 group-focus-within/note:pointer-events-auto group-focus-within/note:opacity-100 hover:text-[var(--studio-status-error,#B91C1C)]"
          style={{
            backgroundColor: isDark
              ? 'var(--md-sys-color-surface-container-high, #1E293B)'
              : 'var(--md-sys-color-surface-variant, #F1F5F9)',
            color: 'var(--studio-text-secondary, #334155)',
          }}
        >
          <X size={11} />
        </button>
      )}
    </div>
  );
}

/**
 * 账号卡片底栏备注槽（常规与精简视图共享，零额外垂直高度）：
 * - 无备注：极轻静默小便签图标按钮（卡片悬停显露，不写占位字、不画虚线框）；
 * - 有备注：紧凑行内便签胶囊，悬停 220ms 向上速览全文，悬停右侧露轻 `×` 删除，点击原地编辑。
 */
export const AccountNoteFooterSlot: React.FC<AccountNoteFooterSlotProps> = ({
  accountId,
  customNote,
  searchQuery = '',
  compact = false,
  isDark,
  isEditing = false,
  onEditNote,
  onDeleteNote,
}) => {
  const { t } = useTranslation();
  const trimmedNote = customNote?.trim() ?? '';
  const hasNote = trimmedNote !== '';
  const pillRef = useRef<HTMLDivElement | null>(null);
  const { previewAnchorRect, clearTimers, hideNow, scheduleOpen, scheduleClose } =
    useNotePreviewHover(pillRef, hasNote && !isEditing);

  if (!onEditNote && !hasNote) return null;
  if (!hasNote) {
    return (
      <EmptyNoteTrigger
        accountId={accountId}
        compact={compact}
        isEditing={isEditing}
        label={t('accountsNoteAddAction')}
        onEditNote={onEditNote}
      />
    );
  }

  const snippet = buildNoteDisplaySnippet(trimmedNote, searchQuery);
  return (
    <>
      <FilledNotePill
        accountId={accountId}
        pillRef={pillRef}
        snippetText={snippet.text}
        searchQuery={searchQuery}
        compact={compact}
        isDark={isDark}
        pillActive={isEditing || snippet.matched}
        onMouseEnter={scheduleOpen}
        onMouseLeave={scheduleClose}
        onEditClick={(el) => {
          hideNow();
          onEditNote?.(el);
        }}
        onDeleteClick={
          onDeleteNote
            ? () => {
                hideNow();
                onDeleteNote();
              }
            : undefined
        }
      />

      {previewAnchorRect && (
        <NotePreviewPortal
          note={trimmedNote}
          anchorRect={previewAnchorRect}
          isDark={isDark}
          onMouseEnter={clearTimers}
          onMouseLeave={scheduleClose}
          onCopy={() => {
            void copyTextToClipboard(trimmedNote, t('accountsNoteCopiedNotice'));
            hideNow();
          }}
          onEdit={() => {
            const anchor = pillRef.current;
            hideNow();
            onEditNote?.(anchor);
          }}
        />
      )}
    </>
  );
};
