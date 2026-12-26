import { useCallback, useRef, useState, type Dispatch, type SetStateAction } from 'react';
import { isMyGo } from 'mygo-runtime';
import type {
  EditableThemeVariant,
  ThemePackSummary,
  ThemeSeeds,
  ThemeSyntax,
} from '../../../../types/ipc';
import type { RenderedWallpaperOutput } from '../lib/imageProcessor';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';
import { formatErrorMessage } from '../../../../utils/errorMessage.ts';
import { notify } from '../../../../stores/useNotificationStore';
import {
  uniqueThemeName,
  useThemeWorkbenchStore,
  type ThemeDraftSnapshot,
  type WorkbenchOpeningPreview,
} from '../../../../stores/useThemeWorkbenchStore';
import { resolveLocalizedThemeText } from '../../../../domain/theme/locale';
import { THEMES_SUBMIT_URL } from '../../../../domain/update/projectLinks';
import {
  buildPairedVariant,
  createBlankDraftSnapshot,
  workbenchSaveAction,
  type WallpaperSlotKey,
} from '../lib/draftUtils';
import { useCommunityThemeActions } from './useCommunityThemeActions';
import { useThemeBatchActions } from './useThemeBatchActions';

function sanitizeAssetFileName(raw: string, fallback: string): string {
  const cleaned = raw
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return cleaned || fallback;
}

function useHostPluginGalleryActions(setBusyKey: (k: string | null) => void) {
  const { t, s, language } = useTranslation();

  const installPackToHost = useCallback(
    async (pack: ThemePackSummary) => {
      if (!isMyGo()) return;
      setBusyKey(`install:${pack.source}:${pack.pack_id}`);
      try {
        await StudioApi.exportThemeToAntigravity(pack.source, pack.pack_id);
        await useThemeWorkbenchStore.getState().fetchCatalog();
        notify.success(t(pack.has_update ? 'hostThemeUpdateSuccess' : 'hostThemeInstallSuccess'));
      } catch (err) {
        notify.error(t(pack.has_update ? 'hostThemeUpdateFailed' : 'hostThemeInstallFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey(null);
      }
    },
    [setBusyKey, t],
  );

  const importHostTheme = useCallback(
    async (picker: () => Promise<string>, key: string) => {
      if (!isMyGo()) return;
      setBusyKey(key);
      try {
        const picked = await picker();
        if (!picked) return;
        const res = await StudioApi.installHostThemeFromPath(picked);
        await useThemeWorkbenchStore.getState().fetchCatalog();
        notify.success(t('hostThemeImportSuccess', { pack: res.pack_id, count: String(res.theme_count) }));
      } catch (err) {
        notify.error(t('hostThemeImportFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey(null);
      }
    },
    [setBusyKey, t],
  );

  const exportPackArchive = useCallback(
    async (pack: ThemePackSummary) => {
      if (!isMyGo()) return;
      setBusyKey(`export:${pack.pack_id}`);
      try {
        const res = await StudioApi.exportThemeArchive(pack.source, pack.pack_id, s.hostThemeExportArchive);
        if (res?.output_path) notify.success(t('hostThemeExportSuccess', { path: res.output_path }));
      } catch (err) {
        notify.error(t('hostThemeExportFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.hostThemeExportArchive, setBusyKey, t],
  );

  const uninstallHostTheme = useCallback(
    (pack: ThemePackSummary) => {
      const label = resolveLocalizedThemeText(pack, language, pack.pack_id).displayName;
      notify.confirm({
        title: s.hostThemeUninstallTitle,
        message: t('hostThemeUninstallMsg', { name: label }),
        confirmLabel: s.hostThemeUninstall,
        isDestructive: true,
        onConfirm: async () => {
          setBusyKey(`uninstall:${pack.pack_id}`);
          try {
            if (pack.source === 'antigravity_plugin') {
              await StudioApi.uninstallHostThemePlugin(pack.pack_id);
            } else {
              await StudioApi.uninstallThemePack(pack.pack_id);
            }
            await useThemeWorkbenchStore.getState().fetchCatalog();
            notify.success(t('hostThemeUninstallSuccess', { name: label }));
          } catch (err) {
            notify.error(t('hostThemeUninstallFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
          } finally {
            setBusyKey(null);
          }
        },
      });
    },
    [language, s, setBusyKey, t],
  );

  const revealDirectory = useCallback(
    (dir: string) => {
      if (!dir || !isMyGo()) return;
      void StudioApi.revealInFileManager(dir).catch((err) =>
        notify.error(t('settingsDataOpenDirFailed', { error: formatErrorMessage(err, t('commonUnknownError')) })),
      );
    },
    [t],
  );

  return { installPackToHost, importHostTheme, exportPackArchive, uninstallHostTheme, revealDirectory };
}

function buildPackOpeningPreview(pack: ThemePackSummary, language: string): WorkbenchOpeningPreview {
  const { displayName } = resolveLocalizedThemeText(pack, language, pack.pack_id);
  const themes = pack.themes ?? [];
  const coverVariant =
    themes.find(
      (v) => pack.cover_background && v.preview?.background?.toLowerCase() === pack.cover_background.toLowerCase(),
    ) ??
    themes.find((v) => v.mode === 'light') ??
    themes[0];
  const preview = coverVariant?.preview;
  return {
    title: displayName,
    subtitle: pack.uid || pack.pack_id,
    coverUrl: pack.cover_data_url || undefined,
    coverRendering: pack.cover_rendering,
    background: pack.cover_background || preview?.background || '#0d111a',
    primary: preview?.primary || '#38bdf8',
    surface: preview?.surface || '#151b29',
  };
}

function useWorkbenchOpenActions(setBusyKey: Dispatch<SetStateAction<string | null>>) {
  const { t, s, language } = useTranslation();

  const openPackInWorkbench = useCallback(
    async (pack: ThemePackSummary) => {
      if (!isMyGo()) {
        useThemeWorkbenchStore.getState().openWithSnapshot(createBlankDraftSnapshot(pack.has_dark ? 'dark' : 'light', language));
        return;
      }
      const key = `open:${pack.source}:${pack.pack_id}`;
      setBusyKey(key);
      const token = useThemeWorkbenchStore.getState().beginOpening(buildPackOpeningPreview(pack, language));
      try {
        const editable = await StudioApi.getEditableThemePack(pack.source, pack.pack_id);
        const store = useThemeWorkbenchStore.getState();
        if (!store.isOpeningCurrent(token)) return;
        store.openWithPack(editable, pack.active_host_mode);
      } catch (err) {
        const store = useThemeWorkbenchStore.getState();
        if (store.isOpeningCurrent(token)) {
          store.closeWorkbench();
          notify.error(t('themeWorkbenchOpenFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
        }
      } finally {
        setBusyKey((prev) => (prev === key ? null : prev));
      }
    },
    [language, setBusyKey, t],
  );

  const openBlankTheme = useCallback((mode: 'dark' | 'light' = 'dark') => {
    const st = useThemeWorkbenchStore.getState();
    const packs = st.catalog?.packs ?? [];
    const name = uniqueThemeName(s.themeWorkbenchDefaultName, packs);
    st.openWithSnapshot(createBlankDraftSnapshot(mode, language, packs.map((p) => p.pack_id), name));
  }, [language, s.themeWorkbenchDefaultName]);

  const closeWorkbench = useCallback(() => {
    const st = useThemeWorkbenchStore.getState();
    const clearOpeningBusy = () =>
      setBusyKey((prev) => (prev?.startsWith('community-open:') || prev?.startsWith('open:') ? null : prev));
    if (!st.dirty) {
      clearOpeningBusy();
      st.closeWorkbench();
      return;
    }
    notify.confirm({
      title: s.themeWorkbenchDiscardTitle,
      message: s.themeWorkbenchDiscardMsg,
      confirmLabel: s.themeWorkbenchDiscardConfirm,
      isDestructive: true,
      onConfirm: () => {
        clearOpeningBusy();
        useThemeWorkbenchStore.getState().closeWorkbench();
      },
    });
  }, [s, setBusyKey]);

  return { openPackInWorkbench, openBlankTheme, closeWorkbench };
}

function useWorkbenchWallpaperActions(setBusyKey: (k: string | null) => void) {
  const { t, s } = useTranslation();

  const pickWallpaperForSlot = useCallback(
    async (slot: WallpaperSlotKey) => {
      if (!isMyGo()) return;
      setBusyKey(`pick-wp:${slot}`);
      try {
        const picked = await StudioApi.pickThemeWallpaperFile(s.themeWorkbenchPickWallpaper);
        if (!picked?.file_path || !picked.data_url) return;
        const safeName = sanitizeAssetFileName(picked.file_name, `wallpaper-${slot}.svg`);
        const relSrc = `assets/${safeName}`;
        const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
        useThemeWorkbenchStore.getState().updateDraft((prev: ThemeDraftSnapshot) => {
          const nextVariants = prev.variants.map((v, i) => {
            if (i !== idx) return v;
            const prevSpec = v.wallpapers[slot];
            return {
              ...v,
              wallpapers: {
                ...v.wallpapers,
                [slot]: { src: relSrc, rendering: prevSpec?.rendering || 'auto', opacity: prevSpec?.opacity || 0.85 },
              },
            };
          });
          const nextInlineMap = { ...prev.inlineWallpapers };
          delete nextInlineMap[relSrc];
          return {
            ...prev,
            variants: nextVariants,
            wallpaperUrls: { ...prev.wallpaperUrls, [relSrc]: picked.data_url },
            localWallpaperFiles: { ...prev.localWallpaperFiles, [relSrc]: picked.file_path },
            inlineWallpapers: nextInlineMap,
          };
        });
      } catch (err) {
        notify.error(t('themeWorkbenchWallpaperFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.themeWorkbenchPickWallpaper, setBusyKey, t],
  );

  return { pickWallpaperForSlot };
}

function useWorkbenchImageActions() {
  const applyProcessedWallpaperToSlot = useCallback(
    (slot: WallpaperSlotKey, output: RenderedWallpaperOutput, originalName: string) => {
      const stem = sanitizeAssetFileName(originalName.replace(/\.[^.]+$/, ''), 'custom');
      const relSrc = `assets/${stem}-${slot}.${output.ext}`;
      const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
      useThemeWorkbenchStore.getState().updateDraft((prev) => {
        const nextVariants = prev.variants.map((v, i) => {
          if (i !== idx) return v;
          const prevSpec = v.wallpapers[slot];
          return {
            ...v,
            wallpapers: {
              ...v.wallpapers,
              [slot]: { src: relSrc, rendering: 'auto', opacity: prevSpec?.opacity || (slot === 'chat' ? 0.65 : 0.96) },
            },
          };
        });
        const nextLocalMap = { ...prev.localWallpaperFiles };
        delete nextLocalMap[relSrc];
        return {
          ...prev,
          variants: nextVariants,
          wallpaperUrls: { ...prev.wallpaperUrls, [relSrc]: output.dataUrl },
          localWallpaperFiles: nextLocalMap,
          inlineWallpapers: { ...prev.inlineWallpapers, [relSrc]: output.dataUrl },
        };
      });
    },
    [],
  );

  const applyProcessedHomeAndChat = useCallback(
    (homeOut: RenderedWallpaperOutput, chatOut: RenderedWallpaperOutput, originalName: string) => {
      const stem = sanitizeAssetFileName(originalName.replace(/\.[^.]+$/, ''), 'custom');
      const homeSrc = `assets/${stem}-home.${homeOut.ext}`;
      const chatSrc = `assets/${stem}-chat.${chatOut.ext}`;
      const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
      useThemeWorkbenchStore.getState().updateDraft((prev) => {
        const nextVariants = prev.variants.map((v, i) =>
          i !== idx
            ? v
            : {
                ...v,
                wallpapers: {
                  ...v.wallpapers,
                  home: { src: homeSrc, rendering: 'auto', opacity: 0.96 },
                  chat: { src: chatSrc, rendering: 'auto', opacity: 0.68 },
                },
              },
        );
        const nextLocal = { ...prev.localWallpaperFiles };
        delete nextLocal[homeSrc];
        delete nextLocal[chatSrc];
        return {
          ...prev,
          variants: nextVariants,
          wallpaperUrls: { ...prev.wallpaperUrls, [homeSrc]: homeOut.dataUrl, [chatSrc]: chatOut.dataUrl },
          localWallpaperFiles: nextLocal,
          inlineWallpapers: { ...prev.inlineWallpapers, [homeSrc]: homeOut.dataUrl, [chatSrc]: chatOut.dataUrl },
        };
      });
    },
    [],
  );

  const applyExtractedPalette = useCallback((targetMode: 'light' | 'dark', seeds: ThemeSeeds, syntax: ThemeSyntax) => {
    const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
    useThemeWorkbenchStore.getState().updateDraft((prev) => ({
      ...prev,
      variants: prev.variants.map((v, i) =>
        i !== idx ? v : { ...v, mode: targetMode, seeds: { ...v.seeds, ...seeds }, syntax: { ...v.syntax, ...syntax } },
      ),
    }));
  }, []);

  return { applyProcessedWallpaperToSlot, applyProcessedHomeAndChat, applyExtractedPalette };
}

async function persistWorkbenchDraft(draft: ThemeDraftSnapshot, action: ReturnType<typeof workbenchSaveAction>) {
  if (action === 'apply') return draft.sourcePackId;
  if (action !== 'save') {
    const result = draft.sourceType === 'community'
      ? await StudioApi.installCommunityTheme(draft.sourcePackId)
      : await StudioApi.exportThemeToAntigravity(draft.sourceType, draft.sourcePackId);
    return result.pack_id;
  }
  const result = await StudioApi.saveThemePackDraft({
    pack_id: draft.packId,
    target: 'antigravity_plugin',
    source_pack_id: draft.sourcePackId,
    source_type: draft.sourceType,
    manifest: draft.manifest,
    variants: draft.variants,
    local_wallpaper_files: draft.localWallpaperFiles,
    inline_wallpapers: draft.inlineWallpapers,
    apply: false, // 宿主激活需使用落盘后的实际包 ID 和预览模式。
  });
  return result.pack_id;
}

function useWorkbenchSaveActions(setBusyKey: (k: string | null) => void) {
  const { t, s } = useTranslation();

  const updateActiveVariant = useCallback(
    (mutator: (variant: EditableThemeVariant) => EditableThemeVariant, recordUndo = true) => {
      const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
      useThemeWorkbenchStore.getState().updateDraft(
        (prev) => ({ ...prev, variants: prev.variants.map((v, i) => (i === idx ? mutator(v) : v)) }),
        recordUndo,
      );
    },
    [],
  );

  const addPairedVariant = useCallback(() => {
    const st = useThemeWorkbenchStore.getState();
    if (!st.draft) return;
    const current = st.draft.variants[st.activeVariantIndex] ?? st.draft.variants[0];
    if (!current) return;
    const paired = buildPairedVariant(current);
    const nextIdx = st.draft.variants.length;
    st.updateDraft((prev) => ({ ...prev, variants: [...prev.variants, paired] }));
    st.setActiveVariantIndex(nextIdx);
  }, []);

  const saving = useRef(false);
  const saveToHostPlugins = useCallback(async (apply: boolean) => {
    const st = useThemeWorkbenchStore.getState();
    const { draft, dirty, activeVariantIndex } = st;
    const variant = draft?.variants[activeVariantIndex];
    if (!draft || !variant || saving.current) return;
    if (!isMyGo()) return notify.info(s.themeWorkbenchPreviewOnly);
    const action = workbenchSaveAction(draft, dirty, st.communityCatalog?.themes, st.catalog?.packs);
    saving.current = true;
    setBusyKey(apply ? 'save-apply' : 'save-host');
    let saved = false;
    try {
      const packID = await persistWorkbenchDraft(draft, action);
      saved = action !== 'apply';
      if (saved && useThemeWorkbenchStore.getState().draft === draft) st.markSaved(packID);
      if (apply) {
        const mode = draft.followSystem ? '' : variant.mode === 'light' ? 'light' : 'dark';
        const result = await StudioApi.activateHostTheme('antigravity_plugin', packID, mode);
        const name = result.display_name || draft.manifest.display_name || packID;
        notify.success(mode ? t('hostThemeActivateModeSuccess', {
          name, mode: mode === 'light' ? s.hostThemeModeLight : s.hostThemeModeDark,
        }) : t('hostThemeActivateSuccess', { name }));
      } else if (action === 'install' || action === 'update') {
        notify.success(action === 'update' ? s.hostThemeUpdateSuccess : s.hostThemeInstallSuccess);
      } else {
        const submitUrl = st.communityCatalog?.submit_url || THEMES_SUBMIT_URL;
        notify.success(s.hostThemeSaveSuccess, 6500, {
          label: s.hostThemeSubmitToastAction,
          onClick: () => {
            if (isMyGo()) void StudioApi.openExternalURL(submitUrl).catch(() => {});
            else window.open(submitUrl, '_blank', 'noopener,noreferrer');
          },
        });
      }
    } catch (err) {
      const error = formatErrorMessage(err, t('commonUnknownError'));
      if (saved) notify.warning(t('themeWorkbenchSavedApplyFailed', { error }));
      else if (action === 'apply') notify.error(t('hostThemeActivateFailed', { error }));
      else if (action === 'save') notify.error(t('themeWorkbenchSaveFailed', { error }));
      else notify.error(t(action === 'update' ? 'hostThemeUpdateFailed' : 'hostThemeInstallFailed', { error }));
    } finally {
      saving.current = false;
      setBusyKey(null);
      if (saved || action === 'apply') await st.fetchCatalog();
    }
  }, [s, setBusyKey, t]);

  return { updateActiveVariant, addPairedVariant, saveToHostPlugins };
}

function useHostThemeActivateAction(setBusyKey: (k: string | null) => void) {
  const { s, t } = useTranslation();

  const activateHostTheme = useCallback(
    async (source: string, packID: string, displayName?: string, preferredMode: '' | 'light' | 'dark' = '') => {
      if (!isMyGo() || !packID) return;
      setBusyKey(`activate:${source}:${packID}`);
      try {
        const res = await StudioApi.activateHostTheme(source, packID, preferredMode);
        await useThemeWorkbenchStore.getState().fetchCatalog();
        const name = res.display_name || displayName || packID;
        const appliedMode = preferredMode || (res.applied_theme_mode === 'light' || res.applied_theme_mode === 'dark' ? res.applied_theme_mode : '');
        if (appliedMode === 'light' || appliedMode === 'dark') {
          notify.success(
            t('hostThemeActivateModeSuccess', {
              name,
              mode: appliedMode === 'light' ? s.hostThemeModeLight : s.hostThemeModeDark,
            }),
          );
        } else {
          notify.success(t('hostThemeActivateSuccess', { name }));
        }
      } catch (err) {
        notify.error(t('hostThemeActivateFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.hostThemeModeDark, s.hostThemeModeLight, setBusyKey, t],
  );

  return { activateHostTheme };
}

/** 宿主主题画廊与 1:1 Antigravity App 预览工坊统一控制器 Hook。 */
export function useThemeWorkbench() {
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const gallery = useHostPluginGalleryActions(setBusyKey);
  const activate = useHostThemeActivateAction(setBusyKey);
  const community = useCommunityThemeActions(setBusyKey);
  const batch = useThemeBatchActions(setBusyKey);
  const open = useWorkbenchOpenActions(setBusyKey);
  const wallpaper = useWorkbenchWallpaperActions(setBusyKey);
  const image = useWorkbenchImageActions();
  const save = useWorkbenchSaveActions(setBusyKey);
  const saving = busyKey === 'save-host' || busyKey === 'save-apply';
  return { busyKey, saving, ...gallery, ...activate, ...community, ...batch, ...open, ...wallpaper, ...image, ...save };
}

export type ThemeWorkbenchController = ReturnType<typeof useThemeWorkbench>;
