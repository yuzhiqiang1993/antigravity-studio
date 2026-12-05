import { Sparkles, X } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { useTranslation } from '../../../i18n';
import type { AccountInfo } from '../../../types';
import { ScreeningAccounts } from './claudeScreening/ScreeningAccounts';
import { ScreeningConfig } from './claudeScreening/ScreeningConfig';
import { ScreeningFooter, ScreeningProgressBar } from './claudeScreening/ScreeningProgress';
import { useClaudeScreeningSession } from './claudeScreening/useClaudeScreeningSession';
import { useScreeningActions, useScreeningSelection } from './claudeScreening/useScreeningActions';

export interface ClaudeScreeningDialogProps {
  accounts: AccountInfo[];
  isPrivacyMode: boolean;
  initialSelectedAccountId?: string | null;
  onDismiss: () => void;
  onApplied?: () => void;
}

export function ClaudeScreeningDialog(props: ClaudeScreeningDialogProps) {
  const { t } = useTranslation();
  const session = useClaudeScreeningSession(props.initialSelectedAccountId);
  const selection = useScreeningSelection(props.accounts, session);
  const actions = useScreeningActions(session, props);
  return (
    <StudioDialogScaffold
      bare
      title={t('claudeScreeningTitle')}
      maxWidth={780}
      height={680}
      maxHeight="92vh"
      cardStyle={{ minWidth: 580 }}
      onDismiss={actions.close}
      disableBackdropClose={actions.isApplying}
      disableEscapeKey={actions.isApplying}
    >
      <div className="flex shrink-0 items-center justify-between border-b px-6 py-4" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]">
            <Sparkles className="h-5 w-5" />
          </div>
          <div>
            <h2 className="text-lg font-semibold text-[var(--studio-text-primary)] leading-6">
              {t('claudeScreeningTitle')}
            </h2>
            <p className="text-xs text-[var(--studio-text-secondary)] leading-4 mt-0.5">
              {t('claudeScreeningSubtitle')}
            </p>
          </div>
        </div>
        <button
          type="button"
          aria-label={t('claudeScreeningClose')}
          disabled={actions.isApplying}
          onClick={actions.close}
          className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--studio-icon-base)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] hover:text-[var(--studio-text-primary)] cursor-pointer"
        >
          <X className="h-5 w-5" />
        </button>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-6 py-4">
        <ScreeningConfig session={session} />
        <ScreeningProgressBar progress={session.progress} />
        <ScreeningAccounts accounts={props.accounts} isPrivacyMode={props.isPrivacyMode}
          progress={session.progress} selection={selection} />
      </div>
      <ScreeningFooter progress={session.progress} actions={actions} accountCount={props.accounts.length}
        modelCount={session.selectedModelIds.size} />
    </StudioDialogScaffold>
  );
}
