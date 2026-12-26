import { useTranslation, type TranslationContext } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { useCallback } from 'react';
import { notify } from '../../../stores/useNotificationStore';
import { useSessionStore } from '../../../stores/useSessionStore';
import { StudioApi } from '../../../ipc/bindings';
import { sessionTitleOrFallback } from '../../../domain/session/filterAndSorter';
import { type SessionSummary } from '../../../domain/session/types';

interface UseSessionMutationsProps {
  loadSessionsAfterMutation: () => Promise<void>;
  renameTargetSession: SessionSummary | null;
  moveTargetSessions: SessionSummary[] | null;
  sessions?: SessionSummary[];
}

export function useSessionMutations({
  loadSessionsAfterMutation,
  renameTargetSession,
  moveTargetSessions,
  sessions,
}: UseSessionMutationsProps) {
  const { t } = useTranslation();
  const actions = useSessionRowActions(loadSessionsAfterMutation, t, sessions);

  // 重命名动作
  const handleConfirmRename = async (newTitle: string) => {
    if (!renameTargetSession) return;
    let mutationError: string | null = null;
    try {
      await StudioApi.renameSession(renameTargetSession.id, newTitle);
      notify.success(t('sessionsRenameSuccess', { title: newTitle.trim() || newTitle }));
    } catch (err: unknown) {
      mutationError = readErrorMessage(err) || t('sessionsRenameFailed');
      throw err;
    } finally {
      await loadSessionsAfterMutation();
      if (mutationError) notify.error(mutationError);
    }
  };

  const handleConfirmMove = async (targetWorkspace: string) => {
    if (!moveTargetSessions || moveTargetSessions.length === 0) return;
    let movedCount = 0;
    const failures: string[] = [];
    const pendingHosts = new Set<string>();
    for (const session of moveTargetSessions) {
      try {
        const res = await StudioApi.moveSessionWorkspace(session.id, targetWorkspace);
        movedCount++;
        for (const host of res.pending_hosts) {
          if (host.trim()) pendingHosts.add(host.trim());
        }
      } catch (err: unknown) {
        failures.push(t('sessionsMoveErrorDetail', {
          title: sessionTitleOrFallback(session, t), error: readErrorMessage(err) || t('sessionsMoveWorkspaceFailed'),
        }));
      }
    }
    await loadSessionsAfterMutation();
    if (movedCount === 0) {
      const message = failures.join('\n');
      notify.error(message);
      throw new Error(message);
    }

    const pendingNotice = pendingHosts.size > 0
      ? t('sessionsMovePendingHostHint', { hosts: formatPendingMoveHosts([...pendingHosts], t) })
      : '';
    if (failures.length > 0) {
      notify.warning([
        t('sessionsBatchMovePartial', { success: movedCount, failed: failures.length }),
        ...failures,
        ...(pendingNotice ? [pendingNotice] : []),
      ].join('\n'));
    } else if (pendingNotice) {
      notify.warning([
        t(movedCount > 1 ? 'sessionsBatchMoveSuccess' : 'sessionsMoveWorkspaceSuccess', {
          count: movedCount, folder: targetWorkspace,
        }),
        pendingNotice,
      ].join('\n'));
    } else {
      notify.success(t(movedCount > 1 ? 'sessionsBatchMoveSuccess' : 'sessionsMoveWorkspaceSuccess', {
        count: movedCount, folder: targetWorkspace,
      }));
    }
  };

  return { ...actions, handleConfirmRename, handleConfirmMove };
}

function formatPendingMoveHosts(hosts: string[], t: TranslationContext['t']): string {
  const labels = hosts.map((host) => {
    switch (host.toLowerCase()) {
      case 'app':
        return t('usageSourceApp');
      case 'ide':
        return t('usageSourceIde');
      case 'cli':
        return t('usageSourceCli');
      case 'extension':
      case 'vscode':
        return t('usageSourceVsCode');
      default:
        return host;
    }
  });
  return [...new Set(labels)].join(' / ');
}

function useSessionRowActions(
  loadSessionsAfterMutation: () => Promise<void>,
  t: TranslationContext['t'],
  sessions?: SessionSummary[],
) {
  // 切换置顶
  const handleTogglePin = useCallback(
    async (sessionId: string) => {
      try {
        await StudioApi.togglePinSession(sessionId);
        await loadSessionsAfterMutation();
      } catch (err: unknown) {
        notify.error(readErrorMessage(err) || t('sessionsTogglePinFailed'));
      }
    },
    [loadSessionsAfterMutation, t]
  );

  // 定位文件管理器
  const handleReveal = useCallback(async (session: SessionSummary) => {
    try {
      const targetPath = session.directoryPath || session.workspacePath || '';
      await StudioApi.revealInFileManager(targetPath);
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('sessionsRevealFailed'));
    }
  }, [t]);

  const confirmDelete = useCallback((target: SessionSummary | string[], subCount: number) => {
    if (useSessionStore.getState().deleteTask?.active) {
      notify.info(t('sessionsDeleteInProgressNotice'));
      return;
    }
    const batch = Array.isArray(target);
    const sharedWarning = t('sessionsDeleteSharedWarning');
    const prompt = batch
      ? t('sessionsBatchDeletePrompt', { count: target.length, sharedWarning })
      : t('sessionsDeletePrompt', { title: sessionTitleOrFallback(target, t), sharedWarning });
    const subNotice = subCount > 0 ? `\n${t('sessionsDeleteSubagentsWarning', { count: subCount })}` : '';
    notify.confirm({
      title: t(batch ? 'sessionsBatchDeleteConfirmTitle' : 'sessionsDeleteConfirmTitle'),
      message: prompt + subNotice,
      confirmLabel: batch ? t('sessionsBatchDeleteConfirmAction', { count: target.length }) : t('commonDelete'),
      isDestructive: true,
      onConfirm: async () => {
        const store = useSessionStore.getState();
        const targetIds = batch ? target : [target.id];
        if (!store.startDeleteTask({ targetIds, batch, targetTitle: batch ? undefined : target.title })) {
          notify.info(t('sessionsDeleteInProgressNotice'));
          return;
        }
        let deleted = 1;
        let mutationError: string | null = null;
        try {
          if (batch) deleted = await StudioApi.deleteSessions(target);
          else await StudioApi.deleteSession(target.id);
        } catch (err: unknown) {
          mutationError = readErrorMessage(err) || t(batch ? 'sessionsBatchDeleteFailed' : 'sessionsDeleteFailed');
        }
        try {
          useSessionStore.getState().setDeleteRefreshing();
          await loadSessionsAfterMutation();
        } finally {
          useSessionStore.getState().finishDeleteTask();
        }
        if (mutationError) notify.error(mutationError);
        else notify.success(t('sessionsDeleteSuccess', { count: deleted }));
      },
    });
  }, [t, loadSessionsAfterMutation]);

  const handleDeleteSession = useCallback(
    (session: SessionSummary) => confirmDelete(session, session.subagentCount ?? 0),
    [confirmDelete],
  );

  const handleBatchDelete = (sessionIds: string[]) => {
    const selectedSet = new Set(sessionIds);
    const totalSubagents = (sessions || []).reduce(
      (sum, s) => (selectedSet.has(s.id) ? sum + (s.subagentCount ?? 0) : sum),
      0,
    );
    confirmDelete(sessionIds, totalSubagents);
  };

  return { handleReveal, handleDeleteSession, handleBatchDelete, handleTogglePin };
}
