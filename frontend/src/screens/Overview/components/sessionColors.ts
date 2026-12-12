/**
 * 拓扑会话配色。
 *
 * 光缆不再按宿主品牌色着色：同一宿主可能同时有多条会话，宿主色会让它们
 * 完全无法区分。这里为每个会话分配一个稳定的调色板索引，冲突时线性探测，
 * 保证当前活跃会话之间颜色不重复。
 */

const LIGHT_PALETTE = [
  '#2563EB', // blue
  '#7C3AED', // violet
  '#059669', // emerald
  '#D97706', // amber
  '#DC2626', // red
  '#0891B2', // cyan
  '#4F46E5', // indigo
  '#EA580C', // orange
  '#0D9488', // teal
  '#C026D3', // fuchsia
  '#65A30D', // lime
  '#0284C7', // sky
];

const DARK_PALETTE = [
  '#60A5FA',
  '#A855F7',
  '#34D399',
  '#FBBF24',
  '#F87171',
  '#22D3EE',
  '#818CF8',
  '#FB923C',
  '#2DD4BF',
  '#E879F9',
  '#A3E635',
  '#38BDF8',
];

function hashKey(value: string): number {
  let hash = 2166136261;
  for (let i = 0; i < value.length; i += 1) {
    hash ^= value.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return hash >>> 0;
}

function parseRgb(hex: string): [number, number, number] | null {
  const normalized = hex.replace('#', '').trim();
  if (normalized.length !== 6) return null;
  const r = Number.parseInt(normalized.slice(0, 2), 16);
  const g = Number.parseInt(normalized.slice(2, 4), 16);
  const b = Number.parseInt(normalized.slice(4, 6), 16);
  return Number.isNaN(r) || Number.isNaN(g) || Number.isNaN(b) ? null : [r, g, b];
}

function isTooCloseToColor(candidate: string, anchor: string): boolean {
  const a = parseRgb(candidate);
  const b = parseRgb(anchor);
  if (!a || !b) return candidate.toLowerCase() === anchor.toLowerCase();
  const dr = a[0] - b[0];
  const dg = a[1] - b[1];
  const db = a[2] - b[2];
  return Math.sqrt(dr * dr + dg * dg + db * db) < 95;
}

/**
 * 为当前活跃会话分配互不重复的颜色。
 *
 * 先按稳定键排序再线性探测，保证同一批会话每次渲染得到相同颜色；
 * 传入 themeAccentHex 时，首位/单条活跃会话优先跟随当前主题色，其余并发会话自动避开近色冲突。
 */
export function resolveSessionColorMap(
  sessions: readonly { requestId: string }[],
  isDark: boolean,
  themeAccentHex?: string,
): Map<string, string> {
  const basePalette = isDark ? DARK_PALETTE : LIGHT_PALETTE;
  const result = new Map<string, string>();
  const sorted = sessions.map((session) => session.requestId).sort((a, b) => a.localeCompare(b));
  if (sorted.length === 0) return result;

  const accent = themeAccentHex?.trim() || '';
  const startIndex = accent ? 1 : 0;
  if (accent) {
    result.set(sorted[0], accent);
  }

  const secondaryPalette = accent
    ? basePalette.filter((color) => !isTooCloseToColor(color, accent))
    : basePalette;
  const palette = secondaryPalette.length > 0 ? secondaryPalette : basePalette;
  const used = new Set<number>();

  for (let i = startIndex; i < sorted.length; i += 1) {
    const requestId = sorted[i];
    let index = hashKey(requestId) % palette.length;
    let probe = 0;
    while (used.has(index) && probe < palette.length) {
      index = (index + 1) % palette.length;
      probe += 1;
    }
    used.add(index);
    result.set(requestId, palette[index]);
  }
  return result;
}

/** 把颜色调亮，用于回传/完成态的细微层次，同时保持同一会话的色相。 */
export function lightenColor(color: string, ratio: number): string {
  const normalized = color.replace('#', '');
  if (normalized.length !== 6) return color;
  const mix = (channel: number) => Math.round(channel + (255 - channel) * ratio);
  const r = mix(Number.parseInt(normalized.slice(0, 2), 16));
  const g = mix(Number.parseInt(normalized.slice(2, 4), 16));
  const b = mix(Number.parseInt(normalized.slice(4, 6), 16));
  return `#${[r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')}`;
}
