import React, { useState } from 'react';
import { ChevronDown, ChevronRight, Sparkles } from 'lucide-react';
import type { EditableThemeVariant, ThemeSeeds } from '../../../../types/ipc';
import { useTranslation } from '../../../../i18n';
import { shiftVariantHue } from '../lib/draftUtils';
import { ColorSeedInput } from './ColorSeedInput';

interface SeedFieldDef {
  key: keyof ThemeSeeds;
  label: string;
  hint: string;
  darkFallback: string;
  lightFallback: string;
  allowAlpha?: boolean;
}

/** 官方规范 Core 5 键：仅接受不透明 #rgb / #rrggbb（带 alpha 会被 Antigravity App 丢弃）。 */
const CORE_SEEDS: SeedFieldDef[] = [
  { key: 'background', label: 'background', hint: '背景色', darkFallback: '#0d111a', lightFallback: '#f5f7fb' },
  { key: 'foreground', label: 'foreground', hint: '正文文字', darkFallback: '#ebf0f8', lightFallback: '#142033' },
  { key: 'primary', label: 'primary', hint: '主题强调色', darkFallback: '#38bdf8', lightFallback: '#0284c7' },
  { key: 'primaryForeground', label: 'primaryForeground', hint: '按钮文字', darkFallback: '#061522', lightFallback: '#ffffff' },
  { key: 'codeForeground', label: 'codeForeground', hint: '行内代码', darkFallback: '#7dd3fc', lightFallback: '#0369a1' },
];

/** 官方规范 Extra 9 键：支持 #rrggbbaa 透明通道。 */
const EXTRA_SEEDS: SeedFieldDef[] = [
  { key: 'sidebar', label: 'sidebar', hint: '侧栏底色', darkFallback: '#0a0e16e0', lightFallback: '#edf2f9e6', allowAlpha: true },
  { key: 'card', label: 'card', hint: '卡片与输入框', darkFallback: '#151b29', lightFallback: '#ffffff', allowAlpha: true },
  { key: 'homeGlow', label: 'homeGlow', hint: '主页顶部光晕', darkFallback: '#38bdf82e', lightFallback: '#38bdf826', allowAlpha: true },
  { key: 'border', label: 'border', hint: '分割线', darkFallback: '#33415588', lightFallback: '#94a3b880', allowAlpha: true },
  { key: 'cardBorder', label: 'cardBorder', hint: '卡片边框', darkFallback: '#29354899', lightFallback: '#cbd5e199', allowAlpha: true },
  { key: 'link', label: 'link', hint: '链接色', darkFallback: '#60a5fa', lightFallback: '#2563eb', allowAlpha: true },
  { key: 'success', label: 'success', hint: '成功色', darkFallback: '#34d399', lightFallback: '#15803d', allowAlpha: true },
  { key: 'warning', label: 'warning', hint: '警告色', darkFallback: '#fbbf24', lightFallback: '#b45309', allowAlpha: true },
  { key: 'error', label: 'error', hint: '错误色', darkFallback: '#fb7185', lightFallback: '#dc2626', allowAlpha: true },
];

/** 官方规范高对比度模式（Strong Contrast）专属 4 键。 */
const STRONG_SEEDS: SeedFieldDef[] = [
  { key: 'sidebarStrong', label: 'sidebarStrong', hint: '高对比侧栏', darkFallback: '#05080f', lightFallback: '#e2e8f0', allowAlpha: true },
  { key: 'cardStrong', label: 'cardStrong', hint: '高对比卡片', darkFallback: '#182032', lightFallback: '#ffffff', allowAlpha: true },
  { key: 'borderStrong', label: 'borderStrong', hint: '高对比分割线', darkFallback: '#475569cc', lightFallback: '#64748bcc', allowAlpha: true },
  { key: 'cardBorderStrong', label: 'cardBorderStrong', hint: '高对比边框', darkFallback: '#475569cc', lightFallback: '#64748bcc', allowAlpha: true },
];

function SeedSection({
  title,
  fields,
  isDark,
  seeds,
  onSetSeed,
}: {
  title: string;
  fields: SeedFieldDef[];
  isDark: boolean;
  seeds: ThemeSeeds;
  onSetSeed: (key: keyof ThemeSeeds, value: string | undefined, recordUndo?: boolean) => void;
}) {
  return (
    <div className="space-y-2">
      <div className="px-0.5 text-[11px] font-semibold tracking-wide text-[var(--studio-text-muted)] uppercase">
        {title}
      </div>
      <div className="space-y-1.5">
        {fields.map((field) => (
          <ColorSeedInput
            key={field.key}
            label={field.label}
            hint={field.hint}
            value={seeds[field.key]}
            fallbackHex={isDark ? field.darkFallback : field.lightFallback}
            allowAlpha={field.allowAlpha}
            onChange={(val, recordUndo) => onSetSeed(field.key, val, recordUndo)}
          />
        ))}
      </div>
    </div>
  );
}

export const InspectorColorsTab: React.FC<{
  variant: EditableThemeVariant;
  onChangeVariant: (mutator: (v: EditableThemeVariant) => EditableThemeVariant, recordUndo?: boolean) => void;
}> = ({ variant, onChangeVariant }) => {
  const { s } = useTranslation();
  const [showStrong, setShowStrong] = useState(false);
  const isDark = variant.mode !== 'light';

  const setSeed = (key: keyof ThemeSeeds, value: string | undefined, recordUndo = true) => {
    onChangeVariant((prev) => ({ ...prev, seeds: { ...prev.seeds, [key]: value } }), recordUndo);
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_18%,transparent)] px-3 py-2">
        <div className="flex items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-primary)]">
          <Sparkles size={13} className="text-[var(--studio-text-accent)]" />
          <span>{s.themeWorkbenchHueShift}</span>
        </div>
        <div className="flex items-center gap-1">
          {[-24, -12, 12, 24].map((deg) => (
            <button
              key={deg}
              type="button"
              onClick={() => onChangeVariant((prev) => shiftVariantHue(prev, deg))}
              className="cursor-pointer rounded-md border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-primary)]"
            >
              {deg > 0 ? `+${deg}°` : `${deg}°`}
            </button>
          ))}
        </div>
      </div>

      <SeedSection title={s.themeWorkbenchGroupCore} fields={CORE_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />
      <SeedSection title={s.themeWorkbenchGroupExtra} fields={EXTRA_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />

      <button
        type="button"
        onClick={() => setShowStrong(!showStrong)}
        className="flex w-full cursor-pointer items-center justify-between rounded-xl border border-[var(--md-sys-color-outline-variant)]/70 px-3 py-2 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]"
      >
        <span>{s.themeWorkbenchGroupStrong}</span>
        {showStrong ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
      </button>

      {showStrong && (
        <SeedSection title="*Strong" fields={STRONG_SEEDS} isDark={isDark} seeds={variant.seeds} onSetSeed={setSeed} />
      )}
    </div>
  );
};
