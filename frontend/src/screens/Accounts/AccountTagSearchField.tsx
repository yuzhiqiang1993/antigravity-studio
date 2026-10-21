import React, { useState } from 'react';
import { X } from 'lucide-react';
import { SearchIcon, LocalOfferIcon, ChevronDownIcon } from '../../components/icons/StudioIcons';
import { useTranslation } from '../../i18n';

import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider } from './StudioMenu';

/**
 * 标签筛选菜单内容（1:1 对齐 CMP `AccountTagFilterMenuContent`）
 */
export interface AccountTagFilterMenuProps {
  selectedTag: string | null;
  onSelectTag: (tag: string | null) => void;
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  totalCount: number;
  onManageTags: () => void;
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
      <StudioMenuDivider />
      <StudioDropdownMenuItem text={t('accountsTagManage')} onClick={onManageTags} />
    </>
  );
};

/**
 * 账号搜索 + 标签筛选复合输入框
 * （1:1 对齐 CMP `screens/AccountTagSearchField.kt::AccountTagSearchField`）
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
  onManageTags: () => void;
  width?: number;
  height?: number;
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
}) => {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div
      className="relative flex items-center gap-2 rounded-md border pl-3 pr-1 transition-colors"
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
        <span
          className="flex h-5 shrink-0 items-center gap-1 rounded px-1.5 text-[11px] font-medium"
          style={{
            backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
            color: 'var(--md-sys-color-on-primary-container, #075985)',
          }}
        >
          <span className="max-w-[80px] truncate">{selectedTag}</span>
          <button
            type="button"
            aria-label={t('commonClear')}
            onClick={() => onSelectTag(null)}
            className="flex cursor-pointer items-center"
          >
            <X size={12} />
          </button>
        </span>
      )}

      <input
        type="text"
        value={searchQuery}
        onChange={(e) => onSearchQueryChange(e.target.value)}
        placeholder={t('accountsSearchPlaceholder')}
        className="min-w-0 flex-1 bg-transparent text-[12px] outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
        style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
      />

      <div
        className="h-5 w-px shrink-0"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 70%, transparent)',
        }}
      />

      <button
        type="button"
        onClick={() => setMenuOpen(true)}
        className="flex h-8 shrink-0 cursor-pointer items-center gap-1 rounded px-1.5 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
        style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
      >
        <LocalOfferIcon size={15} style={{ color: 'var(--studio-icon-base, #334155)' }} />
        <span>{t('accountsTagFilter')}</span>
        <ChevronDownIcon size={14} style={{ color: 'var(--studio-icon-base, #334155)' }} />
      </button>

      <StudioDropdownMenu
        open={menuOpen}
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
          onManageTags={() => {
            setMenuOpen(false);
            onManageTags();
          }}
        />
      </StudioDropdownMenu>
    </div>
  );
};

/** 账号模型族 Tab 切换条（1:1 对齐 CMP `AccountModelTabBar`） */
export const AccountModelTabBar: React.FC<{
  selectedTab: 'GEMINI' | 'CLAUDE';
  onSelectTab: (tab: 'GEMINI' | 'CLAUDE') => void;
  geminiCount: number;
  claudeCount: number;
}> = ({ selectedTab, onSelectTab, geminiCount, claudeCount }) => {
  const items: { key: 'GEMINI' | 'CLAUDE'; label: string; count: number }[] = [
    { key: 'GEMINI', label: 'Gemini', count: geminiCount },
    { key: 'CLAUDE', label: 'Claude', count: claudeCount },
  ];

  return (
    <div
      className="inline-flex h-8 items-center rounded-[10px] border p-1"
      style={{
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
      }}
    >
      {items.map((item) => {
        const selected = item.key === selectedTab;
        return (
          <button
            key={item.key}
            type="button"
            onClick={() => onSelectTab(item.key)}
            className="flex h-6 cursor-pointer items-center gap-1.5 rounded-md px-2.5 transition-all duration-150"
            style={{
              backgroundColor: selected ? 'var(--md-sys-color-surface, #FFFFFF)' : 'transparent',
              boxShadow: selected ? '0 1px 3px rgba(15,23,42,0.10)' : undefined,
              color: selected
                ? 'var(--md-sys-color-primary, #0284C7)'
                : 'var(--md-sys-color-on-surface-variant, #475569)',
              fontSize: 12,
              fontWeight: selected ? 700 : 500,
            }}
          >
            <span>{item.label}</span>
            <span
              className="rounded-full px-1.5 font-mono text-[11px] leading-[16px]"
              style={{
                backgroundColor: selected
                  ? 'color-mix(in srgb, currentColor 14%, transparent)'
                  : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 95%, transparent)',
              }}
            >
              {item.count}
            </span>
          </button>
        );
      })}
    </div>
  );
};
