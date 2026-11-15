import React, { useState, useEffect, useCallback, useRef } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { ReasoningConfigDialog } from './ReasoningConfigDialog';
import { ProviderPresetStep } from './ProviderPresetStep';
import { ProviderConnectionStep, type VertexAuthMode } from './ProviderConnectionStep';
import { ProviderModelSelectionStep } from './ProviderModelSelectionStep';
import { ProviderEditorChrome, type ProviderEditStep } from './ProviderEditorChrome';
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
  createManualCatalogConfigs,
  buildFinalProviderModelBindings,
  mergeDiscoveredCatalogModels,
  parseServiceAccountJson,
  vendorLabelOf,
} from '../configMapper';
import type {
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
  CatalogModelConfig,
  PresetProviderTemplate,
} from '../types';

export interface ProviderEditorDialogProps {
  initialProvider?: Provider | null;
  initialModels?: ProviderModelBinding[];
  editingSingleModel?: ProviderModelBinding | null;
  isDebugMode?: boolean;
  onDismiss: () => void;
  onSave: (provider: Provider, models: ProviderModelBinding[]) => Promise<string | null>;
  onViewModelCatalog?: (rawBody: string) => void;
}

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

  const bindField = <T,>(setter: React.Dispatch<React.SetStateAction<T>>) => (val: T) => {
    setter(val);
    markDirty();
  };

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

      const { models, preservedCount } = mergeDiscoveredCatalogModels(
        discovered,
        fetchedModelConfigs,
        protocol,
      );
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
            (preservedCount > 0 ? `，保留 ${preservedCount} 个本地模型` : '')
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

  const reasoningModelConfig =
    reasoningModelId !== null
      ? fetchedModelConfigs.find((config) => config.id === reasoningModelId) || null
      : null;

  return (
    <>
      <ProviderEditorChrome
        initialProvider={initialProvider}
        isSingleModelMode={isSingleModelMode}
        currentStep={currentStep}
        hasInitialProvider={Boolean(initialProvider)}
        initialModelsCount={initialModels.length}
        selectedModelsCount={selectedModelIds.length}
        hasIncompleteSelected={hasIncompleteSelected}
        canProceedConnection={Boolean(name.trim() && baseUrl.trim())}
        isFetching={isFetching}
        isDebugFetching={isDebugFetching}
        isSaving={isSaving}
        isDebugMode={isDebugMode}
        saveError={saveError}
        showDiscardConfirm={showDiscardConfirm}
        onSelectStep={setCurrentStep}
        onDebugCatalog={handleDebugCatalog}
        onSkipFetch={handleSkipFetch}
        onRequestDismiss={requestDismiss}
        onConfirmDiscard={() => {
          setShowDiscardConfirm(false);
          onDismiss();
        }}
        onCancelDiscard={() => setShowDiscardConfirm(false)}
        onFetchModels={handleFetchModels}
        onFinalSave={handleFinalSave}
      >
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
            onNameChange={bindField(setName)}
            protocol={protocol}
            onProtocolChange={handleProtocolChange}
            baseUrl={baseUrl}
            onBaseUrlChange={bindField(setBaseUrl)}
            apiKey={apiKey}
            onApiKeyChange={bindField(setApiKey)}
            modelsEndpoint={modelsEndpoint}
            onModelsEndpointChange={bindField(setModelsEndpoint)}
            generateEndpoint={generateEndpoint}
            onGenerateEndpointChange={bindField(setGenerateEndpoint)}
            connectTimeoutSeconds={connectTimeoutSeconds}
            onConnectTimeoutSecondsChange={bindField(setConnectTimeoutSeconds)}
            streamIdleTimeoutSeconds={streamIdleTimeoutSeconds}
            onStreamIdleTimeoutSecondsChange={bindField(setStreamIdleTimeoutSeconds)}
            requestTimeoutSeconds={requestTimeoutSeconds}
            onRequestTimeoutSecondsChange={bindField(setRequestTimeoutSeconds)}
            maxRetriesText={maxRetriesText}
            onMaxRetriesTextChange={bindField(setMaxRetriesText)}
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
              onProjectIdChange: bindField(setGcpProjectId),
              location: gcpLocation,
              onLocationChange: bindField(setGcpLocation),
            }}
          />
        )}

        {currentStep === 'SELECT_MODELS' && (
          <ProviderModelSelectionStep
            fetchedModelConfigs={fetchedModelConfigs}
            selectedModelIds={selectedModelIds}
            onSelectedModelIdsChange={bindField(setSelectedModelIds)}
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
      </ProviderEditorChrome>
      {reasoningModelConfig && (
        <ReasoningConfigDialog
          modelName={reasoningModelConfig.name}
          protocol={protocol}
          outputTokenLimit={reasoningModelConfig.outputTokenLimit}
          initialDraft={reasoningModelConfig.reasoningDraft}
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
      )}
    </>
  );
};
