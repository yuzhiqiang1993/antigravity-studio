import { useCallback } from 'react';
import { isMyGo } from 'mygo-runtime';
import type { CommunityThemeItem } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';
import { notify } from '../../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../../stores/useThemeWorkbenchStore';
import { createBlankDraftSnapshot } from '../lib/draftUtils';

function readError(err: unknown): string {
  return err instanceof Error ? err.message : String(err || 'unknown error');
}

/** 社区主题广场动作：按需拉取安装、在线预览编辑与外链打开。 */
export function useCommunityThemeActions(setBusyKey: (k: string | null) => void) {
  const { t } = useTranslation();

  const installCommunityTheme = useCallback(
    async (item: CommunityThemeItem) => {
      if (!isMyGo()) return;
      setBusyKey(`community-install:${item.id}`);
      try {
        await StudioApi.installCommunityTheme(item.uid || item.id);
        const store = useThemeWorkbenchStore.getState();
        await store.fetchCatalog({ syncCommunity: false });
        await store.refreshCommunityIfLoaded();
        notify.success(t(item.has_update ? 'hostThemeUpdateSuccess' : 'hostThemeInstallSuccess'));
      } catch (err) {
        notify.error(t(item.has_update ? 'hostThemeUpdateFailed' : 'hostThemeInstallFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [setBusyKey, t],
  );

  const previewCommunityTheme = useCallback(
    async (item: CommunityThemeItem) => {
      if (!isMyGo()) {
        useThemeWorkbenchStore.getState().openWithSnapshot(createBlankDraftSnapshot(item.has_dark ? 'dark' : 'light'));
        return;
      }
      setBusyKey(`community-open:${item.id}`);
      try {
        const editable = await StudioApi.previewCommunityTheme(item.id);
        useThemeWorkbenchStore.getState().openWithPack(editable, item.active_host_mode);
      } catch (err) {
        notify.error(t('themeWorkbenchOpenFailed', { error: readError(err) }));
      } finally {
        setBusyKey(null);
      }
    },
    [setBusyKey, t],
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
