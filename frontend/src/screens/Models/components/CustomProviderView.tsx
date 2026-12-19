import React, { useEffect, useMemo } from 'react';
import {
  Server,
  Settings,
  Trash2,
  Layers,
  Copy,
  Check,
} from 'lucide-react';
import { ProviderBatchTestControl, type CustomProviderViewProps } from './ProviderBatchTestControl';
import { ModernToolButton } from './ModernToolButton';
import { ModelCardGrid, UniversalModelCard } from './UniversalModelCard';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation } from '../../../i18n';
import { createCustomCardState, buildCustomMetaInfo, resolveCustomReasoningLevels } from '../lib/stateFactory';
import { toCatalogModelConfig } from '../lib/configMapper';
import { normalizedModalities } from '../lib/discoveredCatalogMerge';
import { canOfferFast, protocolShortLabel } from '../../../domain/model/providerUtils';
import type { ModelCompressionPolicy, ModelTestStatus, ProviderModelBinding, ProviderProtocol } from '../../../domain/model/types';

export type { CustomProviderViewProps };

/** 工具测试要求模型用文本复述工具结果，未声明输出类型时按角色判断。 */
function supportsToolCallTest({ capabilities }: ProviderModelBinding): boolean {
  if (capabilities?.tools !== true) return false;
  const outputs = normalizedModalities(capabilities.output_modalities);
  if (outputs.length) return outputs.includes('text');
  const roles = capabilities.roles ?? [];
  return !roles.includes('image_generation') || roles.includes('agent') || roles.includes('chat');
}

function supportsFastTierTest(providerProtocol: string, model: ProviderModelBinding): boolean {
  return Boolean(
    model.show_fast &&
      (providerProtocol === 'openai_chat_completions' || providerProtocol === 'openai_responses'),
  );
}

function canToggleModelFast(providerProtocol: string, model: ProviderModelBinding): boolean {
  if (model.show_fast) return true;
  if (providerProtocol !== 'openai_chat_completions' && providerProtocol !== 'openai_responses') {
    return false;
  }
  return canOfferFast(providerProtocol as ProviderProtocol, toCatalogModelConfig(model));
}

function useProviderUrlCopy(props: CustomProviderViewProps) {
  const { provider } = props;
  const { s } = useTranslation();
  const { copiedKey, triggerCopy, clear } = useCopyFeedback<'url'>(COPY_FEEDBACK_MS.link);
  const baseUrl = provider.base_url?.trim() ?? '';
  useEffect(() => {
    clear();
  }, [provider.id, baseUrl, clear]);

  const handleCopyUrl = () => {
    void triggerCopy('url', baseUrl, s.modelsCopiedProviderUrl);
  };

  return { s, urlCopied: copiedKey === 'url', baseUrl, handleCopyUrl };
}

// 测试事件按绑定持续到达，卡片只接收本模型的状态，避免为整个目录重复创建推理档位与操作回调。
const ProviderModelCard = React.memo(function ProviderModelCard({
  model, protocol, policy, testStatus, toolStatus, fastStatus, isFastSaving,
  onEditSingleModel, onDeleteSingleModel, onTestSingleModel, onOpenTestFailure,
  onToggleModelEnabled, onToggleModelFast, onEditPolicy, onOpenVisionDetail,
  onOpenReasoningDetail, onOpenInfoDetail, onTestTools, onOpenToolTestFailure,
  onTestFast, onOpenFastTestFailure,
}: Pick<CustomProviderViewProps,
  'onEditSingleModel' | 'onDeleteSingleModel' | 'onTestSingleModel' | 'onOpenTestFailure' |
  'onToggleModelEnabled' | 'onToggleModelFast' | 'onEditPolicy' | 'onOpenVisionDetail' |
  'onOpenReasoningDetail' | 'onOpenInfoDetail' | 'onTestTools' | 'onOpenToolTestFailure' |
  'onTestFast' | 'onOpenFastTestFailure'
> & {
  model: ProviderModelBinding;
  protocol: string;
  policy?: ModelCompressionPolicy | null;
  testStatus: ModelTestStatus | null;
  toolStatus: ModelTestStatus | null;
  fastStatus: ModelTestStatus | null;
  isFastSaving: boolean;
}) {
  const { s } = useTranslation();
  const fastToggleable = canToggleModelFast(protocol, model);
  const toolTest = supportsToolCallTest(model)
    ? {
        status: toolStatus,
        onTest: () => onTestTools(model),
        onOpenFailure:
          toolStatus?.status === 'ERROR'
            ? () => onOpenToolTestFailure(model, toolStatus)
            : undefined,
      }
    : null;
  const fastTest = onTestFast && supportsFastTierTest(protocol, model)
    ? {
        status: fastStatus,
        onTest: () => onTestFast(model),
        onOpenFailure:
          onOpenFastTestFailure && fastStatus?.status === 'ERROR'
            ? () => onOpenFastTestFailure(model, fastStatus)
            : undefined,
      }
    : null;
  const state = createCustomCardState(
    {
      model,
      policy,
      onEditModel: () => onEditSingleModel(model),
      onDeleteModel: () => onDeleteSingleModel(model),
      onTestModel: () => onTestSingleModel(model),
      onOpenTestFailure:
        onOpenTestFailure && testStatus?.status === 'ERROR'
          ? () => onOpenTestFailure(model, testStatus)
          : undefined,
      onToggleEnabled: () => onToggleModelEnabled(model),
      canToggleFast: fastToggleable,
      isFastSaving,
      onToggleFast:
        fastToggleable && onToggleModelFast
          ? () => onToggleModelFast(model)
          : undefined,
      onEditPolicy: () => onEditPolicy(model.binding_id),
      onOpenVisionDetail: () =>
        onOpenVisionDetail(
          model.display_name || model.provider_model_id,
          model.capabilities?.input_modalities?.includes('image') ?? false,
        ),
      onOpenReasoningDetail: () =>
        onOpenReasoningDetail(
          model.display_name || model.provider_model_id,
          resolveCustomReasoningLevels(model),
        ),
      onOpenInfoDetail: () => onOpenInfoDetail(buildCustomMetaInfo(model)),
    },
    s,
  );
  return <UniversalModelCard state={state} testStatus={testStatus} toolTest={toolTest} fastTest={fastTest} />;
});

/**
 * 与官方目录工具条对齐的轻量服务商上下文栏：
 * 去掉额外外层白盒套娃，左放品牌/名称/协议/URL，右放批量测试与配置操作。
 */
function ProviderHeader(props: CustomProviderViewProps) {
  const { provider, onEditProvider, onDeleteProvider } = props;
  const { s, urlCopied, baseUrl, handleCopyUrl } = useProviderUrlCopy(props);

  return (
    <div className="flex w-full flex-wrap items-center justify-between gap-2 px-0.5 py-0.5">
      <div className="flex min-w-[220px] flex-1 items-center gap-1.5 overflow-hidden">
        <div
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 11%, transparent)',
            color: 'var(--md-sys-color-primary)',
          }}
        >
          <Server size={16} />
        </div>

        <span className="shrink-0 truncate text-[14.5px] font-bold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
          {provider.name}
        </span>

        <span className="shrink-0 whitespace-nowrap">
          <StatusBadge variant="info" label={protocolShortLabel(provider.protocol)} size="sm" showDot={false} />
        </span>

        {baseUrl !== '' && (
          <button
            type="button"
            onClick={handleCopyUrl}
            title={baseUrl}
            className="inline-flex min-w-0 max-w-[260px] cursor-pointer items-center gap-1.5 rounded-md border px-2 py-0.5 transition-colors hover:brightness-[1.03]"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 55%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
            }}
          >
            <span
              className="truncate font-mono text-[11.5px]"
              style={{ color: 'var(--md-sys-color-on-surface-variant)' }}
            >
              {baseUrl}
            </span>
            {urlCopied ? (
              <Check size={12} className="shrink-0" style={{ color: 'var(--studio-badge-success-dot)' }} />
            ) : (
              <Copy size={12} className="shrink-0" style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
            )}
          </button>
        )}
      </div>

      <div className="flex min-w-0 max-w-full flex-wrap items-center gap-1.5">
        <ProviderBatchTestControl {...props} />

        <span
          aria-hidden="true"
          className="mx-0.5 hidden h-4 w-px sm:inline-block"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)' }}
        />

        <ModernToolButton
          icon={<Settings size={14} />}
          text={s.modelsEditConfig}
          isTonal={false}
          onClick={onEditProvider}
        />
        <ModernToolButton
          icon={<Trash2 size={14} />}
          text={s.modelsDeleteProvider}
          isDestructive
          isTonal={false}
          onClick={onDeleteProvider}
        />
      </div>
    </div>
  );
}

export const CustomProviderView: React.FC<CustomProviderViewProps> = (props) => {
  const { models, provider, compressionPolicyAssignments, modelTestStatuses, toolTestStatuses,
    fastTestStatuses, savingFastBindingIds, onEditProvider, className } = props;
  const { s } = useTranslation();
  // 历史配置可重复指派，同一绑定仍按配置顺序取首条。
  const assignedPolicies = useMemo(() => {
    const policies = new Map<string, ModelCompressionPolicy>();
    for (const assignment of compressionPolicyAssignments) {
      if (assignment.target_type !== 'provider_model_binding') continue;
      const id = assignment.target_id;
      if (!policies.has(id)) policies.set(id, assignment.policy);
    }
    return policies;
  }, [compressionPolicyAssignments]);

  return (
    <div className={`flex w-full flex-col gap-3.5 ${className ?? ''}`}>
      <ProviderHeader {...props} />

      {models.length === 0 ? (
        <div
          className="flex w-full flex-col items-center gap-3 rounded-2xl border px-8 py-12"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
          }}
        >
          <Layers size={36} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
          <span className="text-base font-semibold" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {s.modelsNoModelsHint}
          </span>
          <button
            type="button"
            onClick={onEditProvider}
            className="mt-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary)',
              color: 'var(--md-sys-color-on-primary)',
            }}
          >
            <Settings size={14} />
            <span>{s.modelsEditConfig}</span>
          </button>
        </div>
      ) : (
        <ModelCardGrid>
          {models.map((model) => (
            <ProviderModelCard
              key={model.binding_id}
              model={model}
              protocol={provider.protocol}
              policy={assignedPolicies.get(model.binding_id) ?? model.compression_policy}
              testStatus={modelTestStatuses[model.binding_id] ?? null}
              toolStatus={toolTestStatuses[model.binding_id] ?? null}
              fastStatus={fastTestStatuses?.[model.binding_id] ?? null}
              isFastSaving={Boolean(savingFastBindingIds?.has(model.binding_id))}
              onEditSingleModel={props.onEditSingleModel}
              onDeleteSingleModel={props.onDeleteSingleModel}
              onTestSingleModel={props.onTestSingleModel}
              onOpenTestFailure={props.onOpenTestFailure}
              onToggleModelEnabled={props.onToggleModelEnabled}
              onToggleModelFast={props.onToggleModelFast}
              onEditPolicy={props.onEditPolicy}
              onOpenVisionDetail={props.onOpenVisionDetail}
              onOpenReasoningDetail={props.onOpenReasoningDetail}
              onOpenInfoDetail={props.onOpenInfoDetail}
              onTestTools={props.onTestTools}
              onOpenToolTestFailure={props.onOpenToolTestFailure}
              onTestFast={props.onTestFast}
              onOpenFastTestFailure={props.onOpenFastTestFailure}
            />
          ))}
        </ModelCardGrid>
      )}
    </div>
  );
};
