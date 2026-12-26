import { dictionaryFor } from '../../../../i18n/lookup.ts';
import type { CSSProperties } from 'react';
import type {
  CommunityThemeItem,
  EditableThemeVariant,
  ThemePackSummary,
  ThemeSeeds,
  ThemeSyntax,
  ThemeWallpaperSpec,
} from '../../../../types/ipc';
import { allocateUniquePackId, type ThemeDraftSnapshot } from '../../../../stores/useThemeWorkbenchStore';
import {
  contrastRatioHex,
  ensureContrast,
  formatHex,
  hexToOklch,
  mixHex,
  normalizeOpaqueHex,
  oklchToHex,
  parseHexColor,
  pickReadableOnColor,
} from '../../../../theme/colorMath';

/** 严格对齐 Antigravity App /theme 官方规范的 3 个壁纸槽位。 */
export type WallpaperSlotKey = 'home' | 'chat' | 'chatColumn';

export interface AppPreviewTokens {
  isDark: boolean;
  background: string;
  foreground: string;
  primary: string;
  primaryForeground: string;
  codeForeground: string;
  sidebar: string;
  card: string;
  homeGlow: string;
  border: string;
  cardBorder: string;
  link: string;
  success: string;
  warning: string;
  error: string;
  muted: string;
  syntax: Record<string, string>;
}

export interface OfficialContrastItem {
  id: 'body' | 'button' | 'code' | 'comment';
  ratio: number;
  threshold: number;
  pass: boolean;
  grade: 'AAA' | 'AA' | 'LOW';
  fgHex: string;
  bgHex: string;
}

/** 预览原包时不重写已安装的插件，编辑后才保存草稿。 */
export function workbenchSaveAction(
  draft: ThemeDraftSnapshot, dirty: boolean, community?: CommunityThemeItem[], packs?: ThemePackSummary[],
) {
  if (dirty || !draft.sourcePackId) return 'save';
  if (draft.sourceType === 'antigravity_plugin') return 'apply';
  const uid = draft.manifest.uid;
  if (draft.sourceType === 'pack' && uid && !uid.startsWith('local/')) {
    // 旧包的 installed_in_app 会按目录名回退匹配，不能单凭它激活同名插件。
    const matches = packs?.filter((p) => p.pack_id === draft.sourcePackId && p.uid === uid);
    const local = matches?.find((p) => p.source === 'pack');
    if (local && matches?.some((p) => p.source === 'antigravity_plugin')) return local.has_update ? 'update' : 'apply';
  }
  if (draft.sourceType === 'community') {
    const item = community?.find((it) => it.id === draft.sourcePackId || it.uid === draft.sourcePackId);
    if (item?.has_update) return 'update';
    if (item?.installed_in_app && item.installed_pack_id === draft.sourcePackId) return 'apply';
  }
  return 'install';
}

/** 创建一套严格符合官方 /theme 规范的空白起手主题草稿（自动分配不冲突的唯一 packId 与本地 UID）。 */
export function createBlankDraftSnapshot(
  mode: 'dark' | 'light',
  language: string,
  existingIds: Iterable<string> = [],
  displayName = dictionaryFor(language).themeWorkbenchDefaultName,
): ThemeDraftSnapshot {
  const isDark = mode === 'dark';
  const packId = allocateUniquePackId('custom-theme', existingIds);
  const variant: EditableThemeVariant = {
    file_name: `${mode}.json`,
    id: `${packId}-${mode}`,
    label: displayName,
    mode,
    seeds: isDark
      ? {
          background: '#0d111a',
          foreground: '#ebf0f8',
          primary: '#38bdf8',
          primaryForeground: '#061522',
          codeForeground: '#7dd3fc',
          sidebar: '#0a0e16e0',
          card: '#151b29',
          homeGlow: '#38bdf82e',
          border: '#33415588',
          cardBorder: '#29354899',
          link: '#60a5fa',
          success: '#34d399',
          warning: '#fbbf24',
          error: '#fb7185',
        }
      : {
          background: '#f5f7fb',
          foreground: '#142033',
          primary: '#0284c7',
          primaryForeground: '#ffffff',
          codeForeground: '#0369a1',
          sidebar: '#edf2f9e6',
          card: '#ffffff',
          homeGlow: '#38bdf826',
          border: '#94a3b880',
          cardBorder: '#cbd5e199',
          link: '#2563eb',
          success: '#15803d',
          warning: '#b45309',
          error: '#dc2626',
        },
    syntax: isDark
      ? {
          comment: '#6b7a96',
          keyword: '#c084fc',
          string: '#6ee7b7',
          function: '#38bdf8',
          number: '#fbbf24',
          variable: '#ebf0f8',
          className: '#f472b6',
          operator: '#94a3b8',
          inserted: '#34d399',
          deleted: '#fb7185',
        }
      : {
          comment: '#64748b',
          keyword: '#7c3aed',
          string: '#15803d',
          function: '#0284c7',
          number: '#b45309',
          variable: '#142033',
          className: '#db2777',
          operator: '#475569',
          inserted: '#15803d',
          deleted: '#dc2626',
        },
    wallpapers: {},
  };
  return {
    packId,
    sourcePackId: '',
    sourceType: '',
    readOnly: false,
    manifest: {
      name: packId,
      uid: `local/${packId}`,
      slug: packId,
      display_name: displayName,
      description: dictionaryFor(language).themeWorkbenchDefaultDescription,
      version: '1.0.0',
      author_name: 'Custom',
    },
    variants: [variant],
    wallpaperUrls: {},
    localWallpaperFiles: {},
    inlineWallpapers: {},
  };
}

/** 基于当前变体，利用 OKLCH 色相基因一键生成协调且符合 WCAG 对比度的配对浅色/暗色变体。 */
export function buildPairedVariant(source: EditableThemeVariant): EditableThemeVariant {
  const targetMode: 'dark' | 'light' = source.mode === 'light' ? 'dark' : 'light';
  const toDark = targetMode === 'dark';
  const primaryHex = normalizeOpaqueHex(source.seeds.primary, toDark ? '#38bdf8' : '#0284c7');
  const pLch = hexToOklch(primaryHex);
  const bg = oklchToHex({ l: toDark ? 0.16 : 0.965, c: Math.min(0.025, pLch.c * 0.18), h: pLch.h });
  const card = oklchToHex({ l: toDark ? 0.21 : 0.992, c: Math.min(0.028, pLch.c * 0.16), h: pLch.h });
  const fg = oklchToHex({ l: toDark ? 0.93 : 0.22, c: Math.min(0.02, pLch.c * 0.14), h: pLch.h });
  const sidebarBase = oklchToHex({ l: toDark ? 0.13 : 0.935, c: Math.min(0.022, pLch.c * 0.15), h: pLch.h });
  const borderBase = oklchToHex({ l: toDark ? 0.42 : 0.68, c: Math.min(0.03, pLch.c * 0.18), h: pLch.h });
  const rawPrimary = oklchToHex({
    l: toDark ? Math.max(0.68, Math.min(0.78, pLch.l + 0.14)) : Math.max(0.4, Math.min(0.5, pLch.l - 0.16)),
    c: Math.max(0.08, Math.min(0.2, pLch.c)),
    h: pLch.h,
  });
  const btnText = toDark ? '#0b111b' : '#ffffff';
  const pairedPrimary = ensureContrast(rawPrimary, [btnText], 4.8, toDark);

  const pairedSyntax: ThemeSyntax = {};
  for (const [k, v] of Object.entries(source.syntax ?? {}) as [keyof ThemeSyntax, string | undefined][]) {
    if (!v) continue;
    if (k === 'variable') {
      pairedSyntax[k] = fg;
      continue;
    }
    const minRatio = k === 'comment' || k === 'punctuation' || k === 'operator' ? 3.5 : 4.6;
    pairedSyntax[k] = ensureContrast(normalizeOpaqueHex(v, fg, card), [bg, card], minRatio, toDark);
  }

  return {
    file_name: `${targetMode}.json`,
    id: `${source.id.replace(/-(dark|light)$/i, '')}-${targetMode}`,
    label: source.label,
    mode: targetMode,
    seeds: {
      background: bg,
      foreground: fg,
      primary: pairedPrimary,
      primaryForeground: btnText,
      codeForeground: ensureContrast(pairedPrimary, [bg, card], 4.6, toDark),
      sidebar: `${sidebarBase}e2`,
      card,
      homeGlow: `${pairedPrimary}2a`,
      border: `${borderBase}88`,
      cardBorder: `${borderBase}99`,
      link: ensureContrast(pairedPrimary, [bg, card], 4.6, toDark),
      success: toDark ? '#4ade80' : '#15803d',
      warning: toDark ? '#fbbf24' : '#b45309',
      error: toDark ? '#fb7185' : '#dc2626',
    },
    syntax: pairedSyntax,
    wallpapers: {},
  };
}

function rotateHexHue(raw: string | undefined, deltaDeg: number): string | undefined {
  if (!raw) return raw;
  const parsed = parseHexColor(raw);
  if (!parsed) return raw;
  const opaque = formatHex({ ...parsed, a: 1 }, false);
  const lch = hexToOklch(opaque);
  if (lch.c < 0.015) return raw;
  const shifted = oklchToHex({ l: lch.l, c: lch.c, h: (lch.h + deltaDeg + 360) % 360 });
  const nextRgba = parseHexColor(shifted);
  if (!nextRgba) return raw;
  return formatHex({ ...nextRgba, a: parsed.a }, parsed.a < 0.999);
}

/** 整体旋转当前变体色相，便于快速探索主题配色灵感。 */
export function shiftVariantHue(variant: EditableThemeVariant, deltaDeg: number): EditableThemeVariant {
  const nextSeeds: ThemeSeeds = { ...variant.seeds };
  const seedKeys: (keyof ThemeSeeds)[] = [
    'primary',
    'homeGlow',
    'link',
    'codeForeground',
    'background',
    'card',
    'sidebar',
    'border',
    'cardBorder',
  ];
  for (const key of seedKeys) {
    nextSeeds[key] = rotateHexHue(nextSeeds[key], deltaDeg);
  }
  const nextSyntax: ThemeSyntax = { ...variant.syntax };
  for (const key of Object.keys(nextSyntax) as (keyof ThemeSyntax)[]) {
    nextSyntax[key] = rotateHexHue(nextSyntax[key], deltaDeg);
  }
  return { ...variant, seeds: nextSeeds, syntax: nextSyntax };
}

/** 按指定槽位读取壁纸规格与 DataURL。 */
export function resolveSlotWallpaper(
  variant: EditableThemeVariant,
  wallpaperUrls: Record<string, string>,
  slot: WallpaperSlotKey,
): { spec: ThemeWallpaperSpec; dataUrl: string } | null {
  const spec = variant.wallpapers[slot];
  if (spec?.src && wallpaperUrls[spec.src]) {
    return { spec, dataUrl: wallpaperUrls[spec.src] };
  }
  return null;
}

/** 严格按官方 Antigravity /theme 规范解析 App 预览所需色彩令牌（含 Strong Contrast 切换）。 */
export function resolveAppPreviewTokens(
  variant: EditableThemeVariant,
  strongContrast: boolean,
): AppPreviewTokens {
  const isDark = variant.mode !== 'light';
  const s = variant.seeds ?? {};
  const background = normalizeOpaqueHex(s.background, isDark ? '#0c0e14' : '#ffffff');
  const foreground = normalizeOpaqueHex(s.foreground, isDark ? '#eceff4' : '#181c24', background);
  const primary = normalizeOpaqueHex(s.primary, isDark ? '#38bdf8' : '#2563eb', background);
  const primaryForeground = s.primaryForeground
    ? normalizeOpaqueHex(s.primaryForeground, '#ffffff', primary)
    : pickReadableOnColor(primary);
  const codeForeground = normalizeOpaqueHex(s.codeForeground, primary, background);

  const defaultCard = isDark ? mixHex(background, '#ffffff', 0.06) : mixHex(background, '#ffffff', 0.72);
  const defaultSidebar = isDark ? mixHex(background, '#000000', 0.2) : mixHex(background, '#000000', 0.04);
  const defaultBorder = isDark ? 'rgba(255,255,255,0.12)' : 'rgba(15,23,42,0.12)';

  const sidebar = (strongContrast && s.sidebarStrong) || s.sidebar || defaultSidebar;
  const card = (strongContrast && s.cardStrong) || s.card || defaultCard;
  const border = (strongContrast && s.borderStrong) || s.border || defaultBorder;
  const cardBorder = (strongContrast && s.cardBorderStrong) || s.cardBorder || border;
  const muted = mixHex(foreground, background, 0.42);

  return {
    isDark,
    background,
    foreground,
    primary,
    primaryForeground,
    codeForeground,
    sidebar,
    card,
    homeGlow: s.homeGlow || `${primary}26`,
    border,
    cardBorder,
    link: s.link || primary,
    success: s.success || (isDark ? '#4ade80' : '#15803d'),
    warning: s.warning || (isDark ? '#fbbf24' : '#b45309'),
    error: s.error || (isDark ? '#fb7185' : '#dc2626'),
    muted,
    syntax: {
      comment: variant.syntax?.comment || muted,
      keyword: variant.syntax?.keyword || (isDark ? '#c084fc' : '#7c3aed'),
      string: variant.syntax?.string || (isDark ? '#6ee7b7' : '#15803d'),
      function: variant.syntax?.function || primary,
      number: variant.syntax?.number || (isDark ? '#fbbf24' : '#b45309'),
      className: variant.syntax?.className || (isDark ? '#f472b6' : '#db2777'),
      variable: variant.syntax?.variable || foreground,
      operator: variant.syntax?.operator || muted,
      punctuation: variant.syntax?.punctuation || muted,
      constant: variant.syntax?.constant || (isDark ? '#fcd34d' : '#b45309'),
      inserted: variant.syntax?.inserted || (isDark ? '#4ade80' : '#15803d'),
      deleted: variant.syntax?.deleted || (isDark ? '#fb7185' : '#dc2626'),
      regex: variant.syntax?.regex || (isDark ? '#f472b6' : '#db2777'),
    },
  };
}

/** 将 AppPreviewTokens 映射为局部隔离的 CSS 变量表，挂载到预览画布容器。 */
export function appTokensToStyle(t: AppPreviewTokens): CSSProperties {
  const vars: Record<string, string> = {
    '--ag-bg': t.background,
    '--ag-fg': t.foreground,
    '--ag-primary': t.primary,
    '--ag-primary-fg': t.primaryForeground,
    '--ag-code-fg': t.codeForeground,
    '--ag-sidebar': t.sidebar,
    '--ag-card': t.card,
    '--ag-home-glow': t.homeGlow,
    '--ag-border': t.border,
    '--ag-card-border': t.cardBorder,
    '--ag-link': t.link,
    '--ag-success': t.success,
    '--ag-warning': t.warning,
    '--ag-error': t.error,
    '--ag-muted': t.muted,
  };
  for (const [key, value] of Object.entries(t.syntax)) {
    vars[`--ag-syn-${key}`] = value;
  }
  return vars as CSSProperties;
}

/** 按官方 theme/SKILL.md 阈值体检对比度：正文与按钮 >= 4.5:1，代码与注释 >= 3:1。 */
export function evaluateOfficialContrast(
  variant: EditableThemeVariant,
  strongContrast: boolean,
): OfficialContrastItem[] {
  const t = resolveAppPreviewTokens(variant, strongContrast);
  const opaqueCard = normalizeOpaqueHex(t.card, t.background, t.background);
  const build = (
    id: OfficialContrastItem['id'],
    fgHex: string,
    bgHex: string,
    threshold: number,
  ): OfficialContrastItem => {
    const ratio = contrastRatioHex(fgHex, bgHex);
    const grade = ratio >= 7 ? 'AAA' : ratio >= threshold ? 'AA' : 'LOW';
    return { id, ratio, threshold, pass: ratio >= threshold, grade, fgHex, bgHex };
  };
  return [
    build('body', t.foreground, t.background, 4.5),
    build('button', t.primaryForeground, t.primary, 4.5),
    build('code', t.codeForeground, opaqueCard, 3.0),
    build('comment', t.syntax.comment, opaqueCard, 3.0),
  ];
}

/** 序列化为 100% 严格符合官方 Antigravity /theme 规范的单变体 JSON。 */
export function serializeVariantJSON(v: EditableThemeVariant): string {
  const cleanRecord = <T extends Record<string, unknown>>(obj: T | undefined) => {
    if (!obj) return undefined;
    const entries = Object.entries(obj).filter(([, val]) => val !== undefined && val !== '' && val !== null);
    return entries.length > 0 ? Object.fromEntries(entries) : undefined;
  };
  const doc: Record<string, unknown> = {
    id: v.id,
    label: v.label,
    mode: v.mode,
    seeds: cleanRecord(v.seeds as Record<string, unknown>) ?? {},
  };
  const syntax = cleanRecord(v.syntax as Record<string, unknown>);
  if (syntax) doc.syntax = syntax;
  const wpObj: Record<string, ThemeWallpaperSpec> = {};
  if (v.wallpapers.background?.src) wpObj.background = v.wallpapers.background;
  if (v.wallpapers.home?.src) wpObj.home = v.wallpapers.home;
  if (v.wallpapers.chat?.src) wpObj.chat = v.wallpapers.chat;
  if (v.wallpapers.chatColumn?.src) wpObj.chatColumn = v.wallpapers.chatColumn;
  if (Object.keys(wpObj).length > 0) doc.wallpapers = wpObj;
  return JSON.stringify(doc, null, 2);
}

/** 轻量校验并合并用户编辑的变体 JSON，不合法时返回报错不破坏原草稿。 */
export function parseEditedVariantJSON(
  rawText: string,
  fallback: EditableThemeVariant,
  language: string,
): { variant?: EditableThemeVariant; error?: string } {
  try {
    const parsed = JSON.parse(rawText) as Partial<EditableThemeVariant>;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { error: dictionaryFor(language).themeWorkbenchJsonRootObject };
    }
    const mode = parsed.mode === 'light' ? 'light' : parsed.mode === 'dark' ? 'dark' : fallback.mode;
    const wp = parsed.wallpapers && typeof parsed.wallpapers === 'object' ? parsed.wallpapers : {};
    return {
      variant: {
        ...fallback,
        id: typeof parsed.id === 'string' && parsed.id.trim() ? parsed.id.trim() : fallback.id,
        label: typeof parsed.label === 'string' && parsed.label.trim() ? parsed.label.trim() : fallback.label,
        mode,
        seeds: parsed.seeds && typeof parsed.seeds === 'object' ? { ...parsed.seeds } : fallback.seeds,
        syntax: parsed.syntax && typeof parsed.syntax === 'object' ? { ...parsed.syntax } : {},
        wallpapers: { background: wp.background, home: wp.home, chat: wp.chat, chatColumn: wp.chatColumn },
      },
    };
  } catch (err) {
    return { error: err instanceof Error ? err.message : String(err) };
  }
}
