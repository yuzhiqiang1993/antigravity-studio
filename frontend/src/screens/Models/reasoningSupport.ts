import type { ReasoningLevel } from './types';

/**
 * 推理映射协议支持层（1:1 对齐 CMP `ReasoningMappingSupport`）。
 *
 * `levels` 严格使用 `{ "low": { "kind": "effort", "value": "low" } }` 形式。
 */

const LEVEL_KEYS: Record<ReasoningLevel, string> = {
  OFF: 'off',
  LOW: 'low',
  MEDIUM: 'medium',
  HIGH: 'high',
  X_HIGH: 'x_high',
  MAX: 'max',
  ADAPTIVE: 'adaptive',
  AUTO: 'auto',
};

/** 档位在协议中实际下发的取值（X_HIGH 下发 xhigh）。 */
function protocolValue(level: ReasoningLevel): string {
  return level === 'X_HIGH' ? 'xhigh' : LEVEL_KEYS[level];
}

/** Anthropic 各档位对应的思考预算。 */
function anthropicBudget(level: ReasoningLevel): number {
  switch (level) {
    case 'LOW':
      return 1_024;
    case 'MEDIUM':
      return 4_096;
    case 'HIGH':
      return 8_192;
    case 'X_HIGH':
      return 16_384;
    case 'MAX':
      return 32_768;
    default:
      return 1_024;
  }
}

/** 档位 key → 枚举。 */
export function levelFromKey(key: string): ReasoningLevel | null {
  const hit = (Object.keys(LEVEL_KEYS) as ReasoningLevel[]).find((level) => LEVEL_KEYS[level] === key);
  return hit ?? null;
}

/** 枚举 → 档位 key。 */
export function levelToKey(level: ReasoningLevel): string {
  return LEVEL_KEYS[level];
}

/** 档位展示标签（1:1 对齐 CMP `ReasoningLevel.label`）。 */
export function levelLabel(level: ReasoningLevel): string {
  switch (level) {
    case 'OFF':
      return 'Off';
    case 'LOW':
      return 'Low';
    case 'MEDIUM':
      return 'Medium';
    case 'HIGH':
      return 'High';
    case 'X_HIGH':
      return 'X-High';
    case 'MAX':
      return 'Max';
    case 'ADAPTIVE':
      return 'Adaptive';
    default:
      return 'Auto';
  }
}

/** 档位标准排序（1:1 对齐 CMP `ReasoningLevel.entries` 顺序）。 */
export const REASONING_LEVEL_ORDER: ReasoningLevel[] = [
  'OFF',
  'LOW',
  'MEDIUM',
  'HIGH',
  'X_HIGH',
  'MAX',
  'ADAPTIVE',
  'AUTO',
];

/** 解析后端下发的 levels JSON 对象（1:1 对齐 CMP `parse`）。 */
export function parseReasoningLevels(
  levels?: Record<string, unknown> | null,
): Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>> {
  const result: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>> = {};
  if (!levels) return result;

  Object.entries(levels).forEach(([rawKey, rawMapping]) => {
    const level = levelFromKey(rawKey);
    if (!level) return;
    if (typeof rawMapping !== 'object' || rawMapping === null) return;
    const mappingObject = rawMapping as Record<string, unknown>;
    const kind = mappingObject.kind;
    if (typeof kind !== 'string' || kind.trim() === '') return;
    result[level] = { kind, value: mappingObject.value };
  });
  return result;
}

/** 序列化档位映射为后端 levels JSON（1:1 对齐 CMP `encode`）。 */
export function encodeReasoningLevels(
  mappings: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>>,
): Record<string, { kind: string; value?: unknown }> {
  const result: Record<string, { kind: string; value?: unknown }> = {};
  (Object.keys(mappings) as ReasoningLevel[]).forEach((level) => {
    const mapping = mappings[level];
    if (!mapping) return;
    const entry: { kind: string; value?: unknown } = { kind: mapping.kind };
    if (mapping.value !== undefined && mapping.value !== null) entry.value = mapping.value;
    result[LEVEL_KEYS[level]] = entry;
  });
  return result;
}

/** 已配置档位列表（1:1 对齐 CMP `configuredLevels`）。 */
export function configuredLevels(
  levels?: Record<string, unknown> | null,
): ReasoningLevel[] {
  return Object.keys(parseReasoningLevels(levels)) as ReasoningLevel[];
}

/** 协议默认可选档位（1:1 对齐 CMP `defaultLevels`）。 */
export function defaultLevels(protocol: string): ReasoningLevel[] {
  switch (protocol) {
    case 'gemini_generate_content':
      return ['LOW', 'MEDIUM', 'HIGH'];
    case 'anthropic_messages':
      return ['LOW', 'MEDIUM', 'HIGH', 'X_HIGH', 'MAX', 'ADAPTIVE'];
    default:
      return ['LOW', 'MEDIUM', 'HIGH', 'X_HIGH', 'MAX'];
  }
}

/** 协议默认档位映射（1:1 对齐 CMP `defaultMapping`）。 */
export function defaultMapping(
  protocol: string,
  level: ReasoningLevel,
): { kind: string; value?: unknown } | null {
  if (protocol === 'gemini_generate_content') {
    if (level === 'OFF') return { kind: 'disabled' };
    if (level === 'AUTO') return null;
    return { kind: 'native_level', value: protocolValue(level) };
  }
  if (protocol === 'anthropic_messages') {
    if (level === 'OFF') return { kind: 'disabled' };
    if (level === 'AUTO') return null;
    if (level === 'ADAPTIVE') return { kind: 'adaptive' };
    return { kind: 'budget_tokens', value: anthropicBudget(level) };
  }
  if (level === 'OFF') return { kind: 'disabled' };
  if (level === 'AUTO') return null;
  return { kind: 'effort', value: protocolValue(level) };
}

/** 映射取值转字符串（1:1 对齐 CMP `mappingValueAsString`）。 */
export function mappingValueAsString(mapping?: { value?: unknown } | null): string | null {
  if (!mapping) return null;
  const value = mapping.value;
  if (typeof value === 'string' && value.trim() !== '') return value;
  if (typeof value === 'number' && Number.isFinite(value)) return String(value);
  return null;
}

/** 映射取值转整数（1:1 对齐 CMP `mappingValueAsInt`）。 */
export function mappingValueAsInt(mapping?: { value?: unknown } | null): number | null {
  if (!mapping) return null;
  const value = mapping.value;
  if (typeof value === 'number' && Number.isInteger(value)) return value;
  if (typeof value === 'string' && /^-?\d+$/.test(value.trim())) return Number.parseInt(value.trim(), 10);
  return null;
}

/** 判定映射在给定协议与输出上限下是否受支持（1:1 对齐 CMP `isSupported`）。 */
export function isMappingSupported(
  protocol: string,
  mapping: { kind: string; value?: unknown },
  outputTokenLimit?: number | null,
): boolean {
  const kind = mapping.kind.toLowerCase();
  if (protocol === 'openai_chat_completions' || protocol === 'openai_responses') {
    if (kind === 'disabled') return true;
    if (kind === 'effort') return mappingValueAsString(mapping) !== null;
    return false;
  }
  if (protocol === 'gemini_generate_content') {
    if (kind === 'disabled') return true;
    if (kind === 'native_level') return mappingValueAsString(mapping) !== null;
    if (kind === 'budget_tokens') {
      const budget = mappingValueAsInt(mapping);
      return budget !== null && budget >= -1;
    }
    return false;
  }
  if (protocol === 'anthropic_messages') {
    if (kind === 'adaptive' || kind === 'disabled') return true;
    if (kind === 'effort') return mappingValueAsString(mapping) !== null;
    if (kind === 'budget_tokens') {
      const budget = mappingValueAsInt(mapping);
      if (budget === null) return false;
      if (budget !== -1 && budget < 1_024) return false;
      if (outputTokenLimit !== undefined && outputTokenLimit !== null && budget >= outputTokenLimit) return false;
      return true;
    }
    return false;
  }
  return false;
}

/** 解析某档位最终生效的映射（1:1 对齐 CMP `resolveMapping`）。 */
export function resolveMapping(
  protocol: string,
  level: ReasoningLevel,
  configured: Partial<Record<ReasoningLevel, { kind: string; value?: unknown }>>,
  outputTokenLimit?: number | null,
): { kind: string; value?: unknown } | null {
  const configuredMapping = configured[level];
  if (configuredMapping && isMappingSupported(protocol, configuredMapping, outputTokenLimit)) {
    return configuredMapping;
  }
  const suggested = defaultMapping(protocol, level);
  return suggested && isMappingSupported(protocol, suggested, outputTokenLimit) ? suggested : null;
}

/** 解析自定义推理参数（1:1 对齐 CMP `customMapping`）。 */
export function customMapping(
  protocol: string,
  value: string,
  outputTokenLimit?: number | null,
): { kind: string; value?: unknown } | null {
  const normalized = value.trim();
  if (!normalized) return null;

  if (protocol === 'openai_chat_completions' || protocol === 'openai_responses') {
    return { kind: 'effort', value: normalized };
  }

  if (/^\d+$/.test(normalized)) {
    const numeric = Number.parseInt(normalized, 10);
    if (numeric < 1_024) return null;
    const mapping = { kind: 'budget_tokens', value: numeric };
    return isMappingSupported(protocol, mapping, outputTokenLimit) ? mapping : null;
  }

  if (protocol === 'anthropic_messages' && normalized.toLowerCase() === 'adaptive') {
    return { kind: 'adaptive' };
  }
  if (protocol === 'gemini_generate_content') {
    return { kind: 'native_level', value: normalized };
  }
  if (protocol === 'anthropic_messages') {
    return { kind: 'effort', value: normalized };
  }
  return null;
}
