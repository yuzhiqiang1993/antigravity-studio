import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Server,
  Activity,
  Settings,
  Trash2,
  Layers,
  Copy,
  Check,
  CheckCircle2,
  AlertCircle,
  RotateCw,
} from 'lucide-react';
import activity from 'react-useanimations/lib/activity';
import settings from 'react-useanimations/lib/settings';
import trash2 from 'react-useanimations/lib/trash2';
import { ModernToolButton } from './ModernToolButton';
import { UniversalModelCard } from './UniversalModelCard';
import { StatusBadge } from '../../../components/StatusBadge';
import { StudioIconButton } from '../../../components/StudioIconButton';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { useTranslation } from '../../../i18n';
import { formatDuration } from '../../../utils/format';
import { createCustomCardState, buildCustomMetaInfo, resolveCustomReasoningLevels } from '../stateFactory';
import { fillTemplate, protocolShortLabel } from '../../../domain/model/providerUtils';
import { defaultForCustomModel, isSamePolicy } from '../../../domain/model/policyUtils';
import type {
  CompressionPolicyAssignment,
  ModelMetaInfo,
  ModelTestStatus,
  Provider,
  ProviderModelBinding,
} from '../../../domain/model/types';

export interface CustomProviderViewProps {
  provider: Provider;
  models: ProviderModelBinding[];
  modelTestStatuses: Record<string, ModelTestStatus>;
  isProviderTesting: boolean;
  retryProgress?: { done: number; total: number } | null;
  compressionPolicyAssignments: CompressionPolicyAssignment[];
  onEditProvider: () => void;
  onDeleteProvider: () => void;
  onTestProvider: () => void;
  onRetryFailedModels?: (models: ProviderModelBinding[]) => void;
  onEditSingleModel: (model: ProviderModelBinding) => void;
  onDeleteSingleModel: (model: ProviderModelBinding) => void;
  onTestSingleModel: (model: ProviderModelBinding) => void;
  onOpenTestFailure?: (model: ProviderModelBinding, status: ModelTestStatus) => void;
  onToggleModelEnabled: (model: ProviderModelBinding) => void;
  onEditPolicy: (bindingId: string) => void;
  onOpenVisionDetail: (name: string, supportsVision: boolean) => void;
  onOpenReasoningDetail: (name: string, levels: string[]) => void;
  onOpenInfoDetail: (meta: ModelMetaInfo) => void;
  onCopyNotice: (message: string) => void;
  className?: string;
}

/**
 * 自定义 Provider 模型视图。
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
  retryProgress = null,
  compressionPolicyAssignments,
  onEditProvider,
  onDeleteProvider,
  onTestProvider,
  onRetryFailedModels,
  onEditSingleModel,
  onDeleteSingleModel,
  onTestSingleModel,
  onOpenTestFailure,
  onToggleModelEnabled,
  onEditPolicy,
  onOpenVisionDetail,
  onOpenReasoningDetail,
  onOpenInfoDetail,
  onCopyNotice,
  className,
}) => {
  const { s } = useTranslation();
  const [urlCopied, setUrlCopied] = useState(false);
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    setUrlCopied(false);
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, [provider.id]);

  const passedModels = models.filter(
    (model) => modelTestStatuses[model.binding_id]?.status === 'SUCCESS',
  );
  const failedModels = models.filter(
    (model) => modelTestStatuses[model.binding_id]?.status === 'ERROR',
  );
  const pendingCount = models.filter(
    (model) => modelTestStatuses[model.binding_id]?.status === 'PENDING',
  ).length;
  const passedCount = passedModels.length;
  const failedCount = failedModels.length;
  const testedCount = passedCount + failedCount;
  const hasTested = testedCount > 0;
  const isAnyTesting = isProviderTesting || pendingCount > 0;

  const baseUrl = provider.base_url?.trim() ?? '';

  const latencyTooltip = useMemo(() => {
    if (passedModels.length === 0) return '';
    const latencies = passedModels
      .map((model) => modelTestStatuses[model.binding_id]?.latencyMs)
      .filter((value): value is number => typeof value === 'number' && Number.isFinite(value) && value >= 0);
    if (latencies.length === 0) return '';
    if (latencies.length === 1) {
      return fillTemplate(s.modelsTestLatencySingleTooltip, {
        latency: formatDuration(latencies[0]),
      });
    }
    const min = Math.min(...latencies);
    const max = Math.max(...latencies);
    const avg = Math.round(latencies.reduce((acc, cur) => acc + cur, 0) / latencies.length);
    return fillTemplate(s.modelsTestLatencyAvgRangeTooltip, {
      avg: formatDuration(avg),
      min: formatDuration(min),
      max: formatDuration(max),
    });
  }, [passedModels, modelTestStatuses, s.modelsTestLatencyAvgRangeTooltip, s.modelsTestLatencySingleTooltip]);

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
        return {
          key: model.binding_id,
          testStatus,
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
      s,
    ],
  );

  const handleCopyUrl = () => {
    if (!baseUrl) return;
    const markCopied = () => {
      setUrlCopied(true);
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        copyTimerRef.current = null;
        setUrlCopied(false);
      }, 1600);
      onCopyNotice(s.modelsCopiedProviderUrl);
    };
    navigator.clipboard.writeText(baseUrl).then(markCopied, markCopied);
  };

  const renderBatchTestControl = () => {
    if (models.length === 0) {
      return (
        <ModernToolButton
          icon={<Activity size={14} />}
          animation={activity}
          text={s.modelsBatchTest}
          onClick={onTestProvider}
          enabled={false}
        />
      );
    }

    if (isAnyTesting) {
      const testingLabel =
        retryProgress && retryProgress.total > 0
          ? fillTemplate(s.modelsRetryTestingProgress, {
              done: retryProgress.done,
              total: retryProgress.total,
            })
          : s.modelsTesting;
      return (
        <ModernToolButton
          icon={<Activity size={14} />}
          animation={activity}
          text={testingLabel}
          onClick={onTestProvider}
          enabled={false}
          isLoading
        />
      );
    }

    if (failedCount > 0) {
      const failedNames = failedModels
        .map((model) => model.display_name || model.provider_model_id)
        .join('、');
      const failedTooltip = fillTemplate(s.modelsFailedSummaryTooltip, { models: failedNames });
      const summaryLabel = fillTemplate(s.modelsSummaryWithFailed, {
        passed: passedCount,
        total: models.length,
        failed: failedCount,
      });
      const firstFailed = failedModels[0];
      const firstFailedStatus = firstFailed ? modelTestStatuses[firstFailed.binding_id] : null;
      const canInspectFailure = Boolean(onOpenTestFailure && firstFailed && firstFailedStatus);

      return (
        <div className="flex items-center gap-1.5">
          <div
            className="inline-flex h-8 items-center overflow-hidden rounded-lg border"
            style={{
              backgroundColor: 'var(--studio-badge-error-bg, #FDECEC)',
              borderColor: 'var(--studio-badge-error-border)',
              color: 'var(--studio-badge-error-fg, #7F1D1D)',
            }}
          >
            <StudioTooltip text={failedTooltip} position="above">
              <button
                type="button"
                disabled={!canInspectFailure}
                onClick={
                  canInspectFailure
                    ? () => onOpenTestFailure!(firstFailed, firstFailedStatus!)
                    : undefined
                }
                className={`inline-flex h-full items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors ${
                  canInspectFailure
                    ? 'cursor-pointer hover:bg-[var(--studio-badge-error-hover-bg)]'
                    : 'cursor-default'
                }`}
              >
                <AlertCircle size={14} className="shrink-0" />
                <span className="whitespace-nowrap tabular-nums">{summaryLabel}</span>
              </button>
            </StudioTooltip>

            <span
              aria-hidden="true"
              className="h-4 w-px shrink-0"
              style={{ backgroundColor: 'var(--studio-badge-error-border)' }}
            />

            <StudioTooltip
              text={fillTemplate(s.modelsRetryFailedTooltip, { count: failedCount })}
              position="above"
            >
              <button
                type="button"
                onClick={() =>
                  onRetryFailedModels ? onRetryFailedModels(failedModels) : onTestProvider()
                }
                className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors hover:bg-[var(--studio-badge-error-hover-bg)] active:brightness-95"
              >
                <RotateCw size={13} className="shrink-0" />
                <span className="whitespace-nowrap">{s.modelsRetryFailedShort}</span>
              </button>
            </StudioTooltip>
          </div>

          <StudioIconButton
            variant="outlined"
            size={32}
            icon={<Activity size={14} />}
            tooltip={s.modelsRetestAll}
            tooltipPosition="above"
            onClick={onTestProvider}
          />
        </div>
      );
    }

    if (hasTested) {
      const allPassed = passedCount === models.length;
      const untestedCount = models.length - passedCount;
      const statusLabel = allPassed
        ? fillTemplate(s.modelsPassedShort, { passed: passedCount, total: models.length })
        : fillTemplate(s.modelsPartialTestedShort, { passed: passedCount, total: models.length });
      const statusTooltip = allPassed
        ? latencyTooltip
        : [
            fillTemplate(s.modelsPartialTestedTooltip, {
              passed: passedCount,
              untested: untestedCount,
            }),
            latencyTooltip,
          ]
            .filter(Boolean)
            .join('\n');
      const actionLabel = allPassed ? s.modelsRetest : s.modelsBatchTest;
      const actionTooltip = allPassed
        ? s.modelsRetestAll
        : fillTemplate(s.modelsBatchTestTooltip, { count: models.length });

      return (
        <div
          className="inline-flex h-8 items-center overflow-hidden rounded-lg border"
          style={{
            backgroundColor: 'var(--studio-badge-success-bg, #E6F2EC)',
            borderColor: 'var(--studio-badge-success-border)',
            color: 'var(--studio-badge-success-fg, #064E3B)',
          }}
        >
          <StudioTooltip text={statusTooltip} position="above">
            <span className="inline-flex h-full items-center gap-1.5 px-2.5 text-xs font-semibold select-none">
              <CheckCircle2 size={14} className="shrink-0" />
              <span className="whitespace-nowrap tabular-nums">{statusLabel}</span>
            </span>
          </StudioTooltip>

          <span
            aria-hidden="true"
            className="h-4 w-px shrink-0"
            style={{ backgroundColor: 'var(--studio-badge-success-border)' }}
          />

          <StudioTooltip text={actionTooltip} position="above">
            <button
              type="button"
              onClick={onTestProvider}
              className="inline-flex h-full cursor-pointer items-center gap-1.5 px-2.5 text-xs font-semibold transition-colors hover:bg-[var(--studio-badge-success-hover-bg)] active:brightness-95"
            >
              {allPassed ? (
                <RotateCw size={13} className="shrink-0" />
              ) : (
                <Activity size={13} className="shrink-0" />
              )}
              <span className="whitespace-nowrap">{actionLabel}</span>
            </button>
          </StudioTooltip>
        </div>
      );
    }

    return (
      <StudioTooltip
        text={fillTemplate(s.modelsBatchTestTooltip, { count: models.length })}
        position="above"
      >
        <ModernToolButton
          icon={<Activity size={14} />}
          animation={activity}
          text={s.modelsBatchTest}
          onClick={onTestProvider}
          enabled={models.length > 0}
        />
      </StudioTooltip>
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
          {renderBatchTestControl()}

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
