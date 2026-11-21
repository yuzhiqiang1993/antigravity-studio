import React, { useState } from 'react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';

/** 手动添加模型弹窗。 */

interface ManualAddModelDialogProps {
  existingIds: string[];
  initialId?: string;
  defaultVendor?: string;
  onDismiss: () => void;
  onConfirm: (id: string, name: string, vendor: string) => void;
}

function useManualModelDraft(props: ManualAddModelDialogProps) {
  const { existingIds, initialId, defaultVendor, onConfirm } = props;

  const { s } = useTranslation();
  const [inputId, setInputId] = useState(initialId ?? '');
  const [inputName, setInputName] = useState('');
  const [inputVendor, setInputVendor] = useState(defaultVendor ?? '');
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const trySubmit = () => {
    const trimmedId = inputId.trim();
    if (trimmedId === '') {
      setErrorMessage(s.providerModelIdRequired);
      return;
    }
    if (existingIds.includes(trimmedId)) {
      setErrorMessage(s.providerModelAlreadyExists);
      return;
    }
    onConfirm(trimmedId, inputName.trim(), inputVendor.trim());
  };

  const handleEnterSubmit = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter' && inputId.trim() !== '') {
      event.preventDefault();
      trySubmit();
    }
  };

  return {
    s, inputId, setInputId, inputName, setInputName, inputVendor, setInputVendor,
    errorMessage, setErrorMessage, trySubmit, handleEnterSubmit,
  };
}

export const ManualAddModelDialog: React.FC<ManualAddModelDialogProps> = (props) => {
  const { onDismiss } = props;

  const draft = useManualModelDraft(props);
  const {
    s, inputId, setInputId, inputName, setInputName, inputVendor, setInputVendor,
    errorMessage, setErrorMessage, trySubmit, handleEnterSubmit,
  } = draft;
  const fieldClass =
    'h-10 w-full rounded-lg border px-3 text-[13px] outline-none';

  return (
    <StudioDialogScaffold
      title={s.providerManualAddModelTitle}
      maxWidth={420}
      zIndex={10100}
      onDismiss={onDismiss}
      contentClassName="flex flex-col gap-3.5 pt-1"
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
            disabled={inputId.trim() === ''}
            onClick={trySubmit}
          >
            {s.providerAddAndSelect}
          </StudioButton>
        </>
      }
    >
      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          Model ID <span style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>*</span>
        </span>
        <input
          value={inputId}
          autoFocus
          onChange={(event) => {
            setInputId(event.target.value);
            if (errorMessage !== null) setErrorMessage(null);
          }}
          onKeyDown={handleEnterSubmit}
          placeholder={s.providerModelIdPlaceholder}
          className={fieldClass}
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        />
      </div>

      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {s.providerModelNamePlaceholder}
        </span>
        <input
          value={inputName}
          onChange={(event) => setInputName(event.target.value)}
          onKeyDown={handleEnterSubmit}
          placeholder={s.providerModelNamePlaceholder}
          className={fieldClass}
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        />
      </div>

      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {s.providerModelVendorPlaceholder}
        </span>
        <input
          value={inputVendor}
          onChange={(event) => setInputVendor(event.target.value)}
          onKeyDown={handleEnterSubmit}
          placeholder={s.providerModelVendorPlaceholder}
          className={fieldClass}
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        />
      </div>

      {errorMessage && (
        <span className="text-[12px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
          {errorMessage}
        </span>
      )}
    </StudioDialogScaffold>
  );
};
