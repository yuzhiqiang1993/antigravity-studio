import { useCallback, type Dispatch, type SetStateAction } from 'react';
import { isMyGo } from 'mygo-runtime';
import type { CommunityThemeItem } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';
import { resolveLocalizedThemeText } from '../../../../domain/theme/locale';
import { formatErrorMessage } from '../../../../utils/errorMessage.ts';
import { notify } from '../../../../stores/useNotificationStore';
import { useThemeWorkbenchStore, type WorkbenchOpeningPreview } from '../../../../stores/useThemeWorkbenchStore';
import { createBlankDraftSnapshot } from '../lib/draftUtils';

function buildCommunityOpeningPreview(item: CommunityThemeItem, language: string): WorkbenchOpeningPreview {
  const { displayName } = resolveLocalizedThemeText(item, language, item.id);
  const variants = item.variants ?? [];
  const coverVariant =
    variants.find(
      (v) => item.cover_background && v.preview?.background?.toLowerCase() === item.cover_background.toLowerCase(),
    ) ??
    variants.find((v) => v.mode === 'light') ??
    variants[0];
  const preview = coverVariant?.preview;
  return {
    title: displayName,
    subtitle: item.uid || item.id,
    coverUrl: item.cover_url || item.cover_fallback_url || undefined,
    coverRendering: item.cover_rendering,
    background: item.cover_background || preview?.background || '#0d111a',
    primary: preview?.primary || '#38bdf8',
    surface: preview?.surface || '#151b29',
  };
}

/** 社区主题广场动作：按需拉取安装、在线预览编辑与外链打开。 */
export function useCommunityThemeActions(setBusyKey: Dispatch<SetStateAction<string | null>>) {
  const { t, language } = useTranslation();

  const installCommunityTheme = useCallback(
    async (item: CommunityThemeItem) => {
      if (!isMyGo()) return;
      const key = `community-install:${item.id}`;
      setBusyKey(key);
      try {
        await StudioApi.installCommunityTheme(item.uid || item.id);
        const store = useThemeWorkbenchStore.getState();
        await store.fetchCatalog({ syncCommunity: false });
        await store.refreshCommunityIfLoaded();
        notify.success(t(item.has_update ? 'hostThemeUpdateSuccess' : 'hostThemeInstallSuccess'));
      } catch (err) {
        notify.error(t(item.has_update ? 'hostThemeUpdateFailed' : 'hostThemeInstallFailed', { error: formatErrorMessage(err, t('commonUnknownError')) }));
      } finally {
        setBusyKey((prev) => (prev === key ? null : prev));
      }
    },
    [setBusyKey, t],
  );

  const previewCommunityTheme = useCallback(
    async (item: CommunityThemeItem) => {
      if (!isMyGo()) {
        useThemeWorkbenchStore.getState().openWithSnapshot(createBlankDraftSnapshot(item.has_dark ? 'dark' : 'light', language));
        return;
      }
      const key = `community-open:${item.id}`;
      setBusyKey(key);
      const token = useThemeWorkbenchStore.getState().beginOpening(buildCommunityOpeningPreview(item, language));
      try {
        const editable = await StudioApi.previewCommunityTheme(item.id);
        const store = useThemeWorkbenchStore.getState();
        if (!store.isOpeningCurrent(token)) return;
        store.openWithPack(editable, item.active_host_mode);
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

  const openExternalUrl = useCallback((url: string) => {
    if (!url) return;
    if (isMyGo()) {
      void StudioApi.openExternalURL(url).catch(() => {});
      return;
    }
    window.open(url, '_blank', 'noopener,noreferrer');
  }, []);

  return { installCommunityTheme, previewCommunityTheme, openExternalUrl };
}
