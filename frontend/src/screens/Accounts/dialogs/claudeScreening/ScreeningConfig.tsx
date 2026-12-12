import { Check } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import type { ScreeningSession } from './useClaudeScreeningSession';

interface ParameterChoicesProps {
  label: string;
  options: number[];
  value: number;
  disabled: boolean;
  formatValue?: (value: number) => string;
  onChange: (value: number) => void;
}

function ParameterChoices({ label, options, value, disabled, onChange, formatValue }: ParameterChoicesProps) {
  return (
    <div className="flex items-center justify-between">
      <span className="text-[12px] font-semibold text-[var(--studio-text-secondary)]">
        {label}
      </span>
      <div className="flex items-center gap-1.5">
        {options.map((r) => (
          <button
            key={r}
            type="button"
            disabled={disabled}
            onClick={() => onChange(r)}
            className={`h-6 min-w-[28px] rounded px-1.5 text-[11px] font-bold transition-all cursor-pointer ${
              value === r
                ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] shadow-sm'
                : 'bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-highest)] hover:text-[var(--studio-text-primary)]'
            }`}
          >
            {formatValue ? formatValue(r) : r}
          </button>
        ))}
      </div>
    </div>
  );
}

export function ScreeningConfig({ session }: { session: ScreeningSession }) {
  const { models, selectedModelIds, progress, toggleModel, rounds, setRounds, concurrency, setConcurrency } = session;
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
      {/* 模型多选面板 */}
      <div
        className="flex flex-col gap-2 rounded-xl border p-3.5"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 85%, transparent)',
        }}
      >
        <span className="text-[12px] font-semibold text-[var(--studio-text-secondary)]">
          {t('claudeScreeningModelsTitle')}
        </span>
        <div className="flex flex-wrap gap-2">
          {models.map((m) => {
            const isChecked = selectedModelIds.has(m.id);
            return (
              <button
                key={m.id}
                type="button"
                disabled={progress.is_running}
                onClick={() => toggleModel(m.id)}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[12px] font-medium transition-all cursor-pointer ${
                  isChecked
                    ? 'studio-badge-active'
                    : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]'
                }`}
              >
                <span
                  className={`flex h-3.5 w-3.5 items-center justify-center rounded border ${
                    isChecked
                      ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
                      : 'border-[var(--md-sys-color-outline)]'
                  }`}
                >
                  {isChecked && <Check className="h-2.5 w-2.5 stroke-[3]" />}
                </span>
                <span>{m.display_name}</span>
              </button>
            );
          })}
        </div>
      </div>

      {/* 参数微调面板：轮数 & 并发数 */}
      <div
        className="flex flex-col justify-between gap-2 rounded-xl border p-3.5"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-low) 85%, transparent)',
        }}
      >
        <ParameterChoices label={t('claudeScreeningRounds')} options={[1, 2, 3]} value={rounds}
          formatValue={(count) => count === 1 ? t('claudeScreeningOneRound') : t('claudeScreeningRoundCount', { count })}
          disabled={progress.is_running} onChange={setRounds} />
        <ParameterChoices label={t('claudeScreeningConcurrency')} options={[1, 2, 3, 4, 6]} value={concurrency}
          disabled={progress.is_running} onChange={setConcurrency} />
      </div>
    </div>
  );
}
