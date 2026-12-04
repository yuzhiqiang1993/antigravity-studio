import React, { useState } from 'react';
import { ChevronDown, Plus, SlidersHorizontal, Trash2 } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../../components/StudioButton';
import { StudioSegmented } from '../../components/StudioSegmented';
import { StudioTextField } from '../../components/StudioTextField';
import { StatusBadge } from '../../components/StatusBadge';
import { validateCustomFlagKey } from './hostExperimentCatalog';

interface CustomFlagOverridesCardProps {
  entries: Array<{ key: string; value: boolean }>;
  disabled?: boolean;
  onUpsert: (key: string, value: boolean) => Promise<void> | void;
  onDelete: (key: string) => Promise<void> | void;
}

export const CustomFlagOverridesCard: React.FC<CustomFlagOverridesCardProps> = ({
  entries,
  disabled = false,
  onUpsert,
  onDelete,
}) => {
  const { t, s } = useTranslation();
  const [expanded, setExpanded] = useState(entries.length > 0);
  const [draftKey, setDraftKey] = useState('');
  const [draftVal, setDraftVal] = useState<'true' | 'false'>('true');
  const [inputError, setInputError] = useState<string | null>(null);

  const handleAdd = async () => {
    const check = validateCustomFlagKey(draftKey);
    if (!check.ok) {
      setInputError(
        check.reason === 'empty' ? s.hostExpCustomInvalidEmpty : s.hostExpCustomInvalidFormat,
      );
      return;
    }
    setInputError(null);
    await onUpsert(check.key, draftVal === 'true');
    setDraftKey('');
  };

  return (
    <section className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-xs">
      <button
        type="button"
        onClick={() => setExpanded((prev) => !prev)}
        className="flex w-full cursor-pointer items-center justify-between px-5 py-3.5 text-left transition-colors hover:bg-[var(--md-sys-color-surface-container-low)]/60 rounded-2xl"
      >
        <div className="flex items-center gap-2.5 min-w-0">
          <SlidersHorizontal
            size={17}
            className="shrink-0 text-[var(--md-sys-color-primary)]"
          />
          <span className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
            {s.hostExpCustomTitle}
          </span>
          {entries.length > 0 && (
            <StatusBadge
              size="sm"
              variant="info"
              showDot={false}
              label={t('hostExpCustomCountBadge', { count: entries.length })}
            />
          )}
        </div>
        <ChevronDown
          size={17}
          className={clsx(
            'shrink-0 text-[var(--md-sys-color-on-surface-variant)] transition-transform duration-200',
            expanded && 'rotate-180',
          )}
        />
      </button>

      {expanded && (
        <CustomFlagOverridesBody
          entries={entries}
          disabled={disabled}
          draftKey={draftKey}
          draftVal={draftVal}
          inputError={inputError}
          onDraftKeyChange={(val) => {
            setDraftKey(val);
            if (inputError) setInputError(null);
          }}
          onDraftValChange={setDraftVal}
          onAdd={() => void handleAdd()}
          onUpsert={onUpsert}
          onDelete={onDelete}
        />
      )}
    </section>
  );
};

interface CustomFlagOverridesBodyProps {
  entries: Array<{ key: string; value: boolean }>;
  disabled: boolean;
  draftKey: string;
  draftVal: 'true' | 'false';
  inputError: string | null;
  onDraftKeyChange: (val: string) => void;
  onDraftValChange: (val: 'true' | 'false') => void;
  onAdd: () => void;
  onUpsert: (key: string, value: boolean) => Promise<void> | void;
  onDelete: (key: string) => Promise<void> | void;
}

const CustomFlagOverridesBody: React.FC<CustomFlagOverridesBodyProps> = ({
  entries,
  disabled,
  draftKey,
  draftVal,
  inputError,
  onDraftKeyChange,
  onDraftValChange,
  onAdd,
  onUpsert,
  onDelete,
}) => {
  const { s } = useTranslation();
  return (
    <div className="border-t border-[var(--md-sys-color-outline-variant)]/70 px-5 py-4 space-y-3.5">
      <p className="text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.hostExpCustomDesc}
      </p>

      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-[220px] flex-1">
          <StudioTextField
            value={draftKey}
            onValueChange={onDraftKeyChange}
            onEnter={onAdd}
            placeholder={s.hostExpCustomPlaceholder}
            isError={Boolean(inputError)}
            disabled={disabled}
            height={34}
            fontSize={12}
            inputClassName="font-mono"
            surface="card"
          />
        </div>

        <StudioSegmented<'true' | 'false'>
          size="sm"
          value={draftVal}
          onChange={onDraftValChange}
          options={[
            { value: 'true', label: 'true' },
            { value: 'false', label: 'false' },
          ]}
        />

        <StudioButton
          size="sm"
          variant="tonal"
          icon={<Plus size={14} />}
          disabled={disabled}
          onClick={onAdd}
        >
          {s.hostExpCustomAddBtn}
        </StudioButton>
      </div>

      {inputError && (
        <p className="text-[11px] text-[var(--md-sys-color-error)]">{inputError}</p>
      )}

      {entries.length === 0 ? (
        <div className="rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)]/80 px-4 py-3 text-center text-xs text-[var(--md-sys-color-on-surface-variant)]">
          {s.hostExpCustomEmpty}
        </div>
      ) : (
        <div className="divide-y divide-[var(--md-sys-color-outline-variant)]/60 rounded-xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)]/50">
          {entries.map((item) => (
            <div
              key={item.key}
              className="flex items-center justify-between gap-3 px-3.5 py-2.5"
            >
              <code className="min-w-0 truncate font-mono text-xs font-medium text-[var(--md-sys-color-on-surface)]">
                {item.key}
              </code>
              <div className="flex shrink-0 items-center gap-2">
                <StudioSegmented<'true' | 'false'>
                  size="xs"
                  value={item.value ? 'true' : 'false'}
                  onChange={(val) => {
                    if (disabled) return;
                    void onUpsert(item.key, val === 'true');
                  }}
                  options={[
                    { value: 'true', label: 'true', disabled },
                    { value: 'false', label: 'false', disabled },
                  ]}
                />
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => void onDelete(item.key)}
                  aria-label={`${s.hostExpCustomRemoveLabel} ${item.key}`}
                  className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--md-sys-color-error)] disabled:cursor-not-allowed disabled:opacity-40"
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
