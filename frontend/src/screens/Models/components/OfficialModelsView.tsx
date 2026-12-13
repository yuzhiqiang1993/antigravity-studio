import React, { useMemo } from 'react';
import { RefreshCw, CircleUserRound, Layers, LogIn } from 'lucide-react';
import { ModelCardGrid, UniversalModelCard } from './UniversalModelCard';
import {
  OfficialCatalogToolbar,
  type OfficialCatalogAccountOption,
} from './OfficialCatalogToolbar';
import { SkeletonCard } from '../../../components/ui/StudioDialogScaffold';
import { useTranslation } from '../../../i18n';
import { useAccountStore } from '../../../stores/useAccountStore';
import { indexOfficialCompressionAssignments } from '../../../domain/model/grouping';
import { createCongestionLookup } from '../../../domain/quota/bankedResetUtils';
import { createOfficialCardState, buildOfficialMetaInfo } from '../lib/stateFactory';
import type {
  OfficialCatalogHostPreference,
  OfficialCatalogHostResolution,
} from '../../../domain/model/officialHost';
import type { ModelCompressionPolicyAssignment } from '../../../types/ipc';
import type {
  GroupedOfficialModel,
  ModelMetaInfo,
  ModelTestStatus,
} from '../../../domain/model/types';

export type { OfficialCatalogAccountOption };

export interface OfficialModelsViewProps {
  groupedModels: GroupedOfficialModel[];
  isFetching: boolean;
  disabledCatalogModelIds: string[];
  compressionPolicyAssignments: ModelCompressionPolicyAssignment[];
  /** 测试汇总文案（由页面在测试完成后写入） */
  testSummary: string | null;
  isTestSuccess: boolean;
  fetchError: string | null;
  isTesting: boolean;
  hasAccounts: boolean;
  isDebugMode: boolean;
  modelTestStatuses: Record<string, ModelTestStatus>;
  hostResolution: OfficialCatalogHostResolution;
  isUpdatingHost?: boolean;
  onSelectHost: (host: OfficialCatalogHostPreference) => void;
  selectedAccountID: string;
  accountOptions: OfficialCatalogAccountOption[];
  onSelectAccount: (accountID: string) => void;
  onToggleGroup: (group: GroupedOfficialModel) => void;
  onEditPolicy: (modelId: string) => void;
  onOpenVisionDetail: (modelName: string, supportsVision: boolean) => void;
  onOpenReasoningDetail: (modelName: string, levels: string[]) => void;
  onOpenInfoDetail: (meta: ModelMetaInfo) => void;
  onRefresh: () => void;
  onTestConnection: () => void;
  onViewRawJson: () => void;
  onViewModifiedJson: () => void;
  onNavigateToAccounts?: () => void;
  onOpenNetworkSettings?: () => void;
  className?: string;
}

function useOfficialModelCards(props: OfficialModelsViewProps) {
  const {
    groupedModels, disabledCatalogModelIds, compressionPolicyAssignments,
    onToggleGroup, onEditPolicy, onOpenVisionDetail, onOpenReasoningDetail, onOpenInfoDetail,
  } = props;

  const { s } = useTranslation();
  const quotas = useAccountStore((st) => st.quotas);
  const availability = useMemo(() => {
    const lookup = createCongestionLookup(Object.values(quotas));
    return groupedModels.map((group) => lookup([
      group.baseItem.catalogModelId,
      group.baseItem.runtimeModelId,
      group.baseItem.canonicalModelId,
      group.baseItem.providerModelId,
      ...group.variants.flatMap((v) => [
        v.model.catalogModelId,
        v.model.runtimeModelId,
        v.model.canonicalModelId,
        v.model.providerModelId,
      ]),
    ]));
  }, [groupedModels, quotas]);
  const disabledIds = useMemo(() => new Set(disabledCatalogModelIds), [disabledCatalogModelIds]);
  const policyIndex = useMemo(
    () => indexOfficialCompressionAssignments(compressionPolicyAssignments),
    [compressionPolicyAssignments],
  );
  const cards = useMemo(
    () =>
      groupedModels.map((group, index) => ({
        key: group.baseItem.catalogModelId,
        state: createOfficialCardState(
          {
            group,
            disabledCatalogModelIds: disabledIds,
            policyIndex,
            availabilityState: availability[index],
            onToggle: () => onToggleGroup(group),
            onEditPolicy: () => onEditPolicy(group.baseItem.catalogModelId),
            onOpenVisionDetail: () => onOpenVisionDetail(group.baseName, group.baseItem.supportsVision),
            onOpenReasoningDetail: () =>
              onOpenReasoningDetail(group.baseName, group.variants.map((variant) => variant.label)),
            onOpenInfoDetail: () => onOpenInfoDetail(buildOfficialMetaInfo(group)),
          },
          s,
        ),
      })),
    [
      groupedModels,
      disabledIds,
      policyIndex,
      availability,
      onToggleGroup,
      onEditPolicy,
      onOpenVisionDetail,
      onOpenReasoningDetail,
      onOpenInfoDetail,
      s,
    ],
  );

  return { cards, s };
}

export const OfficialModelsView: React.FC<OfficialModelsViewProps> = (props) => {
  const { groupedModels, isFetching, hasAccounts, onRefresh, onNavigateToAccounts, className } = props;

  const { cards, s } = useOfficialModelCards(props);
  return (
    <div className={`flex w-full flex-col gap-3.5 ${className ?? ''}`}>
      {/* 状态条 + 工具栏 */}
      <OfficialCatalogToolbar {...props} groupedModelCount={groupedModels.length} />

      {/* 内容区 */}
      {groupedModels.length === 0 && isFetching ? (
        <ModelCardGrid>
          {Array.from({ length: 6 }).map((_, index) => (
            <SkeletonCard key={index} height={172} />
          ))}
        </ModelCardGrid>
      ) : groupedModels.length === 0 ? (
        <div
          className="flex w-full flex-col items-center gap-3 rounded-2xl border px-8 py-12"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
          }}
        >
          {hasAccounts ? (
            <Layers size={44} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
          ) : (
            <CircleUserRound size={44} style={{ color: 'var(--md-sys-color-primary)' }} />
          )}
          <span className="text-base font-semibold" style={{ color: 'var(--md-sys-color-on-surface)' }}>
            {hasAccounts ? s.modelsNoOfficialDetected : s.modelsNoAccountTitle}
          </span>
          <span className="text-xs" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {hasAccounts ? s.modelsNoOfficialHint : s.modelsNoAccountHint}
          </span>

          <div className="mt-1 flex items-center gap-2">
            {!hasAccounts && onNavigateToAccounts && (
              <button
                type="button"
                onClick={onNavigateToAccounts}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98]"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                <LogIn size={14} />
                <span>{s.modelsGoToAccounts}</span>
              </button>
            )}
            {hasAccounts ? (
              <button
                type="button"
                disabled={isFetching}
                onClick={onRefresh}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.05] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary)',
                  color: 'var(--md-sys-color-on-primary)',
                }}
              >
                <RefreshCw size={14} />
                <span>{s.modelsRefreshOfficial}</span>
              </button>
            ) : (
              <button
                type="button"
                disabled={isFetching}
                onClick={onRefresh}
                className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-4 py-2 text-xs font-semibold transition-all hover:brightness-[1.03] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55"
                style={{
                  borderColor: 'var(--md-sys-color-outline-variant)',
                  color: 'var(--md-sys-color-on-surface)',
                }}
              >
                <RefreshCw size={14} />
                <span>{s.commonRefresh}</span>
              </button>
            )}
          </div>
        </div>
      ) : (
        <ModelCardGrid>
          {cards.map((card) => (
            <UniversalModelCard
              key={card.key}
              state={card.state}
              testStatus={props.modelTestStatuses[card.key] ?? null}
            />
          ))}
        </ModelCardGrid>
      )}
    </div>
  );
};
