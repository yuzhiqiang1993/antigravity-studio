import { formatHex, type RGBA } from '../../../../theme/colorMath';

export interface HSVA {
  h: number; // 0..360
  s: number; // 0..1
  v: number; // 0..1
  a: number; // 0..1
}

export const CURATED_SWATCHES = [
  '#ffffff',
  '#f1f5f9',
  '#94a3b8',
  '#1e293b',
  '#0d111a',
  '#0284c7',
  '#2563eb',
  '#0d9488',
  '#16a34a',
  '#f59e0b',
  '#f43f5e',
  '#8b5cf6',
] as const;

export function clamp01(n: number): number {
  return Math.max(0, Math.min(1, n));
}

export function rgbaToHsva(rgba: RGBA, fallbackHue = 210): HSVA {
  const r = clamp01(rgba.r / 255);
  const g = clamp01(rgba.g / 255);
  const b = clamp01(rgba.b / 255);
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const delta = max - min;

  let h = fallbackHue;
  if (delta > 1e-6) {
    if (max === r) {
      h = 60 * (((g - b) / delta) % 6);
    } else if (max === g) {
      h = 60 * ((b - r) / delta + 2);
    } else {
      h = 60 * ((r - g) / delta + 4);
    }
    if (h < 0) h += 360;
  }

  const s = max <= 1e-6 ? 0 : delta / max;
  return { h, s, v: max, a: clamp01(rgba.a) };
}

export function hsvaToRgba(hsva: HSVA): RGBA {
  const h = ((hsva.h % 360) + 360) % 360;
  const s = clamp01(hsva.s);
  const v = clamp01(hsva.v);
  const c = v * s;
  const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
  const m = v - c;

  let r1 = 0;
  let g1 = 0;
  let b1 = 0;
  if (h < 60) {
    r1 = c; g1 = x;
  } else if (h < 120) {
    r1 = x; g1 = c;
  } else if (h < 180) {
    g1 = c; b1 = x;
  } else if (h < 240) {
    g1 = x; b1 = c;
  } else if (h < 300) {
    r1 = x; b1 = c;
  } else {
    r1 = c; b1 = x;
  }

  return {
    r: Math.round((r1 + m) * 255),
    g: Math.round((g1 + m) * 255),
    b: Math.round((b1 + m) * 255),
    a: clamp01(hsva.a),
  };
}

export function hueToHex(h: number): string {
  return formatHex(hsvaToRgba({ h, s: 1, v: 1, a: 1 }), false);
}

/** 生成基于当前色相的 7 档明暗快捷色带（深 → 浅），便于快速微调背景/边框/高亮层次。 */
export function buildToneRamp(hsva: HSVA): string[] {
  const steps: { s: number; v: number }[] = [
    { s: Math.min(1, hsva.s * 1.1), v: 0.14 },
    { s: Math.min(1, hsva.s * 1.05), v: 0.28 },
    { s: hsva.s, v: 0.46 },
    { s: hsva.s, v: 0.66 },
    { s: hsva.s * 0.78, v: 0.84 },
    { s: hsva.s * 0.42, v: 0.94 },
    { s: hsva.s * 0.16, v: 0.99 },
  ];
  return steps.map((st) => formatHex(hsvaToRgba({ h: hsva.h, s: st.s, v: st.v, a: 1 }), false));
}
