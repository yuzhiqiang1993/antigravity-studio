import { create } from 'zustand';
import type {
  CommunityThemeCatalog,
  EditableThemePack,
  EditableThemeVariant,
  PresetWallpaperOption,
  ThemeCatalogSnapshot,
  ThemePackManifest,
} from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { createLatestRequestGuard } from '../utils/latestRequestGuard';

export type WorkbenchSceneId = 'app_home' | 'app_chat' | 'compare';
export type WorkbenchInspectorTab = 'colors' | 'wallpaper' | 'syntax' | 'source';

export interface ThemeDraftSnapshot {
  packId: string;
  sourcePackId: string;
  sourceType: string;
  readOnly: boolean;
  remixDerived?: boolean;
  manifest: ThemePackManifest;
  variants: EditableThemeVariant[];
  wallpaperUrls: Record<string, string>;
  localWallpaperFiles: Record<string, string>;
  presetWallpapers: Record<string, string>;
  inlineWallpapers: Record<string, string>;
}

interface ThemeWorkbenchState {
  catalog: ThemeCatalogSnapshot | null;
  catalogLoading: boolean;
  communityCatalog: CommunityThemeCatalog | null;
  communityLoading: boolean;
  isOpen: boolean;
  draft: ThemeDraftSnapshot | null;
  undoStack: ThemeDraftSnapshot[];
  dirty: boolean;
  activeVariantIndex: number;
  scene: WorkbenchSceneId;
  inspectorTab: WorkbenchInspectorTab;
  strongContrast: boolean;
  stageShowWallpaper: boolean;
  fullscreenPreview: boolean;
  watchDir: string | null;
  watchFingerprint: string;
  watchErrors: string[];
  presetWallpapers: PresetWallpaperOption[];

  fetchCatalog: () => Promise<ThemeCatalogSnapshot | null>;
  refreshCatalogIfLoaded: () => Promise<void>;
  fetchCommunityCatalog: (force?: boolean) => Promise<CommunityThemeCatalog | null>;
  refreshCommunityIfLoaded: () => Promise<void>;
  openWithPack: (pack: EditableThemePack, options?: { watchDir?: string; fingerprint?: string }) => void;
  openWithSnapshot: (snapshot: ThemeDraftSnapshot) => void;
  closeWorkbench: () => void;
  updateDraft: (updater: (prev: ThemeDraftSnapshot) => ThemeDraftSnapshot, recordUndo?: boolean) => void;
  replaceWatchedPack: (pack: EditableThemePack, fingerprint: string, errors: string[]) => void;
  setWatchErrors: (errors: string[], fingerprint?: string) => void;
  stopWatchDir: () => void;
  undo: () => void;
  markSaved: (savedPackId: string) => void;
  setActiveVariantIndex: (index: number) => void;
  setScene: (scene: WorkbenchSceneId) => void;
  setInspectorTab: (tab: WorkbenchInspectorTab) => void;
  setStrongContrast: (enabled: boolean) => void;
  setStageShowWallpaper: (show: boolean) => void;
  setFullscreenPreview: (open: boolean) => void;
  setPresetWallpapers: (items: PresetWallpaperOption[]) => void;
}

const MAX_UNDO_STEPS = 30;
const catalogGuard = createLatestRequestGuard();
const communityGuard = createLatestRequestGuard();

const INITIAL_WORKBENCH_FIELDS = {
  isOpen: false,
  draft: null as ThemeDraftSnapshot | null,
  undoStack: [] as ThemeDraftSnapshot[],
  dirty: false,
  activeVariantIndex: 0,
  scene: 'app_home' as WorkbenchSceneId,
  inspectorTab: 'colors' as WorkbenchInspectorTab,
  strongContrast: false,
  stageShowWallpaper: true,
  fullscreenPreview: false,
  watchDir: null as string | null,
  watchFingerprint: '',
  watchErrors: [] as string[],
};

function cloneSnapshot(s: ThemeDraftSnapshot): ThemeDraftSnapshot {
  return {
    ...s,
    manifest: { ...s.manifest },
    variants: s.variants.map((v) => ({
      ...v,
      seeds: { ...v.seeds },
      syntax: { ...v.syntax },
      wallpapers: {
        home: v.wallpapers.home ? { ...v.wallpapers.home } : undefined,
        chat: v.wallpapers.chat ? { ...v.wallpapers.chat } : undefined,
        chatColumn: v.wallpapers.chatColumn ? { ...v.wallpapers.chatColumn } : undefined,
      },
    })),
    wallpaperUrls: { ...s.wallpaperUrls },
    localWallpaperFiles: { ...s.localWallpaperFiles },
    presetWallpapers: { ...s.presetWallpapers },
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
        home: v.wallpapers?.home ? { ...v.wallpapers.home } : undefined,
        chat: v.wallpapers?.chat ? { ...v.wallpapers.chat } : undefined,
        chatColumn: v.wallpapers?.chatColumn ? { ...v.wallpapers.chatColumn } : undefined,
      },
    })),
    wallpaperUrls: { ...(pack.wallpaper_urls ?? {}) },
    localWallpaperFiles: {},
    presetWallpapers: {},
    inlineWallpapers: pack.source === 'community' ? { ...(pack.wallpaper_urls ?? {}) } : {},
  };
}

function promoteReadOnlyDraftToRemix(
  prev: ThemeDraftSnapshot,
  next: ThemeDraftSnapshot,
  existingPackIds: string[],
): ThemeDraftSnapshot {
  if (!prev.readOnly || prev.remixDerived) return next;
  const userEditedPackId = next.packId !== prev.packId;
  const baseSlug = next.manifest.slug || prev.sourcePackId || prev.packId;
  const packId = userEditedPackId ? next.packId : allocateUniquePackId(baseSlug, existingPackIds);
  const userEditedName = next.manifest.display_name !== prev.manifest.display_name;
  const displayName = userEditedName
    ? next.manifest.display_name
    : `${prev.manifest.display_name || baseSlug} · Custom`;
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
    readOnly: false,
    remixDerived: false,
    manifest: {
      ...draft.manifest,
      name: savedPackId,
      uid: draft.manifest.uid || `local/${savedPackId}`,
    },
    localWallpaperFiles: {},
    presetWallpapers: {},
    inlineWallpapers: {},
  };
}

async function runFetchCatalog(
  set: (partial: Partial<ThemeWorkbenchState>) => void,
  get: () => ThemeWorkbenchState,
): Promise<ThemeCatalogSnapshot | null> {
  const token = catalogGuard.next();
  set({ catalogLoading: true });
  try {
    const snapshot = await StudioApi.listThemes();
    if (!catalogGuard.isCurrent(token)) return get().catalog;
    set({ catalog: snapshot, catalogLoading: false });
    if (get().communityCatalog !== null) {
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
  const token = communityGuard.next();
  set({ communityLoading: true });
  try {
    const snapshot = await StudioApi.listCommunityThemes(force);
    if (!communityGuard.isCurrent(token)) return get().communityCatalog;
    set({ communityCatalog: snapshot, communityLoading: false });
    return snapshot;
  } catch (err) {
    if (!communityGuard.isCurrent(token)) return get().communityCatalog;
    console.error('[useThemeWorkbenchStore] listCommunityThemes failed:', err);
    set({ communityLoading: false });
    return null;
  }
}

export const useThemeWorkbenchStore = create<ThemeWorkbenchState>((set, get) => ({
  catalog: null,
  catalogLoading: false,
  communityCatalog: null,
  communityLoading: false,
  ...INITIAL_WORKBENCH_FIELDS,
  presetWallpapers: [],

  fetchCatalog: () => runFetchCatalog(set, get),
  refreshCatalogIfLoaded: async () => {
    if (get().catalog !== null) await runFetchCatalog(set, get);
  },
  fetchCommunityCatalog: (force = false) => runFetchCommunityCatalog(set, get, force),
  refreshCommunityIfLoaded: async () => {
    if (get().communityCatalog !== null) await runFetchCommunityCatalog(set, get, false);
  },

  openWithPack: (pack, options) => {
    const lightIdx = pack.variants.findIndex((v) => v.mode === 'light');
    set({
      ...INITIAL_WORKBENCH_FIELDS,
      isOpen: true,
      activeVariantIndex: lightIdx >= 0 ? lightIdx : 0,
      draft: packToDraftSnapshot(pack),
      watchDir: options?.watchDir ?? null,
      watchFingerprint: options?.fingerprint ?? '',
    });
  },

  openWithSnapshot: (snapshot) =>
    set({ ...INITIAL_WORKBENCH_FIELDS, isOpen: true, draft: cloneSnapshot(snapshot), dirty: true }),

  closeWorkbench: () => set({ ...INITIAL_WORKBENCH_FIELDS }),

  updateDraft: (updater, recordUndo = true) => {
    const st = get();
    const cur = st.draft;
    if (!cur) return;
    const prevCopy = recordUndo ? cloneSnapshot(cur) : null;
    const existingIds = (st.catalog?.packs ?? []).map((p) => p.pack_id);
    const updated = updater(cloneSnapshot(cur));
    const next = promoteReadOnlyDraftToRemix(cur, updated, existingIds);
    set((state) => ({
      draft: next,
      dirty: true,
      undoStack: prevCopy ? [...state.undoStack.slice(-(MAX_UNDO_STEPS - 1)), prevCopy] : state.undoStack,
    }));
  },

  replaceWatchedPack: (pack, fingerprint, errors) =>
    set((state) => {
      const next = packToDraftSnapshot(pack);
      return {
        draft: next,
        activeVariantIndex: Math.min(state.activeVariantIndex, Math.max(0, next.variants.length - 1)),
        watchFingerprint: fingerprint,
        watchErrors: errors,
        dirty: false,
      };
    }),

  setWatchErrors: (errors, fingerprint) =>
    set((state) => ({ watchErrors: errors, watchFingerprint: fingerprint ?? state.watchFingerprint })),

  stopWatchDir: () => set({ watchDir: null, watchFingerprint: '', watchErrors: [] }),

  undo: () => {
    const stack = get().undoStack;
    if (stack.length === 0) return;
    const previous = stack[stack.length - 1];
    set({
      draft: previous,
      undoStack: stack.slice(0, -1),
      activeVariantIndex: Math.min(get().activeVariantIndex, Math.max(0, previous.variants.length - 1)),
    });
  },

  markSaved: (savedPackId) =>
    set((state) => (state.draft ? { dirty: false, draft: applySavedSnapshot(state.draft, savedPackId) } : {})),

  setActiveVariantIndex: (index) => set({ activeVariantIndex: Math.max(0, index) }),
  setScene: (scene) => set({ scene }),
  setInspectorTab: (inspectorTab) => set({ inspectorTab }),
  setStrongContrast: (strongContrast) => set({ strongContrast }),
  setStageShowWallpaper: (stageShowWallpaper) => set({ stageShowWallpaper }),
  setFullscreenPreview: (fullscreenPreview) => set({ fullscreenPreview }),
  setPresetWallpapers: (presetWallpapers) => set({ presetWallpapers }),
}));
