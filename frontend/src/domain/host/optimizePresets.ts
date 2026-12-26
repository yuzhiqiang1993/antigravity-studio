import { localizedField } from '../../i18n/language.ts';
import { dictionaryFor } from '../../i18n/lookup.ts';
import type { I18nKey } from '../../i18n/types.ts';
import {
  PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES,
  normalizeOptimizeCustomPrompt,
} from './cdpLogic.ts';

export type OptimizePresetId = 'minimal' | 'engineering' | 'bugfix' | 'review' | 'ui' | 'writing';

export interface OptimizePresetSpec {
  id: OptimizePresetId;
  labelKey: I18nKey;
  instructionZh: string;
  instructionEn: string;
}

/** 与 Go 侧 pkg/model/prompt_optimize_presets.go 保持同源的通用默认改写偏好。 */
export const DEFAULT_OPTIMIZE_PROMPT_ZH = '保留原意，删掉废话，把意思说清楚。简单需求直接改写成一两句，要求多就分点列出来，不要自己加戏扩需求。';
export const DEFAULT_OPTIMIZE_PROMPT_EN = 'General clarity: preserve the original intent and key requirements, trim filler, and tighten structure; keep short drafts to 1-2 direct sentences, list multiple requirements cleanly, and avoid inventing extra scope.';

export function resolveDefaultOptimizePrompt(language: string): string {
  return localizedField(language, { zh: DEFAULT_OPTIMIZE_PROMPT_ZH, en: DEFAULT_OPTIMIZE_PROMPT_EN });
}

/** 判断文本是否为空或与内置通用默认提示词完全一致（中英任意一版均视为默认态）。 */
export function isDefaultOptimizePromptText(text: string): boolean {
  const normalized = normalizeOptimizeCustomPrompt(text);
  return normalized === ''
    || normalized === DEFAULT_OPTIMIZE_PROMPT_ZH
    || normalized === DEFAULT_OPTIMIZE_PROMPT_EN;
}

/** 将已保存配置转换为设置弹窗输入框展示值：未自定义时直接展示通用默认提示词。 */
export function resolveEditableOptimizePrompt(savedPrompt: string | undefined, language: string): string {
  const normalized = normalizeOptimizeCustomPrompt(savedPrompt);
  return normalized === '' ? resolveDefaultOptimizePrompt(language) : normalized;
}

/** 保存时将空串或与默认提示词一致的文本归一化为空串，保证未自定义态不污染配置且自动跟随语言切换。 */
export function serializeOptimizePromptForSave(draftPrompt: string): string {
  const normalized = normalizeOptimizeCustomPrompt(draftPrompt);
  return isDefaultOptimizePromptText(normalized) ? '' : normalized;
}

/** 与 Go 侧 pkg/model/prompt_optimize_presets.go 保持同源的 6 套高频场景改写偏好。 */
export const OPTIMIZE_SCENE_PRESETS: readonly OptimizePresetSpec[] = [
  {
    id: 'minimal',
    labelKey: 'composerHudOptimizePresetMinimal',
    instructionZh: '越短越好，一两句话能说清就别分点。去掉背景铺垫，只留要做什么和做成什么样。',
    instructionEn: 'Keep it brief: use 1-3 direct sentences instead of bullets whenever possible; skip background and keep only goal, scope, and expected result.',
  },
  {
    id: 'engineering',
    labelKey: 'composerHudOptimizePresetEngineering',
    instructionZh: '改代码前先定好边界，优先复用现有实现，别顺手改无关代码，改完记得验证。',
    instructionEn: 'When code changes are requested, state the goal and boundaries clearly; prefer reusing existing code without unrelated refactors and verify changes afterward.',
  },
  {
    id: 'bugfix',
    labelKey: 'composerHudOptimizePresetBugfix',
    instructionZh: '查报错或修 Bug 时，先找真正原因再做最小改动，别靠兜底把错吞掉，最后写清楚怎么复现和验证。',
    instructionEn: 'For errors or bug fixes, require identifying the root cause before applying a minimal fix; forbid silent fallbacks that mask failures, and ask for verification.',
  },
  {
    id: 'review',
    labelKey: 'composerHudOptimizePresetReview',
    instructionZh: '明确写清楚只看代码不动手。重点挑逻辑错误、边界坑和性能问题，标出具体文件位置并给改法，别说客套话。',
    instructionEn: 'Explicitly keep the task read-only (no code edits); focus on correctness, edge-case risks, and performance issues with exact file references and actionable suggestions.',
  },
  {
    id: 'ui',
    labelKey: 'composerHudOptimizePresetUi',
    instructionZh: '改界面时把重点放在排版层级、对齐和交互反馈上，提醒兼顾深浅色主题和不同屏幕宽度，优先沿用现有组件和样式。',
    instructionEn: 'For UI changes, focus on visual hierarchy, alignment, and interactive states; require light/dark theme parity, responsive widths, and existing components/tokens.',
  },
  {
    id: 'writing',
    labelKey: 'composerHudOptimizePresetWriting',
    instructionZh: '写文档或文案时直接说结论，语气平实点，少用空词和客服腔，拿具体事实说话。',
    instructionEn: 'For docs or copy, lead with conclusions in plain, restrained language; avoid fluff or customer-support tone and ground points in concrete facts.',
  },
];

export function resolveOptimizePresetLabel(preset: OptimizePresetSpec, language: string): string {
  return dictionaryFor(language)[preset.labelKey];
}

export function resolveOptimizePresetInstruction(preset: OptimizePresetSpec, language: string): string {
  return localizedField(language, { zh: preset.instructionZh, en: preset.instructionEn });
}

/** 判断某条场景预设是否已存在于当前自定义改写指令文本中（兼容中英文切换）。 */
export function isOptimizePresetActive(currentText: string, preset: OptimizePresetSpec): boolean {
  const lines = currentText.replace(/\r\n?/g, '\n').split('\n').map((ln) => ln.trim()).filter(Boolean);
  return lines.includes(preset.instructionZh) || lines.includes(preset.instructionEn);
}

/** 在文本框草稿中组合追加或取消某条场景预设：默认态下点选直接替换默认，全部取消后自动恢复默认提示词。 */
export function toggleOptimizePresetInPrompt(
  currentText: string,
  preset: OptimizePresetSpec,
  language: string,
): string {
  const normalized = currentText.replace(/\r\n?/g, '\n');
  const rawLines = normalized.split('\n');
  if (isOptimizePresetActive(normalized, preset)) {
    const kept = rawLines.filter((ln) => {
      const t = ln.trim();
      return t !== preset.instructionZh && t !== preset.instructionEn;
    });
    const remaining = kept.join('\n').replace(/\n{3,}/g, '\n\n').trim();
    return remaining === '' ? resolveDefaultOptimizePrompt(language) : remaining;
  }
  const addition = resolveOptimizePresetInstruction(preset, language);
  const trimmed = normalized.trim();
  const next = trimmed === '' || isDefaultOptimizePromptText(trimmed)
    ? addition
    : `${trimmed}\n${addition}`;
  if (Array.from(next).length > PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES) {
    return normalized;
  }
  return next;
}
