import { readableModelName, type ModelDisplayNameConfig } from '../model/modelDisplayName.ts';

const DISPLAY_LEVEL_TOKEN = 'extra[ _-]high|x[ _-]?high|thinking|adaptive|medium|auto|custom|default|high|max|low|off|minimal';
const DISPLAY_LEVEL_SUFFIX = new RegExp(` (?:\\((${DISPLAY_LEVEL_TOKEN})\\)|(${DISPLAY_LEVEL_TOKEN}))$`, 'i');

function normalizedTier(tier: string): string {
  return tier.toLowerCase().replace(/^(?:extra|x)[ _-]?high$/, 'x_high');
}

/** 把模型名与推理档位拼合为展示文本 */
export function composeModelLabel(modelName: string, inferenceTier: string): string {
  if (!modelName) return '';
  const tier = normalizedTier(String(inferenceTier ?? '').replace(/推理/g, '').trim());
  const label = REASONING_LEVEL_LABELS[tier];
  return typeof label === 'string' ? formatModelTier(modelName, label) : modelName;
}

/** 推理档位展示标签。 */
export const REASONING_LEVEL_LABELS: Record<string, string> = {
  off: 'Off',
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  x_high: 'X-High',
  max: 'Max',
  adaptive: 'Adaptive',
  auto: 'Auto',
};

/** 去掉展示名末尾的档位后缀。 */
export function stripDisplayLevelSuffix(displayName: string): string {
  let value = String(displayName ?? '').trim();
  for (;;) {
    const stripped = value.replace(DISPLAY_LEVEL_SUFFIX, '').trimEnd();
    if (stripped === value) return value;
    value = stripped;
  }
}

function formatModelTier(name: string, label: string): string {
  const match = DISPLAY_LEVEL_SUFFIX.exec(name);
  if (match && normalizedTier(match[1] ?? match[2]) === normalizedTier(label)) return name;
  if (label === 'Off') return stripDisplayLevelSuffix(name);
  return `${stripDisplayLevelSuffix(name)} (${label})`;
}

export interface ParsedGenerationUsage {
  model_id?: string;
  service_tier?: string;
  input?: number;
  output?: number;
  cache_read?: number;
  cache_write?: number;
  reasoning?: number;
  cache_reported?: boolean;
  reported?: boolean;
  complete?: boolean;
}

export interface ParsedModelIdentity {
  detailed_display_name?: string | null;
  primary_model_id?: string | null;
  display_name?: string | null;
  catalog_model_id?: string | null;
  runtime_model_id?: string | null;
  variant_id?: string | null;
  canonical_model_id?: string | null;
  provider_model_id?: string | null;
  upstream_model_id?: string | null;
  response_model_id?: string | null;
  requested_model_id?: string | null;
  requested_service_tier?: string;
  response_service_tier?: string;
  reasoning_profile?: { level?: string | null } | null;
  generations?: ParsedGenerationUsage[];
}

/** 解析活动日志的 model_identity_json，失败返回 null。 */
export function parseModelIdentity(raw: unknown): ParsedModelIdentity | null {
  if (!raw) return null;
  try {
    const parsed = typeof raw === 'string' ? JSON.parse(raw) : raw;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null;
    const result: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(parsed)) {
      const normalized = key.replace(/[A-Z]/g, (letter) => `_${letter.toLowerCase()}`);
      const keep =
        normalized === 'generations'
          ? Array.isArray(value)
          : normalized === 'reasoning_profile'
            ? typeof value === 'object'
            : typeof value === 'string';
      if (keep) {
        if (key === normalized || !(normalized in result)) result[normalized] = value;
      }
    }
    return result as ParsedModelIdentity;
  } catch {
    return null;
  }
}

/** 由模型身份计算展示名。 */
export function identityDisplayName(
  identity: ParsedModelIdentity | null | undefined,
  config: ModelDisplayNameConfig | null = null,
  fallbackModel = '',
): string {
  const name = resolveCapturedModelName(
    [identity?.detailed_display_name, identity?.display_name],
    [identity?.requested_model_id, identity?.catalog_model_id, identity?.runtime_model_id, identity?.variant_id,
      identity?.primary_model_id, identity?.canonical_model_id, identity?.provider_model_id, identity?.upstream_model_id,
      identity?.response_model_id, fallbackModel], config,
  );
  return composeModelLabel(name, identity?.reasoning_profile?.level ?? '');
}

/** 调用侧身份只取选择的模型及其映射，回包和转发目标有独立的含义。 */
export function requestedModelDisplayName(
  identity: ParsedModelIdentity | null | undefined,
  config: ModelDisplayNameConfig | null = null,
): string {
  return identityDisplayName({ ...identity, upstream_model_id: null, provider_model_id: null, response_model_id: null }, config);
}

interface LogModelFields {
  model_identity_json?: string | null;
  extra_metadata_json?: string | null;
  model_id?: string | null;
}

/** 旧日志的模型字段散落在扩展元数据中，独立身份快照优先。 */
export function resolveLogModelIdentity(
  log: LogModelFields | null,
  extra: unknown = log?.extra_metadata_json,
  snapshot = parseModelIdentity(log?.model_identity_json),
): ParsedModelIdentity {
  return { ...parseModelIdentity(extra), ...snapshot };
}

/** 活动日志优先使用请求当时记录的展示名和实际推理档位。 */
export function resolveLogModelLabel(
  log: LogModelFields | null,
  config: ModelDisplayNameConfig | null = null,
  identity = resolveLogModelIdentity(log),
): string {
  return identityDisplayName(identity, config, log?.model_id ?? '');
}

/** 优先采用捕获名称和可核实的映射，最后才还原已删除的 BYOK 目录别名。 */
export function resolveCapturedModelName(names: unknown[], ids: unknown[], config: ModelDisplayNameConfig | null): string {
  for (const value of names) {
    if (typeof value !== 'string') continue;
    const name = readableModelName('', value, null);
    if (name) return name;
  }
  const candidates = [...ids, ...names].filter((id): id is string => typeof id === 'string' && !!id.trim());
  for (const recoverArchived of [false, true]) {
    for (const id of candidates) {
      const name = readableModelName(id, '', config, recoverArchived);
      if (name) return name;
    }
  }
  return '';
}
