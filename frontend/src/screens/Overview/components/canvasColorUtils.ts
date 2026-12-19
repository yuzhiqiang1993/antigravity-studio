import { lightenColor } from './sessionColors';

function parseColor(color: string): { r: number; g: number; b: number } | null {
  let parsed: { r: number; g: number; b: number } | null = null;

  const hex = color.trim();
  if (hex.startsWith('#')) {
    const normalized = hex.slice(1);
    if (normalized.length === 6 || normalized.length === 3) {
      const full =
        normalized.length === 3
          ? normalized
              .split('')
              .map((c) => c + c)
              .join('')
          : normalized;
      parsed = {
        r: Number.parseInt(full.slice(0, 2), 16),
        g: Number.parseInt(full.slice(2, 4), 16),
        b: Number.parseInt(full.slice(4, 6), 16),
      };
    }
  } else if (hex.startsWith('rgb')) {
    const nums = hex
      .replace(/[^\d.,]/g, '')
      .split(',')
      .map((v) => Number.parseFloat(v));
    if (nums.length >= 3) parsed = { r: nums[0], g: nums[1], b: nums[2] };
  }

  if (parsed && (!Number.isFinite(parsed.r) || !Number.isFinite(parsed.g) || !Number.isFinite(parsed.b))) {
    parsed = null;
  }
  return parsed;
}

const COLOR_CACHE_LIMIT = 128;

export function createCanvasColors() {
  const colorCache = new Map<string, { r: number; g: number; b: number } | null>();
  const lightenCache = new Map<string, string>();

  function cachedLightenColor(color: string, ratio: number): string {
    const key = `${color}|${ratio}`;
    const hit = lightenCache.get(key);
    if (hit !== undefined) return hit;
    const val = lightenColor(color, ratio);
    if (lightenCache.size >= COLOR_CACHE_LIMIT) lightenCache.clear();
    lightenCache.set(key, val);
    return val;
  }

  /** 为任意 hex / rgb 颜色附加透明度（兼容 rgba 入参：仅替换 alpha 通道） */
  function withAlpha(color: string, alpha: number): string {
    const clamped = Math.max(0, Math.min(1, alpha));
    let parsed = colorCache.get(color);
    if (parsed === undefined) {
      parsed = parseColor(color);
      if (colorCache.size >= COLOR_CACHE_LIMIT) colorCache.clear();
      colorCache.set(color, parsed);
    }
    if (!parsed) return color;
    return `rgba(${parsed.r}, ${parsed.g}, ${parsed.b}, ${clamped})`;
  }

  return { withAlpha, cachedLightenColor };
}

export function isTransparent(color: string): boolean {
  return color === 'rgba(0, 0, 0, 0)' || color === 'transparent';
}

export function parseHexColor(color: string): [number, number, number] {
  if (color.startsWith('#')) {
    const hex = color.replace('#', '');
    const num = Number.parseInt(
      hex.length === 3 ? hex.split('').map((c) => c + c).join('') : hex,
      16,
    );
    return [(num >> 16) & 255, (num >> 8) & 255, num & 255];
  }
  return [2, 132, 199];
}

export function toRgba(rgb: [number, number, number], alpha: number): string {
  return `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${Math.max(0, Math.min(1, alpha))})`;
}

/** FastOutSlowInEasing (Cubic-Bezier 0.4, 0, 0.2, 1) 精确求解器 */
export function fastOutSlowIn(t: number): number {
  const clamped = Math.max(0, Math.min(1, t));
  let u = clamped;
  for (let i = 0; i < 4; i += 1) {
    const f =
      3 * (1 - u) * (1 - u) * u * 0.4 +
      3 * (1 - u) * u * u * 0.2 +
      u * u * u -
      clamped;
    const df =
      3 * (1 - u) * (1 - u) * 0.4 +
      6 * (1 - u) * u * -0.2 +
      3 * u * u * 0.8;
    if (Math.abs(df) < 1e-5) break;
    u -= f / df;
    u = Math.max(0, Math.min(1, u));
  }
  return 3 * (1 - u) * u * u + u * u * u;
}
