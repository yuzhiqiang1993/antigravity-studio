import { classifyAgentAction } from './endpointClassifier';

/** 提取动作的操作目标（如读写的文件名、审查的目标命令等） */
export function extractActionTarget(log?: { extra_metadata_json?: string | null; tool_call_name?: string | null } | null): string | null {
  if (!log?.extra_metadata_json) return null;
  try {
    const meta = JSON.parse(log.extra_metadata_json);
    if (Array.isArray(meta?.tool_calls) && meta.tool_calls.length > 0) {
      for (const tc of meta.tool_calls) {
        if (tc && typeof tc.target === 'string' && tc.target.trim()) {
          return tc.target.trim();
        }
      }
    }
    if (typeof meta?.pending_target === 'string' && meta.pending_target.trim()) {
      return meta.pending_target.trim();
    }
  } catch {
    // ignore
  }
  if (classifyAgentAction(log.tool_call_name) === 'custom_tool' && log.tool_call_name?.trim()) {
    return log.tool_call_name.trim();
  }
  return null;
}
