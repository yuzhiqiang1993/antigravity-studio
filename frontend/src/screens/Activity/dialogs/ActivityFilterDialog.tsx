import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { RotateCcw, Filter, Sparkles, X } from 'lucide-react';
import { clsx } from 'clsx';
import { StudioApi } from '../../../ipc/bindings';
import type { ActivityLogFilter } from '../../../types/ipc';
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
  open: boolean;
  filter: ActivityFilterState;
  query: ActivityLogFilter;
  totalCount: number;
  matchingCount: number;
  showEndpointsFilter?: boolean;
  onChange: (next: ActivityFilterState) => void;
  onResetAll: () => void;
  onDismiss: () => void;
}

function useFilterDraft({ open, filter, query }: ActivityFilterDialogProps) {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const categories = useFilterCategories(en, s);
  const [facets, setFacets] = useState<Facets | null>(null);
  const [draft, setDraft] = useState<ActivityFilterState>(filter);
  const [activeCategory, setActiveCategory] = useState<FilterCategory>('clients');
  const [categorySearch, setCategorySearch] = useState('');

  useEffect(() => {
    if (!open) return;
    setDraft(filter);
    setFacets(null);
    setCategorySearch('');
    if (useSessionStore.getState().sessions.length === 0) {
      void useSessionStore.getState().fetchSessions();
    }
    let cancelled = false;
    StudioApi.getActivityFilterFacets(100, query)
      .then((res) => {
        if (!cancelled && res) {
          setFacets(res);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [open, filter, query]);

  const handleSelectCategory = (cat: FilterCategory) => {
    setActiveCategory(cat);
    setCategorySearch('');
  };

  const toggle = useCallback((dim: FilterCategory, key: string) => {
    setDraft((prev) => {
      const current = (prev[dim] as string[]) || [];
      const next = current.includes(key)
        ? current.filter((k) => k !== key)
        : [...current, key];
      return { ...prev, [dim]: next } as ActivityFilterState;
    });
  }, []);

  const selectAll = useCallback((dim: FilterCategory, keys: string[]) => {
    setDraft((prev) => {
      const current = new Set((prev[dim] as string[]) || []);
      keys.forEach((k) => current.add(k));
      return { ...prev, [dim]: Array.from(current) } as ActivityFilterState;
    });
  }, []);

  const clearDimension = useCallback((dim: FilterCategory) => {
    setDraft((prev) => ({ ...prev, [dim]: [] } as ActivityFilterState));
  }, []);

  const toggleOnlyAiChat = useCallback(() => {
    setDraft((prev) => ({ ...prev, onlyAiChat: !prev.onlyAiChat }));
  }, []);

  const totalActiveCount = useMemo(
    () =>
      categories.reduce((sum, cat) => sum + ((draft[cat.id] as string[])?.length || 0), 0) +
      (draft.onlyAiChat ? 1 : 0),
    [categories, draft],
  );

  const activePills = useMemo(() => {
    const pills: { dim: FilterCategory; dimLabel: string; key: string; label: string }[] = [];
    for (const cat of categories) {
      const selected = (draft[cat.id] as string[]) || [];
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
    en,
    s,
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
    totalActiveCount,
    activePills,
  };
}

type FilterDraft = ReturnType<typeof useFilterDraft>;

function FacetChoices({ facets, en, categorySearch, setCategorySearch, currentDescriptor, draft,
  selectAll, clearDimension, toggle }: FilterDraft) {
  if (!facets) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center text-xs text-[var(--studio-text-muted)] gap-2">
        <div className="size-5 border-2 border-[var(--md-sys-color-primary)] border-t-transparent rounded-full animate-spin" />
        <span>{en ? 'Loading filter facets...' : '正在加载筛选项...'}</span>
      </div>
    );
  }

  const searchLower = categorySearch.trim().toLowerCase();
  const allEntries = currentDescriptor.resolveEntries(facets);
  const filtered = searchLower
    ? allEntries.filter((entry) => entry.searchText.includes(searchLower))
    : allEntries;
  const selectedKeys = (draft[currentDescriptor.id] as string[]) || [];

  return (
    <div className="flex-1 flex flex-col overflow-hidden">
      <CategoryHeader
        title={currentDescriptor.headerTitle}
        subtitle={currentDescriptor.headerSubtitle}
        search={categorySearch}
        onSearchChange={setCategorySearch}
        searchPlaceholder={currentDescriptor.searchPlaceholder}
        selectedCount={selectedKeys.length}
        totalCount={filtered.length}
        onSelectAll={() => selectAll(currentDescriptor.id, filtered.map((e) => e.key))}
        onClear={() => clearDimension(currentDescriptor.id)}
      />
      <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
        {filtered.length === 0 ? (
          <EmptyFacetHint message={currentDescriptor.emptyMessage} />
        ) : (
          filtered.map((entry) => (
            <FacetItemRow
              key={entry.key}
              checked={selectedKeys.includes(entry.key)}
              onToggle={() => toggle(currentDescriptor.id, entry.key)}
              icon={entry.icon}
              title={entry.title}
              subtitle={entry.subtitle}
              count={entry.count}
            />
          ))
        )}
      </div>
    </div>
  );
}

function CategorySidebar({ categories, activeCategory, handleSelectCategory, draft, toggleOnlyAiChat, en }: FilterDraft) {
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
            count={(draft[cat.id] as string[])?.length || 0}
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
            {en ? 'Only AI Chat' : '仅看核心会话'}
          </span>
        </div>
        <StudioCheckbox checked={draft.onlyAiChat} onChange={toggleOnlyAiChat} size={14} />
      </div>
    </div>
  );
}

function SelectedPills({ en, activePills, toggle }: FilterDraft) {
  if (activePills.length === 0) return null;
  return (
    <div className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]/30 bg-[var(--md-sys-color-surface-container-low)]/40 overflow-x-auto studio-scrollbar">
      <span className="text-[11px] font-semibold text-[var(--studio-text-muted)] shrink-0 flex items-center gap-1">
        <Filter size={11} className="text-[var(--md-sys-color-primary)]" />
        <span>{en ? 'Selected Filters:' : '已选条件:'}</span>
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

export const ActivityFilterDialog: React.FC<ActivityFilterDialogProps> = (props) => {
  const state = useFilterDraft(props);
  if (!props.open) return null;
  const { onDismiss, onResetAll, onChange, totalCount, matchingCount } = props;
  const { s, en, draft, totalActiveCount } = state;
  const hasAnyFilter = isFilterActive(draft);

  return (
    <StudioDialogScaffold
      title={s.activityFilterTitle || (en ? 'Activity Filters' : '日志筛选')}
      subtitle={
        (en ? 'Matching $matching of $total' : '匹配 $matching / $total 条')
          .replace('$matching', matchingCount.toLocaleString())
          .replace('$total', totalCount.toLocaleString()) +
        (totalActiveCount > 0 ? (en ? ` · ${totalActiveCount} selected` : ` · 已选 ${totalActiveCount} 项`) : '')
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
            {s.activityFilterResetAll || (en ? 'Reset All' : '重置全部')}
          </StudioButton>

          <div className="flex items-center gap-2">
            <StudioButton type="button" variant="neutral" size="sm" onClick={onDismiss}>
              {s.commonCancel || (en ? 'Cancel' : '取消')}
            </StudioButton>
            <StudioButton type="button" variant="primary" size="sm" onClick={() => onChange(draft)}>
              {s.commonApply || (en ? 'Apply Filters' : '应用筛选')}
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
