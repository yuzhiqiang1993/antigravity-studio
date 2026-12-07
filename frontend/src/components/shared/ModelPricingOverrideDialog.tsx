import React, { useEffect, useState } from 'react';
import { StudioTextField } from '../ui/StudioTextField';
import { Check, DollarSign, Link2, RotateCcw, Search, Sparkles } from 'lucide-react';
import type { ModelPricingOverride, PricingCatalogCandidate } from '../../types/ipc';
import { isInternalModelIdentifier } from '../../domain/model/modelDisplayName';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { StudioSegmented } from '../ui/StudioSegmented';
import { notify } from '../../stores/useNotificationStore';
import {
  candidateToCustomDraft,
  derivePricingSearchHint,
  formatPricingRateNumber,
  stripProviderScopePrefix,
  type ModelPricingTarget,
} from '../../domain/usage/pricingOverrideUtils';

export interface ModelPricingOverrideDialogProps {
  open: boolean;
  target: ModelPricingTarget | null;
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onDismiss: () => void;
  onSaved: () => void | Promise<void>;
}

type OverrideMode = 'alias' | 'custom' | 'free';

type Rates = ReturnType<typeof candidateToCustomDraft>;
type PricingDraft = { mode: OverrideMode; selectedAliasKey: string; searchQuery: string; rates: Rates };

function pricingDraft(target: ModelPricingTarget, override?: ModelPricingOverride): PricingDraft {
  const rate = (v?: number) => v === undefined ? '' : formatPricingRateNumber(v);
  return {
    mode: override?.mode === 'free' || override?.mode === 'custom' ? override.mode : 'alias',
    selectedAliasKey: override ? override.alias_key || '' : target.matchedKey || '',
    searchQuery: override?.alias_key || derivePricingSearchHint(target.modelId, target.title),
    rates: { input: rate(override?.input), output: rate(override?.output), cacheRead: rate(override?.cache_read),
      cacheWrite: rate(override?.cache_write), reasoning: rate(override?.reasoning) },
  };
}

function pricingPayload({ mode, selectedAliasKey, rates }: PricingDraft, s: ReturnType<typeof useTranslation>['s']): ModelPricingOverride | string {
  if (mode === 'free') return { mode };
  if (mode === 'alias') return selectedAliasKey.trim() ? { mode, alias_key: selectedAliasKey.trim() } : s.usagePricingValidationAliasRequired;
  const fields = { input: rates.input, output: rates.output, cache_read: rates.cacheRead, cache_write: rates.cacheWrite, reasoning: rates.reasoning };
  const values: Record<string, number> = {};
  for (const [key, raw] of Object.entries(fields)) {
    if (!raw.trim()) continue;
    const value = Number(raw);
    if (!Number.isFinite(value) || value < 0) return s.usagePricingValidationNegative;
    values[key] = value;
  }
  return Object.keys(values).length ? { mode, ...values } : s.usagePricingValidationCustomRequired;
}

export const ModelPricingOverrideDialog: React.FC<ModelPricingOverrideDialogProps> = ({ open, target, ...props }) => {
  if (!open || !target) return null;
  return <PricingEditor target={target} {...props} />;
};

type EditorProps = Omit<ModelPricingOverrideDialogProps, 'open' | 'target'> & { target: ModelPricingTarget };

function initialScope(target: ModelPricingTarget) {
  return target.overrideKey && (target.overrideKey === target.targetKey || target.overrideKey === target.responseKey)
    ? target.overrideKey : target.targetKey;
}

function PricingEditor({ target, pricingOverrides, onSaved, onDismiss }: EditorProps) {
  const { s, t } = useTranslation();
  const [scopeKey, setScopeKey] = useState(() => initialScope(target));
  useEffect(() => setScopeKey(initialScope(target)), [target]);
  const activeOverride = pricingOverrides?.[scopeKey.toLowerCase()] ?? pricingOverrides?.[scopeKey];
  const [draft, setDraft] = useState(() => pricingDraft(target, activeOverride));
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  useEffect(() => {
    setDraft(pricingDraft(target, activeOverride));
    setErrorMsg(null);
  }, [target, scopeKey, activeOverride]);

  const edit = (patch: Partial<PricingDraft>) => {
    setDraft(prev => ({ ...prev, ...patch }));
    setErrorMsg(null);
  };
  const persist = async (payload: ModelPricingOverride | null | string) => {
    if (!scopeKey || saving) return;
    if (typeof payload === 'string') { setErrorMsg(payload); return; }
    setSaving(true);
    setErrorMsg(null);
    try {
      await StudioApi.setModelPricingOverride(scopeKey, payload);
      notify.success(payload ? s.usagePricingSaveSuccess : s.usagePricingResetSuccess);
      await onSaved();
      onDismiss();
    } catch (err) {
      setErrorMsg(t('usagePricingSaveFailed', { error: err instanceof Error ? err.message : String(err) }));
    } finally {
      setSaving(false);
    }
  };


  return (
    <StudioDialogScaffold
      title={s.usagePricingDialogTitle}
      subtitle={s.usagePricingDialogSubtitle}
      icon={<DollarSign size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
      maxWidth={560}
      zIndex={10100}
      onDismiss={onDismiss}
      contentClassName="flex flex-col gap-3.5 pt-1"
      actionsClassName="justify-between"
      actions={
        <>
          <div>
            {activeOverride && (
              <StudioButton
                variant="outlined"
                size="sm"
                icon={<RotateCcw size={13} />}
                disabled={saving}
                onClick={() => void persist(null)}
              >
                {s.usagePricingResetDefault}
              </StudioButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <StudioButton variant="outlined" size="sm" disabled={saving} onClick={onDismiss}>
              {s.commonCancel}
            </StudioButton>
            <StudioButton variant="primary" size="sm" loading={saving} onClick={() => void persist(pricingPayload(draft, s))}>
              {s.usagePricingSaveApply}
            </StudioButton>
          </div>
        </>
      }
    >
      <PricingScope target={target} scopeKey={scopeKey} setScopeKey={setScopeKey} />

      {/* 三模式切换 */}
      <StudioSegmented<OverrideMode>
        equalWidth
        size="sm"
        value={draft.mode}
        onChange={mode => edit({ mode })}
        options={[
          { value: 'alias', label: s.usagePricingModeAlias, icon: <Link2 size={13} /> },
          { value: 'custom', label: s.usagePricingModeCustom, icon: <DollarSign size={13} /> },
          { value: 'free', label: s.usagePricingModeFree, icon: <Sparkles size={13} /> },
        ]}
      />

      {draft.mode === 'alias' && <PricingAliasPicker draft={draft} edit={edit} />}
      {draft.mode === 'custom' && <CustomRateFields rates={draft.rates} onChange={rates => edit({ rates })} />}

      {draft.mode === 'free' && (
        <div
          className="rounded-xl border px-3.5 py-3 text-xs leading-relaxed text-[var(--studio-text-secondary)]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 6%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
          }}
        >
          {s.usagePricingFreeDesc}
        </div>
      )}

      {errorMsg && (
        <div role="alert" className="text-xs font-medium text-[var(--md-sys-color-error,#B91C1C)]">{errorMsg}</div>
      )}
    </StudioDialogScaffold>
  );
}

function PricingScope({target, scopeKey, setScopeKey}: {
  target: ModelPricingTarget;
  scopeKey: string;
  setScopeKey: React.Dispatch<React.SetStateAction<string>>;
}) {
  const { s, t } = useTranslation();
  return (
    <>
      {/* 当前模型信息卡 */}
      <div
        className="rounded-xl border px-3.5 py-2.5 space-y-1"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 50%, transparent)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        }}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-sm font-bold text-[var(--studio-text-primary)] truncate">
            {target.title}
          </span>
          {target.modelId !== target.title && !isInternalModelIdentifier(target.modelId) && (
            <span className="text-[11px] font-mono text-[var(--studio-text-muted)] truncate max-w-[230px]">
              {target.modelId}
            </span>
          )}
        </div>
        {target.matchedKey && (
          <div className="text-[11px] font-mono text-[var(--studio-text-secondary)]">
            {t('usagePricingCurrentMatch', { key: target.matchedKey })}
          </div>
        )}
      </div>

      {/* BYOK 路由模型（绑定名 ≠ 返回名）允许在整组绑定或单返回型号之间二选一 */}
      {target.responseKey !== target.targetKey && target.responseKey && (
        <div className="space-y-1.5">
          <div className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {s.usagePricingScopeLabel}
          </div>
          <div className="grid grid-cols-1 gap-1.5">
            {[
              {
                key: target.targetKey,
                label: t('usagePricingScopeBinding', { key: stripProviderScopePrefix(target.targetKey) }),
                hint: s.usagePricingScopeBindingHint,
              },
              {
                key: target.responseKey,
                label: t('usagePricingScopeResponse', { key: stripProviderScopePrefix(target.responseKey) }),
                hint: undefined,
              },
            ].map((opt) => {
              const selected = scopeKey === opt.key;
              return (
                <button
                  key={opt.key}
                  type="button"
                  onClick={() => setScopeKey(opt.key)}
                  className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-left transition-colors cursor-pointer"
                  style={{
                    borderColor: selected
                      ? 'var(--md-sys-color-primary, #0284C7)'
                      : 'var(--md-sys-color-outline-variant, #CBD5E1)',
                    backgroundColor: selected
                      ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)'
                      : 'transparent',
                  }}
                >
                  <div className="min-w-0">
                    <div className="text-xs font-semibold font-mono text-[var(--studio-text-primary)] truncate">
                      {opt.label}
                    </div>
                    {opt.hint && (
                      <div className="text-[11px] text-[var(--studio-text-muted)] mt-0.5">{opt.hint}</div>
                    )}
                  </div>
                  {selected && <Check size={14} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} className="shrink-0" />}
                </button>
              );
            })}
          </div>
        </div>
      )}
    </>
  );
}


function usePricingCandidates(searchQuery: string) {
  const [candidates, setCandidates] = useState<PricingCatalogCandidate[]>([]);
  const [searching, setSearching] = useState<boolean>(false);
  // 防抖检索费率目录；首次打开精准词无命中时回退宽泛词元
  useEffect(() => {
    let cancelled = false;
    const trimmed = searchQuery.trim();
    const timer = window.setTimeout(async () => {
      setSearching(true);
      try {
        let rows = await StudioApi.searchPricingCatalog(trimmed, 30);
        if (!cancelled && rows.length === 0 && trimmed.includes('-')) {
          const broader = trimmed
            .split(/[-_\s/]+/)
            .filter((part) => part.length > 1 && !/^\d+$/.test(part))
            .slice(0, 2)
            .join(' ');
          if (broader && broader !== trimmed) {
            rows = await StudioApi.searchPricingCatalog(broader, 30);
          }
        }
        if (!cancelled) {
          setCandidates(rows);
        }
      } catch {
        if (!cancelled) setCandidates([]);
      } finally {
        if (!cancelled) setSearching(false);
      }
    }, 120);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [searchQuery]);
  return { candidates, searching };
}


function PricingAliasPicker({ draft: { searchQuery, selectedAliasKey }, edit }: {
  draft: PricingDraft; edit: (patch: Partial<PricingDraft>) => void;
}) {
  const { s } = useTranslation();
  const { candidates, searching } = usePricingCandidates(searchQuery);
  const selectedCandidate = candidates.find(c => c.key === selectedAliasKey);
  return (
    <div className="space-y-2.5">
      <StudioTextField value={searchQuery} onValueChange={searchQuery => edit({ searchQuery })}
        leadingIcon={<Search size={14} />} inputClassName="font-mono" ariaLabel={s.usagePricingSearchPlaceholder}
        placeholder={s.usagePricingSearchPlaceholder} />

      <div
        className="max-h-[220px] overflow-y-auto rounded-xl border divide-y"
        style={{
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        }}
      >
        {candidates.length === 0 ? (
          <div className="px-3.5 py-6 text-center text-xs text-[var(--studio-text-muted)]">
            {searching ? '...' : s.usagePricingSearchEmpty}
          </div>
        ) : (
          candidates.map((cand) => {
            const isSelected = selectedAliasKey === cand.key;
            const priceSummary = [
              cand.has_input ? `In $${formatPricingRateNumber(cand.input)}` : null,
              cand.has_output ? `Out $${formatPricingRateNumber(cand.output)}` : null,
              cand.has_cache_read ? `Cache $${formatPricingRateNumber(cand.cache_read)}` : null,
            ]
              .filter(Boolean)
              .join(' · ');
            return (
              <button
                key={cand.key}
                type="button"
                aria-pressed={isSelected}
                onClick={() => edit({ selectedAliasKey: cand.key })}
                className="w-full flex items-center justify-between gap-2 px-3 py-2 text-left transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_50%,transparent)] cursor-pointer"
                style={{
                  backgroundColor: isSelected
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)'
                    : undefined,
                }}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="font-mono text-xs font-semibold text-[var(--studio-text-primary)] truncate">
                      {cand.key}
                    </span>
                    {cand.has_tiers && (
                      <span className="px-1.5 py-0.2 rounded text-[10px] font-medium bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] text-[var(--studio-text-accent)] shrink-0">
                        {s.usagePricingHasTiersTag}
                      </span>
                    )}
                  </div>
                  <div className="text-[11px] font-mono text-[var(--studio-text-muted)] mt-0.5">
                    {priceSummary || '$0'}
                  </div>
                </div>
                {isSelected && (
                  <Check size={15} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} className="shrink-0" />
                )}
              </button>
            );
          })
        )}
      </div>

      {selectedAliasKey && (
        <div className="flex items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-[11px] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]">
          <span className="font-mono truncate text-[var(--studio-text-accent)]">
            {s.usagePricingSelectedRef}: {selectedAliasKey}
          </span>
          {selectedCandidate && (
            <button
              type="button"
              onClick={() => edit({ mode: 'custom', rates: candidateToCustomDraft(selectedCandidate) })}
              className="shrink-0 font-semibold underline cursor-pointer text-[var(--studio-text-accent)] hover:opacity-80"
            >
              {s.usagePricingCopyToCustom}
            </button>
          )}
        </div>
      )}
    </div>
  );
}


function CustomRateFields({ rates, onChange }: { rates: Rates; onChange: (value: Rates) => void }) {
  const { s } = useTranslation();
  const fields: [keyof Rates, string, string][] = [
    ['input', s.usagePricingFieldInput, '0.15'], ['output', s.usagePricingFieldOutput, '0.6'],
    ['cacheRead', s.usagePricingFieldCacheRead, '0.003'], ['cacheWrite', s.usagePricingFieldCacheWrite, '0'],
    ['reasoning', s.usagePricingFieldReasoning, rates.output || '0.6'],
  ];
  return (
    <div className="space-y-3">
      <div className="text-[11px] text-[var(--studio-text-muted)]">{s.usagePricingUnitHint}</div>
      <div className="grid grid-cols-2 gap-2.5">
        {fields.map(([key, label, placeholder]) => (
          <label key={key} className={`flex flex-col gap-1 ${key === 'reasoning' ? 'col-span-2' : ''}`}>
            <span className="flex justify-between text-xs font-semibold text-[var(--studio-text-secondary)]">
              {label}{key === 'reasoning' && <small>{s.usagePricingReasoningHint}</small>}
            </span>
            <StudioTextField type="number" min={0} step="any" surface="card" inputClassName="font-mono"
              ariaLabel={label} placeholder={placeholder} value={rates[key]}
              onValueChange={value => onChange({ ...rates, [key]: value })} />
          </label>
        ))}
      </div>
    </div>
  );
}
