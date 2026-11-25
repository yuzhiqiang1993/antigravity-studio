import type { AccountInfo, AccountQuotaSnapshot } from '../../../../types';
import type { SchedulingGroup } from '../../../../domain/quota/modelCapabilities';
import {
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  type AccountPoolRelayConfig,
  type AccountPoolRelayStrategy,
} from '../../../../domain/quota/types';
import { normalizeAccountPoolStrategy } from '../../../../utils/accountPoolStrategy';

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

export function normalizeExcludedIDs(ids: string[] | undefined, accounts: AccountInfo[]): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').toLowerCase(),
      account.id,
    ])
  );
  return new Set(
    (ids || []).map((id) => byEmail.get(String(id).toLowerCase()) || id)
  );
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
  return {
    baseRevision: revision,
    enabled: config.enabled ?? true,
    strategy: normalizeAccountPoolStrategy(config.strategy),
    candidateMinPercent: config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT,
    cooldownSeconds: config.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
    excludedIDs: normalizeExcludedIDs(config.excluded_account_ids, accounts),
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
  const saved = normalizeExcludedIDs(config.excluded_account_ids, accounts);
  return draft.baseRevision !== null && draft.baseRevision === revision &&
    draft.enabled === config.enabled &&
    draft.strategy === normalizeAccountPoolStrategy(config.strategy) &&
    draft.candidateMinPercent === config.candidate_min_percent &&
    draft.cooldownSeconds === config.rate_limit_cooldown_seconds && draft.excludedIDs.size === saved.size &&
    [...draft.excludedIDs].every((id) => saved.has(id));
}
