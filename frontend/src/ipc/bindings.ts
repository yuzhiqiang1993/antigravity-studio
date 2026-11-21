import { accountApi } from "./domains/account";
import { activityApi } from "./domains/activity";
import { hostApi } from "./domains/host";
import { modelApi } from "./domains/model";
import { sessionApi } from "./domains/session";
import { systemApi } from "./domains/system";
import { updateApi } from "./domains/update";
import { usageApi } from "./domains/usage";

export type {
  AccountSwitchReport,
  AccountWakeItemState,
  AccountWakeProgress,
  ClaudeModelOption,
  ClaudeScreeningProgress,
} from "../types/ipc";
export type { AccountDebugEndpoint, AccountExportFormat } from "./domains/account";
export { requireHostStatuses } from "./domains/host";
export type {
  SessionQueryFilter,
  SessionsWithStatus,
  SessionWorkspaceSyncStatus,
  SessionWorkspaceMoveResult,
} from "./domains/session";

export {
  accountApi,
  activityApi,
  hostApi,
  modelApi,
  sessionApi,
  systemApi,
  updateApi,
  usageApi,
};

/**
 * 强类型 MyGo IPC 客户端聚合门面 (StudioApi)。
 * 实际方法按业务域拆分于 ./domains/*.ts，对外 100% 保持既有调用签名兼容。
 */
export const StudioApi = {
  ...systemApi,
  ...accountApi,
  ...activityApi,
  ...hostApi,
  ...sessionApi,
  ...usageApi,
  ...modelApi,
  ...updateApi,
};
