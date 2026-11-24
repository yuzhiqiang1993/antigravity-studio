import type { AccountInfo, AccountQuotaSnapshot } from '../../../../types';
import type { SchedulingGroup } from '../../../../domain/quota/modelCapabilities';
import {
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
  type AccountPoolRelayConfig,
  type AccountPoolRelayStrategy,
} from '../../../../domain/quota/types';
import {
  normalizeModelPreferredAccountsMap,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
  resolveModelPriorityFallback,
} from '../../../../domain/quota/modelDispatchLogic';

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
  modelDispatchEnabled: boolean;
  strategy: AccountPoolRelayStrategy;
  priorityFallback: boolean;
  modelPreferredAccounts: Record<string, string[]>;
  dispatchTab: 'accounts' | 'pool';
  candidateMinPercent: number;
  cooldownSeconds: number;
  excludedIDs: Set<string>;
  saveError: string;
}

export type RelayDialogDraftAction =
  | { type: 'PATCH'; patch: Partial<RelayDialogDraftState> }
  | {
      type: 'SET_PREFERRED_ACCOUNTS';
      updater:
        | Record<string, string[]>
        | ((prev: Record<string, string[]>) => Record<string, string[]>);
    }
  | {
      type: 'UPDATE_EXCLUDED';
      updater: (prev: Set<string>) => Set<string>;
    }
  | {
      type: 'RESET';
      config: AccountPoolRelayConfig;
      revision: number | null;
      accounts: AccountInfo[];
      overrideModelDispatchEnabled?: boolean | null;
      dispatchTab?: 'accounts' | 'pool';
    };

export function createInitialRelayDialogDraft(
  config: AccountPoolRelayConfig,
  revision: number | null,
  accounts: AccountInfo[],
  initialModelDispatchEnabled?: boolean | null,
  initialDispatchTab?: 'accounts' | 'pool' | null,
): RelayDialogDraftState {
  const nextModelDispatchEnabled =
    initialModelDispatchEnabled ?? resolveModelDispatchEnabled(config);
  return {
    baseRevision: revision,
    enabled: initialModelDispatchEnabled === true ? true : (config.enabled ?? true),
    modelDispatchEnabled: nextModelDispatchEnabled,
    strategy: resolveCorePoolStrategy(config),
    priorityFallback: resolveModelPriorityFallback(config),
    modelPreferredAccounts: normalizeModelPreferredAccountsMap(config.model_preferred_accounts),
    dispatchTab: initialDispatchTab ?? 'accounts',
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
    case 'SET_PREFERRED_ACCOUNTS': {
      const next =
        typeof action.updater === 'function'
          ? action.updater(state.modelPreferredAccounts)
          : action.updater;
      return { ...state, modelPreferredAccounts: next };
    }
    case 'UPDATE_EXCLUDED':
      return { ...state, excludedIDs: action.updater(state.excludedIDs) };
    case 'RESET': {
      const next = createInitialRelayDialogDraft(
        action.config,
        action.revision,
        action.accounts,
        action.overrideModelDispatchEnabled,
        action.dispatchTab ?? state.dispatchTab,
      );
      return next;
    }
    default:
      return state;
  }
}

export function relayPreviewMatchesDraft(
  draft: RelayDialogDraftState, config: AccountPoolRelayConfig, revision: number | null, accounts: AccountInfo[],
) {
  const saved = normalizeExcludedIDs(config.excluded_account_ids, accounts);
  return draft.baseRevision !== null && draft.baseRevision === revision &&
    draft.enabled === config.enabled && draft.modelDispatchEnabled === resolveModelDispatchEnabled(config) &&
    draft.strategy === resolveCorePoolStrategy(config) && draft.candidateMinPercent === config.candidate_min_percent &&
    draft.cooldownSeconds === config.rate_limit_cooldown_seconds && draft.excludedIDs.size === saved.size &&
    [...draft.excludedIDs].every((id) => saved.has(id));
}
