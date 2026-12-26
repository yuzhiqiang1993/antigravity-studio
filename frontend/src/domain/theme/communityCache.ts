import { LEGACY_LANGUAGE } from '../../i18n/language.ts';
import { normalizeThemeLocaleTag } from './locale.ts';
import type { CommunityThemeCatalog } from '../../types/ipc';

const COMMUNITY_SNAPSHOT_KEY = 'studio:community_themes_snapshot:v1';
const SNAPSHOT_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

interface StoredCommunitySnapshot {
  version: 1;
  savedAt: number;
  language: string;
  catalog: CommunityThemeCatalog;
}

function normalizeLang(lang: string): string {
  return normalizeThemeLocaleTag(lang || LEGACY_LANGUAGE) || 'en';
}

/** 读取本机最近一次成功的主题广场快照，用于冷启动首帧秒开（不保留报错态）。 */
export function readCommunitySnapshot(language: string, nowMs = Date.now()): {
  catalog: CommunityThemeCatalog;
  savedAt: number;
} | null {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return null;
    const raw = window.localStorage.getItem(COMMUNITY_SNAPSHOT_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<StoredCommunitySnapshot>;
    if (parsed?.version !== 1 || typeof parsed.savedAt !== 'number' || !parsed.catalog) return null;
    if (nowMs - parsed.savedAt > SNAPSHOT_MAX_AGE_MS || parsed.savedAt > nowMs + 60_000) return null;
    if (normalizeLang(parsed.language ?? '') !== normalizeLang(language)) return null;
    if (!Array.isArray(parsed.catalog.themes) || parsed.catalog.themes.length === 0) return null;
    return {
      savedAt: parsed.savedAt,
      catalog: {
        ...parsed.catalog,
        from_cache: true,
        error: '',
      },
    };
  } catch {
    return null;
  }
}

/** 持久化最新社区广场快照（忽略空列表和错误态，写失败静默降级）。 */
export function writeCommunitySnapshot(language: string, catalog: CommunityThemeCatalog, nowMs = Date.now()): void {
  if (!catalog || catalog.error || !Array.isArray(catalog.themes) || catalog.themes.length === 0) return;
  try {
    if (typeof window === 'undefined' || !window.localStorage) return;
    const payload: StoredCommunitySnapshot = {
      version: 1,
      savedAt: nowMs,
      language: normalizeLang(language),
      catalog: { ...catalog, error: '' },
    };
    window.localStorage.setItem(COMMUNITY_SNAPSHOT_KEY, JSON.stringify(payload));
  } catch {
    // 忽略 WebView 存储配额或隐私模式异常
  }
}
