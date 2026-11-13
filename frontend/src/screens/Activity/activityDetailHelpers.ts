import type { ActivityLog, ActivityPayload } from '../../types';
import { DEFAULT_GATEWAY_PORT } from '../../utils/gatewayPort';

/** 超长报文渲染保护阈值（1:1 对齐 CMP ActivityDetailPayloadBlocks 的 MAX_SAFE_RENDER_CHARS）。 */
export const MAX_SAFE_RENDER_CHARS = 24_000;

/** cURL 中请求体命令行长度上限：超过则改用 --data @-（避免命令行过长）。 */
export const MAX_INLINE_BODY_CHARS = 2000;

/** error_source 语义中文化（1:1 对齐 CMP ErrorSource 的展示口径）。 */
export const ERROR_SOURCE_LABELS: Record<string, string> = {
  UPSTREAM_RESPONSE: '上游响应错误',
  UPSTREAM_TRANSPORT: '上游网络传输错误',
  UPSTREAM_PROTOCOL: '上游协议错误',
  STUDIO_ADAPTER: 'Studio 协议适配错误',
  STUDIO_PROXY: 'Studio 代理错误',
  REQUEST_CANCELLED: '客户端取消',
  DOWNSTREAM_TRANSPORT: '客户端网络传输错误',
  TRANSPORT: '网络传输错误',
  PROTOCOL: '协议解析错误',
  TIMEOUT: '请求超时',
};

/** error_source 到 i18n key 的映射（值缺失时回退到中文兜底）。 */
export const ERROR_SOURCE_KEYS: Record<string, string> = {
  UPSTREAM_RESPONSE: 'activityErrorSourceUpstreamResponse',
  UPSTREAM_TRANSPORT: 'activityErrorSourceUpstreamTransport',
  UPSTREAM_PROTOCOL: 'activityErrorSourceUpstreamProtocol',
  STUDIO_ADAPTER: 'activityErrorSourceStudioAdapter',
  STUDIO_PROXY: 'activityErrorSourceStudioProxy',
  REQUEST_CANCELLED: 'activityRequestCancelled',
  DOWNSTREAM_TRANSPORT: 'activityErrorSourceDownstreamTransport',
};

/** 尝试把字符串按 JSON 美化，失败时原样返回。 */
export function tryPrettyJson(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{') && !trimmed.startsWith('[')) return raw;
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return raw;
  }
}

/** cURL 请求头黑名单（1:1 对齐 CMP CurlCommandGenerator 的 skip 集）。 */
export const CURL_SKIP_HEADERS = new Set([
  'content-length',
  'host',
  'authorization',
  'cookie',
  'connection',
  'accept-encoding',
  'proxy-authorization',
]);

export function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`;
}

/**
 * 组装可离线复现的 cURL 命令（1:1 对齐 CMP CurlCommandGenerator）：
 * 本地代理地址 + 原始方法与路径 + 脱敏后的请求头 + 请求体。
 */
export function buildCurlCommand(log: ActivityLog, payload: ActivityPayload | null): string {
  const url = `http://127.0.0.1:${DEFAULT_GATEWAY_PORT}${log.path || ''}`;
  const parts: string[] = [`curl -X ${log.method || 'POST'} ${shellQuote(url)}`];
  parts.push(`-H ${shellQuote('Content-Type: application/json')}`);

  if (payload?.request_headers_json) {
    try {
      const headers = JSON.parse(payload.request_headers_json) as Record<string, unknown>;
      for (const [key, value] of Object.entries(headers)) {
        if (CURL_SKIP_HEADERS.has(key.toLowerCase())) continue;
        const v = typeof value === 'string' ? value : JSON.stringify(value);
        parts.push(`-H ${shellQuote(`${key}: ${v}`)}`);
      }
    } catch {
      /* 头解析失败时跳过，仅保留基础头 */
    }
  }

  const body = payload?.request_body;
  if (body && body.trim() !== '') {
    if (body.length > MAX_INLINE_BODY_CHARS) {
      parts.push(`# 请求体过长（${body.length} 字符），已省略；可用 --data @file.json 从文件注入`);
      parts.push(`--data @-`);
    } else {
      parts.push(`--data-raw ${shellQuote(body)}`);
    }
  }
  return parts.join(' \\\n  ');
}

export const SURFACE_CARD = 'var(--md-sys-color-surface, #FFFFFF)';
export const SURFACE_SUNKEN = 'var(--md-sys-color-surface-container-lowest, #F8FAFC)';
export const OUTLINE = 'var(--md-sys-color-outline-variant, #CBD5E1)';
export const TEXT_PRIMARY = 'var(--studio-text-primary, #0F172A)';
export const TEXT_SECONDARY = 'var(--studio-text-secondary, #334155)';
export const TEXT_TERTIARY = 'var(--studio-text-tertiary, #475569)';

/** 空值用 `—`，其余用千分位（与 CMP `formatTokens` 的缺失语义一致）。 */
export function formatTokens(value?: number | null): string {
  return value == null || value < 0 ? '—' : value.toLocaleString('en-US');
}
