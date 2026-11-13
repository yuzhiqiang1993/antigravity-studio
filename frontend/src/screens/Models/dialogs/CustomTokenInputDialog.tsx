import React, { useMemo, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { fillTemplate, formatTokenDisplay } from '../providerUtils';

/** 自定义 Token 输入弹窗（1:1 对齐 CMP `CustomTokenInputDialog`）。 */
export const CustomTokenInputDialog: React.FC<{
  title: string;
  initialValue: number | null;
  value: string;
  onValueChange: (value: string) => void;
  onConfirm: (parsed: number | null) => void;
  onDismiss: () => void;
}> = ({ title, initialValue, value, onValueChange, onConfirm, onDismiss }) => {
  const { s } = useTranslation();
  const [text, setText] = useState(() => (initialValue !== null ? formatTokenDisplay(initialValue, '') : ''));

  const parsed = useMemo(() => {
    const current = value !== '' ? value : text;
    if (current.trim() === '') return null;
    const clean = current.trim().toLowerCase().replace(/,/g, '').replace(/_/g, '');
    if (clean.endsWith('m')) {
      const num = Number.parseFloat(clean.slice(0, -1));
      return Number.isFinite(num) ? Math.trunc(num * 1_048_576) : null;
    }
    if (clean.endsWith('k')) {
      const num = Number.parseFloat(clean.slice(0, -1));
      return Number.isFinite(num) ? Math.trunc(num * 1024) : null;
    }
    return /^\d+$/.test(clean) ? Number.parseInt(clean, 10) : null;
  }, [value, text]);

  const currentValue = value !== '' ? value : text;

  return (
    <StudioDialogScaffold
      title={title}
      maxWidth={420}
      zIndex={10100}
      onDismiss={onDismiss}
      actions={
        <>
          <StudioButton
            variant="outlined"
            size="sm"
            onClick={onDismiss}
          >
            {s.commonCancel}
          </StudioButton>
          <StudioButton
            variant="primary"
            size="sm"
            disabled={currentValue.trim() !== '' && (parsed === null || parsed <= 0)}
            onClick={() => {
              onConfirm(currentValue.trim() === '' ? null : parsed);
              onDismiss();
            }}
          >
            {s.commonConfirm}
          </StudioButton>
        </>
      }
    >
      <div className="flex flex-col gap-1.5 pt-1">
        <input
          value={currentValue}
          onChange={(event) => {
            setText(event.target.value);
            onValueChange(event.target.value);
          }}
          placeholder={s.providerCustomTokenPlaceholder}
          className="h-10 w-full rounded-lg border px-3 text-[13px] outline-none"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        />
        <div className="flex w-full items-center justify-between gap-2">
          <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {s.providerCustomTokenHint}
          </span>
          {parsed !== null && parsed > 0 && (
            <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}>
              {fillTemplate(s.providerCustomTokenParsed, { tokens: parsed })}
            </span>
          )}
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
