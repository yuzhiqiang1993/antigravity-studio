import React, { useState } from 'react';
import { X } from 'lucide-react';
import { SearchIcon, LocalOfferIcon, ChevronDownIcon } from '../../../components/icons/StudioIcons';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';

import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from '../../../components/ui/StudioMenu';

/**
 * 标签筛选菜单内容
 */
export interface AccountTagFilterMenuProps {
  selectedTag: string | null;
  onSelectTag: (tag: string | null) => void;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  totalCount: number;
  onManageTags?: () => void;
}

export const AccountTagFilterMenuContent: React.FC<AccountTagFilterMenuProps> = ({
  selectedTag,
  onSelectTag,
  allAvailableTags,
  tagCounts,
  totalCount,
  onManageTags,
}) => {
  const { t } = useTranslation();
  return (
    <>
      <StudioDropdownMenuItem
        text={t('accountsTagAll')}
        trailingText={String(totalCount)}
        isSelected={selectedTag == null}
        showCheckSlot
        onClick={() => onSelectTag(null)}
      />
      {allAvailableTags.map((tag) => (
        <StudioDropdownMenuItem
          key={tag}
          text={tag}
          trailingText={String(tagCounts[tag] ?? 0)}
          isSelected={selectedTag === tag}
          showCheckSlot
          onClick={() => onSelectTag(selectedTag === tag ? null : tag)}
        />
      ))}
      {onManageTags && (
        <>
          <StudioMenuDivider />
          <StudioDropdownMenuItem text={t('accountsTagManage')} onClick={onManageTags} />
        </>
      )}
    </>
  );
};

/**
 * 账号搜索 + 标签筛选复合输入框
 *
 * - 左侧搜索图标 + 输入框；
 * - 已选标签时在输入框内部左侧展示可移除标签胶囊；
 * - 右侧竖分隔线 + 「标签 ▾」下拉触发器；
 * - 下拉内容为 AccountTagFilterMenuContent。
 */
export interface AccountTagSearchFieldProps {
  searchQuery: string;
  onSearchQueryChange: (query: string) => void;
  selectedTag: string | null;
  onSelectTag: (tag: string | null) => void;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  totalCount: number;
  onManageTags?: () => void;
  width?: number | string;
  height?: number;
  showTagFilter?: boolean;
  showClearButton?: boolean;
  disabled?: boolean;
  placeholder?: string;
  className?: string;
}

export const AccountTagSearchField: React.FC<AccountTagSearchFieldProps> = ({
  searchQuery,
  onSearchQueryChange,
  selectedTag,
  onSelectTag,
  allAvailableTags,
  tagCounts,
  totalCount,
  onManageTags,
  width = 340,
  height = 40,
  showTagFilter = true,
  showClearButton = false,
  disabled = false,
  placeholder,
  className = '',
}) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div
      className={`relative flex items-center gap-2 rounded-md border pl-3 pr-1 transition-colors ${disabled ? 'opacity-60' : ''
        } ${className}`}
      style={{
        width,
        height,
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
      }}
    >
      <SearchIcon size={16} className="shrink-0" style={{ color: 'var(--studio-icon-base, #334155)' }} />

      {selectedTag != null && (
        renderSelectedTag(selectedTag, disabled, t, onSelectTag)
      )}

      <input
        type="text"
        value={searchQuery}
        disabled={disabled}
        onChange={(e) => onSearchQueryChange(e.target.value)}
        placeholder={placeholder ?? t('accountsSearchPlaceholder')}
        className="min-w-0 flex-1 bg-transparent text-[12px] outline-none placeholder:text-[var(--studio-text-muted,#4B5B70)] disabled:cursor-not-allowed"
        style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
      />

      {showClearButton && searchQuery && !disabled && (
        <button
          type="button"
          aria-label={t('commonClear')}
          onClick={() => onSearchQueryChange('')}
          className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
        >
          <X size={12} />
        </button>
      )}

      {showTagFilter && (
        <>
          <div
            className="h-5 w-px shrink-0"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 70%, transparent)',
            }}
          />

          <button
            type="button"
            disabled={disabled}
            onClick={() => setMenuOpen(true)}
            className="flex h-8 shrink-0 cursor-pointer items-center gap-1 rounded px-1.5 text-[12px] font-medium transition-colors hover:bg-black/5 disabled:cursor-not-allowed dark:hover:bg-white/10"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          >
            <LocalOfferIcon size={15} style={{ color: 'var(--studio-icon-base, #334155)' }} />
            <span>{t('accountsTagFilter')}</span>
            <ChevronDownIcon size={14} style={{ color: 'var(--studio-icon-base, #334155)' }} />
          </button>

          <StudioDropdownMenu
            open={menuOpen && !disabled}
            onClose={() => setMenuOpen(false)}
            align="right"
            minWidth={220}
          >
            <AccountTagFilterMenuContent
              selectedTag={selectedTag}
              onSelectTag={(tag) => {
                onSelectTag(tag);
                setMenuOpen(false);
              }}
              allAvailableTags={allAvailableTags}
              tagCounts={tagCounts}
              totalCount={totalCount}
              onManageTags={
                onManageTags
                  ? () => {
                    setMenuOpen(false);
                    onManageTags();
                  }
                  : undefined
              }
            />
          </StudioDropdownMenu>
        </>
      )}
    </div>
  );
};

function renderSelectedTag(selectedTag: string, disabled: boolean, t: (key: I18nKey, params?: TranslationParams) => string, onSelectTag: (tag: string | null) => void): React.ReactNode {
  return <span
    className="flex h-5 shrink-0 items-center gap-1 rounded px-1.5 text-[11px] font-medium"
    style={{
      backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
      color: 'var(--md-sys-color-on-primary-container, #075985)',
    }}
  >
    <span className="max-w-[80px] truncate">{selectedTag}</span>
    <button
      type="button"
      disabled={disabled}
      aria-label={t('commonClear')}
      onClick={() => onSelectTag(null)}
      className="flex cursor-pointer items-center disabled:cursor-not-allowed"
    >
      <X size={12} />
    </button>
  </span>;
}
