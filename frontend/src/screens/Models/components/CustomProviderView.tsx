import React, { useEffect, useMemo } from 'react';
import {
  Server, Settings,
  Trash2,
  Layers,
  Copy,
  Check,
} from 'lucide-react';
import settings from 'react-useanimations/lib/settings';
import trash2 from 'react-useanimations/lib/trash2';
import { ProviderBatchTestControl, type CustomProviderViewProps } from './ProviderBatchTestControl';
import { ModernToolButton } from './ModernToolButton';
import { ModelCardGrid, UniversalModelCard } from './UniversalModelCard';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation } from '../../../i18n';
import { createCustomCardState, buildCustomMetaInfo, resolveCustomReasoningLevels } from '../lib/stateFactory';
import { normalizedModalities } from '../lib/discoveredCatalogMerge';
import { protocolShortLabel } from '../../../domain/model/providerUtils';
import { defaultForCustomModel, isSamePolicy } from '../../../domain/model/policyUtils';
import type { ProviderModelBinding } from '../../../domain/model/types';

export type { CustomProviderViewProps };

/** 工具测试要求模型用文本复述工具结果，未声明输出类型时按角色判断。 */
function supportsToolCallTest({ capabilities }: ProviderModelBinding): boolean {
  if (capabilities?.tools !== true) return false;
  const outputs = normalizedModalities(capabilities.output_modalities);
  if (outputs.length) return outputs.includes('text');
  const roles = capabilities.roles ?? [];
  return !roles.includes('image_generation') || roles.includes('agent') || roles.includes('chat');
}

/**
 * 自定义 Provider 模型视图。
 *
 * - 顶部服务商卡：品牌标记 + 名称 + 协议徽标 + 可复制 Base URL；
 * - 右侧工具区：批量测试结果徽标 / 批量测试按钮 / 编辑配置 / 删除服务商；
 * - 内容区：模型卡片网格（以 310px 最小卡宽自适应列数），空态引导「编辑配置」。
 */

function useProviderUrlCopy(props: CustomProviderViewProps) {
  const { provider } = props;
  const { s } = useTranslation();
  const { copiedKey, triggerCopy, clear } = useCopyFeedback<'url'>(1600);
  const baseUrl = provider.base_url?.trim() ?? '';
  useEffect(() => {
    clear();
  }, [provider.id, baseUrl, clear]);

  const handleCopyUrl = () => {
    void triggerCopy('url', baseUrl, s.modelsCopiedProviderUrl);
  };

  return { s, urlCopied: copiedKey === 'url', baseUrl, handleCopyUrl };
}

function supportsFastTierTest(providerProtocol: string, model: ProviderModelBinding): boolean {
  return Boolean(
    model.show_fast &&
      (providerProtocol === 'openai_chat_completions' || providerProtocol === 'openai_responses'),
  );
}

function useProviderModelCards(props: CustomProviderViewProps) {
  const {
    provider, models, modelTestStatuses, compressionPolicyAssignments, onEditSingleModel,
    onDeleteSingleModel, onTestSingleModel, onOpenTestFailure, onToggleModelEnabled,
    onEditPolicy, onOpenVisionDetail, onOpenReasoningDetail, onOpenInfoDetail,
    toolTestStatuses, onTestTools, onOpenToolTestFailure,
    fastTestStatuses, onTestFast, onOpenFastTestFailure,
  } = props;
  const { s } = useTranslation();

  const cards = useMemo(
    () =>
      models.map((model) => {
        const assignment = compressionPolicyAssignments.find(
          (item) => item.target_type === 'provider_model_binding' && item.target_id === model.binding_id,
        );
        const contextWindow = model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null;
        const effectivePolicy = assignment?.policy ?? model.compression_policy ?? null;
        const defaultPolicy = defaultForCustomModel(contextWindow, model.token_limits?.output_token_limit ?? null);
        const testStatus = modelTestStatuses[model.binding_id] ?? null;
        const toolStatus = toolTestStatuses[model.binding_id] ?? null;
        const fastStatus = fastTestStatuses?.[model.binding_id] ?? null;
        return {
          key: model.binding_id,
          testStatus,
          toolTest: supportsToolCallTest(model)
            ? {
                status: toolStatus,
                onTest: () => onTestTools(model),
                onOpenFailure:
                  toolStatus?.status === 'ERROR'
                    ? () => onOpenToolTestFailure(model, toolStatus)
                    : undefined,
              }
            : null,
          fastTest: onTestFast && supportsFastTierTest(provider.protocol, model)
            ? {
                status: fastStatus,
                onTest: () => onTestFast(model),
                onOpenFailure:
                  onOpenFastTestFailure && fastStatus?.status === 'ERROR'
                    ? () => onOpenFastTestFailure(model, fastStatus)
                    : undefined,
              }
            : null,
          state: createCustomCardState(
            {
              model,
              testStatus,
              hasPolicy: effectivePolicy !== null && !isSamePolicy(effectivePolicy, defaultPolicy),
              policy: effectivePolicy,
              onEditModel: () => onEditSingleModel(model),
              onDeleteModel: () => onDeleteSingleModel(model),
              onTestModel: () => onTestSingleModel(model),
              onOpenTestFailure:
                onOpenTestFailure && testStatus?.status === 'ERROR'
                  ? () => onOpenTestFailure(model, testStatus)
                  : undefined,
              onToggleEnabled: () => onToggleModelEnabled(model),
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
          ),
        };
      }),
    [
      models,
      modelTestStatuses,
      compressionPolicyAssignments,
      onEditSingleModel,
      onDeleteSingleModel,
      onTestSingleModel,
      onOpenTestFailure,
      onToggleModelEnabled,
      onEditPolicy,
      onOpenVisionDetail,
      onOpenReasoningDetail,
      onOpenInfoDetail,
      toolTestStatuses,
      onTestTools,
      onOpenToolTestFailure,
      fastTestStatuses,
      onTestFast,
      onOpenFastTestFailure,
      provider.protocol,
      s,
    ],
  );

  return cards;
}

function ProviderHeader(props: CustomProviderViewProps) {
  const { provider, onEditProvider, onDeleteProvider } = props;
  const { s, urlCopied, baseUrl, handleCopyUrl } = useProviderUrlCopy(props);

  return (
    <div
      className="flex w-full flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      }}
    >
      <div className="flex min-w-0 items-center gap-3">
        <div
          className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 12%, transparent)',
            color: 'var(--md-sys-color-primary, #0284C7)',
          }}
        >
          <Server size={18} />
        </div>

        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 items-center gap-2">
            <span className="truncate text-sm font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {provider.name}
            </span>
            <StatusBadge variant="info" label={protocolShortLabel(provider.protocol)} size="sm" showDot={false} />
          </div>

          {baseUrl !== '' && (
            <button
              type="button"
              onClick={handleCopyUrl}
              title={baseUrl}
              className="inline-flex w-fit max-w-[420px] cursor-pointer items-center gap-1.5 rounded-md border px-2 py-0.5 transition-colors hover:brightness-[1.03]"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
              }}
            >
              <span
                className="truncate font-mono text-[12px]"
                style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
              >
                {baseUrl}
              </span>
              {urlCopied ? (
                <Check size={12} className="shrink-0" style={{ color: 'var(--studio-badge-success-dot, #065F46)' }} />
              ) : (
                <Copy size={12} className="shrink-0" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
              )}
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-wrap shrink-0 items-center gap-2">
        <ProviderBatchTestControl {...props} />

        <span
          aria-hidden="true"
          className="mx-0.5 hidden h-4 w-px sm:inline-block"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 75%, transparent)' }}
        />

        <ModernToolButton
          icon={<Settings size={14} />}
          animation={settings}
          text={s.modelsEditConfig}
          isTonal={false}
          onClick={onEditProvider}
        />
        <ModernToolButton
          icon={<Trash2 size={14} />}
          animation={trash2}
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
  const { models, onEditProvider, className } = props;

  const { s } = useTranslation();
  const cards = useProviderModelCards(props);
  return (
    <div className={`flex w-full flex-col gap-4 ${className ?? ''}`}>
      {/* 服务商信息卡 */}
      <ProviderHeader {...props} />

      {/* 模型列表 */}
      {models.length === 0 ? (
        <div
          className="flex w-full flex-col items-center gap-3 rounded-2xl border px-8 py-12"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <Layers size={36} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
          <span className="text-base font-semibold" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {s.modelsNoModelsHint}
          </span>
          <button
            type="button"
            onClick={onEditProvider}
            className="mt-1 inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
              color: 'var(--md-sys-color-on-primary, #FFFFFF)',
            }}
          >
            <Settings size={14} />
            <span>{s.modelsEditConfig}</span>
          </button>
        </div>
      ) : (
        <ModelCardGrid>
          {cards.map((card) => (
            <UniversalModelCard
              key={card.key}
              state={card.state}
              testStatus={card.testStatus}
              toolTest={card.toolTest}
              fastTest={card.fastTest}
            />
          ))}
        </ModelCardGrid>
      )}
    </div>
  );
};
