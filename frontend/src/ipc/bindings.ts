import { accountApi } from "./domains/account";
import { activityApi } from "./domains/activity";
import { browserApi } from "./domains/browser";
import { hostApi } from "./domains/host";
import { modelApi } from "./domains/model";
import { createSessionApi } from "./domains/session";
import { syncApi } from "./domains/sync";
import { systemApi } from "./domains/system";
import { themeApi } from "./domains/theme";
import { updateApi } from "./domains/update";
import { usageApi } from "./domains/usage";

export type {
  AccountWakeProgress,
  ClaudeScreeningProgress,
} from "../types/ipc";
export type { AccountDebugEndpoint, AccountExportFormat } from "./domains/account";
export { requireHostStatuses } from "./domains/host";

/**
 * 强类型 MyGo IPC 客户端聚合门面 (StudioApi)。
 * 实际方法按业务域拆分于 ./domains/*.ts，对外 100% 保持既有调用签名兼容。
 */
export const StudioApi = {
  ...systemApi,
  ...browserApi,
  ...accountApi,
  ...activityApi,
  ...hostApi,
  ...createSessionApi(),
  ...syncApi,
  ...themeApi,
  ...usageApi,
  ...modelApi,
  ...updateApi,
};
