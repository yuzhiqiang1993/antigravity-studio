import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Search,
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
import type { ActivityLogFilter, ActivityFilterFacet, AppConfig, SessionItem } from '../../mygo';
import { useTranslation } from '../../i18n';
import { StudioDialogScaffold } from '../../components/StudioDialogScaffold';
import { StudioButton } from '../../components/StudioButton';
import { StudioCheckbox } from '../../components/StudioCheckbox';
import { useSessionStore } from '../../stores/useSessionStore';
import { useModelStore } from '../../stores/useModelStore';

/**
 * 日志筛选状态模型。
 * 支持 5 大核心维度 + 1 个全局快捷选项：
 * 1. 宿主环境 (clients)
 * 2. AI 模型 (models)
 * 3. 服务商 / 供应商 (routes)
 * 4. 关联会话 (sessions)
 * 5. 请求状态 (statuses)
 * 全局快捷：仅看核心会话 (onlyAiChat)
 */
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

type FilterCategory = 'clients' | 'models' | 'routes' | 'sessions' | 'statuses';

const STATUS_CONFIG: Record<string, { label: string; desc: string; dotClass: string }> = {
  success: { label: '成功', desc: '正常完成', dotClass: 'bg-emerald-500 shadow-emerald-500/40' },
  failed: { label: '失败', desc: '报错或中断', dotClass: 'bg-rose-500 shadow-rose-500/40' },
  pending: { label: '请求中', desc: '正在处理中', dotClass: 'bg-sky-500 animate-pulse shadow-sky-500/40' },
  retried: { label: '有重试', desc: '触发过换号重试', dotClass: 'bg-amber-500 shadow-amber-500/40' },
};

const SOURCE_LABELS: Record<string, { label: string; desc: string }> = {
  vscode: { label: 'VS Code', desc: '插件扩展' },
  app: { label: 'Antigravity App', desc: '独立桌面端' },
  ide: { label: 'Antigravity IDE', desc: '集成开发环境' },
  cli: { label: 'Antigravity CLI', desc: '终端命令行' },
  cursor: { label: 'Cursor', desc: '编辑器接入' },
  windsurf: { label: 'Windsurf', desc: '编辑器接入' },
};

function getModelFamily(modelId: string): { name: string; badgeClass: string } {
  const lower = modelId.toLowerCase();
  if (lower.includes('gemini') || lower.includes('argon')) {
    return { name: 'Gemini', badgeClass: 'bg-blue-500/10 text-blue-700 dark:text-blue-300 border-blue-500/20' };
  }
  if (lower.includes('claude')) {
    return { name: 'Claude', badgeClass: 'bg-amber-500/10 text-amber-700 dark:text-amber-300 border-amber-500/20' };
  }
  if (lower.includes('gpt') || lower.includes('o1') || lower.includes('o3') || lower.includes('o4') || lower.includes('openai')) {
    return { name: 'OpenAI', badgeClass: 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300 border-emerald-500/20' };
  }
  if (lower.includes('deepseek')) {
    return { name: 'DeepSeek', badgeClass: 'bg-indigo-500/10 text-indigo-700 dark:text-indigo-300 border-indigo-500/20' };
  }
  if (lower.includes('glm')) {
    return { name: 'GLM', badgeClass: 'bg-cyan-500/10 text-cyan-700 dark:text-cyan-300 border-cyan-500/20' };
  }
  if (lower.includes('qwen')) {
    return { name: 'Qwen', badgeClass: 'bg-purple-500/10 text-purple-700 dark:text-purple-300 border-purple-500/20' };
  }
  return { name: 'Model', badgeClass: 'bg-slate-500/10 text-slate-700 dark:text-slate-300 border-slate-500/20' };
}

/** 深度美化并解析模型选项，彻底消除内部 raw id（如 byok-gemini-4-argon-85033c7b-high）。 */
export function resolveModelPresentation(
  rawModelId: string,
  config: AppConfig | null,
  en = false
): { displayName: string; family: { name: string; badgeClass: string }; sourceDesc: string } {
  const raw = rawModelId.trim();
  let displayName = '';
  let providerName = '';

  // 1. 优先从配置的反向路由变体反查
  const variant = config?.model_route_variants?.find(
    (v) => v.catalog_model_id === raw || v.variant_id === raw || v.runtime_model_id === raw
  );
  if (variant) {
    displayName = variant.display_name?.trim() || '';
    if (variant.binding_id) {
      const b = config?.provider_model_bindings?.find((item) => item.binding_id === variant.binding_id);
      if (b?.provider_config_id) {
        providerName = config?.providers?.find((p) => p.id === b.provider_config_id)?.name || '';
      }
    }
  }

  // 2. 尝试从服务商绑定中反查
  if (!displayName) {
    const binding = config?.provider_model_bindings?.find(
      (b) => b.binding_id === raw || b.provider_model_id === raw
    );
    if (binding) {
      displayName = binding.display_name?.trim() || '';
      if (binding.provider_config_id) {
        providerName = config?.providers?.find((p) => p.id === binding.provider_config_id)?.name || '';
      }
    }
  }

  // 3. 语法清洗与友好格式化
  if (!displayName) {
    let cleaned = raw;
    // 剥离 byok- 与哈希后缀
    cleaned = cleaned.replace(/^byok-auto-/i, '').replace(/^byok-/i, '');
    cleaned = cleaned.replace(/-[0-9a-fA-F]{8}(-[a-z0-9]+)?$/i, (match, suffix) => suffix || '');

    let tierNote = '';
    if (cleaned.endsWith('-tiered')) {
      cleaned = cleaned.replace(/-tiered$/, '');
      tierNote = en ? ' (Tiered)' : ' (分档)';
    }

    cleaned = cleaned
      .replace(/-high$/i, ' (High)')
      .replace(/-max$/i, ' (Max)')
      .replace(/-medium$/i, ' (Medium)')
      .replace(/-low$/i, ' (Low)');

    // 格式化已知厂商
    cleaned = cleaned
      .replace(/\bgemini\b/gi, 'Gemini')
      .replace(/\bclaude\b/gi, 'Claude')
      .replace(/\bgpt\b/gi, 'GPT')
      .replace(/\bdeepseek\b/gi, 'DeepSeek')
      .replace(/\bglm\b/gi, 'GLM')
      .replace(/\bqwen\b/gi, 'Qwen')
      .replace(/-/g, ' ');

    displayName = cleaned + tierNote;
  }

  const isByok = raw.startsWith('byok-') || Boolean(providerName);
  const sourceDesc = isByok
    ? providerName
      ? `${providerName} · BYOK`
      : 'BYOK 自定义'
    : (en ? 'Official' : '官方通道');

  return {
    displayName,
    family: getModelFamily(raw),
    sourceDesc,
  };
}

/** 深度美化并解析会话选项，优先使用真实标题并折叠子代理 */
export function resolveSessionPresentation(
  item: ActivityFilterFacet,
  sessions: SessionItem[],
  en = false
): { title: string; subtitle: string; hasTitle: boolean } {
  // 1. 优先使用后端回填的真实会话标题
  if (item.label && item.label.trim()) {
    const found = sessions.find((s) => s.id === item.key);
    return {
      title: item.label.trim(),
      subtitle: found?.workspace_name
        ? `${found.workspace_name} · ${item.key.slice(0, 8)}...`
        : `${en ? 'Session' : '会话'} · ${item.key.slice(0, 12)}...`,
      hasTitle: true,
    };
  }

  // 2. 本地 sessionStore 查找
  const found = sessions.find((s) => s.id === item.key);
  if (found && found.title && found.title.trim()) {
    return {
      title: found.title.trim(),
      subtitle: found.workspace_name
        ? `${found.workspace_name} · ${item.key.slice(0, 8)}...`
        : `${en ? 'Session' : '会话'} · ${item.key.slice(0, 12)}...`,
      hasTitle: true,
    };
  }

  // 3. 兜底
  const workspace = found?.workspace_name;
  const shortId = item.key.slice(0, 8);
  const fallbackTitle = workspace
    ? `${workspace} · ${en ? 'Session' : '会话'} (${shortId})`
    : `${en ? 'Session' : '未命名会话'} (${shortId})`;

  return {
    title: fallbackTitle,
    subtitle: `ID: ${item.key.slice(0, 18)}...`,
    hasTitle: false,
  };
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
    // 确保会话数据就绪以补齐标题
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
      .catch(() => {
        /* 降级为空 */
      });
    return () => {
      cancelled = true;
    };
  }, [open, filter, query]);

  const handleSelectCategory = (cat: FilterCategory) => {
    setActiveCategory(cat);
    setCategorySearch('');
  };

  const toggle = useCallback((dim: keyof ActivityFilterState, key: string) => {
    setDraft((prev) => {
      const current = (prev[dim] as string[]) || [];
      const next = current.includes(key)
        ? current.filter((k) => k !== key)
        : [...current, key];
      return { ...prev, [dim]: next } as ActivityFilterState;
    });
  }, []);

  const selectAll = useCallback((dim: keyof ActivityFilterState, keys: string[]) => {
    setDraft((prev) => {
      const current = new Set((prev[dim] as string[]) || []);
      keys.forEach((k) => current.add(k));
      return { ...prev, [dim]: Array.from(current) } as ActivityFilterState;
    });
  }, []);

  const clearDimension = useCallback((dim: keyof ActivityFilterState) => {
    setDraft((prev) => ({ ...prev, [dim]: [] } as ActivityFilterState));
  }, []);

  const toggleOnlyAiChat = useCallback(() => {
    setDraft((prev) => ({ ...prev, onlyAiChat: !prev.onlyAiChat }));
  }, []);

  // 各分类已选项计数
  const clientActiveCount = draft.clients?.length || 0;
  const modelActiveCount = draft.models?.length || 0;
  const routeActiveCount = draft.routes?.length || 0;
  const sessionActiveCount = draft.sessions?.length || 0;
  const statusActiveCount = draft.statuses?.length || 0;

  const totalActiveCount =
    clientActiveCount +
    modelActiveCount +
    routeActiveCount +
    sessionActiveCount +
    statusActiveCount +
    (draft.onlyAiChat ? 1 : 0);

  // 活跃 Filter Pills 汇总
  const activePills = useMemo(() => {
    const pills: { dim: keyof ActivityFilterState; dimLabel: string; key: string; label: string }[] = [];

    draft.clients?.forEach((k) => {
      pills.push({ dim: 'clients', dimLabel: en ? 'Host' : '宿主', key: k, label: SOURCE_LABELS[k]?.label || k });
    });
    draft.models?.forEach((k) => {
      const meta = resolveModelPresentation(k, modelConfig, en);
      pills.push({ dim: 'models', dimLabel: en ? 'Model' : '模型', key: k, label: meta.displayName });
    });
    draft.routes?.forEach((k) => {
      const label =
        k === '__official_passthrough__'
          ? (en ? 'Official' : '官方直连')
          : k === '__unknown_provider__'
            ? (en ? 'Unknown' : '未知服务商')
            : k;
      pills.push({ dim: 'routes', dimLabel: en ? 'Provider' : '服务商', key: k, label });
    });
    draft.sessions?.forEach((k) => {
      const facet = facets?.sessions?.find((s) => s.key === k);
      const meta = resolveSessionPresentation(facet || { key: k, count: 0 }, storeSessions, en);
      pills.push({ dim: 'sessions', dimLabel: en ? 'Session' : '会话', key: k, label: meta.title });
    });
    draft.statuses?.forEach((k) => {
      pills.push({ dim: 'statuses', dimLabel: en ? 'Status' : '状态', key: k, label: STATUS_CONFIG[k]?.label || k });
    });

    return pills;
  }, [draft, en, modelConfig, storeSessions, facets]);

  if (!open) return null;

  // 渲染右侧内容区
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

    switch (activeCategory) {
      case 'clients': {
        const items = facets.clients || [];
        const filtered = items.filter((it) => {
          const info = SOURCE_LABELS[it.key];
          const name = (info?.label || it.key).toLowerCase();
          return !searchLower || name.includes(searchLower) || it.key.toLowerCase().includes(searchLower);
        });

        return (
          <div className="flex-1 flex flex-col overflow-hidden">
            <CategoryHeader
              title={en ? 'Host Environments' : '宿主环境'}
              subtitle={en ? 'Filter by connecting IDE, app, or CLI' : 'IDE、CLI 或独立应用'}
              search={categorySearch}
              onSearchChange={setCategorySearch}
              searchPlaceholder={en ? 'Search host client...' : '搜索客户端...'}
              selectedCount={clientActiveCount}
              totalCount={filtered.length}
              onSelectAll={() => selectAll('clients', filtered.map((i) => i.key))}
              onClear={() => clearDimension('clients')}
            />
            <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
              {filtered.length === 0 ? (
                <EmptyFacetHint />
              ) : (
                filtered.map((it) => {
                  const checked = draft.clients?.includes(it.key) || false;
                  const info = SOURCE_LABELS[it.key];
                  return (
                    <FacetItemRow
                      key={it.key}
                      checked={checked}
                      onToggle={() => toggle('clients', it.key)}
                      icon={<Laptop size={14} className="text-[var(--md-sys-color-primary)]" />}
                      title={info?.label || it.key}
                      subtitle={info?.desc || it.key}
                      count={it.count}
                    />
                  );
                })
              )}
            </div>
          </div>
        );
      }

      case 'models': {
        const items = facets.models || [];
        const mapped = items.map((it) => ({
          facet: it,
          meta: resolveModelPresentation(it.key, modelConfig, en),
        }));

        const filtered = mapped.filter(({ facet, meta }) => {
          const name = meta.displayName.toLowerCase();
          const raw = facet.key.toLowerCase();
          return !searchLower || name.includes(searchLower) || raw.includes(searchLower);
        });

        return (
          <div className="flex-1 flex flex-col overflow-hidden">
            <CategoryHeader
              title={en ? 'AI Models' : 'AI 模型'}
              subtitle={en ? 'Filter by model name' : 'Gemini、Claude、DeepSeek 等'}
              search={categorySearch}
              onSearchChange={setCategorySearch}
              searchPlaceholder={en ? 'Search model...' : '搜索模型...'}
              selectedCount={modelActiveCount}
              totalCount={filtered.length}
              onSelectAll={() => selectAll('models', filtered.map((i) => i.facet.key))}
              onClear={() => clearDimension('models')}
            />
            <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
              {filtered.length === 0 ? (
                <EmptyFacetHint message={en ? 'No model records found' : '当前暂无模型调用记录'} />
              ) : (
                filtered.map(({ facet, meta }) => {
                  const checked = draft.models?.includes(facet.key) || false;
                  return (
                    <FacetItemRow
                      key={facet.key}
                      checked={checked}
                      onToggle={() => toggle('models', facet.key)}
                      icon={
                        <span className={clsx('text-[10px] font-bold px-1.5 py-0.5 rounded border shrink-0', meta.family.badgeClass)}>
                          {meta.family.name}
                        </span>
                      }
                      title={meta.displayName}
                      subtitle={meta.sourceDesc}
                      count={facet.count}
                    />
                  );
                })
              )}
            </div>
          </div>
        );
      }

      case 'routes': {
        const items = facets.routes || [];
        const filtered = items.filter((it) => {
          const name =
            it.key === '__official_passthrough__'
              ? (en ? 'Official Direct' : '官方直连')
              : it.key === '__unknown_provider__'
                ? (en ? 'Unknown' : '未知服务商')
                : it.key;
          return !searchLower || name.toLowerCase().includes(searchLower) || it.key.toLowerCase().includes(searchLower);
        });

        return (
          <div className="flex-1 flex flex-col overflow-hidden">
            <CategoryHeader
              title={en ? 'Providers & Routes' : '服务商 / 供应商'}
              subtitle={en ? 'Official passthrough or BYOK providers' : '官方直连与第三方服务商'}
              search={categorySearch}
              onSearchChange={setCategorySearch}
              searchPlaceholder={en ? 'Search provider...' : '搜索服务商...'}
              selectedCount={routeActiveCount}
              totalCount={filtered.length}
              onSelectAll={() => selectAll('routes', filtered.map((i) => i.key))}
              onClear={() => clearDimension('routes')}
            />
            <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
              {filtered.length === 0 ? (
                <EmptyFacetHint />
              ) : (
                filtered.map((it) => {
                  const checked = draft.routes?.includes(it.key) || false;
                  const isOfficial = it.key === '__official_passthrough__';
                  const title = isOfficial
                    ? (en ? 'Google Official Direct' : 'Google 官方直连')
                    : it.key === '__unknown_provider__'
                      ? (en ? 'Unknown Provider' : '未知服务商')
                      : it.key;
                  const subtitle = isOfficial
                    ? (en ? 'Google Cloud Code API' : '官方直通账号池调度')
                    : (en ? 'BYOK protocol adapter' : '第三方协议转换接入');

                  return (
                    <FacetItemRow
                      key={it.key}
                      checked={checked}
                      onToggle={() => toggle('routes', it.key)}
                      icon={
                        isOfficial ? (
                          <span className="text-[10px] font-bold px-1.5 py-0.5 rounded bg-emerald-500/10 text-emerald-700 dark:text-emerald-300 border border-emerald-500/20 shrink-0">
                            {en ? 'Official' : '官方'}
                          </span>
                        ) : (
                          <Network size={14} className="text-[var(--md-sys-color-primary)]" />
                        )
                      }
                      title={title}
                      subtitle={subtitle}
                      count={it.count}
                    />
                  );
                })
              )}
            </div>
          </div>
        );
      }

      case 'sessions': {
        const items = facets.sessions || [];
        const mapped = items.map((it) => ({
          facet: it,
          meta: resolveSessionPresentation(it, storeSessions, en),
        }));

        // 有真实标题的排在前面，无标题的排在后面
        mapped.sort((a, b) => {
          if (a.meta.hasTitle !== b.meta.hasTitle) return a.meta.hasTitle ? -1 : 1;
          return b.facet.count - a.facet.count;
        });

        const filtered = mapped.filter(({ facet, meta }) => {
          const t = meta.title.toLowerCase();
          const s = meta.subtitle.toLowerCase();
          const k = facet.key.toLowerCase();
          return !searchLower || t.includes(searchLower) || s.includes(searchLower) || k.includes(searchLower);
        });

        return (
          <div className="flex-1 flex flex-col overflow-hidden">
            <CategoryHeader
              title={en ? 'Conversation Sessions' : '关联会话'}
              subtitle={en ? 'Filter logs by workspace session' : '按工作区与会话标题筛选'}
              search={categorySearch}
              onSearchChange={setCategorySearch}
              searchPlaceholder={en ? 'Search session or ID...' : '搜索会话标题或 ID...'}
              selectedCount={sessionActiveCount}
              totalCount={filtered.length}
              onSelectAll={() => selectAll('sessions', filtered.map((i) => i.facet.key))}
              onClear={() => clearDimension('sessions')}
            />
            <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
              {filtered.length === 0 ? (
                <EmptyFacetHint message={en ? 'No session records found' : '当前暂无会话记录'} />
              ) : (
                filtered.map(({ facet, meta }) => {
                  const checked = draft.sessions?.includes(facet.key) || false;
                  return (
                    <FacetItemRow
                      key={facet.key}
                      checked={checked}
                      onToggle={() => toggle('sessions', facet.key)}
                      icon={<MessageSquare size={14} className="text-[var(--md-sys-color-primary)]" />}
                      title={meta.title}
                      subtitle={meta.subtitle}
                      count={facet.count}
                    />
                  );
                })
              )}
            </div>
          </div>
        );
      }

      case 'statuses': {
        const items = facets.statuses || [];
        const filtered = items.filter((it) => {
          const cfg = STATUS_CONFIG[it.key];
          const name = (cfg?.label || it.key).toLowerCase();
          return !searchLower || name.includes(searchLower) || it.key.toLowerCase().includes(searchLower);
        });

        return (
          <div className="flex-1 flex flex-col overflow-hidden">
            <CategoryHeader
              title={en ? 'Request Status' : '请求状态'}
              subtitle={en ? 'Filter by outcome or retries' : '成功、失败、重试与在途'}
              search={categorySearch}
              onSearchChange={setCategorySearch}
              searchPlaceholder={en ? 'Search status...' : '搜索状态...'}
              selectedCount={statusActiveCount}
              totalCount={filtered.length}
              onSelectAll={() => selectAll('statuses', filtered.map((i) => i.key))}
              onClear={() => clearDimension('statuses')}
            />
            <div className="flex-1 overflow-y-auto space-y-1.5 p-1 studio-scrollbar">
              {filtered.length === 0 ? (
                <EmptyFacetHint />
              ) : (
                filtered.map((it) => {
                  const checked = draft.statuses?.includes(it.key) || false;
                  const cfg = STATUS_CONFIG[it.key];
                  return (
                    <FacetItemRow
                      key={it.key}
                      checked={checked}
                      onToggle={() => toggle('statuses', it.key)}
                      icon={
                        <span className={clsx('size-2 rounded-full shadow-xs shrink-0', cfg?.dotClass || 'bg-slate-400')} />
                      }
                      title={cfg?.label || it.key}
                      subtitle={cfg?.desc}
                      count={it.count}
                    />
                  );
                })
              )}
            </div>
          </div>
        );
      }
    }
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
        {/* 双栏工作区 */}
        <div className="h-[480px] flex overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/40 bg-[var(--md-sys-color-surface-container-lowest)]/60 shadow-inner">
          {/* 左侧维度分类导航 */}
          <div className="w-52 shrink-0 border-r border-[var(--md-sys-color-outline-variant)]/40 bg-[var(--md-sys-color-surface-container-low)]/30 flex flex-col justify-between p-2">
            <div className="space-y-1">
              <SidebarTabItem
                active={activeCategory === 'clients'}
                onClick={() => handleSelectCategory('clients')}
                icon={<Laptop size={15} />}
                label={en ? 'Hosts & Clients' : '宿主环境'}
                count={clientActiveCount}
              />
              <SidebarTabItem
                active={activeCategory === 'models'}
                onClick={() => handleSelectCategory('models')}
                icon={<Cpu size={15} />}
                label={en ? 'AI Models' : 'AI 模型'}
                count={modelActiveCount}
              />
              <SidebarTabItem
                active={activeCategory === 'routes'}
                onClick={() => handleSelectCategory('routes')}
                icon={<Network size={15} />}
                label={en ? 'Providers' : '供应商 / 路由'}
                count={routeActiveCount}
              />
              <SidebarTabItem
                active={activeCategory === 'sessions'}
                onClick={() => handleSelectCategory('sessions')}
                icon={<MessageSquare size={15} />}
                label={en ? 'Sessions' : '关联会话'}
                count={sessionActiveCount}
              />
              <SidebarTabItem
                active={activeCategory === 'statuses'}
                onClick={() => handleSelectCategory('statuses')}
                icon={<Activity size={15} />}
                label={en ? 'Status' : '请求状态'}
                count={statusActiveCount}
              />
            </div>

            {/* 底部全局快捷推荐 */}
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

          {/* 右侧详细维度多选面板 */}
          <div className="flex-1 flex flex-col p-3 overflow-hidden bg-[var(--md-sys-color-surface)]/40">
            {renderDetailPanel()}
          </div>
        </div>

        {/* 底部已激活条件汇总胶囊条 */}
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
                  <span className="opacity-60 text-[10px]">{pill.dimLabel}:</span>
                  <span className="max-w-[130px] truncate" title={pill.label}>
                    {pill.label}
                  </span>
                  <button
                    type="button"
                    onClick={() => toggle(pill.dim, pill.key)}
                    className="hover:text-rose-500 cursor-pointer transition-colors"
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

// ---------------- 内部复用视觉组件 ----------------

interface SidebarTabItemProps {
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  count: number;
}

const SidebarTabItem: React.FC<SidebarTabItemProps> = ({ active, onClick, icon, label, count }) => (
  <button
    type="button"
    onClick={onClick}
    className={clsx(
      'w-full flex items-center justify-between p-2.5 rounded-lg text-xs font-medium transition-all cursor-pointer text-left',
      active
        ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)] font-semibold shadow-2xs'
        : 'text-[var(--studio-text-secondary)] hover:bg-black/5 dark:hover:bg-white/5 hover:text-[var(--studio-text-primary)]'
    )}
  >
    <div className="flex items-center gap-2 min-w-0">
      <span className={clsx(active ? 'text-[var(--md-sys-color-primary)]' : 'text-[var(--studio-text-muted)]')}>
        {icon}
      </span>
      <span className="truncate">{label}</span>
    </div>
    {count > 0 && (
      <span
        className={clsx(
          'size-4.5 rounded-full text-[10px] font-bold flex items-center justify-center shrink-0 tabular-nums',
          active
            ? 'bg-[var(--md-sys-color-primary)] text-white'
            : 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
        )}
      >
        {count}
      </span>
    )}
  </button>
);

interface CategoryHeaderProps {
  title: string;
  subtitle: string;
  search: string;
  onSearchChange: (val: string) => void;
  searchPlaceholder: string;
  selectedCount: number;
  totalCount: number;
  onSelectAll: () => void;
  onClear: () => void;
}

const CategoryHeader: React.FC<CategoryHeaderProps> = ({
  title,
  subtitle,
  search,
  onSearchChange,
  searchPlaceholder,
  selectedCount,
  totalCount,
  onSelectAll,
  onClear,
}) => {
  return (
    <div className="space-y-2 pb-2.5 border-b border-[var(--md-sys-color-outline-variant)]/30 mb-2">
      <div className="flex items-center justify-between">
        <div>
          <h4 className="text-xs font-bold text-[var(--studio-text-primary)] leading-tight">{title}</h4>
          <p className="text-[11px] text-[var(--studio-text-muted)] mt-0.5">{subtitle}</p>
        </div>
        <div className="flex items-center gap-2">
          {totalCount > 0 && (
            <button
              type="button"
              onClick={onSelectAll}
              className="text-[11px] text-[var(--md-sys-color-primary)] hover:underline cursor-pointer font-medium"
            >
              全选
            </button>
          )}
          {selectedCount > 0 && (
            <button
              type="button"
              onClick={onClear}
              className="text-[11px] text-[var(--studio-status-destructive,#B91C1C)] hover:underline cursor-pointer font-medium"
            >
              清空本类 ({selectedCount})
            </button>
          )}
        </div>
      </div>

      <div className="relative flex items-center">
        <Search size={13} className="absolute left-2.5 text-[var(--studio-text-muted)] pointer-events-none" />
        <input
          type="text"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder={searchPlaceholder}
          className="h-7 w-full rounded-lg border border-[var(--md-sys-color-outline-variant)]/50 bg-[var(--md-sys-color-surface-container-highest)]/30 pl-8 pr-7 text-xs text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:border-[var(--md-sys-color-primary)] focus:bg-[var(--md-sys-color-surface)] focus:outline-none transition-colors"
        />
        {search.trim().length > 0 && (
          <button
            type="button"
            onClick={() => onSearchChange('')}
            className="absolute right-2 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            <X size={12} />
          </button>
        )}
      </div>
    </div>
  );
};

interface FacetItemRowProps {
  checked: boolean;
  onToggle: () => void;
  icon?: React.ReactNode;
  title: string;
  subtitle?: string;
  count: number;
}

const FacetItemRow: React.FC<FacetItemRowProps> = ({ checked, onToggle, icon, title, subtitle, count }) => {
  return (
    <div
      onClick={onToggle}
      className={clsx(
        'group flex items-center justify-between p-2 rounded-lg cursor-pointer select-none transition-all border',
        checked
          ? 'bg-[var(--md-sys-color-primary-container)]/30 border-[var(--md-sys-color-primary)]/40 text-[var(--studio-text-primary)] shadow-2xs'
          : 'bg-[var(--md-sys-color-surface-container-lowest)]/40 hover:bg-black/5 dark:hover:bg-white/5 border-transparent text-[var(--studio-text-secondary)]'
      )}
    >
      <div className="flex items-center gap-2.5 min-w-0 flex-1 pr-2">
        <StudioCheckbox checked={checked} onChange={onToggle} size={15} />
        {icon && <div className="shrink-0 flex items-center">{icon}</div>}
        <div className="flex flex-col min-w-0">
          <span
            className={clsx(
              'text-xs truncate font-medium',
              checked ? 'text-[var(--studio-text-primary)] font-semibold' : 'group-hover:text-[var(--studio-text-primary)]'
            )}
            title={title}
          >
            {title}
          </span>
          {subtitle && (
            <span className="text-[10.5px] text-[var(--studio-text-muted)] truncate font-mono">
              {subtitle}
            </span>
          )}
        </div>
      </div>

      <span
        className={clsx(
          'shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums transition-colors',
          checked
            ? 'bg-[var(--md-sys-color-primary)] text-white font-bold'
            : 'bg-[var(--md-sys-color-surface-container-highest)]/60 text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-primary)]'
        )}
      >
        {count.toLocaleString()}
      </span>
    </div>
  );
};

const EmptyFacetHint: React.FC<{ message?: string }> = ({ message = '暂无匹配项' }) => (
  <div className="py-8 flex flex-col items-center justify-center text-xs text-[var(--studio-text-muted)] gap-1">
    <span>{message}</span>
  </div>
);
