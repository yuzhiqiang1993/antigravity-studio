import type { TranslationContext } from '../../i18n/types';
import { displayMaskedEmail } from '../../utils/privacy.ts';
import type {
  BrowserCustomProxy,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  ManagedBrowserProfileView,
  SystemBrowserProfile,
} from '../../types/ipc';

export type BrowserEngine = 'chromium' | 'gecko' | 'generic';
export type BrowserProxyMode = 'system' | 'account' | 'global' | 'custom';
export type BrowserTimezoneMode = 'auto' | 'system' | 'custom';
export type BrowserFingerprintMode = 'isolated' | 'off';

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
  managedProfileId?: string;
}

export interface TargetLoginAssessment {
  status: 'match' | 'mismatch' | 'unlogged' | 'unbound_default' | 'unknown';
  detectedEmail?: string;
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

// IPC 每次发布独立快照。按数组身份懒建索引，旧数组释放后不保留账号和浏览器信息。
function indexBy<T>(keyOf: (item: T) => string) {
  const cache = new WeakMap<readonly T[], Map<string, T>>();
  return (items: readonly T[] | undefined, key: string | null | undefined) => {
    if (!items || key == null) return undefined;
    let index = cache.get(items);
    if (!index) {
      index = new Map();
      for (const item of items) {
        const id = keyOf(item);
        if (!index.has(id)) index.set(id, item); // 与原先 find 的首项优先一致。
      }
      cache.set(items, index);
    }
    return index.get(key);
  };
}

const managedById = indexBy<ManagedBrowserProfileView>((p) => p.id);
const browserById = indexBy<BrowserEnvironmentSnapshot['browsers'][number]>((b) => b.id);
const profileKey = (browser: string, dir: string) => JSON.stringify([browser, dir]);
const systemByDirectory = indexBy<SystemBrowserProfile>((p) => profileKey(p.browser_id, p.profile_directory));
const systemByEmail = indexBy<SystemBrowserProfile>((p) => (p.detected_email ?? '').trim().toLowerCase());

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
    const found = managedById(snapshot?.managed_profiles, target.profile_id);
    if (found) {
      return {
        label: `${found.browser_name} · ${found.name}`,
        shortLabel: found.name,
        browserId: found.browser_id,
        kind: 'managed',
        isRunning: found.is_running,
        isAvailable: found.browser_available,
        proxyMode: found.proxy_mode,
        managedProfileId: found.id,
      };
    }
    return {
      label: target.profile_id || systemDefaultLabel,
      shortLabel: target.profile_id || systemDefaultLabel,
      browserId: '',
      kind: 'managed',
      isRunning: false,
      isAvailable: false,
      managedProfileId: target.profile_id || undefined,
    };
  }
  const browser = browserById(snapshot?.browsers, target.browser_id);
  const browserName = browser?.name || target.browser_id || systemDefaultLabel;
  if (target.mode === 'system_profile') {
    const sys = systemByDirectory(snapshot?.system_profiles, profileKey(target.browser_id ?? '', target.profile_directory ?? ''));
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
  const customDir = (target.profile_directory ?? '').trim();
  return {
    label: customDir ? `${browserName} · ${customDir}` : browserName,
    shortLabel: customDir || browserName,
    browserId: target.browser_id ?? '',
    kind: 'custom',
    isRunning: false,
    isAvailable: browser?.available ?? false,
  };
}

/** 评估目标浏览器 Profile 记录的已登录邮箱与当前 Studio 账号是否匹配（零 Cookie 侵入，仅对比 Local State）。 */
export function assessAccountTargetLoginState(
  snapshot: BrowserEnvironmentSnapshot | null,
  target: BrowserLaunchTarget | null | undefined,
  accountEmail: string | null | undefined,
  hasExplicitBinding: boolean,
): TargetLoginAssessment {
  const expected = (accountEmail ?? '').trim().toLowerCase();
  if (!expected || !snapshot) return { status: 'unknown' };

  if (!target || target.mode === 'system_default') {
    return hasExplicitBinding ? { status: 'unknown' } : { status: 'unbound_default' };
  }
  if (target.mode === 'system_profile') {
    const dir = (target.profile_directory ?? '').trim();
    // 未指定目录时，浏览器可能复用上次使用的窗口，不能假定打开的是 Default。
    if (!dir) return { status: 'unknown' };
    const sys = systemByDirectory(snapshot.system_profiles, profileKey(target.browser_id ?? '', dir));
    if (!sys || sys.engine !== 'chromium') return { status: 'unknown' };
    const detected = (sys.detected_email ?? '').trim();
    if (!detected) return { status: 'unlogged' };
    return detected.toLowerCase() === expected
      ? { status: 'match', detectedEmail: detected }
      : { status: 'mismatch', detectedEmail: detected };
  }
  if (target.mode === 'managed_profile') {
    const mp = managedById(snapshot.managed_profiles, target.profile_id);
    if (!mp || (mp.browser_engine && mp.browser_engine !== 'chromium')) return { status: 'unknown' };
    const detected = (mp.detected_email ?? '').trim();
    if (!detected) return { status: 'unlogged' };
    return detected.toLowerCase() === expected
      ? { status: 'match', detectedEmail: detected }
      : { status: 'mismatch', detectedEmail: detected };
  }
  return { status: 'unknown' };
}

export function browserLoginWarning(
  assessment: TargetLoginAssessment,
  email: string,
  privacy: boolean,
  t: TranslationContext['t'],
): string {
  if (!email || assessment.status === 'match') return '';
  if (assessment.status === 'mismatch' && assessment.detectedEmail) {
    return t('browserLoginWarningMismatch', { detected: displayMaskedEmail(assessment.detectedEmail, privacy) });
  }
  if (assessment.status === 'unlogged') {
    return t('browserLoginWarningUnlogged', { email: displayMaskedEmail(email, privacy) });
  }
  return t(assessment.status === 'unbound_default' ? 'browserLoginWarningUnbound' : 'browserLoginWarningUnknown');
}

export function formatCustomProxyLabel(proxy: BrowserCustomProxy | null | undefined): string {
  if (!proxy || !proxy.host?.trim() || !proxy.port) return '';
  const proto = (proxy.protocol || 'http').toUpperCase();
  return `${proto} ${proxy.host.trim()}:${proxy.port}`;
}

export function findEmailMatchedSystemProfile(
  snapshot: BrowserEnvironmentSnapshot | null,
  email: string | null | undefined,
): SystemBrowserProfile | null {
  const normalized = (email ?? '').trim().toLowerCase();
  if (!snapshot || !normalized) return null;
  return systemByEmail(snapshot.system_profiles, normalized) ?? null;
}

export function findManagedProfileById(
  snapshot: BrowserEnvironmentSnapshot | null,
  profileId: string | null | undefined,
): ManagedBrowserProfileView | null {
  if (!snapshot || !profileId) return null;
  return managedById(snapshot.managed_profiles, profileId) ?? null;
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
  if (mb < 1024) return `${mb.toFixed(mb >= 100 ? 0 : 1)} MB`;
  return `${(mb / 1024).toFixed(2)} GB`;
}

export function shortenLocalPath(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '-';
  const homeMatch = trimmed.match(/^\/(?:Users|home)\/[^/]+(\/.*)$/);
  return homeMatch ? `~${homeMatch[1]}` : trimmed;
}

const FP_HARDWARE_SPECS: ReadonlyArray<readonly [number, number]> = [
  [8, 8],
  [8, 16],
  [10, 16],
  [12, 16],
  [12, 32],
  [14, 32],
  [16, 32],
];

const FP_MAC_GPUS = [
  {
    shortName: 'Apple M1',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M1, Unspecified Version)',
  },
  {
    shortName: 'Apple M1 Pro',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M1 Pro, Unspecified Version)',
  },
  {
    shortName: 'Apple M2',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M2, Unspecified Version)',
  },
  {
    shortName: 'Apple M2 Pro',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M2 Pro, Unspecified Version)',
  },
  {
    shortName: 'Apple M3',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M3, Unspecified Version)',
  },
  {
    shortName: 'Apple M3 Pro',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M3 Pro, Unspecified Version)',
  },
  {
    shortName: 'Apple M4',
    vendor: 'Google Inc. (Apple)',
    renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M4, Unspecified Version)',
  },
] as const;

const FP_DESKTOP_GPUS = [
  {
    shortName: 'RTX 3060',
    vendor: 'Google Inc. (NVIDIA)',
    renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 3060 Direct3D11 vs_5_0 ps_5_0, D3D11)',
  },
  {
    shortName: 'RTX 3070',
    vendor: 'Google Inc. (NVIDIA)',
    renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 3070 Direct3D11 vs_5_0 ps_5_0, D3D11)',
  },
  {
    shortName: 'RTX 4060',
    vendor: 'Google Inc. (NVIDIA)',
    renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 4060 Direct3D11 vs_5_0 ps_5_0, D3D11)',
  },
  {
    shortName: 'RTX 4070',
    vendor: 'Google Inc. (NVIDIA)',
    renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 4070 Direct3D11 vs_5_0 ps_5_0, D3D11)',
  },
  {
    shortName: 'Intel Iris Xe',
    vendor: 'Google Inc. (Intel)',
    renderer: 'ANGLE (Intel, Intel(R) Iris(R) Xe Graphics Direct3D11 vs_5_0 ps_5_0, D3D11)',
  },
] as const;

export interface FingerprintGPUPreset {
  shortName: string;
  vendor: string;
  renderer: string;
}

export interface FingerprintPreview {
  id: string;
  cores: number;
  memory: number;
  vendor: string;
  renderer: string;
  gpuShortName: string;
  windowWidth: number;
  windowHeight: number;
  summary: string;
}

export function getPlatformGPUPresets(): readonly FingerprintGPUPreset[] {
  const isMac = typeof navigator !== 'undefined' && /mac/i.test(navigator.platform || navigator.userAgent || '');
  return isMac ? FP_MAC_GPUS : FP_DESKTOP_GPUS;
}

function inferGPUShortName(renderer: string): string {
  for (const g of [...FP_MAC_GPUS, ...FP_DESKTOP_GPUS]) {
    if (g.renderer === renderer || renderer.includes(g.shortName)) return g.shortName;
  }
  const trimmed = renderer.trim();
  return trimmed.length > 28 ? trimmed.slice(0, 28) : trimmed;
}

function splitMix64(val: bigint): bigint {
  const mask = 0xffffffffffffffffn;
  let x = (val + 0x9e3779b97f4a7c15n) & mask;
  x = ((x ^ (x >> 30n)) * 0xbf58476d1ce4e5b9n) & mask;
  x = ((x ^ (x >> 27n)) * 0x94d049bb133111ebn) & mask;
  return (x ^ (x >> 31n)) & mask;
}

/** 与 Go 端 pkg/browser/fingerprint.go 完全一致的确定性指纹前端预览（支持叠加用户硬件覆写）。 */
export function previewFingerprintProfile(
  seed: string,
  override?: {
    hardware_concurrency?: number;
    device_memory?: number;
    webgl_vendor?: string;
    webgl_renderer?: string;
    window_width?: number;
    window_height?: number;
  } | null,
): FingerprintPreview | null {
  const normalized = seed.trim().toLowerCase();
  if (!normalized) return null;
  const mask = 0xffffffffffffffffn;
  let h1 = 0xcbf29ce484222325n;
  for (let i = 0; i < normalized.length; i++) {
    h1 ^= BigInt(normalized.charCodeAt(i));
    h1 = (h1 * 0x100000001b3n) & mask;
  }
  const s1 = splitMix64(h1);
  const s2 = splitMix64((s1 ^ 0x4cf5ad432745937fn) & mask);
  const seedHi = Number((s1 >> 32n) & 0xffffffffn) >>> 0;
  const seedLo = Number(s1 & 0xffffffffn) >>> 0;
  const id = ((seedHi ^ seedLo) >>> 0).toString(16).toUpperCase().padStart(8, '0');
  const [baseCores, baseMemory] = FP_HARDWARE_SPECS[Number(s1 % BigInt(FP_HARDWARE_SPECS.length))];
  const gpus = getPlatformGPUPresets();
  const baseGpu = gpus[Number(s2 % BigInt(gpus.length))];
  const baseW = 1240 + Number((s1 >> 8n) % 14n) * 16;
  const baseH = 780 + Number((s1 >> 16n) % 10n) * 16;

  const cores = override?.hardware_concurrency || baseCores;
  const memory = override?.device_memory || baseMemory;
  const vendor = override?.webgl_vendor?.trim() || baseGpu.vendor;
  const renderer = override?.webgl_renderer?.trim() || baseGpu.renderer;
  const gpuShortName = override?.webgl_renderer?.trim() ? inferGPUShortName(renderer) : baseGpu.shortName;
  const windowWidth = override?.window_width || baseW;
  const windowHeight = override?.window_height || baseH;

  return {
    id,
    cores,
    memory,
    vendor,
    renderer,
    gpuShortName,
    windowWidth,
    windowHeight,
    summary: `FP #${id.slice(0, 6)} · ${gpuShortName} · ${cores}C/${memory}G`,
  };
}

export function previewFingerprintSummary(seed: string): string {
  return previewFingerprintProfile(seed)?.summary ?? '';
}
