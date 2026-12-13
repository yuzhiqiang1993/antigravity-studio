import { resolveEditorTarget, tryParseUrl, type EditorOptions, type useEditorDraft, type useEditorDiscovery } from './useProviderEditorDraft';
import { useCallback, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { suggestedEndpoints } from '../../../domain/model/providerUtils';
import {
  buildFinalProviderModelBindings,
} from '../lib/configMapper';
import type {
  Provider, ProviderProtocol,
} from '../../../domain/model/types';
import type { ProviderPresetTemplate } from '../../../types/ipc';

export function usePresetAndEndpointChanges(form: ReturnType<typeof useEditorDraft>) {
  const { s } = useTranslation();
  const {
    name, protocol, baseUrl, gcpLocation, modelsEndpoint, generateEndpoint, patchDraft, commitTarget,
    lastAutoEndpointsRef,
  } = form;

  const handleSelectPreset = useCallback(
    (preset: ProviderPresetTemplate) => {
      const proto = (preset.protocol as ProviderProtocol) || 'openai_chat_completions';
      const { models: sugModels, generate: sugGen } = suggestedEndpoints(
        preset.default_base_url || '',
        proto,
      );
      lastAutoEndpointsRef.current = { models: sugModels, generate: sugGen };
      commitTarget(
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

              }
            : {}),
        },
      );
    },
    [commitTarget, gcpLocation],
  );

  const handleSelectCustom = useCallback(
    (initialName?: string) => {
      patchDraft(
        {
          selectedPresetId: null,
          name: initialName && initialName.trim() ? initialName.trim() : name || s.settingsSubagentSourceCustom,
          currentStep: 'CONFIG_CONNECTION',
        },
        true,
      );
    },
    [name, patchDraft, s.settingsSubagentSourceCustom],
  );

  const commitEndpoints = useCallback(
    (baseUrl: string, protocol: ProviderProtocol) => {
      const { target, autoEndpoints } = resolveEditorTarget(
        { baseUrl, protocol, modelsEndpoint, generateEndpoint }, lastAutoEndpointsRef.current,
      );
      lastAutoEndpointsRef.current = autoEndpoints;
      commitTarget(target);
    },
    [modelsEndpoint, generateEndpoint, lastAutoEndpointsRef, commitTarget],
  );

  const handleBaseUrlBlur = useCallback(
    (val: string) => commitEndpoints(val, protocol), [protocol, commitEndpoints],
  );

  const handleProtocolChange = useCallback(
    (next: ProviderProtocol) => commitEndpoints(baseUrl, next), [baseUrl, commitEndpoints],
  );

  return { handleSelectPreset, handleSelectCustom, handleBaseUrlBlur, handleProtocolChange };
}

export function useProviderSave(
  props: EditorOptions,
  form: ReturnType<typeof useEditorDraft>,
  catalog: ReturnType<typeof useEditorDiscovery>,
) {
  const { initialProvider, initialModels, onDismiss, onSave } = props;
  const { s, t, language, providerId, name, protocol, submissionTarget: { baseUrl }, patchDraft } = form;
  const { buildProviderPayload, discovery } = catalog;

  const [isSaving, setIsSaving] = useState<boolean>(false);
  const handleFinalSave = useCallback(async () => {
    if (!name.trim()) {
      patchDraft({ saveError: s.providerNameRequired });
      return;
    }
    if (!baseUrl) {
      patchDraft({ saveError: s.providerBaseUrlRequired });
      return;
    }
    const parsedBase = tryParseUrl(baseUrl);
    if (!parsedBase || (parsedBase.protocol !== 'http:' && parsedBase.protocol !== 'https:')) {
      patchDraft({ saveError: s.providerBaseUrlInvalid });
      return;
    }
    if (discovery.selectedModelIds.length === 0) {
      patchDraft({ saveError: s.providerModelsRequired });
      return;
    }
    if (discovery.hasIncompleteSelected) {
      patchDraft({ saveError: s.providerTokenLimitRequiredPrompt });
      return;
    }
    const available = new Set(discovery.fetchedModelConfigs.map((model) => model.id));
    const unknownModels = discovery.selectedModelIds.filter((id) => !available.has(id));
    if (unknownModels.length > 0) {
      patchDraft({ saveError: t('providerModelsMissing', { models: unknownModels.join(language === 'en-US' ? ', ' : '、') }) });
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
        notify.success(t('providerSaved', { name: finalProvider.name, count: bindings.length }));
        onDismiss();
      }
    } catch (err: unknown) {
      patchDraft({ saveError: readErrorMessage(err) || s.providerSaveFailed });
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
    t,
    language,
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
