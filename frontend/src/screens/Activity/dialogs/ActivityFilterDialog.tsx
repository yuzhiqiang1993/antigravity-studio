import { formatMessage } from '../../../i18n/lookup.ts';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { RotateCcw, Filter, Sparkles, X } from 'lucide-react';
import { clsx } from 'clsx';
import { StudioApi } from '../../../ipc/bindings';
import type { ActivityLogFilter } from '../../../types/ipc';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatLocalizedNumber } from '../../../utils/format.ts';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { useSessionStore } from '../../../stores/useSessionStore';
import { SidebarTabItem, CategoryHeader, FacetItemRow, EmptyFacetHint } from '../components/ActivityFilterParts';
import { type ActivityFilterState, isFilterActive } from '../../../domain/activity/activityFilters';
import { type Facets, type FilterCategory, useFilterCategories } from '../lib/activityFilterCategories';

export { EMPTY_FILTER, isFilterActive, type ActivityFilterState } from '../../../domain/activity/activityFilters';

interface ActivityFilterDialogProps {
  filter: ActivityFilterState;
  query: ActivityLogFilter;
  totalCount: number;
  matchingCount: number;
  onChange: (next: ActivityFilterState) => void;
  onResetAll: () => void;
  onDismiss: () => void;
}

const FACET_LIMIT = 100;

interface OpenFilterProps extends ActivityFilterDialogProps {
  activeCategory: FilterCategory;
  setActiveCategory: (category: FilterCategory) => void;
}

function useFilterDraft({ filter, query, activeCategory, setActiveCategory }: OpenFilterProps) {
  const { s, language } = useTranslation();
  const categories = useFilterCategories(language, s);
  const [facets, setFacets] = useState<Facets | null>(null);
  const [draft, setDraft] = useState<ActivityFilterState>(filter);
  const [categorySearch, setCategorySearch] = useState('');

  useEffect(() => {
    setDraft(filter);
    setFacets(null);
    setCategorySearch('');
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
    let cancelled = false;
    StudioApi.getActivityFilterFacets(FACET_LIMIT, query)
      .then((res) => {
        if (!cancelled && res) {
          setFacets(res);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [filter, query]);

  const handleSelectCategory = (cat: FilterCategory) => {
    setActiveCategory(cat);
    setCategorySearch('');
  };

  const toggle = useCallback((dim: FilterCategory, key: string) => {
    setDraft((prev) => {
      const current = prev[dim] || [];
      const next = current.includes(key)
        ? current.filter((k) => k !== key)
        : [...current, key];
      return { ...prev, [dim]: next };
    });
  }, []);

  const selectAll = useCallback((dim: FilterCategory, keys: string[]) => {
    setDraft((prev) => {
      const current = new Set(prev[dim] || []);
      keys.forEach((k) => current.add(k));
      return { ...prev, [dim]: Array.from(current) };
    });
  }, []);

  const clearDimension = useCallback((dim: FilterCategory) => {
    setDraft((prev) => ({ ...prev, [dim]: [] }));
  }, []);

  const toggleOnlyAiChat = useCallback(() => {
    setDraft((prev) => ({ ...prev, onlyAiChat: !prev.onlyAiChat }));
  }, []);

  const activePills = useMemo(() => {
    const pills: { dim: FilterCategory; dimLabel: string; key: string; label: string }[] = [];
    for (const cat of categories) {
      const selected = draft[cat.id] || [];
      for (const k of selected) {
        pills.push({
          dim: cat.id,
          dimLabel: cat.pillDimLabel,
          key: k,
          label: cat.resolvePillLabel(k, facets),
        });
      }
    }
    return pills;
  }, [categories, draft, facets]);
  const currentDescriptor =
    categories.find((cat) => cat.id === activeCategory) || categories[0];
  return {
    s,
    language,
    facets,
    draft,
    categories,
    activeCategory,
    handleSelectCategory,
    toggleOnlyAiChat,
    categorySearch,
    setCategorySearch,
    currentDescriptor,
    selectAll,
    clearDimension,
    toggle,
    totalActiveCount: activePills.length + Number(Boolean(draft.onlyAiChat)),
    activePills,
  };
}

type FilterDraft = ReturnType<typeof useFilterDraft>;

function FacetChoices({ facets, s, language, categorySearch, setCategorySearch, currentDescriptor, draft,
  selectAll, clearDimension, toggle }: FilterDraft) {
  const allEntries = useMemo(
    () => facets ? currentDescriptor.resolveEntries(facets) : [],
    [currentDescriptor, facets],
  );
  if (!facets) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center text-xs text-[var(--studio-text-muted)] gap-2">
        <div className="size-5 border-2 border-[var(--md-sys-color-primary)] border-t-transparent rounded-full animate-spin" />
        <span>{s.activityFilterLoading}</span>
      </div>
    );
  }

  const searchLower = categorySearch.trim().toLowerCase();
  const filtered = searchLower
    ? allEntries.filter((entry) => entry.searchText.includes(searchLower))
    : allEntries;
  const selectedKeys = new Set(draft[currentDescriptor.id]);

  return (
    <div className="flex-1 flex flex-col overflow-hidden">
      <CategoryHeader
        s={s}
        title={currentDescriptor.headerTitle}
        subtitle={currentDescriptor.headerSubtitle}
        search={categorySearch}
        onSearchChange={setCategorySearch}
        searchPlaceholder={currentDescriptor.searchPlaceholder}
        selectedCount={selectedKeys.size}
        totalCount={filtered.length}
        onSelectAll={() => selectAll(currentDescriptor.id, filtered.map((e) => e.key))}
        onClear={() => clearDimension(currentDescriptor.id)}
      />
      <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
        {filtered.length === 0 ? (
          <EmptyFacetHint message={currentDescriptor.emptyMessage ?? s.activityFilterNoMatches} />
        ) : (
          filtered.map((entry) => (
            <FacetItemRow
              key={entry.key}
              checked={selectedKeys.has(entry.key)}
              onToggle={() => toggle(currentDescriptor.id, entry.key)}
              icon={entry.icon}
              title={entry.title}
              subtitle={entry.subtitle}
              count={formatLocalizedNumber(entry.count, language)}
            />
          ))
        )}
      </div>
    </div>
  );
}

function CategorySidebar({ categories, activeCategory, handleSelectCategory, draft, toggleOnlyAiChat, s }: FilterDraft) {
  return (
    <div className="w-52 shrink-0 border-r border-[var(--md-sys-color-outline-variant)]/40 bg-[var(--md-sys-color-surface-container-low)]/30 flex flex-col justify-between p-2">
      <div className="space-y-1">
        {categories.map((cat) => (
          <SidebarTabItem
            key={cat.id}
            active={activeCategory === cat.id}
            onClick={() => handleSelectCategory(cat.id)}
            icon={cat.sidebarIcon}
            label={cat.sidebarLabel}
            count={draft[cat.id]?.length || 0}
          />
        ))}
      </div>

      <div
        onClick={toggleOnlyAiChat}
        className={clsx(
          'p-2.5 rounded-lg border transition-all cursor-pointer select-none flex items-center justify-between',
          draft.onlyAiChat
            ? 'bg-[var(--md-sys-color-primary-container)]/30 border-[var(--md-sys-color-primary)]/50'
            : 'bg-[var(--md-sys-color-surface-container-highest)]/40 hover:bg-[var(--md-sys-color-surface-container-highest)]/70 border-transparent'
        )}
      >
        <div className="flex items-center gap-2 min-w-0">
          <Sparkles
            size={14}
            className={clsx(
              draft.onlyAiChat ? 'text-[var(--md-sys-color-primary)]' : 'text-[var(--studio-text-secondary)]'
            )}
          />
          <span className="text-xs font-semibold text-[var(--studio-text-primary)] truncate">
            {s.activityFilterCoreChat}
          </span>
        </div>
        <StudioCheckbox checked={draft.onlyAiChat} onChange={toggleOnlyAiChat} size={14} />
      </div>
    </div>
  );
}

function SelectedPills({ s, activePills, toggle }: FilterDraft) {
  if (activePills.length === 0) return null;
  return (
    <div className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]/30 bg-[var(--md-sys-color-surface-container-low)]/40 overflow-x-auto studio-scrollbar">
      <span className="text-[11px] font-semibold text-[var(--studio-text-muted)] shrink-0 flex items-center gap-1">
        <Filter size={11} className="text-[var(--md-sys-color-primary)]" />
        <span>{s.activityFilterSelected}</span>
      </span>
      <div className="flex items-center gap-1.5 min-w-0">
        {activePills.map((pill) => (
          <span
            key={`${pill.dim}-${pill.key}`}
            className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] bg-[var(--md-sys-color-primary-container)]/50 border border-[var(--md-sys-color-primary)]/30 text-[var(--studio-text-primary)] shrink-0 font-medium select-none"
          >
            <span className="text-[var(--studio-text-muted)] text-[10px]">{pill.dimLabel}:</span>
            <span className="max-w-[130px] truncate" title={pill.label}>
              {pill.label}
            </span>
            <button
              type="button"
              onClick={() => toggle(pill.dim, pill.key)}
              className="hover:text-[var(--studio-text-error)] cursor-pointer transition-colors"
            >
              <X size={11} />
            </button>
          </span>
        ))}
      </div>
    </div>
  );
}

// 关闭期间只记住上次的分类，不再订阅会话和模型变更或构建筛选项。
export const ActivityFilterDialog: React.FC<ActivityFilterDialogProps & { open: boolean }> = ({ open, ...props }) => {
  const [activeCategory, setActiveCategory] = useState<FilterCategory>('clients');
  return open
    ? <OpenActivityFilter {...props} activeCategory={activeCategory} setActiveCategory={setActiveCategory} />
    : null;
};

const OpenActivityFilter: React.FC<OpenFilterProps> = (props) => {
  const state = useFilterDraft(props);
  const { onDismiss, onResetAll, onChange, totalCount, matchingCount } = props;
  const { s, language, draft, totalActiveCount } = state;
  const hasAnyFilter = isFilterActive(draft);

  return (
    <StudioDialogScaffold
      title={s.activityFilterTitle}
      subtitle={
        fillTemplate(s.activityFilterMatching, {
          matching: formatLocalizedNumber(matchingCount, language), total: formatLocalizedNumber(totalCount, language),
        }) + (totalActiveCount > 0 ? ` · ${formatMessage(s, 'activityFilterSelectedCount', { count: totalActiveCount })}` : '')
      }
      icon={<Filter size={18} className="text-[var(--md-sys-color-primary)]" />}
      maxWidth={800}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <StudioButton
            type="button"
            variant="text"
            size="sm"
            disabled={!hasAnyFilter}
            onClick={onResetAll}
            icon={<RotateCcw size={13} />}
            className="text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)]"
          >
            {s.activityFilterResetAll}
          </StudioButton>

          <div className="flex items-center gap-2">
            <StudioButton type="button" variant="neutral" size="sm" onClick={onDismiss}>
              {s.commonCancel}
            </StudioButton>
            <StudioButton type="button" variant="primary" size="sm" onClick={() => onChange(draft)}>
              {s.commonApply}
            </StudioButton>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-2 py-0.5">
        <div className="h-[480px] flex overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/40 bg-[var(--md-sys-color-surface-container-lowest)]/60 shadow-inner">
          <CategorySidebar {...state} />

          <div className="flex-1 flex flex-col p-3 overflow-hidden bg-[var(--md-sys-color-surface)]/40">
            <FacetChoices {...state} />
          </div>
        </div>

        <SelectedPills {...state} />
      </div>
    </StudioDialogScaffold>
  );
};
