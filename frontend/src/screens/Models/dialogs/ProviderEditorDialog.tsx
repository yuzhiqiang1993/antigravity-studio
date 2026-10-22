import React, { useState, useEffect, useCallback } from 'react';
import { X, Loader2 } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { ReasoningConfigDialog } from './ReasoningConfigDialog';
import { ProviderPresetStep } from './ProviderPresetStep';
import { ProviderConnectionStep } from './ProviderConnectionStep';
import { ProviderModelSelectionStep } from './ProviderModelSelectionStep';
import {
  suggestedEndpoints,
  normalizeBaseUrl,
  detectPresetId,
  resolveTimeoutMs,
  resolveMaxRetries,
} from '../providerUtils';
import {
  createManualCatalogConfigs,
  buildFinalProviderModelBindings,
  createManualCatalogModel,
} from '../configMapper';
import type {
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
  CatalogModelConfig,
  PresetProviderTemplate,
} from '../types';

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
  const [apiKey, setApiKey] = useState<string>(initialProvider?.api_key || '');
  const [modelsEndpoint, setModelsEndpoint] = useState<string>(initialProvider?.models_endpoint || '');
  const [generateEndpoint, setGenerateEndpoint] = useState<string>(initialProvider?.generate_endpoint || '');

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

  // 预设选择回调
  const handleSelectPreset = useCallback((preset: PresetProviderTemplate) => {
    setSelectedPresetId(preset.id);
    setName(preset.name);
    setBaseUrl(preset.default_base_url || '');
    const proto = (preset.protocol as ProviderProtocol) || 'openai_chat_completions';
    setProtocol(proto);

    // 推荐端点
    const { models: sugModels, generate: sugGen } = suggestedEndpoints(preset.default_base_url || '', proto);
    setModelsEndpoint(sugModels);
    setGenerateEndpoint(sugGen);

    setCurrentStep('CONFIG_CONNECTION');
  }, []);

  const handleSelectCustom = useCallback(() => {
    setSelectedPresetId(null);
    if (!name) setName('自定义服务商');
    setCurrentStep('CONFIG_CONNECTION');
  }, [name]);

  // BaseURL 规范化失焦
  const handleBaseUrlBlur = useCallback(
    (val: string) => {
      const normalized = normalizeBaseUrl(val);
      setBaseUrl(normalized);
      const { models: sugModels, generate: sugGen } = suggestedEndpoints(normalized, protocol);
      if (!modelsEndpoint.trim() || modelsEndpoint.includes('/models')) {
        setModelsEndpoint(sugModels);
      }
      if (!generateEndpoint.trim() || generateEndpoint.includes('/chat/completions')) {
        setGenerateEndpoint(sugGen);
      }
    },
    [protocol, modelsEndpoint, generateEndpoint]
  );

  // 跳过拉取，直接进入模型配置（对齐 CMP：仅基于已有绑定，不注入任何默认模型）
  const handleSkipFetch = useCallback(() => {
    const configs = createManualCatalogConfigs(initialModels);
    setFetchedModelConfigs(configs);
    setSelectedModelIds(initialModels.map((m) => m.provider_model_id));
    setFetchError(null);
    setCurrentStep('SELECT_MODELS');
  }, [initialModels]);

  // 当前表单对应的草稿 Provider（未保存，用于只读探测）
  const buildDraftProvider = useCallback((): Provider => ({
    id: providerId,
    name: name.trim() || 'Custom Provider',
    protocol,
    base_url: baseUrl.trim(),
    api_key: apiKey.trim() || undefined,
    models_endpoint: modelsEndpoint.trim() || undefined,
    generate_endpoint: generateEndpoint.trim() || undefined,
    connect_timeout_ms: resolveTimeoutMs(connectTimeoutSeconds, 30, 1),
    stream_idle_timeout_ms: resolveTimeoutMs(streamIdleTimeoutSeconds, 600, 5),
    request_timeout_ms: resolveTimeoutMs(requestTimeoutSeconds, 600, 1),
    max_retries: resolveMaxRetries(maxRetriesText),
    retry_delay_ms: 1000,
    enabled: true,
  }), [
    providerId,
    name,
    protocol,
    baseUrl,
    apiKey,
    modelsEndpoint,
    generateEndpoint,
    connectTimeoutSeconds,
    streamIdleTimeoutSeconds,
    requestTimeoutSeconds,
    maxRetriesText,
  ]);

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
      // 编辑已有供应商时：同 ID 模型保留用户已配置的限额/能力/推理，未被上游返回的本地模型也保留
      const existingById = new Map(createManualCatalogConfigs(initialModels).map((config) => [config.id, config]));
      const discoveredModels = discovered.map((item) => {
        const prior = existingById.get(item.id);
        if (prior) {
          existingById.delete(item.id);
          return prior;
        }
        const base = createManualCatalogModel(item.id, item.display_name || item.id, vendor);
        return {
          ...base,
          inputTokenLimit: item.input_token_limit ?? item.context_window ?? base.inputTokenLimit,
          outputTokenLimit: item.output_token_limit ?? item.max_tokens ?? base.outputTokenLimit,
          isVision: item.supports_vision ?? base.isVision,
          isTools: item.supports_tools ?? base.isTools,
          isReasoning: item.supports_reasoning ?? base.isReasoning,
          inputModalities:
            item.input_modalities && item.input_modalities.length > 0
              ? item.input_modalities
              : base.inputModalities,
          outputModalities:
            item.output_modalities && item.output_modalities.length > 0
              ? item.output_modalities
              : base.outputModalities,
        } as CatalogModelConfig;
      });

      const preservedModels = Array.from(existingById.values());
      const models = [...discoveredModels, ...preservedModels];
      setFetchedModelConfigs(models);
      setSelectedModelIds(
        Array.from(new Set([...selectedModelIds, ...discovered.map((item) => item.id)]))
      );
      notify.success(
        `已从上游拉取 ${discovered.length} 个模型` +
          (preservedModels.length > 0 ? `，保留 ${preservedModels.length} 个本地模型` : '')
      );
      setCurrentStep('SELECT_MODELS');
    } catch (err: any) {
      setFetchError(err?.message || '拉取模型失败，请检查网络或地址');
    } finally {
      setIsFetching(false);
    }
  }, [baseUrl, buildDraftProvider, initialModels, protocol, selectedModelIds]);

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
      const finalProvider: Provider = {
        id: providerId,
        name: name.trim(),
        protocol,
        base_url: baseUrl.trim(),
        api_key: apiKey.trim() || undefined,
        models_endpoint: modelsEndpoint.trim() || undefined,
        generate_endpoint: generateEndpoint.trim() || undefined,
        connect_timeout_ms: resolveTimeoutMs(connectTimeoutSeconds, 30, 1),
        stream_idle_timeout_ms: resolveTimeoutMs(streamIdleTimeoutSeconds, 600, 5),
        request_timeout_ms: resolveTimeoutMs(requestTimeoutSeconds, 600, 1),
        max_retries: resolveMaxRetries(maxRetriesText),
        retry_delay_ms: 1000,
        enabled: initialProvider ? initialProvider.enabled : true,
      };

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
    baseUrl,
    apiKey,
    modelsEndpoint,
    generateEndpoint,
    connectTimeoutSeconds,
    streamIdleTimeoutSeconds,
    requestTimeoutSeconds,
    maxRetriesText,
    initialProvider,
    fetchedModelConfigs,
    hasIncompleteSelected,
    s,
    onSave,
    onDismiss,
  ]);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} disableBackdropClose={isFetching || isSaving}>
      <div className="flex h-[650px] w-[880px] max-w-full flex-col overflow-hidden rounded-[20px] bg-[var(--md-sys-color-surface-container-high,#FFFFFF)] shadow-2xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)] select-none">
        {/* 顶部标题栏 + 步骤指示器（1:1 对齐 CMP ProviderEditorHeader） */}
        <div className="flex min-h-[58px] shrink-0 items-center justify-between border-b border-slate-200/60 dark:border-slate-800/60 px-[22px] py-3">
          <div className="flex items-center gap-3 min-w-0 flex-1">
            <h2 className="text-base font-bold text-slate-800 dark:text-slate-100 truncate">
              {initialProvider ? `编辑模型服务商 · ${initialProvider.name}` : '添加模型服务商'}
            </h2>
          </div>

          {/* 步骤指示器：小圆数字 + 标签 + 细连接线 */}
          {!isSingleModelMode && (
            <div className="flex items-center gap-1.5">
              {(['SELECT_PRESET', 'CONFIG_CONNECTION', 'SELECT_MODELS'] as const).map((step, index) => {
                const isActive = currentStep === step;
                const isPast = ['SELECT_PRESET', 'CONFIG_CONNECTION', 'SELECT_MODELS'].indexOf(currentStep) > index;
                const labels = ['预设', '连接', '模型'];
                return (
                  <React.Fragment key={step}>
                    <button
                      type="button"
                      onClick={() => {
                        if (!isFetching && (isPast || isActive)) {
                          if (step === 'SELECT_PRESET' && initialProvider) return;
                          setCurrentStep(step);
                        }
                      }}
                      disabled={isFetching || (!isPast && !isActive)}
                      className={`flex items-center gap-1.5 rounded-md px-1.5 py-1 transition-colors ${
                        isPast || isActive ? 'cursor-pointer' : 'cursor-default'
                      }`}
                    >
                      <span
                        className={`flex h-5 w-5 items-center justify-center rounded-full text-[10px] font-bold ${
                          isActive
                            ? 'bg-sky-500 text-white'
                            : 'bg-slate-200 dark:bg-slate-700 text-slate-500 dark:text-slate-400'
                        }`}
                      >
                        {index + 1}
                      </span>
                      <span
                        className={`text-xs font-medium ${
                          isActive
                            ? 'text-sky-600 dark:text-sky-400 font-semibold'
                            : isPast
                              ? 'text-slate-500 dark:text-slate-400'
                              : 'text-slate-400 dark:text-slate-500'
                        }`}
                      >
                        {labels[index]}
                      </span>
                    </button>
                    {index < 2 && (
                      <span className="h-px w-3 bg-slate-200 dark:bg-slate-700" />
                    )}
                  </React.Fragment>
                );
              })}
            </div>
          )}

          <div className="flex min-w-0 flex-1 justify-end">
            <button
              type="button"
              onClick={onDismiss}
              className="flex h-8 w-8 items-center justify-center rounded-full text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer transition-colors"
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
              onNameChange={setName}
              protocol={protocol}
              onProtocolChange={setProtocol}
              baseUrl={baseUrl}
              onBaseUrlChange={setBaseUrl}
              apiKey={apiKey}
              onApiKeyChange={setApiKey}
              modelsEndpoint={modelsEndpoint}
              onModelsEndpointChange={setModelsEndpoint}
              generateEndpoint={generateEndpoint}
              onGenerateEndpointChange={setGenerateEndpoint}
              connectTimeoutSeconds={connectTimeoutSeconds}
              onConnectTimeoutSecondsChange={setConnectTimeoutSeconds}
              streamIdleTimeoutSeconds={streamIdleTimeoutSeconds}
              onStreamIdleTimeoutSecondsChange={setStreamIdleTimeoutSeconds}
              requestTimeoutSeconds={requestTimeoutSeconds}
              onRequestTimeoutSecondsChange={setRequestTimeoutSeconds}
              maxRetriesText={maxRetriesText}
              onMaxRetriesTextChange={setMaxRetriesText}
              fetchError={fetchError}
              isFetching={isFetching}
              onBaseUrlBlur={handleBaseUrlBlur}
              onSkipFetch={handleSkipFetch}
            />
          )}

          {currentStep === 'SELECT_MODELS' && (
            <ProviderModelSelectionStep
              fetchedModelConfigs={fetchedModelConfigs}
              selectedModelIds={selectedModelIds}
              onSelectedModelIdsChange={setSelectedModelIds}
              isSingleModelMode={isSingleModelMode}
              protocol={protocol}
              onConfigureReasoning={setReasoningModelId}
              onUpdateModelConfig={(cfg) => {
                setFetchedModelConfigs((prev) =>
                  prev.map((item) => (item.id === cfg.id ? cfg : item))
                );
              }}
              onBatchUpdateModelConfigs={(cfgs) => {
                const map = new Map(cfgs.map((c) => [c.id, c]));
                setFetchedModelConfigs((prev) =>
                  prev.map((item) => map.get(item.id) || item)
                );
              }}
              onAddNewModel={(newCfg) => {
                setFetchedModelConfigs((prev) => [...prev, newCfg]);
                setSelectedModelIds((prev) => [...prev, newCfg.id]);
              }}
              onRemoveModel={(modelId) => {
                setFetchedModelConfigs((prev) => prev.filter((item) => item.id !== modelId));
                setSelectedModelIds((prev) => prev.filter((id) => id !== modelId));
              }}
              defaultVendor={vendorLabelOf(protocol)}
              onTestModel={handleTestModel}
            />
          )}
        </div>

        {/* 底部保存与导航控制条（1:1 对齐 CMP ProviderEditorFooter：透明背景、仅顶部分隔线） */}
        <div className="flex h-[58px] shrink-0 items-center justify-between border-t border-slate-200/60 dark:border-slate-800/60 px-[22px]">
          {/* 左侧：上一步 */}
          <div className="flex items-center gap-2">
            {saveError ? (
              <span className="text-xs text-rose-600 dark:text-rose-400 font-medium">
                {saveError}
              </span>
            ) : (
              <>
                {!isSingleModelMode && currentStep === 'CONFIG_CONNECTION' && initialProvider == null && (
                  <button
                    type="button"
                    onClick={() => setCurrentStep('SELECT_PRESET')}
                    disabled={isFetching || isSaving}
                    className="h-[38px] px-3 rounded-lg text-sm font-semibold text-sky-600 dark:text-sky-400 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40 cursor-pointer transition-colors"
                  >
                    {s.providerPrevStep}
                  </button>
                )}
                {!isSingleModelMode && currentStep === 'SELECT_MODELS' && (
                  <button
                    type="button"
                    onClick={() => setCurrentStep('CONFIG_CONNECTION')}
                    disabled={isFetching || isSaving}
                    className="h-[38px] px-3 rounded-lg text-sm font-semibold text-sky-600 dark:text-sky-400 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40 cursor-pointer transition-colors"
                  >
                    {s.providerPrevStep}
                  </button>
                )}
              </>
            )}
          </div>

          {/* 右侧：已选数量 / debug / 跳过 / 取消 / 主按钮 */}
          <div className="flex items-center gap-2.5">
            {currentStep === 'SELECT_MODELS' && !isSingleModelMode && (
              <span className="text-xs text-slate-500 dark:text-slate-400">
                {selectedModelIds.length > 0
                  ? s.providerFilterSelected.replace('$count', String(selectedModelIds.length))
                  : s.providerNoModelsEmpty}
              </span>
            )}

            {isDebugMode && currentStep !== 'SELECT_PRESET' && (
              <button
                type="button"
                onClick={handleDebugCatalog}
                disabled={isFetching || isDebugFetching || isSaving || !name.trim() || !baseUrl.trim()}
                className="flex h-[38px] items-center gap-1.5 px-3 rounded-lg text-xs font-medium text-slate-600 dark:text-slate-300 bg-white dark:bg-slate-800 border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-750 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {isDebugFetching ? <Loader2 size={14} className="animate-spin" /> : null}
                {s.providerViewModelsResponse}
              </button>
            )}

            {currentStep === 'CONFIG_CONNECTION' && (
              <button
                type="button"
                onClick={handleSkipFetch}
                disabled={isFetching || isSaving || !name.trim() || !baseUrl.trim()}
                className="h-[38px] px-4 rounded-lg text-sm font-medium text-slate-700 dark:text-slate-200 bg-white dark:bg-slate-800 border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-750 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {s.providerSkipFetchManualAdd}
              </button>
            )}

            <button
              type="button"
              onClick={onDismiss}
              disabled={isFetching || isSaving}
              className="h-[38px] px-4 rounded-lg text-sm font-semibold text-slate-600 dark:text-slate-300 bg-white dark:bg-slate-800 border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-750 disabled:opacity-40 cursor-pointer transition-colors"
            >
              {s.commonCancel}
            </button>

            {currentStep === 'CONFIG_CONNECTION' && (
              <button
                type="button"
                onClick={handleFetchModels}
                disabled={isFetching || isSaving || !name.trim() || !baseUrl.trim()}
                className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-white bg-sky-500 hover:bg-sky-600 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {isFetching ? <Loader2 size={14} className="animate-spin" /> : null}
                <span>{isFetching ? s.modelsFetchingModels : s.modelsFetchModels}</span>
              </button>
            )}

            {currentStep === 'SELECT_MODELS' && hasIncompleteSelected && (
              <span className="text-xs text-amber-600 dark:text-amber-400">
                {s.providerTokenLimitRequiredPrompt}
              </span>
            )}

            {currentStep === 'SELECT_MODELS' && (
              <button
                type="button"
                onClick={handleFinalSave}
                disabled={isSaving || selectedModelIds.length === 0 || hasIncompleteSelected}
                className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-white bg-sky-500 hover:bg-sky-600 disabled:opacity-40 cursor-pointer transition-colors"
              >
                {isSaving ? <Loader2 size={14} className="animate-spin" /> : null}
                <span>{s.commonSave}</span>
              </button>
            )}
          </div>
        </div>
      </div>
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
              }}
            />
          );
        })()}
    </StudioModalBackdrop>
  );
};
