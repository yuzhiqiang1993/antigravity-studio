import {
  useModelsScreenState,
  type ModelsScreenProps,
  type ModelsScreenState,
} from './hooks/useModelsScreenState';
import React from 'react';
import { Plus, AlertTriangle } from 'lucide-react';
import { PageHeader } from '../../components/layout/PageHeader';
import { SegmentedTab } from './components/SegmentedTab';
import { OfficialModelsView } from './components/OfficialModelsView';
import { CustomProviderView, type CustomProviderViewProps } from './components/CustomProviderView';
import { ModelsDialogsHost } from './dialogs/ModelsDialogsHost';

export type { ModelsScreenProps };

function renderOfficialCatalog(
  { config, tests, source, dialogs }: ModelsScreenState,
  onNavigateToAccounts: ModelsScreenProps['onNavigateToAccounts'],
  onOpenNetworkSettings: ModelsScreenProps['onOpenNetworkSettings'],
) {
  const { s, activeConfig, accounts, compressionPolicyAssignments } = config;
  const {
    modelTestStatuses, isTestingOfficial, officialTestSummaryText, isOfficialTestSuccess,
    handleTestOfficialConnection,
  } = tests;
  const {
    groupedOfficial, isFetchingOfficial, isUpdatingOfficialHost, officialHostResolution,
    selectedAccountID, accountOptions, sourceReady, unavailableSourceError,
    resolvedFetchError, setOfficialModelsError, handleRefreshOfficial,
    handleSelectOfficialHost, handleSelectOfficialAccount,
    effectiveDisabledCatalogModelIds, handleToggleOfficialGroup,
  } = source;
  const {
    setPolicyEditingTarget, setActiveReasoningModelInfo, setActiveMultimodalModelInfo,
    setActiveModelMetaInfo, handleViewRawJson, handleViewModifiedJson,
  } = dialogs;

  return (
    <OfficialModelsView
      groupedModels={groupedOfficial}
      isFetching={isFetchingOfficial}
      disabledCatalogModelIds={effectiveDisabledCatalogModelIds}
      compressionPolicyAssignments={compressionPolicyAssignments}
      testSummary={officialTestSummaryText}
      isTestSuccess={isOfficialTestSuccess}
      fetchError={resolvedFetchError}
      isTesting={isTestingOfficial}
      hasAccounts={accounts.length > 0}
      isDebugMode={Boolean(activeConfig?.developer_mode)}
      modelTestStatuses={modelTestStatuses}
      hostResolution={officialHostResolution}
      isUpdatingHost={isUpdatingOfficialHost}
      onSelectHost={handleSelectOfficialHost}
      selectedAccountID={selectedAccountID}
      accountOptions={accountOptions}
      onSelectAccount={handleSelectOfficialAccount}
      onTestConnection={() => {
        if (!sourceReady || unavailableSourceError) {
          setOfficialModelsError(unavailableSourceError || s.modelsOfficialWaitingSync);
          return;
        }
        void handleTestOfficialConnection();
      }}
      onRefresh={handleRefreshOfficial}
      onViewRawJson={handleViewRawJson}
      onViewModifiedJson={handleViewModifiedJson}
      onToggleGroup={handleToggleOfficialGroup}
      onEditPolicy={(catalogModelId) => {
        setPolicyEditingTarget({
          targetType: 'official_catalog_model',
          targetId: catalogModelId,
        });
      }}
      onOpenVisionDetail={(name, supportsVision) => {
        setActiveMultimodalModelInfo({ name, supportsVision });
      }}
      onOpenReasoningDetail={(name, levels) => {
        setActiveReasoningModelInfo({ name, levels });
      }}
      onOpenInfoDetail={(meta) => {
        setActiveModelMetaInfo(meta);
      }}
      onNavigateToAccounts={onNavigateToAccounts}
      onOpenNetworkSettings={onOpenNetworkSettings}
    />
  );
}

function CustomProviderRegion({ config, tests, dialogs, changes, tabs }: ModelsScreenState) {
  const { compressionPolicyAssignments } = config;
  const {
    modelTestStatuses, providerTestingIds, providerRetryProgress, handleTestProvider,
    handleTestSingleModel, handleRetryFailedModels, handleOpenTestFailure,
    toolTestStatuses, handleTestTools, handleOpenToolTestFailure,
    fastTestStatuses, handleTestFast, handleOpenFastTestFailure,
  } = tests;
  const {
    setShowProviderEditor, setEditingProvider, setEditingSingleModel, setPolicyEditingTarget,
    setActiveReasoningModelInfo, setActiveMultimodalModelInfo, setActiveModelMetaInfo,
  } = dialogs;
  const {
    handleDeleteProvider,
    handleToggleCustomModel,
    handleToggleCustomModelFast,
    handleDeleteSingleModel,
    savingFastBindingIds,
  } = changes;
  const { currentProvider, currentProviderModels } = tabs;

  const editorActions = React.useMemo<Pick<CustomProviderViewProps,
    'onEditSingleModel' | 'onEditPolicy' | 'onOpenVisionDetail' | 'onOpenReasoningDetail' | 'onOpenInfoDetail'
  >>(() => ({
    onEditSingleModel: (model) => {
      setEditingProvider(currentProvider);
      setEditingSingleModel(model);
      setShowProviderEditor(true);
    },
    onEditPolicy: (targetId) => setPolicyEditingTarget({ targetType: 'provider_model_binding', targetId }),
    onOpenVisionDetail: (name, supportsVision) => setActiveMultimodalModelInfo({ name, supportsVision }),
    onOpenReasoningDetail: (name, levels) => setActiveReasoningModelInfo({ name, levels }),
    onOpenInfoDetail: setActiveModelMetaInfo,
  }), [currentProvider, setEditingProvider, setEditingSingleModel, setShowProviderEditor,
    setPolicyEditingTarget, setActiveMultimodalModelInfo, setActiveReasoningModelInfo, setActiveModelMetaInfo]);

  if (!currentProvider) return null;
  return (
    <CustomProviderView
      provider={currentProvider}
      models={currentProviderModels}
      modelTestStatuses={modelTestStatuses}
      toolTestStatuses={toolTestStatuses}
      fastTestStatuses={fastTestStatuses}
      isProviderTesting={providerTestingIds.has(currentProvider.id)}
      retryProgress={providerRetryProgress[currentProvider.id] ?? null}
      compressionPolicyAssignments={compressionPolicyAssignments}
      onEditProvider={() => {
        setEditingProvider(currentProvider);
        setEditingSingleModel(null);
        setShowProviderEditor(true);
      }}
      onDeleteProvider={() => handleDeleteProvider(currentProvider)}
      onTestProvider={() =>
        handleTestProvider(
          currentProvider.id,
          currentProviderModels.map((model) => model.binding_id)
        )
      }
      onRetryFailedModels={(failedModels) =>
        handleRetryFailedModels(currentProvider.id, failedModels)
      }
      {...editorActions}
      onDeleteSingleModel={handleDeleteSingleModel}
      onTestSingleModel={handleTestSingleModel}
      onOpenTestFailure={handleOpenTestFailure}
      onTestTools={handleTestTools}
      onOpenToolTestFailure={handleOpenToolTestFailure}
      onTestFast={handleTestFast}
      onOpenFastTestFailure={handleOpenFastTestFailure}
      onToggleModelEnabled={handleToggleCustomModel}
      onToggleModelFast={handleToggleCustomModelFast}
      savingFastBindingIds={savingFastBindingIds}
    />
  );
}

function renderModelsDialogs({ config, tests, dialogs, changes }: ModelsScreenState) {
  const { activeConfig, bindingsByProvider } = config;
  const { failureDetail, setFailureDetail } = tests;
  const {
    showProviderEditor, setShowProviderEditor, editingProvider, setEditingProvider,
    editingSingleModel, setEditingSingleModel, policyEditingTarget, setPolicyEditingTarget,
    debugJsonState, setDebugJsonState, activeReasoningModelInfo, setActiveReasoningModelInfo,
    activeMultimodalModelInfo, setActiveMultimodalModelInfo, activeModelMetaInfo,
    setActiveModelMetaInfo,
  } = dialogs;
  const { handleSaveProvider, policyTargetMeta, handleSavePolicy } = changes;

  return (
    <ModelsDialogsHost
      showProviderEditor={showProviderEditor}
      editingProvider={editingProvider}
      editingSingleModel={editingSingleModel}
      initialModels={editingProvider ? bindingsByProvider.get(editingProvider.id) ?? [] : []}
      isDebugMode={Boolean(activeConfig?.developer_mode)}
      onDismissProviderEditor={() => {
        setShowProviderEditor(false);
        setEditingProvider(null);
        setEditingSingleModel(null);
      }}
      onSaveProvider={handleSaveProvider}
      policyEditingTarget={policyEditingTarget}
      policyTargetMeta={policyTargetMeta}
      onDismissPolicyEditor={() => setPolicyEditingTarget(null)}
      onSavePolicy={handleSavePolicy}
      debugJsonState={debugJsonState}
      setDebugJsonState={setDebugJsonState}
      activeReasoningModelInfo={activeReasoningModelInfo}
      setActiveReasoningModelInfo={setActiveReasoningModelInfo}
      activeMultimodalModelInfo={activeMultimodalModelInfo}
      setActiveMultimodalModelInfo={setActiveMultimodalModelInfo}
      activeModelMetaInfo={activeModelMetaInfo}
      setActiveModelMetaInfo={setActiveModelMetaInfo}
      failureDetail={failureDetail}
      setFailureDetail={setFailureDetail}
    />
  );
}

export const ModelsScreen: React.FC<ModelsScreenProps> = (props) => {
  const page = useModelsScreenState(props);
  const { s, selectedTabId, setSelectedTabId } = page.config;
  const { setOfficialTestSummaryText } = page.tests;
  const { setShowProviderEditor, setEditingProvider, setEditingSingleModel } = page.dialogs;
  const { tabItems, totalModelsCount, tabContentRef, currentProvider } = page.tabs;

  return (
    <div className="flex h-full w-full flex-col gap-3.5 overflow-hidden px-6 pb-6 select-none bg-transparent">
      <PageHeader
        title={s.modelsTitle}
        className="-mx-6 titlebar-px-6 pt-6"
        badge={
          <span className="rounded-full px-2 py-0.5 text-xs font-bold border font-mono transition-colors studio-badge-active">
            {totalModelsCount}
          </span>
        }
      />

      <div className="w-full shrink-0">
        <SegmentedTab
          items={tabItems}
          selectedId={selectedTabId}
          onSelect={(id) => {
            setSelectedTabId(id);
            if (id === 'official') {
              setOfficialTestSummaryText(null);
            }
          }}
          trailingAction={
            <button
              type="button"
              onClick={() => {
                setEditingProvider(null);
                setEditingSingleModel(null);
                setShowProviderEditor(true);
              }}
              className="inline-flex h-[34px] shrink-0 items-center gap-1.5 rounded-lg px-3.5 text-xs font-semibold shadow-xs cursor-pointer transition-all duration-150 hover:opacity-90 active:scale-[0.98]"
              style={{
                backgroundColor: 'var(--md-sys-color-primary)',
                color: 'var(--md-sys-color-on-primary)',
              }}
            >
              <Plus size={16} />
              <span>{s.modelsAddProvider}</span>
            </button>
          }
        />
      </div>

      <div ref={tabContentRef} className="flex-1 overflow-y-auto pr-1">
        {selectedTabId === 'official' ? (
          renderOfficialCatalog(page, props.onNavigateToAccounts, props.onOpenNetworkSettings)
        ) : currentProvider ? (
          <CustomProviderRegion {...page} />
        ) : (
          <div className="flex h-64 flex-col items-center justify-center gap-2 text-[var(--studio-text-muted)]">
            <AlertTriangle size={32} />
            <span className="text-xs">{s.modelsProviderNotFound}</span>
          </div>
        )}
      </div>

      {renderModelsDialogs(page)}
    </div>
  );
};
