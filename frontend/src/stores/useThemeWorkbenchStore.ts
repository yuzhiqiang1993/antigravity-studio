import { create } from 'zustand';
import { isDarkMode } from '../theme/applyTheme';
import { translateMessage } from '../i18n/lookup';
import { useThemeStore } from './useThemeStore';
import { recomputeCommunityContributors, type ThemeMark, type ThemeMarks } from '../domain/theme/gallery';
import { readCommunitySnapshot, writeCommunitySnapshot } from '../domain/theme/communityCache';
import type {
  CommunityThemeCatalog,
  EditableThemePack,
  EditableThemeVariant,
  ThemeCatalogSnapshot,
  ThemePackManifest,
} from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

export type WorkbenchSceneId = 'app_home' | 'app_chat' | 'compare';
export type WorkbenchInspectorTab = 'colors' | 'wallpaper' | 'syntax' | 'source';

export interface WorkbenchOpeningPreview {
  title: string;
  subtitle?: string;
  coverUrl?: string;
  coverRendering?: string;
  background: string;
  primary: string;
  surface: string;
}

export interface ThemeDraftSnapshot {
  packId: string;
  sourcePackId: string;
  sourceType: string;
  readOnly: boolean;
  remixDerived?: boolean;
  followSystem?: boolean;
  manifest: ThemePackManifest;
  variants: EditableThemeVariant[];
  wallpaperUrls: Record<string, string>;
  localWallpaperFiles: Record<string, string>;
  inlineWallpapers: Record<string, string>;
}

interface ThemeWorkbenchState {
  catalog: ThemeCatalogSnapshot | null;
  catalogLoading: boolean;
  communityCatalog: CommunityThemeCatalog | null;
  communityLoading: boolean;
  communityRefreshing: boolean;
  communityFetchedAt: number;
  communityHydratedFromSnapshot: boolean;
  themeMarks: ThemeMarks;
  toggleThemeMark: (key: string, mark: ThemeMark) => boolean;
  isOpen: boolean;
  openingPreview: WorkbenchOpeningPreview | null;
  draft: ThemeDraftSnapshot | null;
  undoStack: ThemeDraftSnapshot[];
  dirty: boolean;
  activeVariantIndex: number;
  scene: WorkbenchSceneId;
  inspectorTab: WorkbenchInspectorTab;
  strongContrast: boolean;
  stageShowWallpaper: boolean;
  fullscreenPreview: boolean;

  fetchCatalog: (options?: { syncCommunity?: boolean; silent?: boolean }) => Promise<ThemeCatalogSnapshot | null>;
  refreshCatalogIfLoaded: () => Promise<void>;
  hydrateCommunitySnapshot: (language: string) => boolean;
  fetchCommunityCatalog: (force?: boolean) => Promise<CommunityThemeCatalog | null>;
  refreshCommunityIfLoaded: () => Promise<void>;
  beginOpening: (preview: WorkbenchOpeningPreview) => number;
  isOpeningCurrent: (token: number) => boolean;
  openWithPack: (pack: EditableThemePack, preferredMode?: string) => void;
  openWithSnapshot: (snapshot: ThemeDraftSnapshot) => void;
  closeWorkbench: () => void;
  updateDraft: (updater: (prev: ThemeDraftSnapshot) => ThemeDraftSnapshot, recordUndo?: boolean) => void;
  undo: () => void;
  markSaved: (savedPackId: string) => void;
  setActiveVariantIndex: (index: number) => void;
  setScene: (scene: WorkbenchSceneId) => void;
  setInspectorTab: (tab: WorkbenchInspectorTab) => void;
  setStrongContrast: (enabled: boolean) => void;
  setStageShowWallpaper: (show: boolean) => void;
  setFullscreenPreview: (open: boolean) => void;
}

const THEME_MARKS_KEY = 'studio:theme_marks:v1';

function readThemeMarks(): ThemeMarks {
  try {
    const marks = JSON.parse(window.localStorage.getItem(THEME_MARKS_KEY) ?? '{}');
    return marks && typeof marks === 'object' && !Array.isArray(marks) ? marks : {};
  } catch {
    return {};
  }
}

function saveThemeMark(key: string, flags: ThemeMarks[string]): boolean {
  const themeMarks = { ...useThemeWorkbenchStore.getState().themeMarks };
  if (flags.liked || flags.saved || flags.sync?.liked || flags.sync?.saved) themeMarks[key] = flags;
  else delete themeMarks[key];
  try {
    window.localStorage.setItem(THEME_MARKS_KEY, JSON.stringify(themeMarks));
  } catch {
    return false;
  }
  useThemeWorkbenchStore.setState({ themeMarks });
  return true;
}

const syncingMarks = new Set<string>();

/** 每款主题的每个动作串行提交。连点时只追到最新意图，失败留待下次刷新。 */
async function syncThemeMark(uid: string, mark: ThemeMark) {
  const key = `${uid}:${mark}`;
  if (syncingMarks.has(key)) return;
  syncingMarks.add(key);
  const { getState, setState } = useThemeWorkbenchStore;
  try {
    while (getState().themeMarks[uid]?.sync?.[mark] === 'pending') {
      const active = Boolean(getState().themeMarks[uid][mark]);
      try {
        const counts = await StudioApi.setCommunityThemeReaction(uid, mark === 'liked' ? 'like' : 'favorite', active);
        const catalog = getState().communityCatalog;
        if (catalog) {
          const updated = catalog.themes.map((item) => item.uid === uid && (item.reactions?.revision ?? -1) <= counts.revision
            ? { ...item, reactions: counts } : item);
          const nextCatalog = { ...catalog, ...recomputeCommunityContributors(updated, catalog.contributors) };
          setState({ communityCatalog: nextCatalog });
          writeCommunitySnapshot(useThemeStore.getState().language, nextCatalog);
        }
      } catch {
        if (Boolean(getState().themeMarks[uid]?.[mark]) !== active) continue;
        break;
      }
      const flags = getState().themeMarks[uid];
      if (Boolean(flags?.[mark]) !== active) continue;
      const sync = { ...flags.sync };
      if (active) sync[mark] = 'synced';
      else delete sync[mark];
      if (!saveThemeMark(uid, { ...flags, sync })) break;
    }
  } finally {
    syncingMarks.delete(key);
  }
}

function toggleThemeMark(key: string, mark: ThemeMark): boolean {
  const { themeMarks, communityCatalog } = useThemeWorkbenchStore.getState();
  const flags = { ...themeMarks[key] };
  const community = communityCatalog?.themes.find((item) => item.uid === key);
  if (flags[mark]) delete flags[mark];
  else flags[mark] = true;
  // 旧版的纯本机标记不自动上传。已经同步过的标记即使离线撤销也要保留待办。
  if (flags.sync?.[mark] || (flags[mark] && community?.reactions)) {
    flags.sync = { ...flags.sync, [mark]: 'pending' };
  }
  if (!saveThemeMark(key, flags)) return false;
  if (community?.reactions && flags.sync?.[mark] === 'pending') void syncThemeMark(key, mark);
  return true;
}

const MAX_UNDO_STEPS = 30;
const catalogGuard = createLatestRequestGuard();
const communityGuard = createLatestRequestGuard();
const openingGuard = createLatestRequestGuard();
let inFlightCommunity: { token: number; force: boolean; promise: Promise<CommunityThemeCatalog | null> } | null = null;

const INITIAL_WORKBENCH_FIELDS = {
  isOpen: false,
  openingPreview: null as WorkbenchOpeningPreview | null,
  draft: null as ThemeDraftSnapshot | null,
  undoStack: [] as ThemeDraftSnapshot[],
  dirty: false,
  activeVariantIndex: 0,
  scene: 'app_home' as WorkbenchSceneId,
  inspectorTab: 'colors' as WorkbenchInspectorTab,
  strongContrast: false,
  stageShowWallpaper: true,
  fullscreenPreview: false,
};

function cloneManifest(m: ThemePackManifest): ThemePackManifest {
  if (!m.i18n) return { ...m };
  const i18n: NonNullable<ThemePackManifest['i18n']> = {};
  for (const [k, v] of Object.entries(m.i18n)) {
    i18n[k] = {
      ...v,
      labels: v.labels ? { ...v.labels } : undefined,
    };
  }
  return { ...m, i18n };
}

function cloneSnapshot(s: ThemeDraftSnapshot): ThemeDraftSnapshot {
  return {
    ...s,
    manifest: cloneManifest(s.manifest),
    variants: s.variants.map((v) => ({
      ...v,
      seeds: { ...v.seeds },
      syntax: { ...v.syntax },
      wallpapers: {
        ...v.wallpapers,
        home: v.wallpapers.home ? { ...v.wallpapers.home } : undefined,
        chat: v.wallpapers.chat ? { ...v.wallpapers.chat } : undefined,
        chatColumn: v.wallpapers.chatColumn ? { ...v.wallpapers.chatColumn } : undefined,
      },
    })),
    wallpaperUrls: { ...s.wallpaperUrls },
    localWallpaperFiles: { ...s.localWallpaperFiles },
    inlineWallpapers: { ...s.inlineWallpapers },
  };
}

function generateShortToken(len = 6): string {
  const alphabet = 'abcdefghijklmnopqrstuvwxyz0123456789';
  const bytes = new Uint8Array(len);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < len; i++) bytes[i] = Math.floor(Math.random() * 256);
  }
  let out = '';
  for (let i = 0; i < len; i++) out += alphabet[bytes[i] % alphabet.length];
  return out;
}

function stripGeneratedIdSuffix(rawId: string): string {
  return rawId
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/-(?:[0-9a-f]{8}|custom(?:-[a-z0-9]{4,8})?)$/i, '')
    .replace(/-+/g, '-')
    .replace(/^-+|-+$/g, '');
}

/** 联合基础 slug 与随机短码分配一个绝不与现有主题碰撞的安全 kebab-case packId（<= 63 字符）。 */
export function allocateUniquePackId(baseSlug: string, existingIds: Iterable<string> = []): string {
  const taken = new Set<string>();
  for (const id of existingIds) {
    const clean = id.trim().toLowerCase();
    if (clean) taken.add(clean);
  }
  const cleanBase =
    (stripGeneratedIdSuffix(baseSlug) || 'custom-theme').slice(0, 50).replace(/-+$/g, '') || 'custom-theme';
  for (let i = 0; i < 32; i++) {
    const candidate = `${cleanBase}-${generateShortToken(6)}`;
    if (!taken.has(candidate)) return candidate;
  }
  return `${cleanBase}-${Date.now().toString(36).slice(-6)}`;
}

/** 打开只读包时保持原样（不预拼 -custom，避免未修改就安装制造重复副本）；真正开始编辑时再动态派生唯一 ID。 */
function packToDraftSnapshot(pack: EditableThemePack): ThemeDraftSnapshot {
  const baseId = pack.pack_id || 'custom-theme';
  const displayName = pack.manifest.display_name || baseId;
  return {
    packId: baseId,
    sourcePackId: pack.pack_id,
    sourceType: pack.source,
    readOnly: pack.read_only,
    remixDerived: false,
    manifest: {
      ...pack.manifest,
      name: baseId,
      display_name: displayName,
    },
    variants: pack.variants.map((v) => ({
      ...v,
      seeds: { ...(v.seeds ?? {}) },
      syntax: { ...(v.syntax ?? {}) },
      wallpapers: {
        ...v.wallpapers,
        home: v.wallpapers?.home ? { ...v.wallpapers.home } : undefined,
        chat: v.wallpapers?.chat ? { ...v.wallpapers.chat } : undefined,
        chatColumn: v.wallpapers?.chatColumn ? { ...v.wallpapers.chatColumn } : undefined,
      },
    })),
    wallpaperUrls: { ...(pack.wallpaper_urls ?? {}) },
    localWallpaperFiles: {},
    inlineWallpapers: pack.source === 'community' ? { ...pack.wallpaper_urls, ...pack.pet_sprite_urls } : {},
  };
}

export function uniqueThemeName(base: string, packs: ThemeCatalogSnapshot['packs']): string {
  const taken = new Set(packs.flatMap((p) => [p.display_name, ...(p.themes ?? []).map((v) => v.label)]));
  let name = base;
  for (let i = 2; taken.has(name); i++) name = `${base} ${i}`;
  return name;
}

function promoteReadOnlyDraftToRemix(
  prev: ThemeDraftSnapshot,
  next: ThemeDraftSnapshot,
  packs: ThemeCatalogSnapshot['packs'],
): ThemeDraftSnapshot {
  if (!prev.readOnly || prev.remixDerived) return next;
  const userEditedPackId = next.packId !== prev.packId;
  const baseSlug = next.manifest.slug || prev.sourcePackId || prev.packId;
  const packId = userEditedPackId ? next.packId : allocateUniquePackId(baseSlug, packs.map((p) => p.pack_id));
  const userEditedName = next.manifest.display_name !== prev.manifest.display_name;
  const displayName = userEditedName
    ? next.manifest.display_name
    : uniqueThemeName(translateMessage(useThemeStore.getState().language, 'themeWorkbenchCopyName', {
        name: prev.manifest.display_name || baseSlug,
      }), packs);
  const uid = `local/${packId}`;
  return {
    ...next,
    packId,
    remixDerived: true,
    manifest: {
      ...next.manifest,
      name: packId,
      uid,
      slug: packId,
      display_name: displayName,
      i18n: undefined,
    },
    variants: next.variants.map((v, idx) => {
      const mode = v.mode === 'light' ? 'light' : 'dark';
      const sameModeBefore = next.variants.slice(0, idx).filter((x) => x.mode === mode).length;
      const vid = sameModeBefore > 0 ? `${packId}-${mode}-${sameModeBefore + 1}` : `${packId}-${mode}`;
      return {
        ...v,
        id: vid,
        label: userEditedName ? v.label : displayName,
      };
    }),
  };
}

function applySavedSnapshot(draft: ThemeDraftSnapshot, savedPackId: string): ThemeDraftSnapshot {
  return {
    ...draft,
    packId: savedPackId,
    sourcePackId: savedPackId,
    sourceType: 'antigravity_plugin',
    readOnly: draft.readOnly && !draft.remixDerived,
    remixDerived: false,
    manifest: {
      ...draft.manifest,
      name: savedPackId,
      uid: draft.manifest.uid || `local/${savedPackId}`,
    },
    localWallpaperFiles: {},
    inlineWallpapers: {},
  };
}

async function runFetchCatalog(
  set: (partial: Partial<ThemeWorkbenchState>) => void,
  get: () => ThemeWorkbenchState,
  syncCommunity = true,
  silent = false,
): Promise<ThemeCatalogSnapshot | null> {
  const token = catalogGuard.next();
  if (!silent || get().catalog === null) set({ catalogLoading: true });
  try {
    const snapshot = await StudioApi.listThemes();
    if (!catalogGuard.isCurrent(token)) return get().catalog;
    set({ catalog: snapshot, catalogLoading: false });
    // 若用户正在手动强制刷新主题广场，跳过被动缓存同步，避免冲掉在途的强制网络请求
    if (syncCommunity && get().communityCatalog !== null && !inFlightCommunity?.force) {
      void runFetchCommunityCatalog(set, get, false);
    }
    return snapshot;
  } catch (err) {
    if (!catalogGuard.isCurrent(token)) return get().catalog;
    console.error('[useThemeWorkbenchStore] listThemes failed:', err);
    set({ catalogLoading: false });
    return null;
  }
}

async function runFetchCommunityCatalog(
  set: (partial: Partial<ThemeWorkbenchState>) => void,
  get: () => ThemeWorkbenchState,
  force: boolean,
): Promise<CommunityThemeCatalog | null> {
  if (inFlightCommunity && (!force || inFlightCommunity.force)) {
    return inFlightCommunity.promise;
  }
  const token = communityGuard.next();
  const hasExisting = (get().communityCatalog?.themes.length ?? 0) > 0;
  set({
    communityLoading: !hasExisting,
    communityRefreshing: true,
  });
  const reqPromise = (async () => {
    try {
      const snapshot = await StudioApi.listCommunityThemes(force);
      if (!communityGuard.isCurrent(token)) return get().communityCatalog;
      const current = new Map(get().communityCatalog?.themes.map((item) => [item.uid, item.reactions]));
      const themes = snapshot.themes.map((item) => {
        const newer = current.get(item.uid);
        return newer && newer.revision > (item.reactions?.revision ?? -1) ? { ...item, reactions: newer } : item;
      });
      const communityCatalog = { ...snapshot, themes };
      set({
        communityCatalog,
        communityLoading: false,
        communityRefreshing: false,
        communityFetchedAt: snapshot.error ? get().communityFetchedAt : Date.now(),
        communityHydratedFromSnapshot: false,
      });
      if (!snapshot.error && themes.length > 0) {
        writeCommunitySnapshot(useThemeStore.getState().language, communityCatalog);
      }
      const marks = get().themeMarks;
      for (const item of themes) {
        if (!item.uid || !item.reactions) continue;
        const sync = marks[item.uid]?.sync;
        if (sync?.liked === 'pending') void syncThemeMark(item.uid, 'liked');
        if (sync?.saved === 'pending') void syncThemeMark(item.uid, 'saved');
      }
      return communityCatalog;
    } catch (err) {
      if (!communityGuard.isCurrent(token)) return get().communityCatalog;
      console.error('[useThemeWorkbenchStore] listCommunityThemes failed:', err);
      set({ communityLoading: false, communityRefreshing: false });
      return null;
    } finally {
      if (inFlightCommunity?.token === token) {
        inFlightCommunity = null;
      }
    }
  })();
  inFlightCommunity = { token, force, promise: reqPromise };
  return reqPromise;
}

function buildOpenPackState(pack: EditableThemePack, preferredMode: string | undefined, hostThemeMode: string | undefined) {
  const followSystem = preferredMode === 'both';
  const mode = followSystem ? (isDarkMode('system') ? 'dark' : 'light') : preferredMode || hostThemeMode;
  const index = pack.variants.findIndex((v) => v.mode === (mode === 'dark' ? 'dark' : 'light'));
  return {
    ...INITIAL_WORKBENCH_FIELDS,
    isOpen: true,
    activeVariantIndex: Math.max(0, index),
    draft: { ...packToDraftSnapshot(pack), followSystem },
  };
}

export const useThemeWorkbenchStore = create<ThemeWorkbenchState>((set, get) => ({
  catalog: null,
  catalogLoading: false,
  communityCatalog: null,
  communityLoading: false,
  communityRefreshing: false,
  communityFetchedAt: 0,
  communityHydratedFromSnapshot: false,
  ...INITIAL_WORKBENCH_FIELDS,
  themeMarks: readThemeMarks(),
  toggleThemeMark,

  fetchCatalog: (options) => runFetchCatalog(set, get, options?.syncCommunity ?? true, options?.silent ?? false),
  refreshCatalogIfLoaded: async () => {
    if (get().catalog !== null) await runFetchCatalog(set, get, true, true);
  },
  hydrateCommunitySnapshot: (language) => {
    if (get().communityCatalog !== null) return false;
    const cached = readCommunitySnapshot(language);
    if (!cached) return false;
    set({ communityCatalog: cached.catalog, communityHydratedFromSnapshot: true });
    return true;
  },
  fetchCommunityCatalog: (force = false) => runFetchCommunityCatalog(set, get, force),
  refreshCommunityIfLoaded: async () => {
    if (get().communityCatalog !== null) await runFetchCommunityCatalog(set, get, false);
  },

  beginOpening: (preview) => {
    const token = openingGuard.next();
    set({ ...INITIAL_WORKBENCH_FIELDS, isOpen: true, openingPreview: preview });
    return token;
  },
  isOpeningCurrent: (token) => openingGuard.isCurrent(token) && get().isOpen,

  openWithPack: (pack, preferredMode) => {
    openingGuard.next();
    set(buildOpenPackState(pack, preferredMode, get().catalog?.host_theme_mode));
  },
  openWithSnapshot: (snapshot) => {
    openingGuard.next();
    set({ ...INITIAL_WORKBENCH_FIELDS, isOpen: true, draft: cloneSnapshot(snapshot), dirty: true });
  },
  closeWorkbench: () => {
    openingGuard.next();
    set({ ...INITIAL_WORKBENCH_FIELDS });
  },

  updateDraft: (updater, recordUndo = true) => {
    const st = get();
    const cur = st.draft;
    if (!cur) return;
    const prevCopy = recordUndo ? cloneSnapshot(cur) : null;
    const updated = updater(cloneSnapshot(cur));
    const next = promoteReadOnlyDraftToRemix(cur, updated, st.catalog?.packs ?? []);
    set((state) => ({
      draft: next,
      dirty: true,
      undoStack: prevCopy ? [...state.undoStack.slice(-(MAX_UNDO_STEPS - 1)), prevCopy] : state.undoStack,
    }));
  },

  undo: () => {
    const stack = get().undoStack;
    if (stack.length === 0) return;
    const previous = stack[stack.length - 1];
    set({
      draft: previous,
      dirty: stack.length > 1 || (!previous.readOnly && previous.sourcePackId === undefined) || Boolean(previous.remixDerived),
      undoStack: stack.slice(0, -1),
      activeVariantIndex: Math.min(get().activeVariantIndex, Math.max(0, previous.variants.length - 1)),
    });
  },

  markSaved: (savedPackId) =>
    set((state) => (state.draft ? {
      dirty: false,
      draft: applySavedSnapshot(state.draft, savedPackId),
      undoStack: [],
    } : {})),

  setActiveVariantIndex: (index) => set({ activeVariantIndex: Math.max(0, index) }),
  setScene: (scene) => set({ scene }),
  setInspectorTab: (inspectorTab) => set({ inspectorTab }),
  setStrongContrast: (strongContrast) => set({ strongContrast }),
  setStageShowWallpaper: (stageShowWallpaper) => set({ stageShowWallpaper }),
  setFullscreenPreview: (fullscreenPreview) => set({ fullscreenPreview }),
}));
