import { useState } from 'react';
import {
  ChevronDown,
  Trash2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/ui/StudioMenu';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatTokenDisplay, INPUT_TOKEN_LIMIT_OPTIONS, OUTPUT_TOKEN_LIMIT_OPTIONS } from '../../../domain/model/providerUtils';
import type { CatalogModelConfig, ProviderProtocol } from '../../../domain/model/types';
import { CustomTokenInputDialog } from './CustomTokenInputDialog';

export interface CatalogModelRowCardProps {
  config: CatalogModelConfig;
  isChecked: boolean;
  isSingleMode: boolean;
  protocol: ProviderProtocol;
  onToggleCheck: () => void;
  onConfigureReasoning: () => void;
  onUpdateModelConfig: (config: CatalogModelConfig) => void;
  onRemoveModel: () => void;
  onTestModel: () => void;
}

export function useCatalogTokenInputs(props: CatalogModelRowCardProps) {
  const { config, isChecked } = props;

  const { s } = useTranslation();
  const [inputMenuOpen, setInputMenuOpen] = useState(false);
  const [outputMenuOpen, setOutputMenuOpen] = useState(false);
  const [tokenDialogTarget, setTokenDialogTarget] = useState<'input' | 'output' | null>(null);
  const [customValue, setCustomValue] = useState('');
  const isInputMissing = isChecked && (!config.inputTokenLimit || config.inputTokenLimit <= 0);
  const isOutputMissing = isChecked && (!config.outputTokenLimit || config.outputTokenLimit <= 0);

  return {
    s, inputMenuOpen, setInputMenuOpen, outputMenuOpen, setOutputMenuOpen, tokenDialogTarget,
    setTokenDialogTarget, customValue, setCustomValue, isInputMissing, isOutputMissing,
  };
}

export function renderInputLimit(props: CatalogModelRowCardProps, tokens: ReturnType<typeof useCatalogTokenInputs>) {
  const { config, onUpdateModelConfig } = props;
  const {
    s, inputMenuOpen, setInputMenuOpen, setTokenDialogTarget, setCustomValue, isInputMissing,
  } = tokens;

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setInputMenuOpen((open) => !open)}
        className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
        style={{
          backgroundColor: isInputMissing
            ? 'var(--studio-badge-warning-bg, #FBF0D9)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
          borderColor: isInputMissing
            ? 'var(--studio-badge-warning-border)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
          color: isInputMissing ? 'var(--studio-badge-warning-fg, #78350F)' : 'var(--md-sys-color-on-surface, #0F172A)',
          fontWeight: isInputMissing ? 600 : 400,
        }}
      >
        {`${s.providerInputTokenPrefix.replace('$label', formatTokenDisplay(config.inputTokenLimit, s.commonNotSet))}${isInputMissing ? ' *' : ''}`}
        <ChevronDown size={14} />
      </button>

      <StudioDropdownMenu
        open={inputMenuOpen}
        onClose={() => setInputMenuOpen(false)}
        minWidth={140}
      >
        {INPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
          <StudioDropdownMenuItem
            key={option.limit}
            text={option.label}
            onClick={() => {
              setInputMenuOpen(false);
              onUpdateModelConfig({
                ...config,
                inputTokenLimit: option.limit,
                inputTokenLimitSource: 'configured',
              });
            }}
          />
        ))}
        <StudioMenuDivider />
        <StudioDropdownMenuItem
          text={s.providerCustomTokenOption}
          onClick={() => {
            setInputMenuOpen(false);
            setTokenDialogTarget('input');
            setCustomValue('');
          }}
        />
        {config.inputTokenLimit !== null && config.inputTokenLimit !== undefined && (
          <StudioDropdownMenuItem
            isDestructive
            leadingIcon={<Trash2 size={14} />}
            text={s.providerClearTokenOption}
            onClick={() => {
              setInputMenuOpen(false);
              onUpdateModelConfig({
                ...config,
                inputTokenLimit: null,
                inputTokenLimitSource: 'unknown',
              });
            }}
          />
        )}
      </StudioDropdownMenu>
    </div>
  );
}

export function renderOutputLimit(props: CatalogModelRowCardProps, tokens: ReturnType<typeof useCatalogTokenInputs>) {
  const { config, onUpdateModelConfig } = props;
  const {
    s, outputMenuOpen, setOutputMenuOpen, setTokenDialogTarget, setCustomValue,
    isOutputMissing,
  } = tokens;

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOutputMenuOpen((open) => !open)}
        className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border px-2 text-[10px] transition-colors hover:brightness-[1.03]"
        style={{
          backgroundColor: isOutputMissing
            ? 'var(--studio-badge-warning-bg, #FBF0D9)'
            : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 50%, transparent)',
          borderColor: isOutputMissing
            ? 'var(--studio-badge-warning-border)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)',
          color: isOutputMissing ? 'var(--studio-badge-warning-fg, #78350F)' : 'var(--md-sys-color-on-surface, #0F172A)',
          fontWeight: isOutputMissing ? 600 : 400,
        }}
      >
        {`${s.providerOutputTokenPrefix.replace('$label', formatTokenDisplay(config.outputTokenLimit, s.commonNotSet))}${isOutputMissing ? ' *' : ''}`}
        <ChevronDown size={14} />
      </button>

      <StudioDropdownMenu
        open={outputMenuOpen}
        onClose={() => setOutputMenuOpen(false)}
        minWidth={140}
      >
        {OUTPUT_TOKEN_LIMIT_OPTIONS.map((option) => (
          <StudioDropdownMenuItem
            key={option.limit}
            text={option.label}
            onClick={() => {
              setOutputMenuOpen(false);
              onUpdateModelConfig({
                ...config,
                outputTokenLimit: option.limit,
                outputTokenLimitSource: 'configured',
              });
            }}
          />
        ))}
        <StudioMenuDivider />
        <StudioDropdownMenuItem
          text={s.providerCustomTokenOption}
          onClick={() => {
            setOutputMenuOpen(false);
            setTokenDialogTarget('output');
            setCustomValue('');
          }}
        />
        {config.outputTokenLimit !== null && config.outputTokenLimit !== undefined && (
          <StudioDropdownMenuItem
            isDestructive
            leadingIcon={<Trash2 size={14} />}
            text={s.providerClearTokenOption}
            onClick={() => {
              setOutputMenuOpen(false);
              onUpdateModelConfig({
                ...config,
                outputTokenLimit: null,
                outputTokenLimitSource: 'unknown',
              });
            }}
          />
        )}
      </StudioDropdownMenu>
    </div>
  );
}

export function renderTokenDialog(props: CatalogModelRowCardProps, tokens: ReturnType<typeof useCatalogTokenInputs>) {
  const { config, onUpdateModelConfig } = props;
  const { s, tokenDialogTarget, setTokenDialogTarget, customValue, setCustomValue } = tokens;

  return (
    <>
      {tokenDialogTarget !== null && (
        <CustomTokenInputDialog
          title={
            tokenDialogTarget === 'input'
              ? fillTemplate(s.providerCustomInputTokenTitle, { model: config.name })
              : fillTemplate(s.providerCustomOutputTokenTitle, { model: config.name })
          }
          initialValue={tokenDialogTarget === 'input' ? config.inputTokenLimit ?? null : config.outputTokenLimit ?? null}
          value={customValue}
          onValueChange={setCustomValue}
          onConfirm={(parsed) => {
            if (tokenDialogTarget === 'input') {
              onUpdateModelConfig({
                ...config,
                inputTokenLimit: parsed,
                inputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            } else {
              onUpdateModelConfig({
                ...config,
                outputTokenLimit: parsed,
                outputTokenLimitSource: parsed !== null ? 'configured' : 'unknown',
              });
            }
            setTokenDialogTarget(null);
          }}
          onDismiss={() => setTokenDialogTarget(null)}
        />
      )}
    </>
  );
}
