import defaults from '../../studioDefaults.json' with { type: 'json' };
import type { CatalogModelConfig, PresetProviderTemplate, ProviderProtocol, TokenLimitOption } from './types';

/** 和后端 CanOfferFast 一致，只判断能否显示选项，服务商仍需支持该档位。 */
export function canOfferFast(protocol: ProviderProtocol, config: CatalogModelConfig): boolean {
  if (protocol !== 'openai_responses' && protocol !== 'openai_chat_completions') return false;
  const id = config.id.replace(/\[\s*\d+(?:\.\d+)?[kmgt]?\s*\]/gi, '').trim();
  return /^(?:models\/)?(?:openai\/)?gpt-[0-9]/i.test(id)
    && !/-(?:audio|realtime|transcribe|tts|image|embeddings?)(?:-|$)/i.test(id)
    && (!config.outputModalities?.length || config.outputModalities.includes('text'))
    && !config.isImageGeneration && (!config.roles?.length || config.roles.includes('agent'));
}

/** 首次发现少量模型时全选。已有选择时始终保留仍存在的项。 */
export const MAX_AUTO_SELECTED_MODELS = 8;

export function isMissingTokenLimit(limit?: number | null): boolean {
  return !limit || limit <= 0;
}

const BINARY_THOUSAND_TOKENS = 1024;
export const BINARY_MILLION_TOKENS = BINARY_THOUSAND_TOKENS ** 2;

/** 自定义上限沿用二进制 K/M 后缀。无单位时只接受整数。 */
export function parseTokenLimit(value: string): number | null {
  const clean = value.trim().toLowerCase().replace(/[,_]/g, '');
  const unit = clean.endsWith('m') ? BINARY_MILLION_TOKENS : clean.endsWith('k') ? BINARY_THOUSAND_TOKENS : null;
  if (!unit) return /^\d+$/.test(clean) ? Number.parseInt(clean, 10) : null;
  const num = Number.parseFloat(clean.slice(0, -1));
  return Number.isFinite(num) ? Math.trunc(num * unit) : null;
}

/** 输入上下文窗口快捷选项。 */
export const INPUT_TOKEN_LIMIT_OPTIONS: TokenLimitOption[] = [
  { limit: 131_072, label: '128K' },
  { limit: 200_000, label: '200K' },
  { limit: 262_144, label: '256K' },
  { limit: 380_928, label: '372K' },
  { limit: 524_288, label: '512K' },
  { limit: BINARY_MILLION_TOKENS, label: '1M' },
  { limit: 2 * BINARY_MILLION_TOKENS, label: '2M' },
];

/** 输出上限快捷选项。 */
export const OUTPUT_TOKEN_LIMIT_OPTIONS: TokenLimitOption[] = [
  { limit: 2_048, label: '2K' },
  { limit: 4_096, label: '4K' },
  { limit: 8_192, label: '8K' },
  { limit: 16_384, label: '16K' },
  { limit: 32_768, label: '32K' },
  { limit: 65_536, label: '64K' },
  { limit: 131_072, label: '128K' },
];

/** 协议展示顺序与标签。 */
export const PROTOCOL_OPTIONS: { protocol: ProviderProtocol; label: string }[] = [
  { protocol: 'openai_chat_completions', label: 'OpenAI · Chat Completions' },
  { protocol: 'openai_responses', label: 'OpenAI · Responses API' },
  { protocol: 'anthropic_messages', label: 'Anthropic · Messages API' },
  { protocol: 'gemini_generate_content', label: 'Google · Gemini generateContent' },
];

/**
 * 格式化 Token 上限展示：
 * 优先命中快捷选项标签，否则按 1M / 1000K / 1024K 逐级降档。
 */
export function formatTokenDisplay(limit?: number | null, notSetText = '--'): string {
  if (limit === undefined || limit === null || limit <= 0) return notSetText;
  const inputHit = INPUT_TOKEN_LIMIT_OPTIONS.find((option) => option.limit === limit);
  if (inputHit) return inputHit.label;
  const outputHit = OUTPUT_TOKEN_LIMIT_OPTIONS.find((option) => option.limit === limit);
  if (outputHit) return outputHit.label;

  if (limit >= 1_000_000 && limit % 1_000_000 === 0) return `${limit / 1_000_000}M`;
  if (limit >= BINARY_MILLION_TOKENS && limit % BINARY_MILLION_TOKENS === 0) return `${limit / BINARY_MILLION_TOKENS}M`;
  if (limit >= 1_000_000) return `${Math.floor(limit / 100_000) / 10}M`;
  if (limit >= 1000 && limit % 1000 === 0) return `${limit / 1000}K`;
  if (limit >= BINARY_THOUSAND_TOKENS && limit % BINARY_THOUSAND_TOKENS === 0) return `${limit / BINARY_THOUSAND_TOKENS}K`;
  if (limit >= 1000) return `${Math.floor(limit / 1000)}K`;
  return String(limit);
}

/** 规范化 Base URL。 */
export function normalizeBaseUrl(url: string): string {
  const trimmed = url.trim();
  if (!trimmed) return '';
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  const hostCandidate = trimmed.split('/')[0].split(':')[0].toLowerCase();
  const scheme = hostCandidate === 'localhost' || hostCandidate === defaults.LoopbackIPv4 || hostCandidate === '::1'
    ? 'http://'
    : 'https://';
  return `${scheme}${trimmed}`;
}

/** 路径中已有 API 版本段（v1 / v1beta / v4 等，可位于中部如 Vertex 的 /v1/publishers/google）时不再追加。 */
function hasApiVersionSegment(base: string): boolean {
  try {
    return new URL(base).pathname.split('/').some((segment) => /^v\d+((alpha|beta)\d*)?$/.test(segment));
  } catch {
    return false;
  }
}

/** 依据 Base URL 与协议推断模型列表 / 生成对话端点。 */
export function suggestedEndpoints(baseUrl: string, protocol: ProviderProtocol): { models: string; generate: string } {
  const normalized = normalizeBaseUrl(baseUrl);
  const base = normalized.replace(/\/+$/, '');
  if (!base) return { models: '', generate: '' };
  const versioned = hasApiVersionSegment(base);

  if (protocol === 'gemini_generate_content') {
    const apiBase = versioned ? base : `${base}/v1beta`;
    return {
      models: `${apiBase}/models`,
      generate: `${apiBase}/models/{model}:generateContent`,
    };
  }

  const apiBase = versioned ? base : `${base}/v1`;
  const generatePath = protocol === 'anthropic_messages'
    ? '/messages'
    : protocol === 'openai_responses'
      ? '/responses'
      : '/chat/completions';
  return {
    models: `${apiBase}/models`,
    generate: `${apiBase}${generatePath}`,
  };
}

const ENDPOINT_PROTOCOLS: ProviderProtocol[] = [
  'openai_chat_completions',
  'openai_responses',
  'anthropic_messages',
  'gemini_generate_content',
];

/** 端点为空或等于任一协议对该 Base URL 的推荐值时视为自动值，可随协议 / Base URL 变化重新推算。 */
export function isSuggestedEndpoint(endpoint: string, baseUrl: string, kind: 'models' | 'generate'): boolean {
  const value = endpoint.trim();
  return value === '' || ENDPOINT_PROTOCOLS.some((protocol) => suggestedEndpoints(baseUrl, protocol)[kind] === value);
}

/**
 * 解析超时文本（秒→毫秒）并按字段下限钳制：
 *   connect   : 默认 30s，下限 1s
 *   streamIdle: 默认 600s，下限 5s
 *   request   : 默认 600s，下限 1s
 * 合法负值/0 会被下限吸收，而不是回落到默认值。
 */
export function resolveTimeoutMs(
  text: string,
  fallbackSeconds: number,
  minSeconds: number
): number {
  const parsed = Number.parseInt(text.trim(), 10);
  const seconds = Number.isFinite(parsed) ? Math.max(parsed, minSeconds) : fallbackSeconds;
  return seconds * 1000;
}

/** 解析最大重试次数并钳制到 0..10（默认 2）。 */
export function resolveMaxRetries(text: string): number {
  const parsed = Number.parseInt(text.trim(), 10);
  if (!Number.isFinite(parsed)) return 2;
  return Math.min(10, Math.max(0, parsed));
}

/** 依据 Base URL 主机名反查命中的预设 id。 */
export function detectPresetId(baseUrl: string, presets: PresetProviderTemplate[]): string | null {
  const host = extractHost(baseUrl);
  if (!host) return null;
  const hit = presets.find((preset) => {
    const presetHost = extractHost(preset.default_base_url);
    return presetHost !== '' && presetHost === host;
  });
  return hit ? hit.id : null;
}

/** 提取 URL 主机名（小写，无协议与路径）。 */
export function extractHost(url: string): string {
  return url
    .trim()
    .split('://')
    .pop()!
    .split('/')[0]
    .toLowerCase();
}

/** 是否为 Vertex AI 地址（Gemini 协议 + aiplatform.googleapis.com 域名）。 */
export function isVertexProvider(baseUrl: string, protocol: ProviderProtocol): boolean {
  return protocol === 'gemini_generate_content' && extractHost(baseUrl).endsWith('aiplatform.googleapis.com');
}

/**
 * 服务账号鉴权下的实际生成端点预览（与后端 `network.VertexProjectURL` 规则一致）：
 * 位置为空按域名推断（默认 global）；global / us / eu 使用全局域名，其余区域切换到 `{region}-aiplatform` 域名。
 */
export function vertexEndpointPreview(baseUrl: string, projectId: string, location: string): string {
  const host = extractHost(baseUrl);
  let loc = location.trim();
  let targetHost = host;
  if (!loc) {
    loc = host.endsWith('-aiplatform.googleapis.com') ? host.replace('-aiplatform.googleapis.com', '') : 'global';
  } else if (['global', 'us', 'eu'].includes(loc)) {
    targetHost = 'aiplatform.googleapis.com';
  } else {
    targetHost = `${loc}-aiplatform.googleapis.com`;
  }
  return `https://${targetHost}/v1/projects/${projectId.trim() || '{project}'}/locations/${loc}/publishers/google/models/{model}:generateContent`;
}

/** 协议说明文案 key。 */
type ProtocolDescriptionKey =
  | 'providerProtocolOpenAIChatDesc'
  | 'providerProtocolAnthropicDesc'
  | 'providerProtocolGeminiDesc'
  | 'providerProtocolOpenAIResponsesDesc';

export function protocolDescriptionKey(protocol: ProviderProtocol): ProtocolDescriptionKey {
  switch (protocol) {
    case 'anthropic_messages':
      return 'providerProtocolAnthropicDesc';
    case 'gemini_generate_content':
      return 'providerProtocolGeminiDesc';
    case 'openai_responses':
      return 'providerProtocolOpenAIResponsesDesc';
    default:
      return 'providerProtocolOpenAIChatDesc';
  }
}

/** 协议短标签（用于卡片与表格的紧凑展示）。 */
export function protocolShortLabel(protocol: string): string {
  return protocol.replace(/_/g, ' ').toUpperCase();
}

/** 生成模型绑定唯一 id。 */
export function createBindingId(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID();
  return `${Date.now().toString(16)}-${Math.random().toString(16).slice(2, 10)}`;
}

/** 千分位数字格式化。 */
export function formatCommaNumber(value: number): string {
  if (!Number.isFinite(value)) return '0';
  const rounded = Math.trunc(value);
  return rounded.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',');
}
