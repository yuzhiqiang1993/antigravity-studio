import type {
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  ManagedBrowserProfileView,
  SystemBrowserProfile,
} from '../../types/ipc';

export type BrowserEngine = 'chromium' | 'gecko' | 'generic';
export type BrowserProxyMode = 'system' | 'account' | 'global';

export const SYSTEM_DEFAULT_TARGET: BrowserLaunchTarget = {
  mode: 'system_default',
};

export interface BrowserTargetDisplay {
  label: string;
  shortLabel: string;
  browserId: string;
  kind: 'system_default' | 'managed' | 'system' | 'custom';
  isRunning: boolean;
  isAvailable: boolean;
  proxyMode?: string;
}

export function browserTargetKey(target: BrowserLaunchTarget | null | undefined): string {
  if (!target || target.mode === 'system_default') return 'system_default';
  if (target.mode === 'managed_profile') return `managed:${target.profile_id ?? ''}`;
  if (target.mode === 'system_profile') {
    return `system:${target.browser_id ?? ''}::${target.profile_directory ?? ''}`;
  }
  return `custom:${target.browser_id ?? ''}::${target.profile_directory ?? ''}`;
}

export function sameBrowserTarget(
  a: BrowserLaunchTarget | null | undefined,
  b: BrowserLaunchTarget | null | undefined,
): boolean {
  return browserTargetKey(a) === browserTargetKey(b);
}

export function resolveAccountBindingTarget(
  snapshot: BrowserEnvironmentSnapshot | null,
  accountId: string | null | undefined,
): BrowserLaunchTarget | null {
  if (!snapshot || !accountId) return null;
  const bound = snapshot.account_bindings?.[accountId];
  if (!bound || bound.mode === 'system_default') return null;
  return bound;
}

export function resolveEffectiveTarget(
  snapshot: BrowserEnvironmentSnapshot | null,
  accountId?: string | null,
  override?: BrowserLaunchTarget | null,
): BrowserLaunchTarget {
  if (override && override.mode) return override;
  const bound = resolveAccountBindingTarget(snapshot, accountId);
  if (bound) return bound;
  if (snapshot?.default_target && snapshot.default_target.mode) {
    return snapshot.default_target;
  }
  return SYSTEM_DEFAULT_TARGET;
}

export function resolveTargetDisplay(
  snapshot: BrowserEnvironmentSnapshot | null,
  target: BrowserLaunchTarget | null | undefined,
  systemDefaultLabel: string,
): BrowserTargetDisplay {
  if (!target || target.mode === 'system_default') {
    return {
      label: systemDefaultLabel,
      shortLabel: systemDefaultLabel,
      browserId: '',
      kind: 'system_default',
      isRunning: false,
      isAvailable: true,
    };
  }
  if (target.mode === 'managed_profile') {
    const found = snapshot?.managed_profiles.find((p) => p.id === target.profile_id);
    if (found) {
      return {
        label: `${found.browser_name} · ${found.name}`,
        shortLabel: found.name,
        browserId: found.browser_id,
        kind: 'managed',
        isRunning: found.is_running,
        isAvailable: found.browser_available,
        proxyMode: found.proxy_mode,
      };
    }
    return {
      label: target.profile_id || systemDefaultLabel,
      shortLabel: target.profile_id || systemDefaultLabel,
      browserId: '',
      kind: 'managed',
      isRunning: false,
      isAvailable: false,
    };
  }
  const browser = snapshot?.browsers.find((b) => b.id === target.browser_id);
  const browserName = browser?.name || target.browser_id || systemDefaultLabel;
  if (target.mode === 'system_profile') {
    const sys = snapshot?.system_profiles.find(
      (p) => p.browser_id === target.browser_id && p.profile_directory === (target.profile_directory ?? ''),
    );
    const profLabel = sys?.display_name || target.profile_directory || '';
    return {
      label: profLabel ? `${browserName} · ${profLabel}` : browserName,
      shortLabel: profLabel || browserName,
      browserId: target.browser_id ?? '',
      kind: 'system',
      isRunning: false,
      isAvailable: browser?.available ?? false,
    };
  }
  return {
    label: browserName,
    shortLabel: browserName,
    browserId: target.browser_id ?? '',
    kind: 'custom',
    isRunning: false,
    isAvailable: browser?.available ?? false,
  };
}

export function findEmailMatchedSystemProfile(
  snapshot: BrowserEnvironmentSnapshot | null,
  email: string | null | undefined,
): SystemBrowserProfile | null {
  const normalized = (email ?? '').trim().toLowerCase();
  if (!snapshot || !normalized) return null;
  return (
    snapshot.system_profiles.find(
      (p) => (p.detected_email ?? '').trim().toLowerCase() === normalized,
    ) ?? null
  );
}

export function findManagedProfileById(
  snapshot: BrowserEnvironmentSnapshot | null,
  profileId: string | null | undefined,
): ManagedBrowserProfileView | null {
  if (!snapshot || !profileId) return null;
  return snapshot.managed_profiles.find((p) => p.id === profileId) ?? null;
}

export function suggestProfileNameFromEmail(email: string | null | undefined): string {
  const trimmed = (email ?? '').trim();
  if (!trimmed) return '';
  const at = trimmed.indexOf('@');
  return at > 0 ? trimmed.slice(0, at) : trimmed;
}

export function formatProfileBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb.toFixed(0)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(mb < 10 ? 1 : 0)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}
