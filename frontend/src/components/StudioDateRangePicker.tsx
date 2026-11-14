import React, { useMemo, useState, useEffect } from 'react';
import { Calendar, ChevronLeft, ChevronRight } from 'lucide-react';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioSegmented } from './StudioSegmented';

/**
 * 复合型日期与时间范围选择面板弹窗
 *
 * 1:1 严格对齐 Kotlin `ui/.../screens/usage/UsageDateRangePicker.kt`：
 * 1. 顶部快捷预设选项胶囊栏 [当天] [1天] [7天] [14天] [30天]，选中即在弹窗内生效联动；
 * 2. 左侧时间配置面板：开始时间卡片、结束时间卡片（跟随当前开关开启时置灰只读）、跟随当前复选框、底栏取消与确定按钮；
 * 3. 右侧月度日历网格：翻月切换、起止高亮药丸背景与中间区间淡色连通条、未来日期禁止选择；
 * 4. 完美支持暗色模式与 Material 3 视觉令牌。
 */

export interface StudioDateRangeResult {
  start_date: string;
  end_date: string;
  start_time: string;
  end_time: string;
  follow_now: boolean;
}

interface StudioDateRangePickerProps {
  open: boolean;
  initial?: StudioDateRangeResult | null;
  /** 选择快捷预设（直接切换 timeRange，无需自定义区间） */
  onSelectPreset: (presetKey: string) => void;
  /** 确认自定义区间 */
  onConfirm: (range: StudioDateRangeResult) => void;
  onDismiss: () => void;
}

const WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六'];
const WEEKDAYS_EN = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'];

const PRESET_CAPSULES: { key: string; labelZh: string; labelEn: string }[] = [
  { key: 'today', labelZh: '当天', labelEn: 'Today' },
  { key: '1d', labelZh: '1 天', labelEn: '1 Day' },
  { key: '7d', labelZh: '7 天', labelEn: '7 Days' },
  { key: '14d', labelZh: '14 天', labelEn: '14 Days' },
  { key: '30d', labelZh: '30 天', labelEn: '30 Days' },
];

function toDateKey(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function formatDateWithSlash(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())}`;
}

function toTimeKey(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function parseDateKey(value: string | undefined, fallback: Date): Date {
  if (!value) return fallback;
  const m = /^(\d{4})[-/](\d{2})[-/](\d{2})/.exec(value.trim());
  if (!m) return fallback;
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  return Number.isNaN(d.getTime()) ? fallback : d;
}

/** 月历格子：前后补足到整周 */
function buildMonthGrid(year: number, month: number): (Date | null)[] {
  const first = new Date(year, month, 1);
  const startOffset = first.getDay();
  const daysInMonth = new Date(year, month + 1, 0).getDate();
  const cells: (Date | null)[] = [];
  for (let i = 0; i < startOffset; i++) cells.push(null);
  for (let d = 1; d <= daysInMonth; d++) cells.push(new Date(year, month, d));
  return cells;
}

export const StudioDateRangePicker: React.FC<StudioDateRangePickerProps> = ({
  open,
  initial,
  onSelectPreset,
  onConfirm,
  onDismiss,
}) => {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const now = useMemo(() => new Date(), [open]);

  // 初始化当前选中的预设
  const [selectedPreset, setSelectedPreset] = useState<string | null>(null);

  // 初始化起止日期与时间
  const [startDate, setStartDate] = useState<Date>(() => parseDateKey(initial?.start_date, now));
  const [startTime, setStartTime] = useState<string>(() => initial?.start_time || '00:00');

  const [endDate, setEndDate] = useState<Date>(() => parseDateKey(initial?.end_date, now));
  const [endTime, setEndTime] = useState<string>(() => initial?.end_time || toTimeKey(now));

  const [followNow, setFollowNow] = useState<boolean>(() => initial?.follow_now ?? true);

  // 当前激活编辑的字段：'start' | 'end'
  const [activeField, setActiveField] = useState<'start' | 'end'>('start');

  // 右侧日历当前展示的年月
  const [viewYear, setViewYear] = useState(() => startDate.getFullYear());
  const [viewMonth, setViewMonth] = useState(() => startDate.getMonth());

  // 每次打开弹窗时重新根据 initial 与当前时间同步新鲜状态
  useEffect(() => {
    if (open) {
      const parsedStart = parseDateKey(initial?.start_date, now);
      const parsedEnd = parseDateKey(initial?.end_date, now);
      setStartDate(parsedStart);
      setStartTime(initial?.start_time || '00:00');
      setEndDate(parsedEnd);
      setEndTime(initial?.end_time || toTimeKey(now));
      setFollowNow(initial?.follow_now ?? true);
      setViewYear(parsedStart.getFullYear());
      setViewMonth(parsedStart.getMonth());
      setActiveField('start');
      setSelectedPreset(null);
    }
  }, [open, initial, now]);

  // 月历网格计算：所有 Hook 必须无条件在顶部声明，严禁在 return null 之后调用（遵循 React Rules of Hooks）
  const cells = useMemo(() => {
    if (!open) return [];
    return buildMonthGrid(viewYear, viewMonth);
  }, [open, viewYear, viewMonth]);

  if (!open) return null;

  const todayKey = toDateKey(now);
  const startKey = toDateKey(startDate);
  const effectiveEndKey = followNow ? todayKey : toDateKey(endDate);
  const getRangeError = () => {
    const currentNow = Date.now();
    const start = new Date(`${startKey}T${startTime || '00:00'}`).getTime();
    // 固定结束时间包含所选整分钟，与后端区间解析保持一致。
    const end = followNow
      ? currentNow
      : new Date(`${effectiveEndKey}T${endTime || '23:59'}`).getTime() + 59_999;
    if (!Number.isFinite(start) || !Number.isFinite(end)) return s.studioDateRangeInvalid;
    if (start > currentNow) return s.studioDateRangeStartInFuture;
    return start < end ? '' : s.studioDateRangeReversed;
  };
  const rangeError = getRangeError();

  // 1:1 对齐 CMP applyPreset：更新弹窗内部状态，不立即关闭弹窗
  const applyPreset = (key: string) => {
    setSelectedPreset(key);
    const currNow = new Date();
    const currToday = currNow;
    const currTimeStr = toTimeKey(currNow);

    if (key === 'today') {
      setStartDate(currToday);
      setStartTime('00:00');
      setEndDate(currToday);
      setEndTime(currTimeStr);
      setFollowNow(true);
      setViewYear(currToday.getFullYear());
      setViewMonth(currToday.getMonth());
    } else {
      const days = key === '1d' || key === '24h' ? 1 : Number(key.replace('d', ''));
      const start = new Date(currNow);
      // 与后端一致：1 天是 24 小时，7/14/30 天按本地日历日回退，跨夏令时不偏一小时。
      if (days === 1) start.setTime(start.getTime() - 86_400_000);
      else start.setDate(start.getDate() - days);
      setStartDate(start);
      setStartTime(toTimeKey(start));
      setEndDate(currToday);
      setEndTime(currTimeStr);
      setFollowNow(true);
      setViewYear(start.getFullYear());
      setViewMonth(start.getMonth());
    }
  };

  const shiftMonth = (delta: number) => {
    const next = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(next.getFullYear());
    setViewMonth(next.getMonth());
  };

  const pickDay = (d: Date) => {
    const key = toDateKey(d);
    if (key > todayKey) return;

    if (activeField === 'start') {
      setStartDate(d);
      if (toDateKey(d) > effectiveEndKey && !followNow) {
        setEndDate(d);
      }
      setSelectedPreset(null);
    } else {
      setEndDate(d);
      if (toDateKey(d) < startKey) {
        setStartDate(d);
      }
      setSelectedPreset(null);
    }
  };

  // 1:1 对齐 CMP 确定动作：若选中了快捷预设则走 onSelectPreset，否则构造 CustomDateRange
  const handleConfirm = () => {
    if (getRangeError()) return;
    if (selectedPreset) {
      onSelectPreset(selectedPreset);
    } else {
      onConfirm({
        start_date: toDateKey(startDate),
        end_date: followNow ? '' : toDateKey(endDate),
        start_time: startTime,
        end_time: followNow ? '' : endTime,
        follow_now: followNow,
      });
    }
  };

  return (
    <StudioDialogScaffold
      title={isEnglish ? 'Select Date & Time Range' : (s as any).usageDateRangeDialogTitle || '选择日期区间'}
      icon={<Calendar size={18} />}
      maxWidth={620}
      onDismiss={onDismiss}
      contentClassName="pb-6"
    >
      {/* 1. 顶部快捷预设选项胶囊栏 [当天] [1天] [7天] [14天] [30天] (1:1 对齐 CMP PresetCapsule) */}
        <div className="mb-4">
          <StudioSegmented<string>
            size="sm"
            value={selectedPreset}
            onChange={(key) => applyPreset(key)}
            options={PRESET_CAPSULES.map((p) => ({
              value: p.key,
              label: isEnglish ? p.labelEn : p.labelZh,
            }))}
          />
        </div>

        {/* 分割线 */}
        <div className="h-px bg-[var(--md-sys-color-outline-variant)]/70 mb-4" />

        {/* 2. 主体左右分栏布局 */}
        <div className="flex gap-5">
          {/* 左侧：时间配置与操作面板 (宽 240px) */}
          <div className="w-60 shrink-0 flex flex-col justify-between space-y-3">
            <div className="space-y-3">
              <div className="text-[11px] text-[var(--studio-text-muted)]">
                {(s as any).usageSupportDateAndTime || '支持按日期和时间筛选'}
              </div>

              {/* 开始时间卡片 */}
              <div
                onClick={() => {
                  setActiveField('start');
                  setViewYear(startDate.getFullYear());
                  setViewMonth(startDate.getMonth());
                }}
                className={`rounded-xl border p-2.5 cursor-pointer transition-all ${
                  activeField === 'start'
                    ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,transparent)] ring-1 ring-[color-mix(in_srgb,var(--md-sys-color-primary)_35%,transparent)] shadow-xs'
                    : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)]'
                }`}
              >
                <div className="text-[10px] text-[var(--studio-text-muted)] mb-1">
                  {(s as any).usageStartTimeLabel || '开始时间'}
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-bold text-[var(--studio-text-primary)]">
                    {formatDateWithSlash(startDate)}
                  </span>
                  <input
                    type="time"
                    value={startTime}
                    onChange={(e) => {
                      setStartTime(e.target.value);
                      setSelectedPreset(null);
                    }}
                    onClick={(e) => e.stopPropagation()}
                    className="ml-auto px-1.5 py-0.5 text-[11px] border border-[var(--md-sys-color-outline-variant)] rounded-md bg-[var(--md-sys-color-surface-container-lowest)] text-[var(--studio-text-primary)] focus:outline-none focus:border-[var(--md-sys-color-primary)]"
                  />
                </div>
              </div>

              {/* 结束时间卡片 */}
              <div
                onClick={() => {
                  if (!followNow) {
                    setActiveField('end');
                    setViewYear(endDate.getFullYear());
                    setViewMonth(endDate.getMonth());
                  }
                }}
                className={`rounded-xl border p-2.5 transition-all ${
                  followNow
                    ? 'opacity-60 cursor-not-allowed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]'
                    : activeField === 'end'
                      ? 'border-[var(--md-sys-color-primary)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,transparent)] ring-1 ring-[color-mix(in_srgb,var(--md-sys-color-primary)_35%,transparent)] shadow-xs cursor-pointer'
                      : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)] cursor-pointer'
                }`}
              >
                <div className="text-[10px] text-[var(--studio-text-muted)] mb-1">
                  {(s as any).usageEndTimeLabel || '结束时间'}
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-bold text-[var(--studio-text-primary)]">
                    {formatDateWithSlash(followNow ? now : endDate)}
                  </span>
                  <input
                    type="time"
                    disabled={followNow}
                    value={followNow ? toTimeKey(now) : endTime}
                    onChange={(e) => {
                      setEndTime(e.target.value);
                      setSelectedPreset(null);
                    }}
                    onClick={(e) => e.stopPropagation()}
                    className={`ml-auto px-1.5 py-0.5 text-[11px] border border-[var(--md-sys-color-outline-variant)] rounded-md bg-[var(--md-sys-color-surface-container-lowest)] text-[var(--studio-text-primary)] focus:outline-none focus:border-[var(--md-sys-color-primary)] ${
                      followNow ? 'cursor-not-allowed opacity-75' : ''
                    }`}
                  />
                </div>
              </div>

              {/* 结束时间跟随当前时刻 Checkbox */}
              <label className="flex items-center gap-2 text-xs text-[var(--studio-text-secondary)] cursor-pointer pt-1">
                <input
                  type="checkbox"
                  checked={followNow}
                  onChange={(e) => {
                    const checked = e.target.checked;
                    setFollowNow(checked);
                    if (checked) {
                      setActiveField('start');
                    }
                    setSelectedPreset(null);
                  }}
                  className="w-3.5 h-3.5 rounded border-[var(--md-sys-color-outline-variant)] accent-[var(--md-sys-color-primary)] cursor-pointer"
                />
                <span>{(s as any).usageFollowNowLabel || '结束时间跟随当前时刻'}</span>
              </label>

              {rangeError && (
                <div role="alert" className="text-[11px] text-[var(--studio-text-error)] font-medium pt-1">
                  {rangeError}
                </div>
              )}
            </div>

            {/* 底部操作按钮 [取消] [确定] */}
            <div className="flex items-center justify-end gap-2 pt-2 border-t border-[var(--md-sys-color-outline-variant)]/60">
              <button
                type="button"
                onClick={onDismiss}
                className="px-3.5 py-1.5 text-xs font-medium text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/70 rounded-lg cursor-pointer transition-colors"
              >
                {(s as any).commonCancel || '取消'}
              </button>
              <button
                type="button"
                onClick={handleConfirm}
                disabled={Boolean(rangeError)}
                className="px-4 py-1.5 text-xs font-bold text-[var(--md-sys-color-on-primary)] bg-[var(--md-sys-color-primary)] hover:brightness-95 rounded-lg shadow-xs cursor-pointer transition-all active:scale-95 disabled:opacity-50 disabled:cursor-not-allowed"
              >
                {(s as any).commonConfirm || '确定'}
              </button>
            </div>
          </div>

          {/* 右侧：月度交互式日历网格 */}
          <div className="flex-1 rounded-xl border border-[var(--md-sys-color-outline-variant)]/80 p-3 bg-[var(--md-sys-color-surface-container-low)]">
            {/* 年月头部导航 */}
            <div className="flex items-center justify-between mb-3">
              <button
                type="button"
                onClick={() => shiftMonth(-1)}
                className="p-1 rounded-lg text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/70 cursor-pointer transition-colors"
              >
                <ChevronLeft size={14} />
              </button>
              <span className="text-xs font-bold text-[var(--studio-text-primary)]">
                {isEnglish
                  ? `${new Date(viewYear, viewMonth).toLocaleString('en-US', { month: 'long', year: 'numeric' })}`
                  : `${viewYear} 年 ${viewMonth + 1} 月`}
              </span>
              <button
                type="button"
                onClick={() => shiftMonth(1)}
                className="p-1 rounded-lg text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/70 cursor-pointer transition-colors"
              >
                <ChevronRight size={14} />
              </button>
            </div>

            {/* 星期行 */}
            <div className="grid grid-cols-7 gap-1 text-center mb-1">
              {(isEnglish ? WEEKDAYS_EN : WEEKDAYS).map((w) => (
                <div key={w} className="text-[10px] text-[var(--studio-text-muted)] py-0.5">
                  {w}
                </div>
              ))}
            </div>

            {/* 日历格子网格 */}
            <div className="grid grid-cols-7 gap-1 text-center">
              {cells.map((d, i) => {
                if (!d) return <div key={`empty-${i}`} className="h-7" />;
                const key = toDateKey(d);
                const isStart = key === startKey;
                const isEnd = key === effectiveEndKey;
                const inRange = key > startKey && key < effectiveEndKey;
                const isFuture = key > todayKey;

                return (
                  <button
                    key={key}
                    type="button"
                    disabled={isFuture}
                    onClick={() => pickDay(d)}
                    className={`h-7 rounded-lg text-[11px] transition-all active:scale-90 ${
                      isStart || isEnd
                        ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] font-bold shadow-xs'
                        : inRange
                          ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_60%,transparent)] text-[var(--md-sys-color-on-primary-container)] font-medium'
                          : isFuture
                            ? 'text-[var(--studio-text-muted)] opacity-45 cursor-not-allowed'
                            : 'text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)] cursor-pointer'
                    }`}
                  >
                    {d.getDate()}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
    </StudioDialogScaffold>
  );
};
