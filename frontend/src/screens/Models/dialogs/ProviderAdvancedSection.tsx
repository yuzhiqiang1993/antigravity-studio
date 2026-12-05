import React from 'react';
import { ChevronRight } from 'lucide-react';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { useTranslation } from '../../../i18n';

export interface ProviderAdvancedFields {
  modelsEndpoint: string;
  onModelsEndpointChange: (value: string) => void;
  generateEndpoint: string;
  onGenerateEndpointChange: (value: string) => void;
  connectTimeoutSeconds: string;
  onConnectTimeoutSecondsChange: (value: string) => void;
  streamIdleTimeoutSeconds: string;
  onStreamIdleTimeoutSecondsChange: (value: string) => void;
  requestTimeoutSeconds: string;
  onRequestTimeoutSecondsChange: (value: string) => void;
  maxRetriesText: string;
  onMaxRetriesTextChange: (value: string) => void;
  isFetching: boolean;
}

export interface ProviderAdvancedSectionProps extends ProviderAdvancedFields {
  showAdvanced: boolean;
  onToggleAdvanced: () => void;
}

function ProviderNetworkFields(props: ProviderAdvancedSectionProps) {
  const {
    connectTimeoutSeconds, onConnectTimeoutSecondsChange, streamIdleTimeoutSeconds,
    onStreamIdleTimeoutSecondsChange, requestTimeoutSeconds, onRequestTimeoutSecondsChange,
    maxRetriesText, onMaxRetriesTextChange, isFetching,
  } = props;

  const { s } = useTranslation();
  const hintColor = 'var(--studio-text-muted, #4B5B70)';

  const networkRowPairs = [
    [
      {
        label: s.providerConnectTimeoutLabel,
        value: connectTimeoutSeconds,
        onChange: onConnectTimeoutSecondsChange,
        placeholder: '30',
        desc: s.providerConnectTimeoutDesc,
      },
      {
        label: s.providerStreamIdleTimeoutLabel,
        value: streamIdleTimeoutSeconds,
        onChange: onStreamIdleTimeoutSecondsChange,
        placeholder: '600',
        desc: s.providerStreamIdleTimeoutDesc,
      },
    ],
    [
      {
        label: s.providerRequestTimeoutLabel,
        value: requestTimeoutSeconds,
        onChange: onRequestTimeoutSecondsChange,
        placeholder: '600',
        desc: s.providerRequestTimeoutDesc,
      },
      {
        label: s.providerMaxRetriesLabel,
        value: maxRetriesText,
        onChange: onMaxRetriesTextChange,
        placeholder: '2',
        desc: s.providerMaxRetriesDesc,
        maxDigitsValue: 10,
      },
    ],
  ] as const;
  return (
    <>
      <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {s.providerAdvancedNetworkSectionTitle}
      </span>

      {networkRowPairs.map((pair, rowIndex) => (
        <div key={rowIndex} className="flex flex-col gap-3.5 sm:flex-row">
          {pair.map((field) => (
            <div key={field.label} className="flex flex-1 flex-col gap-1.5">
              <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {field.label}
              </span>
              <StudioTextField
                surface="card"
                height={38}
                fontSize={13.5}
                value={field.value}
                onValueChange={field.onChange}
                placeholder={field.placeholder}
                disabled={isFetching}
                digitsOnly
                maxDigitsValue={'maxDigitsValue' in field ? field.maxDigitsValue : undefined}
              />
              <span className="text-[10.5px]" style={{ color: hintColor }}>
                {field.desc}
              </span>
            </div>
          ))}
        </div>
      ))}
    </>
  );
}

export const ProviderAdvancedSection: React.FC<ProviderAdvancedSectionProps> = (props) => {
  const {
    showAdvanced, onToggleAdvanced, modelsEndpoint, onModelsEndpointChange, generateEndpoint,
    onGenerateEndpointChange, isFetching,
  } = props;

  const { s } = useTranslation();
  const hintColor = 'var(--studio-text-muted, #4B5B70)';
  return (
    <div
      className="w-full overflow-hidden rounded-[10px] border"
      style={{
        backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
      }}
    >
      <button
        type="button"
        onClick={onToggleAdvanced}
        className="flex w-full cursor-pointer items-center justify-between gap-3 px-3.5 py-2.5 transition-colors hover:bg-black/[0.02] dark:hover:bg-white/[0.04]"
      >
        <span className="flex items-center gap-2">
          <ChevronRight
            size={15}
            className={`transition-transform duration-200 ${showAdvanced ? 'rotate-90' : ''}`}
            style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
          />
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {s.providerAdvancedSettings}
          </span>
        </span>
        <span className="text-[11.5px]" style={{ color: hintColor }}>
          {showAdvanced ? s.providerAdvancedCollapse : s.providerAdvancedAutoGenerated}
        </span>
      </button>

      {showAdvanced && (
        <div className="flex w-full flex-col gap-3 px-3.5 pb-3.5">
          <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {s.providerAdvancedEndpointsSectionTitle}
          </span>

          <div className="flex flex-col gap-3.5 sm:flex-row">
            <div className="flex flex-1 flex-col gap-1.5">
              <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.providerCustomModelsEndpoint}
              </span>
              <StudioTextField
                surface="card"
                height={38}
                fontSize={13.5}
                value={modelsEndpoint}
                onValueChange={onModelsEndpointChange}
                placeholder={s.providerEndpointAutoInferPlaceholder}
                disabled={isFetching}
              />
            </div>
            <div className="flex flex-1 flex-col gap-1.5">
              <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.providerCustomCompletionsEndpoint}
              </span>
              <StudioTextField
                surface="card"
                height={38}
                fontSize={13.5}
                value={generateEndpoint}
                onValueChange={onGenerateEndpointChange}
                placeholder={s.providerEndpointAutoInferPlaceholder}
                disabled={isFetching}
              />
            </div>
          </div>

          <div
            className="h-px w-full"
            style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)' }}
          />

          <ProviderNetworkFields {...props} />
        </div>
      )}
    </div>
  );
};
