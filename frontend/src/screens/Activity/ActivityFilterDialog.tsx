import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  RotateCcw,
  Filter,
  Sparkles,
  Laptop,
  Network,
  Activity,
  Cpu,
  MessageSquare,
  X,
} from 'lucide-react';
import { clsx } from 'clsx';
import { StudioApi } from '../../ipc/bindings';
import type { ActivityLogFilter, ActivityFilterFacet } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioDialogScaffold } from '../../components/StudioDialogScaffold';
import { StudioButton } from '../../components/StudioButton';
import { StudioCheckbox } from '../../components/StudioCheckbox';
import { useSessionStore } from '../../stores/useSessionStore';
import { useModelStore } from '../../stores/useModelStore';
import { buildCompressionFilterLabels } from '../../domain/activity/endpointClassifier';
import {
  STATUS_CONFIG,
  SOURCE_LABELS,
  resolveModelPresentation,
  resolveSessionPresentation,
  SidebarTabItem,
  CategoryHeader,
  FacetItemRow,
  EmptyFacetHint,
} from './ActivityFilterParts';

export interface ActivityFilterState {
  clients: string[];
  endpoints: string[];
  routes: string[];
  statuses: string[];
  compressionStates: string[];
  models: string[];
  sessions: string[];
  onlyAiChat: boolean;
}

export const EMPTY_FILTER: ActivityFilterState = {
  clients: [],
  endpoints: [],
  routes: [],
  statuses: [],
  compressionStates: [],
  models: [],
  sessions: [],
  onlyAiChat: false,
};

export function isFilterActive(f: ActivityFilterState): boolean {
  return (
    (f.clients?.length ?? 0) > 0 ||
    (f.endpoints?.length ?? 0) > 0 ||
    (f.routes?.length ?? 0) > 0 ||
    (f.statuses?.length ?? 0) > 0 ||
    (f.compressionStates?.length ?? 0) > 0 ||
    (f.models?.length ?? 0) > 0 ||
    (f.sessions?.length ?? 0) > 0 ||
    Boolean(f.onlyAiChat)
  );
}

interface Facets {
  clients: ActivityFilterFacet[];
  endpoints: ActivityFilterFacet[];
  routes: ActivityFilterFacet[];
  statuses: ActivityFilterFacet[];
  compression_states: ActivityFilterFacet[];
  models?: ActivityFilterFacet[];
  sessions?: ActivityFilterFacet[];
}

type FilterCategory = 'clients' | 'models' | 'routes' | 'sessions' | 'statuses' | 'compressionStates';

interface ResolvedFacetEntry {
  key: string;
  count: number;
  title: string;
  subtitle?: string;
  searchText: string;
  icon: React.ReactNode;
}

interface FacetCategoryDescriptor {
  id: FilterCategory;
  sidebarIcon: React.ReactNode;
  sidebarLabel: string;
  pillDimLabel: string;
  headerTitle: string;
  headerSubtitle: string;
  searchPlaceholder: string;
  emptyMessage?: string;
  resolveEntries: (facets: Facets) => ResolvedFacetEntry[];
  resolvePillLabel: (key: string, facets: Facets | null) => string;
}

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

export const ActivityFilterDialog: React.FC<ActivityFilterDialogProps> = ({
  open,
  filter,
  query,
  totalCount,
  matchingCount,
  onChange,
  onResetAll,
  onDismiss,
}) => {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const storeSessions = useSessionStore((state) => state.sessions);
  const modelConfig = useModelStore((state) => state.config);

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
          setFacets(res as unknown as Facets);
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

  // 声明式 6 维度分类定义表（消除 300+ 行重复 switch-case 与侧栏重复代码）
  const FACET_CATEGORIES = useMemo<FacetCategoryDescriptor[]>(() => {
    const purposeLabels = buildCompressionFilterLabels(en);

    return [
      {
        id: 'clients',
        sidebarIcon: <Laptop size={15} />,
        sidebarLabel: en ? 'Hosts & Clients' : '宿主环境',
        pillDimLabel: en ? 'Host' : '宿主',
        headerTitle: en ? 'Host Environments' : '宿主环境',
        headerSubtitle: en ? 'Filter by connecting IDE, app, or CLI' : 'IDE、CLI 或独立应用',
        searchPlaceholder: en ? 'Search host client...' : '搜索客户端...',
        resolveEntries: (fc) =>
          (fc.clients || []).map((it) => {
            const info = SOURCE_LABELS[it.key];
            const title = info?.label || it.key;
            const subtitle = info?.desc || it.key;
            return {
              key: it.key,
              count: it.count,
              title,
              subtitle,
              searchText: `${title} ${it.key}`.toLowerCase(),
              icon: <Laptop size={14} className="text-[var(--md-sys-color-primary)]" />,
            };
          }),
        resolvePillLabel: (k) => SOURCE_LABELS[k]?.label || k,
      },
      {
        id: 'models',
        sidebarIcon: <Cpu size={15} />,
        sidebarLabel: en ? 'AI Models' : 'AI 模型',
        pillDimLabel: en ? 'Model' : '模型',
        headerTitle: en ? 'AI Models' : 'AI 模型',
        headerSubtitle: en ? 'Filter by model name' : 'Gemini、Claude、DeepSeek 等',
        searchPlaceholder: en ? 'Search model...' : '搜索模型...',
        emptyMessage: en ? 'No model records found' : '当前暂无模型调用记录',
        resolveEntries: (fc) =>
          (fc.models || []).map((it) => {
            const meta = resolveModelPresentation(it.key, modelConfig, en);
            return {
              key: it.key,
              count: it.count,
              title: meta.displayName,
              subtitle: meta.sourceDesc,
              searchText: `${meta.displayName} ${it.key}`.toLowerCase(),
              icon: (
                <span className={clsx('text-[10px] font-bold px-1.5 py-0.5 rounded border shrink-0', meta.family.badgeClass)}>
                  {meta.family.name}
                </span>
              ),
            };
          }),
        resolvePillLabel: (k) => resolveModelPresentation(k, modelConfig, en).displayName,
      },
      {
        id: 'routes',
        sidebarIcon: <Network size={15} />,
        sidebarLabel: en ? 'Providers' : '供应商 / 路由',
        pillDimLabel: en ? 'Provider' : '服务商',
        headerTitle: en ? 'Providers & Routes' : '服务商 / 供应商',
        headerSubtitle: en ? 'Official passthrough or BYOK providers' : '官方直连与第三方服务商',
        searchPlaceholder: en ? 'Search provider...' : '搜索服务商...',
        resolveEntries: (fc) =>
          (fc.routes || []).map((it) => {
            const isOfficial = it.key === '__official_passthrough__';
            const title = isOfficial
              ? (en ? 'Google Official Direct' : 'Google 官方直连')
              : it.key === '__unknown_provider__'
                ? (en ? 'Unknown Provider' : '未知服务商')
                : it.key;
            const subtitle = isOfficial
              ? (en ? 'Google Cloud Code API' : '官方直通账号池调度')
              : (en ? 'BYOK protocol adapter' : '第三方协议转换接入');
            return {
              key: it.key,
              count: it.count,
              title,
              subtitle,
              searchText: `${title} ${it.key}`.toLowerCase(),
              icon: isOfficial ? (
                <span className="text-[10px] font-bold px-1.5 py-0.5 rounded border studio-badge-active shrink-0">
                  {en ? 'Official' : '官方'}
                </span>
              ) : (
                <Network size={14} className="text-[var(--md-sys-color-primary)]" />
              ),
            };
          }),
        resolvePillLabel: (k) =>
          k === '__official_passthrough__'
            ? (en ? 'Official' : '官方直连')
            : k === '__unknown_provider__'
              ? (en ? 'Unknown' : '未知服务商')
              : k,
      },
      {
        id: 'sessions',
        sidebarIcon: <MessageSquare size={15} />,
        sidebarLabel: en ? 'Sessions' : '关联会话',
        pillDimLabel: en ? 'Session' : '会话',
        headerTitle: en ? 'Conversation Sessions' : '关联会话',
        headerSubtitle: en ? 'Filter logs by workspace session' : '按工作区与会话标题筛选',
        searchPlaceholder: en ? 'Search session or ID...' : '搜索会话标题或 ID...',
        emptyMessage: en ? 'No session records found' : '当前暂无会话记录',
        resolveEntries: (fc) => {
          const mapped = (fc.sessions || []).map((it) => ({
            facet: it,
            meta: resolveSessionPresentation(it, storeSessions, en),
          }));
          mapped.sort((a, b) => {
            if (a.meta.hasTitle !== b.meta.hasTitle) return a.meta.hasTitle ? -1 : 1;
            return b.facet.count - a.facet.count;
          });
          return mapped.map(({ facet, meta }) => ({
            key: facet.key,
            count: facet.count,
            title: meta.title,
            subtitle: meta.subtitle,
            searchText: `${meta.title} ${meta.subtitle} ${facet.key}`.toLowerCase(),
            icon: <MessageSquare size={14} className="text-[var(--md-sys-color-primary)]" />,
          }));
        },
        resolvePillLabel: (k, fc) => {
          const facet = fc?.sessions?.find((item) => item.key === k);
          return resolveSessionPresentation(facet || { key: k, count: 0 }, storeSessions, en).title;
        },
      },
      {
        id: 'statuses',
        sidebarIcon: <Activity size={15} />,
        sidebarLabel: en ? 'Status' : '请求状态',
        pillDimLabel: en ? 'Status' : '状态',
        headerTitle: en ? 'Request Status' : '请求状态',
        headerSubtitle: en ? 'Filter by outcome or retries' : '成功、失败、重试与在途',
        searchPlaceholder: en ? 'Search status...' : '搜索状态...',
        resolveEntries: (fc) =>
          (fc.statuses || []).map((it) => {
            const cfg = STATUS_CONFIG[it.key];
            const title = cfg?.label || it.key;
            return {
              key: it.key,
              count: it.count,
              title,
              subtitle: cfg?.desc,
              searchText: `${title} ${it.key}`.toLowerCase(),
              icon: (
                <span className={clsx('size-2 rounded-full shadow-xs shrink-0', cfg?.dotClass || 'bg-[var(--studio-badge-neutral-dot)]')} />
              ),
            };
          }),
        resolvePillLabel: (k) => STATUS_CONFIG[k]?.label || k,
      },
      {
        id: 'compressionStates',
        sidebarIcon: <Sparkles size={15} />,
        sidebarLabel: s.activityFilterPurpose,
        pillDimLabel: s.activityFilterPurpose,
        headerTitle: s.activityFilterPurpose,
        headerSubtitle: s.activityFilterPurposeDesc,
        searchPlaceholder: s.activityFilterPurposeSearch,
        resolveEntries: (fc) =>
          (fc.compression_states || []).map((it) => {
            const title = purposeLabels[it.key] || it.key;
            return {
              key: it.key,
              count: it.count,
              title,
              searchText: `${title} ${it.key}`.toLowerCase(),
              icon: <Sparkles size={14} className="text-[var(--md-sys-color-primary)]" />,
            };
          }),
        resolvePillLabel: (k) => purposeLabels[k] || k,
      },
    ];
  }, [en, modelConfig, storeSessions, s]);

  const totalActiveCount = useMemo(
    () =>
      FACET_CATEGORIES.reduce((sum, cat) => sum + ((draft[cat.id] as string[])?.length || 0), 0) +
      (draft.onlyAiChat ? 1 : 0),
    [FACET_CATEGORIES, draft],
  );

  const activePills = useMemo(() => {
    const pills: { dim: FilterCategory; dimLabel: string; key: string; label: string }[] = [];
    for (const cat of FACET_CATEGORIES) {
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
  }, [FACET_CATEGORIES, draft, facets]);

  if (!open) return null;

  const currentDescriptor =
    FACET_CATEGORIES.find((cat) => cat.id === activeCategory) || FACET_CATEGORIES[0];

  const renderDetailPanel = () => {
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
  };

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
          <div className="w-52 shrink-0 border-r border-[var(--md-sys-color-outline-variant)]/40 bg-[var(--md-sys-color-surface-container-low)]/30 flex flex-col justify-between p-2">
            <div className="space-y-1">
              {FACET_CATEGORIES.map((cat) => (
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

          <div className="flex-1 flex flex-col p-3 overflow-hidden bg-[var(--md-sys-color-surface)]/40">
            {renderDetailPanel()}
          </div>
        </div>

        {activePills.length > 0 && (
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
        )}
      </div>
    </StudioDialogScaffold>
  );
};
