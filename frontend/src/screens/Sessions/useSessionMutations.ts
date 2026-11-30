import { useTranslation } from '../../i18n';
import { readErrorMessage } from '../../utils/errorMessage';
import { useCallback } from 'react';
import { notify } from '../../stores/useNotificationStore';
import { StudioApi } from '../../ipc/bindings';
import { type SessionSummary } from './types';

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
  const actions = useSessionRowActions(loadSessionsAfterMutation, sessions);

  // 重命名动作
  const handleConfirmRename = async (newTitle: string) => {
    if (!renameTargetSession) return;
    let mutationError: string | null = null;
    try {
      await StudioApi.renameSession(renameTargetSession.id, newTitle);
      notify.success(t('sessionsRenameSuccess', { title: newTitle.trim() || newTitle }));
    } catch (err: unknown) {
      mutationError = readErrorMessage(err) || '重命名失败';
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
    for (const session of moveTargetSessions) {
      try {
        await StudioApi.moveSessionWorkspace(session.id, targetWorkspace);
        movedCount++;
      } catch (err: unknown) {
        failures.push(`${session.title}: ${readErrorMessage(err) || t('sessionsMoveWorkspaceFailed', { error: t('commonUnknownError') })}`);
      }
    }
    await loadSessionsAfterMutation();
    if (movedCount === 0) {
      const message = failures.join('\n');
      notify.error(message);
      throw new Error(message);
    }

    if (failures.length > 0) {
      notify.warning([
        t('sessionsBatchMovePartial', { success: movedCount, failed: failures.length }),
        ...failures,
      ].join('\n'));
    } else {
      notify.success(t(movedCount > 1 ? 'sessionsBatchMoveSuccess' : 'sessionsMoveWorkspaceSuccess', {
        count: movedCount, folder: targetWorkspace,
      }));
    }
  };

  return { ...actions, handleConfirmRename, handleConfirmMove };
}

function useSessionRowActions(
  loadSessionsAfterMutation: () => Promise<void>,
  sessions?: SessionSummary[],
) {
  const { t } = useTranslation();
  // 切换置顶
  const handleTogglePin = useCallback(
    async (sessionId: string) => {
      try {
        await StudioApi.togglePinSession(sessionId);
        await loadSessionsAfterMutation();
      } catch (err: unknown) {
        notify.error(readErrorMessage(err) || '切换置顶失败');
      }
    },
    [loadSessionsAfterMutation]
  );

  // 定位文件管理器
  const handleReveal = useCallback(async (session: SessionSummary) => {
    try {
      const targetPath = session.directoryPath || session.workspacePath || '';
      await StudioApi.revealInFileManager(targetPath);
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || '无法在文件管理器中定位目录');
    }
  }, []);

  // 单会话删除
  const handleDeleteSession = useCallback(
    (session: SessionSummary) => {
      const subCount = session.subagentCount ?? 0;
      const subNotice = subCount > 0 ? `\n${t('sessionsDeleteSubagentsWarning', { count: subCount })}` : '';
      notify.confirm({
        title: t('sessionsDeleteConfirmTitle' as never) || '删除会话确认',
        message: `确定删除会话「${session.title}」吗？该会话的对话记录与本地文件会一并删除，无法恢复。${t('sessionsDeleteSharedWarning' as never)}${subNotice}`,
        confirmLabel: t('commonDelete' as never) || '确定删除',
        isDestructive: true,
        onConfirm: async () => {
          let mutationError: string | null = null;
          try {
            await StudioApi.deleteSession(session.id);
            notify.success(t('sessionsDeleteSuccess', { count: 1 }));
          } catch (err: unknown) {
            mutationError = readErrorMessage(err) || '删除失败';
          } finally {
            await loadSessionsAfterMutation();
            if (mutationError) notify.error(mutationError);
          }
        },
      });
    },
    [t, loadSessionsAfterMutation]
  );

  // 批量删除
  const handleBatchDelete = (sessionIds: string[]) => {
    const selectedSet = new Set(sessionIds);
    const totalSubagents = (sessions || []).reduce(
      (sum, s) => (selectedSet.has(s.id) ? sum + (s.subagentCount ?? 0) : sum),
      0,
    );
    const subNotice = totalSubagents > 0 ? `\n${t('sessionsDeleteSubagentsWarning', { count: totalSubagents })}` : '';
    notify.confirm({
      title: t('sessionsBatchDeleteConfirmTitle' as never) || '批量删除确认',
      message: `确定删除选中的 ${sessionIds.length} 个会话吗？关联的对话记录和本地文件会一并删除，无法恢复。${t('sessionsDeleteSharedWarning' as never)}${subNotice}`,
      confirmLabel: `确定删除 (${sessionIds.length})`,
      isDestructive: true,
      onConfirm: async () => {
        let mutationError: string | null = null;
        try {
          const deleted = await StudioApi.deleteSessions(sessionIds);
          notify.success(t('sessionsDeleteSuccess', { count: deleted }));
        } catch (err: unknown) {
          mutationError = readErrorMessage(err) || '批量删除失败';
        } finally {
          await loadSessionsAfterMutation();
          if (mutationError) notify.error(mutationError);
        }
      },
    });
  };

  return { handleReveal, handleDeleteSession, handleBatchDelete, handleTogglePin };
}
