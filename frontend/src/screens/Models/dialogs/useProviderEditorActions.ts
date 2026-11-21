import type { useEditorDraft, useEditorDiscovery } from './useProviderEditorDraft';
import type { EditorOptions } from './ProviderEditorDialog';
import { useCallback, useState } from 'react';
import { notify } from '../../../stores/useNotificationStore';
import {
  suggestedEndpoints,
  isSuggestedEndpoint,
  normalizeBaseUrl,
} from '../../../domain/model/providerUtils';
import {
  buildFinalProviderModelBindings,
} from '../configMapper';
import type {
  Provider, ProviderProtocol,
  PresetProviderTemplate,
} from '../../../domain/model/types';

export function usePresetAndEndpointChanges(form: ReturnType<typeof useEditorDraft>) {
  const {
    name, protocol, baseUrl, gcpLocation, modelsEndpoint, generateEndpoint, patchDraft,
    lastAutoEndpointsRef,
  } = form;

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

  return { handleSelectPreset, handleSelectCustom, handleBaseUrlBlur, handleProtocolChange };
}

export function useProviderSave(
  props: EditorOptions,
  form: ReturnType<typeof useEditorDraft>,
  catalog: ReturnType<typeof useEditorDiscovery>,
) {
  const { initialProvider, initialModels, onDismiss, onSave } = props;
  const { s, providerId, name, protocol, baseUrl, patchDraft } = form;
  const { buildProviderPayload, discovery } = catalog;

  const [isSaving, setIsSaving] = useState<boolean>(false);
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

  return { isSaving, handleFinalSave };
}

export function useEditorDismiss(
  props: EditorOptions,
  form: ReturnType<typeof useEditorDraft>,
  catalog: ReturnType<typeof useEditorDiscovery>,
  save: ReturnType<typeof useProviderSave>,
) {
  const { initialProvider, onDismiss } = props;
  const {
    setShowDiscardConfirm, currentStep, name, protocol, baseUrl, gcpProjectId, gcpLocation,
    modelsEndpoint, generateEndpoint, isDirty,
  } = form;
  const { resolvedCredentialsFile, resolvedApiKey } = catalog;
  const { isSaving } = save;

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

  return { requestDismiss };
}
