import React from 'react';
import { useTranslation } from '../../../i18n';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import type {
  CompressionPolicyTargetType,
  ModelCompressionPolicy,
  ModelMetaInfo,
  ModelTestFailureDetail,
  Provider,
  ProviderModelBinding,
} from '../../../domain/model/types';
import { ProviderEditorDialog } from './ProviderEditorDialog';
import { PolicyEditorDialog } from './PolicyEditorDialog';
import { DebugJsonDialog } from './OfficialCatalogDebugDialog';
import {
  ModelInfoDialog,
  MultimodalDetailDialog,
  ReasoningDetailDialog,
} from './ModelCapabilityDialogs';
import { ModelTestFailureDetailDialog } from './ModelTestFailureDetailDialog';

interface ModelsDialogsHostProps {
  showProviderEditor: boolean;
  editingProvider: Provider | null;
  editingSingleModel: ProviderModelBinding | null;
  initialModels: ProviderModelBinding[];
  isDebugMode: boolean;
  onDismissProviderEditor: () => void;
  onSaveProvider: (provider: Provider, models: ProviderModelBinding[]) => Promise<string | null>;

  policyEditingTarget: {
    targetType: CompressionPolicyTargetType;
    targetId: string;
  } | null;
  policyTargetMeta: {
    displayName: string;
    contextWindow: number | null;
    outputLimit: number | null;
    isCustomModel: boolean;
    initialPolicy: ModelCompressionPolicy | null;
    defaultPolicy: ModelCompressionPolicy;
    hasDefaultPolicy: boolean;
  } | null;
  onDismissPolicyEditor: () => void;
  onSavePolicy: (policy: ModelCompressionPolicy | null) => Promise<boolean>;

  debugJsonState: { title: string; json: string } | null;
  setDebugJsonState: (state: { title: string; json: string } | null) => void;

  activeReasoningModelInfo: { name: string; levels: string[] } | null;
  setActiveReasoningModelInfo: (info: { name: string; levels: string[] } | null) => void;

  activeMultimodalModelInfo: { name: string; supportsVision: boolean } | null;
  setActiveMultimodalModelInfo: (info: { name: string; supportsVision: boolean } | null) => void;

  activeModelMetaInfo: ModelMetaInfo | null;
  setActiveModelMetaInfo: (meta: ModelMetaInfo | null) => void;

  failureDetail: ModelTestFailureDetail | null;
  setFailureDetail: (detail: ModelTestFailureDetail | null) => void;
}

export const ModelsDialogsHost: React.FC<ModelsDialogsHostProps> = ({
  showProviderEditor,
  editingProvider,
  editingSingleModel,
  initialModels,
  isDebugMode,
  onDismissProviderEditor,
  onSaveProvider,
  policyEditingTarget,
  policyTargetMeta,
  onDismissPolicyEditor,
  onSavePolicy,
  debugJsonState,
  setDebugJsonState,
  ...details
}) => {
  const { s } = useTranslation();
  const { copiedKey, triggerCopy, clear } = useCopyFeedback(COPY_FEEDBACK_MS.extended);
  const jsonCopied = copiedKey === 'debug_json';

  return (
    <>
      {showProviderEditor && (
        <ProviderEditorDialog
          initialProvider={editingProvider}
          initialModels={initialModels}
          editingSingleModel={editingSingleModel}
          isDebugMode={isDebugMode}
          onDismiss={onDismissProviderEditor}
          onSave={onSaveProvider}
          onViewModelCatalog={(rawBody) => {
            clear();
            setDebugJsonState({ title: s.providerViewModelsResponse, json: rawBody });
          }}
        />
      )}

      {policyEditingTarget && policyTargetMeta && (
        <PolicyEditorDialog
          modelId={policyEditingTarget.targetId}
          modelDisplayName={policyTargetMeta.displayName}
          initialPolicy={policyTargetMeta.initialPolicy}
          defaultPolicy={policyTargetMeta.defaultPolicy}
          hasDefaultPolicy={policyTargetMeta.hasDefaultPolicy}
          contextWindow={policyTargetMeta.contextWindow}
          outputTokenLimit={policyTargetMeta.outputLimit}
          isCustomModel={policyTargetMeta.isCustomModel}
          onDismiss={onDismissPolicyEditor}
          onSave={onSavePolicy}
        />
      )}

      {debugJsonState && (
        <DebugJsonDialog
          title={debugJsonState.title}
          jsonContent={debugJsonState.json}
          copied={jsonCopied}
          onDismiss={() => {
            setDebugJsonState(null);
            clear();
          }}
          onCopy={() => void triggerCopy('debug_json', debugJsonState.json, s.modelsCopiedJson)}
        />
      )}

      <ModelDetailDialogs {...details} />
    </>
  );
};

function ModelDetailDialogs({
  activeReasoningModelInfo,
  setActiveReasoningModelInfo,
  activeMultimodalModelInfo,
  setActiveMultimodalModelInfo,
  activeModelMetaInfo,
  setActiveModelMetaInfo,
  failureDetail,
  setFailureDetail,
}: Pick<ModelsDialogsHostProps,
  'activeReasoningModelInfo' | 'setActiveReasoningModelInfo' | 'activeMultimodalModelInfo' |
  'setActiveMultimodalModelInfo' | 'activeModelMetaInfo' | 'setActiveModelMetaInfo' |
  'failureDetail' | 'setFailureDetail'
>) {
  return (
    <>
      {activeReasoningModelInfo && (
        <ReasoningDetailDialog
          modelName={activeReasoningModelInfo.name}
          reasoningLevels={activeReasoningModelInfo.levels}
          onDismiss={() => setActiveReasoningModelInfo(null)}
        />
      )}

      {activeMultimodalModelInfo && (
        <MultimodalDetailDialog
          modelName={activeMultimodalModelInfo.name}
          supportsVision={activeMultimodalModelInfo.supportsVision}
          onDismiss={() => setActiveMultimodalModelInfo(null)}
        />
      )}

      {activeModelMetaInfo && (
        <ModelInfoDialog
          meta={activeModelMetaInfo}
          onDismiss={() => setActiveModelMetaInfo(null)}
        />
      )}

      {failureDetail && (
        <ModelTestFailureDetailDialog
          modelName={failureDetail.modelName}
          errorMessage={failureDetail.errorMessage}
          statusCode={failureDetail.statusCode}
          latencyMs={failureDetail.latencyMs}
          isToolTest={failureDetail.isToolTest}
          isFastTest={failureDetail.isFastTest}
          onDismiss={() => setFailureDetail(null)}
          onRetryTest={failureDetail.onRetry}
        />
      )}
    </>
  );
}
