import { dictionaryFor } from '../../../../i18n/lookup.ts';
import type { ThemeSeeds, ThemeSyntax } from '../../../../types/ipc';
import {
  ensureContrast,
  formatHex,
  hexToOklch,
  oklchToHex,
} from '../../../../theme/colorMath.ts';

export interface ImageProcessSettings {
  focusX: number; // 0..100
  focusY: number; // 0..100
  zoom: number; // 1.0..1.8
  blurPx: number; // 0..16
  washOpacity: number; // 0..75 (%)
  washHex: string;
  brightness: number; // 70..130 (%)
  saturate: number; // 50..150 (%)
}

export interface LoadedRawImage {
  name: string;
  width: number;
  height: number;
  originalBytes: number;
  element: HTMLImageElement;
}

export interface RenderedWallpaperOutput {
  dataUrl: string;
  ext: 'webp' | 'jpg';
  byteSize: number;
}

export interface ExtractedThemePalette {
  accentHex: string;
  secondaryHex: string;
  seeds: ThemeSeeds;
  syntax: ThemeSyntax;
}

const MAX_RAW_INPUT_BYTES = 25 * 1024 * 1024;
const TARGET_MAX_OUTPUT_BYTES = 3_800_000;

export const DEFAULT_IMAGE_SETTINGS: ImageProcessSettings = {
  focusX: 50,
  focusY: 36,
  zoom: 1,
  blurPx: 0,
  washOpacity: 12,
  washHex: '#faf5f2',
  brightness: 100,
  saturate: 100,
};

/** 载入用户拖入或选择的原生本地图片（PNG/JPG/WebP/SVG，最高允许 25 MB 原图进 Canvas 压缩）。 */
export function loadRawImageFile(file: File, language: string): Promise<LoadedRawImage> {
  const s = dictionaryFor(language);
  if (!file.type.startsWith('image/')) {
    return Promise.reject(new Error(s.themeImgUnsupportedFormat));
  }
  if (file.size <= 0 || file.size > MAX_RAW_INPUT_BYTES) {
    return Promise.reject(new Error(s.themeImgInvalidSize));
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error(s.themeImgReadFailed));
    reader.onload = () => {
      const src = typeof reader.result === 'string' ? reader.result : '';
      if (!src) {
        reject(new Error(s.themeImgDecodeFailed));
        return;
      }
      const img = new Image();
      img.onload = () => {
        resolve({
          name: file.name,
          width: img.naturalWidth || 1600,
          height: img.naturalHeight || 900,
          originalBytes: file.size,
          element: img,
        });
      };
      img.onerror = () => reject(new Error(s.themeImgBrowserDecodeFailed));
      img.src = src;
    };
    reader.readAsDataURL(file);
  });
}

function estimateDataUrlBytes(dataUrl: string): number {
  const idx = dataUrl.indexOf(',');
  if (idx < 0) return 0;
  return Math.floor(((dataUrl.length - idx - 1) * 3) / 4);
}

function encodeCanvasUnderLimit(canvas: HTMLCanvasElement): RenderedWallpaperOutput {
  const tryEncode = (mime: 'image/webp' | 'image/jpeg', q: number): string => canvas.toDataURL(mime, q);
  let dataUrl = tryEncode('image/webp', 0.86);
  const supportsWebp = dataUrl.startsWith('data:image/webp;base64,');
  const mime: 'image/webp' | 'image/jpeg' = supportsWebp ? 'image/webp' : 'image/jpeg';
  const ext: 'webp' | 'jpg' = supportsWebp ? 'webp' : 'jpg';
  if (!supportsWebp) dataUrl = tryEncode(mime, 0.86);
  if (estimateDataUrlBytes(dataUrl) > TARGET_MAX_OUTPUT_BYTES) {
    dataUrl = tryEncode(mime, 0.72);
  }
  return { dataUrl, ext, byteSize: estimateDataUrlBytes(dataUrl) };
}

/**
 * 纯 Canvas 原生图片处理器：支持构图焦点裁切、缩放、防白边柔焦、亮度/饱和度与氛围柔雾叠层，
 * 导出严格满足官方 <= 4 MiB 上限的高清 WebP / JPEG 壁纸。
 */
export function renderProcessedWallpaper(
  img: HTMLImageElement,
  settings: ImageProcessSettings,
  width = 1600,
  height = 900,
  language?: string,
): RenderedWallpaperOutput {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error(dictionaryFor(language).themeImgCanvasUnavailable);

  const srcW = Math.max(1, img.naturalWidth || width);
  const srcH = Math.max(1, img.naturalHeight || height);
  const scale = Math.max(width / srcW, height / srcH) * Math.max(1, settings.zoom);
  const bleed = settings.blurPx > 0 ? Math.ceil(settings.blurPx * 2.2) : 0;
  const drawW = srcW * scale + bleed * 2;
  const drawH = srcH * scale + bleed * 2;
  const maxOffsetX = Math.max(0, srcW * scale - width);
  const maxOffsetY = Math.max(0, srcH * scale - height);
  const dx = -(maxOffsetX * (settings.focusX / 100)) - bleed;
  const dy = -(maxOffsetY * (settings.focusY / 100)) - bleed;

  ctx.fillStyle = settings.washHex || '#ffffff';
  ctx.fillRect(0, 0, width, height);

  ctx.save();
  ctx.filter = `blur(${settings.blurPx.toFixed(1)}px) brightness(${settings.brightness}%) saturate(${settings.saturate}%)`;
  ctx.drawImage(img, dx, dy, drawW, drawH);
  ctx.restore();

  if (settings.washOpacity > 0 && settings.washHex) {
    ctx.save();
    ctx.globalAlpha = Math.max(0, Math.min(0.8, settings.washOpacity / 100));
    ctx.fillStyle = settings.washHex;
    ctx.fillRect(0, 0, width, height);
    ctx.restore();
  }

  return encodeCanvasUnderLimit(canvas);
}

interface HueBucket {
  weight: number;
  r: number;
  g: number;
  b: number;
}

function sampleDominantColors(img: HTMLImageElement): { accentHex: string; secondaryHex: string } {
  const sampleW = 48;
  const sampleH = 27;
  const canvas = document.createElement('canvas');
  canvas.width = sampleW;
  canvas.height = sampleH;
  const ctx = canvas.getContext('2d');
  if (!ctx) return { accentHex: '#3b82f6', secondaryHex: '#10b981' };

  ctx.drawImage(img, 0, 0, sampleW, sampleH);
  const { data } = ctx.getImageData(0, 0, sampleW, sampleH);
  const buckets: HueBucket[] = Array.from({ length: 12 }, () => ({ weight: 0, r: 0, g: 0, b: 0 }));

  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 3] < 120) continue;
    const r = data[i];
    const g = data[i + 1];
    const b = data[i + 2];
    const max = Math.max(r, g, b);
    const min = Math.min(r, g, b);
    const delta = max - min;
    const lum = (max + min) / 510;
    const sat = max === 0 ? 0 : delta / max;
    if (lum < 0.08 || lum > 0.94 || sat < 0.12) continue;

    let hue = 0;
    if (delta > 0) {
      if (max === r) hue = ((g - b) / delta) % 6;
      else if (max === g) hue = (b - r) / delta + 2;
      else hue = (r - g) / delta + 4;
      hue = ((hue * 60) + 360) % 360;
    }
    const idx = Math.floor(hue / 30) % 12;
    const weight = sat * sat * (1 - Math.abs(lum - 0.55));
    buckets[idx].weight += weight;
    buckets[idx].r += r * weight;
    buckets[idx].g += g * weight;
    buckets[idx].b += b * weight;
  }

  const ranked = buckets
    .map((b, idx) => ({ idx, ...b }))
    .filter((b) => b.weight > 0.01)
    .sort((a, b) => b.weight - a.weight);

  const toHex = (b: { r: number; g: number; b: number; weight: number }) =>
    formatHex({ r: b.r / b.weight, g: b.g / b.weight, b: b.b / b.weight, a: 1 }, false);

  if (ranked.length === 0) return { accentHex: '#4f6d9a', secondaryHex: '#4d8b74' };
  const primary = ranked[0];
  const secondary = ranked.find((b) => Math.min(Math.abs(b.idx - primary.idx), 12 - Math.abs(b.idx - primary.idx)) >= 2) ?? primary;
  return { accentHex: toHex(primary), secondaryHex: toHex(secondary) };
}

/**
 * 从原生图片提取协调的浅色或暗色完整主题配色（全链路 OKLCH + WCAG AA 自动对比度校准）。
 */
export function extractThemePaletteFromImage(
  img: HTMLImageElement,
  targetMode: 'light' | 'dark',
): ExtractedThemePalette {
  const { accentHex, secondaryHex } = sampleDominantColors(img);
  const toDark = targetMode === 'dark';
  const aLch = hexToOklch(accentHex);
  const sLch = hexToOklch(secondaryHex);
  const h1 = aLch.h;
  const h2 = Math.abs(sLch.h - h1) > 25 ? sLch.h : (h1 + 140) % 360;
  const h3 = (h1 + 245) % 360;

  const bg = oklchToHex({ l: toDark ? 0.165 : 0.968, c: Math.min(0.018, aLch.c * 0.16), h: h1 });
  const card = oklchToHex({ l: toDark ? 0.215 : 0.994, c: Math.min(0.02, aLch.c * 0.14), h: h1 });
  const sidebarBase = oklchToHex({ l: toDark ? 0.135 : 0.94, c: Math.min(0.02, aLch.c * 0.16), h: h1 });
  const fg = oklchToHex({ l: toDark ? 0.93 : 0.23, c: Math.min(0.022, aLch.c * 0.16), h: h1 });
  const borderBase = oklchToHex({ l: toDark ? 0.44 : 0.68, c: Math.min(0.03, aLch.c * 0.2), h: h1 });

  const rawPrimary = oklchToHex({
    l: toDark ? 0.74 : 0.46,
    c: Math.max(0.09, Math.min(0.18, aLch.c * 1.1)),
    h: h1,
  });
  const btnText = toDark ? '#0b121c' : '#ffffff';
  const primary = ensureContrast(rawPrimary, [btnText], 4.8, toDark);
  const codeFg = ensureContrast(primary, [bg, card], 4.8, toDark);
  const link = ensureContrast(oklchToHex({ l: toDark ? 0.75 : 0.45, c: 0.14, h: h2 }), [bg, card], 4.8, toDark);

  const syn = (h: number, c: number, minRatio: number) =>
    ensureContrast(oklchToHex({ l: toDark ? 0.76 : 0.44, c, h }), [bg, card], minRatio, toDark);
  const comment = ensureContrast(oklchToHex({ l: toDark ? 0.62 : 0.52, c: 0.024, h: h1 }), [bg, card], 3.8, toDark);

  const seeds: ThemeSeeds = {
    background: bg,
    foreground: fg,
    primary,
    primaryForeground: btnText,
    codeForeground: codeFg,
    sidebar: `${sidebarBase}e8`,
    card,
    homeGlow: `${primary}2e`,
    border: `${borderBase}72`,
    cardBorder: `${borderBase}99`,
    link,
    success: toDark ? '#4ade80' : '#257347',
    warning: toDark ? '#fbbf24' : '#a85f12',
    error: toDark ? '#fb7185' : '#be3549',
  };

  const syntax: ThemeSyntax = {
    comment,
    punctuation: comment,
    operator: comment,
    variable: fg,
    keyword: syn(h1, 0.14, 4.7),
    function: syn(h2, 0.13, 4.7),
    string: syn(152, 0.12, 4.7),
    number: syn(48, 0.13, 4.7),
    constant: syn(h3, 0.13, 4.7),
    className: syn((h2 + 45) % 360, 0.13, 4.7),
    property: codeFg,
    inserted: seeds.success,
    deleted: seeds.error,
    regex: syn(h3, 0.14, 4.7),
  };

  return { accentHex, secondaryHex, seeds, syntax };
}
