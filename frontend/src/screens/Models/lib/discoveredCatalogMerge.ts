import { normalizeLimitSource } from '../../../domain/model/policyUtils';
import {
  parseReasoningLevels,
  REASONING_LEVEL_ORDER,
} from './reasoningSupport';
import type {
  CatalogModelConfig,
  ProviderModelBinding,
  ProviderProtocol,
  ReasoningConfigDraft,
  ReasoningLevel,
  TokenLimitSourceId,
} from '../../../domain/model/types';

/** 远端探测到的模型信息。 */
export interface DiscoveredModelInfo {
  id: string;
  displayName?: string | null;
  display_name?: string | null;
  vendor?: string | null;
  context_window?: number | null;
  max_tokens?: number | null;
  inputTokenLimit?: number | null;
  input_token_limit?: number | null;
  inputTokenLimitSource?: TokenLimitSourceId | null;
  outputTokenLimit?: number | null;
  output_token_limit?: number | null;
  outputTokenLimitSource?: TokenLimitSourceId | null;
  supportsVision?: boolean | null;
  supports_vision?: boolean | null;
  supportsTools?: boolean | null;
  supports_tools?: boolean | null;
  supportsReasoning?: boolean | null;
  supports_reasoning?: boolean | null;
  defaultReasoningLevel?: string | null;
  default_reasoning_level?: string | null;
  supportedReasoningLevels?: string[] | null;
  supported_reasoning_levels?: string[] | null;
  thinkingBudget?: number | null;
  thinking_budget?: number | null;
  minThinkingBudget?: number | null;
  min_thinking_budget?: number | null;
  reasoningMappings?: Record<string, unknown> | null;
  reasoning_mappings?: Record<string, unknown> | null;
  inputModalities?: string[] | null;
  input_modalities?: string[] | null;
  outputModalities?: string[] | null;
  output_modalities?: string[] | null;
  inputMimeTypes?: string[] | null;
  roles?: string[] | null;
  isImageGeneration?: boolean | null;
  compressionPolicy?: ProviderModelBinding['compression_policy'];
}

const DISCOVERED_LEVEL_MAP: Record<string, ReasoningLevel> = {
  low: 'LOW',
  medium: 'MEDIUM',
  high: 'HIGH',
  x_high: 'X_HIGH',
  xhigh: 'X_HIGH',
  max: 'MAX',
  adaptive: 'ADAPTIVE',
};

/** 重新发现时只保护用户明确配置及无法溯源的旧值。 */
export function mergeDiscoveredTokenLimit(
  existingValue: number | null | undefined,
  existingSource: string | null | undefined,
  discoveredValue: number | null | undefined,
): { value: number | null; source: TokenLimitSourceId } {
  const source = normalizeLimitSource(existingSource);
  if (existingValue != null && (source === 'configured' || source === 'unknown')) {
    return { value: existingValue, source };
  }
  if (typeof discoveredValue === 'number' && Number.isFinite(discoveredValue) && discoveredValue > 0) {
    return { value: discoveredValue, source: 'catalog' };
  }
  return { value: existingValue ?? null, source: existingValue != null ? source : 'unknown' };
}

/** 从上游发现的模型信息推导推理草稿与映射表。 */
export function buildDiscoveredReasoningDraft(
  discovered?: DiscoveredModelInfo | null,
  isImageGeneration = false,
): {
  reasoningMappings: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>>;
  reasoningDraft: ReasoningConfigDraft;
} {
  const rawMappings = discovered?.reasoningMappings ?? discovered?.reasoning_mappings ?? null;
  const reasoningMappings = parseReasoningLevels(rawMappings);
  const rawLevels = discovered?.supportedReasoningLevels ?? discovered?.supported_reasoning_levels ?? [];
  const levels = Array.from(
    new Set(
      rawLevels
        .map((raw) => DISCOVERED_LEVEL_MAP[raw.toLowerCase()])
        .filter((level): level is ReasoningLevel => Boolean(level)),
    ),
  ).sort((a, b) => REASONING_LEVEL_ORDER.indexOf(a) - REASONING_LEVEL_ORDER.indexOf(b));

  const thinkingBudget = discovered?.thinkingBudget ?? discovered?.thinking_budget ?? null;
  const minThinkingBudget = discovered?.minThinkingBudget ?? discovered?.min_thinking_budget ?? null;
  const supportsReasoning =
    (discovered?.supportsReasoning ?? discovered?.supports_reasoning ?? false) ||
    levels.length > 0 ||
    thinkingBudget !== null ||
    minThinkingBudget !== null;

  if (supportsReasoning && !isImageGeneration) {
    return {
      reasoningMappings,
      reasoningDraft: {
        enabled: true,
        levels: levels.length > 0 ? levels : ['LOW', 'MEDIUM', 'HIGH'],
        customValue: null,
        thinkingBudget,
        minThinkingBudget,
        mappings: reasoningMappings,
      },
    };
  }

  return {
    reasoningMappings: {},
    reasoningDraft: {
      enabled: false,
      levels: [],
      customValue: null,
      thinkingBudget: null,
      minThinkingBudget: null,
      mappings: {},
    },
  };
}

/** 按协议给出供应商展示名（用于模型卡片副标题）。 */
export function vendorLabelOf(protocol: ProviderProtocol): string {
  switch (protocol) {
    case 'anthropic_messages':
      return 'Anthropic';
    case 'gemini_generate_content':
      return 'Google';
    case 'openai_responses':
    case 'openai_chat_completions':
    default:
      return 'OpenAI';
  }
}

/** 新建手工模型的默认配置。 */
export function createManualCatalogModel(
  id: string,
  name: string,
  vendor: string,
): CatalogModelConfig {
  return {
    id,
    name: name.trim() !== '' ? name.trim() : id,
    vendor: vendor.trim() !== '' ? vendor.trim() : null,
    inputTokenLimit: 131_072,
    inputTokenLimitSource: 'configured',
    outputTokenLimit: 4_096,
    outputTokenLimitSource: 'configured',
    isVision: true,
    inputModalities: ['text', 'image'],
    outputModalities: ['text'],
    inputMimeTypes: ['image/png', 'image/jpeg', 'image/webp'],
    roles: [],
    isImageGeneration: false,
    compressionPolicy: null,
    reasoningMappings: {},
    isReasoning: false,
    reasoningDraft: {
      enabled: false,
      levels: [],
      customValue: null,
      thinkingBudget: null,
      minThinkingBudget: null,
      mappings: {},
    },
    isTools: true,
    isUnavailable: false,
  };
}

export function normalizedModalities(values?: string[] | null): string[] {
  return [...new Set((values ?? []).map((v) => v.trim().toLowerCase()).filter(Boolean))];
}

export function draftInputs(config: CatalogModelConfig): string[] {
  const inputs = normalizedModalities(config.inputModalities);
  if (!inputs.length) inputs.push('text');
  if (config.visionLocked) return inputs;
  if (!config.isVision) return inputs.filter((v) => v !== 'image');
  return inputs.includes('image') ? inputs : [...inputs, 'image'];
}

export function compatibleRoles(roles: string[], outputs: string[], imageGeneration: boolean): string[] {
  if (!outputs.length) return roles.length ? roles : [imageGeneration ? 'image_generation' : 'agent'];
  const compatible = roles.filter((role) =>
    (role !== 'agent' || outputs.includes('text')) && (role !== 'image_generation' || outputs.includes('image')));
  if (compatible.length) return compatible;
  return [...(outputs.includes('text') ? ['agent'] : []), ...(outputs.includes('image') ? ['image_generation'] : [])];
}

function reconcileModalities(reported: string[], configured: string[]): string[] {
  if (!reported.length) return configured;
  const common = configured.filter((v) => reported.includes(v));
  return common.length ? common : reported;
}

function mergeCatalogModalities(item?: DiscoveredModelInfo, prior?: CatalogModelConfig) {
  const reportedInputs = normalizedModalities(item?.input_modalities ?? item?.inputModalities);
  const reportedOutputs = normalizedModalities(item?.output_modalities ?? item?.outputModalities);
  const inputs = reconcileModalities(reportedInputs, prior?.inputModalities.length ? draftInputs(prior) : []);
  const outputs = reconcileModalities(reportedOutputs, normalizedModalities(prior?.outputModalities));
  const roles = compatibleRoles(prior?.roles ?? item?.roles ?? [], outputs, prior?.isImageGeneration ?? !!item?.isImageGeneration);
  const isImageGeneration = roles.includes('image_generation') && !roles.includes('agent');
  const isVision = inputs.length ? inputs.includes('image')
    : (prior?.isVision ?? item?.supports_vision ?? item?.supportsVision ?? !isImageGeneration);
  return {
    inputModalities: inputs.length ? inputs : (isVision ? ['text', 'image'] : ['text']),
    outputModalities: outputs,
    roles, isImageGeneration, isVision,
    visionLocked: (reportedInputs.length > 0 && !reportedInputs.includes('image')) || (inputs.length === 1 && isVision),
  };
}

function mergeSingleDiscoveredModel(
  item: DiscoveredModelInfo,
  prior: CatalogModelConfig | undefined,
  vendor: string,
): CatalogModelConfig {
  const modalities = mergeCatalogModalities(item, prior);
  const discoveredReasoning = buildDiscoveredReasoningDraft(item, modalities.isImageGeneration);
  const discoveredInput = item.input_token_limit ?? item.inputTokenLimit ?? item.context_window ?? null;
  const discoveredOutput = item.output_token_limit ?? item.outputTokenLimit ?? item.max_tokens ?? null;

  if (prior) {
    const input = mergeDiscoveredTokenLimit(prior.inputTokenLimit, prior.inputTokenLimitSource, discoveredInput);
    const output = mergeDiscoveredTokenLimit(prior.outputTokenLimit, prior.outputTokenLimitSource, discoveredOutput);
    const updatedPrior = {
      ...prior,
      ...modalities,
      inputTokenLimit: input.value,
      inputTokenLimitSource: input.source,
      outputTokenLimit: output.value,
      outputTokenLimitSource: output.source,
    };
    const shouldHydrateReasoning =
      (!prior.reasoningDraft.enabled && prior.reasoningDraft.configuredSupported === null && discoveredReasoning.reasoningDraft.enabled) ||
      (prior.reasoningDraft.enabled && prior.reasoningDraft.levels.length === 0 && discoveredReasoning.reasoningDraft.levels.length > 0);
    if (shouldHydrateReasoning) {
      return {
        ...updatedPrior,
        isReasoning: true,
        reasoningMappings: { ...discoveredReasoning.reasoningMappings, ...prior.reasoningMappings },
        reasoningDraft: {
          ...prior.reasoningDraft,
          enabled: true,
          levels: prior.reasoningDraft.levels.length > 0 ? prior.reasoningDraft.levels : discoveredReasoning.reasoningDraft.levels,
          thinkingBudget: prior.reasoningDraft.thinkingBudget ?? discoveredReasoning.reasoningDraft.thinkingBudget,
          minThinkingBudget: prior.reasoningDraft.minThinkingBudget ?? discoveredReasoning.reasoningDraft.minThinkingBudget,
          mappings: { ...discoveredReasoning.reasoningMappings, ...prior.reasoningDraft.mappings },
        },
      };
    }
    return updatedPrior;
  }

  const displayName = (item.display_name ?? item.displayName)?.trim() || item.id;
  const base = createManualCatalogModel(item.id, displayName, item.vendor || vendor);
  const input = mergeDiscoveredTokenLimit(null, null, discoveredInput);
  const output = mergeDiscoveredTokenLimit(null, null, discoveredOutput);
  return {
    ...base,
    ...modalities,
    inputTokenLimit: input.value,
    inputTokenLimitSource: input.source,
    outputTokenLimit: output.value,
    outputTokenLimitSource: output.source,
    isTools: item.supports_tools ?? item.supportsTools ?? (!modalities.isImageGeneration && base.isTools),
    isReasoning: discoveredReasoning.reasoningDraft.enabled,
    reasoningMappings: discoveredReasoning.reasoningMappings,
    reasoningDraft: discoveredReasoning.reasoningDraft,
  };
}

/** 合并上游探测到的模型与编辑器现有模型草稿，保留手工配额与本地模型。 */
export function mergeDiscoveredCatalogModels(
  discovered: DiscoveredModelInfo[],
  existingConfigs: CatalogModelConfig[],
  protocol: ProviderProtocol,
): { models: CatalogModelConfig[]; preservedCount: number } {
  const vendor = vendorLabelOf(protocol);
  const existingById = new Map(existingConfigs.map((config) => [config.id, config]));
  const discoveredModels = discovered.map((item) => {
    const prior = existingById.get(item.id);
    if (prior) existingById.delete(item.id);
    return mergeSingleDiscoveredModel(item, prior, vendor);
  });

  const preservedModels = Array.from(existingById.values());
  return {
    models: [...discoveredModels, ...preservedModels],
    preservedCount: preservedModels.length,
  };
}
