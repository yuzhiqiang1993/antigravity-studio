export interface QuotaPercentSource {
  remainingFraction?: number | null;
  percentage?: number | null;
  isExhausted?: boolean | null;
}

export function isValidQuotaItem(item?: QuotaPercentSource | null): item is QuotaPercentSource {
  if (!item) return false;
  if (item.remainingFraction != null) {
    return (
      typeof item.remainingFraction === 'number' &&
      Number.isFinite(item.remainingFraction) &&
      item.remainingFraction >= 0 &&
      item.remainingFraction <= 1
    );
  }
  return (
    typeof item.percentage === 'number' &&
    Number.isFinite(item.percentage) &&
    item.percentage >= 0 &&
    item.percentage <= 100
  );
}

export function isQuotaTrulyExhausted(item?: QuotaPercentSource | null): boolean {
  if (!item) return false;
  if (item.isExhausted === true) return true;
  if (item.remainingFraction != null) {
    return (
      typeof item.remainingFraction === 'number' &&
      Number.isFinite(item.remainingFraction) &&
      item.remainingFraction <= 0
    );
  }
  return typeof item.percentage === 'number' && Number.isFinite(item.percentage) && item.percentage <= 0;
}

export function isQuotaTrulyFull(item?: QuotaPercentSource | null): boolean {
  if (!item || item.isExhausted === true) return false;
  if (item.remainingFraction != null) {
    return (
      typeof item.remainingFraction === 'number' &&
      Number.isFinite(item.remainingFraction) &&
      item.remainingFraction >= 1
    );
  }
  return typeof item.percentage === 'number' && Number.isFinite(item.percentage) && item.percentage >= 100;
}

/** 提取用于池均值累加的原始浮点百分比（0 ~ 100），避免单号提前取整造成二次舍入偏差。 */
export function resolveRawQuotaPercent(item?: QuotaPercentSource | null): number {
  if (!isValidQuotaItem(item) || isQuotaTrulyExhausted(item)) return 0;
  if (item.remainingFraction != null) {
    return Math.min(Math.max(item.remainingFraction, 0), 1) * 100;
  }
  return Math.min(Math.max(item.percentage ?? 0, 0), 100);
}

/**
 * 规整为保留 2 位小数的百分比数值；
 * 非满非空区间钳制在 [0.01, 99.99]，防止微量消耗伪装成 100% 或微弱余量伪装成 0%。
 */
export function clampQuotaPercent2(
  rawPercent: number,
  options?: { trulyFull?: boolean; trulyExhausted?: boolean }
): number {
  if (!Number.isFinite(rawPercent)) return 0;
  const clamped = Math.min(Math.max(rawPercent, 0), 100);
  if (options?.trulyExhausted ?? clamped <= 0) return 0;
  if (options?.trulyFull ?? clamped >= 100) return 100;
  const rounded = Math.round(clamped * 100) / 100;
  return Math.min(Math.max(rounded, 0.01), 99.99);
}

/** 提取单个配额槽位的展示百分比数值（真满额 100，真耗尽 0，其余保留 2 位小数 [0.01, 99.99]）。 */
export function resolveQuotaPercent(item?: QuotaPercentSource | null): number {
  if (!isValidQuotaItem(item) || isQuotaTrulyExhausted(item)) return 0;
  if (isQuotaTrulyFull(item)) return 100;
  return clampQuotaPercent2(resolveRawQuotaPercent(item), {
    trulyFull: false,
    trulyExhausted: false,
  });
}

/**
 * 格式化配额百分比数字（不含 `%` 符号）：
 * 真满额（100）与真耗尽（0）简写为整数，其余统一展示固定 2 位小数（如 99.99、94.80）。
 */
export function formatQuotaPercent(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0';
  if (value >= 100) return '100';
  const clamped = Math.min(Math.max(Math.round(value * 100) / 100, 0.01), 99.99);
  return clamped.toFixed(2);
}
