import type {
  AppConfig,
  ModelCompressionPolicy,
  ModelTokenLimits,
  Provider,
  ProviderModelBinding,
} from '../../types/ipc';

export type {
  AppConfig,
  ModelCompressionPolicy,
  ModelTokenLimits,
  Provider,
  ProviderModelBinding,
};

/** 前端本地协议枚举别名。 */
export type ProviderProtocol =
  | 'openai_chat_completions'
  | 'openai_responses'
  | 'anthropic_messages'
  | 'gemini_generate_content';

/** 模型连通性测试状态类型。 */
export type ModelTestStatusKind = 'SUCCESS' | 'PENDING' | 'ERROR';

/** 单个模型的测试状态。 */
export interface ModelTestStatus {
  bindingId: string;
  status: ModelTestStatusKind;
  latencyMs?: number | null;
  error?: string | null;
  message?: string | null;
  statusCode?: number | null;
  requestedServiceTier?: string | null;
  responseServiceTier?: string | null;
  serviceTierStatus?: string | null;
}

export type ToolTestStatuses = Record<string, ModelTestStatus>;
export type FastTestStatuses = Record<string, ModelTestStatus>;

/** 模型连通性、工具调用或 Fast 档位测试的失败详情。 */
export interface ModelTestFailureDetail {
  bindingId: string;
  modelName: string;
  errorMessage: string;
  statusCode?: number;
  latencyMs?: number;
  isToolTest?: boolean;
  isFastTest?: boolean;
  onRetry?: () => void;
}

/** 官方目录模型条目。 */
export interface OfficialCatalogModel {
  catalogModelId: string;
  runtimeModelId?: string | null;
  providerModelId?: string | null;
  canonicalModelId?: string | null;
  displayName: string;
  providerVendor?: string | null;
  catalogApiProvider?: string | null;
  contextWindow?: number | null;
  maxTokens?: number | null;
  inputTokenLimit?: number | null;
  outputTokenLimit?: number | null;
  supportsVision: boolean;
  supportsTools: boolean;
  supportsReasoning: boolean;
  isRecommended: boolean;
  isDeprecated: boolean;
  replacementCatalogId?: string | null;
  agentSortOrder?: number | null;
  roles: string[];
  tierGroupIds: string[];
  compressionPolicy?: ModelCompressionPolicy | null;
}

/** 官方模型分组内的推理档位变体。 */
export interface OfficialModelVariant {
  label: string;
  model: OfficialCatalogModel;
}

/** 官方模型分组。 */
export interface GroupedOfficialModel {
  baseName: string;
  baseItem: OfficialCatalogModel;
  variants: OfficialModelVariant[];
}

/** 模型元信息。 */
export interface ModelMetaInfo {
  name: string;
  id: string;
  contextLimit?: number | null;
  outputLimit?: number | null;
  roles: string[];
}

/** 品牌标识。 */
export type ModelBrandId = 'GEMINI' | 'CLAUDE' | 'OPENAI' | 'DEEPSEEK' | 'QWEN' | 'CUSTOM';

/** 模型品牌定义（名称 + 主题色变量）。 */
export interface ModelBrandDescriptor {
  id: ModelBrandId;
  brandName: string;
  colorVar: string;
}

/** 通用模型卡片 UI 状态。 */
export interface UniversalModelCardUiState {
  title: string;
  subtitle?: string | null;
  availabilityState?: 'CONGESTED' | 'HIGH_TRAFFIC' | null;
  brand: ModelBrandId;
  isEnabled: boolean;
  onToggleEnabled: () => void;
  onTest?: (() => void) | null;
  onOpenTestFailure?: (() => void) | null;
  onEdit?: (() => void) | null;
  onDelete?: (() => void) | null;
  contextLimitText: string;
  contextTokens?: number | null;
  effectiveContextTokens?: number | null;
  outputLimitText?: string | null;
  supportsVision: boolean;
  supportsTools: boolean;
  supportsReasoning: boolean;
  reasoningVariants: string[];
  showFast?: boolean;
  canToggleFast?: boolean;
  isFastSaving?: boolean;
  onToggleFast?: (() => void) | null;
  isOfficial?: boolean;
  compressionLabel: string;
  isCompressionCustom: boolean;
  onEditCompressionPolicy: () => void;
  onOpenVisionDetail?: (() => void) | null;
  onOpenReasoningDetail?: (() => void) | null;
  onOpenInfoDetail?: (() => void) | null;
}

/** 推理档位。 */
export type ReasoningLevel =
  | 'OFF'
  | 'LOW'
  | 'MEDIUM'
  | 'HIGH'
  | 'X_HIGH'
  | 'MAX'
  | 'ADAPTIVE'
  | 'AUTO';

/** 单个档位的协议映射。 */
export interface ReasoningMapping {
  kind: string;
  value?: unknown;
}

/** 单模型推理配置草稿。 */
export interface ReasoningConfigDraft {
  enabled: boolean;
  levels: ReasoningLevel[];
  customValue?: string | null;
  thinkingBudget?: number | null;
  minThinkingBudget?: number | null;
  mappings: Partial<Record<ReasoningLevel, ReasoningMapping>>;
  configuredSupported?: boolean | null;
  type?: string | null;
}

/** Token 上限来源。 */
export type TokenLimitSourceId = 'catalog' | 'configured' | 'estimated' | 'unknown';

/** 自定义 Provider 编辑器中的单模型配置项。 */
export interface CatalogModelConfig {
  id: string;
  name: string;
  vendor?: string | null;
  inputTokenLimit?: number | null;
  inputTokenLimitSource: TokenLimitSourceId;
  outputTokenLimit?: number | null;
  outputTokenLimitSource: TokenLimitSourceId;
  isVision: boolean;
  /** 本次目录已排除图像输入，或图像是唯一输入，视觉开关不能放宽/清空它。 */
  visionLocked?: boolean;
  inputModalities: string[];
  outputModalities: string[];
  inputMimeTypes: string[];
  roles: string[];
  isImageGeneration: boolean;
  compressionPolicy?: ModelCompressionPolicy | null;
  reasoningMappings: Partial<Record<ReasoningLevel, ReasoningMapping>>;
  isReasoning: boolean;
  reasoningDraft: ReasoningConfigDraft;
  isTools: boolean;
  showFast?: boolean;
  isUnavailable: boolean;
  testStatusText?: string | null;
  isTestSuccess?: boolean;
  isTesting?: boolean;
  testErrorMessage?: string | null;
  testStatusCode?: number | null;
  testLatencyMs?: number | null;
}

/** 模型选择过滤器。 */
export type ModelSelectionFilter = 'ALL' | 'SELECTED' | 'UNSELECTED' | 'INCOMPLETE';

/** 策略输入单位模式。 */
export type PolicyInputMode = 'TOKENS' | 'PERCENT';

/** 策略快捷预设档。 */
export type PolicyPresetTab =
  | 'DEFAULT'
  | 'K256'
  | 'K384'
  | 'K512'
  | 'K640'
  | 'K768'
  | 'K896'
  | 'CUSTOM';

/** 模型服务商 Tab 项。 */
export interface ProviderTabItem {
  id: string;
  title: string;
  iconKind: 'official' | 'provider';
  count: number;
}

/** Provider 预设分类。 */
export type PresetCategory = 'ALL' | 'AGGREGATOR' | 'RECOMMENDED' | 'OFFICIAL' | 'LOCAL_CUSTOM';

/** Provider 预设标签类型。 */
export type PresetTagType = 'OFFICIAL' | 'AGGREGATOR' | 'LOCAL' | 'CUSTOM';

/** Provider 平台预设模板（1:1 对齐 Go `ProviderPresetTemplate`）。 */
export interface PresetProviderTemplate {
  id: string;
  name: string;
  name_en: string;
  protocol: string;
  default_base_url: string;
  description: string;
  description_en: string;
  categories: PresetCategory[];
  placeholder_key: string;
  icon_char: string;
  icon_color: string;
  tag_text: string;
  tag_type: PresetTagType;
  is_custom_card: boolean;
}

/** 压缩策略目标类型（1:1 对齐 Go `CompressionPolicyTargetType`）。 */
export type CompressionPolicyTargetType =
  | 'official_catalog_model'
  | 'provider_model_binding'
  | 'model_route_variant';

/** 追加语义化 token 上限选项。 */
export interface TokenLimitOption {
  limit: number;
  label: string;
}

/** 模型耗时统计条目。 */
export interface ModelLatencyStat {
  modelId: string;
  displayName?: string | null;
  sampleCount: number;
  averageFirstTokenMs: number;
  minFirstTokenMs: number;
  maxFirstTokenMs: number;
  p50FirstTokenMs: number;
  p95FirstTokenMs: number;
  averageDurationMs: number;
  minDurationMs: number;
  maxDurationMs: number;
  p50DurationMs: number;
  p95DurationMs: number;
  averageTps?: number | null;
  minTps?: number | null;
  maxTps?: number | null;
  p50Tps?: number | null;
  throughputSampleCount: number;
  exactP50Tps?: number | null;
  exactSampleCount?: number;
  estimatedP50Tps?: number | null;
  estimatedSampleCount?: number;
  p95MaxChunkGapMs: number;
  totalStallCount: number;
  completedCount: number;
  totalRequests: number;
}
