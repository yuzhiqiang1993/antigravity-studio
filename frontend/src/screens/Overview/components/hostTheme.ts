/**
 * 宿主品牌色与拓扑光缆色彩规范
 *
 * 1:1 对齐 CMP `StudioThemeColors.hostBrandColor` / `hostTopologyColors` / `modelBrandColor`
 * 与 `deeperServingStreamerColor`，确保明暗双主题下四大宿主色系独立、绝不近色混淆。
 */

import type { HostKey } from '../types';

export interface HostTopologyColors {
  /** 发流穿透期光缆主管道颜色（从左到右） */
  forwardPipe: string;
  /** 发流穿透期微柔光外晕 */
  forwardGlow: string;
  /** 发流穿透期高能流光球粒子颜色 */
  forwardBall: string;
  /** 模型思考期端点聚能呼吸光环色 */
  thinking: string;
  /** 响应回传期光缆主管道颜色（从右到左） */
  returnPipe: string;
  /** 响应回传期微柔光外晕 */
  returnGlow: string;
  /** 响应回传期高能流光球粒子颜色 */
  returnBall: string;
  /** 该宿主静息时的底层占位虚线颜色 */
  passiveDash: string;
}

function rgba(hex: string, alpha: number): string {
  const normalized = hex.replace('#', '');
  const r = Number.parseInt(normalized.slice(0, 2), 16);
  const g = Number.parseInt(normalized.slice(2, 4), 16);
  const b = Number.parseInt(normalized.slice(4, 6), 16);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/**
 * 宿主官方品牌基准色（用于宿主卡片图标、文字强调等，在明暗主题下均具备高对比度）
 */
export function hostBrandColor(hostType: HostKey | null, isDark: boolean): string {
  switch (hostType) {
    case 'app':
      return isDark ? '#60A5FA' : '#2563EB';
    case 'extension':
      return isDark ? '#A855F7' : '#7C3AED';
    case 'cli':
      return isDark ? '#34D399' : '#059669';
    case 'ide':
      return isDark ? '#FB923C' : '#EA580C';
    default:
      return isDark ? '#94A3B8' : '#64748B';
  }
}

/**
 * 获取指定宿主的拓扑大盘光缆与流光球色彩配置
 *
 * 色彩设计原则（四分独立大色系，杜绝近色混淆）：
 * 1. APP (Antigravity 2.0)：经典科技蓝 (Blue)，发流 60A5FA/2563EB，回传 柔光冰蓝 93C5FD/1D4ED8；
 * 2. EXTENSION (VS Code 插件)：炫彩亮紫 (Purple/Violet)，发流 A855F7/7C3AED，回传 极光亮紫 C084FC/6D28D9；
 * 3. CLI (命令行终端)：极客终端绿 (Emerald)，发流 34D399/059669，回传 极光薄荷 6EE7B7/047857；
 * 4. IDE (核心 IDE)：活力暖橙 (Orange)，发流 FB923C/EA580C，回传 晨曦暖橙 FDBA74/C2410C。
 */
export function hostTopologyColors(hostType: HostKey | null, isDark: boolean): HostTopologyColors {
  switch (hostType) {
    case 'app':
      return isDark
        ? {
            forwardPipe: '#60A5FA',
            forwardGlow: rgba('#60A5FA', 0.35),
            forwardBall: '#60A5FA',
            thinking: '#60A5FA',
            returnPipe: '#93C5FD',
            returnGlow: rgba('#93C5FD', 0.35),
            returnBall: '#93C5FD',
            passiveDash: rgba('#60A5FA', 0.48),
          }
        : {
            forwardPipe: '#2563EB',
            forwardGlow: rgba('#2563EB', 0.25),
            forwardBall: '#2563EB',
            thinking: '#2563EB',
            returnPipe: '#1D4ED8',
            returnGlow: rgba('#1D4ED8', 0.25),
            returnBall: '#1D4ED8',
            passiveDash: rgba('#2563EB', 0.52),
          };

    case 'extension':
      return isDark
        ? {
            forwardPipe: '#A855F7',
            forwardGlow: rgba('#A855F7', 0.35),
            forwardBall: '#A855F7',
            thinking: '#A855F7',
            returnPipe: '#C084FC',
            returnGlow: rgba('#C084FC', 0.35),
            returnBall: '#C084FC',
            passiveDash: rgba('#A855F7', 0.48),
          }
        : {
            forwardPipe: '#7C3AED',
            forwardGlow: rgba('#7C3AED', 0.25),
            forwardBall: '#7C3AED',
            thinking: '#7C3AED',
            returnPipe: '#6D28D9',
            returnGlow: rgba('#6D28D9', 0.25),
            returnBall: '#6D28D9',
            passiveDash: rgba('#7C3AED', 0.52),
          };

    case 'cli':
      return isDark
        ? {
            forwardPipe: '#34D399',
            forwardGlow: rgba('#34D399', 0.35),
            forwardBall: '#34D399',
            thinking: '#34D399',
            returnPipe: '#6EE7B7',
            returnGlow: rgba('#6EE7B7', 0.35),
            returnBall: '#6EE7B7',
            passiveDash: rgba('#34D399', 0.48),
          }
        : {
            forwardPipe: '#059669',
            forwardGlow: rgba('#059669', 0.25),
            forwardBall: '#059669',
            thinking: '#059669',
            returnPipe: '#047857',
            returnGlow: rgba('#047857', 0.25),
            returnBall: '#047857',
            passiveDash: rgba('#059669', 0.52),
          };

    case 'ide':
    default:
      return isDark
        ? {
            forwardPipe: '#FB923C',
            forwardGlow: rgba('#FB923C', 0.35),
            forwardBall: '#FB923C',
            thinking: '#FB923C',
            returnPipe: '#FDBA74',
            returnGlow: rgba('#FDBA74', 0.35),
            returnBall: '#FDBA74',
            passiveDash: rgba('#FB923C', 0.48),
          }
        : {
            forwardPipe: '#EA580C',
            forwardGlow: rgba('#EA580C', 0.25),
            forwardBall: '#EA580C',
            thinking: '#EA580C',
            returnPipe: '#C2410C',
            returnGlow: rgba('#C2410C', 0.25),
            returnBall: '#C2410C',
            passiveDash: rgba('#EA580C', 0.52),
          };
  }
}

/**
 * 根据模型名称推导品牌色（1:1 对齐 CMP `StudioThemeColors.modelBrandColor`）
 */
export function modelBrandColor(modelName: string, isDark: boolean): string {
  const lower = String(modelName ?? '').toLowerCase();
  if (lower.includes('gemini')) return isDark ? '#60A5FA' : '#1D4ED8';
  if (lower.includes('claude')) return isDark ? '#FBBF24' : '#B45309';
  if (lower.includes('gpt')) return isDark ? '#34D399' : '#047857';
  if (lower.includes('deepseek')) return isDark ? '#818CF8' : '#4338CA';
  if (lower.includes('qwen') || lower.includes('通义')) return isDark ? '#C084FC' : '#6D28D9';
  if (lower.includes('llama') || lower.includes('meta')) return isDark ? '#38BDF8' : '#0369A1';
  return isDark ? '#94A3B8' : '#475569';
}

/**
 * 计算比当前主题色更深一个层次的流光颜色（1:1 对齐 CMP `deeperServingStreamerColor`）
 * - 浅色模式：主题色加深至 70%，在浅底上呈现对比鲜明的高级流光线；
 * - 深色模式：保持纯正饱满的高亮主题色。
 */
export function deeperServingStreamerColor(primaryHex: string, isDark: boolean): string {
  if (isDark) return primaryHex;
  const normalized = primaryHex.replace('#', '');
  if (normalized.length !== 6) return primaryHex;
  const scale = (channel: number) => Math.max(0, Math.min(255, Math.round(channel * 0.7)));
  const r = scale(Number.parseInt(normalized.slice(0, 2), 16));
  const g = scale(Number.parseInt(normalized.slice(2, 4), 16));
  const b = scale(Number.parseInt(normalized.slice(4, 6), 16));
  return `#${[r, g, b].map((v) => v.toString(16).padStart(2, '0')).join('')}`;
}

/** 主题主色（读取 CSS 变量，回退到默认天蓝） */
export function themePrimary(): string {
  if (typeof window === 'undefined') return '#0284C7';
  const value = getComputedStyle(document.documentElement).getPropertyValue('--md-sys-color-primary').trim();
  return value || '#0284C7';
}

/** 当前是否处于暗色主题（以 html.dark 类为唯一真理源，1:1 对齐 CMP `MaterialTheme.isDark`） */
export function isDarkTheme(): boolean {
  if (typeof document === 'undefined') return false;
  return document.documentElement.classList.contains('dark');
}
