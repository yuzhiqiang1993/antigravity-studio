import { useEditorDraft, useEditorDiscovery } from './useProviderEditorDraft';
import { usePresetAndEndpointChanges, useProviderSave, useEditorDismiss } from './useProviderEditorActions';
import React from 'react';
import { ReasoningConfigDialog } from './ReasoningConfigDialog';
import { ProviderPresetStep } from './ProviderPresetStep';
import { ProviderConnectionStep } from './ProviderConnectionStep';
import { ProviderModelSelectionStep } from './ProviderModelSelectionStep';
import { ProviderEditorChrome } from './ProviderEditorChrome';
import {
  vendorLabelOf,
} from '../configMapper';
import type {
  Provider,
  ProviderModelBinding,
} from '../../../domain/model/types';

export interface ProviderEditorDialogProps {
  initialProvider?: Provider | null;
  initialModels?: ProviderModelBinding[];
  editingSingleModel?: ProviderModelBinding | null;
  isDebugMode?: boolean;
  onDismiss: () => void;
  onSave: (provider: Provider, models: ProviderModelBinding[]) => Promise<string | null>;
  onViewModelCatalog?: (rawBody: string) => void;
}

function resolveEditorOptions(input: ProviderEditorDialogProps) {
  const { initialProvider = null, initialModels = [], editingSingleModel = null, isDebugMode = false } = input;
  return { ...input, initialProvider, initialModels, editingSingleModel, isDebugMode };
}
export type EditorOptions = ReturnType<typeof resolveEditorOptions>;

function renderConnectionStep(
  form: ReturnType<typeof useEditorDraft>,
  catalog: ReturnType<typeof useEditorDiscovery>,
  endpoints: ReturnType<typeof usePresetAndEndpointChanges>,
  save: ReturnType<typeof useProviderSave>,
) {
  const {
    name, protocol, baseUrl, apiKey, modelsEndpoint, generateEndpoint, connectTimeoutSeconds,
    streamIdleTimeoutSeconds, requestTimeoutSeconds, maxRetriesText, patchDraft,
  } = form;
  const { gcpProps, discovery } = catalog;
  const { handleBaseUrlBlur, handleProtocolChange } = endpoints;
  const { isSaving } = save;

  return (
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
  );
}

export const ProviderEditorDialog: React.FC<ProviderEditorDialogProps> = (input) => {
  const props = resolveEditorOptions(input);
  const { initialProvider, initialModels, isDebugMode, onDismiss } = props;
  const form = useEditorDraft(props);
  const {
    isSingleModelMode, reasoningModelId, setReasoningModelId, presets, showDiscardConfirm,
    setShowDiscardConfirm, currentStep, selectedPresetId, name, protocol, baseUrl, saveError,
    patchDraft,
  } = form;
  const catalog = useEditorDiscovery(props, form);
  const { discovery } = catalog;
  const endpoints = usePresetAndEndpointChanges(form);
  const { handleSelectPreset, handleSelectCustom } = endpoints;
  const save = useProviderSave(props, form, catalog);
  const { isSaving, handleFinalSave } = save;
  const dismiss = useEditorDismiss(props, form, catalog, save);
  const { requestDismiss } = dismiss;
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
          renderConnectionStep(form, catalog, endpoints, save)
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
