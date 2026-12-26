import type { ActivityLog } from '../../types';

export type ActivityMetadata = Record<string, unknown> | null;

/** 日志列表、详情和脱敏诊断只接受 JSON 对象。 */
export function parseActivityExtraMetadata(raw?: string | null): ActivityMetadata {
  if (!raw) return null;
  try {
    const parsed: unknown = JSON.parse(raw);
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? parsed as Record<string, unknown>
      : null;
  } catch {
    return null;
  }
}

export interface ActivityPurposeDetail {
  subtype?: string;
  promptOptimizeOperationId?: string;
  promptPredictionOperationId?: string;
  titleGenerationOperationId?: string;
  pendingTool?: string;
  pendingTarget?: string;
  stepNumber?: number;
  stepTitle?: string;
  searchQuery?: string;
  generatedTitle?: string;
  verdict?: string;
  severity?: number;
  confidence?: number;
  reason?: string;
  isSecondReview?: boolean;
  parentSessionId?: string;
  subagentTask?: string;
  subagentTypeName?: string;
  subagentRole?: string;
  subagentRoleBucket?: string;
  subagentPolicyMatch?: string;
  policyGuardianFallback?: boolean;
  policyGuardianFallbackFrom?: string;
  policyGuardianFallbackReason?: string;
  compressionBeforeTokens?: number | null;
  compressionAfterTokens?: number | null;
  compressionSummaryTokens?: number | null;
  compressionSavedTokens?: number | null;
  compressionJustHappened?: boolean;
  compressionBeforeEstimated?: boolean;
  compressionTaskLogId?: string | null;
  imageMode?: string;
  imageAspectRatio?: string;
  generatedImageCount?: number;
  generatedImageMimeType?: string;
}

/** 解析后台与辅助请求在 extra_metadata_json 中携带的结构化用途与结果。 */
export function parseActivityPurposeDetail(
  log: Pick<ActivityLog, 'extra_metadata_json'>,
  raw = parseActivityExtraMetadata(log.extra_metadata_json),
): ActivityPurposeDetail | null {
  if (!raw) return null;
  const str = (key: string) => {
    const value = raw[key];
    return typeof value === 'string' ? value.trim() || undefined : undefined;
  };
  const num = (key: string) => {
    const value = raw[key];
    return typeof value === 'number' && Number.isFinite(value) ? value : undefined;
  };

  const detail: ActivityPurposeDetail = {
    subtype: str('purpose_subtype'),
    promptOptimizeOperationId: str('prompt_optimize_operation_id'),
    promptPredictionOperationId: str('prompt_prediction_operation_id'),
    titleGenerationOperationId: str('title_generation_operation_id'),
    pendingTool: str('pending_tool'),
    pendingTarget: str('pending_target'),
    stepNumber: num('step_number'),
    stepTitle: str('step_title'),
    searchQuery: str('search_query'),
    generatedTitle: str('generated_title'),
    verdict: str('verdict'),
    severity: num('severity'),
    confidence: num('confidence'),
    reason: str('reason'),
    isSecondReview: raw.is_second_review === true ? true : undefined,
    parentSessionId: str('parent_session_id'),
    subagentTask: str('subagent_task'),
    subagentTypeName: str('subagent_type_name'),
    subagentRole: str('subagent_role'),
    subagentRoleBucket: str('subagent_role_bucket'),
    subagentPolicyMatch: str('subagent_policy_match'),
    policyGuardianFallback: raw.policy_guardian_fallback === true ? true : undefined,
    policyGuardianFallbackFrom: str('policy_guardian_fallback_from'),
    policyGuardianFallbackReason: str('policy_guardian_fallback_reason'),
    compressionBeforeTokens: num('compression_before_tokens'),
    compressionAfterTokens: num('compression_after_tokens'),
    compressionSummaryTokens: num('compression_summary_tokens'),
    compressionSavedTokens: num('compression_saved_tokens'),
    compressionJustHappened: raw.compression_just_happened === true ? true : undefined,
    compressionBeforeEstimated: raw.compression_before_estimated === true ? true : undefined,
    compressionTaskLogId: str('compression_task_log_id'),
    imageMode: str('image_mode'),
    imageAspectRatio: str('image_aspect_ratio'),
    generatedImageCount: num('generated_image_count'),
    generatedImageMimeType: str('generated_image_mime_type'),
  };
  const hasAny = Object.values(detail).some((v) => v !== undefined);
  return hasAny ? detail : null;
}
