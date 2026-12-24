/** 提示词优化跨平台快捷键解析、校验与键帽格式化（与 pkg/model/prompt_optimize_shortcut.go 同源）。 */

export const DEFAULT_OPTIMIZE_SHORTCUT = 'Alt+KeyP';
export const DISABLED_OPTIMIZE_SHORTCUT = 'none';

const PUNCTUATION_CODE_LABELS: Record<string, string> = {
  Minus: '-',
  Equal: '=',
  BracketLeft: '[',
  BracketRight: ']',
  Backslash: '\\',
  Semicolon: ';',
  Quote: "'",
  Comma: ',',
  Period: '.',
  Slash: '/',
  Backquote: '`',
};

const FORBIDDEN_COMBOS = new Set([
  'Mod+KeyC',
  'Mod+KeyV',
  'Mod+KeyX',
  'Mod+KeyA',
  'Mod+KeyZ',
  'Mod+KeyY',
  'Mod+KeyQ',
  'Mod+KeyW',
  'Mod+KeyH',
  'Mod+KeyM',
  'Mod+Shift+KeyZ',
  'Alt+F4',
]);

const SOFT_CONFLICT_COMBOS = new Set([
  'Mod+KeyP',
  'Mod+Shift+KeyP',
  'Mod+KeyS',
  'Mod+KeyF',
  'Mod+KeyK',
  'Mod+KeyL',
  'Mod+Shift+KeyL',
  'Alt+KeyF',
  'Alt+KeyE',
  'Alt+KeyV',
  'Alt+KeyG',
  'Alt+KeyR',
  'Alt+KeyT',
  'Alt+KeyH',
  'Alt+Backslash',
  'Ctrl+Period',
  'Ctrl+Semicolon',
]);

const PURE_MODIFIER_CODES = new Set([
  'ShiftLeft', 'ShiftRight',
  'ControlLeft', 'ControlRight',
  'AltLeft', 'AltRight',
  'MetaLeft', 'MetaRight',
]);

export function detectMacPlatform(): boolean {
  if (typeof navigator === 'undefined') return false;
  const nav = navigator as Navigator & { userAgentData?: { platform?: string } };
  const plat = nav.userAgentData?.platform || navigator.platform || navigator.userAgent || '';
  return /mac/i.test(plat);
}

export function formatShortcutMainCode(code: string): string {
  if (/^Key[A-Z]$/.test(code)) return code.slice(3);
  if (/^Digit[0-9]$/.test(code)) return code.slice(5);
  if (/^F(?:[1-9]|1[0-2])$/.test(code)) return code;
  return PUNCTUATION_CODE_LABELS[code] || '';
}

function isFunctionKeyCode(code: string): boolean {
  return /^F(?:[1-9]|1[0-2])$/.test(code);
}

function parseRawShortcut(raw: string): { canonical: string; forbidden: boolean } | null {
  const parts = raw.split('+');
  if (parts.length === 0 || parts.length > 5) return null;
  let hasMod = false;
  let hasCtrl = false;
  let hasAlt = false;
  let hasShift = false;
  let hasMeta = false;
  let mainCode = '';
  for (const part of parts) {
    const tok = part.trim();
    if (!tok) return null;
    const low = tok.toLowerCase();
    if (low === 'mod' || low === 'cmdorctrl') hasMod = true;
    else if (low === 'ctrl' || low === 'control') hasCtrl = true;
    else if (low === 'alt' || low === 'option' || low === 'opt') hasAlt = true;
    else if (low === 'shift') hasShift = true;
    else if (low === 'meta' || low === 'cmd' || low === 'command' || low === 'super' || low === 'win') hasMeta = true;
    else if (!mainCode && formatShortcutMainCode(tok)) mainCode = tok;
    else return null;
  }
  if (!mainCode) return null;
  if (!isFunctionKeyCode(mainCode) && !hasMod && !hasCtrl && !hasAlt && !hasMeta) return null;
  const ordered: string[] = [];
  if (hasMod) ordered.push('Mod');
  if (hasCtrl) ordered.push('Ctrl');
  if (hasAlt) ordered.push('Alt');
  if (hasShift) ordered.push('Shift');
  if (hasMeta) ordered.push('Meta');
  ordered.push(mainCode);
  const canonical = ordered.join('+');
  return { canonical, forbidden: FORBIDDEN_COMBOS.has(canonical) };
}

/** 归一化配置存储值：默认 Alt+KeyP 与非法值归一为空串，显式关闭归一为 "none"。 */
export function normalizeOptimizeShortcut(raw?: string | null): string {
  if (typeof raw !== 'string') return '';
  const trimmed = raw.trim();
  if (!trimmed) return '';
  const low = trimmed.toLowerCase();
  if (low === DISABLED_OPTIMIZE_SHORTCUT || low === 'off' || low === 'disabled') {
    return DISABLED_OPTIMIZE_SHORTCUT;
  }
  const parsed = parseRawShortcut(trimmed);
  if (!parsed || parsed.forbidden || parsed.canonical === DEFAULT_OPTIMIZE_SHORTCUT) return '';
  return parsed.canonical;
}

/** 返回实际生效的快捷键规范串（空配置回落默认 Alt+KeyP）。 */
export function resolveEffectiveOptimizeShortcut(raw?: string | null): string {
  const normalized = normalizeOptimizeShortcut(raw);
  return normalized === '' ? DEFAULT_OPTIMIZE_SHORTCUT : normalized;
}

/** 判断规范快捷键是否可能与系统或编辑器常见快捷键重叠（软提示，不禁止）。 */
export function hasSoftConflictOptimizeShortcut(raw?: string | null): boolean {
  const effective = resolveEffectiveOptimizeShortcut(raw);
  if (effective === DISABLED_OPTIMIZE_SHORTCUT) return false;
  return SOFT_CONFLICT_COMBOS.has(effective);
}

/** 将规范快捷键格式化为当前操作系统的键帽数组（如 ['⌥', 'P'] 或 ['Alt', 'P']）。 */
export function formatOptimizeShortcutTokens(raw?: string | null, isMac = detectMacPlatform()): string[] {
  const effective = resolveEffectiveOptimizeShortcut(raw);
  if (effective === DISABLED_OPTIMIZE_SHORTCUT) return [];
  const parts = effective.split('+');
  const mainCode = parts[parts.length - 1] || '';
  const mainLabel = formatShortcutMainCode(mainCode);
  if (!mainLabel) return [];
  const mods = new Set(parts.slice(0, -1));
  const useCtrl = mods.has('Ctrl') || (mods.has('Mod') && !isMac);
  const useMeta = mods.has('Meta') || (mods.has('Mod') && isMac);
  const useAlt = mods.has('Alt');
  const useShift = mods.has('Shift');
  const tokens: string[] = [];
  if (isMac) {
    if (useCtrl) tokens.push('⌃');
    if (useAlt) tokens.push('⌥');
    if (useShift) tokens.push('⇧');
    if (useMeta) tokens.push('⌘');
  } else {
    if (useCtrl) tokens.push('Ctrl');
    if (useAlt) tokens.push('Alt');
    if (useShift) tokens.push('Shift');
    if (useMeta) tokens.push('Win');
  }
  tokens.push(mainLabel);
  return tokens;
}

export type ShortcutCaptureOutcome =
  | { status: 'ignore' }
  | { status: 'cancel' }
  | { status: 'disable' }
  | { status: 'error'; reason: 'needModifier' | 'unsupportedKey' | 'reservedKey' }
  | { status: 'ok'; stored: string; softConflict: boolean };

export interface ShortcutKeyLikeEvent {
  code?: string;
  key?: string;
  metaKey?: boolean;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  isComposing?: boolean;
}

/** 从键盘事件录入快捷键：平台主修饰键统一存为 Mod 便于跨端同步。 */
export function captureOptimizeShortcutFromEvent(
  ev: ShortcutKeyLikeEvent,
  isMac = detectMacPlatform(),
): ShortcutCaptureOutcome {
  if (ev.isComposing) return { status: 'ignore' };
  const code = String(ev.code || '').trim();
  const key = String(ev.key || '');
  if (!code || PURE_MODIFIER_CODES.has(code)) return { status: 'ignore' };
  const hasAnyMod = Boolean(ev.metaKey || ev.ctrlKey || ev.altKey || ev.shiftKey);
  if (code === 'Escape' && !hasAnyMod) return { status: 'cancel' };
  if ((code === 'Backspace' || code === 'Delete') && !hasAnyMod) return { status: 'disable' };
  if (!formatShortcutMainCode(code)) {
    return key === 'Dead' ? { status: 'ignore' } : { status: 'error', reason: 'unsupportedKey' };
  }
  const hasPrimaryMod = isMac ? Boolean(ev.metaKey) : Boolean(ev.ctrlKey);
  const hasExtraCtrl = isMac && Boolean(ev.ctrlKey);
  const hasExtraMeta = !isMac && Boolean(ev.metaKey);
  const hasAlt = Boolean(ev.altKey);
  const hasShift = Boolean(ev.shiftKey);
  if (!isFunctionKeyCode(code) && !hasPrimaryMod && !hasExtraCtrl && !hasExtraMeta && !hasAlt) {
    return { status: 'error', reason: 'needModifier' };
  }
  const ordered: string[] = [];
  if (hasPrimaryMod) ordered.push('Mod');
  if (hasExtraCtrl) ordered.push('Ctrl');
  if (hasAlt) ordered.push('Alt');
  if (hasShift) ordered.push('Shift');
  if (hasExtraMeta) ordered.push('Meta');
  ordered.push(code);
  const canonical = ordered.join('+');
  if (FORBIDDEN_COMBOS.has(canonical)) {
    return { status: 'error', reason: 'reservedKey' };
  }
  const stored = canonical === DEFAULT_OPTIMIZE_SHORTCUT ? '' : canonical;
  return { status: 'ok', stored, softConflict: SOFT_CONFLICT_COMBOS.has(canonical) };
}
