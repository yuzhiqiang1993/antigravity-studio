import { useCallback, useEffect, useReducer, useRef, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';

import { type ProviderEditStep } from './ProviderEditorChrome';
import {
  suggestedEndpoints, normalizeBaseUrl, detectPresetId, isVertexProvider,
  resolveTimeoutMs,
  resolveMaxRetries,
} from '../../../domain/model/providerUtils';
import { parseServiceAccountJson } from '../lib/serviceAccountParser';
import type {
  Provider,
  ProviderModelBinding,
  ProviderProtocol,
} from '../../../domain/model/types';
import type { ProviderPresetTemplate } from '../../../types/ipc';
import { useVertexCredentials, type VertexCredentialsDraftFields } from './useVertexCredentials';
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

interface ProviderTarget {
  baseUrl: string;
  protocol: ProviderProtocol;
  modelsEndpoint: string;
  generateEndpoint: string;
}

type AutoEndpoints = ReturnType<typeof suggestedEndpoints>;

export function resolveEditorTarget(input: ProviderTarget, lastAuto: AutoEndpoints) {
  const baseUrl = normalizeBaseUrl(input.baseUrl);
  const next = suggestedEndpoints(baseUrl, input.protocol);
  const isAuto = (value: string, kind: keyof AutoEndpoints) => !value.trim() || value.trim() === lastAuto[kind];
  const autoModels = isAuto(input.modelsEndpoint, 'models');
  const autoGenerate = isAuto(input.generateEndpoint, 'generate');
  return {
    target: { baseUrl, protocol: input.protocol,
      modelsEndpoint: autoModels ? next.models : input.modelsEndpoint,
      generateEndpoint: autoGenerate ? next.generate : input.generateEndpoint },
    autoEndpoints: { models: autoModels ? next.models : '', generate: autoGenerate ? next.generate : '' },
  };
}

interface ProviderFormDraft extends ProviderTarget, VertexCredentialsDraftFields {
  legacyServiceAccount: boolean;
  serviceAccountTarget: CredentialTarget;
  apiKeyTarget: CredentialTarget;
  currentStep: ProviderEditStep;
  selectedPresetId: string | null;
  providerId: string;
  name: string;
  apiKey: string;

  connectTimeoutSeconds: string;
  streamIdleTimeoutSeconds: string;
  requestTimeoutSeconds: string;
  maxRetriesText: string;
  isDirty: boolean;
  saveError: string | null;
}

type CredentialField = 'serviceAccountTarget' | 'apiKeyTarget';
type ProviderFormAction =
  | { type: 'AUTHORIZE'; field: CredentialField; source: CredentialTarget; target: CredentialTarget }
  | { type: 'PATCH'; patch: Partial<ProviderFormDraft>; lastAuto: AutoEndpoints; markDirty?: boolean; expectedRead?: symbol; commitTarget?: boolean };

// Only a freshly entered credential can fill missing origins when the URL is committed.
// Saved credentials (even malformed ones) never acquire authorization this way.
function credentialTarget(target: ProviderTarget, entered = false) {
  const { baseUrl, modelsEndpoint, generateEndpoint, protocol } = target;
  const base = resolveEndpointOrigin(baseUrl);
  const models = resolveEndpointOrigin(baseUrl, modelsEndpoint);
  const generate = resolveEndpointOrigin(baseUrl, generateEndpoint);
  return { base, models, generate, protocol, pending: entered && !base };
}
type CredentialTarget = ReturnType<typeof credentialTarget>;

function completeTarget(source: CredentialTarget, current: CredentialTarget): CredentialTarget {
  if (!source.pending) return source;
  const base = source.base ?? current.base;
  const models = source.models ?? current.models;
  const generate = source.generate ?? current.generate;
  const protocol = source.models || source.generate ? source.protocol : current.protocol;
  return { base, models, generate, protocol, pending: !base };
}

function savedTarget(provider?: Provider | null): ProviderTarget {
  return {
    baseUrl: provider?.base_url || '',
    protocol: (provider?.protocol as ProviderProtocol) || 'openai_chat_completions',
    modelsEndpoint: provider?.models_endpoint || '',
    generateEndpoint: provider?.generate_endpoint || '',
  };
}

function createInitialProviderFormDraft(
  initialProvider: Provider | null,
  isSingleModelMode: boolean,
): ProviderFormDraft {
  const initialInlineSa = initialProvider?.api_key
    ? parseServiceAccountJson(initialProvider.api_key)
    : null;
  const target = savedTarget(initialProvider);
  return {
    ...target,
    legacyServiceAccount: !!(initialProvider?.credentials_file || initialInlineSa) && !isVertexProvider(target.baseUrl, target.protocol),
    serviceAccountTarget: credentialTarget(target),
    apiKeyTarget: credentialTarget(target),
    fileRead: null, serviceAccountEmail: null, credentialsError: null, autoProjectId: '',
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

function activeCredentialField(draft: ProviderFormDraft): CredentialField {
  return draft.vertexAuthMode === 'service_account' && (draft.legacyServiceAccount || isVertexProvider(draft.baseUrl, draft.protocol))
    ? 'serviceAccountTarget' : 'apiKeyTarget';
}

function providerFormReducer(
  state: ProviderFormDraft,
  action: ProviderFormAction,
): ProviderFormDraft {
  switch (action.type) {
    case 'AUTHORIZE':
      return state[action.field] === action.source ? { ...state, [action.field]: action.target } : state;
    case 'PATCH': {
      const { patch, expectedRead } = action;
      if (expectedRead !== undefined && expectedRead !== state.fileRead) return state;
      const next = { ...state, ...patch, ...(action.markDirty ? { isDirty: true, saveError: null } : {}) };
      const changed = (['baseUrl', 'modelsEndpoint', 'generateEndpoint', 'protocol', 'vertexAuthMode',
        'selectedPresetId', 'currentStep'] as const).some((key) => state[key] !== next[key]);
      if (changed || patch.credentialsFile !== undefined || patch.apiKey !== undefined) next.fileRead = null;
      if (patch.autoProjectId) {
        if (!state.gcpProjectId.trim() || state.gcpProjectId === state.autoProjectId) next.gcpProjectId = patch.autoProjectId;
        else next.autoProjectId = '';
      }
      if (patch.apiKey !== undefined || patch.credentialsFile !== undefined) {
        const enteredTarget = credentialTarget(resolveEditorTarget(next, action.lastAuto).target, true);
        if (patch.apiKey !== undefined) {
          next.apiKeyTarget = enteredTarget;
          next.vertexAuthMode = 'api_key';
        }
        if (patch.credentialsFile !== undefined) next.serviceAccountTarget = enteredTarget;
      }
      if (next.legacyServiceAccount && (next.vertexAuthMode !== 'service_account' || next.protocol !== state.protocol ||
        resolveEndpointOrigin(next.baseUrl) !== state.serviceAccountTarget.base)) next.legacyServiceAccount = false;
      if (next.vertexAuthMode !== 'service_account' ||
        ((state.legacyServiceAccount || isVertexProvider(state.baseUrl, state.protocol)) &&
          !next.legacyServiceAccount && !isVertexProvider(next.baseUrl, next.protocol))) {
        next.credentialsFile = next.droppedCredentialsJson = '';
        next.inlineServiceAccountEmail = next.serviceAccountEmail = next.credentialsError = null;
      }
      if (action.commitTarget) {
        const field = activeCredentialField(next);
        next[field] = completeTarget(next[field], credentialTarget(next));
      }
      return next;
    }
    default:
      return state;
  }
}

export function useEditorDraft(props: EditorOptions) {
  const { initialProvider, editingSingleModel } = props;

  const { s } = useTranslation();
  const isSingleModelMode = editingSingleModel !== null;
  const [reasoningModelId, setReasoningModelId] = useState<string | null>(null);
  const [presets, setPresets] = useState<ProviderPresetTemplate[]>([]);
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

  const lastAutoEndpointsRef = useRef(suggestedEndpoints(
    initialProvider?.base_url || '', (initialProvider?.protocol as ProviderProtocol) || 'openai_chat_completions',
  ));
  const patchDraft = useCallback(
    (patch: Partial<ProviderFormDraft>, markDirty = false, expectedRead?: symbol) => {
      dispatch({ type: 'PATCH', patch, markDirty, expectedRead, lastAuto: lastAutoEndpointsRef.current });
    },
    [],
  );

  const commitTarget = useCallback((patch: Partial<ProviderFormDraft>) => {
    dispatch({ type: 'PATCH', patch, commitTarget: true, markDirty: true, lastAuto: lastAutoEndpointsRef.current });
  }, []);

  const authorize = useCallback((field: CredentialField, source: CredentialTarget, target: CredentialTarget) => {
    dispatch({ type: 'AUTHORIZE', field, source, target });
  }, []);

  const markDirty = useCallback(() => {
    patchDraft({}, true);
  }, [patchDraft]);



  useEffect(() => {
    StudioApi.getProviderPresets()
      .then((data) => {
        if (data && data.length > 0) setPresets(data);
      })
      .catch((err: unknown) => {
        console.warn('Failed to load provider presets:', err);
      });
  }, []);

  return {
    s, isSingleModelMode, reasoningModelId, setReasoningModelId, presets, showDiscardConfirm,
    setShowDiscardConfirm, draft, currentStep, selectedPresetId, providerId, name, protocol,
    baseUrl, apiKey, gcpProjectId, gcpLocation, modelsEndpoint, generateEndpoint,
    connectTimeoutSeconds, streamIdleTimeoutSeconds, requestTimeoutSeconds, maxRetriesText,
    isDirty, saveError, patchDraft, commitTarget, authorize, markDirty, lastAutoEndpointsRef,
    submissionTarget: resolveEditorTarget(draft, lastAutoEndpointsRef.current).target,
  };
}

type ProviderPayloadScope = 'save' | 'models' | 'generate';

const AUTH_OVERRIDE_HEADER_NAMES = new Set([
  'authorization',
  'x-api-key',
  'x-goog-api-key',
  'proxy-authorization',
]);

export function tryParseUrl(raw: string, base?: string): URL | null {
  try {
    return base === undefined ? new URL(raw) : new URL(raw, base);
  } catch {
    return null;
  }
}

function resolveEndpointOrigin(baseUrl: string, endpoint?: string | null): string | null {
  const trimmedBase = baseUrl.trim();
  const trimmedEndpoint = (endpoint ?? '').trim();
  const url = trimmedEndpoint
    ? tryParseUrl(trimmedEndpoint) ?? tryParseUrl(trimmedEndpoint, trimmedBase)
    : tryParseUrl(trimmedBase);
  return url && (url.protocol === 'https:' || url.protocol === 'http:') ? url.origin : null;
}

function stripAuthOverrideHeaders(map?: Record<string, string>): Record<string, string> | undefined {
  if (!map) return undefined;
  const filtered: Record<string, string> = {};
  let count = 0;
  for (const [k, v] of Object.entries(map)) {
    if (AUTH_OVERRIDE_HEADER_NAMES.has(k.trim().toLowerCase())) continue;
    filtered[k] = v;
    count++;
  }
  return count > 0 ? filtered : undefined;
}

function sameTargetOrigins(current: CredentialTarget, source: CredentialTarget, scope: ProviderPayloadScope): boolean {
  const matches = (key: 'base' | 'models' | 'generate') => !!current[key] && source[key] === current[key];
  return scope === 'save' ? matches('base') && matches('models') && matches('generate') : matches(scope);
}

function resolveCredentials(draft: ProviderFormDraft, scope: ProviderPayloadScope) {

  const vertex = isVertexProvider(draft.baseUrl, draft.protocol);
  // 非 Vertex 存量配置也可显式使用服务账号；只在原服务商保留，且让位于用户新填的 Key。
  const field = activeCredentialField(draft);
  const serviceMode = field === 'serviceAccountTarget';
  const file = serviceMode ? draft.credentialsFile.trim() : '';
  let key = draft.apiKey.trim();
  if (serviceMode && vertex) key = file ? '' : draft.droppedCredentialsJson.trim();
  else if (serviceMode && draft.droppedCredentialsJson) key = draft.droppedCredentialsJson.trim();
  if (file || key) {
    const current = credentialTarget(draft);
    const source = completeTarget(draft[field], current);
    if ((serviceMode && source.protocol !== draft.protocol) || !sameTargetOrigins(current, source, scope)) {
      return { resolvedApiKey: '', resolvedCredentialsFile: '', needsRebind: true };
    }
  }
  return { resolvedApiKey: key, resolvedCredentialsFile: file, needsRebind: false };
}

function resolvePreservedCustomHeaders(
  initialProvider: Provider | null,
  target: ProviderTarget,
  curApiKey: string,
  credentialsFile: string,
  scope: ProviderPayloadScope,
): { headers?: Record<string, string>; header_overrides?: Record<string, string> } {
  if (!initialProvider || !sameTargetOrigins(credentialTarget(target), credentialTarget(savedTarget(initialProvider)), scope)) {
    return { headers: undefined, header_overrides: undefined };
  }
  const apiKeyChanged = curApiKey.trim() !== (initialProvider.api_key ?? '').trim();
  if (!apiKeyChanged && credentialsFile === (initialProvider.credentials_file ?? '').trim()) {
    return {
      headers: initialProvider.headers,
      header_overrides: initialProvider.header_overrides,
    };
  }
  return {
    headers: stripAuthOverrideHeaders(initialProvider.headers),
    header_overrides: stripAuthOverrideHeaders(initialProvider.header_overrides),
  };
}

export function useEditorDiscovery(props: EditorOptions, form: ReturnType<typeof useEditorDraft>) {
  const { initialProvider, initialModels, editingSingleModel, onViewModelCatalog } = props;
  const {
    s, name, protocol, patchDraft, markDirty,
  } = form;
  const draft = { ...form.draft, ...form.submissionTarget };

  const setFetchErrorRef = useRef<(err: string | null) => void>(() => {});

  const gcpProps = useVertexCredentials({
    initialProvider,
    draft: form.draft,
    patchDraft,
    invalidFileMessage: s.providerCredentialsInvalidJson,
    setFetchError: (err) => setFetchErrorRef.current(err),
    dialogTitle: s.providerCredentialsFileDialogTitle,
  });

  const buildProviderPayload = useCallback(
    (providerName: string, enabled: boolean, scope: ProviderPayloadScope = 'save'): Provider => {
      const { resolvedCredentialsFile, resolvedApiKey, needsRebind } = resolveCredentials(draft, scope);
      if (needsRebind) {
        throw new Error(s.providerCredentialsTargetChanged);
      }
      const field = activeCredentialField(draft);
      if ((resolvedApiKey || resolvedCredentialsFile) && draft[field].pending) {
        form.authorize(field, draft[field], completeTarget(draft[field], credentialTarget(draft)));
      }
      const preservedHeaders = resolvePreservedCustomHeaders(initialProvider, draft, resolvedApiKey, resolvedCredentialsFile, scope);
      const { providerId, protocol, baseUrl, gcpProjectId, gcpLocation, modelsEndpoint, generateEndpoint,
        connectTimeoutSeconds, streamIdleTimeoutSeconds, requestTimeoutSeconds, maxRetriesText } = draft;
      return {
        ...(initialProvider ?? {}),
        id: providerId,
        name: providerName,
        protocol,
        base_url: baseUrl.trim(),
        api_key: resolvedApiKey || undefined,
        headers: preservedHeaders.headers,
        header_overrides: preservedHeaders.header_overrides,
        credentials_file: resolvedCredentialsFile || undefined,
        gcp_project_id: gcpProjectId.trim() || undefined,
        gcp_location: gcpLocation.trim() || undefined,
        models_endpoint: modelsEndpoint.trim() || undefined,
        generate_endpoint: generateEndpoint.trim() || undefined,
        connect_timeout_ms: resolveTimeoutMs(connectTimeoutSeconds, 30, 1),
        stream_idle_timeout_ms: resolveTimeoutMs(streamIdleTimeoutSeconds, 600, 5),
        request_timeout_ms: resolveTimeoutMs(requestTimeoutSeconds, 600, 1),
        max_retries: resolveMaxRetries(maxRetriesText),
        retry_delay_ms: initialProvider?.retry_delay_ms ?? 1000,
        enabled,
      };
    },
    [initialProvider, draft, form.authorize, s.providerCredentialsTargetChanged]
  );

  const buildDraftProvider = useCallback(
    (target: 'models' | 'generate' = 'models'): Provider =>
      buildProviderPayload(name.trim() || 'Custom Provider', true, target),
    [buildProviderPayload, name]
  );

  const discovery = useProviderModelDiscovery({
    initialModels,
    editingSingleModel,
    baseUrl: draft.baseUrl,
    protocol,
    buildDraftProvider,
    markDirty,
    setCurrentStep: (step) => patchDraft({ currentStep: step }),
    selectionHintTemplate: s.providerModelSelectionHint,
    onViewModelCatalog,
  });
  setFetchErrorRef.current = discovery.setFetchError;

  return { ...resolveCredentials(draft, 'save'), gcpProps, buildProviderPayload, discovery };
}
