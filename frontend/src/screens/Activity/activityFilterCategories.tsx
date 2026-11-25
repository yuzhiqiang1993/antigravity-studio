import React, { useMemo } from 'react';
import { Sparkles, Laptop, Network, Activity, Cpu, MessageSquare } from 'lucide-react';
import { clsx } from 'clsx';
import type { ActivityFilterFacet } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { useSessionStore } from '../../stores/useSessionStore';
import { useConfigStore } from '../../stores/useConfigStore';
import { buildCompressionFilterLabels } from '../../domain/activity/endpointClassifier';
import { STATUS_CONFIG, SOURCE_LABELS, resolveModelPresentation, resolveSessionPresentation } from './ActivityFilterParts';
import { type AppConfig, type SessionItem } from '../../types/ipc';

export interface Facets {
  clients: ActivityFilterFacet[];
  endpoints: ActivityFilterFacet[];
  routes: ActivityFilterFacet[];
  statuses: ActivityFilterFacet[];
  compression_states: ActivityFilterFacet[];
  models?: ActivityFilterFacet[];
  sessions?: ActivityFilterFacet[];
}

export type FilterCategory = 'clients' | 'models' | 'routes' | 'sessions' | 'statuses' | 'compressionStates';

interface ResolvedFacetEntry {
  key: string;
  count: number;
  title: string;
  subtitle?: string;
  searchText: string;
  icon: React.ReactNode;
}

export interface FacetCategoryDescriptor {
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

function clientCategory(en: boolean): FacetCategoryDescriptor {
  return {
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
  };
}

function modelCategory(en: boolean, modelConfig: AppConfig | null): FacetCategoryDescriptor {
  return {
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
  };
}

function routeCategory(en: boolean): FacetCategoryDescriptor {
  return {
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
  };
}

function sessionCategory(en: boolean, storeSessions: SessionItem[]): FacetCategoryDescriptor {
  return {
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
  };
}

function statusCategory(en: boolean): FacetCategoryDescriptor {
  return {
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
  };
}

function purposeCategory(en: boolean, s: ReturnType<typeof useTranslation>['s']): FacetCategoryDescriptor {
  const purposeLabels = buildCompressionFilterLabels(en);
  return {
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
  };
}

export function useFilterCategories(en: boolean, s: ReturnType<typeof useTranslation>['s']) {
  const storeSessions = useSessionStore((state) => state.sessions);
  const modelConfig = useConfigStore((state) => state.config);
  return useMemo(() => [
    clientCategory(en),
    modelCategory(en, modelConfig),
    routeCategory(en),
    sessionCategory(en, storeSessions),
    statusCategory(en),
    purposeCategory(en, s),
  ], [en, s, modelConfig, storeSessions]);
}
