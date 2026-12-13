import type { I18nDictionary } from '../../../i18n';
import { resolveModelBrand } from '../components/ModelBrand';
import { resolveGroupCatalogPolicy, resolveGroupPolicy, isGroupDisabled, type OfficialPolicyIndex } from '../../../domain/model/grouping';
import { defaultForCustomModel, isSamePolicy, resolveEffectivePolicy, resolveOfficialContextLimit } from '../../../domain/model/policyUtils';
import { configuredLevels, levelLabel, REASONING_LEVEL_ORDER } from './reasoningSupport';
import { formatTokenDisplay } from '../../../domain/model/providerUtils';
import type {
  GroupedOfficialModel,
  ModelCompressionPolicy,
  ModelMetaInfo,
  ProviderModelBinding,
  UniversalModelCardUiState,
} from '../../../domain/model/types';

/**
 * 通用模型卡片状态工厂。
 *
 * 全部状态派生自真实后端数据：官方分组、压缩策略指派与 BYOK 绑定，
 * 不引入任何写死的展示值。
 */

/** 官方模型卡片状态入参。 */
export interface OfficialCardStateParams {
  group: GroupedOfficialModel;
  disabledCatalogModelIds: ReadonlySet<string>;
  policyIndex: OfficialPolicyIndex;
  availabilityState?: 'CONGESTED' | 'HIGH_TRAFFIC' | null;
  onToggle: () => void;
  onEditPolicy: () => void;
  onOpenVisionDetail: () => void;
  onOpenReasoningDetail: () => void;
  onOpenInfoDetail: () => void;
}

/** 构造官方模型卡片状态。 */
export function createOfficialCardState(
  params: OfficialCardStateParams,
  s: I18nDictionary,
): UniversalModelCardUiState {
  const { group, disabledCatalogModelIds, policyIndex } = params;
  const item = group.baseItem;
  const policy = resolveGroupPolicy(group, policyIndex);
  const hasPolicy = policy !== null;
  const officialCatalogPolicy = resolveGroupCatalogPolicy(group);

  const compressionLabel = policy
    ? formatTokenDisplay(policy.max_token_limit, s.commonNotSet)
    : officialCatalogPolicy && officialCatalogPolicy.max_token_limit > 0
      ? `${s.modelsOfficialDefault} · ${formatTokenDisplay(officialCatalogPolicy.max_token_limit, s.commonNotSet)}`
      : s.modelsOfficialDefault;

  const contextLimit = resolveOfficialContextLimit(item);
  const effectiveContextTokens = policy?.max_token_limit ?? officialCatalogPolicy?.max_token_limit ?? contextLimit;
  const contextText = formatTokenDisplay(
    contextLimit,
    s.commonNotSet,
  );
  const outputText = item.outputTokenLimit
    ? formatTokenDisplay(item.outputTokenLimit, s.commonNotSet)
    : null;

  return {
    isOfficial: true,
    title: group.baseName,
    subtitle: item.canonicalModelId || item.providerModelId || null,
    availabilityState: params.availabilityState ?? null,
    brand: resolveModelBrand(group.baseName, {
      vendor: item.providerVendor,
      apiProvider: item.catalogApiProvider,
      modelId: item.canonicalModelId || item.providerModelId || item.runtimeModelId || item.catalogModelId,
    }),
    isEnabled: !isGroupDisabled(group, disabledCatalogModelIds),
    onToggleEnabled: params.onToggle,
    contextLimitText: contextText,
    contextTokens: contextLimit ?? null,
    effectiveContextTokens: effectiveContextTokens ?? null,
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

/** 官方分组的元信息（用于「模型规格」弹窗）。 */
export function buildOfficialMetaInfo(group: GroupedOfficialModel): ModelMetaInfo {
  return {
    name: group.baseName,
    id: group.baseItem.catalogModelId,
    contextLimit: resolveOfficialContextLimit(group.baseItem),
    outputLimit: group.baseItem.outputTokenLimit ?? null,
    roles: group.baseItem.roles ?? [],
  };
}

/** 自定义模型卡片状态入参。 */
export interface CustomCardStateParams {
  model: ProviderModelBinding;
  policy?: ModelCompressionPolicy | null;
  onEditModel: () => void;
  onDeleteModel: () => void;
  onTestModel: () => void;
  onOpenTestFailure?: () => void;
  onToggleEnabled: () => void;
  canToggleFast?: boolean;
  isFastSaving?: boolean;
  onToggleFast?: () => void;
  onEditPolicy: () => void;
  onOpenVisionDetail: () => void;
  onOpenReasoningDetail: () => void;
  onOpenInfoDetail: () => void;
}

/** 归一化自定义模型的推理档位标签。 */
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

/** 构造自定义模型卡片状态。 */
export function createCustomCardState(
  params: CustomCardStateParams,
  s: I18nDictionary,
): UniversalModelCardUiState {
  const { model } = params;
  const modelTitle = model.display_name?.trim() ? model.display_name : model.provider_model_id;
  const customSubtitle = model.provider_model_id !== modelTitle ? model.provider_model_id : null;
  const reasoningLevels = resolveCustomReasoningLevels(model);

  const contextLimit = model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null;
  const output = model.token_limits?.output_token_limit;
  const defaultPolicy = defaultForCustomModel(contextLimit, output);
  const policy = params.policy ?? defaultPolicy;
  const effectivePolicy = contextLimit && policy.enabled
    ? resolveEffectivePolicy(policy, contextLimit, output ?? policy.max_output_tokens) : policy;

  return {
    title: modelTitle,
    subtitle: customSubtitle,
    brand: resolveModelBrand(modelTitle, {
      vendor: model.provider_vendor,
      modelId: model.canonical_model_id || model.provider_model_id,
    }),
    isEnabled: model.enabled,
    onToggleEnabled: params.onToggleEnabled,
    onTest: params.onTestModel,
    onOpenTestFailure: params.onOpenTestFailure,
    onEdit: params.onEditModel,
    onDelete: params.onDeleteModel,
    contextLimitText: formatTokenDisplay(contextLimit, s.commonNotSet),
    contextTokens: contextLimit ?? null,
    effectiveContextTokens: effectivePolicy?.max_token_limit ?? null,
    outputLimitText: model.token_limits?.output_token_limit
      ? formatTokenDisplay(model.token_limits.output_token_limit, s.commonNotSet)
      : null,
    supportsVision: model.capabilities?.input_modalities?.includes('image') ?? false,
    supportsTools: model.capabilities?.tools ?? false,
    showFast: model.show_fast,
    canToggleFast: params.canToggleFast,
    isFastSaving: params.isFastSaving,
    onToggleFast: params.onToggleFast ?? null,
    isOfficial: false,
    supportsReasoning:
      (model.capabilities?.reasoning?.supported ?? false) || reasoningLevels.length > 0,
    reasoningVariants: reasoningLevels,
    compressionLabel: formatTokenDisplay(effectivePolicy?.max_token_limit, s.commonNotSet),
    isCompressionCustom: !isSamePolicy(policy, defaultPolicy),
    onEditCompressionPolicy: params.onEditPolicy,
    onOpenVisionDetail: params.onOpenVisionDetail,
    onOpenReasoningDetail: params.onOpenReasoningDetail,
    onOpenInfoDetail: params.onOpenInfoDetail,
  };
}

/** 自定义模型的元信息（用于「模型规格」弹窗）。 */
export function buildCustomMetaInfo(model: ProviderModelBinding): ModelMetaInfo {
  return {
    name: model.display_name?.trim() ? model.display_name : model.provider_model_id,
    id: model.provider_model_id,
    contextLimit: model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null,
    outputLimit: model.token_limits?.output_token_limit ?? null,
    roles: model.capabilities?.roles ?? [],
  };
}
