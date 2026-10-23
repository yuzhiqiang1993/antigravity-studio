import React from 'react';
import { StudioCheckbox, type StudioCheckboxProps } from '../../components/StudioCheckbox';
import { StudioTextField, type StudioTextFieldProps, type StudioInputClearButtonProps } from '../../components/StudioTextField';
import { StudioSwitch, type StudioSwitchProps } from '../../components/StudioSwitch';
import { StudioSegmented } from '../../components/StudioSegmented';

export { StudioCheckbox, StudioTextField, StudioSwitch };
export type { StudioCheckboxProps, StudioTextFieldProps, StudioSwitchProps, StudioInputClearButtonProps };

export interface StudioSegmentedItem<T> {
  key: T;
  label: React.ReactNode;
  badge?: string | null;
}

export function StudioSegmentedControl<T extends string | number | boolean>({
  items, selectedKey, onSelect, height = 32, equalWidth, className,
}: {
  items: StudioSegmentedItem<T>[]; selectedKey: T; onSelect: (key: T) => void;
  height?: number; equalWidth?: boolean; className?: string;
}) {
  return (
    <StudioSegmented<T>
      options={items.map((it) => {
        const n = it.badge != null && it.badge !== '' ? Number(it.badge) : NaN;
        const isNum = Number.isFinite(n);
        return { value: it.key, label: it.label, count: isNum ? n : undefined, badge: isNum ? undefined : (it.badge ?? undefined) };
      })}
      value={selectedKey}
      onChange={(val) => onSelect(items.find((it) => it.key === val)?.key ?? val)}
      size={height <= 28 ? 'xs' : height <= 32 ? 'sm' : 'md'}
      height={height}
      equalWidth={equalWidth}
      className={className}
    />
  );
}
