import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Search,
  RotateCcw,
  Filter,
  Sparkles,
  Laptop,
  Network,
  Activity,
  Terminal,
  Archive,
  X,
} from 'lucide-react';
import { clsx } from 'clsx';
import { StudioApi } from '../../ipc/bindings';
import type { ActivityLogFilter } from '../../mygo';
import { useTranslation } from '../../i18n';
import { StudioDialogScaffold } from '../../components/StudioDialogScaffold';
import { StudioButton } from '../../components/StudioButton';
import { StudioCheckbox } from '../../components/StudioCheckbox';
import { StudioSegmented } from '../../components/StudioSegmented';
import { buildCompressionFilterLabels, resolveActivityEndpoint } from './endpointClassifier';

/**
 * 调用日志多维筛选面板。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/ActivityFilterDialog.kt` 并升级为 Material Design 3 风格：
 * - 外壳接入 StudioDialogScaffold，标准浮岛卡片与毛玻璃景深遮罩；
 * - 顶部增加高频大模型会话推荐开关卡片；
 * - 来源客户端、端点、路由/服务商、请求状态、压缩状态均模块化为统一的轻卡片容器（FacetGroupCard）；
 * - 多选控件全量统一为标准 StudioCheckbox；
 * - 底部主次操作统一为 StudioButton 规范。
 */

export interface ActivityFilterState {
  clients: string[];
  endpoints: string[];
  routes: string[];
  statuses: string[];
  compressionStates: string[];
  onlyAiChat: boolean;
}

export const EMPTY_FILTER: ActivityFilterState = {
  clients: [],
  endpoints: [],
  routes: [],
  statuses: [],
  compressionStates: [],
  onlyAiChat: false,
};

export function isFilterActive(f: ActivityFilterState): boolean {
  return (
    f.clients.length > 0 ||
    f.endpoints.length > 0 ||
    f.routes.length > 0 ||
    f.statuses.length > 0 ||
    f.compressionStates.length > 0 ||
    f.onlyAiChat
  );
}

interface Facets {
  clients: { key: string; count: number }[];
  endpoints: { key: string; count: number }[];
  routes: { key: string; count: number }[];
  statuses: { key: string; count: number }[];
  compression_states: { key: string; count: number }[];
}

/** 端点分类 Tab：全部 / 核心会话(ai_chat+code_assist) / 系统通信(system)。
 *  1:1 对齐 CMP ActivityFilterDialog.selectedCategoryTab。 */
type EndpointCategoryTab = 'all' | 'core' | 'system';

/** 稳定空数组引用，避免 useMemo 依赖每次渲染都变化。 */
const EMPTY_ENDPOINT_FACETS: { key: string; count: number }[] = [];

const STATUS_CONFIG: Record<string, { label: string; dotClass: string }> = {
  success: { label: '成功', dotClass: 'bg-emerald-500' },
  failed: { label: '失败', dotClass: 'bg-rose-500' },
  pending: { label: '请求中', dotClass: 'bg-sky-500 animate-pulse' },
  retried: { label: '有重试', dotClass: 'bg-amber-500' },
};

const SOURCE_LABELS: Record<string, string> = {
  app: 'Antigravity App',
  ide: 'Antigravity IDE',
  cli: 'Antigravity CLI',
  vscode: 'VS Code',
  cursor: 'Cursor',
  windsurf: 'Windsurf',
};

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

interface FacetGroupCardProps {
  title: string;
  icon?: React.ReactNode;
  items: { key: string; count: number }[];
  selected: string[];
  labels?: Record<string, string>;
  statusConfig?: Record<string, { label: string; dotClass: string }>;
  onToggle: (key: string) => void;
  onClear?: () => void;
  searchPlaceholder?: string;
  noMatchLabel?: string;
  clearLabel?: string;
  children?: React.ReactNode;
  minSearchCount?: number;
  maxListHeight?: string;
}

/**
 * 维度筛选轻卡片容器。
 *
 * 规范：
 * 1. 采用 `bg-[var(--md-sys-color-surface-container-low)]/40` 微透底色与细边框；
 * 2. 头部展示图标、分组标题与激活徽标（带快速清除）；
 * 3. 超过指定项数提供嵌入式搜索框；
 * 4. 选项列表统一使用 StudioCheckbox 与整行点击反馈；
 * 5. 选中项置顶，右侧数字使用胶囊徽标包裹。
 */
const FacetGroupCard: React.FC<FacetGroupCardProps> = ({
  title,
  icon,
  items,
  selected,
  labels,
  statusConfig,
  onToggle,
  onClear,
  searchPlaceholder,
  noMatchLabel = '无匹配项',
  clearLabel = '清除',
  children,
  minSearchCount = 6,
  maxListHeight = 'max-h-36',
}) => {
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    const decorated = items.map((it) => {
      const cfg = statusConfig?.[it.key];
      return {
        ...it,
        label: cfg?.label ?? labels?.[it.key] ?? it.key,
        dotClass: cfg?.dotClass,
      };
    });

    const lower = query.trim().toLowerCase();
    const matched = lower
      ? decorated.filter(
          (d) =>
            d.label.toLowerCase().includes(lower) ||
            d.key.toLowerCase().includes(lower)
        )
      : decorated;

    return matched.sort((a, b) => {
      const aSel = selected.includes(a.key);
      const bSel = selected.includes(b.key);
      if (aSel !== bSel) return aSel ? -1 : 1;
      if (a.count !== b.count) return b.count - a.count;
      return a.key.localeCompare(b.key);
    });
  }, [items, selected, labels, statusConfig, query]);

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/50 bg-[var(--md-sys-color-surface-container-low)]/40 p-3 transition-colors">
      {/* 头部：图标 + 标题 + 选中计数 + 清除 */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-1.5 min-w-0">
          {icon && (
            <span className="text-[var(--md-sys-color-primary)] shrink-0 flex items-center">
              {icon}
            </span>
          )}
          <span className="text-xs font-semibold text-[var(--studio-text-primary)] truncate">
            {title}
          </span>
        </div>

        {selected.length > 0 && (
          <div className="flex items-center gap-1.5 shrink-0">
            <span className="flex items-center justify-center min-w-4.5 h-4.5 px-1.5 rounded-full text-[10px] font-bold bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]">
              {selected.length}
            </span>
            {onClear && (
              <button
                type="button"
                onClick={onClear}
                title={clearLabel}
                className="text-[10px] text-[var(--studio-text-muted)] hover:text-[var(--studio-status-destructive,#B91C1C)] transition-colors cursor-pointer px-1 py-0.5 rounded"
              >
                {clearLabel}
              </button>
            )}
          </div>
        )}
      </div>

      {/* 外部附加插槽（如端点 Tab 分段器） */}
      {children}

      {/* 搜索框 */}
      {items.length >= minSearchCount && (
        <div className="relative flex items-center">
          <Search
            size={12}
            className="absolute left-2.5 text-[var(--studio-text-muted)] pointer-events-none"
          />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={searchPlaceholder || `搜索${title}...`}
            className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)]/60 bg-[var(--md-sys-color-surface-container-highest)]/40 pl-7 pr-7 text-xs text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:border-[var(--md-sys-color-primary)] focus:bg-[var(--md-sys-color-surface)] focus:outline-none transition-colors"
          />
          {query.trim().length > 0 && (
            <button
              type="button"
              onClick={() => setQuery('')}
              className="absolute right-2 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
            >
              <X size={12} />
            </button>
          )}
        </div>
      )}

      {/* 候选项列表 */}
      <div
        className={clsx(
          'overflow-y-auto space-y-0.5 pr-1 studio-scrollbar',
          maxListHeight
        )}
      >
        {filtered.length === 0 && (
          <div className="py-3 text-center text-[11px] text-[var(--studio-text-muted)]">
            {noMatchLabel}
          </div>
        )}
        {filtered.map((it) => {
          const checked = selected.includes(it.key);
          return (
            <div
              key={it.key}
              onClick={() => onToggle(it.key)}
              className={clsx(
                'group flex items-center justify-between rounded-lg px-2 py-1.5 cursor-pointer select-none transition-colors',
                checked
                  ? 'bg-[var(--md-sys-color-primary-container)]/30 text-[var(--studio-text-primary)]'
                  : 'hover:bg-black/5 dark:hover:bg-white/5 text-[var(--studio-text-secondary)]'
              )}
            >
              <div className="flex items-center gap-2 min-w-0 flex-1 pr-1">
                <StudioCheckbox
                  checked={checked}
                  onChange={() => onToggle(it.key)}
                  size={14}
                />
                {it.dotClass && (
                  <span
                    className={clsx(
                      'w-1.5 h-1.5 rounded-full shrink-0',
                      it.dotClass
                    )}
                  />
                )}
                <span
                  className={clsx(
                    'text-xs truncate',
                    checked
                      ? 'font-medium text-[var(--studio-text-primary)]'
                      : 'text-[var(--studio-text-secondary)] group-hover:text-[var(--studio-text-primary)]'
                  )}
                  title={it.key}
                >
                  {it.label}
                </span>
              </div>

              <span
                className={clsx(
                  'shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums transition-colors',
                  checked
                    ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] font-semibold'
                    : 'bg-[var(--md-sys-color-surface-container-highest)]/60 text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-primary)]'
                )}
              >
                {it.count}
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
};

export const ActivityFilterDialog: React.FC<ActivityFilterDialogProps> = ({
  open,
  filter,
  query,
  totalCount,
  matchingCount,
  showEndpointsFilter = true,
  onChange,
  onResetAll,
  onDismiss,
}) => {
  const { s, language } = useTranslation();
  const compressionLabels = useMemo(
    () => buildCompressionFilterLabels(language === 'en-US'),
    [language],
  );
  const [facets, setFacets] = useState<Facets | null>(null);
  const [draft, setDraft] = useState<ActivityFilterState>(filter);
  const [endpointTab, setEndpointTab] = useState<EndpointCategoryTab>('all');

  const dialogTitle = (s as any).activityFilterTitle || '日志筛选';
  const matchHint =
    (s as any).activityFilterMatchHint || '命中 $matching / $total 条';
  const resetLabel = (s as any).activityFilterResetAll || (s as any).commonReset || '重置全部';
  const cancelLabel = (s as any).commonCancel || '取消';
  const applyLabel = (s as any).commonApply || '应用筛选';
  const noMatchLabel = (s as any).commonNoMatch || '无匹配项';
  const clearLabel = (s as any).commonClear || '清除';

  useEffect(() => {
    if (!open) return;
    setDraft(filter);
    setFacets(null);
    setEndpointTab('all');
    let cancelled = false;
    StudioApi.getActivityFilterFacets(50, query)
      .then((res) => {
        if (!cancelled && res) setFacets(res as unknown as Facets);
      })
      .catch(() => {
        /* 维度拉取失败时降级为空面板 */
      });
    return () => {
      cancelled = true;
    };
  }, [open, filter, query]);

  const endpointFacets = facets ? facets.endpoints : EMPTY_ENDPOINT_FACETS;

  const endpointItems = useMemo(() => {
    if (endpointTab === 'all') return endpointFacets;
    return endpointFacets.filter((it) => {
      const cat = resolveActivityEndpoint(it.key).category;
      return endpointTab === 'core'
        ? cat === 'ai_chat' || cat === 'code_assist'
        : cat === 'system';
    });
  }, [endpointFacets, endpointTab]);

  const coreEndpointCount = useMemo(
    () =>
      endpointFacets.filter((it) => {
        const cat = resolveActivityEndpoint(it.key).category;
        return cat === 'ai_chat' || cat === 'code_assist';
      }).length,
    [endpointFacets]
  );

  const systemEndpointCount = useMemo(
    () =>
      endpointFacets.filter(
        (it) => resolveActivityEndpoint(it.key).category === 'system'
      ).length,
    [endpointFacets]
  );

  const toggle = useCallback((dim: keyof ActivityFilterState, key: string) => {
    setDraft((prev) => {
      const current = prev[dim] as string[];
      const next = current.includes(key)
        ? current.filter((k) => k !== key)
        : [...current, key];
      return { ...prev, [dim]: next } as ActivityFilterState;
    });
  }, []);

  const clearDimension = useCallback((dim: keyof ActivityFilterState) => {
    setDraft((prev) => ({ ...prev, [dim]: [] } as ActivityFilterState));
  }, []);

  const toggleOnlyAiChat = useCallback(() => {
    setDraft((prev) => ({ ...prev, onlyAiChat: !prev.onlyAiChat }));
  }, []);

  const hasAnyFilter = isFilterActive(draft);

  if (!open) return null;

  return (
    <StudioDialogScaffold
      title={dialogTitle}
      subtitle={matchHint
        .replace('$matching', String(matchingCount))
        .replace('$total', String(totalCount))}
      icon={<Filter size={18} className="text-[var(--md-sys-color-primary)]" />}
      maxWidth={680}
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
            {resetLabel}
          </StudioButton>
          <div className="flex items-center gap-2">
            <StudioButton
              type="button"
              variant="neutral"
              size="sm"
              onClick={onDismiss}
            >
              {cancelLabel}
            </StudioButton>
            <StudioButton
              type="button"
              variant="primary"
              size="sm"
              onClick={() => onChange(draft)}
            >
              {applyLabel}
            </StudioButton>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-3 py-1">
        {/* 顶部高频快速推荐：仅看大模型会话 / 生成 */}
        {showEndpointsFilter && (
          <div
            onClick={toggleOnlyAiChat}
            className={clsx(
              'flex items-center justify-between p-3 rounded-xl border transition-all cursor-pointer select-none',
              draft.onlyAiChat
                ? 'bg-[var(--md-sys-color-primary-container)]/25 border-[var(--md-sys-color-primary)]/50 shadow-2xs'
                : 'bg-[var(--md-sys-color-surface-container-low)]/40 hover:bg-[var(--md-sys-color-surface-container-low)]/70 border-[var(--md-sys-color-outline-variant)]/50'
            )}
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <div
                className={clsx(
                  'flex h-7 w-7 items-center justify-center rounded-lg shrink-0 transition-colors',
                  draft.onlyAiChat
                    ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                    : 'bg-[var(--md-sys-color-surface-container-highest)]/70 text-[var(--studio-text-secondary)]'
                )}
              >
                <Sparkles size={14} />
              </div>
              <div className="flex flex-col min-w-0">
                <span className="text-xs font-semibold text-[var(--studio-text-primary)] leading-tight">
                  {(s as any).activityFilterOnlyAiChat || '仅看核心会话 / 生成'}
                </span>
                <span className="text-[11px] text-[var(--studio-text-muted)] truncate leading-normal">
                  过滤心跳握手与状态探测等辅助端点，仅保留大模型对话与补全记录
                </span>
              </div>
            </div>
            <StudioCheckbox
              checked={draft.onlyAiChat}
              onChange={toggleOnlyAiChat}
              size={16}
            />
          </div>
        )}

        {/* 维度网格：左右双栏平衡排版 */}
        {facets && (
          <div className="grid grid-cols-2 gap-3 items-start">
            {/* 左列：客户端 + 路由/服务商 + 压缩状态 */}
            <div className="flex flex-col gap-3">
              <FacetGroupCard
                title={(s as any).activityFilterClients || '来源客户端'}
                icon={<Laptop size={14} />}
                items={facets.clients}
                selected={draft.clients}
                labels={SOURCE_LABELS}
                onToggle={(k) => toggle('clients', k)}
                onClear={() => clearDimension('clients')}
                searchPlaceholder={(s as any).commonSearch || '搜索客户端...'}
                noMatchLabel={noMatchLabel}
                clearLabel={clearLabel}
                minSearchCount={5}
                maxListHeight="max-h-36"
              />

              <FacetGroupCard
                title={(s as any).activityFilterRoutes || '路由 / 服务商'}
                icon={<Network size={14} />}
                items={facets.routes}
                selected={draft.routes}
                labels={{
                  __official_passthrough__:
                    (s as any).activityPassthrough || '官方直连',
                  __unknown_provider__:
                    (s as any).activityUnknownProvider || '未知服务商',
                }}
                onToggle={(k) => toggle('routes', k)}
                onClear={() => clearDimension('routes')}
                searchPlaceholder={(s as any).commonSearch || '搜索路由 / 服务商...'}
                noMatchLabel={noMatchLabel}
                clearLabel={clearLabel}
                minSearchCount={6}
                maxListHeight="max-h-36"
              />

              <FacetGroupCard
                title={(s as any).activityFilterCompressionStates || '任务与上下文'}
                icon={<Archive size={14} />}
                items={facets.compression_states}
                selected={draft.compressionStates}
                labels={compressionLabels}
                onToggle={(k) => toggle('compressionStates', k)}
                onClear={() => clearDimension('compressionStates')}
                searchPlaceholder={(s as any).commonSearch || (language === 'en-US' ? 'Search tasks & context...' : '搜索任务与上下文...')}
                noMatchLabel={noMatchLabel}
                clearLabel={clearLabel}
                minSearchCount={8}
                maxListHeight="max-h-32"
              />
            </div>

            {/* 右列：端点接口（含分类 Tab） + 请求状态 */}
            <div className="flex flex-col gap-3">
              {showEndpointsFilter && (
                <FacetGroupCard
                  title={(s as any).activityFilterEndpoints || '请求接口'}
                  icon={<Terminal size={14} />}
                  items={endpointItems}
                  selected={draft.endpoints}
                  onToggle={(k) => toggle('endpoints', k)}
                  onClear={() => clearDimension('endpoints')}
                  searchPlaceholder={
                    (s as any).activityFilterEndpointSearch || '搜索接口路径...'
                  }
                  noMatchLabel={noMatchLabel}
                  clearLabel={clearLabel}
                  minSearchCount={5}
                  maxListHeight="max-h-52"
                >
                  <StudioSegmented<EndpointCategoryTab>
                    size="sm"
                    value={endpointTab}
                    onChange={setEndpointTab}
                    options={[
                      {
                        value: 'all',
                        label: (s as any).activityFilterTabAll || '全部',
                        count: endpointFacets.length,
                      },
                      {
                        value: 'core',
                        label: (s as any).activityFilterTabAiChat || '核心会话',
                        count: coreEndpointCount,
                      },
                      {
                        value: 'system',
                        label: (s as any).activityFilterTabSystem || '系统通信',
                        count: systemEndpointCount,
                      },
                    ]}
                  />
                </FacetGroupCard>
              )}

              <FacetGroupCard
                title={(s as any).activityFilterStatuses || '请求状态'}
                icon={<Activity size={14} />}
                items={facets.statuses}
                selected={draft.statuses}
                statusConfig={{
                  success: {
                    label:
                      (s as any).activityFilterSuccess || STATUS_CONFIG.success.label,
                    dotClass: STATUS_CONFIG.success.dotClass,
                  },
                  failed: {
                    label:
                      (s as any).activityFilterFailedStatus ||
                      STATUS_CONFIG.failed.label,
                    dotClass: STATUS_CONFIG.failed.dotClass,
                  },
                  pending: {
                    label:
                      (s as any).activityPending || STATUS_CONFIG.pending.label,
                    dotClass: STATUS_CONFIG.pending.dotClass,
                  },
                  retried: {
                    label:
                      (s as any).activityFilterRetried ||
                      STATUS_CONFIG.retried.label,
                    dotClass: STATUS_CONFIG.retried.dotClass,
                  },
                }}
                onToggle={(k) => toggle('statuses', k)}
                onClear={() => clearDimension('statuses')}
                searchPlaceholder={(s as any).commonSearch || '搜索请求状态...'}
                noMatchLabel={noMatchLabel}
                clearLabel={clearLabel}
                minSearchCount={8}
                maxListHeight="max-h-36"
              />
            </div>
          </div>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
