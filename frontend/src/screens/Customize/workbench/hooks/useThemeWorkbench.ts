import { useCallback, useEffect, useState } from 'react';
import { isMyGo } from 'mygo-runtime';
import type {
  EditableThemeVariant,
  PresetWallpaperOption,
  ThemePackSummary,
  ThemeSeeds,
  ThemeSyntax,
} from '../../../../types/ipc';
import type { RenderedWallpaperOutput } from '../lib/imageProcessor';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';
import { notify } from '../../../../stores/useNotificationStore';
import { useThemeWorkbenchStore, type ThemeDraftSnapshot } from '../../../../stores/useThemeWorkbenchStore';
import {
  buildPairedVariant,
  createBlankDraftSnapshot,
  type WallpaperSlotKey,
} from '../lib/draftUtils';
import { useCommunityThemeActions } from './useCommunityThemeActions';
import { useThemeBatchActions } from './useThemeBatchActions';

function readError(err: unknown): string {
  return err instanceof Error ? err.message : String(err || 'unknown error');
}

function sanitizeAssetFileName(raw: string, fallback: string): string {
  const cleaned = raw
    .toLowerCase()
    .replace(/[^a-z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return cleaned || fallback;
}

function useWorkbenchRuntimeEffects() {
  const isOpen = useThemeWorkbenchStore((st) => st.isOpen);
  const watchDir = useThemeWorkbenchStore((st) => st.watchDir);
  const watchFingerprint = useThemeWorkbenchStore((st) => st.watchFingerprint);
  const presetWallpapers = useThemeWorkbenchStore((st) => st.presetWallpapers);

  useEffect(() => {
    if (!isOpen || presetWallpapers.length > 0 || !isMyGo()) return;
    let active = true;
    void StudioApi.listPresetWallpapers()
      .then((items) => {
        if (active && Array.isArray(items)) useThemeWorkbenchStore.getState().setPresetWallpapers(items);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [isOpen, presetWallpapers.length]);

  useEffect(() => {
    if (!isOpen || !watchDir || !isMyGo()) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const res = await StudioApi.pollDirectoryThemePreview(
          watchDir,
          useThemeWorkbenchStore.getState().watchFingerprint,
        );
        if (cancelled || !res.changed) return;
        if (res.pack) {
          useThemeWorkbenchStore.getState().replaceWatchedPack(res.pack, res.fingerprint, res.errors ?? []);
        } else {
          useThemeWorkbenchStore.getState().setWatchErrors(res.errors ?? [], res.fingerprint);
        }
      } catch (err) {
        if (!cancelled) useThemeWorkbenchStore.getState().setWatchErrors([readError(err)]);
      }
    };
    const timer = setInterval(() => void poll(), 1000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [isOpen, watchDir, watchFingerprint]);
}

function useHostPluginGalleryActions(setBusyKey: (k: string | null) => void) {
  const { t, s } = useTranslation();

  const installPackToHost = useCallback(
    async (pack: ThemePackSummary) => {
      if (!isMyGo()) return;
      setBusyKey(`install:${pack.source}:${pack.pack_id}`);
      try {
        await StudioApi.exportThemeToAntigravity(pack.source, pack.pack_id);
        await useThemeWorkbenchStore.getState().fetchCatalog();
        notify.success(s.hostThemeInstallSuccess);
      } catch (err) {
        notify.error(t('hostThemeInstallFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.hostThemeInstallSuccess, setBusyKey, t],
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
        notify.error(t('hostThemeImportFailed', { error: readError(err) }));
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
        notify.error(t('hostThemeExportFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.hostThemeExportArchive, setBusyKey, t],
  );

  const uninstallHostTheme = useCallback(
    (pack: ThemePackSummary) => {
      const label = pack.display_name || pack.pack_id;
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
            notify.error(t('hostThemeUninstallFailed', { error: readError(err) }));
          } finally {
            setBusyKey(null);
          }
        },
      });
    },
    [s, setBusyKey, t],
  );

  const revealDirectory = useCallback(
    (dir: string) => {
      if (!dir || !isMyGo()) return;
      void StudioApi.revealInFileManager(dir).catch((err) =>
        notify.error(t('settingsDataOpenDirFailed', { error: readError(err) })),
      );
    },
    [t],
  );

  return { installPackToHost, importHostTheme, exportPackArchive, uninstallHostTheme, revealDirectory };
}

function useWorkbenchOpenActions(setBusyKey: (k: string | null) => void) {
  const { t, s } = useTranslation();

  const openPackInWorkbench = useCallback(
    async (pack: ThemePackSummary) => {
      if (!isMyGo()) {
        useThemeWorkbenchStore.getState().openWithSnapshot(createBlankDraftSnapshot(pack.has_dark ? 'dark' : 'light'));
        return;
      }
      setBusyKey(`open:${pack.source}:${pack.pack_id}`);
      try {
        const editable = await StudioApi.getEditableThemePack(pack.source, pack.pack_id);
        useThemeWorkbenchStore.getState().openWithPack(editable);
      } catch (err) {
        notify.error(t('themeWorkbenchOpenFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [setBusyKey, t],
  );

  const openBlankTheme = useCallback((mode: 'dark' | 'light' = 'dark') => {
    const existingIds = (useThemeWorkbenchStore.getState().catalog?.packs ?? []).map((p) => p.pack_id);
    useThemeWorkbenchStore.getState().openWithSnapshot(createBlankDraftSnapshot(mode, existingIds));
  }, []);

  const openWatchDirectory = useCallback(async () => {
    if (!isMyGo()) {
      notify.info(s.themeWorkbenchWatchDesktopOnly);
      return;
    }
    setBusyKey('watch-dir');
    try {
      const dir = await StudioApi.pickThemeDirectory(s.themeWorkbenchWatchDirBtn);
      if (!dir) return;
      const res = await StudioApi.pollDirectoryThemePreview(dir, '');
      if (res.pack) {
        useThemeWorkbenchStore.getState().openWithPack(res.pack, { watchDir: dir, fingerprint: res.fingerprint });
        if ((res.errors?.length ?? 0) > 0) {
          useThemeWorkbenchStore.getState().setWatchErrors(res.errors ?? [], res.fingerprint);
        }
        notify.success(s.themeWorkbenchWatchStarted);
      } else {
        notify.error((res.errors ?? []).join('; ') || s.themeWorkbenchWatchInvalid);
      }
    } catch (err) {
      notify.error(t('themeWorkbenchOpenFailed', { error: readError(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [s, setBusyKey, t]);

  const closeWorkbench = useCallback(() => {
    const st = useThemeWorkbenchStore.getState();
    if (!st.dirty) {
      st.closeWorkbench();
      return;
    }
    notify.confirm({
      title: s.themeWorkbenchDiscardTitle,
      message: s.themeWorkbenchDiscardMsg,
      confirmLabel: s.themeWorkbenchDiscardConfirm,
      isDestructive: true,
      onConfirm: () => useThemeWorkbenchStore.getState().closeWorkbench(),
    });
  }, [s]);

  return { openPackInWorkbench, openBlankTheme, openWatchDirectory, closeWorkbench };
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
          const nextPresetMap = { ...prev.presetWallpapers };
          delete nextPresetMap[relSrc];
          const nextInlineMap = { ...prev.inlineWallpapers };
          delete nextInlineMap[relSrc];
          return {
            ...prev,
            variants: nextVariants,
            wallpaperUrls: { ...prev.wallpaperUrls, [relSrc]: picked.data_url },
            localWallpaperFiles: { ...prev.localWallpaperFiles, [relSrc]: picked.file_path },
            presetWallpapers: nextPresetMap,
            inlineWallpapers: nextInlineMap,
          };
        });
      } catch (err) {
        notify.error(t('themeWorkbenchWallpaperFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [s.themeWorkbenchPickWallpaper, setBusyKey, t],
  );

  const applyPresetWallpaperToSlot = useCallback((slot: WallpaperSlotKey, option: PresetWallpaperOption) => {
    const fileName = sanitizeAssetFileName(option.rel_path.split('/').pop() || `${option.pack_id}.svg`, 'preset.svg');
    const relSrc = `assets/${option.pack_id}-${fileName}`;
    const idx = useThemeWorkbenchStore.getState().activeVariantIndex;
    useThemeWorkbenchStore.getState().updateDraft((prev) => {
      const nextVariants = prev.variants.map((v, i) => {
        if (i !== idx) return v;
        const prevSpec = v.wallpapers[slot];
        return {
          ...v,
          wallpapers: {
            ...v.wallpapers,
            [slot]: {
              src: relSrc,
              rendering: option.rendering || prevSpec?.rendering || 'auto',
              opacity: prevSpec?.opacity || 0.85,
            },
          },
        };
      });
      const nextLocalMap = { ...prev.localWallpaperFiles };
      delete nextLocalMap[relSrc];
      const nextInlineMap = { ...prev.inlineWallpapers };
      delete nextInlineMap[relSrc];
      return {
        ...prev,
        variants: nextVariants,
        wallpaperUrls: { ...prev.wallpaperUrls, [relSrc]: option.data_url },
        localWallpaperFiles: nextLocalMap,
        presetWallpapers: { ...prev.presetWallpapers, [relSrc]: option.key },
        inlineWallpapers: nextInlineMap,
      };
    });
  }, []);

  return { pickWallpaperForSlot, applyPresetWallpaperToSlot };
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
        const nextPresetMap = { ...prev.presetWallpapers };
        delete nextPresetMap[relSrc];
        return {
          ...prev,
          variants: nextVariants,
          wallpaperUrls: { ...prev.wallpaperUrls, [relSrc]: output.dataUrl },
          localWallpaperFiles: nextLocalMap,
          presetWallpapers: nextPresetMap,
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
        const nextPreset = { ...prev.presetWallpapers };
        delete nextLocal[homeSrc];
        delete nextLocal[chatSrc];
        delete nextPreset[homeSrc];
        delete nextPreset[chatSrc];
        return {
          ...prev,
          variants: nextVariants,
          wallpaperUrls: { ...prev.wallpaperUrls, [homeSrc]: homeOut.dataUrl, [chatSrc]: chatOut.dataUrl },
          localWallpaperFiles: nextLocal,
          presetWallpapers: nextPreset,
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

  const saveToHostPlugins = useCallback(async () => {
    const st = useThemeWorkbenchStore.getState();
    if (!st.draft) return;
    if (!isMyGo()) {
      st.markSaved(st.draft.packId);
      notify.success(s.hostThemeSaveSuccess);
      return;
    }
    setBusyKey('save-host');
    try {
      // 只读预览（内置/社区主题）未做任何改动时，直接安装原版，避免额外生成重复的自定义副本
      if (st.draft.readOnly && !st.dirty && st.draft.sourcePackId) {
        if (st.draft.sourceType === 'preset') {
          await StudioApi.exportThemeToAntigravity('preset', st.draft.sourcePackId);
        } else if (st.draft.sourceType === 'community') {
          await StudioApi.installCommunityTheme(st.draft.sourcePackId);
        } else {
          await StudioApi.exportThemeToAntigravity(st.draft.sourceType, st.draft.sourcePackId);
        }
        await useThemeWorkbenchStore.getState().fetchCatalog();
        notify.success(s.hostThemeInstallSuccess);
        return;
      }
      const res = await StudioApi.saveThemePackDraft({
        pack_id: st.draft.packId,
        target: 'antigravity_plugin',
        source_pack_id: st.draft.sourcePackId,
        source_type: st.draft.sourceType,
        manifest: st.draft.manifest,
        variants: st.draft.variants,
        local_wallpaper_files: st.draft.localWallpaperFiles,
        preset_wallpapers: st.draft.presetWallpapers,
        inline_wallpapers: st.draft.inlineWallpapers,
        apply: false,
      });
      st.markSaved(res.pack_id);
      await useThemeWorkbenchStore.getState().fetchCatalog();
      notify.success(s.hostThemeSaveSuccess);
    } catch (err) {
      notify.error(t('themeWorkbenchSaveFailed', { error: readError(err) }));
    } finally {
      setBusyKey(null);
    }
  }, [s.hostThemeInstallSuccess, s.hostThemeSaveSuccess, setBusyKey, t]);

  return { updateActiveVariant, addPairedVariant, saveToHostPlugins };
}

/** 宿主主题画廊与 1:1 Antigravity App 预览工坊统一控制器 Hook。 */
export function useThemeWorkbench() {
  const [busyKey, setBusyKey] = useState<string | null>(null);
  useWorkbenchRuntimeEffects();
  const gallery = useHostPluginGalleryActions(setBusyKey);
  const community = useCommunityThemeActions(setBusyKey);
  const batch = useThemeBatchActions(setBusyKey);
  const open = useWorkbenchOpenActions(setBusyKey);
  const wallpaper = useWorkbenchWallpaperActions(setBusyKey);
  const image = useWorkbenchImageActions();
  const save = useWorkbenchSaveActions(setBusyKey);
  return { busyKey, ...gallery, ...community, ...batch, ...open, ...wallpaper, ...image, ...save };
}

export type ThemeWorkbenchController = ReturnType<typeof useThemeWorkbench>;
