import React from 'react';
import { Sparkles, Brain, Boxes, Terminal, Cloud, Server } from 'lucide-react';
import type { ModelBrandDescriptor, ModelBrandId } from '../types';

/**
 * 模型品牌定义表（1:1 对齐 CMP `ModelBrand` 枚举）。
 *
 * 颜色统一走 `index.css` 已就绪的 `--studio-brand-*` 变量，暗色主题自动跟随。
 */
export const MODEL_BRANDS: Record<ModelBrandId, ModelBrandDescriptor & { Icon: React.ComponentType<{ size?: number | string; className?: string }> }> = {
  GEMINI: { id: 'GEMINI', brandName: 'Google DeepMind', colorVar: 'var(--studio-brand-gemini)', Icon: Sparkles },
  CLAUDE: { id: 'CLAUDE', brandName: 'Anthropic', colorVar: 'var(--studio-brand-claude)', Icon: Brain },
  OPENAI: { id: 'OPENAI', brandName: 'OpenAI', colorVar: 'var(--studio-brand-openai)', Icon: Boxes },
  DEEPSEEK: { id: 'DEEPSEEK', brandName: 'DeepSeek', colorVar: 'var(--studio-brand-deepseek)', Icon: Terminal },
  QWEN: { id: 'QWEN', brandName: 'Alibaba Cloud', colorVar: 'var(--studio-brand-qwen)', Icon: Cloud },
  CUSTOM: { id: 'CUSTOM', brandName: 'Custom Model', colorVar: 'var(--studio-brand-custom)', Icon: Server },
};

export interface ModelBrandHints {
  vendor?: string | null;
  apiProvider?: string | null;
  modelId?: string | null;
}

function matchBrandFromModelText(text: string): ModelBrandId | null {
  const lower = text.toLowerCase();
  if (lower.includes('gemini')) return 'GEMINI';
  if (
    lower.includes('claude') ||
    lower.includes('sonnet') ||
    lower.includes('opus') ||
    lower.includes('haiku')
  ) {
    return 'CLAUDE';
  }
  if (lower.includes('gpt') || /\bo1\b|\bo3\b|chatgpt/.test(lower)) {
    return 'OPENAI';
  }
  if (lower.includes('deepseek')) return 'DEEPSEEK';
  if (lower.includes('qwen')) return 'QWEN';
  return null;
}

function matchBrandFromProtocolHints(vendor?: string | null, apiProvider?: string | null): ModelBrandId | null {
  const signal = `${vendor ?? ''} ${apiProvider ?? ''}`.toLowerCase();
  if (!signal.trim()) return null;
  if (signal.includes('google') || signal.includes('gemini') || signal.includes('vertex')) return 'GEMINI';
  if (signal.includes('anthropic') || signal.includes('claude')) return 'CLAUDE';
  if (signal.includes('openai') && !signal.includes('compatible')) return 'OPENAI';
  if (signal.includes('deepseek')) return 'DEEPSEEK';
  if (signal.includes('qwen') || signal.includes('alibaba')) return 'QWEN';
  return null;
}

/**
 * 依据模型名称与协议归属元数据推断品牌（1:1 对齐 CMP `ModelBrand.fromModelName` + 协议回退）。
 *
 * 优先识别模型自身名称/ID 家族标记；若名称未含家族词（如 `Orchestrator (Argon)`），
 * 再依据 `provider_vendor` / `catalog_api_provider` 判定品牌。
 */
export function resolveModelBrand(name: string, hints?: ModelBrandHints): ModelBrandId {
  return (
    matchBrandFromModelText(`${name || ''} ${hints?.modelId ?? ''}`) ??
    matchBrandFromProtocolHints(hints?.vendor, hints?.apiProvider) ??
    'CUSTOM'
  );
}

export interface ModelBrandChipProps {
  brand: ModelBrandId;
  /** 图标容器尺寸，默认 36px（1:1 对齐 CMP 卡片头 36dp 微胶囊） */
  size?: number;
  className?: string;
}

/**
 * 品牌微胶囊图标（1:1 对齐 CMP `UniversalModelCard` 头部）：
 * 10px 圆角容器 + 12% 品牌色底 + 品牌色图标。
 */
export const ModelBrandChip: React.FC<ModelBrandChipProps> = ({ brand, size = 36, className }) => {
  const descriptor = MODEL_BRANDS[brand] ?? MODEL_BRANDS.CUSTOM;
  const { Icon } = descriptor;
  const iconSize = Math.round(size * 0.56);

  return (
    <div
      className={`flex shrink-0 items-center justify-center rounded-[10px] ${className ?? ''}`}
      style={{
        width: size,
        height: size,
        backgroundColor: `color-mix(in srgb, ${descriptor.colorVar} 12%, transparent)`,
        color: descriptor.colorVar,
      }}
      title={descriptor.brandName}
    >
      <Icon size={iconSize} />
    </div>
  );
};

/** 品牌展示名（用于卡片副标题兜底）。 */
export function brandName(brand: ModelBrandId): string {
  return (MODEL_BRANDS[brand] ?? MODEL_BRANDS.CUSTOM).brandName;
}
