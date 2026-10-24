import type { AppConfig, ActivityLog } from '../../types';
import { readableModelName } from '../../utils/modelDisplayName';
import { parseModelIdentity, resolveLogModelLabel } from '../Overview/types';

type ActivityTokenFields = Pick<ActivityLog,
  'total_tokens' | 'input_tokens' | 'output_tokens' | 'reasoning_tokens' |
  'cache_read_tokens' | 'cache_write_tokens' | 'unattributed_tokens'>;

export function activityModelSubtitle(log: ActivityLog, config: AppConfig | null, en = false): string {
  const identity = parseModelIdentity(log.model_identity_json);
  const modelId = log.model_id || identity?.catalog_model_id || identity?.runtime_model_id ||
    identity?.variant_id || identity?.provider_model_id || identity?.response_model_id || identity?.requested_model_id || '';
  const label = readableModelName(modelId, resolveLogModelLabel(log) || modelId, config).trim();
  const provider = log.provider_name?.trim() || '';
  if (label) return log.is_official_passthrough || (log.status_code === 0 && !provider)
    ? label : `${provider || (en ? 'Unknown provider' : '未知服务商')} / ${label}`;
  return log.is_official_passthrough ? (en ? 'Official' : '官方直连') : provider;
}

export function activityResponseModel(log: ActivityLog): string {
  const identity = parseModelIdentity(log.model_identity_json);
  return typeof identity?.response_model_id === 'string' ? identity.response_model_id.trim() : '';
}

export function activityRoutingReason(log: ActivityLog): string {
  if (!log.extra_metadata_json) return '';
  try {
    const reason = JSON.parse(log.extra_metadata_json)?.decision_reason;
    return typeof reason === 'string' ? reason.trim() : '';
  } catch {
    return '';
  }
}

export function activityTimeParts(timestamp: number): { time: string; millis: string } {
  if (!Number.isFinite(timestamp) || timestamp <= 0) return { time: '-', millis: '' };
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return { time: '-', millis: '' };
  const pad = (value: number, length = 2) => String(value).padStart(length, '0');
  return {
    time: `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`,
    millis: `.${pad(date.getMilliseconds(), 3)}`,
  };
}

export function activityDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '0 ms';
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${Math.round(ms / 100) / 10} s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.floor(ms % 60_000 / 1000);
  return seconds ? `${minutes}m ${seconds}s` : `${minutes}m`;
}

export function activityTotalTokens(log: ActivityTokenFields): number | null {
  if (log.total_tokens != null && log.total_tokens >= 0) return log.total_tokens;
  const parts = [log.input_tokens, log.output_tokens, log.reasoning_tokens,
    log.cache_read_tokens, log.cache_write_tokens, log.unattributed_tokens]
    .filter((value): value is number => value != null && Number.isFinite(value) && value >= 0);
  return parts.length ? parts.reduce((sum, value) => sum + value, 0) : null;
}

export function activityTokenLabel(total: number): string {
  return total < 1000 ? String(total) : `${Math.round(total / 100) / 10}k`;
}

export function activityTokenTooltip(log: ActivityTokenFields, total: number, en = false): string {
  const value = (count: number | null) => count == null || count < 0 ? '—' : count.toLocaleString('en-US');
  const items = [
    `${en ? 'Input' : '输入'}: ${value(log.input_tokens)}`,
    `${en ? 'Output' : '输出'}: ${value(log.output_tokens)}`,
    `${en ? 'Reasoning' : '思考'}: ${value(log.reasoning_tokens)}`,
    `${en ? 'Cache read' : '缓存读取'}: ${value(log.cache_read_tokens)}`,
  ];
  if (log.cache_write_tokens != null) items.push(`${en ? 'Cache write' : '缓存写入'}: ${value(log.cache_write_tokens)}`);
  if (log.unattributed_tokens != null) items.push(`${en ? 'Unattributed' : '未归因'}: ${value(log.unattributed_tokens)}`);
  const input = log.input_tokens;
  const read = log.cache_read_tokens;
  const write = log.cache_write_tokens ?? 0;
  if (input != null && input >= 0 && read != null && read >= 0 && write >= 0 && input + read + write > 0) {
    const ratio = read / (input + read + write) * 100;
    items.push(`${en ? 'Cache hit' : '缓存命中率'}: ${Math.round(ratio * 10) / 10}%`);
  }
  items.push(`${en ? 'Total' : '总计'}: ${total.toLocaleString('en-US')}`);
  return items.join('\n');
}

export function activityCost(log: ActivityLog, en = false): { label: string; tooltip: string } | null {
  if (!log.extra_metadata_json) return null;
  try {
    const extra = JSON.parse(log.extra_metadata_json);
    if (!extra?.pricing_matched || !Number.isFinite(extra.cost_usd) || extra.cost_usd <= 0) return null;
    const lower = extra.cost_lower_bound === true;
    const rounded = lower ? Math.floor(extra.cost_usd * 1000) / 1000 : Math.round(extra.cost_usd * 1000) / 1000;
    const label = rounded === 0 ? '<$0.001' : `${lower ? '≥' : '≈'}$${rounded.toFixed(3)}`;
    const tooltip = [
      en ? 'Estimated from the local price catalog; not an actual bill.' : '按本地价格目录估算，不代表实际账单。',
      ...(lower ? [en ? 'Only known costs are included.' : '仅展示已知费用下限。'] : []),
    ].join('\n');
    return { label, tooltip };
  } catch {
    return null;
  }
}
