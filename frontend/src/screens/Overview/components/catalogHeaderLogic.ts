import { toFrontendOfficialModel } from '../../../domain/model/catalogModelMapper';
import { groupOfficialModels, isGroupDisabled } from '../../../domain/model/grouping';
import {
  normalizeOfficialCatalogHostType,
  resolveOfficialCatalogHostState,
  type CanonicalOfficialHost,
} from '../../../domain/model/officialHost';
import { resolveOfficialContextLimit } from '../../../domain/model/policyUtils';
import { formatTokenDisplay } from '../../../domain/model/providerUtils';
import type { I18nDictionary } from '../../../i18n';
import { isUpstreamHealthIssue } from '../../../stores/useUpstreamHealthStore';
import type { AccountInfo, AppConfig, HostDetailedStatus } from '../../../types';
import type { OfficialCatalogSnapshot, UpstreamHealthStatus } from '../../../types/ipc';
import { displayMaskedEmail } from '../../../utils/privacy';

type CatalogHeaderConfig = Pick<AppConfig,
  'official_catalog_account_id' | 'official_catalog_host' | 'disabled_official_catalog_model_ids' |
  'providers' | 'provider_model_bindings' | 'model_route_variants'
>;

type CatalogHeaderMode = 'issue' | 'online' | 'disk_cache' | 'unauthenticated' | 'empty';
type CatalogAccountMissingReason = 'not_logged_in' | 'not_imported' | 'missing' | null;

interface CatalogHeaderOfficialItem {
  key: string;
  name: string;
  isDefault: boolean;
  isDisabled: boolean;
  variants: string[];
  contextText: string;
}

interface CatalogHeaderCustomItem {
  key: string;
  name: string;
  providerName: string;
  contextText: string;
}

export interface CatalogHealthCopy {
  isWarning: boolean;
  pillLabel: string;
  pillSub: string;
  title: string;
  desc: string;
}

export interface CatalogHeaderSummary {
  mode: CatalogHeaderMode;
  hasNodeIssue: boolean;
  hostType: CanonicalOfficialHost;
  hostShortName: string;
  hostFullName: string;
  hostVersion: string;
  hostIsManual: boolean;
  hostIsRunning: boolean;
  accountId: string;
  accountEmail: string;
  accountDisplayEmail: string;
  accountIsManual: boolean;
  accountMissingReason: CatalogAccountMissingReason;
  officialItems: CatalogHeaderOfficialItem[];
  activeOfficialCount: number;
  disabledOfficialCount: number;
  customItems: CatalogHeaderCustomItem[];
  fromDiskCache: boolean;
  lastOnlineSyncAt: number;
  outboundEndpoint: string;
}

function resolveOfficialHostLabels(
  hostType: CanonicalOfficialHost,
  s: I18nDictionary,
): { shortName: string; fullName: string } {
  switch (hostType) {
    case 'cli':
      return { shortName: s.modelsOfficialHostCliShort, fullName: s.modelsOfficialHostCli };
    case 'extension':
      return { shortName: s.modelsOfficialHostExtensionShort, fullName: s.modelsOfficialHostExtension };
    case 'ide':
      return { shortName: s.modelsOfficialHostIdeShort, fullName: s.modelsOfficialHostIde };
    case 'app':
    default:
      return { shortName: s.modelsOfficialHostAppShort, fullName: s.modelsOfficialHostApp };
  }
}

export function resolveHealthCopy(
  status: UpstreamHealthStatus,
  s: I18nDictionary,
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string,
): CatalogHealthCopy {
  switch (status.kind) {
    case 'location_unsupported':
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubLocation,
        title: s.upstreamHealthTitleLocation,
        desc: s.upstreamHealthDescLocation,
      };
    case 'proxy_intercepted':
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubIntercepted,
        title: s.upstreamHealthTitleIntercepted,
        desc: s.upstreamHealthDescIntercepted,
      };
    case 'catalog_incomplete': {
      const hasCounts = Boolean(status.expected_model_count && status.observed_model_count);
      return {
        isWarning: true,
        pillLabel: s.upstreamHealthPillCatalogIssue,
        pillSub: hasCounts
          ? t('upstreamHealthSubIncompleteCount', {
              observed: status.observed_model_count ?? 0,
              expected: status.expected_model_count ?? 0,
            })
          : s.upstreamHealthSubIncomplete,
        title: s.upstreamHealthTitleIncomplete,
        desc: hasCounts
          ? t('upstreamHealthDescIncompleteCount', {
              observed: status.observed_model_count ?? 0,
              expected: status.expected_model_count ?? 0,
            })
          : s.upstreamHealthDescIncomplete,
      };
    }
    case 'network_unreachable':
    default:
      return {
        isWarning: false,
        pillLabel: s.upstreamHealthPillNodeIssue,
        pillSub: s.upstreamHealthSubUnreachable,
        title: s.upstreamHealthTitleUnreachable,
        desc: s.upstreamHealthDescUnreachable,
      };
  }
}

export function formatEndpointText(endpoint: string | undefined, s: I18nDictionary): string {
  const trimmed = (endpoint ?? '').trim();
  if (!trimmed || trimmed === 'direct') return s.upstreamHealthEndpointDirect;
  if (trimmed === 'blocked') return s.upstreamHealthEndpointBlocked;
  return trimmed;
}

export function formatCatalogStateText(
  status: UpstreamHealthStatus,
  s: I18nDictionary,
  t: (key: keyof I18nDictionary, params?: Record<string, string | number>) => string,
): string {
  const count = status.cached_model_count ?? 0;
  if (count <= 0) return s.upstreamHealthCatalogEmpty;
  if (status.kind === 'catalog_incomplete') return t('upstreamHealthCatalogShielded', { count });
  if (status.from_disk_cache) return t('upstreamHealthCatalogDiskCache', { count });
  return t('upstreamHealthCatalogCached', { count });
}

export function formatShortSyncClock(timestampMs: number): string {
  if (!Number.isFinite(timestampMs) || timestampMs <= 0) return '';
  const date = new Date(timestampMs);
  if (Number.isNaN(date.getTime())) return '';
  const hh = String(date.getHours()).padStart(2, '0');
  const mm = String(date.getMinutes()).padStart(2, '0');
  return `${hh}:${mm}`;
}

function resolveEnabledCustomModels(config: CatalogHeaderConfig | null | undefined): CatalogHeaderCustomItem[] {
  if (!config) return [];
  const enabledProviders = new Map<string, string>();
  for (const p of config.providers ?? []) {
    if (p.enabled && p.id) enabledProviders.set(p.id, p.name?.trim() || p.id);
  }
  if (enabledProviders.size === 0) return [];

  const bindings = config.provider_model_bindings ?? [];
  const bindingById = new Map(bindings.map((b) => [b.binding_id, b]));
  const variants = config.model_route_variants ?? [];
  const enabledBindingIds = new Set<string>();

  if (variants.length > 0) {
    for (const v of variants) {
      if (v.kind === 'tiered' || !v.enabled || !v.binding_id) continue;
      enabledBindingIds.add(v.binding_id);
    }
  } else {
    for (const b of bindings) {
      if (b.enabled && b.source !== 'official') enabledBindingIds.add(b.binding_id);
    }
  }

  const out: CatalogHeaderCustomItem[] = [];
  for (const bindingId of enabledBindingIds) {
    const binding = bindingById.get(bindingId);
    if (!binding || !binding.enabled || binding.source === 'official') continue;
    const providerName = enabledProviders.get(binding.provider_config_id);
    if (!providerName) continue;
    const ctx = binding.token_limits?.context_window ?? binding.token_limits?.input_token_limit ?? null;
    out.push({
      key: binding.binding_id,
      name: binding.display_name?.trim() || binding.provider_model_id,
      providerName,
      contextText: ctx ? formatTokenDisplay(ctx, '') : '',
    });
  }
  return out;
}

function buildOfficialItems(
  officialCatalog: OfficialCatalogSnapshot | null | undefined,
  disabledIds: string[],
): CatalogHeaderOfficialItem[] {
  if (!officialCatalog?.models?.length) return [];
  const frontendModels = officialCatalog.models.map(toFrontendOfficialModel);
  const grouped = groupOfficialModels(frontendModels);
  const disabled = new Set(disabledIds);
  const defaultId = (officialCatalog.default_agent_model_id ?? '').trim().toLowerCase();

  return grouped.map((group) => {
    const isDefault =
      Boolean(defaultId) &&
      group.variants.some(
        (v) =>
          v.model.catalogModelId.trim().toLowerCase() === defaultId ||
          (v.model.runtimeModelId ?? '').trim().toLowerCase() === defaultId,
      );
    const rawVariants = group.variants.map((v) => v.label);
    const variants =
      rawVariants.length === 1 && (rawVariants[0] === 'Default' || rawVariants[0] === 'Standard')
        ? []
        : rawVariants;
    const ctxLimit = resolveOfficialContextLimit(group.baseItem);
    return {
      key: group.baseItem.catalogModelId,
      name: group.baseName,
      isDefault,
      isDisabled: isGroupDisabled(group, disabled),
      variants,
      contextText: ctxLimit ? formatTokenDisplay(ctxLimit, '') : '',
    };
  });
}

function resolveCatalogAccountInfo(params: {
  config: CatalogHeaderConfig | null | undefined;
  status: UpstreamHealthStatus | null | undefined;
  accounts: readonly AccountInfo[];
  hostType: CanonicalOfficialHost;
  hosts: readonly HostDetailedStatus[];
  isPrivacyMode: boolean;
}) {
  const { config, status, accounts, hostType, hosts, isPrivacyMode } = params;
  const configuredAccountId = (config?.official_catalog_account_id ?? '').trim();
  const accountIsManual = Boolean(configuredAccountId);
  const authoritativeAccountId = (status?.catalog_account_id ?? '').trim() || configuredAccountId;

  let matchedAccount = authoritativeAccountId
    ? accounts.find((acc) => acc.id === authoritativeAccountId)
    : undefined;

  let rawEmail = matchedAccount?.profile?.email?.trim() || (status?.catalog_account_email ?? '').trim();
  if (!rawEmail && !accountIsManual) {
    const hostMatch = hosts.find((h) => normalizeOfficialCatalogHostType(h.type) === hostType);
    rawEmail = hostMatch?.active_email?.trim() || '';
  }
  if (!matchedAccount && rawEmail && !accountIsManual) {
    const lower = rawEmail.toLowerCase();
    matchedAccount = accounts.find((acc) => acc.profile?.email?.trim().toLowerCase() === lower);
  }

  let accountMissingReason: CatalogAccountMissingReason = null;
  if (!matchedAccount) {
    if (accountIsManual) accountMissingReason = 'missing';
    else if (rawEmail) accountMissingReason = 'not_imported';
    else accountMissingReason = 'not_logged_in';
  }

  const finalEmail = matchedAccount?.profile?.email?.trim() || rawEmail;
  return {
    accountId: matchedAccount?.id || '',
    accountEmail: finalEmail,
    accountDisplayEmail: displayMaskedEmail(finalEmail, isPrivacyMode),
    accountIsManual,
    accountMissingReason,
  };
}

export function buildCatalogHeaderSummary(params: {
  status: UpstreamHealthStatus | null | undefined;
  config: CatalogHeaderConfig | null | undefined;
  officialCatalog: OfficialCatalogSnapshot | null | undefined;
  hosts: readonly HostDetailedStatus[];
  accounts: readonly AccountInfo[];
  isPrivacyMode: boolean;
  s: I18nDictionary;
}): CatalogHeaderSummary {
  const { status, config, officialCatalog, hosts, accounts, isPrivacyMode, s } = params;
  const hostResolution = resolveOfficialCatalogHostState(config?.official_catalog_host, hosts);
  const backendHost = normalizeOfficialCatalogHostType(status?.catalog_host);
  const hostType: CanonicalOfficialHost = backendHost || hostResolution.effectiveHost;
  const hostLabels = resolveOfficialHostLabels(hostType, s);
  const matchedHost = hosts.find((h) => normalizeOfficialCatalogHostType(h.type) === hostType);
  const hostIsManual = hostResolution.isManual && hostResolution.effectiveHost === hostType;

  const account = resolveCatalogAccountInfo({ config, status, accounts, hostType, hosts, isPrivacyMode });
  const officialItems = buildOfficialItems(officialCatalog, config?.disabled_official_catalog_model_ids ?? []);
  const activeOfficialCount = officialItems.filter((item) => !item.isDisabled).length;
  const disabledOfficialCount = officialItems.length - activeOfficialCount;
  const customItems = resolveEnabledCustomModels(config);

  const hasNodeIssue = isUpstreamHealthIssue(status);
  const fromDiskCache = Boolean(status?.from_disk_cache);
  const lastOnlineSyncAt =
    status?.catalog_last_online_sync_at && status.catalog_last_online_sync_at > 0
      ? status.catalog_last_online_sync_at
      : !fromDiskCache && officialCatalog?.fetched_at
        ? officialCatalog.fetched_at
        : 0;

  let mode: CatalogHeaderMode = 'online';
  if (hasNodeIssue) mode = 'issue';
  else if (account.accountMissingReason !== null) mode = 'unauthenticated';
  else if (officialItems.length === 0 && customItems.length === 0) mode = 'empty';
  else if (fromDiskCache) mode = 'disk_cache';

  return {
    mode,
    hasNodeIssue,
    hostType,
    hostShortName: hostLabels.shortName,
    hostFullName: hostLabels.fullName,
    hostVersion: matchedHost?.version?.trim() || '',
    hostIsManual,
    hostIsRunning: Boolean(matchedHost?.is_running),
    ...account,
    officialItems,
    activeOfficialCount,
    disabledOfficialCount,
    customItems,
    fromDiskCache,
    lastOnlineSyncAt,
    outboundEndpoint: status?.outbound_endpoint || '',
  };
}
