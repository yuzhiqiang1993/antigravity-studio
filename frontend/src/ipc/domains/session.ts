import { StudioService } from "../../mygo";
import type {
  SessionCatalogResult,
  SessionFilter,
  SessionItem,
  SessionSubagentTree,
  SessionWorkspaceMoveResult,
  TitleModelOption,
} from "../../types/ipc";

export interface SessionQueryFilter
  extends Partial<Omit<SessionFilter, 'source_type' | 'selected_workspace'>> {
  source_type?: string | null;
  selected_workspace?: string | null;
}

export type SessionsWithStatus = SessionCatalogResult;

export type SessionWorkspaceSyncStatus = Pick<
  SessionWorkspaceMoveResult,
  'synced_hosts' | 'pending_hosts' | 'warnings'
>;

export type { SessionWorkspaceMoveResult };

function requireSessionWorkspaceSyncStatus(value: unknown, method: string): SessionWorkspaceSyncStatus {
  const status = value as SessionWorkspaceSyncStatus | null;
  if (!status || ![status.synced_hosts, status.pending_hosts, status.warnings].every(
    (items) => Array.isArray(items) && items.every((item) => typeof item === "string")
  )) {
    throw new Error(`${method}: invalid response`);
  }
  return status;
}

const titleGenerationInFlight = new Map<string, Promise<string[]>>();

function buildTitleGenerationKey(sessionId: string, rejectedTitles: string[]): string {
  const normalizedRejected = (rejectedTitles || [])
    .map((item) => item.trim())
    .filter(Boolean);
  return JSON.stringify([sessionId.trim(), normalizedRejected]);
}

export const sessionApi = {

  // Sessions Roaming
  getSessions: async (filter: SessionQueryFilter = {}): Promise<SessionItem[]> => {
    const payload = {
      query: filter.query ?? '',
      source_type: filter.source_type ?? undefined,
      selected_workspace: filter.selected_workspace ?? undefined,
      group_by_path: filter.group_by_path ?? false,
      sort_order: filter.sort_order ?? 'recent',
    };
    return (await StudioService.getSessions(payload)) || [];
  },

  getSessionsWithStatus: async (filter: SessionQueryFilter = {}): Promise<SessionsWithStatus> => {
    const payload = {
      query: filter.query ?? '',
      source_type: filter.source_type ?? undefined,
      selected_workspace: filter.selected_workspace ?? undefined,
      group_by_path: filter.group_by_path ?? false,
      sort_order: filter.sort_order ?? 'recent',
    };
    const result = await StudioService.getSessionsWithStatus(payload);
    if (!result || !Array.isArray(result.items) || typeof result.source_detection_incomplete !== 'boolean') {
      throw new Error('StudioService.GetSessionsWithStatus: invalid response');
    }
    return result;
  },

  getSessionSubagents: async (sessionId: string): Promise<SessionSubagentTree | null> => {
    return (await StudioService.getSessionSubagents(sessionId)) ?? null;
  },

  generateSessionTitles: async (sessionId: string, rejectedTitles: string[] = []): Promise<string[]> => {
    const key = buildTitleGenerationKey(sessionId, rejectedTitles);
    let pending = titleGenerationInFlight.get(key);
    if (!pending) {
      pending = Promise.resolve()
        .then(() => StudioService.generateSessionTitles(sessionId, rejectedTitles))
        .then((items) => (Array.isArray(items) ? items : []))
        .finally(() => {
          if (titleGenerationInFlight.get(key) === pending) {
            titleGenerationInFlight.delete(key);
          }
        });
      titleGenerationInFlight.set(key, pending);
    }
    const items = await pending;
    return [...items];
  },

  updateAiTitleModel: async (modelId: string): Promise<void> => {
    await StudioService.updateAiTitleModel(modelId);
  },

  getAiTitleModelOptions: (): Promise<TitleModelOption[]> => StudioService.getAiTitleModelOptions(),

  renameSession: async (sessionId: string, newTitle: string) => {
    await StudioService.renameSession(sessionId, newTitle);
  },

  deleteSession: async (sessionId: string) => {
    await StudioService.deleteSession(sessionId);
  },

  deleteSessions: async (sessionIds: string[]): Promise<number> => {
    return await StudioService.deleteSessions(sessionIds);
  },

  moveSessionWorkspace: async (sessionId: string, newWorkspace: string): Promise<SessionWorkspaceMoveResult> => {
    const result = await StudioService.moveSessionWorkspaceWithStatus(sessionId, newWorkspace);
    const status = requireSessionWorkspaceSyncStatus(result, 'StudioService.MoveSessionWorkspaceWithStatus');
    if (!result || typeof result.workspace !== 'string' || typeof result.project_id !== 'string') {
      throw new Error('StudioService.MoveSessionWorkspaceWithStatus: invalid response');
    }
    return { ...status, workspace: result.workspace, project_id: result.project_id };
  },

  togglePinSession: async (sessionId: string) => {
    await StudioService.togglePinSession(sessionId);
  },
  updateSessionAutoRefresh: async (seconds: number): Promise<void> => {
    await StudioService.updateSessionAutoRefresh(seconds);
  },
};
