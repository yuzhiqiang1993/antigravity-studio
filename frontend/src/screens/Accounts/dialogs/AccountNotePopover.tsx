import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { dialogRoot } from '../../../components/lib/dialogRoot';
import { Trash2, X } from 'lucide-react';
import type { AccountInfo } from '../../../types';
import { maskEmail } from '../../../domain/quota/types';
import { useTranslation } from '../../../i18n';
import {
  ACCOUNT_NOTE_MAX_LENGTH,
  ACCOUNT_NOTE_INPUT_LIMIT,
  ACCOUNT_NOTE_WARN_LENGTH,
  computeAnchoredPopoverPosition,
  type PopoverRectLike,
} from '../lib/accountNoteUtils';

export interface AccountNoteEditorTarget {
  accountId: string;
  anchorRect: PopoverRectLike | null;
}

interface AccountNotePopoverProps {
  account: AccountInfo;
  anchorRect: PopoverRectLike | null;
  isPrivacyMode: boolean;
  isDark: boolean;
  onSave: (account: AccountInfo, note: string) => Promise<void>;
  onDelete: (account: AccountInfo) => Promise<void>;
  onDismiss: () => void;
}

function resolveAnchorRect(accountId: string, fallback: PopoverRectLike | null): PopoverRectLike {
  if (typeof document !== 'undefined') {
    const noteEl = document.querySelector<HTMLElement>(`[data-account-note-anchor="${accountId}"]`);
    if (noteEl) {
      const rect = noteEl.getBoundingClientRect();
      if (rect.width > 0 || rect.height > 0) return rect;
    }
    const cardEl = document.querySelector<HTMLElement>(`[data-account-card-id="${accountId}"]`);
    if (cardEl) {
      const rect = cardEl.getBoundingClientRect();
      if (rect.width > 0 || rect.height > 0) return rect;
    }
  }
  if (fallback) return fallback;
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  return { left: vw / 2 - 168, top: vh / 2 + 80, bottom: vh / 2 + 104, width: 336, height: 24 };
}

function useAnchoredPosition(
  popoverRef: React.RefObject<HTMLDivElement | null>,
  accountId: string,
  anchorRect: PopoverRectLike | null,
) {
  const [pos, setPos] = useState<{ left: number; top: number }>(() => {
    const rect = resolveAnchorRect(accountId, anchorRect);
    return computeAnchoredPopoverPosition(
      rect,
      336,
      204,
      typeof window !== 'undefined' ? window.innerWidth : 1280,
      typeof window !== 'undefined' ? window.innerHeight : 800,
      false,
    );
  });

  useLayoutEffect(() => {
    const update = () => {
      const el = popoverRef.current;
      const rect = resolveAnchorRect(accountId, anchorRect);
      const width = el?.offsetWidth || 336;
      const height = el?.offsetHeight || 204;
      setPos(computeAnchoredPopoverPosition(rect, width, height, window.innerWidth, window.innerHeight, false));
    };
    update();
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [accountId, anchorRect, popoverRef]);

  return pos;
}

function NotePopoverFooter({
  hasSavedNote,
  isSaving,
  draftLength,
  nearLimit,
  overLimit,
  canSave,
  onDelete,
  onDismiss,
  onSave,
}: {
  hasSavedNote: boolean;
  isSaving: boolean;
  draftLength: number;
  nearLimit: boolean;
  overLimit: boolean;
  canSave: boolean;
  onDelete: () => void;
  onDismiss: () => void;
  onSave: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="mt-2.5 flex items-center justify-between gap-2 border-t pt-2.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)' }}
    >
      <div className="flex items-center gap-2">
        {hasSavedNote && (
          <button
            type="button"
            disabled={isSaving}
            onClick={onDelete}
            className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-[7px] px-2 text-[12px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--studio-status-error)_12%,transparent)] disabled:opacity-45"
            style={{ color: 'var(--studio-status-error)' }}
          >
            <Trash2 size={13} />
            <span>{t('accountsNoteDeleteShort')}</span>
          </button>
        )}
        <span
          className={`font-mono text-[11px] tabular-nums ${nearLimit || overLimit ? 'font-bold' : ''}`}
          style={{
            color: overLimit
              ? 'var(--studio-status-error)'
              : nearLimit
                ? 'var(--studio-status-warning)'
                : 'var(--studio-text-muted)',
          }}
        >
          {draftLength} / {ACCOUNT_NOTE_MAX_LENGTH}
        </span>
      </div>

      <div className="ml-auto flex items-center gap-1.5">
        <button
          type="button"
          disabled={isSaving}
          onClick={onDismiss}
          className="h-7 cursor-pointer rounded-lg border px-2.5 text-[12px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)] disabled:opacity-45"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 85%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          {t('commonCancel')}
        </button>
        <button
          type="button"
          disabled={!canSave}
          title={t('accountsNoteShortcutHint')}
          onClick={onSave}
          className="inline-flex h-7 cursor-pointer items-center gap-1 rounded-lg px-3 text-[12px] font-semibold transition-all hover:brightness-105 active:scale-[0.97] disabled:cursor-not-allowed"
          style={
            canSave
              ? {
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }
              : {
                  backgroundColor: 'var(--md-sys-color-surface-container-highest)',
                  color: 'var(--studio-text-muted)',
                }
          }
        >
          {t('accountsNoteSaveAction')}
        </button>
      </div>
    </div>
  );
}

function useDismissOnOutsideOrEscape(
  popoverRef: React.RefObject<HTMLDivElement | null>,
  disabled: boolean,
  onDismiss: () => void,
) {
  useEffect(() => {
    const onPointerDown = (e: MouseEvent) => {
      if (disabled) return;
      const target = e.target as Node | null;
      if (target && popoverRef.current && !popoverRef.current.contains(target)) onDismiss();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !disabled) {
        e.preventDefault();
        onDismiss();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [disabled, onDismiss, popoverRef]);
}

function NotePopoverHeader({
  title,
  displayEmail,
  isSaving,
  closeLabel,
  onDismiss,
}: {
  title: string;
  displayEmail: string;
  isSaving: boolean;
  closeLabel: string;
  onDismiss: () => void;
}) {
  return (
    <div className="mb-2 flex items-center justify-between gap-2">
      <div className="flex min-w-0 flex-1 items-center gap-1.5 text-[12px]">
        <span className="shrink-0 font-bold" style={{ color: 'var(--studio-text-primary)' }}>
          {title}
        </span>
        <span style={{ color: 'var(--md-sys-color-outline)' }}>·</span>
        <span className="truncate" style={{ color: 'var(--studio-text-muted)' }}>
          {displayEmail}
        </span>
      </div>
      <button
        type="button"
        disabled={isSaving}
        aria-label={closeLabel}
        onClick={onDismiss}
        className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] disabled:opacity-45"
        style={{ color: 'var(--studio-text-muted)' }}
      >
        <X size={14} />
      </button>
    </div>
  );
}

function NoteQuickPhrases({
  phrases,
  disabled,
  onSelect,
}: {
  phrases: string[];
  disabled: boolean;
  onSelect: (phrase: string) => void;
}) {
  return (
    <div className="mt-2 flex flex-wrap gap-1.5">
      {phrases.map((phrase) => (
        <button
          key={phrase}
          type="button"
          disabled={disabled}
          onClick={() => onSelect(phrase)}
          className="h-[23px] cursor-pointer rounded-full border px-2 text-[11px] font-semibold transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--md-sys-color-primary)] disabled:opacity-45"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 76%, transparent)',
            color: 'var(--studio-text-secondary)',
          }}
        >
          {phrase}
        </button>
      ))}
    </div>
  );
}

function useAccountNoteDraft(params: {
  account: AccountInfo;
  textareaRef: React.RefObject<HTMLTextAreaElement | null>;
  onSave: (account: AccountInfo, note: string) => Promise<void>;
  onDelete: (account: AccountInfo) => Promise<void>;
  onDismiss: () => void;
}) {
  const { account, textareaRef, onSave, onDelete, onDismiss } = params;
  const initialNote = account.custom_note?.trim() ?? '';
  const hasSavedNote = initialNote !== '';
  const [draft, setDraft] = useState(account.custom_note ?? '');
  const [isSaving, setIsSaving] = useState(false);

  useEffect(() => {
    setDraft(account.custom_note ?? '');
  }, [account.id, account.custom_note]);

  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
  }, [account.id, textareaRef]);

  const trimmedDraft = draft.trim();
  const overLimit = draft.length > ACCOUNT_NOTE_MAX_LENGTH;
  const nearLimit = draft.length >= ACCOUNT_NOTE_WARN_LENGTH && !overLimit;
  const canSave = !isSaving && trimmedDraft !== initialNote && !overLimit;

  const appendPhrase = (phrase: string) => {
    setDraft((prev) => {
      const cur = prev.trim();
      if (!cur) return phrase;
      if (cur.includes(phrase)) return prev;
      return `${cur} · ${phrase}`;
    });
    textareaRef.current?.focus();
  };

  const runAction = async (fn: () => Promise<void>) => {
    setIsSaving(true);
    try {
      await fn();
      onDismiss();
    } catch {
      // 错误提示由调用方负责，此处保留输入便于重试
    } finally {
      setIsSaving(false);
    }
  };

  const handleSave = () => {
    if (!canSave) return;
    void runAction(() =>
      trimmedDraft === '' && hasSavedNote ? onDelete(account) : onSave(account, trimmedDraft),
    );
  };

  const handleDelete = () => {
    if (!hasSavedNote || isSaving) return;
    void runAction(() => onDelete(account));
  };

  return {
    hasSavedNote,
    draft,
    setDraft,
    isSaving,
    overLimit,
    nearLimit,
    canSave,
    appendPhrase,
    handleSave,
    handleDelete,
  };
}

/**
 * 账号备注轻量锚点编辑浮层（从底栏锚点向上展开，不遮黑全屏）。
 */
export const AccountNotePopover: React.FC<AccountNotePopoverProps> = ({
  account,
  anchorRect,
  isPrivacyMode,
  isDark,
  onSave,
  onDelete,
  onDismiss,
}) => {
  const { t } = useTranslation();
  const popoverRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const pos = useAnchoredPosition(popoverRef, account.id, anchorRect);
  const {
    hasSavedNote,
    draft,
    setDraft,
    isSaving,
    overLimit,
    nearLimit,
    canSave,
    appendPhrase,
    handleSave,
    handleDelete,
  } = useAccountNoteDraft({ account, textareaRef, onSave, onDelete, onDismiss });

  useDismissOnOutsideOrEscape(popoverRef, isSaving, onDismiss);

  const rawEmail = account.profile?.email || account.id;
  const displayEmail = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
  const title = t(hasSavedNote ? 'accountsNoteEditAction' : 'accountsNoteAddAction');
  const quickPhrases = [
    t('accountsNoteQuickPrimary'),
    t('accountsNoteQuickClaudeBackup'),
    t('accountsNoteQuickReimbursed'),
    t('accountsNoteQuickAppealed'),
  ];

  const portalRoot = dialogRoot();
  if (!portalRoot) return null;

  return createPortal(
    <div
      ref={popoverRef}
      role="dialog"
      aria-modal="false"
      aria-label={title}
      className="fixed z-[9300] w-[336px] max-w-[calc(100vw-24px)] rounded-[14px] border p-3 select-none"
      style={{
        left: pos.left,
        top: pos.top,
        backgroundColor: isDark
          ? 'var(--md-sys-color-surface-container-high)'
          : 'var(--md-sys-color-surface)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 92%, transparent)',
        boxShadow: isDark
          ? '0 22px 48px -12px rgba(0, 0, 0, 0.65), 0 4px 14px -2px rgba(0, 0, 0, 0.45)'
          : '0 18px 40px -12px rgba(15, 23, 42, 0.22), 0 4px 12px -2px rgba(15, 23, 42, 0.08)',
      }}
    >
      <NotePopoverHeader
        title={title}
        displayEmail={displayEmail}
        isSaving={isSaving}
        closeLabel={t('commonClose')}
        onDismiss={onDismiss}
      />

      <NoteInput
        textareaRef={textareaRef}
        draft={draft}
        isSaving={isSaving}
        setDraft={setDraft}
        handleSave={handleSave}
      />

      <NoteQuickPhrases phrases={quickPhrases} disabled={isSaving} onSelect={appendPhrase} />

      <NotePopoverFooter
        hasSavedNote={hasSavedNote}
        isSaving={isSaving}
        draftLength={draft.length}
        nearLimit={nearLimit}
        overLimit={overLimit}
        canSave={canSave}
        onDelete={handleDelete}
        onDismiss={onDismiss}
        onSave={handleSave}
      />
    </div>,
    portalRoot,
  );
};

function NoteInput({ textareaRef, draft, isSaving, setDraft, handleSave }:
  Pick<ReturnType<typeof useAccountNoteDraft>, 'draft' | 'isSaving' | 'setDraft' | 'handleSave'> &
  { textareaRef: React.RefObject<HTMLTextAreaElement | null> }
) {
  const { t } = useTranslation();
  return (
    <textarea
      ref={textareaRef}
      value={draft}
      disabled={isSaving}
      maxLength={ACCOUNT_NOTE_INPUT_LIMIT}
      onChange={(e) => setDraft(e.target.value)}
      onKeyDown={(e) => {
        if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
          e.preventDefault();
          handleSave();
        }
      }}
      placeholder={t('accountsNoteInputPlaceholder')}
      className="w-full min-h-[68px] max-h-[136px] resize-none rounded-[10px] border px-2.5 py-2 text-[13px] leading-[1.55] outline-none transition-colors select-text focus:border-[var(--md-sys-color-primary)]"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 88%, transparent)',
        color: 'var(--studio-text-primary)',
      }}
    />
  );
}
