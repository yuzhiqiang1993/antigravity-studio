import { create } from 'zustand';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { StudioApi } from '../ipc/bindings';

export interface AccountState {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  loading: boolean;
  activeTab: 'gemini' | 'claude';
  searchQuery: string;
  sortOrder: 'priority' | 'quota_desc' | 'reset_asc';

  isRelayModalOpen: boolean;
  isSwitchModalOpen: boolean;
  isAnomalyModalOpen: boolean;
  anomalyAccount: AccountInfo | null;

  fetchAccounts: () => Promise<void>;
  fetchQuotas: () => Promise<void>;
  /** 用后端推送的最新列表直接替换本地状态，避免额外一次全量拉取 */
  applyAccountList: (accounts: AccountInfo[]) => void;
  refreshQuotas: () => Promise<void>;
  setPrimaryAccount: (id: string) => Promise<void>;
  deleteAccount: (id: string) => Promise<void>;
  saveAccount: (account: AccountInfo) => Promise<void>;

  setActiveTab: (tab: 'gemini' | 'claude') => void;
  setSearchQuery: (query: string) => void;
  setSortOrder: (order: 'priority' | 'quota_desc' | 'reset_asc') => void;
  setRelayModalOpen: (open: boolean) => void;
  setSwitchModalOpen: (open: boolean) => void;
  setAnomalyModalOpen: (open: boolean, account?: AccountInfo | null) => void;
}

export const useAccountStore = create<AccountState>()((set, get) => ({
  accounts: [],
  quotas: {},
  loading: false,
  activeTab: 'gemini',
  searchQuery: '',
  sortOrder: 'priority',

  isRelayModalOpen: false,
  isSwitchModalOpen: false,
  isAnomalyModalOpen: false,
  anomalyAccount: null,

  fetchAccounts: async () => {
    set({ loading: true });
    try {
      const accounts = await StudioApi.getAccounts();
      set({ accounts });
    } finally {
      set({ loading: false });
    }
  },

  fetchQuotas: async () => {
    try {
      const quotas = await StudioApi.getQuotas();
      set({ quotas });
    } catch (e) {
      console.error('[useAccountStore] fetchQuotas error:', e);
    }
  },

  applyAccountList: (accounts) => {
    set({ accounts });
  },

  refreshQuotas: async () => {
    set({ loading: true });
    try {
      await StudioApi.refreshQuotas();
      const quotas = await StudioApi.getQuotas();
      set({ quotas });
    } finally {
      set({ loading: false });
    }
  },

  setPrimaryAccount: async (id: string) => {
    await StudioApi.setPrimaryAccount(id);
    await get().fetchAccounts();
  },

  deleteAccount: async (id: string) => {
    await StudioApi.deleteAccount(id);
    await get().fetchAccounts();
  },

  saveAccount: async (account: AccountInfo) => {
    await StudioApi.saveAccount(account);
    await get().fetchAccounts();
  },

  setActiveTab: (activeTab) => set({ activeTab }),
  setSearchQuery: (searchQuery) => set({ searchQuery }),
  setSortOrder: (sortOrder) => set({ sortOrder }),
  setRelayModalOpen: (isRelayModalOpen) => set({ isRelayModalOpen }),
  setSwitchModalOpen: (isSwitchModalOpen) => set({ isSwitchModalOpen }),
  setAnomalyModalOpen: (isAnomalyModalOpen, anomalyAccount = null) =>
    set({ isAnomalyModalOpen, anomalyAccount }),
}));
