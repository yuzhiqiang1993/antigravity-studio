import { useCallback, useEffect, useReducer, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { type VertexAuthMode } from './ProviderConnectionStep';
import { type ProviderEditStep } from './ProviderEditorChrome';
import {
  suggestedEndpoints, detectPresetId,
  resolveTimeoutMs,
  resolveMaxRetries,
} from '../../../domain/model/providerUtils';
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

export function resolveEditorOptions(input: ProviderEditorDialogProps) {
  const { initialProvider = null, initialModels = [], editingSingleModel = null, isDebugMode = false } = input;
  return { ...input, initialProvider, initialModels, editingSingleModel, isDebugMode };
}

export type EditorOptions = ReturnType<typeof resolveEditorOptions>;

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

export function useEditorDraft(props: EditorOptions) {
  const { initialProvider, editingSingleModel } = props;

  const { s } = useTranslation();
  const isSingleModelMode = editingSingleModel !== null;
  const [reasoningModelId, setReasoningModelId] = useState<string | null>(null);
  const [presets, setPresets] = useState<PresetProviderTemplate[]>([]);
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

  return {
    s, isSingleModelMode, reasoningModelId, setReasoningModelId, presets, showDiscardConfirm,
    setShowDiscardConfirm, draft, currentStep, selectedPresetId, providerId, name, protocol,
    baseUrl, apiKey, gcpProjectId, gcpLocation, modelsEndpoint, generateEndpoint,
    connectTimeoutSeconds, streamIdleTimeoutSeconds, requestTimeoutSeconds, maxRetriesText,
    isDirty, saveError, patchDraft, markDirty, lastAutoEndpointsRef,
  };
}

export function useEditorDiscovery(props: EditorOptions, form: ReturnType<typeof useEditorDraft>) {
  const { initialProvider, initialModels, editingSingleModel, onViewModelCatalog } = props;
  const {
    s, draft, providerId, name, protocol, baseUrl, gcpProjectId, gcpLocation, modelsEndpoint,
    generateEndpoint, connectTimeoutSeconds, streamIdleTimeoutSeconds, requestTimeoutSeconds,
    maxRetriesText, patchDraft, markDirty,
  } = form;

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

  return { resolvedCredentialsFile, resolvedApiKey, gcpProps, buildProviderPayload, discovery };
}
