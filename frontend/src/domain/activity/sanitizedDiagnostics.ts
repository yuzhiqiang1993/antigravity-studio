import type { ActivityLog } from '../../types';
import { parseModelIdentity, type ParsedGenerationUsage } from '../topology/modelIdentity.ts';

const SAFE_RESPONSE_ID_RE = /^[A-Za-z0-9._:-]{1,128}$/;
const SAFE_ENUM_RE = /^[A-Za-z0-9_.-]{1,64}$/;
const KNOWN_CLIENT_SOURCES = new Set(['ide', 'cli', 'standalone', 'vscode', 'app', 'extension']);
const KNOWN_RETRY_REASONS = new Set([
  'historical_media',
  'thought_signature',
  'unsupported_parameters',
  'tool_correction',
]);
const KNOWN_RESET_REASONS = new Set([
  'rewind',
  'history_reset',
  'system_shift',
  'update_limit',
  'capability_changed',
]);

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function isSafeNonNegInt(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function isFiniteNonNeg(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}

function sanitizeSafeToken(raw: unknown, maxLen = 128): string | undefined {
  if (typeof raw !== 'string') return undefined;
  const cleaned = raw.replace(/[\u0000-\u001f\u007f]+/g, ' ').replace(/\s+/g, ' ').trim();
  if (!cleaned) return undefined;
  if (/https?:\/\/|bearer\s+|sk-[A-Za-z0-9]{12,}|AIza[A-Za-z0-9_-]{20,}/i.test(cleaned)) {
    return '[redacted]';
  }
  return cleaned.length > maxLen ? `${cleaned.slice(0, maxLen)}…` : cleaned;
}

function sanitizeSafeEnum(raw: unknown): string | undefined {
  if (typeof raw !== 'string') return undefined;
  const trimmed = raw.trim();
  return SAFE_ENUM_RE.test(trimmed) ? trimmed : undefined;
}

/** 仅保留规范端点类型，剥离 query/fragment 与任意自定义路径段。 */
export function sanitizeActivityPathKind(rawPath: string | null | undefined): string {
  const withoutQuery = String(rawPath ?? '').split(/[?#]/, 1)[0].trim();
  if (!withoutQuery) return 'unknown';
  const normalized = withoutQuery.replace(/\/{2,}/g, '/');
  switch (normalized) {
    case '/v1/chat/completions':
    case '/v1/responses':
    case '/v1/messages':
    case '/v1/models':
    case '/v1beta/models':
    case '/v1internal:generateContent':
    case '/v1internal:streamGenerateContent':
    case '/v1internal:fetchAvailableModels':
    case '/studio/session-title':
    case '/studio/prompt-optimize':
      return normalized;
  }
  const geminiMatch = /^\/(v1beta|v1)\/models\/[^/]+:(generateContent|streamGenerateContent)$/.exec(normalized);
  if (geminiMatch) {
    return `/${geminiMatch[1]}/models/:model:${geminiMatch[2]}`;
  }
  if (normalized.startsWith('/v1internal:')) {
    const action = normalized.slice('/v1internal:'.length);
    return SAFE_ENUM_RE.test(action) ? `/v1internal:${action}` : '/v1internal:<redacted>';
  }
  const firstSegment = normalized.split('/').filter(Boolean)[0];
  return firstSegment && SAFE_ENUM_RE.test(firstSegment) ? `/${firstSegment}/<redacted>` : 'custom';
}

/** 脱敏错误摘要：剥离凭据、邮箱、URL 查询串与本机绝对路径，避免外发隐私。 */
export function sanitizeErrorSummary(raw: string | null | undefined): string | undefined {
  if (!raw) return undefined;
  let text = String(raw).replace(/[\u0000-\u001f\u007f]+/g, ' ').replace(/\s+/g, ' ').trim();
  if (!text) return undefined;
  text = text
    .replace(/\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]+/gi, '$1 [REDACTED]')
    .replace(/\b(?:sk-[A-Za-z0-9_-]{12,}|AIza[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{16,}|xox[baprs]-[A-Za-z0-9-]{10,})\b/g, '[REDACTED_KEY]')
    .replace(/\b(authorization|x-api-key|api[_-]?key|access[_-]?token|refresh[_-]?token|token)\s*[:=]\s*[^\s,;'"&]+/gi, '$1=[REDACTED]')
    .replace(/(https?:\/\/[^/\s?#]+)(\/[^\s?#]*)?(\?[^\s#]*)?(#[^\s]*)?/gi, (_m, origin: string, path: string | undefined, query: string | undefined) => {
      return `${origin}${path ? '/<path>' : ''}${query ? '?<redacted>' : ''}`;
    })
    .replace(/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/g, '[REDACTED_EMAIL]')
    .replace(/(?:\/(?:Users|home|var|tmp|private|etc|opt)\/[^\s'",;)]+|[A-Za-z]:\\[^\s'",;)]+)/g, '[REDACTED_PATH]')
    .trim();
  return text.length > 240 ? `${text.slice(0, 240)}…` : text;
}

function parseExtraObject(raw?: string | null): Record<string, unknown> | null {
  if (!raw) return null;
  try {
    const parsed: unknown = JSON.parse(raw);
    return isRecord(parsed) ? parsed : null;
  } catch {
    return null;
  }
}

function sanitizeGenerations(generations: ParsedGenerationUsage[] | undefined): Record<string, unknown>[] | undefined {
  if (!Array.isArray(generations) || generations.length === 0) return undefined;
  const rows: Record<string, unknown>[] = [];
  for (const g of generations) {
    if (!g || typeof g !== 'object') continue;
    rows.push({
      ...(sanitizeSafeEnum(g.service_tier) ? { service_tier: sanitizeSafeEnum(g.service_tier) } : {}),
      input: isFiniteNonNeg(g.input) ? g.input : 0,
      output: isFiniteNonNeg(g.output) ? g.output : 0,
      cache_read: isFiniteNonNeg(g.cache_read) ? g.cache_read : 0,
      cache_write: isFiniteNonNeg(g.cache_write) ? g.cache_write : 0,
      reasoning: isFiniteNonNeg(g.reasoning) ? g.reasoning : 0,
      cache_reported: Boolean(g.cache_reported),
      reported: Boolean(g.reported),
      complete: Boolean(g.complete),
    });
  }
  return rows.length > 0 ? rows : undefined;
}

function sanitizeByokDiagnostics(raw: unknown): Record<string, unknown> | undefined {
  if (!isRecord(raw) || !isSafeNonNegInt(raw.post_attempts) || raw.post_attempts === 0) return undefined;
  const out: Record<string, unknown> = {
    post_attempts: raw.post_attempts,
    generations: isSafeNonNegInt(raw.generations) ? raw.generations : 0,
    usage_reports: isSafeNonNegInt(raw.usage_reports) ? raw.usage_reports : 0,
  };
  if (Array.isArray(raw.retry_reasons)) {
    const reasons = raw.retry_reasons.filter((r): r is string => typeof r === 'string' && KNOWN_RETRY_REASONS.has(r));
    if (reasons.length > 0) out.retry_reasons = reasons;
  }
  if (isRecord(raw.prefix)) {
    const p = raw.prefix;
    const prefix: Record<string, unknown> = {};
    for (const key of [
      'first', 'mode_changed', 'system_changed', 'tools_changed',
      'tool_declarations_changed', 'tool_permissions_changed', 'shortened',
    ] as const) {
      if (typeof p[key] === 'boolean') prefix[key] = p[key];
    }
    if (isSafeNonNegInt(p.matched)) prefix.matched = p.matched;
    if (isSafeNonNegInt(p.compared)) prefix.compared = p.compared;
    if (typeof p.reset_reason === 'string' && KNOWN_RESET_REASONS.has(p.reset_reason)) {
      prefix.reset_reason = p.reset_reason;
    }
    if (Object.keys(prefix).length > 0) out.prefix = prefix;
  }
  return out;
}

function sanitizedCacheHitRatePct(log: ActivityLog, generations: ParsedGenerationUsage[] | undefined): number | null {
  if (Array.isArray(generations) && generations.length > 0) {
    let read = 0;
    let denom = 0;
    for (const g of generations) {
      if (!g || g.cache_reported !== true) continue;
      if (!isFiniteNonNeg(g.input) || !isFiniteNonNeg(g.cache_read)) continue;
      const write = isFiniteNonNeg(g.cache_write) ? g.cache_write : 0;
      read += g.cache_read;
      denom += g.input + g.cache_read + write;
    }
    return denom > 0 ? Number(((read / denom) * 100).toFixed(1)) : null;
  }
  if (!isFiniteNonNeg(log.input_tokens) || !isFiniteNonNeg(log.cache_read_tokens)) return null;
  const write = isFiniteNonNeg(log.cache_write_tokens) ? log.cache_write_tokens : 0;
  const denom = log.input_tokens + log.cache_read_tokens + write;
  return denom > 0 ? Number(((log.cache_read_tokens / denom) * 100).toFixed(1)) : null;
}

/**
 * 构造可安全分享的脱敏诊断 JSON：
 * 严格白名单字段，不包含报文体、凭据、邮箱、会话标题、本地路径、工具参数或供应商私名。
 */
export function buildSanitizedActivityDiagnostics(log: ActivityLog): string {
  const identity = parseModelIdentity(log.model_identity_json);
  const extra = parseExtraObject(log.extra_metadata_json);
  const rawSource = String(log.client_source ?? '').trim().toLowerCase();
  const clientSource = KNOWN_CLIENT_SOURCES.has(rawSource) ? rawSource : (rawSource ? 'other' : 'unknown');
  const rawRespID = typeof extra?.response_id === 'string' ? extra.response_id.trim() : '';
  const upstreamResponseID = SAFE_RESPONSE_ID_RE.test(rawRespID) ? rawRespID : undefined;
  const method = sanitizeSafeEnum(log.method) ?? 'POST';

  const doc: Record<string, unknown> = {
    schema: 'antigravity-studio/sanitized-activity-diagnostic/v1',
    ...(Number.isFinite(log.timestamp) && log.timestamp > 0 ? { timestamp: new Date(log.timestamp).toISOString() } : {}),
    protocol_route: {
      method,
      path_kind: sanitizeActivityPathKind(log.path),
      client_source: clientSource,
      is_official: Boolean(log.is_official_passthrough),
      is_relayed: Boolean(log.is_relayed),
      is_subagent: Boolean(log.is_subagent),
      ...(sanitizeSafeEnum(log.routing_strategy) ? { routing_strategy: sanitizeSafeEnum(log.routing_strategy) } : {}),
    },
    model: {
      ...(sanitizeSafeToken(identity?.requested_model_id ?? log.model_id) ? { requested: sanitizeSafeToken(identity?.requested_model_id ?? log.model_id) } : {}),
      ...(sanitizeSafeToken(identity?.provider_model_id) ? { provider_model: sanitizeSafeToken(identity?.provider_model_id) } : {}),
      ...(sanitizeSafeToken(identity?.upstream_model_id) ? { upstream_model: sanitizeSafeToken(identity?.upstream_model_id) } : {}),
      ...(sanitizeSafeToken(identity?.response_model_id) ? { response_model: sanitizeSafeToken(identity?.response_model_id) } : {}),
      ...(sanitizeSafeEnum(identity?.reasoning_profile?.level) ? { reasoning_level: sanitizeSafeEnum(identity?.reasoning_profile?.level) } : {}),
      ...(sanitizeSafeEnum(identity?.requested_service_tier) ? { requested_service_tier: sanitizeSafeEnum(identity?.requested_service_tier) } : {}),
      ...(sanitizeSafeEnum(identity?.response_service_tier) ? { response_service_tier: sanitizeSafeEnum(identity?.response_service_tier) } : {}),
    },
    status: {
      http_status: log.status_code ?? 0,
      retry_count: isSafeNonNegInt(log.retry_count) ? log.retry_count : 0,
      ...(sanitizeSafeEnum(log.error_source) ? { error_source: sanitizeSafeEnum(log.error_source) } : {}),
      ...(sanitizeSafeEnum(extra?.failure_kind) ? { failure_kind: sanitizeSafeEnum(extra?.failure_kind) } : {}),
      ...(sanitizeErrorSummary(log.error_message) ? { error_summary: sanitizeErrorSummary(log.error_message) } : {}),
    },
    timing: {
      duration_ms: isFiniteNonNeg(log.duration_ms) ? log.duration_ms : 0,
      ...(isFiniteNonNeg(log.first_token_ms) ? { first_token_ms: log.first_token_ms } : {}),
      ...(isFiniteNonNeg(log.generation_duration_ms) ? { generation_duration_ms: log.generation_duration_ms } : {}),
      ...(isFiniteNonNeg(log.tokens_per_second) ? { tokens_per_second: Number(log.tokens_per_second.toFixed(2)) } : {}),
      ...(isSafeNonNegInt(log.speed_metrics_version) ? { speed_metrics_version: log.speed_metrics_version } : {}),
      ...(sanitizeSafeEnum(log.speed_unmeasurable_reason) ? { speed_unmeasurable_reason: sanitizeSafeEnum(log.speed_unmeasurable_reason) } : {}),
    },
    usage: {
      ...(log.input_tokens != null ? { input_tokens: log.input_tokens } : {}),
      ...(log.output_tokens != null ? { output_tokens: log.output_tokens } : {}),
      ...(log.cache_read_tokens != null ? { cache_read_tokens: log.cache_read_tokens } : {}),
      ...(log.cache_write_tokens != null ? { cache_write_tokens: log.cache_write_tokens } : {}),
      ...(log.reasoning_tokens != null ? { reasoning_tokens: log.reasoning_tokens } : {}),
      ...(log.unattributed_tokens != null ? { unattributed_tokens: log.unattributed_tokens } : {}),
      ...(log.total_tokens != null ? { total_tokens: log.total_tokens } : {}),
      cache_hit_rate_pct: sanitizedCacheHitRatePct(log, identity?.generations),
      ...(typeof extra?.usage_complete === 'boolean' ? { usage_complete: extra.usage_complete } : {}),
      ...(sanitizeGenerations(identity?.generations) ? { generations: sanitizeGenerations(identity?.generations) } : {}),
    },
  };

  const byokDiag = sanitizeByokDiagnostics(extra?.byok_diagnostics);
  if (byokDiag) doc.byok_diagnostics = byokDiag;
  if (upstreamResponseID) doc.upstream_response_id = upstreamResponseID;

  return JSON.stringify(doc, null, 2);
}
