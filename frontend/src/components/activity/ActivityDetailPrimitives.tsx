import React from 'react';
import { Check, Copy } from 'lucide-react';
import { SURFACE_CARD, SURFACE_SUNKEN, OUTLINE, TEXT_PRIMARY, TEXT_TERTIARY } from '../../domain/activity/activityDetailHelpers';

/** 标题 + 分隔线 + 内容。 */
export const SectionCard: React.FC<{
  title: React.ReactNode;
  tone?: string;
  children: React.ReactNode;
}> = ({ title, tone, children }) => (
  <section
    className="rounded-xl border"
    style={{
      backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)`,
      borderColor: `color-mix(in srgb, ${OUTLINE} 60%, transparent)`,
    }}
  >
    <div className="px-3.5 pt-3.5">
      <h3 className="text-xs font-bold" style={{ color: tone ?? TEXT_PRIMARY }}>
        {title}
      </h3>
      <div className="mt-2 border-t" style={{ borderColor: `color-mix(in srgb, ${OUTLINE} 50%, transparent)` }} />
    </div>
    <div className="space-y-2 px-3.5 pb-3.5 pt-2.5">{children}</div>
  </section>
);

/** 左标签右值，值可等宽/着色。 */
export const DetailRow: React.FC<{
  name: React.ReactNode;
  value: React.ReactNode;
  mono?: boolean;
  tone?: string;
}> = ({ name, value, mono, tone }) => (
  <div className="flex items-start justify-between gap-3 text-xs">
    <span className="shrink-0" style={{ color: TEXT_TERTIARY }}>
      {name}
    </span>
    <span
      className={`min-w-0 break-all text-right font-semibold ${mono ? 'font-mono select-text' : ''}`}
      style={{ color: tone ?? TEXT_PRIMARY }}
    >
      {value}
    </span>
  </div>
);

/** 小标签 + 数值。 */
export const MetricTile: React.FC<{
  label: React.ReactNode;
  value: React.ReactNode;
  tone?: string;
  emphasis?: boolean;
}> = ({ label, value, tone, emphasis }) => (
  <div
    className="rounded-lg border px-2 py-1.5"
    style={{
      backgroundColor: emphasis
        ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #DBEAFE) 50%, transparent)'
        : SURFACE_CARD,
      borderColor: `color-mix(in srgb, ${OUTLINE} 50%, transparent)`,
    }}
  >
    <div className="text-[10px]" style={{ color: TEXT_TERTIARY }}>
      {label}
    </div>
    <div
      className="mt-0.5 font-mono text-sm font-bold"
      style={{ color: tone ?? (emphasis ? 'var(--md-sys-color-on-primary-container, #075985)' : TEXT_PRIMARY) }}
    >
      {value}
    </div>
  </div>
);

interface CopyableTargetProps {
  text: string;
  prefix?: string;
  copyTitle: string;
  buttonLabel: string;
  copied: boolean;
  onCopy: (text: string) => void;
}

export function CopyableTarget({ text, prefix, copyTitle, buttonLabel, copied, onCopy }: CopyableTargetProps) {
  return (
    <div className="relative">
      <pre
        className="select-text whitespace-pre-wrap break-all rounded-md border p-2.5 pr-14 font-mono text-[11px]"
        style={{
          backgroundColor: SURFACE_SUNKEN,
          borderColor: OUTLINE,
          color: 'var(--md-sys-color-on-surface, #0F172A)',
        }}
      >
        {prefix}{text}
      </pre>
      <button
        type="button"
        onClick={() => onCopy(text)}
        className="absolute right-2 top-2 flex cursor-pointer items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[10px]"
        style={{ backgroundColor: SURFACE_CARD, borderColor: OUTLINE, color: TEXT_TERTIARY }}
        title={copyTitle}
      >
        {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
        <span>{buttonLabel}</span>
      </button>
    </div>
  );
}
