import React, { useEffect, useMemo, useState } from 'react';
import { Check, DollarSign, Link2, RotateCcw, Search, Sparkles } from 'lucide-react';
import type { ModelPricingOverride, PricingCatalogCandidate } from '../mygo';
import { StudioApi } from '../ipc/bindings';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioButton } from './StudioButton';
import { StudioSegmented } from './StudioSegmented';
import { notify } from '../stores/useNotificationStore';
import {
  candidateToCustomDraft,
  derivePricingSearchHint,
  formatPricingRateNumber,
  stripProviderScopePrefix,
  type ModelPricingTarget,
} from '../screens/Usage/lib/pricingOverrideUtils';

export interface ModelPricingOverrideDialogProps {
  open: boolean;
  target: ModelPricingTarget | null;
  pricingOverrides?: Record<string, ModelPricingOverride>;
  onDismiss: () => void;
  onSaved: () => void | Promise<void>;
}

type OverrideMode = 'alias' | 'custom' | 'free';

const parseRateField = (raw: string): { valid: boolean; value?: number } => {
  const trimmed = raw.trim();
  if (trimmed === '') return { valid: true, value: undefined };
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < 0) {
    return { valid: false };
  }
  return { valid: true, value: num };
};

export const ModelPricingOverrideDialog: React.FC<ModelPricingOverrideDialogProps> = ({
  open,
  target,
  pricingOverrides,
  onDismiss,
  onSaved,
}) => {
  const { t, s } = useTranslation();

  const hasDistinctResponseScope = Boolean(
    target?.responseKey && target.targetKey && target.responseKey !== target.targetKey,
  );

  const [scopeKey, setScopeKey] = useState<string>('');
  const [mode, setMode] = useState<OverrideMode>('alias');
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [candidates, setCandidates] = useState<PricingCatalogCandidate[]>([]);
  const [searching, setSearching] = useState<boolean>(false);
  const [selectedAliasKey, setSelectedAliasKey] = useState<string>('');

  const [inputRate, setInputRate] = useState<string>('');
  const [outputRate, setOutputRate] = useState<string>('');
  const [cacheReadRate, setCacheReadRate] = useState<string>('');
  const [cacheWriteRate, setCacheWriteRate] = useState<string>('');
  const [reasoningRate, setReasoningRate] = useState<string>('');

  const [saving, setSaving] = useState<boolean>(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // 打开弹窗或切换模型时初始化状态
  useEffect(() => {
    if (!open || !target) return;
    const initialScope =
      target.overrideKey &&
      (target.overrideKey === target.targetKey || target.overrideKey === target.responseKey)
        ? target.overrideKey
        : target.targetKey;
    setScopeKey(initialScope);
    setErrorMsg(null);
  }, [open, target]);

  const activeOverride = useMemo(() => {
    if (!scopeKey || !pricingOverrides) return undefined;
    return pricingOverrides[scopeKey.toLowerCase()] ?? pricingOverrides[scopeKey];
  }, [scopeKey, pricingOverrides]);

  // 切换作用域时同步已有覆盖规则到表单
  useEffect(() => {
    if (!open || !target || !scopeKey) return;
    setErrorMsg(null);
    if (activeOverride) {
      const m = (activeOverride.mode || 'alias') as OverrideMode;
      setMode(m === 'custom' || m === 'free' ? m : 'alias');
      setSelectedAliasKey(activeOverride.alias_key || '');
      setSearchQuery(activeOverride.alias_key || derivePricingSearchHint(target.modelId, target.title));
      setInputRate(activeOverride.input !== undefined ? formatPricingRateNumber(activeOverride.input) : '');
      setOutputRate(activeOverride.output !== undefined ? formatPricingRateNumber(activeOverride.output) : '');
      setCacheReadRate(
        activeOverride.cache_read !== undefined ? formatPricingRateNumber(activeOverride.cache_read) : '',
      );
      setCacheWriteRate(
        activeOverride.cache_write !== undefined ? formatPricingRateNumber(activeOverride.cache_write) : '',
      );
      setReasoningRate(
        activeOverride.reasoning !== undefined ? formatPricingRateNumber(activeOverride.reasoning) : '',
      );
      return;
    }
    setMode('alias');
    setSelectedAliasKey(target.matchedKey || '');
    setSearchQuery(derivePricingSearchHint(target.modelId, target.title));
    setInputRate('');
    setOutputRate('');
    setCacheReadRate('');
    setCacheWriteRate('');
    setReasoningRate('');
  }, [open, target, scopeKey, activeOverride]);

  // 防抖检索费率目录；首次打开精准词无命中时回退宽泛词元
  useEffect(() => {
    if (!open || !target) return;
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
  }, [open, target, searchQuery]);

  if (!open || !target) return null;

  const selectedCandidate = candidates.find((c) => c.key === selectedAliasKey) ?? null;

  const handleCopyCandidateToCustom = (candidate: PricingCatalogCandidate) => {
    const draft = candidateToCustomDraft(candidate);
    setInputRate(draft.input);
    setOutputRate(draft.output);
    setCacheReadRate(draft.cacheRead);
    setCacheWriteRate(draft.cacheWrite);
    setReasoningRate(draft.reasoning);
    setMode('custom');
    setErrorMsg(null);
  };

  const handleSave = async () => {
    if (!scopeKey) return;
    setErrorMsg(null);

    let payload: ModelPricingOverride;
    if (mode === 'free') {
      payload = { mode: 'free' };
    } else if (mode === 'alias') {
      const aliasKey = selectedAliasKey.trim();
      if (!aliasKey) {
        setErrorMsg(s.usagePricingValidationAliasRequired);
        return;
      }
      payload = { mode: 'alias', alias_key: aliasKey };
    } else {
      const parsedIn = parseRateField(inputRate);
      const parsedOut = parseRateField(outputRate);
      const parsedCR = parseRateField(cacheReadRate);
      const parsedCW = parseRateField(cacheWriteRate);
      const parsedReas = parseRateField(reasoningRate);
      if (
        !parsedIn.valid ||
        !parsedOut.valid ||
        !parsedCR.valid ||
        !parsedCW.valid ||
        !parsedReas.valid
      ) {
        setErrorMsg(s.usagePricingValidationNegative);
        return;
      }
      if (
        parsedIn.value === undefined &&
        parsedOut.value === undefined &&
        parsedCR.value === undefined &&
        parsedCW.value === undefined &&
        parsedReas.value === undefined
      ) {
        setErrorMsg(s.usagePricingValidationCustomRequired);
        return;
      }
      payload = {
        mode: 'custom',
        ...(parsedIn.value !== undefined ? { input: parsedIn.value } : {}),
        ...(parsedOut.value !== undefined ? { output: parsedOut.value } : {}),
        ...(parsedCR.value !== undefined ? { cache_read: parsedCR.value } : {}),
        ...(parsedCW.value !== undefined ? { cache_write: parsedCW.value } : {}),
        ...(parsedReas.value !== undefined ? { reasoning: parsedReas.value } : {}),
      };
    }

    setSaving(true);
    try {
      await StudioApi.setModelPricingOverride(scopeKey, payload);
      notify.success(s.usagePricingSaveSuccess);
      await onSaved();
      onDismiss();
    } catch (err: any) {
      const msg = err?.message || String(err);
      setErrorMsg(t('usagePricingSaveFailed', { error: msg }));
    } finally {
      setSaving(false);
    }
  };

  const handleReset = async () => {
    if (!scopeKey) return;
    setSaving(true);
    setErrorMsg(null);
    try {
      await StudioApi.setModelPricingOverride(scopeKey, null);
      notify.success(s.usagePricingResetSuccess);
      await onSaved();
      onDismiss();
    } catch (err: any) {
      const msg = err?.message || String(err);
      setErrorMsg(t('usagePricingSaveFailed', { error: msg }));
    } finally {
      setSaving(false);
    }
  };

  const inputStyle: React.CSSProperties = {
    backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
    borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
    color: 'var(--md-sys-color-on-surface, #0F172A)',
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
                onClick={() => void handleReset()}
              >
                {s.usagePricingResetDefault}
              </StudioButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <StudioButton variant="outlined" size="sm" disabled={saving} onClick={onDismiss}>
              {s.commonCancel}
            </StudioButton>
            <StudioButton variant="primary" size="sm" loading={saving} onClick={() => void handleSave()}>
              {s.usagePricingSaveApply}
            </StudioButton>
          </div>
        </>
      }
    >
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
          <span className="text-[11px] font-mono text-[var(--studio-text-muted)] truncate max-w-[230px]">
            {target.modelId}
          </span>
        </div>
        {target.matchedKey && (
          <div className="text-[11px] font-mono text-[var(--studio-text-secondary)]">
            {t('usagePricingCurrentMatch', { key: target.matchedKey })}
          </div>
        )}
      </div>

      {/* BYOK 路由模型（绑定名 ≠ 返回名）允许在整组绑定或单返回型号之间二选一 */}
      {hasDistinctResponseScope && target.responseKey && (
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

      {/* 三模式切换 */}
      <StudioSegmented<OverrideMode>
        equalWidth
        size="sm"
        value={mode}
        onChange={(next) => {
          setMode(next);
          setErrorMsg(null);
        }}
        options={[
          { value: 'alias', label: s.usagePricingModeAlias, icon: <Link2 size={13} /> },
          { value: 'custom', label: s.usagePricingModeCustom, icon: <DollarSign size={13} /> },
          { value: 'free', label: s.usagePricingModeFree, icon: <Sparkles size={13} /> },
        ]}
      />

      {mode === 'alias' && (
        <div className="space-y-2.5">
          <div className="relative">
            <Search
              size={14}
              className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--studio-text-muted)] pointer-events-none"
            />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder={s.usagePricingSearchPlaceholder}
              className="h-9 w-full rounded-lg border pl-8 pr-3 font-mono text-xs outline-none"
              style={inputStyle}
            />
          </div>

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
                    onClick={() => {
                      setSelectedAliasKey(cand.key);
                      setErrorMsg(null);
                    }}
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
                  onClick={() => handleCopyCandidateToCustom(selectedCandidate)}
                  className="shrink-0 font-semibold underline cursor-pointer text-[var(--studio-text-accent)] hover:opacity-80"
                >
                  {s.usagePricingCopyToCustom}
                </button>
              )}
            </div>
          )}
        </div>
      )}

      {mode === 'custom' && (
        <div className="space-y-3">
          <div className="text-[11px] text-[var(--studio-text-muted)]">{s.usagePricingUnitHint}</div>
          <div className="grid grid-cols-2 gap-2.5">
            {[
              { label: s.usagePricingFieldInput, value: inputRate, setter: setInputRate, placeholder: '0.15' },
              { label: s.usagePricingFieldOutput, value: outputRate, setter: setOutputRate, placeholder: '0.6' },
              { label: s.usagePricingFieldCacheRead, value: cacheReadRate, setter: setCacheReadRate, placeholder: '0.003' },
              { label: s.usagePricingFieldCacheWrite, value: cacheWriteRate, setter: setCacheWriteRate, placeholder: '0' },
            ].map((field) => (
              <label key={field.label} className="flex flex-col gap-1">
                <span className="text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">
                  {field.label}
                </span>
                <input
                  type="number"
                  min="0"
                  step="any"
                  value={field.value}
                  onChange={(e) => {
                    field.setter(e.target.value);
                    if (errorMsg) setErrorMsg(null);
                  }}
                  placeholder={field.placeholder}
                  className="h-9 w-full rounded-lg border px-2.5 font-mono text-xs outline-none"
                  style={inputStyle}
                />
              </label>
            ))}
            <label className="col-span-2 flex flex-col gap-1">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">
                  {s.usagePricingFieldReasoning}
                </span>
                <span className="text-[10.5px] text-[var(--studio-text-muted)]">
                  {s.usagePricingReasoningHint}
                </span>
              </div>
              <input
                type="number"
                min="0"
                step="any"
                value={reasoningRate}
                onChange={(e) => {
                  setReasoningRate(e.target.value);
                  if (errorMsg) setErrorMsg(null);
                }}
                placeholder={outputRate || '0.6'}
                className="h-9 w-full rounded-lg border px-2.5 font-mono text-xs outline-none"
                style={inputStyle}
              />
            </label>
          </div>
        </div>
      )}

      {mode === 'free' && (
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
        <div className="text-xs font-medium text-[var(--md-sys-color-error,#B91C1C)]">{errorMsg}</div>
      )}
    </StudioDialogScaffold>
  );
};
