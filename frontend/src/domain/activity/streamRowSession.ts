import type { ActivityLog } from '../../types';
import { maskActivityProject, maskActivityTitle } from './displayPrivacy';
import { parseActivityPurposeDetail } from './activityRow';
import { type ActivityStreamRowItem } from './streamRowTypes';

/** 解析子代理对应的根父会话 ID：优先显式 `parentSessionId`，次之拆解 `"parent::child"` 复合格式。 */
export function resolveParentSessionId(
  sessionId?: string | null,
  explicitParentId?: string | null,
): string | undefined {
  const parent = explicitParentId?.trim();
  if (parent) {
    const sep = parent.indexOf('::');
    return (sep > 0 ? parent.slice(0, sep).trim() : parent) || undefined;
  }
  const raw = sessionId?.trim();
  if (!raw) return undefined;
  const sep = raw.indexOf('::');
  if (sep > 0) {
    const root = raw.slice(0, sep).trim();
    if (root && root !== raw) return root;
  }
  return undefined;
}

/** 按会话聚合时使用的统一根会话 ID（将同父会话的主代理与各子代理收敛至同一卡片）。 */
export function resolveClusterSessionId(
  item: Pick<ActivityStreamRowItem, 'sessionId' | 'parentSessionId'>,
): string {
  return resolveParentSessionId(item.sessionId, item.parentSessionId) || item.sessionId?.trim() || '';
}

export interface ActivitySubagentInput {
  parentSessionId?: string | null;
  subagentTask?: string | null;
  subagentTypeName?: string | null;
  subagentRole?: string | null;
  subagentRoleBucket?: string | null;
  subagentPolicyMatch?: string | null;
}

interface SessionFieldsInput {
  log?: ActivityLog;
  live?: ({
    sessionId?: string | null;
    sessionTitle?: string | null;
  } & ActivitySubagentInput) | null;
  sessionTitleMap?: Map<string, string>;
  sessionWorkspaceMap?: Map<string, { name: string; path?: string }>;
  isPrivacyMode?: boolean;
}

export function resolveRowSessionFields({
  log, live, sessionTitleMap, sessionWorkspaceMap, isPrivacyMode = false,
}: SessionFieldsInput) {
  const purpose = log ? parseActivityPurposeDetail(log) : null;
  const rawParentId = purpose?.parentSessionId?.trim() || live?.parentSessionId?.trim();
  const sessionId = log?.session_id?.trim() || live?.sessionId?.trim() || rawParentId || '';
  const parentSessionId = resolveParentSessionId(sessionId, rawParentId);
  const rawSubagentTask = purpose?.subagentTask?.trim() || live?.subagentTask?.trim() || '';
  const sessionTitle = log?.session_title?.trim() || live?.sessionTitle?.trim() ||
    (sessionId ? sessionTitleMap?.get(sessionId) : undefined) ||
    (parentSessionId ? sessionTitleMap?.get(parentSessionId) : undefined) || '';
  const wsInfo =
    (parentSessionId ? sessionWorkspaceMap?.get(parentSessionId) : undefined) ??
    (sessionId ? sessionWorkspaceMap?.get(sessionId) : undefined);

  return {
    sessionStep: purpose?.stepNumber ?? null,
    parentSessionId,
    subagentTask: rawSubagentTask
      ? (isPrivacyMode ? maskActivityTitle(rawSubagentTask, true) : rawSubagentTask)
      : undefined,
    subagentTypeName: purpose?.subagentTypeName?.trim() || live?.subagentTypeName?.trim() || undefined,
    subagentRole: purpose?.subagentRole?.trim() || live?.subagentRole?.trim() || undefined,
    subagentRoleBucket: purpose?.subagentRoleBucket?.trim() || live?.subagentRoleBucket?.trim() || undefined,
    subagentPolicyMatch: purpose?.subagentPolicyMatch?.trim() || live?.subagentPolicyMatch?.trim() || undefined,

    sessionId: sessionId || undefined,
    sessionTitle: isPrivacyMode ? maskActivityTitle(sessionTitle, true) : (sessionTitle || undefined),
    workspaceName: isPrivacyMode ? maskActivityProject(wsInfo?.name, true) : wsInfo?.name,
    workspacePath: isPrivacyMode ? undefined : wsInfo?.path,
    isPrivacyMode,
  };
}
