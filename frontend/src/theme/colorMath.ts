/**
 * 轻量 sRGB <-> OKLCH 色彩空间转换与 WCAG 2.1 对比度工具。
 * 纯函数实现，零外部依赖，供外部主题包自动派生 MD3 表面阶梯与文字对比度保底使用。
 */

export interface RGBA {
  r: number; // 0..255
  g: number; // 0..255
  b: number; // 0..255
  a: number; // 0..1
}

export interface OKLCH {
  l: number; // 0..1
  c: number; // >= 0
  h: number; // degrees [0, 360)
}

export function parseHexColor(raw?: string | null): RGBA | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!trimmed.startsWith('#')) return null;
  const hex = trimmed.slice(1);
  if (!/^[0-9a-fA-F]+$/.test(hex)) return null;
  if (hex.length === 3) {
    return {
      r: parseInt(hex[0] + hex[0], 16),
      g: parseInt(hex[1] + hex[1], 16),
      b: parseInt(hex[2] + hex[2], 16),
      a: 1,
    };
  }
  if (hex.length === 6) {
    return {
      r: parseInt(hex.slice(0, 2), 16),
      g: parseInt(hex.slice(2, 4), 16),
      b: parseInt(hex.slice(4, 6), 16),
      a: 1,
    };
  }
  if (hex.length === 8) {
    return {
      r: parseInt(hex.slice(0, 2), 16),
      g: parseInt(hex.slice(2, 4), 16),
      b: parseInt(hex.slice(4, 6), 16),
      a: parseInt(hex.slice(6, 8), 16) / 255,
    };
  }
  return null;
}

export function formatHex(rgba: RGBA, includeAlpha = false): string {
  const clampByte = (v: number) => Math.max(0, Math.min(255, Math.round(v)));
  const hex2 = (v: number) => clampByte(v).toString(16).padStart(2, '0');
  const base = `#${hex2(rgba.r)}${hex2(rgba.g)}${hex2(rgba.b)}`;
  if (!includeAlpha || rgba.a >= 0.999) return base;
  return `${base}${hex2(rgba.a * 255)}`;
}

/** 将可能携带透明度的前景色合成到不透明背景色上，用于真实对比度测算。 */
export function compositeOver(fg: RGBA, bg: RGBA): RGBA {
  const a = Math.max(0, Math.min(1, fg.a));
  return {
    r: fg.r * a + bg.r * (1 - a),
    g: fg.g * a + bg.g * (1 - a),
    b: fg.b * a + bg.b * (1 - a),
    a: 1,
  };
}

export function normalizeOpaqueHex(raw: string | undefined, fallbackHex: string, backdropHex?: string): string {
  const parsed = parseHexColor(raw);
  if (!parsed) return fallbackHex;
  if (parsed.a >= 0.999) return formatHex(parsed);
  const bg = parseHexColor(backdropHex ?? fallbackHex) ?? { r: 15, g: 23, b: 42, a: 1 };
  return formatHex(compositeOver(parsed, bg));
}

function srgbChannelToLinear(c255: number): number {
  const v = Math.max(0, Math.min(1, c255 / 255));
  return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
}

function linearToSrgbChannel(v: number): number {
  const clamped = Math.max(0, Math.min(1, v));
  const srgb = clamped <= 0.0031308 ? clamped * 12.92 : 1.055 * clamped ** (1 / 2.4) - 0.055;
  return Math.round(Math.max(0, Math.min(1, srgb)) * 255);
}

export function relativeLuminance(rgba: RGBA): number {
  const r = srgbChannelToLinear(rgba.r);
  const g = srgbChannelToLinear(rgba.g);
  const b = srgbChannelToLinear(rgba.b);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrastRatioHex(fgHex: string, bgHex: string): number {
  const fg = parseHexColor(fgHex);
  const bg = parseHexColor(bgHex);
  if (!fg || !bg) return 1;
  const opaqueBg = bg.a >= 0.999 ? bg : compositeOver(bg, { r: 0, g: 0, b: 0, a: 1 });
  const opaqueFg = fg.a >= 0.999 ? fg : compositeOver(fg, opaqueBg);
  const l1 = relativeLuminance(opaqueFg);
  const l2 = relativeLuminance(opaqueBg);
  const lighter = Math.max(l1, l2);
  const darker = Math.min(l1, l2);
  return (lighter + 0.05) / (darker + 0.05);
}

export function rgbToOklch(rgba: RGBA): OKLCH {
  const r = srgbChannelToLinear(rgba.r);
  const g = srgbChannelToLinear(rgba.g);
  const b = srgbChannelToLinear(rgba.b);

  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);

  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
  const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const B = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;

  const C = Math.hypot(A, B);
  let H = (Math.atan2(B, A) * 180) / Math.PI;
  if (H < 0) H += 360;
  return { l: Math.max(0, Math.min(1, L)), c: Math.max(0, C), h: Number.isFinite(H) ? H : 0 };
}

export function oklchToHex(color: OKLCH): string {
  const L = Math.max(0, Math.min(1, color.l));
  const C = Math.max(0, color.c);
  const rad = (color.h * Math.PI) / 180;
  const A = C * Math.cos(rad);
  const B = C * Math.sin(rad);

  const l_ = L + 0.3963377774 * A + 0.2158037573 * B;
  const m_ = L - 0.1055613458 * A - 0.0638541728 * B;
  const s_ = L - 0.0894841775 * A - 1.291485548 * B;

  const l = l_ * l_ * l_;
  const m = m_ * m_ * m_;
  const s = s_ * s_ * s_;

  const r = +4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s;
  const g = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s;
  const b = -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s;

  return formatHex({
    r: linearToSrgbChannel(r),
    g: linearToSrgbChannel(g),
    b: linearToSrgbChannel(b),
    a: 1,
  });
}

export function hexToOklch(hex: string): OKLCH {
  const parsed = parseHexColor(hex) ?? { r: 128, g: 128, b: 128, a: 1 };
  return rgbToOklch(parsed);
}

export function mixHex(hexA: string, hexB: string, ratioB: number): string {
  const a = parseHexColor(hexA) ?? { r: 0, g: 0, b: 0, a: 1 };
  const b = parseHexColor(hexB) ?? { r: 255, g: 255, b: 255, a: 1 };
  const t = Math.max(0, Math.min(1, ratioB));
  return formatHex({
    r: a.r * (1 - t) + b.r * t,
    g: a.g * (1 - t) + b.g * t,
    b: a.b * (1 - t) + b.b * t,
    a: 1,
  });
}

export function adjustOklch(hex: string, deltaL: number, chromaScale = 1, hueShift = 0): string {
  const base = hexToOklch(hex);
  const nextH = (base.h + hueShift + 360) % 360;
  return oklchToHex({
    l: Math.max(0.02, Math.min(0.99, base.l + deltaL)),
    c: Math.max(0, Math.min(0.32, base.c * chromaScale)),
    h: nextH,
  });
}

/**
 * 在保持色相的前提下沿 OKLCH 亮度轴微调前景色，确保在全部参考底色上均达到 WCAG minRatio。
 */
export function ensureContrast(
  fgHex: string,
  backgrounds: readonly string[],
  minRatio: number,
  preferLight?: boolean,
): string {
  const worstRatio = (candidate: string) =>
    backgrounds.reduce((min, bg) => Math.min(min, contrastRatioHex(candidate, bg)), Infinity);

  if (worstRatio(fgHex) >= minRatio) return fgHex;

  const avgBgL =
    backgrounds.reduce((sum, bg) => sum + hexToOklch(bg).l, 0) / Math.max(1, backgrounds.length);
  const goLighter = preferLight ?? avgBgL < 0.55;
  const origin = hexToOklch(fgHex);

  const search = (towardLight: boolean): { hex: string; ratio: number } => {
    let bestHex = fgHex;
    let bestRatio = worstRatio(fgHex);
    for (let step = 1; step <= 24; step++) {
      const t = step / 24;
      const targetL = towardLight ? origin.l + (0.985 - origin.l) * t : origin.l * (1 - t);
      const targetC = origin.c * (1 - t * 0.55);
      const candidate = oklchToHex({ l: targetL, c: targetC, h: origin.h });
      const ratio = worstRatio(candidate);
      if (ratio > bestRatio) {
        bestRatio = ratio;
        bestHex = candidate;
      }
      if (ratio >= minRatio) {
        return { hex: candidate, ratio };
      }
    }
    return { hex: bestHex, ratio: bestRatio };
  };

  const primaryTry = search(goLighter);
  if (primaryTry.ratio >= minRatio) return primaryTry.hex;
  const oppositeTry = search(!goLighter);
  return oppositeTry.ratio > primaryTry.ratio ? oppositeTry.hex : primaryTry.hex;
}

export function pickReadableOnColor(bgHex: string, preferredHex?: string): string {
  if (preferredHex && contrastRatioHex(preferredHex, bgHex) >= 4.5) {
    return preferredHex;
  }
  const whiteRatio = contrastRatioHex('#ffffff', bgHex);
  const darkRatio = contrastRatioHex('#0f172a', bgHex);
  return whiteRatio >= darkRatio ? '#ffffff' : '#0f172a';
}
