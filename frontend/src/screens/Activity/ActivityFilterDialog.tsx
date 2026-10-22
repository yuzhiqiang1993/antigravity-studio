import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Search, RotateCcw, Filter } from 'lucide-react';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { StudioDialogScaffold } from '../../components/StudioDialogScaffold';
import { resolveActivityEndpoint } from './endpointClassifier';

/**
 * 调用日志多维筛选面板。
 *
 * 1:1 对齐 Kotlin `ui/.../screens/ActivityFilterDialog.kt`：
 * clients / endpoints / routes / statuses / compressionStates / onlyAiChat 六个维度，
 * 所有候选项与计数均来自后端真实聚合（ActivityFilterFacets）。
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

const COMPRESSION_LABELS: Record<string, string> = {
  compression_task: '上下文压缩', // 与 i18n activityEndpointCompressionTask 同源
  title_generation: '标题生成',
  terminal_classifier: '终端分类',
  web_search: '联网搜索',
  compressed: '已压缩',
  none: '无压缩',
};

const STATUS_LABELS: Record<string, string> = {
  '2xx': '成功 2xx',
  '4xx': '客户端错误 4xx',
  '5xx': '服务端错误 5xx',
  // 新增虚拟档（1:1 对齐 CMP ActivityStatusKind.PENDING / RETRIED）
  pending: '在途 pending',
  retried: '重试 retried',
};

const SOURCE_LABELS: Record<string, string> = {
  // facets 客户端维度已按 kind 归并（1:1 对齐 CMP ActivityClientKind）：
  // antigravity / app / standalone 等统一归并为 "app" 键。
  app: 'Antigravity 2.0',
  ide: 'Antigravity IDE',
  cli: 'Antigravity CLI',
  vscode: 'VS Code',
  cursor: 'Cursor',
  windsurf: 'Windsurf',
};

interface ActivityFilterDialogProps {
  open: boolean;
  filter: ActivityFilterState;
  totalCount: number;
  matchingCount: number;
  onChange: (next: ActivityFilterState) => void;
  onResetAll: () => void;
  onDismiss: () => void;
}

interface FacetGroupProps {
  title: string;
  items: { key: string; count: number }[];
  selected: string[];
  labels?: Record<string, string>;
  onToggle: (key: string) => void;
  searchLabel?: string;
  noMatchLabel?: string;
}

const FacetGroup: React.FC<FacetGroupProps> = ({
  title,
  items,
  selected,
  labels,
  onToggle,
  searchLabel = '搜索',
  noMatchLabel = '无匹配项',
}) => {
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    // 选中项始终置顶，其后按真实计数降序、键名升序（1:1 对齐 Kotlin orderedRoutes 排序）
    const decorated = items.map((it) => ({
      ...it,
      label: labels?.[it.key] ?? it.key,
    }));
    const lower = query.trim().toLowerCase();
    const matched = lower
      ? decorated.filter((d) => d.label.toLowerCase().includes(lower) || d.key.toLowerCase().includes(lower))
      : decorated;
    return matched.sort((a, b) => {
      const aSel = selected.includes(a.key);
      const bSel = selected.includes(b.key);
      if (aSel !== bSel) return aSel ? -1 : 1;
      if (a.count !== b.count) return b.count - a.count;
      return a.key.localeCompare(b.key);
    });
  }, [items, selected, labels, query]);

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <span className="text-xs font-bold text-slate-800 dark:text-slate-100">{title}</span>
        {selected.length > 0 && (
          <span className="text-[10px] px-1.5 py-0.5 rounded-full bg-sky-50 dark:bg-sky-950/40 text-sky-600 dark:text-sky-400 border border-sky-200/60 dark:border-sky-800/60 font-bold">
            {selected.length}
          </span>
        )}
      </div>

      {items.length > 8 && (
        <div className="relative">
          <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400 dark:text-slate-500" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={`${searchLabel}${title}...`}
            className="w-full pl-7 pr-2 py-1 text-xs border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-800 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 rounded-lg focus:outline-none focus:border-sky-400"
          />
        </div>
      )}

      <div className="max-h-40 overflow-y-auto space-y-0.5 pr-1">
        {filtered.length === 0 && (
          <div className="text-[11px] text-slate-400 dark:text-slate-500 py-2 text-center">{noMatchLabel}</div>
        )}
        {filtered.map((it) => {
          const checked = selected.includes(it.key);
          return (
            <label
              key={it.key}
              className="flex items-center space-x-2 px-2 py-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800/60 cursor-pointer"
            >
              <input
                type="checkbox"
                checked={checked}
                onChange={() => onToggle(it.key)}
                className="w-3.5 h-3.5 rounded border-slate-300 dark:border-slate-600 text-sky-500 cursor-pointer shrink-0"
              />
              <span className="text-xs text-slate-700 dark:text-slate-200 truncate flex-1" title={it.key}>
                {it.label}
              </span>
              <span className="text-[10px] text-slate-400 dark:text-slate-500 font-mono shrink-0">{it.count}</span>
            </label>
          );
        })}
      </div>
    </div>
  );
};

export const ActivityFilterDialog: React.FC<ActivityFilterDialogProps> = ({
  open,
  filter,
  totalCount,
  matchingCount,
  onChange,
  onResetAll,
  onDismiss,
}) => {
  const { s } = useTranslation();
  const [facets, setFacets] = useState<Facets | null>(null);
  const [draft, setDraft] = useState<ActivityFilterState>(filter);
  const [endpointTab, setEndpointTab] = useState<EndpointCategoryTab>('all');

  // 文案统一走 i18n（保留中文兜底，与既有 t('k') || '默认' 风格一致）
  const dialogTitle = (s as any).activityFilterTitle || '日志筛选';
  const matchHint = (s as any).activityFilterMatchHint || '命中 $matching / $total 条';
  const resetLabel = (s as any).commonReset || '重置';
  const cancelLabel = (s as any).commonCancel || '取消';
  const applyLabel = (s as any).commonApply || '应用筛选';
  const searchLabel = (s as any).commonSearch || '搜索';
  const noMatchLabel = (s as any).commonNoMatch || '无匹配项';

  // 打开时同步当前过滤态并拉取真实维度计数
  useEffect(() => {
    if (!open) return;
    setDraft(filter);
    // 重新打开时复位端点分类 Tab（1:1 对齐 CMP resetKey 复位 selectedCategoryTab）
    setEndpointTab('all');
    let cancelled = false;
    StudioApi.getActivityFilterFacets(50)
      .then((res) => {
        if (!cancelled && res) setFacets(res as unknown as Facets);
      })
      .catch(() => {
        /* 维度拉取失败时降级为空面板，不影响其它筛选项 */
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  // 端点维度：按分类 Tab 过滤（1:1 对齐 CMP visibleEndpoints 的 matchesCategory）。
  // 已知典型分类：streamGenerateContent/generateContent→ai_chat，completeCode/inlineCompletion→code_assist，
  // health/fetchAvailableModels/loadCodeAssist/quota 等→system，判定复用 endpointClassifier.resolveActivityEndpoint。
  const endpointFacets = facets ? facets.endpoints : EMPTY_ENDPOINT_FACETS;

  const endpointItems = useMemo(() => {
    if (endpointTab === 'all') return endpointFacets;
    return endpointFacets.filter((it) => {
      const cat = resolveActivityEndpoint(it.key).category;
      return endpointTab === 'core' ? cat === 'ai_chat' || cat === 'code_assist' : cat === 'system';
    });
  }, [endpointFacets, endpointTab]);

  // Tab 徽标计数：核心会话 = ai_chat + code_assist；系统通信 = system（1:1 对齐 CMP aiChat/systemEndpointCount）。
  const coreEndpointCount = useMemo(
    () =>
      endpointFacets.filter((it) => {
        const cat = resolveActivityEndpoint(it.key).category;
        return cat === 'ai_chat' || cat === 'code_assist';
      }).length,
    [endpointFacets]
  );
  const systemEndpointCount = useMemo(
    () => endpointFacets.filter((it) => resolveActivityEndpoint(it.key).category === 'system').length,
    [endpointFacets]
  );

  const toggle = useCallback((dim: keyof ActivityFilterState, key: string) => {
    setDraft((prev) => {
      const current = prev[dim] as string[];
      const next = current.includes(key) ? current.filter((k) => k !== key) : [...current, key];
      return { ...prev, [dim]: next } as ActivityFilterState;
    });
  }, []);

  const toggleOnlyAiChat = useCallback(() => {
    setDraft((prev) => ({ ...prev, onlyAiChat: !prev.onlyAiChat }));
  }, []);

  if (!open) return null;

  return (
    <StudioDialogScaffold
      title={dialogTitle}
      subtitle={matchHint.replace('$matching', String(matchingCount)).replace('$total', String(totalCount))}
      icon={<Filter size={18} className="text-sky-500" />}
      maxWidth={640}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-between">
          <button
            type="button"
            onClick={onResetAll}
            title={resetLabel}
            className="flex items-center space-x-1.5 px-3 py-1.5 text-xs text-[var(--studio-text-secondary,#334155)] hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 dark:hover:bg-white/10 rounded-lg cursor-pointer transition-colors"
          >
            <RotateCcw size={12} />
            <span>{resetLabel}</span>
          </button>
          <div className="flex items-center space-x-2">
            <button
              type="button"
              onClick={onDismiss}
              className="px-4 py-1.5 text-xs font-medium text-[var(--studio-text-secondary,#334155)] border border-[var(--md-sys-color-outline-variant,#CBD5E1)] hover:bg-black/5 dark:hover:bg-white/10 rounded-lg cursor-pointer transition-colors"
            >
              {cancelLabel}
            </button>
            <button
              type="button"
              onClick={() => onChange(draft)}
              className="px-4 py-1.5 text-xs font-semibold text-white bg-sky-600 hover:bg-sky-700 shadow-xs rounded-lg cursor-pointer transition-all"
            >
              {applyLabel}
            </button>
          </div>
        </div>
      }
    >
      <div className="grid grid-cols-2 gap-x-5 gap-y-4 pt-1">
        {facets && (
          <>
            <FacetGroup
              title={(s as any).activityFilterClients || "来源客户端"}
              items={facets.clients}
              selected={draft.clients}
              labels={SOURCE_LABELS}
              onToggle={(k) => toggle('clients', k)}
              searchLabel={searchLabel}
              noMatchLabel={noMatchLabel}
            />
            <div className="space-y-2">
              {/* 端点分类 Tab（1:1 对齐 CMP ActivityFilterDialog.selectedCategoryTab） */}
              <div className="flex items-center gap-1.5 flex-wrap">
                {(
                  [
                    { key: 'all', label: (s as any).activityFilterTabAll || '全部', count: endpointFacets.length },
                    { key: 'core', label: (s as any).activityFilterTabAiChat || '核心会话', count: coreEndpointCount },
                    { key: 'system', label: (s as any).activityFilterTabSystem || '系统通信', count: systemEndpointCount },
                  ] as { key: EndpointCategoryTab; label: string; count: number }[]
                ).map((tab) => {
                  const active = endpointTab === tab.key;
                  return (
                    <button
                      key={tab.key}
                      type="button"
                      onClick={() => setEndpointTab(tab.key)}
                      className={`px-2 py-0.5 text-[11px] rounded-full border cursor-pointer transition-colors ${
                        active
                          ? 'bg-sky-50 text-sky-600 border-sky-200/60 font-bold dark:bg-sky-950 dark:text-sky-300 dark:border-sky-800'
                          : 'bg-slate-50 text-slate-500 border-slate-200/60 hover:bg-slate-100 dark:bg-slate-800 dark:text-slate-400 dark:border-slate-700'
                      }`}
                    >
                      {tab.label} ({tab.count})
                    </button>
                  );
                })}
              </div>

              <FacetGroup
                title={(s as any).activityFilterEndpoints || "端点"}
                items={endpointItems}
                selected={draft.endpoints}
                onToggle={(k) => toggle('endpoints', k)}
                searchLabel={searchLabel}
                noMatchLabel={noMatchLabel}
              />
            </div>
            <FacetGroup
              title={(s as any).activityFilterRoutes || "模型 / 路由"}
              items={facets.routes}
              selected={draft.routes}
              onToggle={(k) => toggle('routes', k)}
              searchLabel={searchLabel}
              noMatchLabel={noMatchLabel}
            />
            <FacetGroup
              title={(s as any).activityFilterStatuses || "状态码"}
              items={facets.statuses}
              selected={draft.statuses}
              labels={{
                ...STATUS_LABELS,
                pending: (s as any).activityFilterStatusPending || STATUS_LABELS.pending,
                retried: (s as any).activityFilterStatusRetried || STATUS_LABELS.retried,
              }}
              onToggle={(k) => toggle('statuses', k)}
              searchLabel={searchLabel}
              noMatchLabel={noMatchLabel}
            />
            <FacetGroup
              title={(s as any).activityFilterCompressionStates || "压缩状态"}
              items={facets.compression_states}
              selected={draft.compressionStates}
              labels={COMPRESSION_LABELS}
              onToggle={(k) => toggle('compressionStates', k)}
              searchLabel={searchLabel}
              noMatchLabel={noMatchLabel}
            />
          </>
        )}

        <div className="space-y-2">
          <span className="text-xs font-bold text-[var(--studio-text-primary,#0F172A)]">{(s as any).activityFilterRequestType || "请求类型"}</span>
          <label className="flex items-center space-x-2 px-2 py-1.5 rounded-lg hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer">
            <input
              type="checkbox"
              checked={draft.onlyAiChat}
              onChange={toggleOnlyAiChat}
              className="w-3.5 h-3.5 rounded border-slate-300 text-sky-500 cursor-pointer"
            />
            <span className="text-xs text-[var(--studio-text-secondary,#334155)]">{(s as any).activityFilterOnlyAiChat || "仅看大模型会话 / 生成"}</span>
          </label>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
