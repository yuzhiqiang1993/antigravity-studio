import React, { useMemo } from 'react';
import { Server, Activity, Settings, Trash2, Layers, Copy } from 'lucide-react';
import activity from 'react-useanimations/lib/activity';
import settings from 'react-useanimations/lib/settings';
import trash2 from 'react-useanimations/lib/trash2';
import { ModernToolButton } from './ModernToolButton';
import { UniversalModelCard } from './UniversalModelCard';
import { StatusBadge } from '../../../components/StatusBadge';
import { useTranslation } from '../../../i18n';
import { createCustomCardState, buildCustomMetaInfo, resolveCustomReasoningLevels } from '../stateFactory';
import { fillTemplate, protocolShortLabel } from '../providerUtils';
import { defaultForCustomModel, isSamePolicy } from '../policyUtils';
import type {
  CompressionPolicyAssignment,
  ModelMetaInfo,
  ModelTestStatus,
  Provider,
  ProviderModelBinding,
} from '../types';

export interface CustomProviderViewProps {
  provider: Provider;
  models: ProviderModelBinding[];
  modelTestStatuses: Record<string, ModelTestStatus>;
  isProviderTesting: boolean;
  compressionPolicyAssignments: CompressionPolicyAssignment[];
  onEditProvider: () => void;
  onDeleteProvider: () => void;
  onTestProvider: () => void;
  onEditSingleModel: (model: ProviderModelBinding) => void;
  onDeleteSingleModel: (model: ProviderModelBinding) => void;
  onTestSingleModel: (model: ProviderModelBinding) => void;
  onToggleModelEnabled: (model: ProviderModelBinding) => void;
  onEditPolicy: (bindingId: string) => void;
  onOpenVisionDetail: (name: string, supportsVision: boolean) => void;
  onOpenReasoningDetail: (name: string, levels: string[]) => void;
  onOpenInfoDetail: (meta: ModelMetaInfo) => void;
  onCopyNotice: (message: string) => void;
  className?: string;
}

/**
 * 自定义 Provider 模型视图（1:1 对齐 CMP `CustomProviderView.kt`）。
 *
 * - 顶部服务商卡：品牌标记 + 名称 + 协议徽标 + 可复制 Base URL；
 * - 右侧工具区：批量测试结果徽标 / 批量测试按钮 / 编辑配置 / 删除服务商；
 * - 内容区：模型卡片网格（以 310px 最小卡宽自适应列数），空态引导「编辑配置」。
 */
export const CustomProviderView: React.FC<CustomProviderViewProps> = ({
  provider,
  models,
  modelTestStatuses,
  isProviderTesting,
  compressionPolicyAssignments,
  onEditProvider,
  onDeleteProvider,
  onTestProvider,
  onEditSingleModel,
  onDeleteSingleModel,
  onTestSingleModel,
  onToggleModelEnabled,
  onEditPolicy,
  onOpenVisionDetail,
  onOpenReasoningDetail,
  onOpenInfoDetail,
  onCopyNotice,
  className,
}) => {
  const { s } = useTranslation();

  const passedCount = models.filter(
    (model) => modelTestStatuses[model.binding_id]?.status === 'SUCCESS',
  ).length;
  const failedCount = models.filter(
    (model) => modelTestStatuses[model.binding_id]?.status === 'ERROR',
  ).length;
  const hasTested = passedCount > 0 || failedCount > 0;

  const baseUrl = provider.base_url?.trim() ?? '';

  const cards = useMemo(
    () =>
      models.map((model) => {
        const assignment = compressionPolicyAssignments.find(
          (item) => item.target_type === 'provider_model_binding' && item.target_id === model.binding_id,
        );
        const contextWindow = model.token_limits?.context_window ?? model.token_limits?.input_token_limit ?? null;
        const effectivePolicy = assignment?.policy ?? model.compression_policy ?? null;
        const defaultPolicy = defaultForCustomModel(contextWindow, model.token_limits?.output_token_limit ?? null);
        return {
          key: model.binding_id,
          testStatus: modelTestStatuses[model.binding_id] ?? null,
          state: createCustomCardState(
            {
              model,
              testStatus: modelTestStatuses[model.binding_id] ?? null,
              hasPolicy: effectivePolicy !== null && !isSamePolicy(effectivePolicy, defaultPolicy),
              policy: effectivePolicy,
              onEditModel: () => onEditSingleModel(model),
              onDeleteModel: () => onDeleteSingleModel(model),
              onTestModel: () => onTestSingleModel(model),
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
      onToggleModelEnabled,
      onEditPolicy,
      onOpenVisionDetail,
      onOpenReasoningDetail,
      onOpenInfoDetail,
      s,
    ],
  );

  const handleCopyUrl = () => {
    if (!baseUrl) return;
    navigator.clipboard.writeText(baseUrl).then(
      () => onCopyNotice(s.modelsCopiedProviderUrl),
      () => onCopyNotice(s.modelsCopiedProviderUrl),
    );
  };

  return (
    <div className={`flex w-full flex-col gap-4 ${className ?? ''}`}>
      {/* 服务商信息卡 */}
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
                <Copy size={12} style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
              </button>
            )}
          </div>
        </div>

        <div className="flex flex-wrap shrink-0 items-center gap-2">
          {hasTested && (
            <span
              className="rounded-md border px-2 py-1 text-[12px] font-semibold"
              style={
                failedCount === 0
                  ? {
                    backgroundColor: 'var(--studio-status-success-container, #DCFCE7)',
                    borderColor: 'color-mix(in srgb, var(--studio-status-success, #047857) 25%, transparent)',
                    color: 'var(--studio-status-on-success-container, #064E3B)',
                  }
                  : {
                    backgroundColor: 'var(--md-sys-color-error-container, #FEE2E2)',
                    borderColor: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 25%, transparent)',
                    color: 'var(--md-sys-color-on-error-container, #7F1D1D)',
                  }
              }
            >
              {failedCount === 0
                ? fillTemplate(s.modelsPassedCount, { passed: passedCount, total: models.length })
                : fillTemplate(s.modelsPassedWithFailed, {
                  passed: passedCount,
                  total: models.length,
                  failed: failedCount,
                })}
            </span>
          )}

          <ModernToolButton
            icon={<Activity size={14} />}
            animation={activity}
            text={
              isProviderTesting
                ? s.providerTesting
                : failedCount > 0
                  ? fillTemplate(s.modelsRetryFailed, { count: failedCount })
                  : s.modelsBatchTest
            }
            onClick={onTestProvider}
            enabled={!isProviderTesting && models.length > 0}
            isLoading={isProviderTesting}
          />
          <ModernToolButton
            icon={<Settings size={14} />}
            animation={settings}
            text={s.modelsEditConfig}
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
        <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,310px),1fr))] gap-4">
          {cards.map((card) => (
            <UniversalModelCard key={card.key} state={card.state} testStatus={card.testStatus} />
          ))}
        </div>
      )}
    </div>
  );
};
