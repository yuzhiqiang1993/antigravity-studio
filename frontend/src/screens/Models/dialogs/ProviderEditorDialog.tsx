import React, { useState, useEffect, useCallback, useRef } from 'react';
import { X, Loader2, Check } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { ConfirmDialog } from '../../../components/ConfirmDialog';
import { ReasoningConfigDialog } from './ReasoningConfigDialog';
import { ProviderPresetStep } from './ProviderPresetStep';
import { ProviderConnectionStep, type VertexAuthMode } from './ProviderConnectionStep';
import { ProviderModelSelectionStep } from './ProviderModelSelectionStep';
import {
  suggestedEndpoints,
  isSuggestedEndpoint,
  normalizeBaseUrl,
  detectPresetId,
  resolveTimeoutMs,
  resolveMaxRetries,
  isVertexProvider,
  fillTemplate,
} from '../providerUtils';
import {
  buildDiscoveredReasoningDraft,
  createManualCatalogConfigs,
  buildFinalProviderModelBindings,
  createManualCatalogModel,
  mergeDiscoveredTokenLimit,
} from '../configMapper';
import type {
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
  CatalogModelConfig,
  PresetProviderTemplate,
} from '../types';

interface ParsedServiceAccountJson {
  clientEmail: string;
  projectId: string;
}

/** 仅在客户端解析拖入的服务账号 JSON 摘要，不在表单中明文回显私钥。 */
function parseServiceAccountJson(raw: string): ParsedServiceAccountJson | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{')) return null;
  try {
    const parsed = JSON.parse(trimmed) as {
      type?: unknown;
      client_email?: unknown;
      private_key?: unknown;
      project_id?: unknown;
    };
    if (
      parsed.type !== 'service_account' ||
      typeof parsed.client_email !== 'string' ||
      !parsed.client_email.trim() ||
      typeof parsed.private_key !== 'string' ||
      !parsed.private_key.trim()
    ) {
      return null;
    }
    return {
      clientEmail: parsed.client_email.trim(),
      projectId: typeof parsed.project_id === 'string' ? parsed.project_id.trim() : '',
    };
  } catch {
    return null;
  }
}

/** 按协议给出供应商展示名（用于模型卡片副标题）。 */
function vendorLabelOf(protocol: ProviderProtocol): string {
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

export interface ProviderEditorDialogProps {
  initialProvider?: Provider | null;
  initialModels?: ProviderModelBinding[];
  editingSingleModel?: ProviderModelBinding | null;
  isDebugMode?: boolean;
  onDismiss: () => void;
  onSave: (provider: Provider, models: ProviderModelBinding[]) => Promise<string | null>;
  onViewModelCatalog?: (rawBody: string) => void;
}

type ProviderEditStep = 'SELECT_PRESET' | 'CONFIG_CONNECTION' | 'SELECT_MODELS';

/**
 * 完整服务商向导编辑弹窗（1:1 对齐 CMP `ProviderEditorDialog.kt`）。
 *
 * 涵盖：
 * 1. 预设选择（35+ 平台预设模板与分类筛选）；
 * 2. 连接配置（BaseURL、API Key、协议选择、端点推荐与高级超时控制）；
 * 3. 模型勾选与微调（在线抓取或预设填充、Token 限制批量配置、单模型连通性测速）。
 */
export const ProviderEditorDialog: React.FC<ProviderEditorDialogProps> = ({
  initialProvider = null,
  initialModels = [],
  editingSingleModel = null,
  isDebugMode = false,
  onDismiss,
  onSave,
  onViewModelCatalog,
}) => {
  const { s } = useTranslation();
  const isSingleModelMode = editingSingleModel !== null;
  const [reasoningModelId, setReasoningModelId] = useState<string | null>(null);

  // 1. 步骤状态
  const [currentStep, setCurrentStep] = useState<ProviderEditStep>(() => {
    if (isSingleModelMode) return 'SELECT_MODELS';
    if (initialProvider) return 'CONFIG_CONNECTION';
    return 'SELECT_PRESET';
  });

  // 2. 预设列表
  const [presets, setPresets] = useState<PresetProviderTemplate[]>([]);
  const [selectedPresetId, setSelectedPresetId] = useState<string | null>(() => {
    if (initialProvider?.base_url) {
      return detectPresetId(initialProvider.base_url, []);
    }
    return null;
  });

  // 3. 表单基本信息
  const [providerId] = useState<string>(() => {
    return initialProvider?.id || `p_${Date.now().toString(36)}`;
  });
  const [name, setName] = useState<string>(initialProvider?.name || '');
  const [protocol, setProtocol] = useState<ProviderProtocol>(
    (initialProvider?.protocol as ProviderProtocol) || 'openai_chat_completions'
  );
  const [baseUrl, setBaseUrl] = useState<string>(initialProvider?.base_url || '');
  const initialInlineSa = initialProvider?.api_key
    ? parseServiceAccountJson(initialProvider.api_key)
    : null;
  const [apiKey, setApiKey] = useState<string>(
    initialInlineSa ? '' : initialProvider?.api_key || ''
  );
  const [credentialsFile, setCredentialsFile] = useState<string>(initialProvider?.credentials_file || '');
  const [droppedCredentialsJson, setDroppedCredentialsJson] = useState<string>(
    initialInlineSa ? initialProvider?.api_key || '' : ''
  );
  const [inlineServiceAccountEmail, setInlineServiceAccountEmail] = useState<string | null>(
    initialInlineSa?.clientEmail || null
  );
  const [vertexAuthMode, setVertexAuthMode] = useState<VertexAuthMode>(() => {
    if (initialProvider?.credentials_file || initialInlineSa) return 'service_account';
    if (initialProvider?.api_key) return 'api_key';
    return 'service_account';
  });
  const [gcpProjectId, setGcpProjectId] = useState<string>(initialProvider?.gcp_project_id || '');
  const [gcpLocation, setGcpLocation] = useState<string>(initialProvider?.gcp_location || '');
  const [serviceAccountEmail, setServiceAccountEmail] = useState<string | null>(null);
  const [credentialsError, setCredentialsError] = useState<string | null>(null);
  const autoFilledProjectRef = useRef<string>('');
  const [modelsEndpoint, setModelsEndpoint] = useState<string>(initialProvider?.models_endpoint || '');
  const [generateEndpoint, setGenerateEndpoint] = useState<string>(initialProvider?.generate_endpoint || '');
  // 上次自动填充的端点：Base URL 改变后旧推荐值无法再由新地址反推，需单独记住
  const lastAutoEndpointsRef = useRef(
    suggestedEndpoints(initialProvider?.base_url || '', (initialProvider?.protocol as ProviderProtocol) || 'openai_chat_completions')
  );

  // 超时与重试
  const [connectTimeoutSeconds, setConnectTimeoutSeconds] = useState<string>(
    initialProvider?.connect_timeout_ms ? String(Math.round(initialProvider.connect_timeout_ms / 1000)) : '30'
  );
  const [streamIdleTimeoutSeconds, setStreamIdleTimeoutSeconds] = useState<string>(
    initialProvider?.stream_idle_timeout_ms ? String(Math.round(initialProvider.stream_idle_timeout_ms / 1000)) : '600'
  );
  const [requestTimeoutSeconds, setRequestTimeoutSeconds] = useState<string>(
    initialProvider?.request_timeout_ms ? String(Math.round(initialProvider.request_timeout_ms / 1000)) : '600'
  );
  const [maxRetriesText, setMaxRetriesText] = useState<string>(
    initialProvider?.max_retries !== undefined ? String(initialProvider.max_retries) : '2'
  );

  // 4. 模型列表状态
  const [fetchedModelConfigs, setFetchedModelConfigs] = useState<CatalogModelConfig[]>(() => {
    return createManualCatalogConfigs(initialModels);
  });
  const [selectedModelIds, setSelectedModelIds] = useState<string[]>(() => {
    if (editingSingleModel) {
      return [editingSingleModel.provider_model_id];
    }
    return initialModels.map((m) => m.provider_model_id);
  });

  // 5. 交互状态
  const [isFetching, setIsFetching] = useState<boolean>(false);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [isSaving, setIsSaving] = useState<boolean>(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [isDirty, setIsDirty] = useState<boolean>(false);
  const [showDiscardConfirm, setShowDiscardConfirm] = useState<boolean>(false);

  const markDirty = useCallback(() => {
    setIsDirty(true);
    setSaveError(null);
  }, []);

  // 已选但未完整配置 Token 上限的模型数量（对齐 CMP hasIncomplete 拦截：存在时禁止保存）
  const hasIncompleteSelected = fetchedModelConfigs.some(
    (config) =>
      selectedModelIds.includes(config.id) &&
      (!config.inputTokenLimit || config.inputTokenLimit <= 0 || !config.outputTokenLimit || config.outputTokenLimit <= 0),
  );

  // 加载预设列表
  useEffect(() => {
    StudioApi.getProviderPresets()
      .then((data: any[]) => {
        if (data && data.length > 0) {
          setPresets(data);
        }
      })
      .catch((err) => {
        console.warn('Failed to load provider presets:', err);
      });
  }, []);

  const autoFillProjectId = useCallback((projectId?: string) => {
    if (!projectId) return;
    setGcpProjectId((prev) => {
      const trimmed = prev.trim();
      if (trimmed === '' || trimmed === autoFilledProjectRef.current) {
        autoFilledProjectRef.current = projectId;
        return projectId;
      }
      return prev;
    });
  }, []);

  // 检验并提取服务账号凭据文件摘要（不含私钥）
  const applyCredentialsInfo = useCallback(
    (info: { path?: string; project_id?: string; client_email?: string } | null, autoFillProject: boolean) => {
      if (!info) return;
      setServiceAccountEmail(info.client_email || null);
      setCredentialsError(null);
      if (autoFillProject) {
        autoFillProjectId(info.project_id);
      }
    },
    [autoFillProjectId]
  );

  const inspectCredentialsPath = useCallback(
    async (rawPath: string, autoFillProject: boolean) => {
      const trimmed = rawPath.trim();
      if (!trimmed) {
        setServiceAccountEmail(null);
        setCredentialsError(null);
        return;
      }
      try {
        const info = await StudioApi.inspectGoogleCredentialsFile(trimmed);
        applyCredentialsInfo(info, autoFillProject);
      } catch (err: any) {
        setServiceAccountEmail(null);
        setCredentialsError(err?.message || String(err) || '凭据文件无效');
      }
    },
    [applyCredentialsInfo]
  );

  useEffect(() => {
    if (initialProvider?.credentials_file) {
      inspectCredentialsPath(initialProvider.credentials_file, false);
    }
  }, [initialProvider?.credentials_file, inspectCredentialsPath]);

  const handlePickCredentialsFile = useCallback(async () => {
    try {
      const info = await StudioApi.selectGoogleCredentialsFile(s.providerCredentialsFileDialogTitle);
      if (!info) return;
      markDirty();
      setCredentialsFile(info.path);
      setDroppedCredentialsJson('');
      setInlineServiceAccountEmail(null);
      applyCredentialsInfo(info, true);
    } catch (err: any) {
      setServiceAccountEmail(null);
      setCredentialsError(err?.message || String(err) || '读取凭据文件失败');
    }
  }, [s.providerCredentialsFileDialogTitle, markDirty, applyCredentialsInfo]);

  const handleDropCredentialsJson = useCallback(
    (rawJson: string) => {
      const parsed = parseServiceAccountJson(rawJson);
      if (!parsed) {
        setInlineServiceAccountEmail(null);
        setCredentialsError('无法识别该 JSON 文件：请确认包含 Google 服务账号的 client_email 与 private_key');
        return;
      }
      markDirty();
      setCredentialsFile('');
      setServiceAccountEmail(null);
      setDroppedCredentialsJson(rawJson.trim());
      setInlineServiceAccountEmail(parsed.clientEmail);
      setCredentialsError(null);
      autoFillProjectId(parsed.projectId);
    },
    [markDirty, autoFillProjectId]
  );

  const handleClearCredentials = useCallback(() => {
    markDirty();
    setCredentialsFile('');
    setDroppedCredentialsJson('');
    setServiceAccountEmail(null);
    setInlineServiceAccountEmail(null);
    setCredentialsError(null);
  }, [markDirty]);

  // 预设选择回调
  const handleSelectPreset = useCallback((preset: PresetProviderTemplate) => {
    markDirty();
    setSelectedPresetId(preset.id);
    setName(preset.name);
    setBaseUrl(preset.default_base_url || '');
    const proto = (preset.protocol as ProviderProtocol) || 'openai_chat_completions';
    setProtocol(proto);
    if (preset.id === 'vertex_ai') {
      if (!gcpLocation.trim()) setGcpLocation('global');
      setVertexAuthMode('service_account');
    }

    // 推荐端点
    const { models: sugModels, generate: sugGen } = suggestedEndpoints(preset.default_base_url || '', proto);
    setModelsEndpoint(sugModels);
    setGenerateEndpoint(sugGen);
    lastAutoEndpointsRef.current = { models: sugModels, generate: sugGen };

    setCurrentStep('CONFIG_CONNECTION');
  }, [markDirty, gcpLocation]);

  const handleSelectCustom = useCallback((initialName?: string) => {
    markDirty();
    setSelectedPresetId(null);
    if (initialName && initialName.trim()) {
      setName(initialName.trim());
    } else if (!name) {
      setName('自定义服务商');
    }
    setCurrentStep('CONFIG_CONNECTION');
  }, [name, markDirty]);

  // 按新的 Base URL / 协议重新推算端点；用户手动改过的端点保持不变
  const refreshSuggestedEndpoints = useCallback(
    (nextBaseUrl: string, nextProtocol: ProviderProtocol) => {
      const next = suggestedEndpoints(nextBaseUrl, nextProtocol);
      const last = lastAutoEndpointsRef.current;
      const isAuto = (value: string, kind: 'models' | 'generate') =>
        value.trim() === last[kind] || isSuggestedEndpoint(value, baseUrl, kind);
      if (isAuto(modelsEndpoint, 'models')) setModelsEndpoint(next.models);
      if (isAuto(generateEndpoint, 'generate')) setGenerateEndpoint(next.generate);
      lastAutoEndpointsRef.current = next;
    },
    [baseUrl, modelsEndpoint, generateEndpoint]
  );

  // BaseURL 规范化失焦
  const handleBaseUrlBlur = useCallback(
    (val: string) => {
      markDirty();
      const normalized = normalizeBaseUrl(val);
      setBaseUrl(normalized);
      refreshSuggestedEndpoints(normalized, protocol);
    },
    [protocol, refreshSuggestedEndpoints, markDirty]
  );

  // 切换协议时同步端点，避免协议与生成接口路径错配（如 Responses 请求体发往 /chat/completions）
  const handleProtocolChange = useCallback(
    (next: ProviderProtocol) => {
      markDirty();
      setProtocol(next);
      refreshSuggestedEndpoints(baseUrl, next);
    },
    [baseUrl, refreshSuggestedEndpoints, markDirty]
  );

  // 跳过拉取，直接进入模型配置（对齐 CMP：仅基于已有绑定，不注入任何默认模型）
  const handleSkipFetch = useCallback(() => {
    markDirty();
    const configs = createManualCatalogConfigs(initialModels);
    setFetchedModelConfigs(configs);
    setSelectedModelIds(initialModels.map((m) => m.provider_model_id));
    setFetchError(null);
    setCurrentStep('SELECT_MODELS');
  }, [initialModels, markDirty]);

  const isVertex = isVertexProvider(baseUrl, protocol);
  const resolvedCredentialsFile =
    isVertex && vertexAuthMode === 'api_key' ? '' : credentialsFile.trim();
  const resolvedApiKey =
    isVertex && vertexAuthMode === 'service_account'
      ? (resolvedCredentialsFile ? '' : droppedCredentialsJson.trim())
      : apiKey.trim();

  const buildProviderPayload = useCallback(
    (providerName: string, enabled: boolean): Provider => ({
      id: providerId,
      name: providerName,
      protocol,
      base_url: baseUrl.trim(),
      api_key: resolvedApiKey || undefined,
      credentials_file: resolvedCredentialsFile || undefined,
      gcp_project_id: gcpProjectId.trim() || undefined,
      gcp_location: gcpLocation.trim() || undefined,
      models_endpoint: modelsEndpoint.trim() || undefined,
      generate_endpoint: generateEndpoint.trim() || undefined,
      connect_timeout_ms: resolveTimeoutMs(connectTimeoutSeconds, 30, 1),
      stream_idle_timeout_ms: resolveTimeoutMs(streamIdleTimeoutSeconds, 600, 5),
      request_timeout_ms: resolveTimeoutMs(requestTimeoutSeconds, 600, 1),
      max_retries: resolveMaxRetries(maxRetriesText),
      retry_delay_ms: 1000,
      enabled,
    }),
    [
      providerId,
      protocol,
      baseUrl,
      resolvedApiKey,
      resolvedCredentialsFile,
      gcpProjectId,
      gcpLocation,
      modelsEndpoint,
      generateEndpoint,
      connectTimeoutSeconds,
      streamIdleTimeoutSeconds,
      requestTimeoutSeconds,
      maxRetriesText,
    ]
  );

  // 当前表单对应的草稿 Provider（未保存，用于只读探测）
  const buildDraftProvider = useCallback(
    (): Provider => buildProviderPayload(name.trim() || 'Custom Provider', true),
    [buildProviderPayload, name]
  );

  // 拉取真实模型列表（只读探测：不落库、不用假模型探活）
  const handleFetchModels = useCallback(async () => {
    if (!baseUrl.trim()) {
      setFetchError('请输入基础接口地址 (Base URL)');
      return;
    }
    setIsFetching(true);
    setFetchError(null);
    try {
      const tempProvider = buildDraftProvider();

      // 直接探测上游 /models，返回真实模型与元数据
      const result = await StudioApi.fetchProviderModels(tempProvider);
      if (result?.error_message) {
        setFetchError(
          `${result.error_message}${result.endpoint ? `（${result.endpoint}）` : ''}` +
            (result.error_hint ? ` — ${result.error_hint}` : '')
        );
        return;
      }

      const discovered = (result?.models || []).filter((item) => item.id);
      if (discovered.length === 0) {
        setFetchError('上游未返回任何模型，可点击「跳过」手动添加');
        return;
      }

      const vendor = vendorLabelOf(protocol);
      // 用户明确配置的限额不覆盖；目录来源的限额随新目录更新，未返回的本地模型保留。
      const existingById = new Map(fetchedModelConfigs.map((config) => [config.id, config]));
      const discoveredModels = discovered.map((item) => {
        const discoveredReasoning = buildDiscoveredReasoningDraft(item, false);
        const prior = existingById.get(item.id);
        const discoveredInput = item.input_token_limit ?? item.context_window ?? null;
        const discoveredOutput = item.output_token_limit ?? item.max_tokens ?? null;
        if (prior) {
          existingById.delete(item.id);
          const input = mergeDiscoveredTokenLimit(prior.inputTokenLimit, prior.inputTokenLimitSource, discoveredInput);
          const output = mergeDiscoveredTokenLimit(prior.outputTokenLimit, prior.outputTokenLimitSource, discoveredOutput);
          const updatedPrior = {
            ...prior,
            inputTokenLimit: input.value,
            inputTokenLimitSource: input.source,
            outputTokenLimit: output.value,
            outputTokenLimitSource: output.source,
          };
          // 若存量绑定未显式配置过推理（或仅开启推理但缺失具体档位），则用上游探测到的推理配置补齐
          if (
            (!prior.reasoningDraft.enabled &&
              prior.reasoningDraft.configuredSupported === null &&
              discoveredReasoning.reasoningDraft.enabled) ||
            (prior.reasoningDraft.enabled &&
              prior.reasoningDraft.levels.length === 0 &&
              discoveredReasoning.reasoningDraft.levels.length > 0)
          ) {
            return {
              ...updatedPrior,
              isReasoning: true,
              reasoningMappings: {
                ...discoveredReasoning.reasoningMappings,
                ...prior.reasoningMappings,
              },
              reasoningDraft: {
                ...prior.reasoningDraft,
                enabled: true,
                levels:
                  prior.reasoningDraft.levels.length > 0
                    ? prior.reasoningDraft.levels
                    : discoveredReasoning.reasoningDraft.levels,
                thinkingBudget:
                  prior.reasoningDraft.thinkingBudget ?? discoveredReasoning.reasoningDraft.thinkingBudget,
                minThinkingBudget:
                  prior.reasoningDraft.minThinkingBudget ?? discoveredReasoning.reasoningDraft.minThinkingBudget,
                mappings: {
                  ...discoveredReasoning.reasoningMappings,
                  ...prior.reasoningDraft.mappings,
                },
              },
            };
          }
          return updatedPrior;
        }
        const base = createManualCatalogModel(item.id, item.display_name || item.id, item.vendor || vendor);
        const input = mergeDiscoveredTokenLimit(null, null, discoveredInput);
        const output = mergeDiscoveredTokenLimit(null, null, discoveredOutput);
        const isVision = item.supports_vision ?? base.isVision;
        const rawInputModalities =
          item.input_modalities && item.input_modalities.length > 0
            ? item.input_modalities
            : base.inputModalities;
        const inputModalities = Array.from(
          new Set([
            ...rawInputModalities.filter((modality) => (modality === 'image' ? isVision : true)),
            ...(isVision ? ['image'] : []),
            'text',
          ]),
        );
        return {
          ...base,
          inputTokenLimit: input.value,
          inputTokenLimitSource: input.source,
          outputTokenLimit: output.value,
          outputTokenLimitSource: output.source,
          isVision,
          isTools: item.supports_tools ?? base.isTools,
          isReasoning: discoveredReasoning.reasoningDraft.enabled,
          reasoningMappings: discoveredReasoning.reasoningMappings,
          reasoningDraft: discoveredReasoning.reasoningDraft,
          inputModalities,
          outputModalities:
            item.output_modalities && item.output_modalities.length > 0
              ? item.output_modalities
              : base.outputModalities,
        } as CatalogModelConfig;
      });

      const preservedModels = Array.from(existingById.values());
      const models = [...discoveredModels, ...preservedModels];
      setFetchedModelConfigs(models);
      const hasExistingSelection = selectedModelIds.length > 0;
      const nextSelectedIds = hasExistingSelection
        ? selectedModelIds.filter((id) => models.some((m) => m.id === id))
        : discovered.length <= 8
          ? discovered.map((item) => item.id)
          : [];
      setSelectedModelIds(nextSelectedIds);
      if (!hasExistingSelection && discovered.length > 8) {
        notify.info(
          fillTemplate(s.providerModelSelectionHint, { total: discovered.length })
        );
      } else {
        notify.success(
          `已从上游拉取 ${discovered.length} 个模型` +
            (preservedModels.length > 0 ? `，保留 ${preservedModels.length} 个本地模型` : '')
        );
      }
      markDirty();
      setCurrentStep('SELECT_MODELS');
    } catch (err: any) {
      setFetchError(err?.message || '拉取模型失败，请检查网络或地址');
    } finally {
      setIsFetching(false);
    }
  }, [baseUrl, buildDraftProvider, fetchedModelConfigs, protocol, selectedModelIds, s.providerModelSelectionHint, markDirty]);

  // Debug：拉取上游模型列表原始报文并交由父级查看（对齐 CMP requestModelCatalogDebug）
  const [isDebugFetching, setIsDebugFetching] = useState(false);
  const handleDebugCatalog = useCallback(async () => {
    if (!onViewModelCatalog) return;
    setIsDebugFetching(true);
    try {
      const result = await StudioApi.fetchProviderModels(buildDraftProvider());
      const raw = (result as any)?.raw_body;
      onViewModelCatalog(
        raw && String(raw).trim() !== ''
          ? String(raw)
          : `无法获取模型列表原始响应：${result?.error_message || '未知错误'}`,
      );
    } catch (err: any) {
      onViewModelCatalog(`无法获取模型列表原始响应：${err?.message || '未知错误'}`);
    } finally {
      setIsDebugFetching(false);
    }
  }, [buildDraftProvider, onViewModelCatalog]);

  // 单模型测试回调
  const handleTestModel = useCallback(
    async (modelId: string) => {
      const startTime = performance.now();
      try {
        // 用草稿 Provider 直接探测：支持「尚未保存」的供应商
        const res = await StudioApi.testProviderModelInline(buildDraftProvider(), modelId);
        const elapsed = Math.round(performance.now() - startTime);
        const success = res?.status !== 'error';
        return {
          success,
          latencyMs: res?.latency_ms || elapsed,
          error: res?.error,
          statusCode: res?.status_code || null,
        };
      } catch (err: any) {
        return {
          success: false,
          latencyMs: Math.round(performance.now() - startTime),
          error: err?.message || '连通性测试超时',
        };
      }
    },
    [buildDraftProvider]
  );

  // 最终提交保存
  const handleFinalSave = useCallback(async () => {
    if (!name.trim()) {
      setSaveError('服务商名称不能为空');
      return;
    }
    const trimmedBaseUrl = baseUrl.trim();
    if (!trimmedBaseUrl) {
      setSaveError('请填写基础接口地址 (Base URL)');
      return;
    }
    if (!/^https?:\/\//i.test(trimmedBaseUrl)) {
      setSaveError('Base URL 必须以 http:// 或 https:// 开头');
      return;
    }
    if (selectedModelIds.length === 0) {
      setSaveError('请至少选择或配置一个模型');
      return;
    }
    // 对齐 CMP handleSave：选中模型缺上下文/输出上限时直接拦截
    if (hasIncompleteSelected) {
      setSaveError(s.providerTokenLimitRequiredPrompt);
      return;
    }
    const unknownModels = selectedModelIds.filter(
      (id) => !fetchedModelConfigs.some((model) => model.id === id)
    );
    if (unknownModels.length > 0) {
      setSaveError(`以下已选模型不在当前列表中：${unknownModels.join('、')}`);
      return;
    }

    setIsSaving(true);
    setSaveError(null);
    try {
      const finalProvider: Provider = buildProviderPayload(
        name.trim(),
        initialProvider ? initialProvider.enabled : true
      );

      // 选中的模型转换为 ProviderModelBinding 列表
      const bindings = buildFinalProviderModelBindings(
        fetchedModelConfigs,
        selectedModelIds,
        initialModels,
        providerId,
        protocol
      );

      const err = await onSave(finalProvider, bindings);
      if (err) {
        setSaveError(err);
      } else {
        notify.success(`服务商「${finalProvider.name}」与 ${bindings.length} 款模型已保存`);
        onDismiss();
      }
    } catch (err: any) {
      setSaveError(err?.message || '保存服务商失败');
    } finally {
      setIsSaving(false);
    }
  }, [
    name,
    selectedModelIds,
    providerId,
    protocol,
    buildProviderPayload,
    initialProvider,
    fetchedModelConfigs,
    hasIncompleteSelected,
    s,
    onSave,
    onDismiss,
  ]);

  // 脏状态：显式标记或处于非初始空草稿状态（对齐 CMP 退出拦截契约）
  const isFormDirty =
    isDirty ||
    (!initialProvider && (Boolean(name.trim()) || Boolean(baseUrl.trim()) || currentStep !== 'SELECT_PRESET')) ||
    (Boolean(initialProvider) && (
      name !== (initialProvider?.name || '') ||
      baseUrl !== (initialProvider?.base_url || '') ||
      protocol !== initialProvider?.protocol ||
      resolvedApiKey !== (initialProvider?.api_key || '').trim() ||
      resolvedCredentialsFile !== (initialProvider?.credentials_file || '').trim() ||
      gcpProjectId !== (initialProvider?.gcp_project_id || '') ||
      gcpLocation !== (initialProvider?.gcp_location || '') ||
      modelsEndpoint !== (initialProvider?.models_endpoint || '') ||
      generateEndpoint !== (initialProvider?.generate_endpoint || '')
    ));

  // 请求关闭弹窗：若有未保存修改则弹窗确认，无修改则直接关闭
  const requestDismiss = useCallback(() => {
    if (isSaving) return;
    if (isFormDirty) {
      setShowDiscardConfirm(true);
    } else {
      onDismiss();
    }
  }, [isSaving, isFormDirty, onDismiss]);

  return (
    <>
      <StudioDialogScaffold
        bare
        maxWidth={880}
        height={650}
        maxHeight="92vh"
        onDismiss={requestDismiss}
        disableBackdropClose={isFetching || isSaving || showDiscardConfirm}
        disableEscapeKey={isFetching || isSaving || showDiscardConfirm}
        cardClassName="select-none"
      >
        {/* 顶部标题栏 + 步骤指示器（1:1 对齐 CMP ProviderEditorHeader） */}
        <div className="flex min-h-[58px] shrink-0 items-center justify-between border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-[22px] py-3">
          <div className="flex items-center gap-3 min-w-0 flex-1">
            <h2 className="text-base font-bold text-[var(--studio-text-primary)] truncate">
              {initialProvider ? `编辑模型服务商 · ${initialProvider.name}` : '添加模型服务商'}
            </h2>
          </div>

          {/* 步骤指示器：编辑现有服务商仅展示「连接 — 模型」两步，已完成步骤显示对勾 */}
          {!isSingleModelMode && (() => {
            const stepItems: { key: ProviderEditStep; label: string }[] = initialProvider
              ? [
                  { key: 'CONFIG_CONNECTION', label: '连接' },
                  { key: 'SELECT_MODELS', label: '模型' },
                ]
              : [
                  { key: 'SELECT_PRESET', label: '预设' },
                  { key: 'CONFIG_CONNECTION', label: '连接' },
                  { key: 'SELECT_MODELS', label: '模型' },
                ];
            const activeIndex = stepItems.findIndex((item) => item.key === currentStep);
            return (
              <div className="flex items-center gap-1.5">
                {stepItems.map((item, index) => {
                  const isActive = item.key === currentStep;
                  const isPast = activeIndex > index;
                  const clickable = !isFetching && (isPast || isActive);
                  return (
                    <React.Fragment key={item.key}>
                      <button
                        type="button"
                        onClick={() => {
                          if (clickable) setCurrentStep(item.key);
                        }}
                        disabled={!clickable}
                        className={`flex items-center gap-1.5 rounded-md px-1.5 py-1 transition-colors ${
                          clickable ? 'cursor-pointer hover:bg-[var(--md-sys-color-surface-variant)]' : 'cursor-default'
                        }`}
                      >
                        <span
                          className={`flex h-5 w-5 items-center justify-center rounded-full text-[10px] font-bold transition-colors ${
                            isActive
                              ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                              : isPast
                                ? 'border studio-badge-active'
                                : 'bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)]'
                          }`}
                        >
                          {isPast ? <Check size={11} strokeWidth={2.75} /> : index + 1}
                        </span>
                        <span
                          className={`text-xs ${
                            isActive
                              ? 'font-semibold text-[var(--studio-text-accent)]'
                              : isPast
                                ? 'font-medium text-[var(--studio-text-secondary)]'
                                : 'font-medium text-[var(--studio-text-muted)]'
                          }`}
                        >
                          {item.label}
                        </span>
                      </button>
                      {index < stepItems.length - 1 && (
                        <span
                          className={`h-px w-4 transition-colors ${
                            isPast ? 'bg-[var(--studio-badge-active-dot)]/60' : 'bg-[var(--md-sys-color-outline-variant)]'
                          }`}
                        />
                      )}
                    </React.Fragment>
                  );
                })}
              </div>
            );
          })()}

          <div className="flex min-w-0 flex-1 justify-end">
            <button
              type="button"
              onClick={requestDismiss}
              disabled={isFetching || isSaving}
              className="flex h-8 w-8 items-center justify-center rounded-full text-[var(--studio-icon-muted)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] disabled:opacity-40 cursor-pointer transition-colors"
            >
              <X size={18} />
            </button>
          </div>
        </div>

        {/* 中间步骤视图区 */}
        <div className="flex-1 overflow-y-auto">
          {currentStep === 'SELECT_PRESET' && (
            <ProviderPresetStep
              presets={presets}
              selectedPresetId={selectedPresetId}
              onSelectPreset={handleSelectPreset}
              onSelectCustom={handleSelectCustom}
            />
          )}

          {currentStep === 'CONFIG_CONNECTION' && (
            <ProviderConnectionStep
              name={name}
              onNameChange={(val) => {
                setName(val);
                markDirty();
              }}
              protocol={protocol}
              onProtocolChange={handleProtocolChange}
              baseUrl={baseUrl}
              onBaseUrlChange={(val) => {
                setBaseUrl(val);
                markDirty();
              }}
              apiKey={apiKey}
              onApiKeyChange={(val) => {
                setApiKey(val);
                markDirty();
              }}
              modelsEndpoint={modelsEndpoint}
              onModelsEndpointChange={(val) => {
                setModelsEndpoint(val);
                markDirty();
              }}
              generateEndpoint={generateEndpoint}
              onGenerateEndpointChange={(val) => {
                setGenerateEndpoint(val);
                markDirty();
              }}
              connectTimeoutSeconds={connectTimeoutSeconds}
              onConnectTimeoutSecondsChange={(val) => {
                setConnectTimeoutSeconds(val);
                markDirty();
              }}
              streamIdleTimeoutSeconds={streamIdleTimeoutSeconds}
              onStreamIdleTimeoutSecondsChange={(val) => {
                setStreamIdleTimeoutSeconds(val);
                markDirty();
              }}
              requestTimeoutSeconds={requestTimeoutSeconds}
              onRequestTimeoutSecondsChange={(val) => {
                setRequestTimeoutSeconds(val);
                markDirty();
              }}
              maxRetriesText={maxRetriesText}
              onMaxRetriesTextChange={(val) => {
                setMaxRetriesText(val);
                markDirty();
              }}
              fetchError={fetchError}
              isFetching={isFetching}
              onBaseUrlBlur={handleBaseUrlBlur}
              onSkipFetch={handleSkipFetch}
              onSubmit={() => {
                if (!isFetching && !isSaving && name.trim() && baseUrl.trim()) {
                  handleFetchModels();
                }
              }}
              gcp={{
                authMode: vertexAuthMode,
                onAuthModeChange: (mode) => {
                  setVertexAuthMode(mode);
                  setFetchError(null);
                  markDirty();
                },
                credentialsFile,
                onCredentialsFileChange: (val) => {
                  setCredentialsFile(val);
                  if (val.trim()) {
                    setDroppedCredentialsJson('');
                    setInlineServiceAccountEmail(null);
                  } else {
                    setServiceAccountEmail(null);
                    setCredentialsError(null);
                  }
                  markDirty();
                },
                onCredentialsFileBlur: (val) => {
                  inspectCredentialsPath(val, true);
                },
                onPickCredentialsFile: handlePickCredentialsFile,
                onDropCredentialsJson: handleDropCredentialsJson,
                onClearCredentials: handleClearCredentials,
                serviceAccountEmail,
                inlineServiceAccountEmail,
                credentialsError,
                projectId: gcpProjectId,
                onProjectIdChange: (val) => {
                  setGcpProjectId(val);
                  markDirty();
                },
                location: gcpLocation,
                onLocationChange: (val) => {
                  setGcpLocation(val);
                  markDirty();
                },
              }}
            />
          )}

          {currentStep === 'SELECT_MODELS' && (
            <ProviderModelSelectionStep
              fetchedModelConfigs={fetchedModelConfigs}
              selectedModelIds={selectedModelIds}
              onSelectedModelIdsChange={(ids) => {
                setSelectedModelIds(ids);
                markDirty();
              }}
              isSingleModelMode={isSingleModelMode}
              protocol={protocol}
              onConfigureReasoning={setReasoningModelId}
              onUpdateModelConfig={(cfg) => {
                setFetchedModelConfigs((prev) =>
                  prev.map((item) => (item.id === cfg.id ? cfg : item))
                );
                markDirty();
              }}
              onUpdateModelTest={(modelId, state) => {
                setFetchedModelConfigs((prev) =>
                  prev.map((item) => (item.id === modelId ? { ...item, ...state } : item))
                );
                markDirty();
              }}
              onBatchUpdateModelConfigs={(cfgs) => {
                const map = new Map(cfgs.map((c) => [c.id, c]));
                setFetchedModelConfigs((prev) =>
                  prev.map((item) => map.get(item.id) || item)
                );
                markDirty();
              }}
              onAddNewModel={(newCfg) => {
                setFetchedModelConfigs((prev) => [...prev, newCfg]);
                setSelectedModelIds((prev) => [...prev, newCfg.id]);
                markDirty();
              }}
              onRemoveModel={(modelId) => {
                setFetchedModelConfigs((prev) => prev.filter((item) => item.id !== modelId));
                setSelectedModelIds((prev) => prev.filter((id) => id !== modelId));
                markDirty();
              }}
              defaultVendor={vendorLabelOf(protocol)}
              onTestModel={handleTestModel}
            />
          )}
        </div>

        {/* 底部保存与导航控制条（1:1 对齐 CMP ProviderEditorFooter：透明背景、仅顶部分隔线） */}
        <div className="flex h-[58px] shrink-0 items-center justify-between border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-[22px]">
          {/* 左侧：错误提示 / 上一步 / Debug 原始响应 */}
          <div className="flex items-center gap-2">
            {saveError ? (
              <span className="text-xs text-[var(--studio-text-error)] font-medium">
                {saveError}
              </span>
            ) : (
              <>
                {!isSingleModelMode && currentStep === 'CONFIG_CONNECTION' && initialProvider == null && (
                  <button
                    type="button"
                    onClick={() => setCurrentStep('SELECT_PRESET')}
                    disabled={isFetching || isSaving}
                    className="h-[38px] px-3 rounded-lg text-sm font-semibold text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
                  >
                    {s.providerPrevStep}
                  </button>
                )}
                {!isSingleModelMode && currentStep === 'SELECT_MODELS' && (
                  <button
                    type="button"
                    onClick={() => setCurrentStep('CONFIG_CONNECTION')}
                    disabled={isFetching || isSaving}
                    className="h-[38px] px-3 rounded-lg text-sm font-semibold text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
                  >
                    {s.providerPrevStep}
                  </button>
                )}
                {isDebugMode && currentStep !== 'SELECT_PRESET' && (
                  <button
                    type="button"
                    onClick={handleDebugCatalog}
                    disabled={isFetching || isDebugFetching || isSaving || !name.trim() || !baseUrl.trim()}
                    className="flex h-[34px] items-center gap-1.5 px-2.5 rounded-lg text-xs font-medium text-[var(--studio-text-secondary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
                  >
                    {isDebugFetching ? <Loader2 size={13} className="animate-spin" /> : null}
                    {s.providerViewModelsResponse}
                  </button>
                )}
              </>
            )}
          </div>

          {/* 右侧：已选数量 / 跳过或管理已有 / 取消 / 主按钮 */}
          <div className="flex items-center gap-2.5">
            {currentStep === 'SELECT_MODELS' && !isSingleModelMode && (
              <span className="text-xs text-[var(--studio-text-muted)]">
                {selectedModelIds.length > 0
                  ? s.providerFilterSelected.replace('$count', String(selectedModelIds.length))
                  : s.providerNoModelsEmpty}
              </span>
            )}

            {currentStep === 'CONFIG_CONNECTION' && (
              <button
                type="button"
                onClick={handleSkipFetch}
                disabled={isFetching || isSaving || !name.trim() || !baseUrl.trim()}
                className="h-[38px] px-4 rounded-lg text-sm font-medium text-[var(--studio-text-primary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
              >
                {initialModels.length > 0 ? s.providerStepManageExistingModels : s.providerSkipFetchManualAdd}
              </button>
            )}

            <button
              type="button"
              onClick={requestDismiss}
              disabled={isFetching || isSaving}
              className="h-[38px] px-4 rounded-lg text-sm font-semibold text-[var(--studio-text-secondary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
            >
              {s.commonCancel}
            </button>

            {currentStep === 'CONFIG_CONNECTION' && (
              <button
                type="button"
                onClick={handleFetchModels}
                disabled={isFetching || isSaving || !name.trim() || !baseUrl.trim()}
                className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-[var(--md-sys-color-on-primary)] bg-[var(--md-sys-color-primary)] hover:brightness-95 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {isFetching ? <Loader2 size={14} className="animate-spin" /> : null}
                <span>{isFetching ? s.modelsFetchingModels : s.modelsFetchModels}</span>
              </button>
            )}

            {currentStep === 'SELECT_MODELS' && hasIncompleteSelected && (
              <span className="text-xs text-[var(--studio-text-warning)] font-medium">
                {s.providerTokenLimitRequiredPrompt}
              </span>
            )}

            {currentStep === 'SELECT_MODELS' && (
              <button
                type="button"
                onClick={handleFinalSave}
                disabled={isSaving || selectedModelIds.length === 0 || hasIncompleteSelected}
                className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-[var(--md-sys-color-on-primary)] bg-[var(--md-sys-color-primary)] hover:brightness-95 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {isSaving ? <Loader2 size={14} className="animate-spin" /> : null}
                <span>{s.commonSave}</span>
              </button>
            )}
          </div>
        </div>
      </StudioDialogScaffold>
      {reasoningModelId !== null &&
        (() => {
          const modelConfig = fetchedModelConfigs.find((config) => config.id === reasoningModelId);
          if (!modelConfig) return null;
          return (
            <ReasoningConfigDialog
              modelName={modelConfig.name}
              protocol={protocol}
              outputTokenLimit={modelConfig.outputTokenLimit}
              initialDraft={modelConfig.reasoningDraft}
              onDismiss={() => setReasoningModelId(null)}
              onConfirm={(draft) => {
                setFetchedModelConfigs((prev) =>
                  prev.map((config) =>
                    config.id === reasoningModelId
                      ? { ...config, isReasoning: draft.enabled, reasoningDraft: draft }
                      : config,
                  ),
                );
                setReasoningModelId(null);
                markDirty();
              }}
            />
          );
        })()}
      {showDiscardConfirm && (
        <ConfirmDialog
          title={s.providerDiscardConfirmTitle}
          message={s.providerDiscardConfirmMessage}
          isDestructive
          onConfirm={() => {
            setShowDiscardConfirm(false);
            onDismiss();
          }}
          onDismiss={() => setShowDiscardConfirm(false)}
          zIndex={9999}
        />
      )}
    </>
  );
};
