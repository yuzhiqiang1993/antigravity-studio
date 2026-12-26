import { useCallback, useState } from 'react';
import { isMyGo } from 'mygo-runtime';
import type { CommunityThemeItem, ThemePackSummary } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { StudioApi } from '../../../../ipc/bindings';
import { formatErrorMessage } from '../../../../utils/errorMessage.ts';
import { notify } from '../../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../../stores/useThemeWorkbenchStore';

export interface ThemeBatchProgress {
  kind: 'install' | 'update' | 'uninstall';
  done: number;
  total: number;
}

async function runBatchInstall(
  targets: CommunityThemeItem[],
  fallback: string,
  onProgress: (done: number) => void,
): Promise<{ okCount: number; errors: string[] }> {
  let okCount = 0;
  const errors: string[] = [];
  for (let i = 0; i < targets.length; i++) {
    const item = targets[i];
    try {
      await StudioApi.installCommunityTheme(item.uid || item.id);
      okCount++;
    } catch (err) {
      errors.push(`${item.display_name || item.id}: ${formatErrorMessage(err, fallback)}`);
    }
    onProgress(i + 1);
  }
  return { okCount, errors };
}

async function runBatchUninstall(
  packs: ThemePackSummary[],
  fallback: string,
  onProgress: (done: number) => void,
): Promise<{ okCount: number; errors: string[] }> {
  let okCount = 0;
  const errors: string[] = [];
  for (let i = 0; i < packs.length; i++) {
    const pack = packs[i];
    try {
      if (pack.source === 'antigravity_plugin') {
        await StudioApi.uninstallHostThemePlugin(pack.pack_id);
      } else {
        await StudioApi.uninstallThemePack(pack.pack_id);
      }
      okCount++;
    } catch (err) {
      errors.push(`${pack.display_name || pack.pack_id}: ${formatErrorMessage(err, fallback)}`);
    }
    onProgress(i + 1);
  }
  return { okCount, errors };
}

function reportBatchOutcome(
  okCount: number,
  errors: string[],
  successMessage: string,
  partialMessage: string,
  failMessage: string,
  onFinished?: () => void,
) {
  if (errors.length === 0) {
    notify.success(successMessage);
    onFinished?.();
  } else if (okCount > 0) {
    notify.warning(partialMessage);
  } else {
    notify.error(failMessage);
  }
}

/** 宿主主题批量安装、批量更新与批量卸载执行器（串行稳健执行，结束后统一刷新一次目录）。 */
export function useThemeBatchActions(setBusyKey: (k: string | null) => void) {
  const { t, s } = useTranslation();
  const [batchProgress, setBatchProgress] = useState<ThemeBatchProgress | null>(null);

  const runInstallOrUpdate = useCallback(
    async (kind: 'install' | 'update', targets: CommunityThemeItem[], onFinished?: () => void) => {
      if (!isMyGo() || targets.length === 0) return;
      // 广场的批量安装可以同时选中新主题和有更新的主题。
      const updates = kind === 'update' ? targets.length : targets.filter((item) => item.has_update).length;
      const allUpdates = updates === targets.length;
      setBusyKey(`batch:${kind}`);
      setBatchProgress({ kind, done: 0, total: targets.length });
      try {
        const { okCount, errors } = await runBatchInstall(targets, s.commonUnknownError, (done) =>
          setBatchProgress({ kind, done, total: targets.length }),
        );
        const store = useThemeWorkbenchStore.getState();
        await store.fetchCatalog({ syncCommunity: false });
        await store.refreshCommunityIfLoaded();
        reportBatchOutcome(
          okCount,
          errors,
          targets.length === 1
            ? t(allUpdates ? 'hostThemeUpdateSuccess' : 'hostThemeInstallSuccess')
            : updates && !allUpdates
              ? t('hostThemeBatchMixedSuccess', { installed: targets.length - updates, updated: updates })
              : t(allUpdates ? 'hostThemeBatchUpdateSuccess' : 'hostThemeBatchInstallSuccess', { count: okCount }),
          t('hostThemeBatchPartialResult', { ok: String(okCount), failed: String(errors.length), error: errors[0] || '' }),
          t(allUpdates ? 'hostThemeUpdateFailed' : 'hostThemeInstallFailed', {
            error: errors[0] || s.commonUnknownError,
          }),
          onFinished,
        );
      } finally {
        setBatchProgress(null);
        setBusyKey(null);
      }
    },
    [s.commonUnknownError, setBusyKey, t],
  );

  const batchInstallThemes = useCallback(
    (targets: CommunityThemeItem[], onFinished?: () => void) => runInstallOrUpdate('install', targets, onFinished),
    [runInstallOrUpdate],
  );

  const batchUpdateThemes = useCallback(
    (targets: CommunityThemeItem[], onFinished?: () => void) => runInstallOrUpdate('update', targets, onFinished),
    [runInstallOrUpdate],
  );

  const batchUninstallPacks = useCallback(
    (packs: ThemePackSummary[], onFinished?: () => void) => {
      const removable = packs.filter((p) => p.can_uninstall);
      if (!isMyGo() || removable.length === 0) return;

      notify.confirm({
        title: t('hostThemeBatchUninstallTitle', { count: String(removable.length) }),
        message: t('hostThemeBatchUninstallMsg', { count: String(removable.length) }),
        confirmLabel: s.hostThemeUninstall,
        isDestructive: true,
        onConfirm: async () => {
          setBusyKey('batch:uninstall');
          setBatchProgress({ kind: 'uninstall', done: 0, total: removable.length });
          try {
            const { okCount, errors } = await runBatchUninstall(removable, s.commonUnknownError, (done) =>
              setBatchProgress({ kind: 'uninstall', done, total: removable.length }),
            );
            await useThemeWorkbenchStore.getState().fetchCatalog();
            reportBatchOutcome(
              okCount,
              errors,
              t('hostThemeBatchUninstallSuccess', { count: String(okCount) }),
              t('hostThemeBatchPartialResult', { ok: String(okCount), failed: String(errors.length), error: errors[0] || '' }),
              t('hostThemeUninstallFailed', { error: errors[0] || s.commonUnknownError }),
              onFinished,
            );
          } finally {
            setBatchProgress(null);
            setBusyKey(null);
          }
        },
      });
    },
    [s.commonUnknownError, s.hostThemeUninstall, setBusyKey, t],
  );

  return { batchProgress, batchInstallThemes, batchUpdateThemes, batchUninstallPacks };
}
