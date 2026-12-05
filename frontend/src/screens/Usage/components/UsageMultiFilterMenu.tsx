import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Check, Search, X } from 'lucide-react';
import { StudioChipTrigger, StudioDropdownMenu } from '../../../components/ui/StudioMenu';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';

export interface UsageMultiFilterOption {
  id: string;
  label: string;
  trailingText?: string | null;
}

export interface UsageMultiFilterMenuProps {
  allLabel: string;
  allTrailingText?: string | null;
  tooltip: string;
  options: UsageMultiFilterOption[];
  selectedIds: string[];
  onToggle: (id: string) => void;
  onToggleBatch?: (ids: string[]) => void;
  onReset: () => void;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  searchableThreshold?: number;
  searchPlaceholder?: string;
  noMatchLabel?: string;
  minWidth?: number;
}

const FilterCheckboxGlyph: React.FC<{ checked: boolean }> = ({ checked }) => (
  <span
    aria-hidden="true"
    className="flex shrink-0 items-center justify-center transition-colors duration-150"
    style={{
      width: 14,
      height: 14,
      borderRadius: 4,
      backgroundColor: checked ? 'var(--md-sys-color-primary, #0284C7)' : 'transparent',
      border: checked
        ? '1px solid var(--md-sys-color-primary, #0284C7)'
        : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 95%, transparent)',
    }}
  >
    {checked && (
      <Check
        size={10}
        strokeWidth={3.2}
        style={{ color: 'var(--md-sys-color-on-primary, #FFFFFF)' }}
      />
    )}
  </span>
);

export const UsageMultiFilterMenu: React.FC<UsageMultiFilterMenuProps> = ({
  allLabel,
  allTrailingText,
  tooltip,
  options,
  selectedIds,
  onToggle,
  onToggleBatch,
  onReset,
  open,
  onOpenChange,
  searchableThreshold = 6,
  searchPlaceholder,
  noMatchLabel,
  minWidth = 240,
}) => {
  const { language } = useTranslation();
  const isEnglish = language === 'en-US';
  const {
    filteredOptions, showSearch, searchInputRef, searchQuery, setSearchQuery,
    trimmedQuery
  } = useFilterSearch({ options, searchableThreshold, open });

  const activeIds = useMemo(
    () => (selectedIds.includes('all') ? [] : selectedIds.filter(Boolean)),
    [selectedIds]
  );
  const isFiltered = activeIds.length > 0;

  const activeSet = useMemo(() => new Set(activeIds), [activeIds]);
  const allMatchedSelected =
    filteredOptions.length > 0 && filteredOptions.every((opt) => activeSet.has(opt.id));

  return (
    <div className="relative">
      <FilterMenuTrigger
        options={options}
        isFiltered={isFiltered}
        allLabel={allLabel}
        activeIds={activeIds}
        tooltip={tooltip}
        isEnglish={isEnglish}
        onOpenChange={onOpenChange}
        open={open}
        onReset={onReset}
      />

      <StudioDropdownMenu
        open={open}
        onClose={() => onOpenChange(false)}
        align="right"
        minWidth={minWidth}
        maxHeight={360}
        className="!overflow-hidden !py-0"
      >
        {/* 固定头部：搜索框（按需） + 全部/批量动作行 */}
        <FilterMenuHeader
          showSearch={showSearch}
          searchInputRef={searchInputRef}
          searchQuery={searchQuery}
          setSearchQuery={setSearchQuery}
          searchPlaceholder={searchPlaceholder}
          trimmedQuery={trimmedQuery}
          onToggleBatch={onToggleBatch}
          filteredOptions={filteredOptions}
          allMatchedSelected={allMatchedSelected}
          isFiltered={isFiltered}
          onReset={onReset}
          allLabel={allLabel}
          activeIds={activeIds}
          allTrailingText={allTrailingText}
        />

        {/* 独立滚动选项列表 */}
        {options.length > 0 && (
          <FilterOptionList
            filteredOptions={filteredOptions}
            noMatchLabel={noMatchLabel}
            isFiltered={isFiltered}
            activeSet={activeSet}
            onToggle={onToggle}
          />
        )}
      </StudioDropdownMenu>
    </div>
  );
};

interface FilterSearchFieldProps {
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  searchQuery: string;
  setSearchQuery: React.Dispatch<React.SetStateAction<string>>;
  searchPlaceholder: string | undefined;
}

function FilterSearchField({
  searchInputRef,
  searchQuery,
  setSearchQuery,
  searchPlaceholder,
}: FilterSearchFieldProps) {
  const { s } = useTranslation();

  return (
    <div
      className="flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5"
      style={{
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-container, #F8FAFC) 85%, transparent)',
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 80%, transparent)',
      }}
    >
      <Search
        size={13}
        className="shrink-0"
        style={{ color: 'var(--studio-text-muted, #64748B)' }}
      />
      <input
        ref={searchInputRef}
        type="text"
        value={searchQuery}
        onChange={(e) => setSearchQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && searchQuery) {
            e.stopPropagation();
            setSearchQuery('');
          }
        }}
        placeholder={searchPlaceholder || s.usageModelSearchPlaceholder}
        className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
        style={{ color: 'var(--studio-text-primary, #0F172A)' }}
      />
      {searchQuery && (
        <button
          type="button"
          aria-label={s.commonClear}
          onClick={() => {
            setSearchQuery('');
            searchInputRef.current?.focus({ preventScroll: true });
          }}
          className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-full hover:bg-black/10 dark:hover:bg-white/10"
          style={{ color: 'var(--studio-text-muted, #64748B)' }}
        >
          <X size={11} />
        </button>
      )}
    </div>
  );
}

interface FilterMenuHeaderProps {
  showSearch: boolean;
  searchInputRef: React.RefObject<HTMLInputElement | null>;
  searchQuery: string;
  setSearchQuery: React.Dispatch<React.SetStateAction<string>>;
  searchPlaceholder: string | undefined;
  trimmedQuery: string;
  onToggleBatch: ((ids: string[]) => void) | undefined;
  filteredOptions: UsageMultiFilterOption[];
  allMatchedSelected: boolean;
  isFiltered: boolean;
  onReset: () => void;
  allLabel: string;
  activeIds: string[];
  allTrailingText: string | null | undefined;
}

function FilterMenuHeader({
  showSearch,
  searchInputRef,
  searchQuery,
  setSearchQuery,
  searchPlaceholder,
  trimmedQuery,
  onToggleBatch,
  filteredOptions,
  allMatchedSelected,
  isFiltered,
  onReset,
  allLabel,
  activeIds,
  allTrailingText,
}: FilterMenuHeaderProps) {
  const { t, s } = useTranslation();

  return (
    <div
      className="shrink-0 space-y-1 border-b p-1.5"
      style={{
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
      }}
    >
      {showSearch && (
        <FilterSearchField
          searchInputRef={searchInputRef}
          searchQuery={searchQuery}
          setSearchQuery={setSearchQuery}
          searchPlaceholder={searchPlaceholder}
        />
      )}

      {trimmedQuery && onToggleBatch ? (
        <div className="flex items-center justify-between px-2 py-1 text-xs">
          <span style={{ color: 'var(--studio-text-muted, #64748B)' }}>
            {t('usageFilterMatchCount', { count: filteredOptions.length })}
          </span>
          {filteredOptions.length > 0 && (
            <button
              type="button"
              onClick={() => onToggleBatch(filteredOptions.map((o) => o.id))}
              className="cursor-pointer font-semibold hover:underline"
              style={{ color: 'var(--studio-text-accent, #075985)' }}
            >
              {allMatchedSelected ? s.usageFilterDeselectMatched : s.usageFilterSelectMatched}
            </button>
          )}
        </div>
      ) : (
        <button
          type="button"
          role="menuitemcheckbox"
          aria-checked={!isFiltered}
          onClick={onReset}
          className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors ${
            !isFiltered
              ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_16%,transparent)]'
              : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]'
          }`}
          style={{
            color: !isFiltered
              ? 'var(--studio-text-accent, #075985)'
              : 'var(--studio-text-primary, #0F172A)',
            fontWeight: !isFiltered ? 600 : 500,
          }}
        >
          <span className="flex min-w-0 items-center gap-2">
            <FilterCheckboxGlyph checked={!isFiltered} />
            <span className="truncate">{allLabel}</span>
          </span>
          {isFiltered ? (
            <span
              className="shrink-0 text-[11px] font-medium"
              style={{ color: 'var(--studio-text-accent, #075985)' }}
            >
              {t('usageFilterSelectedReset', { count: activeIds.length })}
            </span>
          ) : (
            allTrailingText != null &&
            allTrailingText !== '' && (
              <span
                className="shrink-0 font-mono text-[11px]"
                style={{ color: 'var(--studio-text-muted, #64748B)' }}
              >
                {allTrailingText}
              </span>
            )
          )}
        </button>
      )}
    </div>
  );
}

interface FilterMenuTriggerProps {
  options: UsageMultiFilterOption[];
  isFiltered: boolean;
  allLabel: string;
  activeIds: string[];
  tooltip: string;
  isEnglish: boolean;
  onOpenChange: (open: boolean) => void;
  open: boolean;
  onReset: () => void;
}

function FilterMenuTrigger({
  options,
  isFiltered,
  allLabel,
  activeIds,
  tooltip,
  isEnglish,
  onOpenChange,
  open,
  onReset,
}: FilterMenuTriggerProps) {
  const { t, s } = useTranslation();
  const optionLabelMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const opt of options) {
      map.set(opt.id, opt.label);
    }
    return map;
  }, [options]);

  const primaryLabel = useMemo(() => {
    if (!isFiltered) return allLabel;
    return optionLabelMap.get(activeIds[0]) || activeIds[0];
  }, [isFiltered, allLabel, optionLabelMap, activeIds]);

  const extraCount = isFiltered && activeIds.length > 1 ? activeIds.length - 1 : 0;

  const resolvedTooltip = useMemo(() => {
    if (!isFiltered) return tooltip;
    const names = activeIds.map((id) => optionLabelMap.get(id) || id);
    return t('usageFilterSelectedPrefix', {
      count: activeIds.length,
      items: names.join(isEnglish ? ', ' : '、'),
    });
  }, [isFiltered, tooltip, activeIds, optionLabelMap, t, isEnglish]);

  return (
    <StudioTooltip text={resolvedTooltip}>
      <StudioChipTrigger
        height={32}
        active={isFiltered}
        onClick={() => onOpenChange(!open)}
      >
        <span className="max-w-[136px] truncate">{primaryLabel}</span>
        {extraCount > 0 && (
          <span
            className="rounded px-1 py-px font-mono text-[11px] leading-tight font-semibold"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            +{extraCount}
          </span>
        )}
        {isFiltered && (
          <span
            role="button"
            tabIndex={0}
            title={s.usageFilterClearTooltip}
            aria-label={s.usageFilterClearTooltip}
            onClick={(e) => {
              e.stopPropagation();
              onReset();
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                e.stopPropagation();
                onReset();
              }
            }}
            className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full opacity-75 transition-colors hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/15"
          >
            <X size={11} strokeWidth={2.5} />
          </span>
        )}
      </StudioChipTrigger>
    </StudioTooltip>
  );
}

interface FilterOptionListProps {
  filteredOptions: UsageMultiFilterOption[];
  noMatchLabel: string | undefined;
  isFiltered: boolean;
  activeSet: Set<string>;
  onToggle: (id: string) => void;
}

function FilterOptionList({
  filteredOptions,
  noMatchLabel,
  isFiltered,
  activeSet,
  onToggle,
}: FilterOptionListProps) {
  const { s } = useTranslation();

  return (
    <div className="max-h-[252px] overflow-y-auto px-1 py-1.5 space-y-0.5">
      {filteredOptions.length === 0 ? (
        <div
          className="py-5 text-center text-xs"
          style={{ color: 'var(--studio-text-muted, #64748B)' }}
        >
          {noMatchLabel || s.usageFilterNoMatch}
        </div>
      ) : (
        filteredOptions.map((opt) => {
          const isChecked = isFiltered && activeSet.has(opt.id);
          return (
            <button
              key={opt.id}
              type="button"
              role="menuitemcheckbox"
              aria-checked={isChecked}
              onClick={() => onToggle(opt.id)}
              className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors ${
                isChecked
                  ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_16%,transparent)]'
                  : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_6%,transparent)]'
              }`}
              style={{
                color: isChecked
                  ? 'var(--studio-text-accent, #075985)'
                  : 'var(--studio-text-primary, #0F172A)',
                fontWeight: isChecked ? 600 : 500,
              }}
            >
              <span className="flex min-w-0 flex-1 items-center gap-2">
                <FilterCheckboxGlyph checked={isChecked} />
                <span className="truncate">{opt.label}</span>
              </span>
              {opt.trailingText != null && opt.trailingText !== '' && (
                <span
                  className="shrink-0 font-mono text-[11px]"
                  style={{ color: 'var(--studio-text-muted, #64748B)' }}
                >
                  {opt.trailingText}
                </span>
              )}
            </button>
          );
        })
      )}
    </div>
  );
}

interface UseFilterSearchProps {
  options: UsageMultiFilterOption[];
  searchableThreshold: number;
  open: boolean;
}

function useFilterSearch({ options, searchableThreshold, open }: UseFilterSearchProps) {
  const [searchQuery, setSearchQuery] = useState('');
  const searchInputRef = useRef<HTMLInputElement | null>(null);

  const showSearch = options.length >= searchableThreshold;

  useEffect(() => {
    if (!open) {
      setSearchQuery('');
      return;
    }
    if (showSearch) {
      const raf = requestAnimationFrame(() => {
        searchInputRef.current?.focus({ preventScroll: true });
      });
      return () => cancelAnimationFrame(raf);
    }
  }, [open, showSearch]);

  const trimmedQuery = searchQuery.trim().toLowerCase();
  const filteredOptions = useMemo(() => {
    if (!trimmedQuery) return options;
    return options.filter(
      (opt) =>
        opt.label.toLowerCase().includes(trimmedQuery) ||
        opt.id.toLowerCase().includes(trimmedQuery)
    );
  }, [options, trimmedQuery]);

  return { filteredOptions, showSearch, searchInputRef, searchQuery, setSearchQuery, trimmedQuery };
}
