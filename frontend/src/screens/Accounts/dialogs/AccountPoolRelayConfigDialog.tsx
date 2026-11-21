import { useMemo } from 'react';
import { Route } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { AccountPoolRelayConfig } from '../../../domain/quota/types';
import type { SchedulingGroup } from '../../../domain/quota/modelCapabilities';
import { relayDisableReasonTooltipKey } from '../../../domain/quota/accountPoolRelayLogic';
import { hasModelDispatchRules, normalizeModelPreferredAccountsMap } from '../../../domain/quota/modelDispatchLogic';
import { ModelDispatchConfigSection } from './ModelDispatchConfigSection';
import { RelayStrategySidebar } from './RelayStrategySidebar';
import { RelayCandidatePoolSection } from './RelayCandidatePoolSection';
import { RelaySaveActions } from './relayConfig/RelaySaveActions';
import { RelayWorkspaceHeader } from './relayConfig/RelayWorkspaceHeader';
import { useRelayCandidates } from './relayConfig/useRelayCandidates';
import { useRelayDispatchEvaluation } from './relayConfig/useRelayDispatchEvaluation';
import { useRelayDraft, useRelayDraftSave } from './relayConfig/useRelayDraft';

export { STRATEGY_DETAILS, COOLDOWNS } from './RelayStrategySidebar';
export { normalizeExcludedIDs } from './relayConfig/relayDraft';

export interface AccountPoolRelayConfigDialogProps {
  open: boolean;
  onClose: () => void;
  config: AccountPoolRelayConfig;
  configRevision: number | null;
  onRefreshConfig: () => Promise<{ config: AccountPoolRelayConfig; revision: number }>;
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  topRelayAccounts: AccountInfo[];
  previewGroup: SchedulingGroup;
  onPreviewGroupChange: (group: SchedulingGroup) => void;

  activeHostEmails?: string[];
  ideActiveEmail?: string;
  appCliActiveEmail?: string;
  isPrivacyMode: boolean;
  onSave: (config: AccountPoolRelayConfig, expectedRevision: number) => Promise<void | boolean>;
  isDark: boolean;
  initialModelDispatchEnabled?: boolean | null;
  initialDispatchTab?: 'accounts' | 'pool' | null;
  focusAccountId?: string | null;
}

export function AccountPoolRelayConfigDialog(props: AccountPoolRelayConfigDialogProps) {
  const { t } = useTranslation();
  const { open, configRevision, quotas, focusAccountId, isPrivacyMode, isDark } = props;
  const session = useRelayDraft(props);
  const { draft, dispatchDraft } = session;
  const patch = (values: Partial<typeof draft>) => dispatchDraft({ type: 'PATCH', patch: values });
  const { excludedIDs, candidateMinPercent, cooldownSeconds, modelDispatchEnabled, priorityFallback, strategy,
    modelPreferredAccounts, dispatchTab } = draft;
  const { pool, relayDisableReason } = useRelayCandidates(props, draft, dispatchDraft);
  const effectiveEnabled = relayDisableReason === null && draft.enabled;
  const normalized = useMemo(() => normalizeModelPreferredAccountsMap(modelPreferredAccounts), [modelPreferredAccounts]);
  const modelDispatchMissingRules = effectiveEnabled && modelDispatchEnabled &&
    !hasModelDispatchRules({ model_preferred_accounts: normalized });
  const { dispatchEvaluation, dispatchModelOptions } = useRelayDispatchEvaluation(open, draft, quotas, normalized);
  const actions = useRelayDraftSave(props, session, effectiveEnabled, normalized, modelDispatchMissingRules);

  if (!open) return null;
  return (
    <StudioDialogScaffold
      title={t('accountsRelayConfigTitle' as never) || '智能切号与自动接力调度配置'}
      icon={<Route size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
      maxWidth={1040}
      contentClassName="flex min-h-0 flex-col !overflow-hidden max-sm:!overflow-y-auto"
      onDismiss={actions.close}
      disableBackdropClose={actions.saving}
      actions={<RelaySaveActions actions={actions} baseRevision={draft.baseRevision} configRevision={configRevision}
        saveError={draft.saveError} modelDispatchMissingRules={modelDispatchMissingRules} />}
    >
      <fieldset
        disabled={actions.saving}
        aria-busy={actions.saving}
        className="m-0 grid h-[min(640px,calc(86vh-156px))] min-h-0 min-w-0 grid-cols-[288px_minmax(0,1fr)] gap-4 border-0 p-0 max-md:h-auto max-md:grid-cols-1 max-md:shrink-0"
      >
        <RelayStrategySidebar
          isDark={isDark}
          effectiveEnabled={effectiveEnabled}
          insufficientAccounts={relayDisableReason !== null}
          switchDisabledTooltip={relayDisableReason ? t(relayDisableReasonTooltipKey(relayDisableReason)) : ''}
          candidateMinPercent={candidateMinPercent}
          cooldownSeconds={cooldownSeconds}
          modelDispatchEnabled={modelDispatchEnabled}
          priorityFallback={priorityFallback}
          strategy={strategy}
          onEnabledChange={(val) => patch({ enabled: val })}
          onCandidateMinPercentChange={(val) => patch({ candidateMinPercent: val })}
          onCooldownSecondsChange={(val) => patch({ cooldownSeconds: val })}
          onModelDispatchEnabledChange={(val) => patch({ modelDispatchEnabled: val })}
          onPriorityFallbackChange={(val) => patch({ priorityFallback: val })}
          onStrategyChange={(val) => patch({ strategy: val })}
        />
        <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-2.5 max-md:flex-none">
          <RelayWorkspaceHeader draft={draft} pool={pool} configuredPriorityModelCount={Object.keys(normalized).length}
            onSelectTab={(tab) => patch({ dispatchTab: tab })} />
          {modelDispatchEnabled && dispatchTab !== 'pool' ? (
            <section className="flex min-h-0 flex-1 flex-col gap-2 max-sm:flex-none" aria-label={t('accountsPoolModelDispatchLabel')}>
              <ModelDispatchConfigSection
                accounts={pool.candidates}
                quotas={quotas}
                excludedIDs={excludedIDs}
                availabilityBySeries={dispatchEvaluation?.availability}
                modelOptions={dispatchModelOptions}
                preferredAccounts={modelPreferredAccounts}
                focusAccountId={focusAccountId}
                isPrivacyMode={isPrivacyMode}
                isDark={isDark}
                onChangePreferredAccounts={(updater) =>
                  dispatchDraft({ type: 'SET_PREFERRED_ACCOUNTS', updater })
                }
              />
            </section>
          ) : (
            <RelayCandidatePoolSection {...pool} />
          )}
        </div>
      </fieldset>
    </StudioDialogScaffold>
  );
}
