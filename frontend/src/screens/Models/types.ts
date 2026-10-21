import type {
  AppConfig,
  ModelCompressionPolicy,
  ModelTokenLimits,
  Provider,
  ProviderModelBinding,
} from '../../mygo';

export type {
  AppConfig,
  ModelCompressionPolicy,
  ModelTokenLimits,
  Provider,
  ProviderModelBinding,
};

/** 前端本地协议/模态/角色别名：mygo 生成类型不再导出这些枚举。 */
export type ModelModality = 'text' | 'image' | 'audio' | 'video' | 'document';
export type ModelRole = 'agent' | 'image_generation';
export type ProviderProtocol =
  | 'openai_chat_completions'
  | 'openai_responses'
  | 'anthropic_messages'
  | 'gemini_generate_content';

/** 模型连通性测试状态类型（1:1 对齐 CMP `ModelTestStatusKind`）。 */
export type ModelTestStatusKind = 'SUCCESS' | 'PENDING' | 'ERROR';

/** 单个模型的测试状态（1:1 对齐 CMP `ModelTestStatus`）。 */
export interface ModelTestStatus {
  bindingId: string;
  status: ModelTestStatusKind;
  latencyMs?: number | null;
  error?: string | null;
  statusCode?: number | null;
}

/** 官方目录模型条目（1:1 对齐 CMP `OfficialCatalogModel` 的前端消费子集）。 */
export interface OfficialCatalogModel {
  catalogModelId: string;
  runtimeModelId?: string | null;
  providerModelId?: string | null;
  canonicalModelId?: string | null;
  displayName: string;
  providerVendor?: string | null;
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

/** 官方模型分组内的推理档位变体（1:1 对齐 CMP `OfficialModelVariant`）。 */
export interface OfficialModelVariant {
  label: string;
  model: OfficialCatalogModel;
}

/** 官方模型分组（1:1 对齐 CMP `GroupedOfficialModel`）。 */
export interface GroupedOfficialModel {
  baseName: string;
  baseItem: OfficialCatalogModel;
  variants: OfficialModelVariant[];
}

/** 模型元信息（1:1 对齐 CMP `ModelMetaInfo`）。 */
export interface ModelMetaInfo {
  name: string;
  id: string;
  contextLimit?: number | null;
  outputLimit?: number | null;
  roles: string[];
}

/** 品牌标识（1:1 对齐 CMP `ModelBrand` 枚举 id）。 */
export type ModelBrandId = 'GEMINI' | 'CLAUDE' | 'OPENAI' | 'DEEPSEEK' | 'QWEN' | 'CUSTOM';

/** 模型品牌定义（名称 + 主题色变量）。 */
export interface ModelBrandDescriptor {
  id: ModelBrandId;
  brandName: string;
  colorVar: string;
}

/** 通用模型卡片 UI 状态（1:1 对齐 CMP `UniversalModelCardUiState`）。 */
export interface UniversalModelCardUiState {
  title: string;
  subtitle?: string | null;
  brand: ModelBrandId;
  isEnabled: boolean;
  onToggleEnabled: () => void;
  testStatus?: ModelTestStatus | null;
  onTest?: (() => void) | null;
  onEdit?: (() => void) | null;
  onDelete?: (() => void) | null;
  contextLimitText: string;
  outputLimitText?: string | null;
  supportsVision: boolean;
  supportsTools: boolean;
  supportsReasoning: boolean;
  reasoningVariants: string[];
  compressionLabel: string;
  isCompressionCustom: boolean;
  onEditCompressionPolicy: () => void;
  onOpenVisionDetail?: (() => void) | null;
  onOpenReasoningDetail?: (() => void) | null;
  onOpenInfoDetail?: (() => void) | null;
}

/** 推理档位（1:1 对齐 CMP `ReasoningLevel`）。 */
export type ReasoningLevel =
  | 'OFF'
  | 'LOW'
  | 'MEDIUM'
  | 'HIGH'
  | 'X_HIGH'
  | 'MAX'
  | 'ADAPTIVE'
  | 'AUTO';

/** 单个档位的协议映射（1:1 对齐 CMP `ReasoningMapping`）。 */
export interface ReasoningMapping {
  kind: string;
  value?: unknown;
}

/** 单模型推理配置草稿（1:1 对齐 CMP `ReasoningConfigDraft`）。 */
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

/** Token 上限来源（1:1 对齐 CMP `TokenLimitSource`）。 */
export type TokenLimitSourceId = 'catalog' | 'configured' | 'estimated' | 'unknown';

/** 自定义 Provider 编辑器中的单模型配置项（1:1 对齐 CMP `CatalogModelConfig`）。 */
export interface CatalogModelConfig {
  id: string;
  name: string;
  vendor?: string | null;
  inputTokenLimit?: number | null;
  inputTokenLimitSource: TokenLimitSourceId;
  outputTokenLimit?: number | null;
  outputTokenLimitSource: TokenLimitSourceId;
  isVision: boolean;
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
  isUnavailable: boolean;
  testStatusText?: string | null;
  isTestSuccess?: boolean;
  isTesting?: boolean;
  testErrorMessage?: string | null;
  testStatusCode?: number | null;
  testLatencyMs?: number | null;
}

/** Provider 编辑器步骤（1:1 对齐 CMP `ProviderEditStep`）。 */
export type ProviderEditStep = 'SELECT_PRESET' | 'CONFIG_CONNECTION' | 'SELECT_MODELS';

/** 模型选择过滤器（1:1 对齐 CMP `ModelSelectionFilter`）。 */
export type ModelSelectionFilter = 'ALL' | 'SELECTED' | 'UNSELECTED' | 'INCOMPLETE';

/** 策略输入单位模式（1:1 对齐 CMP `PolicyInputMode`）。 */
export type PolicyInputMode = 'TOKENS' | 'PERCENT';

/** 策略快捷预设档（1:1 对齐 CMP `PolicyPresetTab`）。 */
export type PolicyPresetTab =
  | 'DEFAULT'
  | 'K256'
  | 'K384'
  | 'K512'
  | 'K640'
  | 'K768'
  | 'K896'
  | 'CUSTOM';

/** 模型服务商 Tab 项（1:1 对齐 CMP `ProviderTabItem`）。 */
export interface ProviderTabItem {
  id: string;
  title: string;
  iconKind: 'official' | 'provider';
  count: number;
}

/** Provider 预设分类（1:1 对齐 CMP `PresetCategory`）。 */
export type PresetCategory = 'ALL' | 'AGGREGATOR' | 'RECOMMENDED' | 'OFFICIAL' | 'LOCAL_CUSTOM';

/** Provider 预设标签类型（1:1 对齐 CMP `PresetTagType`）。 */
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

/** 压缩策略指派项（1:1 对齐 Go `ModelCompressionPolicyAssignment`）。 */
export interface CompressionPolicyAssignment {
  target_type: CompressionPolicyTargetType;
  target_id: string;
  policy: ModelCompressionPolicy;
}

/** 追加语义化 token 上限选项（1:1 对齐 CMP `INPUT_TOKEN_LIMIT_OPTIONS`）。 */
export interface TokenLimitOption {
  limit: number;
  label: string;
}

/** 官方模型卡片派生输入。 */
export interface OfficialCardStateInput {
  group: GroupedOfficialModel;
  disabledCatalogModelIds: string[];
  compressionPolicyAssignments: CompressionPolicyAssignment[];
  onToggle: () => void;
  onEditPolicy: () => void;
  onOpenVisionDetail: () => void;
  onOpenReasoningDetail: () => void;
  onOpenInfoDetail: () => void;
}

/** 自定义模型卡片派生输入。 */
export interface CustomCardStateInput {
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

/** 模型耗时统计条目（1:1 对齐 CMP `ModelLatencyStat`）。 */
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
  p95MaxChunkGapMs: number;
  totalStallCount: number;
  completedCount: number;
  totalRequests: number;
}
