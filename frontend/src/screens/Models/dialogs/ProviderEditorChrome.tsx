import React from 'react';
import { Check, Loader2, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { ConfirmDialog } from '../../../components/ui/ConfirmDialog';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import type { Provider } from '../../../domain/model/types';

export type ProviderEditStep = 'SELECT_PRESET' | 'CONFIG_CONNECTION' | 'SELECT_MODELS';

interface ProviderStepIndicatorProps {
  hasInitialProvider: boolean;
  currentStep: ProviderEditStep;
  isFetching: boolean;
  onSelectStep: (step: ProviderEditStep) => void;
}

/** 步骤指示器：编辑现有服务商仅展示「连接 — 模型」两步，已完成步骤显示对勾。 */
const ProviderStepIndicator: React.FC<ProviderStepIndicatorProps> = ({
  hasInitialProvider,
  currentStep,
  isFetching,
  onSelectStep,
}) => {
  const { s } = useTranslation();
  const stepItems: { key: ProviderEditStep; label: string }[] = [
    { key: 'CONFIG_CONNECTION', label: s.providerStepConnection },
    { key: 'SELECT_MODELS', label: s.providerStepModels },
  ];
  if (!hasInitialProvider) stepItems.unshift({ key: 'SELECT_PRESET', label: s.providerStepPreset });
  const activeIndex = stepItems.findIndex((item) => item.key === currentStep);

  return (
    <div className="flex items-center gap-1.5">
      {stepItems.map((item, index) => {
        const isActive = item.key === currentStep;
        const isPast = activeIndex > index;
        const clickable = !isFetching && (isPast || isActive);
        return (
          <React.Fragment key={item.key}>
            <button
              type="button"
              onClick={() => {
                if (clickable) onSelectStep(item.key);
              }}
              disabled={!clickable}
              className={`flex items-center gap-1.5 rounded-md px-1.5 py-1 transition-colors ${
                clickable
                  ? 'cursor-pointer hover:bg-[var(--md-sys-color-surface-variant)]'
                  : 'cursor-default'
              }`}
            >
              <span
                className={`flex h-5 w-5 items-center justify-center rounded-full text-[10px] font-bold transition-colors ${
                  isActive
                    ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                    : isPast
                      ? 'border studio-badge-active'
                      : 'bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)]'
                }`}
              >
                {isPast ? <Check size={11} strokeWidth={2.75} /> : index + 1}
              </span>
              <span
                className={`text-xs ${
                  isActive
                    ? 'font-semibold text-[var(--studio-text-accent)]'
                    : isPast
                      ? 'font-medium text-[var(--studio-text-secondary)]'
                      : 'font-medium text-[var(--studio-text-muted)]'
                }`}
              >
                {item.label}
              </span>
            </button>
            {index < stepItems.length - 1 && (
              <span
                className={`h-px w-4 transition-colors ${
                  isPast
                    ? 'bg-[var(--studio-badge-active-dot)]/60'
                    : 'bg-[var(--md-sys-color-outline-variant)]'
                }`}
              />
            )}
          </React.Fragment>
        );
      })}
    </div>
  );
};

interface ProviderEditorHeaderProps {
  title: string;
  hasInitialProvider: boolean;
  isSingleModelMode: boolean;
  currentStep: ProviderEditStep;
  isFetching: boolean;
  isSaving: boolean;
  onSelectStep: (step: ProviderEditStep) => void;
  onDismiss: () => void;
}

/** 顶部标题栏 + 步骤指示器。 */
const ProviderEditorHeader: React.FC<ProviderEditorHeaderProps> = ({
  title,
  hasInitialProvider,
  isSingleModelMode,
  currentStep,
  isFetching,
  isSaving,
  onSelectStep,
  onDismiss,
}) => (
  <div className="flex min-h-[58px] shrink-0 items-center justify-between border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-[22px] py-3">
    <div className="flex items-center gap-3 min-w-0 flex-1">
      <h2 className="text-base font-bold text-[var(--studio-text-primary)] truncate">
        {title}
      </h2>
    </div>

    {!isSingleModelMode && (
      <ProviderStepIndicator
        hasInitialProvider={hasInitialProvider}
        currentStep={currentStep}
        isFetching={isFetching}
        onSelectStep={onSelectStep}
      />
    )}

    <div className="flex min-w-0 flex-1 justify-end">
      <button
        type="button"
        onClick={onDismiss}
        disabled={isFetching || isSaving}
        className="flex h-8 w-8 items-center justify-center rounded-full text-[var(--studio-icon-muted)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] disabled:opacity-40 cursor-pointer transition-colors"
      >
        <X size={18} />
      </button>
    </div>
  </div>
);

interface ProviderEditorFooterProps {
  currentStep: ProviderEditStep;
  isSingleModelMode: boolean;
  hasInitialProvider: boolean;
  initialModelsCount: number;
  selectedModelsCount: number;
  hasIncompleteSelected: boolean;
  canProceedConnection: boolean;
  isFetching: boolean;
  isDebugFetching: boolean;
  isSaving: boolean;
  isDebugMode: boolean;
  saveError: string | null;
  onSelectStep: (step: ProviderEditStep) => void;
  onDebugCatalog: () => void;
  onSkipFetch: () => void;
  onDismiss: () => void;
  onFetchModels: () => void;
  onFinalSave: () => void;
}

/** 底部保存与导航控制条。 */

function ProviderFooterNavigation(props: ProviderEditorFooterProps) {
  const {
    currentStep, isSingleModelMode, hasInitialProvider, canProceedConnection, isFetching,
    isDebugFetching, isSaving, isDebugMode, saveError, onSelectStep, onDebugCatalog,
  } = props;

  const { s } = useTranslation();
  return (
    <div className="flex items-center gap-2">
      {saveError ? (
        <span className="text-xs text-[var(--studio-text-error)] font-medium">
          {saveError}
        </span>
      ) : (
        <>
          {!isSingleModelMode && currentStep === 'CONFIG_CONNECTION' && !hasInitialProvider && (
            <button
              type="button"
              onClick={() => onSelectStep('SELECT_PRESET')}
              disabled={isFetching || isSaving}
              className="h-[38px] px-3 rounded-lg text-sm font-semibold text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
            >
              {s.providerPrevStep}
            </button>
          )}
          {!isSingleModelMode && currentStep === 'SELECT_MODELS' && (
            <button
              type="button"
              onClick={() => onSelectStep('CONFIG_CONNECTION')}
              disabled={isFetching || isSaving}
              className="h-[38px] px-3 rounded-lg text-sm font-semibold text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
            >
              {s.providerPrevStep}
            </button>
          )}
          {isDebugMode && currentStep !== 'SELECT_PRESET' && (
            <button
              type="button"
              onClick={onDebugCatalog}
              disabled={isFetching || isDebugFetching || isSaving || !canProceedConnection}
              className="flex h-[34px] items-center gap-1.5 px-2.5 rounded-lg text-xs font-medium text-[var(--studio-text-secondary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
            >
              {isDebugFetching ? <Loader2 size={13} className="animate-spin" /> : null}
              {s.providerViewModelsResponse}
            </button>
          )}
        </>
      )}
    </div>
  );
}

const ProviderEditorFooter: React.FC<ProviderEditorFooterProps> = (props) => {
  const {
    currentStep, isSingleModelMode, initialModelsCount, selectedModelsCount,
    hasIncompleteSelected, canProceedConnection, isFetching, isSaving, onSkipFetch, onDismiss,
    onFetchModels, onFinalSave,
  } = props;

  const { s } = useTranslation();

  return (
    <div className="flex h-[58px] shrink-0 items-center justify-between border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-[22px]">
      {/* 左侧：错误提示 / 上一步 / Debug 原始响应 */}
      <ProviderFooterNavigation {...props} />

      {/* 右侧：已选数量 / 跳过或管理已有 / 取消 / 主按钮 */}
      <div className="flex items-center gap-2.5">
        {currentStep === 'SELECT_MODELS' && !isSingleModelMode && (
          <span className="text-xs text-[var(--studio-text-muted)]">
            {selectedModelsCount > 0
              ? s.providerFilterSelected.replace('$count', String(selectedModelsCount))
              : s.providerNoModelsEmpty}
          </span>
        )}

        {currentStep === 'CONFIG_CONNECTION' && (
          <button
            type="button"
            onClick={onSkipFetch}
            disabled={isFetching || isSaving || !canProceedConnection}
            className="h-[38px] px-4 rounded-lg text-sm font-medium text-[var(--studio-text-primary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
          >
            {initialModelsCount > 0 ? s.providerStepManageExistingModels : s.providerSkipFetchManualAdd}
          </button>
        )}

        <button
          type="button"
          onClick={onDismiss}
          disabled={isFetching || isSaving}
          className="h-[38px] px-4 rounded-lg text-sm font-semibold text-[var(--studio-text-secondary)] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] hover:bg-[var(--md-sys-color-surface-variant)] disabled:opacity-40 cursor-pointer transition-colors"
        >
          {s.commonCancel}
        </button>

        {currentStep === 'CONFIG_CONNECTION' && (
          <button
            type="button"
            onClick={onFetchModels}
            disabled={isFetching || isSaving || !canProceedConnection}
            className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-[var(--md-sys-color-on-primary)] bg-[var(--md-sys-color-primary)] hover:brightness-95 disabled:opacity-40 cursor-pointer transition-colors"
          >
            {isFetching ? <Loader2 size={14} className="animate-spin" /> : null}
            <span>{isFetching ? s.modelsFetchingModels : s.modelsFetchModels}</span>
          </button>
        )}

        {currentStep === 'SELECT_MODELS' && hasIncompleteSelected && (
          <span className="text-xs text-[var(--studio-text-warning)] font-medium">
            {s.providerTokenLimitRequiredPrompt}
          </span>
        )}

        {currentStep === 'SELECT_MODELS' && (
          <button
            type="button"
            onClick={onFinalSave}
            disabled={isSaving || selectedModelsCount === 0 || hasIncompleteSelected}
            className="flex h-[38px] items-center gap-1.5 px-5 rounded-lg text-sm font-semibold text-[var(--md-sys-color-on-primary)] bg-[var(--md-sys-color-primary)] hover:brightness-95 disabled:opacity-40 cursor-pointer transition-colors"
          >
            {isSaving ? <Loader2 size={14} className="animate-spin" /> : null}
            <span>{s.commonSave}</span>
          </button>
        )}
      </div>
    </div>
  );
};

export interface ProviderEditorChromeProps extends Omit<ProviderEditorFooterProps, 'onDismiss'> {
  initialProvider?: Provider | null;
  showDiscardConfirm: boolean;
  onRequestDismiss: () => void;
  onConfirmDiscard: () => void;
  onCancelDiscard: () => void;
  children: React.ReactNode;
}

/** 服务商向导弹窗骨架：整合弹窗容器、顶部步骤栏、滚动正文槽位、底栏与放弃确认框。 */
export const ProviderEditorChrome: React.FC<ProviderEditorChromeProps> = ({
  initialProvider = null,
  showDiscardConfirm,
  onRequestDismiss,
  onConfirmDiscard,
  onCancelDiscard,
  children,
  ...footerProps
}) => {
  const { s, t } = useTranslation();

  return (
    <>
      <StudioDialogScaffold
        bare
        maxWidth={880}
        height={650}
        maxHeight="92vh"
        onDismiss={onRequestDismiss}
        disableBackdropClose={footerProps.isFetching || footerProps.isSaving || showDiscardConfirm}
        disableEscapeKey={footerProps.isFetching || footerProps.isSaving || showDiscardConfirm}
        cardClassName="select-none"
      >
        <ProviderEditorHeader
          title={initialProvider ? t('providerEditTitle', { name: initialProvider.name }) : s.providerAddTitle}
          hasInitialProvider={Boolean(initialProvider)}
          isSingleModelMode={footerProps.isSingleModelMode}
          currentStep={footerProps.currentStep}
          isFetching={footerProps.isFetching}
          isSaving={footerProps.isSaving}
          onSelectStep={footerProps.onSelectStep}
          onDismiss={onRequestDismiss}
        />

        <div className="flex-1 overflow-y-auto">{children}</div>

        <ProviderEditorFooter {...footerProps} onDismiss={onRequestDismiss} />
      </StudioDialogScaffold>

      {showDiscardConfirm && (
        <ConfirmDialog
          title={s.providerDiscardConfirmTitle}
          message={s.providerDiscardConfirmMessage}
          isDestructive
          onConfirm={onConfirmDiscard}
          onDismiss={onCancelDiscard}
          zIndex={9999}
        />
      )}
    </>
  );
};
