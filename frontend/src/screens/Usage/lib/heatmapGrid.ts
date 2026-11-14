import type { DailyUsageBucket } from '../../../mygo';

export type HeatmapLevel = 0 | 1 | 2 | 3 | 4;

export interface HeatmapDayCell {
  date: string;
  month: number;
  dayOfMonth: number;
  weekdayIndex: number; // 0 = 周一 .. 6 = 周日
  isFuture: boolean;
  totalTokens: number;
  inputTokens: number;
  outputTokens: number;
  cacheTokens: number;
  cacheWriteTokens: number;
  reasoningTokens: number;
  callCount: number;
  costUsd: number;
  level: HeatmapLevel;
}

export interface HeatmapWeekColumn {
  colIndex: number;
  days: HeatmapDayCell[];
}

export interface HeatmapMonthLabel {
  colIndex: number;
  month: number; // 1..12
  year: number;
}

export interface HeatmapGridData {
  startDate: string;
  endDate: string;
  columns: HeatmapWeekColumn[];
  monthLabels: HeatmapMonthLabel[];
  totalTokens: number;
  totalCalls: number;
  totalCostUsd: number;
  activeDays: number;
  maxDailyTokens: number;
  maxDailyDate: string | null;
  scaleReferenceTokens: number;
  longestStreak: number;
  currentStreak: number;
}

/** 格式化本地日期为 YYYY-MM-DD，避免 toISOString 产生 UTC 跨日偏移。 */
export function formatLocalDateISO(date: Date): string {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

/** 将本地日期归零到当日午夜。 */
function startOfLocalDay(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

/** 周一 = 0 .. 周日 = 6。 */
export function getIsoWeekdayIndex(date: Date): number {
  return (date.getDay() + 6) % 7;
}

/**
 * 计算过去 N 周热力图网格的起始日期（YYYY-MM-DD，对齐至起始周的周一）。
 * 默认 weeks = 52，共生成 53 列（过去 52 整周 + 当前周）。
 */
export function getHeatmapStartDate(now = new Date(), weeks = 52): string {
  const today = startOfLocalDay(now);
  const currentWeekMondayOffset = getIsoWeekdayIndex(today);
  const currentMonday = new Date(
    today.getFullYear(),
    today.getMonth(),
    today.getDate() - currentWeekMondayOffset,
  );
  const gridStart = new Date(
    currentMonday.getFullYear(),
    currentMonday.getMonth(),
    currentMonday.getDate() - weeks * 7,
  );
  return formatLocalDateISO(gridStart);
}

/**
 * 根据当日消耗与区间峰值计算 5 档染色等级：
 * - Lv0: 无有效消耗
 * - Lv1..Lv4: 按历史最大日消耗的四分位梯度 (0~25%, 25%~50%, 50%~75%, >75%)
 */
export function getHeatmapLevel(tokens: number, maxTokens: number): HeatmapLevel {
  if (!Number.isFinite(tokens) || tokens <= 0 || !Number.isFinite(maxTokens) || maxTokens <= 0) {
    return 0;
  }
  const ratio = Math.min(1, tokens / maxTokens);
  if (ratio <= 0.25) return 1;
  if (ratio <= 0.5) return 2;
  if (ratio <= 0.75) return 3;
  return 4;
}

/**
 * 当活跃日 >= 10 天且历史单日最高值超过 P95 活跃日消耗的 2.5 倍时，
 * 使用 P95 作为热力染色参考分母，防止单日异常突发峰值把全年其余日子全压平为 Lv1。
 */
export function resolveEffectiveHeatmapScaleMax(activeDailyTokens: readonly number[], rawMaxTokens: number): number {
  if (!Number.isFinite(rawMaxTokens) || rawMaxTokens <= 0) {
    return 0;
  }
  if (activeDailyTokens.length < 10) {
    return rawMaxTokens;
  }
  const sorted = [...activeDailyTokens].sort((a, b) => a - b);
  const p95Idx = Math.min(sorted.length - 1, Math.floor((sorted.length - 1) * 0.95));
  const p95 = sorted[p95Idx] ?? 0;
  if (p95 > 0 && rawMaxTokens > p95 * 2.5) {
    return p95;
  }
  return rawMaxTokens;
}

/**
 * 将后端返回的日级聚合桶构造成 53 列 × 7 行的 GitHub 风格日历矩阵。
 */
export function buildHeatmapGrid(
  buckets: readonly DailyUsageBucket[],
  now = new Date(),
  weeks = 52,
): HeatmapGridData {
  const today = startOfLocalDay(now);
  const todayTime = today.getTime();
  const currentWeekMondayOffset = getIsoWeekdayIndex(today);
  const currentMonday = new Date(
    today.getFullYear(),
    today.getMonth(),
    today.getDate() - currentWeekMondayOffset,
  );
  const gridStart = new Date(
    currentMonday.getFullYear(),
    currentMonday.getMonth(),
    currentMonday.getDate() - weeks * 7,
  );

  // 仅保留标准 YYYY-MM-DD 日桶并建索引
  const bucketMap = new Map<string, DailyUsageBucket>();
  for (const b of buckets) {
    const key = (b?.date ?? '').trim();
    if (/^\d{4}-\d{2}-\d{2}$/.test(key)) {
      bucketMap.set(key, b);
    }
  }

  const totalCols = weeks + 1;
  const rawColumns: Omit<HeatmapDayCell, 'level'>[][] = [];
  const activeDailyTokens: number[] = [];
  let maxDailyTokens = 0;
  let maxDailyDate: string | null = null;
  let totalTokens = 0;
  let totalCalls = 0;
  let totalCostUsd = 0;
  let activeDays = 0;
  let longestStreak = 0;
  let runningStreak = 0;
  const activeFlags: boolean[] = [];

  for (let col = 0; col < totalCols; col++) {
    const days: Omit<HeatmapDayCell, 'level'>[] = [];
    for (let row = 0; row < 7; row++) {
      const cellDate = new Date(
        gridStart.getFullYear(),
        gridStart.getMonth(),
        gridStart.getDate() + col * 7 + row,
      );
      const isFuture = cellDate.getTime() > todayTime;
      const dateISO = formatLocalDateISO(cellDate);
      const bucket = !isFuture ? bucketMap.get(dateISO) : undefined;
      const tokens = Math.max(0, bucket?.total_tokens ?? 0);
      const calls = Math.max(0, bucket?.call_count ?? 0);
      const costUsd = Math.max(0, bucket?.cost_usd ?? 0);

      if (!isFuture) {
        totalTokens += tokens;
        totalCalls += calls;
        totalCostUsd += costUsd;
        const isActive = tokens > 0 || calls > 0;
        activeFlags.push(isActive);
        if (isActive) {
          activeDays += 1;
          runningStreak += 1;
          if (runningStreak > longestStreak) longestStreak = runningStreak;
        } else {
          runningStreak = 0;
        }
        if (tokens > 0) {
          activeDailyTokens.push(tokens);
        }
        if (tokens > maxDailyTokens) {
          maxDailyTokens = tokens;
          maxDailyDate = dateISO;
        }
      }

      days.push({
        date: dateISO,
        month: cellDate.getMonth() + 1,
        dayOfMonth: cellDate.getDate(),
        weekdayIndex: row,
        isFuture,
        totalTokens: tokens,
        inputTokens: Math.max(0, bucket?.input_tokens ?? 0),
        outputTokens: Math.max(0, bucket?.output_tokens ?? 0),
        cacheTokens: Math.max(0, bucket?.cache_tokens ?? 0),
        cacheWriteTokens: Math.max(0, bucket?.cache_write_tokens ?? 0),
        reasoningTokens: Math.max(0, bucket?.reasoning_tokens ?? 0),
        callCount: calls,
        costUsd,
      });
    }
    rawColumns.push(days);
  }

  // 计算截止今日的当前连续活跃天数（若今日尚无调用，允许从昨日延续计算）
  let currentStreak = 0;
  if (activeFlags.length > 0) {
    let cursor = activeFlags.length - 1;
    if (!activeFlags[cursor] && cursor > 0 && activeFlags[cursor - 1]) {
      cursor -= 1;
    }
    while (cursor >= 0 && activeFlags[cursor]) {
      currentStreak += 1;
      cursor -= 1;
    }
  }

  const scaleReferenceTokens = resolveEffectiveHeatmapScaleMax(activeDailyTokens, maxDailyTokens);

  // 分配颜色等级 Lv0..Lv4
  const columns: HeatmapWeekColumn[] = rawColumns.map((days, colIndex) => ({
    colIndex,
    days: days.map((cell) => ({
      ...cell,
      level: cell.isFuture ? 0 : getHeatmapLevel(cell.totalTokens, scaleReferenceTokens),
    })),
  }));

  // 顶部月份缩写定位：优先放在每月 1 号所在的列，避免相邻标签拥挤重叠
  const monthLabels: HeatmapMonthLabel[] = [];
  let lastLabelCol = -10;
  const colHasFirstOfMonth = (col: number) =>
    columns[col]?.days.some((d) => !d.isFuture && d.dayOfMonth === 1) ?? false;

  for (let col = 0; col < columns.length; col++) {
    const colDays = columns[col].days;
    const firstNonFuture = colDays.find((d) => !d.isFuture);
    if (!firstNonFuture) continue;

    if (col === 0) {
      const nextStartsMonth = colHasFirstOfMonth(1) || colHasFirstOfMonth(2);
      if (!nextStartsMonth) {
        monthLabels.push({
          colIndex: 0,
          month: firstNonFuture.month,
          year: Number(firstNonFuture.date.slice(0, 4)),
        });
        lastLabelCol = 0;
      }
      continue;
    }

    const monthStartDay = colDays.find((d) => !d.isFuture && d.dayOfMonth === 1);
    if (monthStartDay && col - lastLabelCol >= 3) {
      monthLabels.push({
        colIndex: col,
        month: monthStartDay.month,
        year: Number(monthStartDay.date.slice(0, 4)),
      });
      lastLabelCol = col;
    }
  }

  return {
    startDate: formatLocalDateISO(gridStart),
    endDate: formatLocalDateISO(today),
    columns,
    monthLabels,
    totalTokens,
    totalCalls,
    totalCostUsd,
    activeDays,
    maxDailyTokens,
    maxDailyDate,
    scaleReferenceTokens,
    longestStreak,
    currentStreak,
  };
}
