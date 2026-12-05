import React, { useState } from 'react';
import { Tag, Plus, Pencil, Trash2, X } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';

export interface ManageAccountTagsDialogProps {
  open: boolean;
  onClose: () => void;
  tags: string[];
  tagCounts: Record<string, number>;
  onCreateTag: (tag: string) => Promise<void>;
  onRenameTag: (oldTag: string, newTag: string) => Promise<void>;
  onDeleteTag: (tag: string) => Promise<void>;
  isDark: boolean;
}

export const ManageAccountTagsDialog: React.FC<ManageAccountTagsDialogProps> = ({
  open,
  onClose,
  tags,
  tagCounts,
  onCreateTag,
  onRenameTag,
  onDeleteTag,
}) => {
  const { t } = useTranslation();

  const [isCreating, setIsCreating] = useState(false);
  const [newTagName, setNewTagName] = useState('');
  const [editingTag, setEditingTag] = useState<string | null>(null);
  const [editingNewName, setEditingNewName] = useState('');
  const [deletingTag, setDeletingTag] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!open) return null;

  const { handleCreateSubmit, handleRenameSubmit, handleDeleteConfirm } = createTagMutations(newTagName, tags, t, setBusy, onCreateTag, setNewTagName, setIsCreating, editingTag, editingNewName, setEditingTag, onRenameTag, deletingTag, onDeleteTag, setDeletingTag);

  return (
    <StudioDialogScaffold
      title={t('accountsTagManage')}
      subtitle={t('accountsTagManageDesc')}
      icon={<Tag size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
      maxWidth={460}
      onDismiss={onClose}
      actions={
        <div className="flex items-center justify-between w-full">
          {!isCreating && (
            <StudioButton
              type="button"
              disabled={busy}
              variant="tonal"
              size="sm"
              icon={<Plus size={14} />}
              onClick={() => {
                setIsCreating(true);
                setNewTagName('');
              }}
            >
              <span>{t('accountsTagAdd')}</span>
            </StudioButton>
          )}
          <div className="flex items-center gap-2 ml-auto">
            <StudioButton
              type="button"
              variant="outlined"
              size="sm"
              onClick={onClose}
            >
              {t('commonClose')}
            </StudioButton>
          </div>
        </div>
      }
    >
      <div className="space-y-3.5 py-1">
        {/* 新建标签录入条 */}
        {isCreating && (
          renderCreateTag(t, newTagName, setNewTagName, handleCreateSubmit, setIsCreating, busy)
        )}

        {/* 标签列表 */}
        <div className="max-h-[320px] overflow-y-auto space-y-1.5 pr-1">
          {tags.length === 0 ? (
            <div className="py-8 text-center text-xs text-[var(--studio-text-muted)]">
              {t('accountsTagEmptyList')}
            </div>
          ) : (
            tags.map((tag) => {
              const count = tagCounts[tag] || 0;
              const isEditingThis = editingTag === tag;
              const isDeletingThis = deletingTag === tag;

              if (isEditingThis) {
                return (
                  renderEditingTag(tag, editingNewName, setEditingNewName, handleRenameSubmit, setEditingTag, busy, t)
                );
              }

              if (isDeletingThis) {
                return (
                  renderTagDeleteConfirmation(tag, count, busy, handleDeleteConfirm, t, setDeletingTag)
                );
              }

              return (
                renderTagRow(tag, count, t, setEditingTag, setEditingNewName, setDeletingTag)
              );
            })
          )}
        </div>
      </div>
    </StudioDialogScaffold>
  );
};


function createTagMutations(newTagName: string, tags: string[], t: (key: I18nKey, params?: TranslationParams) => string, setBusy: React.Dispatch<React.SetStateAction<boolean>>, onCreateTag: (tag: string) => Promise<void>, setNewTagName: React.Dispatch<React.SetStateAction<string>>, setIsCreating: React.Dispatch<React.SetStateAction<boolean>>, editingTag: string | null, editingNewName: string, setEditingTag: React.Dispatch<React.SetStateAction<string | null>>, onRenameTag: (oldTag: string, newTag: string) => Promise<void>, deletingTag: string | null, onDeleteTag: (tag: string) => Promise<void>, setDeletingTag: React.Dispatch<React.SetStateAction<string | null>>) {
  const handleCreateSubmit = async () => {
    const trimmed = newTagName.trim();
    if (!trimmed) return;
    if (tags.includes(trimmed)) {
      notify.warning(t('accountsTagExists'));
      return;
    }
    setBusy(true);
    try {
      await onCreateTag(trimmed);
      setNewTagName('');
      setIsCreating(false);
      notify.success(t('accountsTagAddSuccess'));
    } catch (err: unknown) {
      notify.error(t('accountsTagCreateFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setBusy(false);
    }
  };

  const handleRenameSubmit = async () => {
    if (!editingTag) return;
    const trimmed = editingNewName.trim();
    if (!trimmed || trimmed === editingTag) {
      setEditingTag(null);
      return;
    }
    setBusy(true);
    try {
      await onRenameTag(editingTag, trimmed);
      setEditingTag(null);
      notify.success(t('accountsTagRenameSuccess'));
    } catch (err: unknown) {
      notify.error(t('accountsTagRenameFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteConfirm = async () => {
    if (!deletingTag) return;
    setBusy(true);
    try {
      await onDeleteTag(deletingTag);
      setDeletingTag(null);
      notify.success(t('accountsTagDeleteSuccess'));
    } catch (err: unknown) {
      notify.error(t('accountsTagDeleteFailed', { error: readErrorMessage(err) || t('commonError') }));
    } finally {
      setBusy(false);
    }
  };
  return { handleCreateSubmit, handleRenameSubmit, handleDeleteConfirm };
}

function renderCreateTag(t: (key: I18nKey, params?: TranslationParams) => string, newTagName: string, setNewTagName: React.Dispatch<React.SetStateAction<string>>, handleCreateSubmit: () => Promise<void>, setIsCreating: React.Dispatch<React.SetStateAction<boolean>>, busy: boolean): React.ReactNode {
  return <div
    className="flex items-center gap-2 p-2.5 rounded-xl border animate-fadeIn"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 60%, transparent)',
      borderColor: 'var(--md-sys-color-primary, #0284C7)',
    }}
  >
    <input
      type="text"
      autoFocus
      placeholder={t('accountsTagPlaceholder')}
      value={newTagName}
      onChange={(e) => setNewTagName(e.target.value)}
      onKeyDown={(e) => {
        if (e.key === 'Enter') handleCreateSubmit();
        if (e.key === 'Escape') setIsCreating(false);
      }}
      className="flex-1 px-2.5 py-1.5 text-xs bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-[var(--studio-text-primary)] focus:outline-none focus:border-[var(--md-sys-color-primary)]" />
    <StudioButton
      type="button"
      size="sm"
      disabled={!newTagName.trim() || busy}
      onClick={handleCreateSubmit}
    >
      {t('commonConfirm')}
    </StudioButton>
    <button
      type="button"
      onClick={() => setIsCreating(false)}
      className="p-1.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] rounded-lg cursor-pointer"
    >
      <X size={15} />
    </button>
  </div>;
}

function renderEditingTag(tag: string, editingNewName: string, setEditingNewName: React.Dispatch<React.SetStateAction<string>>, handleRenameSubmit: () => Promise<void>, setEditingTag: React.Dispatch<React.SetStateAction<string | null>>, busy: boolean, t: (key: I18nKey, params?: TranslationParams) => string): React.JSX.Element {
  return <div
    key={tag}
    className="flex items-center gap-2 p-2 rounded-xl border border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]"
  >
    <input
      type="text"
      autoFocus
      value={editingNewName}
      onChange={(e) => setEditingNewName(e.target.value)}
      onKeyDown={(e) => {
        if (e.key === 'Enter') handleRenameSubmit();
        if (e.key === 'Escape') setEditingTag(null);
      }}
      className="flex-1 px-2.5 py-1 text-xs bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-[var(--studio-text-primary)] focus:outline-none" />
    <StudioButton
      type="button"
      size="sm"
      disabled={!editingNewName.trim() || busy}
      onClick={handleRenameSubmit}
    >
      {t('commonConfirm')}
    </StudioButton>
    <button
      type="button"
      onClick={() => setEditingTag(null)}
      className="p-1 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] rounded-lg cursor-pointer"
    >
      <X size={14} />
    </button>
  </div>;
}

function renderTagDeleteConfirmation(tag: string, count: number, busy: boolean, handleDeleteConfirm: () => Promise<void>, t: (key: I18nKey, params?: TranslationParams) => string, setDeletingTag: React.Dispatch<React.SetStateAction<string | null>>): React.JSX.Element {
  return <div
    key={tag}
    className="flex items-center justify-between p-2 rounded-xl border border-[var(--studio-status-error)] bg-[color-mix(in_srgb,var(--studio-status-error)_8%,transparent)]"
  >
    <span className="text-xs text-[var(--studio-status-error)] font-medium">
      {t('accountsTagDeleteConfirm', { tag, count })}
    </span>
    <div className="flex items-center gap-1.5">
      <StudioButton
        type="button"
        variant="destructive"
        size="sm"
        disabled={busy}
        onClick={handleDeleteConfirm}
      >
        {t('commonDelete')}
      </StudioButton>
      <StudioButton
        type="button"
        variant="outlined"
        size="sm"
        onClick={() => setDeletingTag(null)}
      >
        {t('commonCancel')}
      </StudioButton>
    </div>
  </div>;
}

function renderTagRow(tag: string, count: number, t: (key: I18nKey, params?: TranslationParams) => string, setEditingTag: React.Dispatch<React.SetStateAction<string | null>>, setEditingNewName: React.Dispatch<React.SetStateAction<string>>, setDeletingTag: React.Dispatch<React.SetStateAction<string | null>>): React.JSX.Element {
  return <div
    key={tag}
    className="flex items-center justify-between px-3 py-2 rounded-xl border border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_60%,transparent)] hover:bg-[var(--md-sys-color-surface-container)] transition-colors"
  >
    <div className="flex items-center gap-2 min-w-0 flex-1">
      <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-active-dot,var(--studio-text-accent))] shrink-0" />
      <span className="text-xs font-medium text-[var(--studio-text-primary)] truncate">
        {tag}
      </span>
      <span className="text-[11px] px-1.5 py-0.5 rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] font-mono">
        {count}
      </span>
    </div>

    <div className="flex items-center gap-1 shrink-0">
      <button
        type="button"
        title={t('accountsTagRename')}
        onClick={() => {
          setEditingTag(tag);
          setEditingNewName(tag);
        }}
        className="p-1 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-accent)] rounded-lg transition-colors cursor-pointer"
      >
        <Pencil size={13} />
      </button>
      <button
        type="button"
        title={t('accountsTagDelete')}
        onClick={() => setDeletingTag(tag)}
        className="p-1 text-[var(--studio-text-muted)] hover:text-[var(--studio-status-error)] rounded-lg transition-colors cursor-pointer"
      >
        <Trash2 size={13} />
      </button>
    </div>
  </div>;
}
