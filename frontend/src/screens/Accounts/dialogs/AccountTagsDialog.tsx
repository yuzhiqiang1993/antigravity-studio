import React, { useState } from 'react';
import { Tag, Plus, X, NotebookPen } from 'lucide-react';
import type { AccountInfo } from '../../../types';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioTextField } from '../../../components/StudioTextField';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';

/**
 * 账号标签与备注管理弹窗
 *
 * 四个分区：已选标签区（可移除胶囊） → 快速添加新标签 → 从已有标签快速选择 → 个性化备注
 */
export interface AccountTagsDialogProps {
  account: AccountInfo;
  allAvailableTags: string[];
  onDismiss: () => void;
  onSave: (tags: string[], note: string | null) => void | Promise<void>;
}

export const AccountTagsDialog: React.FC<AccountTagsDialogProps> = ({
  account,
  allAvailableTags,
  onDismiss,
  onSave,
}) => {
  const { t } = useTranslation();
  const [currentTags, setCurrentTags] = useState<string[]>(account.tags || []);
  const [newTagInput, setNewTagInput] = useState('');
  const [customNote, setCustomNote] = useState(account.custom_note || '');
  const [isSaving, setIsSaving] = useState(false);

  const unselectedTags = allAvailableTags.filter((tag) => !currentTags.includes(tag));

  const addNewTag = () => {
    const trimmed = newTagInput.trim();
    if (trimmed !== '' && !currentTags.includes(trimmed)) {
      setCurrentTags([...currentTags, trimmed]);
    }
    setNewTagInput('');
  };

  const removeTag = (tag: string) => setCurrentTags(currentTags.filter((x) => x !== tag));

  return (
    <StudioDialogScaffold
      title={t('accountsManageTagsDialogTitle')}
      subtitle={account.profile?.email || ''}
      icon={<Tag size={18} />}
      onDismiss={onDismiss}
      maxWidth={520}
      actions={
        <>
          <button
            type="button"
            onClick={onDismiss}
            className="h-8 cursor-pointer rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          >
            {t('commonCancel')}
          </button>
          <button
            type="button"
            disabled={isSaving}
            onClick={async () => {
              if (isSaving) return;
              setIsSaving(true);
              try {
                await onSave(currentTags, customNote.trim() !== '' ? customNote.trim() : null);
              } catch (err: unknown) {
                notify.error(`${t('commonError')}: ${err instanceof Error ? err.message : t('commonUnknown')}`);
              } finally {
                setIsSaving(false);
              }
            }}
            className={`h-8 rounded-md px-3.5 text-[12px] font-semibold transition-all ${isSaving ? 'cursor-not-allowed opacity-50' : 'cursor-pointer active:scale-[0.98]'}`}
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            {t('commonSave')}
          </button>
        </>
      }
    >
      <div className="flex w-full flex-col gap-4">
        {/* 1. 已选标签区 */}
        {renderAssignedTags(t, currentTags, removeTag)}

        {/* 2. 快速输入添加新标签 */}
        {renderNewTagField(newTagInput, setNewTagInput, t, addNewTag)}

        {/* 3. 从已有标签快速选择 */}
        {unselectedTags.length > 0 && (
          renderAvailableTags(t, unselectedTags, currentTags, setCurrentTags)
        )}

        {/* 4. 账号个性化备注 */}
        <div className="flex flex-col gap-1.5">
          <span
            className="text-[12px] font-semibold"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            {t('accountsCustomNoteLabel')}
          </span>
          <StudioTextField
            value={customNote}
            onValueChange={setCustomNote}
            placeholder={t('accountsCustomNotePlaceholder')}
            leadingIcon={<NotebookPen size={16} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
          />
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

function renderAssignedTags(t: (key: I18nKey, params?: TranslationParams) => string, currentTags: string[], removeTag: (tag: string) => void) {
  return <div className="flex flex-col gap-1.5">
    <span
      className="text-[12px] font-semibold"
      style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
    >
      {t('accountsCurrentTagsLabel')}
    </span>

    {currentTags.length === 0 ? (
      <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
        {t('accountsTagUntagged')}
      </span>
    ) : (
      <div className="flex w-full flex-wrap gap-1.5">
        {currentTags.map((tag) => (
          <span
            key={tag}
            className="studio-badge-active inline-flex items-center gap-1 rounded border py-0.5 pl-2 pr-1 text-[12px] font-medium"
          >
            {tag}
            <button
              type="button"
              aria-label={`Remove ${tag}`}
              onClick={() => removeTag(tag)}
              className="flex h-4 w-4 cursor-pointer items-center justify-center rounded-full"
            >
              <X size={12} />
            </button>
          </span>
        ))}
      </div>
    )}
  </div>;
}

function renderNewTagField(newTagInput: string, setNewTagInput: React.Dispatch<React.SetStateAction<string>>, t: (key: I18nKey, params?: TranslationParams) => string, addNewTag: () => void) {
  return <div className="flex w-full items-center gap-2">
    <StudioTextField
      value={newTagInput}
      onValueChange={setNewTagInput}
      placeholder={t('accountsQuickAddTagPlaceholder')}
      leadingIcon={<Tag size={16} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
      onKeyDown={(e) => {
        if (e.key === 'Enter') addNewTag();
      }}
      className="flex-1" />
    <button
      type="button"
      disabled={newTagInput.trim() === ''}
      onClick={addNewTag}
      className={`flex h-9 shrink-0 items-center gap-1.5 rounded-md border px-3 text-[12px] font-medium transition-colors ${newTagInput.trim() !== '' ? 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10' : 'cursor-not-allowed opacity-50'}`}
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        color: 'var(--md-sys-color-on-surface, #0F172A)',
      }}
    >
      <Plus size={14} />
      {t('accountsTagAdd')}
    </button>
  </div>;
}

function renderAvailableTags(t: (key: I18nKey, params?: TranslationParams) => string, unselectedTags: string[], currentTags: string[], setCurrentTags: React.Dispatch<React.SetStateAction<string[]>>): React.ReactNode {
  return <div className="flex flex-col gap-1.5">
    <span
      className="text-[10px] font-semibold"
      style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
    >
      {t('accountsAvailableTagsLabel')}
    </span>
    <div className="flex w-full flex-wrap gap-1.5">
      {unselectedTags.map((tag) => (
        <button
          key={tag}
          type="button"
          onClick={() => {
            if (!currentTags.includes(tag)) setCurrentTags([...currentTags, tag]);
          }}
          className="inline-flex cursor-pointer items-center gap-1 rounded border px-2 py-1 text-[12px] transition-colors hover:brightness-[0.97]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 50%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant, #475569)',
          }}
        >
          <Plus size={12} />
          {tag}
        </button>
      ))}
    </div>
  </div>;
}
