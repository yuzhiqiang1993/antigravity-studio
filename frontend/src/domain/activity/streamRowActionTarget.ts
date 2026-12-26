import { parseActivityExtraMetadata } from './activityMetadata.ts';
import { classifyAgentAction } from './endpointClassifier.ts';

/** 提取动作的操作目标（如读写的文件名、审查的目标命令等） */
export function extractActionTarget(
  log?: { extra_metadata_json?: string | null; tool_call_name?: string | null } | null,
  meta = parseActivityExtraMetadata(log?.extra_metadata_json),
): string | null {
  if (!log?.extra_metadata_json) return null;
  if (Array.isArray(meta?.tool_calls)) {
    for (const tc of meta.tool_calls) {
      if (typeof tc?.target === 'string' && tc.target.trim()) return tc.target.trim();
    }
  }
  if (typeof meta?.pending_target === 'string' && meta.pending_target.trim()) {
    return meta.pending_target.trim();
  }
  if (classifyAgentAction(log.tool_call_name) === 'custom_tool' && log.tool_call_name?.trim()) {
    return log.tool_call_name.trim();
  }
  return null;
}
