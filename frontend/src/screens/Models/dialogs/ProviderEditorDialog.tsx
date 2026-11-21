import React, { useCallback, useEffect, useReducer, useRef, useState } from 'react';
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
} from '../../../domain/model/providerUtils';
import {
  buildFinalProviderModelBindings,
  vendorLabelOf,
} from '../configMapper';
import { parseServiceAccountJson } from '../serviceAccountParser';
import type {
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
  PresetProviderTemplate,
} from '../../../domain/model/types';
import { useVertexCredentials } from './useVertexCredentials';
import { useProviderModelDiscovery } from './useProviderModelDiscovery';

export interface ProviderEditorDialogProps {
  initialProvider?: Provider | null;
  initialModels?: ProviderModelBinding[];
  editingSingleModel?: ProviderModelBinding | null;
  isDebugMode?: boolean;
  onDismiss: () => void;
  onSave: (provider: Provider, models: ProviderModelBinding[]) => Promise<string | null>;
  onViewModelCatalog?: (rawBody: string) => void;
}

interface ProviderFormDraft {
  currentStep: ProviderEditStep;
  selectedPresetId: string | null;
  providerId: string;
  name: string;
  protocol: ProviderProtocol;
  baseUrl: string;
  apiKey: string;
  credentialsFile: string;
  droppedCredentialsJson: string;
  inlineServiceAccountEmail: string | null;
  vertexAuthMode: VertexAuthMode;
  gcpProjectId: string;
  gcpLocation: string;
  modelsEndpoint: string;
  generateEndpoint: string;
  connectTimeoutSeconds: string;
  streamIdleTimeoutSeconds: string;
  requestTimeoutSeconds: string;
  maxRetriesText: string;
  isDirty: boolean;
  saveError: string | null;
}

type ProviderFormAction =
  | { type: 'PATCH'; patch: Partial<ProviderFormDraft>; markDirty?: boolean };

function createInitialProviderFormDraft(
  initialProvider: Provider | null,
  isSingleModelMode: boolean,
): ProviderFormDraft {
  const initialInlineSa = initialProvider?.api_key
    ? parseServiceAccountJson(initialProvider.api_key)
    : null;
  return {
    currentStep: isSingleModelMode
      ? 'SELECT_MODELS'
      : initialProvider
        ? 'CONFIG_CONNECTION'
        : 'SELECT_PRESET',
    selectedPresetId: initialProvider?.base_url
      ? detectPresetId(initialProvider.base_url, [])
      : null,
    providerId: initialProvider?.id || `p_${Date.now().toString(36)}`,
    name: initialProvider?.name || '',
    protocol: (initialProvider?.protocol as ProviderProtocol) || 'openai_chat_completions',
    baseUrl: initialProvider?.base_url || '',
    apiKey: initialInlineSa ? '' : initialProvider?.api_key || '',
    credentialsFile: initialProvider?.credentials_file || '',
    droppedCredentialsJson: initialInlineSa ? initialProvider?.api_key || '' : '',
    inlineServiceAccountEmail: initialInlineSa?.clientEmail || null,
    vertexAuthMode:
      initialProvider?.credentials_file || initialInlineSa
        ? 'service_account'
        : initialProvider?.api_key
          ? 'api_key'
          : 'service_account',
    gcpProjectId: initialProvider?.gcp_project_id || '',
    gcpLocation: initialProvider?.gcp_location || '',
    modelsEndpoint: initialProvider?.models_endpoint || '',
    generateEndpoint: initialProvider?.generate_endpoint || '',
    connectTimeoutSeconds: initialProvider?.connect_timeout_ms
      ? String(Math.round(initialProvider.connect_timeout_ms / 1000))
      : '30',
    streamIdleTimeoutSeconds: initialProvider?.stream_idle_timeout_ms
      ? String(Math.round(initialProvider.stream_idle_timeout_ms / 1000))
      : '600',
    requestTimeoutSeconds: initialProvider?.request_timeout_ms
      ? String(Math.round(initialProvider.request_timeout_ms / 1000))
      : '600',
    maxRetriesText:
      initialProvider?.max_retries !== undefined ? String(initialProvider.max_retries) : '2',
    isDirty: false,
    saveError: null,
  };
}

function providerFormReducer(
  state: ProviderFormDraft,
  action: ProviderFormAction,
): ProviderFormDraft {
  switch (action.type) {
    case 'PATCH':
      return {
        ...state,
        ...action.patch,
        ...(action.markDirty ? { isDirty: true, saveError: null } : {}),
      };
    default:
      return state;
  }
}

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
  const [presets, setPresets] = useState<PresetProviderTemplate[]>([]);
  const [isSaving, setIsSaving] = useState<boolean>(false);
  const [showDiscardConfirm, setShowDiscardConfirm] = useState<boolean>(false);

  const [draft, dispatch] = useReducer(providerFormReducer, undefined, () =>
    createInitialProviderFormDraft(initialProvider, isSingleModelMode)
  );
  const {
    currentStep,
    selectedPresetId,
    providerId,
    name,
    protocol,
    baseUrl,
    apiKey,
    gcpProjectId,
    gcpLocation,
    modelsEndpoint,
    generateEndpoint,
    connectTimeoutSeconds,
    streamIdleTimeoutSeconds,
    requestTimeoutSeconds,
    maxRetriesText,
    isDirty,
    saveError,
  } = draft;

  const patchDraft = useCallback(
    (patch: Partial<ProviderFormDraft>, markDirty = false) => {
      dispatch({ type: 'PATCH', patch, markDirty });
    },
    [],
  );

  const markDirty = useCallback(() => {
    patchDraft({}, true);
  }, [patchDraft]);

  const lastAutoEndpointsRef = useRef(
    suggestedEndpoints(
      initialProvider?.base_url || '',
      (initialProvider?.protocol as ProviderProtocol) || 'openai_chat_completions',
    )
  );

  useEffect(() => {
    StudioApi.getProviderPresets()
      .then((data: any[]) => {
        if (data && data.length > 0) setPresets(data);
      })
      .catch((err) => {
        console.warn('Failed to load provider presets:', err);
      });
  }, []);

  const setFetchErrorRef = useRef<(err: string | null) => void>(() => {});

  const { resolvedCredentialsFile, resolvedApiKey, gcpProps } = useVertexCredentials({
    initialProvider,
    draft,
    patchDraft,
    setFetchError: (err) => setFetchErrorRef.current(err),
    dialogTitle: s.providerCredentialsFileDialogTitle,
  });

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

  const buildDraftProvider = useCallback(
    (): Provider => buildProviderPayload(name.trim() || 'Custom Provider', true),
    [buildProviderPayload, name]
  );

  const discovery = useProviderModelDiscovery({
    initialModels,
    editingSingleModel,
    baseUrl,
    protocol,
    buildDraftProvider,
    markDirty,
    setCurrentStep: (step) => patchDraft({ currentStep: step }),
    selectionHintTemplate: s.providerModelSelectionHint,
    onViewModelCatalog,
  });
  setFetchErrorRef.current = discovery.setFetchError;

  const handleSelectPreset = useCallback(
    (preset: PresetProviderTemplate) => {
      const proto = (preset.protocol as ProviderProtocol) || 'openai_chat_completions';
      const { models: sugModels, generate: sugGen } = suggestedEndpoints(
        preset.default_base_url || '',
        proto,
      );
      lastAutoEndpointsRef.current = { models: sugModels, generate: sugGen };
      patchDraft(
        {
          selectedPresetId: preset.id,
          name: preset.name,
          baseUrl: preset.default_base_url || '',
          protocol: proto,
          modelsEndpoint: sugModels,
          generateEndpoint: sugGen,
          currentStep: 'CONFIG_CONNECTION',
          ...(preset.id === 'vertex_ai'
            ? {
                gcpLocation: gcpLocation.trim() ? gcpLocation : 'global',
                vertexAuthMode: 'service_account' as const,
              }
            : {}),
        },
        true,
      );
    },
    [patchDraft, gcpLocation],
  );

  const handleSelectCustom = useCallback(
    (initialName?: string) => {
      patchDraft(
        {
          selectedPresetId: null,
          name: initialName && initialName.trim() ? initialName.trim() : name || '自定义服务商',
          currentStep: 'CONFIG_CONNECTION',
        },
        true,
      );
    },
    [name, patchDraft],
  );

  const computeNextEndpoints = useCallback(
    (nextBaseUrl: string, nextProtocol: ProviderProtocol) => {
      const next = suggestedEndpoints(nextBaseUrl, nextProtocol);
      const last = lastAutoEndpointsRef.current;
      const isAuto = (value: string, kind: 'models' | 'generate') =>
        value.trim() === last[kind] || isSuggestedEndpoint(value, baseUrl, kind);
      lastAutoEndpointsRef.current = next;
      return {
        modelsEndpoint: isAuto(modelsEndpoint, 'models') ? next.models : modelsEndpoint,
        generateEndpoint: isAuto(generateEndpoint, 'generate') ? next.generate : generateEndpoint,
      };
    },
    [baseUrl, modelsEndpoint, generateEndpoint],
  );

  const handleBaseUrlBlur = useCallback(
    (val: string) => {
      const normalized = normalizeBaseUrl(val);
      patchDraft(
        {
          baseUrl: normalized,
          ...computeNextEndpoints(normalized, protocol),
        },
        true,
      );
    },
    [protocol, computeNextEndpoints, patchDraft],
  );

  const handleProtocolChange = useCallback(
    (next: ProviderProtocol) => {
      patchDraft(
        {
          protocol: next,
          ...computeNextEndpoints(baseUrl, next),
        },
        true,
      );
    },
    [baseUrl, computeNextEndpoints, patchDraft],
  );

  const handleFinalSave = useCallback(async () => {
    if (!name.trim()) {
      patchDraft({ saveError: '服务商名称不能为空' });
      return;
    }
    const trimmedBaseUrl = baseUrl.trim();
    if (!trimmedBaseUrl) {
      patchDraft({ saveError: '请填写基础接口地址 (Base URL)' });
      return;
    }
    if (!/^https?:\/\//i.test(trimmedBaseUrl)) {
      patchDraft({ saveError: 'Base URL 必须以 http:// 或 https:// 开头' });
      return;
    }
    if (discovery.selectedModelIds.length === 0) {
      patchDraft({ saveError: '请至少选择或配置一个模型' });
      return;
    }
    if (discovery.hasIncompleteSelected) {
      patchDraft({ saveError: s.providerTokenLimitRequiredPrompt });
      return;
    }
    const unknownModels = discovery.selectedModelIds.filter(
      (id) => !discovery.fetchedModelConfigs.some((model) => model.id === id)
    );
    if (unknownModels.length > 0) {
      patchDraft({ saveError: `以下已选模型不在当前列表中：${unknownModels.join('、')}` });
      return;
    }

    setIsSaving(true);
    patchDraft({ saveError: null });
    try {
      const finalProvider: Provider = buildProviderPayload(
        name.trim(),
        initialProvider ? initialProvider.enabled : true
      );
      const bindings = buildFinalProviderModelBindings(
        discovery.fetchedModelConfigs,
        discovery.selectedModelIds,
        initialModels,
        providerId,
        protocol
      );
      const err = await onSave(finalProvider, bindings);
      if (err) {
        patchDraft({ saveError: err });
      } else {
        notify.success(`服务商「${finalProvider.name}」与 ${bindings.length} 款模型已保存`);
        onDismiss();
      }
    } catch (err: any) {
      patchDraft({ saveError: err?.message || '保存服务商失败' });
    } finally {
      setIsSaving(false);
    }
  }, [
    name,
    baseUrl,
    discovery.selectedModelIds,
    discovery.hasIncompleteSelected,
    discovery.fetchedModelConfigs,
    providerId,
    protocol,
    buildProviderPayload,
    initialProvider,
    initialModels,
    s,
    onSave,
    onDismiss,
    patchDraft,
  ]);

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
      ? discovery.fetchedModelConfigs.find((config) => config.id === reasoningModelId) || null
      : null;

  return (
    <>
      <ProviderEditorChrome
        initialProvider={initialProvider}
        isSingleModelMode={isSingleModelMode}
        currentStep={currentStep}
        hasInitialProvider={Boolean(initialProvider)}
        initialModelsCount={initialModels.length}
        selectedModelsCount={discovery.selectedModelIds.length}
        hasIncompleteSelected={discovery.hasIncompleteSelected}
        canProceedConnection={Boolean(name.trim() && baseUrl.trim())}
        isFetching={discovery.isFetching}
        isDebugFetching={discovery.isDebugFetching}
        isSaving={isSaving}
        isDebugMode={isDebugMode}
        saveError={saveError}
        showDiscardConfirm={showDiscardConfirm}
        onSelectStep={(step) => patchDraft({ currentStep: step })}
        onDebugCatalog={discovery.handleDebugCatalog}
        onSkipFetch={discovery.handleSkipFetch}
        onRequestDismiss={requestDismiss}
        onConfirmDiscard={() => {
          setShowDiscardConfirm(false);
          onDismiss();
        }}
        onCancelDiscard={() => setShowDiscardConfirm(false)}
        onFetchModels={discovery.handleFetchModels}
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
            onNameChange={(val) => patchDraft({ name: val }, true)}
            protocol={protocol}
            onProtocolChange={handleProtocolChange}
            baseUrl={baseUrl}
            onBaseUrlChange={(val) => patchDraft({ baseUrl: val }, true)}
            apiKey={apiKey}
            onApiKeyChange={(val) => patchDraft({ apiKey: val }, true)}
            modelsEndpoint={modelsEndpoint}
            onModelsEndpointChange={(val) => patchDraft({ modelsEndpoint: val }, true)}
            generateEndpoint={generateEndpoint}
            onGenerateEndpointChange={(val) => patchDraft({ generateEndpoint: val }, true)}
            connectTimeoutSeconds={connectTimeoutSeconds}
            onConnectTimeoutSecondsChange={(val) => patchDraft({ connectTimeoutSeconds: val }, true)}
            streamIdleTimeoutSeconds={streamIdleTimeoutSeconds}
            onStreamIdleTimeoutSecondsChange={(val) => patchDraft({ streamIdleTimeoutSeconds: val }, true)}
            requestTimeoutSeconds={requestTimeoutSeconds}
            onRequestTimeoutSecondsChange={(val) => patchDraft({ requestTimeoutSeconds: val }, true)}
            maxRetriesText={maxRetriesText}
            onMaxRetriesTextChange={(val) => patchDraft({ maxRetriesText: val }, true)}
            fetchError={discovery.fetchError}
            isFetching={discovery.isFetching}
            onBaseUrlBlur={handleBaseUrlBlur}
            onSkipFetch={discovery.handleSkipFetch}
            onSubmit={() => {
              if (!discovery.isFetching && !isSaving && name.trim() && baseUrl.trim()) {
                void discovery.handleFetchModels();
              }
            }}
            gcp={gcpProps}
          />
        )}

        {currentStep === 'SELECT_MODELS' && (
          <ProviderModelSelectionStep
            fetchedModelConfigs={discovery.fetchedModelConfigs}
            selectedModelIds={discovery.selectedModelIds}
            onSelectedModelIdsChange={discovery.setSelectedModelIds}
            isSingleModelMode={isSingleModelMode}
            protocol={protocol}
            onConfigureReasoning={setReasoningModelId}
            onUpdateModelConfig={discovery.handleUpdateModelConfig}
            onUpdateModelTest={discovery.handleUpdateModelTest}
            onBatchUpdateModelConfigs={discovery.handleBatchUpdateModelConfigs}
            onAddNewModel={discovery.handleAddNewModel}
            onRemoveModel={discovery.handleRemoveModel}
            defaultVendor={vendorLabelOf(protocol)}
            onTestModel={discovery.handleTestModel}
          />
        )}
      </ProviderEditorChrome>
      {reasoningModelConfig && reasoningModelId && (
        <ReasoningConfigDialog
          modelName={reasoningModelConfig.name}
          protocol={protocol}
          outputTokenLimit={reasoningModelConfig.outputTokenLimit}
          initialDraft={reasoningModelConfig.reasoningDraft}
          onDismiss={() => setReasoningModelId(null)}
          onConfirm={(reasoningDraft) => {
            discovery.handleConfirmReasoning(reasoningModelId, reasoningDraft);
            setReasoningModelId(null);
          }}
        />
      )}
    </>
  );
};
