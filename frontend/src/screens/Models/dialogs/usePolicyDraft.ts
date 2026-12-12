import { useCallback, useMemo, useState } from 'react';
import { useTranslation } from '../../../i18n';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatCommaNumber, formatTokenDisplay } from '../../../domain/model/providerUtils';
import {
  defaultForCustomModel,
  detectPresetTab, MAX_TOKEN_VALUE,
  parseTokenOrSuffix,
  PRESET_TABS,
  resolveEffectivePolicy,
  resolveThresholdSliderBounds,
} from '../../../domain/model/policyUtils';
import type {
  ModelCompressionPolicy,
  PolicyInputMode,
  PolicyPresetTab,
} from '../../../domain/model/types';

export interface PolicyEditorDialogProps {
  modelId: string;
  modelDisplayName?: string | null;
  initialPolicy?: ModelCompressionPolicy | null;
  defaultPolicy?: ModelCompressionPolicy | null;
  hasDefaultPolicy?: boolean;
  contextWindow?: number | null;
  outputTokenLimit?: number | null;
  isCustomModel: boolean;
  onDismiss: () => void;
  onSave: (policy: ModelCompressionPolicy | null) => Promise<boolean> | boolean;
}

export function usePolicyInputs(props: PolicyEditorDialogProps) {
  const { initialPolicy, defaultPolicy, contextWindow, outputTokenLimit } = props;

  const { s } = useTranslation();
  const base = useMemo(
    () => defaultPolicy ?? defaultForCustomModel(contextWindow, outputTokenLimit),
    [defaultPolicy, contextWindow, outputTokenLimit],
  );
  const plannerOutput = outputTokenLimit ?? base.max_output_tokens;
  const safeLimit = contextWindow == null ? null : Math.max(0, contextWindow - plannerOutput);
  const resolvedDefault = useMemo(
    () => contextWindow && base.enabled ? resolveEffectivePolicy(base, contextWindow, plannerOutput) ?? base : base,
    [base, contextWindow, plannerOutput],
  );
  const safeOutputReserve = resolvedDefault.max_output_tokens;

  const [selectedTab, setSelectedTab] = useState<PolicyPresetTab>(() =>
    detectPresetTab(initialPolicy, resolvedDefault),
  );
  const [limitMode, setLimitMode] = useState<PolicyInputMode>('TOKENS');
  const [thresholdMode, setThresholdMode] = useState<PolicyInputMode>(
    initialPolicy || defaultPolicy ? 'TOKENS' : 'PERCENT',
  );
  const [maxLimitText, setMaxLimitText] = useState(() =>
    String((initialPolicy ?? resolvedDefault).max_token_limit),
  );
  const [thresholdText, setThresholdText] = useState(() =>
    initialPolicy || defaultPolicy
      ? String((initialPolicy ?? resolvedDefault).token_threshold)
      : '54',
  );

  const isDefaultMode = selectedTab === 'DEFAULT';
  const isCustomMode = selectedTab === 'CUSTOM';

  return {
    s, resolvedDefault, safeOutputReserve, plannerOutput, safeLimit, selectedTab, setSelectedTab, limitMode,
    setLimitMode, thresholdMode, setThresholdMode, maxLimitText, setMaxLimitText,
    thresholdText, setThresholdText, isDefaultMode, isCustomMode,
  };
}

export function usePolicyValues(props: PolicyEditorDialogProps, inputs: ReturnType<typeof usePolicyInputs>) {
  const { contextWindow } = props;
  const {
    resolvedDefault, safeOutputReserve, selectedTab, limitMode, thresholdMode,
    setThresholdMode, maxLimitText, thresholdText, setThresholdText, isDefaultMode,
  } = inputs;

  const displayLimit = useMemo(() => {
    if (isDefaultMode) return resolvedDefault.max_token_limit;
    if (limitMode === 'PERCENT') {
      const trimmed = maxLimitText.trim();
      if (!/^\d+$/.test(trimmed)) return 0;
      const pct = Number.parseInt(trimmed, 10);
      if (pct <= 0 || pct > 100) return 0;
      const base = contextWindow ?? 256_000;
      return Math.max(Math.floor((base * pct) / 100), 0);
    }
    return parseTokenOrSuffix(maxLimitText) ?? 0;
  }, [isDefaultMode, limitMode, maxLimitText, contextWindow, resolvedDefault]);

  const displayThreshold = useMemo(() => {
    if (thresholdMode === 'PERCENT') {
      const trimmed = thresholdText.trim();
      if (!/^\d+$/.test(trimmed)) return 0;
      const pct = Number.parseInt(trimmed, 10);
      if (pct <= 0 || pct >= 100) return 0;
      return Math.max(Math.floor((displayLimit * pct) / 100), 0);
    }
    return parseTokenOrSuffix(thresholdText) ?? 0;
  }, [thresholdMode, thresholdText, displayLimit]);

  const thresholdBounds = useMemo(
    () => resolveThresholdSliderBounds(displayLimit, safeOutputReserve),
    [displayLimit, safeOutputReserve],
  );

  const presetDefaultThreshold = useMemo(() => {
    if (isDefaultMode) return resolvedDefault.token_threshold;
    const preset = PRESET_TABS.find((item) => item.tab === selectedTab);
    return preset?.thresholdTokens ?? resolvedDefault.token_threshold;
  }, [isDefaultMode, selectedTab, resolvedDefault]);

  const handleSliderThresholdChange = useCallback((nextValue: number) => {
    setThresholdMode('TOKENS');
    setThresholdText(String(nextValue));
  }, []);

  const thresholdPercent = displayLimit > 0
    ? Math.round((displayThreshold / displayLimit) * 100)
    : 0;

  const isExactDefault =
    displayLimit === resolvedDefault.max_token_limit &&
    displayThreshold === resolvedDefault.token_threshold &&
    safeOutputReserve === resolvedDefault.max_output_tokens;

  return {
    displayLimit, displayThreshold, thresholdBounds, presetDefaultThreshold,
    handleSliderThresholdChange, thresholdPercent, isExactDefault,
  };
}

export function usePolicyValidation(
  props: PolicyEditorDialogProps,
  inputs: ReturnType<typeof usePolicyInputs>,
  values: ReturnType<typeof usePolicyValues>,
) {
  const { contextWindow } = props;
  const { s, safeOutputReserve, plannerOutput, safeLimit, limitMode, thresholdMode, isDefaultMode } = inputs;
  const { displayLimit, displayThreshold, thresholdPercent, isExactDefault } = values;

  const validationError = useMemo(() => {
    if (safeLimit !== null && safeLimit < 4) return s.policyNoWorkingWindow;
    if (isDefaultMode && isExactDefault) return null;
    const limit = displayLimit;
    const threshold = displayThreshold;

    if (limit <= 0) return s.policyLimitMustPositive;
    if (threshold <= 0) return s.policyThresholdMustPositive;
    if (limit > MAX_TOKEN_VALUE || threshold > MAX_TOKEN_VALUE) return s.policyTokenValueTooLarge;
    if (safeLimit !== null && limit > safeLimit) {
      return fillTemplate(s.policyLimitExceedsSafeLimit, {
        limit: formatCommaNumber(limit),
        safeLimit: formatCommaNumber(safeLimit),
        context: formatCommaNumber(contextWindow ?? 0),
        reserve: formatCommaNumber(plannerOutput),
      });
    }
    if (contextWindow !== undefined && contextWindow !== null && limit > contextWindow) {
      return fillTemplate(s.policyLimitExceedsContext, {
        limit: formatTokenDisplay(limit, s.commonNotSet),
        context: formatTokenDisplay(contextWindow, s.commonNotSet),
      });
    }
    if (threshold >= limit) {
      return fillTemplate(s.policyThresholdExceedsLimit, {
        threshold: formatTokenDisplay(threshold, s.commonNotSet),
        limit: formatTokenDisplay(limit, s.commonNotSet),
      });
    }
    if (threshold > limit - safeOutputReserve) {
      return fillTemplate(s.policySumExceedsLimit, {
        sum: formatCommaNumber(threshold + safeOutputReserve),
        limit: formatCommaNumber(limit),
      });
    }
    return null;
  }, [isDefaultMode, isExactDefault, displayLimit, displayThreshold, contextWindow, safeOutputReserve, plannerOutput, safeLimit, s]);

  const isValid = validationError === null;

  const limitHelperText = useMemo(() => {
    if (contextWindow !== undefined && contextWindow !== null && contextWindow > 0) {
      if (limitMode === 'TOKENS') {
        const pct = Math.round((displayLimit / contextWindow) * 1000) / 10;
        return `${formatCommaNumber(displayLimit)} / ${formatCommaNumber(contextWindow)} (${pct}%)`;
      }
      return `${formatCommaNumber(displayLimit)} Tokens`;
    }
    return `${formatCommaNumber(displayLimit)} Tokens`;
  }, [contextWindow, limitMode, displayLimit]);

  const thresholdHelperText = useMemo(() => {
    if (thresholdMode === 'PERCENT') {
      return `${formatCommaNumber(displayThreshold)} Tokens (${thresholdPercent}%)`;
    }
    return `${thresholdPercent}%`;
  }, [thresholdMode, displayThreshold, thresholdPercent]);

  return { validationError, isValid, limitHelperText, thresholdHelperText };
}

export function usePolicyInputChanges(
  props: PolicyEditorDialogProps,
  inputs: ReturnType<typeof usePolicyInputs>,
  values: ReturnType<typeof usePolicyValues>,
) {
  const { contextWindow } = props;
  const {
    resolvedDefault, safeLimit, setSelectedTab, limitMode, setLimitMode,
    thresholdMode, setThresholdMode, setMaxLimitText, setThresholdText,
  } = inputs;
  const { displayLimit, displayThreshold } = values;

  const selectPreset = useCallback((tab: PolicyPresetTab) => {
    setSelectedTab(tab);
    const definition = PRESET_TABS.find((item) => item.tab === tab);
    if (definition?.limitTokens != null && definition.thresholdTokens != null) {
      setLimitMode('TOKENS');
      setThresholdMode('TOKENS');
      setMaxLimitText(String(definition.limitTokens));
      setThresholdText(String(definition.thresholdTokens));
    } else if (tab === 'DEFAULT') {
      setLimitMode('TOKENS');
      setThresholdMode('TOKENS');
      setMaxLimitText(String(resolvedDefault.max_token_limit));
      setThresholdText(String(resolvedDefault.token_threshold));
    }
  }, [resolvedDefault]);

  const isPresetAvailable = useCallback(
    (tab: PolicyPresetTab): boolean => {
      const definition = PRESET_TABS.find((item) => item.tab === tab);
      if (!definition || definition.limitTokens === null) return true;
      return safeLimit === null || definition.limitTokens <= safeLimit;
    },
    [safeLimit],
  );

  const handleLimitModeChange = useCallback(
    (mode: PolicyInputMode) => {
      if (mode === limitMode) return;
      const current = displayLimit;
      setLimitMode(mode);
      if (mode === 'PERCENT') {
        const base = contextWindow ?? 256_000;
        const pct = base > 0 ? Math.round((current / base) * 100) : 50;
        setMaxLimitText(String(pct));
      } else {
        setMaxLimitText(String(current));
      }
    },
    [limitMode, displayLimit, contextWindow],
  );

  const handleThresholdModeChange = useCallback(
    (mode: PolicyInputMode) => {
      if (mode === thresholdMode) return;
      const current = displayThreshold;
      setThresholdMode(mode);
      if (mode === 'PERCENT') {
        const pct = displayLimit > 0 ? Math.round((current / displayLimit) * 100) : 54;
        setThresholdText(String(pct));
      } else {
        setThresholdText(String(current));
      }
    },
    [thresholdMode, displayThreshold, displayLimit],
  );

  const updateLimit = useCallback((value: string) => {
    setSelectedTab('CUSTOM');
    const trimmed = value.trim();
    if (trimmed.includes('%')) {
      setLimitMode('PERCENT');
      setMaxLimitText(trimmed.replace('%', '').trim());
      return;
    }
    const parsed = parseTokenOrSuffix(trimmed);
    if (parsed !== null && parsed > 100) setLimitMode('TOKENS');
    setMaxLimitText(trimmed);
  }, []);

  const updateThreshold = useCallback((value: string) => {
    setSelectedTab('CUSTOM');
    const trimmed = value.trim();
    if (trimmed.includes('%')) {
      setThresholdMode('PERCENT');
      setThresholdText(trimmed.replace('%', '').trim());
      return;
    }
    const parsed = parseTokenOrSuffix(trimmed);
    if (parsed !== null && parsed > 100) setThresholdMode('TOKENS');
    setThresholdText(trimmed);
  }, []);

  return {
    selectPreset, isPresetAvailable, handleLimitModeChange, handleThresholdModeChange,
    updateLimit, updateThreshold,
  };
}
