import type React from 'react';

export const FieldLabel: React.FC<{ text: string; required?: boolean }> = ({ text, required }) => (
  <div className="flex items-center gap-1">
    <span className="text-[13.5px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
      {text}
    </span>
    {required && (
      <span className="text-[13.5px] font-bold" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
        *
      </span>
    )}
  </div>
);

/** 字段标题旁的浅色选填标记。 */
export function OptionalFieldBadge({ label }: { label: string }) {
  return (
    <span
      className="rounded px-1.5 py-0.5 text-[10px] font-medium"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 6%, transparent)',
        color: 'var(--md-sys-color-on-surface-variant, #475569)',
      }}
    >
      {label}
    </span>
  );
}
