import React, { useMemo } from 'react';
import { Sparkles, Laptop, Network, Activity, Cpu, MessageSquare } from 'lucide-react';
import { clsx } from 'clsx';

import type { I18nDictionary, I18nKey } from '../../../i18n';
import { LANGUAGE_OPTIONS } from '../../../i18n/language';
import { dictionaryFor } from '../../../i18n/lookup';
import { useActivitySessionMetadata } from '../../../hooks/useActivitySessionMaps';
import { useModelFilterConfig } from '../../../hooks/useModelContextSources';
import { HOST_DISPLAY_NAME } from '../../../domain/host/hostIdentity';
import { CLIENT_SOURCE_LABELS } from '../../../domain/activity/clientClassifier';
import { buildCompressionFilterLabels } from '../../../domain/activity/endpointClassifier';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import type { ActivityFilterFacet, ActivityFilterFacets, AppConfig, SessionItem } from '../../../types/ipc';

type ModelFilterConfig = Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings' | 'providers'> | null;

export type Facets = ActivityFilterFacets;

export type FilterCategory = 'clients' | 'models' | 'routes' | 'sessions' | 'statuses' | 'compressionStates';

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

const STATUS_CONFIG: Record<string, { label: I18nKey; desc: I18nKey; dotClass: string }> = {
  success: { label: 'activityFilterSuccess', desc: 'activityFilterSuccessDesc', dotClass: 'bg-[var(--studio-badge-success-dot)]' },
  failed: { label: 'activityFilterFailedStatus', desc: 'activityFilterFailedDesc', dotClass: 'bg-[var(--studio-badge-error-dot)]' },
  pending: { label: 'activityPending', desc: 'activityFilterPendingDesc', dotClass: 'bg-[var(--studio-badge-active-dot)] studio-dot-gentle' },
  retried: { label: 'activityFilterRetried', desc: 'activityFilterRetriedDesc', dotClass: 'bg-[var(--studio-badge-warning-dot)]' },
};

const SOURCE_LABELS: Record<string, { label: string; desc: I18nKey }> = {
  vscode: { label: CLIENT_SOURCE_LABELS.vscode, desc: 'activityFilterExtensionDesc' },
  app: { label: CLIENT_SOURCE_LABELS.app, desc: 'activityFilterAppDesc' },
  ide: { label: CLIENT_SOURCE_LABELS.ide, desc: 'activityFilterIdeDesc' },
  cli: { label: HOST_DISPLAY_NAME.cli, desc: 'activityFilterCliDesc' },
  cursor: { label: CLIENT_SOURCE_LABELS.cursor, desc: 'activityFilterEditorDesc' },
  windsurf: { label: CLIENT_SOURCE_LABELS.windsurf, desc: 'activityFilterEditorDesc' },
};

function getModelFamily(modelId: string, s: I18nDictionary): { name: string; badgeClass: string } {
  const lower = modelId.toLowerCase();
  if (lower.includes('gemini')) {
    return { name: 'Gemini', badgeClass: 'studio-badge-info' };
  }
  if (lower.includes('claude')) {
    return { name: 'Claude', badgeClass: 'studio-badge-warning' };
  }
  if (lower.includes('gpt') || lower.includes('o1') || lower.includes('o3') || lower.includes('o4') || lower.includes('openai')) {
    return { name: 'OpenAI', badgeClass: 'studio-badge-success' };
  }
  if (lower.includes('deepseek')) {
    return { name: 'DeepSeek', badgeClass: 'studio-badge-active' };
  }
  if (lower.includes('glm')) {
    return { name: 'GLM', badgeClass: 'studio-badge-info' };
  }
  if (lower.includes('qwen')) {
    return { name: 'Qwen', badgeClass: 'studio-badge-neutral' };
  }
  return { name: s.activityFilterModel, badgeClass: 'studio-badge-neutral' };
}

/** 深度美化并解析模型选项，彻底消除内部 raw id（如 byok-gemini-4-argon-85033c7b-high）。 */
function resolveModelPresentation(
  rawModelId: string,
  config: ModelFilterConfig,
  s: I18nDictionary,
  capturedLabel = '',
): { displayName: string; family: { name: string; badgeClass: string }; sourceDesc: string } {
  const raw = rawModelId.trim();
  const variant = config?.model_route_variants?.find((item) =>
    [item.catalog_model_id, item.variant_id, item.runtime_model_id].includes(raw),
  );
  const binding = config?.provider_model_bindings?.find((item) =>
    item.binding_id === (variant?.binding_id || raw) || item.provider_model_id === raw,
  );
  const providerName = config?.providers?.find((item) => item.id === binding?.provider_config_id)?.name;
  const name = readableModelName(raw, capturedLabel || variant?.display_name || binding?.display_name || '', config);
  const sourceDesc = providerName ? `${providerName} · BYOK` : /^byok-/i.test(raw) || binding
    ? 'BYOK' : s.activityFilterOfficialChannel;
  return {
    displayName: name || s.modelsUnknownName,
    family: getModelFamily(name, s),
    sourceDesc,
  };
}

/** 深度美化并解析会话选项，优先使用后端或本地真实标题并折叠子代理。 */
function resolveSessionPresentation(
  item: ActivityFilterFacet,
  sessions: ReadonlyMap<string, SessionItem>,
  s: I18nDictionary
): { title: string; subtitle: string; hasTitle: boolean } {
  const found = sessions.get(item.key);
  const title = item.label?.trim() || found?.title?.trim() || '';
  const workspace = found?.workspace_name;

  if (title) {
    return {
      title,
      subtitle: workspace
        ? `${workspace} · ${item.key.slice(0, 8)}...`
        : `${s.activityFilterSession} · ${item.key.slice(0, 12)}...`,
      hasTitle: true,
    };
  }

  const shortId = item.key.slice(0, 8);
  return {
    title: workspace
      ? `${workspace} · ${s.activityFilterSession} (${shortId})`
      : `${s.activityFilterUntitledSession} (${shortId})`,
    subtitle: `ID: ${item.key.slice(0, 18)}...`,
    hasTitle: false,
  };
}

function clientCategory(s: I18nDictionary): FacetCategoryDescriptor {
  return {
    id: 'clients',
    sidebarIcon: <Laptop size={15} />,
    sidebarLabel: s.activityFilterClientTab,
    pillDimLabel: s.activityFilterHost,
    headerTitle: s.activityFilterClientTitle,
    headerSubtitle: s.activityFilterClientHint,
    searchPlaceholder: s.activityFilterClientSearch,
    resolveEntries: (fc) =>
      (fc.clients || []).map((it) => {
        const info = SOURCE_LABELS[it.key];
        const title = info?.label || it.key;
        const subtitle = info?.desc ? s[info.desc] : it.key;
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

function modelCategory(s: I18nDictionary, modelConfig: ModelFilterConfig): FacetCategoryDescriptor {
  return {
    id: 'models',
    sidebarIcon: <Cpu size={15} />,
    sidebarLabel: s.activityFilterModels,
    pillDimLabel: s.activityFilterModel,
    headerTitle: s.activityFilterModels,
    headerSubtitle: s.activityFilterModelHint,
    searchPlaceholder: s.activityFilterModelSearch,
    emptyMessage: s.activityFilterNoModels,
    resolveEntries: (fc) =>
      (fc.models || []).map((it) => {
        const meta = resolveModelPresentation(it.key, modelConfig, s, it.label);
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
    resolvePillLabel: (k, fc) => resolveModelPresentation(k, modelConfig, s, fc?.models?.find((it) => it.key === k)?.label).displayName,
  };
}

function routeCategory(s: I18nDictionary): FacetCategoryDescriptor {
  return {
    id: 'routes',
    sidebarIcon: <Network size={15} />,
    sidebarLabel: s.activityFilterRouteTab,
    pillDimLabel: s.activityFilterProvider,
    headerTitle: s.activityFilterRouteTitle,
    headerSubtitle: s.activityFilterRouteHint,
    searchPlaceholder: s.activityFilterRouteSearch,
    resolveEntries: (fc) =>
      (fc.routes || []).map((it) => {
        const isOfficial = it.key === '__official_passthrough__';
        const title = isOfficial
          ? s.activityFilterGoogleRoute
          : it.key === '__unknown_provider__'
            ? s.activityUnknownProvider
            : it.key;
        const subtitle = isOfficial
          ? s.activityFilterGoogleHint
          : s.activityFilterByokHint;
        return {
          key: it.key,
          count: it.count,
          title,
          subtitle,
          searchText: `${title} ${it.key}`.toLowerCase(),
          icon: isOfficial ? (
            <span className="text-[10px] font-bold px-1.5 py-0.5 rounded border studio-badge-active shrink-0">
              {s.activityFilterOfficial}
            </span>
          ) : (
            <Network size={14} className="text-[var(--md-sys-color-primary)]" />
          ),
        };
      }),
    resolvePillLabel: (k) =>
      k === '__official_passthrough__'
        ? s.activityFilterOfficialDirect
        : k === '__unknown_provider__'
          ? s.activityFilterUnknownRoute
          : k,
  };
}

function sessionCategory(s: I18nDictionary, storeSessions: ReadonlyMap<string, SessionItem>): FacetCategoryDescriptor {
  return {
    id: 'sessions',
    sidebarIcon: <MessageSquare size={15} />,
    sidebarLabel: s.activityFilterSessionTab,
    pillDimLabel: s.activityFilterSession,
    headerTitle: s.activityFilterSessionTitle,
    headerSubtitle: s.activityFilterSessionHint,
    searchPlaceholder: s.activityFilterSessionSearch,
    emptyMessage: s.activityFilterNoSessions,
    resolveEntries: (fc) => {
      const mapped = (fc.sessions || []).map((it) => ({
        facet: it,
        meta: resolveSessionPresentation(it, storeSessions, s),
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
      return resolveSessionPresentation(facet || { key: k, count: 0 }, storeSessions, s).title;
    },
  };
}

export function activityFilterStatusLabel(status: string, s: I18nDictionary): string {
  const key = STATUS_CONFIG[status]?.label;
  return key ? s[key] : status;
}

function statusCategory(s: I18nDictionary): FacetCategoryDescriptor {
  return {
    id: 'statuses',
    sidebarIcon: <Activity size={15} />,
    sidebarLabel: s.activityFilterStatusTab,
    pillDimLabel: s.activityFilterStatus,
    headerTitle: s.activityFilterStatusTitle,
    headerSubtitle: s.activityFilterStatusHint,
    searchPlaceholder: s.activityFilterStatusSearch,
    resolveEntries: (fc) =>
      (fc.statuses || []).map((it) => {
        const cfg = STATUS_CONFIG[it.key];
        // 按状态码或任一已注册语言的显示名搜索，切换语言后旧关键词仍有效。
        const labels = cfg?.label ? LANGUAGE_OPTIONS.map(({ value }) => dictionaryFor(value)[cfg.label]) : [];
        return {
          key: it.key,
          count: it.count,
          title: activityFilterStatusLabel(it.key, s),
          subtitle: cfg?.desc ? s[cfg.desc] : undefined,
          searchText: [...labels, it.key].join(' ').toLowerCase(),
          icon: (
            <span className={clsx('size-2 rounded-full shadow-xs shrink-0', cfg?.dotClass || 'bg-[var(--studio-badge-neutral-dot)]')} />
          ),
        };
      }),
    resolvePillLabel: (k) => activityFilterStatusLabel(k, s),
  };
}

function purposeCategory(language: string, s: I18nDictionary): FacetCategoryDescriptor {
  const purposeLabels = buildCompressionFilterLabels(language);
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

export function useFilterCategories(language: string, s: I18nDictionary) {
  const sessions = useActivitySessionMetadata();
  const storeSessions = useMemo(() => {
    const byId = new Map<string, SessionItem>();
    for (const session of sessions) {
      if (!byId.has(session.id)) byId.set(session.id, session);
    }
    return byId;
  }, [sessions]);
  const modelConfig = useModelFilterConfig();
  return useMemo(() => [
    clientCategory(s),
    modelCategory(s, modelConfig),
    routeCategory(s),
    sessionCategory(s, storeSessions),
    statusCategory(s),
    purposeCategory(language, s),
  ], [language, s, modelConfig, storeSessions]);
}
