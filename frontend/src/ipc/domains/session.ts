import { currentMessage } from '../../i18n/index.ts';
import { StudioService } from "../../mygo";
import type {
  SessionCatalogResult,
  SessionFilter,
  SessionHandoffProjectOption,
  SessionHandoffRequest,
  SessionHandoffResult,
  SessionItem,
  SessionSubagentTree,
  SessionWorkspaceMoveResult,
  TitleModelOption,
  WorkspaceImportApplyResult,
  WorkspaceImportItemRequest,
  WorkspaceImportScanResult,
} from "../../types/ipc";

interface SessionQueryFilter
  extends Partial<Omit<SessionFilter, 'source_type' | 'selected_workspace'>> {
  source_type?: string | null;
  selected_workspace?: string | null;
}

type SessionsWithStatus = SessionCatalogResult;

export type { SessionWorkspaceMoveResult };

function sessionQueryPayload(filter: SessionQueryFilter): SessionFilter {
  return {
    query: filter.query ?? '',
    source_type: filter.source_type ?? undefined,
    selected_workspace: filter.selected_workspace ?? undefined,
    group_by_path: filter.group_by_path ?? false,
    sort_order: filter.sort_order ?? 'recent',
  };
}

function isStringList(items: unknown): items is string[] {
  return Array.isArray(items) && items.every((item) => typeof item === 'string');
}

function buildTitleGenerationKey(sessionId: string, rejectedTitles: string[]): string {
  const normalizedRejected = (rejectedTitles || [])
    .map((item) => item.trim())
    .filter(Boolean);
  return JSON.stringify([sessionId.trim(), normalizedRejected]);
}

const workspaceActions = {
  pickWorkspaceImportDirectory: async (title: string): Promise<string> => {
    return (await StudioService.pickWorkspaceImportDirectory(title)) || '';
  },

  pickWorkspaceImportFile: async (title: string): Promise<string> => {
    return (await StudioService.pickWorkspaceImportFile(title)) || '';
  },

  scanWorkspaceImportSource: async (sourcePath: string): Promise<WorkspaceImportScanResult> => {
    const result = await StudioService.scanWorkspaceImportSource(sourcePath);
    if (!result || !Array.isArray(result.items)) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.ScanWorkspaceImportSource' }));
    }
    return {
      ...result,
      items: result.items,
      warnings: Array.isArray(result.warnings) ? result.warnings : [],
    };
  },

  applyWorkspaceImport: async (items: WorkspaceImportItemRequest[]): Promise<WorkspaceImportApplyResult> => {
    const result = await StudioService.applyWorkspaceImport(items);
    if (!result || !Array.isArray(result.applied)) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.ApplyWorkspaceImport' }));
    }
    return result;
  },

  listSessionHandoffProjects: async (): Promise<SessionHandoffProjectOption[]> => {
    const items = await StudioService.listSessionHandoffProjects();
    return Array.isArray(items) ? items : [];
  },

  handoffSession: async (req: SessionHandoffRequest): Promise<SessionHandoffResult> => {
    const result = await StudioService.handoffSession(req);
    if (!result || typeof result.new_session_id !== 'string' || !result.new_session_id) {
      throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.HandoffSession' }));
    }
    return result;
  },
};

export function createSessionApi() {
  const titleGenerationInFlight = new Map<string, Promise<string[]>>();
  return {
    // Sessions Roaming
    getSessions: async (filter: SessionQueryFilter = {}): Promise<SessionItem[]> => {
      return (await StudioService.getSessions(sessionQueryPayload(filter))) || [];
    },

    getSessionsWithStatus: async (filter: SessionQueryFilter = {}): Promise<SessionsWithStatus> => {
      const result = await StudioService.getSessionsWithStatus(sessionQueryPayload(filter));
      if (!result || !Array.isArray(result.items) || typeof result.source_detection_incomplete !== 'boolean') {
        throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.GetSessionsWithStatus' }));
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
      if (
        !result ||
        !isStringList(result.synced_hosts) ||
        !isStringList(result.pending_hosts) ||
        !isStringList(result.warnings) ||
        typeof result.workspace !== 'string' ||
        typeof result.project_id !== 'string'
      ) {
        throw new Error(currentMessage('ipcInvalidResponse', { method: 'StudioService.MoveSessionWorkspaceWithStatus' }));
      }
      return { ...result };
    },

    togglePinSession: async (sessionId: string) => {
      await StudioService.togglePinSession(sessionId);
    },
    updateSessionAutoRefresh: async (seconds: number): Promise<void> => {
      await StudioService.updateSessionAutoRefresh(seconds);
    },

    ...workspaceActions,
  };
}
