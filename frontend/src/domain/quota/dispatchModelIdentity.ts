import {
  CONTEXT_WINDOW_SUFFIX_RE,
  REASONING_LEVEL_SUFFIXES,
} from '../model/grouping.ts';

export const DISPLAY_LEVEL_TOKENS = [
  'thinking',
  'adaptive',
  'x-high',
  'x_high',
  'xhigh',
  'medium',
  'auto',
  'custom',
  'default',
  'high',
  'max',
  'low',
  'off',
  'minimal',
] as const;

export function normalizeModelId(raw: string): string {
  const trimmed = String(raw ?? '').trim();
  if (!trimmed) return '';
  return trimmed.startsWith('models/') ? trimmed.slice('models/'.length) : trimmed;
}

export function isPlaceholderModelId(raw: string): boolean {
  return normalizeModelId(raw).toUpperCase().startsWith('MODEL_PLACEHOLDER_');
}

export function isInternalOrAuxModelId(raw: string): boolean {
  const lower = normalizeModelId(raw).toLowerCase();
  if (!lower) return true;
  if (
    lower.startsWith('tab_') ||
    lower.startsWith('chat_') ||
    lower.startsWith('internal_') ||
    lower.startsWith('byok-') ||
    lower.startsWith('variant-') ||
    lower.startsWith('binding-') ||
    lower.startsWith('catalog-') ||
    lower.startsWith('runtime-') ||
    lower.startsWith('checkpointer') ||
    lower.startsWith('summarizer')
  ) {
    return true;
  }
  return false;
}

/** 识别仅用于后端路由/ModelGarden 的内部底层别名（如 model_openai_gpt_oss_120b_medium）。 */
export function isRawProviderAliasId(raw: string): boolean {
  const lower = normalizeModelId(raw).toLowerCase();
  return /^model_(?:google|openai|anthropic)_/.test(lower);
}

export function isImageGenerationModel(rawId: string, displayName: string): boolean {
  const lowerId = normalizeModelId(rawId).toLowerCase();
  const lowerName = String(displayName ?? '').toLowerCase();
  return (
    lowerId.includes('-image') ||
    lowerId.endsWith('_image') ||
    lowerId.includes('imagen') ||
    /\bimage\b/.test(lowerName)
  );
}

/** 在多候选 ID 中优先挑选面向用户的主规范 ID（跳过占位符与 model_<provider>_* 内部别名）。 */
export function pickPreferredModelId(candidates: Array<string | undefined | null>): string {
  let rawAliasFallback = '';
  for (const cand of candidates) {
    const trimmed = String(cand ?? '').trim();
    if (!trimmed || isPlaceholderModelId(trimmed) || isInternalOrAuxModelId(trimmed)) {
      continue;
    }
    if (!isRawProviderAliasId(trimmed)) {
      return trimmed;
    }
    if (!rawAliasFallback) {
      rawAliasFallback = trimmed;
    }
  }
  return rawAliasFallback;
}

/**
 * 1:1 对齐后端 `model.ModelSeriesKey`：
 * 去除 `models/`、`[128k]`、尾部 `@default` 等标签，转小写，并循环剥离 `-disabled`、`-tiered` 与推理档位尾缀。
 */
export function modelSeriesKey(raw: string): string {
  const normalized = normalizeModelId(raw);
  if (!normalized) return '';
  let cur = normalized.replace(CONTEXT_WINDOW_SUFFIX_RE, '').trim().toLowerCase();
  if (!cur) return '';
  const at = cur.lastIndexOf('@');
  if (at > 0 && !cur.slice(at).includes('/')) {
    const beforeAt = cur.slice(0, at).trim();
    if (beforeAt) cur = beforeAt;
  }

  for (; ;) {
    let next = cur;
    if (next.endsWith('-disabled') && next.length > '-disabled'.length) {
      next = next.slice(0, -'-disabled'.length);
    }
    if (next.endsWith('-tiered') && next.length > '-tiered'.length) {
      next = next.slice(0, -'-tiered'.length);
    }
    for (const suffix of REASONING_LEVEL_SUFFIXES) {
      if (next.endsWith(suffix) && next.length > suffix.length) {
        next = next.slice(0, -suffix.length);
        break;
      }
    }
    if (next === cur) {
      return cur;
    }
    cur = next;
  }
}

/** 剥离展示名尾随的推理档位标注（如 "Gemini 4 Carbon (High)" -> "Gemini 4 Carbon"）。 */
export function cleanSeriesDisplayName(displayName: string, fallbackKey: string): string {
  let text = String(displayName ?? '').trim();
  if (!text) return fallbackKey;

  for (; ;) {
    const lower = text.toLowerCase();
    let changed = false;
    for (const token of DISPLAY_LEVEL_TOKENS) {
      const parenIdx = lower.lastIndexOf(`(${token}`);
      if (parenIdx >= 0 && lower.endsWith(')')) {
        text = text.slice(0, parenIdx).trim();
        changed = true;
        break;
      }
      if (lower.endsWith(` ${token}`)) {
        text = text.slice(0, -(token.length + 1)).trim();
        changed = true;
        break;
      }
    }
    if (!changed) break;
  }
  return text || fallbackKey;
}

export function inferModelFamily(seriesKey: string, providerHint?: string | null): 'claude' | 'gemini' | 'other' {
  const lower = `${seriesKey} ${providerHint ?? ''}`.toLowerCase();
  if (
    lower.includes('claude') ||
    lower.includes('anthropic') ||
    lower.includes('sonnet') ||
    lower.includes('opus') ||
    lower.includes('haiku')
  ) {
    return 'claude';
  }
  if (
    lower.includes('gemini') ||
    lower.includes('gemma') ||
    lower.includes('gecko') ||
    lower.includes('google') ||
    lower.includes('vertex')
  ) {
    return 'gemini';
  }
  return 'other';
}
