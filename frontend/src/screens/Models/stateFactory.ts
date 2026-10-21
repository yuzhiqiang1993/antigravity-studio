import type { I18nDictionary } from '../../i18n';
import { resolveModelBrand } from './components/ModelBrand';
import { resolveGroupDefaultPolicy, resolveGroupPolicy, isGroupDisabled, collectGroupCatalogIds } from './grouping';
import { defaultForCustomModel, resolveOfficialContextLimit } from './policyUtils';
import { configuredLevels, levelLabel, REASONING_LEVEL_ORDER } from './reasoningSupport';
import { formatTokenDisplay } from './providerUtils';
import type {
  CompressionPolicyAssignment,
  GroupedOfficialModel,
  ModelCompressionPolicy,
  ModelMetaInfo,
  ModelTestStatus,
  ProviderModelBinding,
  UniversalModelCardUiState,
} from './types';

/**
 * 通用模型卡片状态工厂（1:1 对齐 CMP `UniversalModelCardStateFactory.kt`）。
 *
 * 全部状态派生自真实后端数据：官方分组、压缩策略指派、BYOK 绑定与测试状态，
 * 不引入任何写死的展示值。
 */

/** 官方模型卡片状态入参。 */
export interface OfficialCardStateParams {
  group: GroupedOfficialModel;
  disabledCatalogModelIds: string[];
  compressionPolicyAssignments: CompressionPolicyAssignment[];
  onToggle: () => void;
  onEditPolicy: () => void;
  onOpenVisionDetail: () => void;
  onOpenReasoningDetail: () => void;
  onOpenInfoDetail: () => void;
}

/** 构造官方模型卡片状态（1:1 对齐 CMP `createOfficialCardState`）。 */
export function createOfficialCardState(
  params: OfficialCardStateParams,
  s: I18nDictionary,
): UniversalModelCardUiState {
  const { group, disabledCatalogModelIds, compressionPolicyAssignments } = params;
  const item = group.baseItem;
  const policy = resolveGroupPolicy(group, compressionPolicyAssignments);
  const hasPolicy = policy !== null;

  const compressionLabel = policy
    ? formatTokenDisplay(policy.max_token_limit, s.commonNotSet)
    : s.modelsOfficialDefault;

  const contextText = formatTokenDisplay(
    resolveOfficialContextLimit(item) ?? item.maxTokens ?? null,
    s.commonNotSet,
  );
  const outputText = item.outputTokenLimit
    ? formatTokenDisplay(item.outputTokenLimit, s.commonNotSet)
    : null;

  return {
    title: group.baseName,
    brand: resolveModelBrand(group.baseName),
    isEnabled: !isGroupDisabled(group, disabledCatalogModelIds),
    onToggleEnabled: params.onToggle,
    contextLimitText: contextText,
    outputLimitText: outputText,
    supportsVision: item.supportsVision,
    supportsTools: item.supportsTools,
    supportsReasoning: item.supportsReasoning,
    reasoningVariants: group.variants.map((variant) => variant.label),
    compressionLabel,
    isCompressionCustom: hasPolicy,
    onEditCompressionPolicy: params.onEditPolicy,
    onOpenVisionDetail: params.onOpenVisionDetail,
    onOpenReasoningDetail: params.onOpenReasoningDetail,
    onOpenInfoDetail: params.onOpenInfoDetail,
  };
}

/** 官方分组的元信息（用于「模型规格」弹窗，1:1 对齐 CMP `OfficialModelCardItem`）。 */
export function buildOfficialMetaInfo(group: GroupedOfficialModel): ModelMetaInfo {
  return {
    name: group.baseName,
    id: group.baseItem.catalogModelId,
    contextLimit: group.baseItem.inputTokenLimit ?? group.baseItem.maxTokens ?? null,
    outputLimit: group.baseItem.outputTokenLimit ?? null,
    roles: group.baseItem.roles ?? [],
  };
}

/** 自定义模型卡片状态入参。 */
export interface CustomCardStateParams {
  model: ProviderModelBinding;
  testStatus?: ModelTestStatus | null;
  hasPolicy: boolean;
  policy?: ModelCompressionPolicy | null;
  onEditModel: () => void;
  onDeleteModel: () => void;
  onTestModel: () => void;
  onToggleEnabled: () => void;
  onEditPolicy: () => void;
  onOpenVisionDetail: () => void;
  onOpenReasoningDetail: () => void;
  onOpenInfoDetail: () => void;
}

/** 归一化自定义模型的推理档位标签（1:1 对齐 CMP `createCustomCardState`）。 */
export function resolveCustomReasoningLevels(model: ProviderModelBinding): string[] {
  const rawLevels = configuredLevels(model.capabilities?.reasoning?.levels);
  if (rawLevels.length > 0) {
    return [...rawLevels]
      .sort((a, b) => REASONING_LEVEL_ORDER.indexOf(a) - REASONING_LEVEL_ORDER.indexOf(b))
      .map((level) => levelLabel(level));
  }
  if (model.capabilities?.reasoning?.supported) return ['High', 'Medium', 'Low'];
  return [];
}

/** 构造自定义模型卡片状态（1:1 对齐 CMP `createCustomCardState`）。 */
export function createCustomCardState(
  params: CustomCardStateParams,
  s: I18nDictionary,
): UniversalModelCardUiState {
  const { model } = params;
  const modelTitle = model.display_name?.trim() ? model.display_name : model.provider_model_id;
  const customSubtitle = model.provider_model_id !== modelTitle ? model.provider_model_id : null;
  const reasoningLevels = resolveCustomReasoningLevels(model);

  const contextLimit = model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null;
  const effectivePolicy =
    params.policy ?? defaultForCustomModel(contextLimit, model.token_limits?.output_token_limit ?? null);

  return {
    title: modelTitle,
    subtitle: customSubtitle,
    brand: resolveModelBrand(modelTitle),
    isEnabled: model.enabled,
    onToggleEnabled: params.onToggleEnabled,
    testStatus: params.testStatus ?? null,
    onTest: params.onTestModel,
    onEdit: params.onEditModel,
    onDelete: params.onDeleteModel,
    contextLimitText: formatTokenDisplay(contextLimit, s.commonNotSet),
    outputLimitText: model.token_limits?.output_token_limit
      ? formatTokenDisplay(model.token_limits.output_token_limit, s.commonNotSet)
      : null,
    supportsVision: model.capabilities?.input_modalities?.includes('image') ?? false,
    supportsTools: model.capabilities?.tools ?? false,
    supportsReasoning:
      (model.capabilities?.reasoning?.supported ?? false) || reasoningLevels.length > 0,
    reasoningVariants: reasoningLevels,
    compressionLabel: formatTokenDisplay(effectivePolicy.max_token_limit, s.commonNotSet),
    isCompressionCustom: params.hasPolicy,
    onEditCompressionPolicy: params.onEditPolicy,
    onOpenVisionDetail: params.onOpenVisionDetail,
    onOpenReasoningDetail: params.onOpenReasoningDetail,
    onOpenInfoDetail: params.onOpenInfoDetail,
  };
}

/** 自定义模型的元信息（用于「模型规格」弹窗，1:1 对齐 CMP `CustomProviderView`）。 */
export function buildCustomMetaInfo(model: ProviderModelBinding): ModelMetaInfo {
  return {
    name: model.display_name?.trim() ? model.display_name : model.provider_model_id,
    id: model.provider_model_id,
    contextLimit: model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null,
    outputLimit: model.token_limits?.output_token_limit ?? null,
    roles: model.capabilities?.roles ?? [],
  };
}

/** 官方分组默认策略（用于策略弹窗的「默认」档与可用性判断）。 */
export function officialGroupDefaultPolicy(group: GroupedOfficialModel): ModelCompressionPolicy {
  return resolveGroupDefaultPolicy(group);
}

/** 官方分组的全部目录 id（用于整组启用/停用）。 */
export function officialGroupCatalogIds(group: GroupedOfficialModel): string[] {
  return collectGroupCatalogIds(group);
}
