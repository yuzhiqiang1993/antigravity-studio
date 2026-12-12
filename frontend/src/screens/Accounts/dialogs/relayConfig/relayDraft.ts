import type { AccountInfo, AccountQuotaSnapshot } from '../../../../types';
import type { SchedulingGroup } from '../../../../domain/quota/modelCapabilities';
import type { AccountPoolRelayConfig, AccountPoolRelayStrategy } from '../../../../domain/quota/types';
import { normalizeExcludedAccountIDs, normalizeRelayConfig } from '../../../../domain/quota/accountPoolRelayLogic';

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
}

export interface RelayDialogDraftState {
  baseRevision: number | null;
  enabled: boolean;
  strategy: AccountPoolRelayStrategy;
  candidateMinPercent: number;
  cooldownSeconds: number;
  excludedIDs: Set<string>;
  saveError: string;
}

export type RelayDialogDraftAction =
  | { type: 'PATCH'; patch: Partial<RelayDialogDraftState> }
  | {
      type: 'UPDATE_EXCLUDED';
      updater: (prev: Set<string>) => Set<string>;
    }
  | {
      type: 'RESET';
      config: AccountPoolRelayConfig;
      revision: number | null;
      accounts: AccountInfo[];
    };

export function createInitialRelayDialogDraft(
  config: AccountPoolRelayConfig,
  revision: number | null,
  accounts: AccountInfo[],
): RelayDialogDraftState {
  const saved = normalizeRelayConfig(config);
  return {
    baseRevision: revision,
    enabled: saved.enabled,
    strategy: saved.strategy,
    candidateMinPercent: saved.candidate_min_percent,
    cooldownSeconds: saved.rate_limit_cooldown_seconds,
    excludedIDs: normalizeExcludedAccountIDs(saved.excluded_account_ids, accounts),
    saveError: '',
  };
}

export function relayDialogDraftReducer(
  state: RelayDialogDraftState,
  action: RelayDialogDraftAction,
): RelayDialogDraftState {
  switch (action.type) {
    case 'PATCH':
      return { ...state, ...action.patch };
    case 'UPDATE_EXCLUDED':
      return { ...state, excludedIDs: action.updater(state.excludedIDs) };
    case 'RESET':
      return createInitialRelayDialogDraft(
        action.config,
        action.revision,
        action.accounts,
      );
    default:
      return state;
  }
}

export function relayPreviewMatchesDraft(
  draft: RelayDialogDraftState, config: AccountPoolRelayConfig, revision: number | null, accounts: AccountInfo[],
) {
  if (draft.baseRevision === null || draft.baseRevision !== revision) return false;
  const saved = createInitialRelayDialogDraft(config, revision, accounts);
  return draft.enabled === saved.enabled &&
    draft.strategy === saved.strategy &&
    draft.candidateMinPercent === saved.candidateMinPercent &&
    draft.cooldownSeconds === saved.cooldownSeconds &&
    draft.excludedIDs.size === saved.excludedIDs.size &&
    [...draft.excludedIDs].every((id) => saved.excludedIDs.has(id));
}
