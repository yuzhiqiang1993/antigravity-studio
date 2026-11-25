import { Route } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { useTranslation } from '../../../i18n';
import { relayDisableReasonTooltipKey } from '../../../domain/quota/accountPoolRelayLogic';
import { RelayStrategySidebar } from './RelayStrategySidebar';
import { RelayCandidatePoolSection } from './RelayCandidatePoolSection';
import { RelaySaveActions } from './relayConfig/RelaySaveActions';
import { RelayWorkspaceHeader } from './relayConfig/RelayWorkspaceHeader';
import { useRelayCandidates } from './relayConfig/useRelayCandidates';
import { useRelayDraft, useRelayDraftSave } from './relayConfig/useRelayDraft';
import {
  normalizeExcludedIDs,
  type AccountPoolRelayConfigDialogProps,
} from './relayConfig/relayDraft';

export { STRATEGY_DETAILS, COOLDOWNS } from './RelayStrategySidebar';
export { normalizeExcludedIDs, type AccountPoolRelayConfigDialogProps };

export function AccountPoolRelayConfigDialog(props: AccountPoolRelayConfigDialogProps) {
  const { t } = useTranslation();
  const { open, configRevision, isDark } = props;
  const session = useRelayDraft(props);
  const { draft, dispatchDraft } = session;
  const patch = (values: Partial<typeof draft>) => dispatchDraft({ type: 'PATCH', patch: values });
  const { candidateMinPercent, cooldownSeconds, strategy } = draft;
  const { pool, relayDisableReason } = useRelayCandidates(props, draft, dispatchDraft);
  const effectiveEnabled = relayDisableReason === null && draft.enabled;
  const actions = useRelayDraftSave(props, session, effectiveEnabled);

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
        saveError={draft.saveError} />}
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
          strategy={strategy}
          onEnabledChange={(val) => patch({ enabled: val })}
          onCandidateMinPercentChange={(val) => patch({ candidateMinPercent: val })}
          onCooldownSecondsChange={(val) => patch({ cooldownSeconds: val })}
          onStrategyChange={(val) => patch({ strategy: val })}
        />
        <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-2.5 max-md:flex-none">
          <RelayWorkspaceHeader draft={draft} pool={pool} />
          <RelayCandidatePoolSection {...pool} />
        </div>
      </fieldset>
    </StudioDialogScaffold>
  );
}
