import type {
  AccountInfo,
  BrowserFingerprintOverride,
  CreateManagedBrowserProfileRequest,
  ManagedBrowserProfileView,
  UpdateManagedBrowserProfileRequest,
} from '../../types/ipc';
import {
  suggestProfileNameFromEmail,
  type BrowserFingerprintMode,
  type BrowserProxyMode,
  type BrowserTimezoneMode,
} from '../../domain/browser/targetDisplay';
import {
  customProxyToDraft,
  parseCustomProxyDraft,
  type CustomProxyDraft,
} from './BrowserCustomProxyFields';

export interface FingerprintOverrideDraft {
  cores: number; // 0 = 自动派生
  memory: number; // 0 = 自动派生
  webglVendor: string;
  webglRenderer: string;
  windowWidth: string;
  windowHeight: string;
}

export interface BrowserProfileFormDraft {
  name: string;
  browserId: string;
  needsBrowser?: boolean;
  bindAccountId: string;
  proxyMode: BrowserProxyMode;
  customProxyDraft: CustomProxyDraft;
  fingerprintMode: BrowserFingerprintMode;
  fingerprintSeed: string;
  fingerprintOverride: FingerprintOverrideDraft;
  timezoneMode: BrowserTimezoneMode;
  timezone: string;
  language: string;
  extraArgs: string;
  directoryPath: string;
  note: string;
}

export function emptyFingerprintOverrideDraft(): FingerprintOverrideDraft {
  return {
    cores: 0,
    memory: 0,
    webglVendor: '',
    webglRenderer: '',
    windowWidth: '',
    windowHeight: '',
  };
}

function fingerprintOverrideToDraft(ov?: BrowserFingerprintOverride | null): FingerprintOverrideDraft {
  if (!ov) return emptyFingerprintOverrideDraft();
  return {
    cores: ov.hardware_concurrency || 0,
    memory: ov.device_memory || 0,
    webglVendor: ov.webgl_vendor ?? '',
    webglRenderer: ov.webgl_renderer ?? '',
    windowWidth: ov.window_width ? String(ov.window_width) : '',
    windowHeight: ov.window_height ? String(ov.window_height) : '',
  };
}

export function parseFingerprintOverrideDraft(
  draft: FingerprintOverrideDraft,
): { value: BrowserFingerprintOverride | undefined; valid: boolean } {
  const wStr = draft.windowWidth.trim();
  const hStr = draft.windowHeight.trim();
  const w = wStr ? Number.parseInt(wStr, 10) : 0;
  const h = hStr ? Number.parseInt(hStr, 10) : 0;
  if (wStr && (!Number.isInteger(w) || w < 640 || w > 3840)) return { value: undefined, valid: false };
  if (hStr && (!Number.isInteger(h) || h < 480 || h > 2160)) return { value: undefined, valid: false };
  const vendor = draft.webglVendor.trim();
  const renderer = draft.webglRenderer.trim();
  if (!draft.cores && !draft.memory && !vendor && !renderer && !w && !h) {
    return { value: undefined, valid: true };
  }
  return {
    valid: true,
    value: {
      hardware_concurrency: draft.cores || undefined,
      device_memory: draft.memory || undefined,
      webgl_vendor: vendor || undefined,
      webgl_renderer: renderer || undefined,
      window_width: w || undefined,
      window_height: h || undefined,
    },
  };
}

export function hasCustomFingerprintDraft(draft: BrowserProfileFormDraft): boolean {
  const ov = draft.fingerprintOverride;
  return Boolean(
    draft.fingerprintSeed.trim() ||
    ov.cores ||
    ov.memory ||
    ov.webglRenderer.trim() ||
    ov.windowWidth.trim() ||
    ov.windowHeight.trim(),
  );
}

export function createBrowserProfileFormDraft(params: {
  mode: 'create' | 'edit';
  editingProfile?: ManagedBrowserProfileView | null;
  defaultBrowserId: string;
  initialAccount?: AccountInfo | null;
}): BrowserProfileFormDraft {
  const { mode, editingProfile, defaultBrowserId, initialAccount } = params;
  if (mode === 'edit' && editingProfile) {
    return {
      name: editingProfile.name ?? '',
      browserId: editingProfile.needs_browser ? '' : editingProfile.browser_id ?? '',
      needsBrowser: editingProfile.needs_browser,
      bindAccountId: editingProfile.bound_account_ids?.[0] ?? '',
      proxyMode: (editingProfile.proxy_mode as BrowserProxyMode) || 'account',
      customProxyDraft: customProxyToDraft(editingProfile.custom_proxy),
      fingerprintMode: editingProfile.fingerprint_mode === 'off' ? 'off' : 'isolated',
      fingerprintSeed: editingProfile.fingerprint_seed ?? '',
      fingerprintOverride: fingerprintOverrideToDraft(editingProfile.fingerprint_override),
      timezoneMode: (editingProfile.timezone_mode as BrowserTimezoneMode) || 'auto',
      timezone: editingProfile.timezone ?? '',
      language: editingProfile.language ?? '',
      extraArgs: editingProfile.extra_args ?? '',
      directoryPath: editingProfile.directory_path ?? '',
      note: editingProfile.note ?? '',
    };
  }
  return {
    name: suggestProfileNameFromEmail(initialAccount?.profile?.email),
    browserId: defaultBrowserId,
    bindAccountId: initialAccount?.id ?? '',
    proxyMode: 'account',
    customProxyDraft: customProxyToDraft(null),
    fingerprintMode: 'isolated',
    fingerprintSeed: '',
    fingerprintOverride: emptyFingerprintOverrideDraft(),
    timezoneMode: 'auto',
    timezone: '',
    language: '',
    extraArgs: '',
    directoryPath: '',
    note: '',
  };
}

export function isBrowserProfileDraftValid(
  mode: 'create' | 'edit',
  draft: BrowserProfileFormDraft,
  isGecko: boolean,
): boolean {
  const parsedCustom = draft.proxyMode === 'custom' ? parseCustomProxyDraft(draft.customProxyDraft) : null;
  const proxyValid = draft.proxyMode !== 'custom' || isGecko || parsedCustom !== null;
  const tzValid = draft.timezoneMode !== 'custom' || draft.timezone.trim().length > 0;
  const fpValid =
    draft.fingerprintMode === 'off' ||
    isGecko ||
    parseFingerprintOverrideDraft(draft.fingerprintOverride).valid;
  return (
    proxyValid &&
    tzValid &&
    fpValid &&
    draft.name.trim().length > 0 &&
    ((mode === 'edit' && !draft.needsBrowser) || draft.browserId.trim().length > 0)
  );
}

export function buildCreateProfileRequest(draft: BrowserProfileFormDraft): CreateManagedBrowserProfileRequest {
  const customProxy = draft.proxyMode === 'custom' ? parseCustomProxyDraft(draft.customProxyDraft) : null;
  const fpOverride = parseFingerprintOverrideDraft(draft.fingerprintOverride).value;
  return {
    name: draft.name.trim(),
    browser_id: draft.browserId.trim(),
    proxy_mode: draft.proxyMode,
    custom_proxy: customProxy ?? undefined,
    timezone_mode: draft.timezoneMode,
    timezone: draft.timezone.trim() || undefined,
    language: draft.language.trim() || undefined,
    fingerprint_mode: draft.fingerprintMode,
    fingerprint_seed: draft.fingerprintSeed.trim() || undefined,
    fingerprint_override: fpOverride,
    extra_args: draft.extraArgs.trim() || undefined,
    directory_path: draft.directoryPath.trim() || undefined,
    note: draft.note.trim(),
    bind_account_id: draft.bindAccountId.trim(),
  };
}

export function buildUpdateProfileRequest(
  id: string,
  draft: BrowserProfileFormDraft,
  updateBinding: boolean,
): UpdateManagedBrowserProfileRequest {
  const customProxy = draft.proxyMode === 'custom' ? parseCustomProxyDraft(draft.customProxyDraft) : null;
  const fpOverride = parseFingerprintOverrideDraft(draft.fingerprintOverride).value;
  return {
    id,
    ...(draft.needsBrowser ? { browser_id: draft.browserId.trim() } : {}),
    name: draft.name.trim(),
    proxy_mode: draft.proxyMode,
    custom_proxy: customProxy ?? undefined,
    timezone_mode: draft.timezoneMode,
    timezone: draft.timezone.trim() || undefined,
    language: draft.language.trim() || undefined,
    fingerprint_mode: draft.fingerprintMode,
    fingerprint_seed: draft.fingerprintSeed.trim() || undefined,
    fingerprint_override: fpOverride,
    extra_args: draft.extraArgs.trim() || undefined,
    note: draft.note.trim(),
    update_binding: updateBinding,
    bind_account_id: updateBinding ? draft.bindAccountId.trim() : undefined,
  };
}
