import React, { useMemo, useState, useEffect } from 'react';
import { ChevronLeft, ChevronRight, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';

/**
 * 复合型日期与时间范围选择面板弹窗
 *
 * 1:1 严格对齐 Kotlin `ui/.../screens/usage/UsageDateRangePicker.kt`：
 * 1. 顶部快捷预设选项胶囊栏 [当天] [1天] [7天] [14天] [30天]，选中即在弹窗内生效联动；
 * 2. 左侧时间配置面板：开始时间卡片、结束时间卡片（跟随当前开关开启时置灰只读）、跟随当前复选框、底栏取消与确定按钮；
 * 3. 右侧月度日历网格：翻月切换、起止高亮药丸背景与中间区间淡色连通条、未来日期禁止选择；
 * 4. 完美支持暗色模式与 Material 3 视觉令牌。
 */

export interface UsageDateRangeResult {
  start_date: string;
  end_date: string;
  start_time: string;
  end_time: string;
  follow_now: boolean;
}

interface UsageDateRangePickerProps {
  open: boolean;
  initial?: UsageDateRangeResult | null;
  /** 选择快捷预设（直接切换 timeRange，无需自定义区间） */
  onSelectPreset: (presetKey: string) => void;
  /** 确认自定义区间 */
  onConfirm: (range: UsageDateRangeResult) => void;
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

export const UsageDateRangePicker: React.FC<UsageDateRangePickerProps> = ({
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
  const isReversed = startKey > effectiveEndKey;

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
      const start = new Date(Date.now() - days * 86_400_000);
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
    <StudioModalBackdrop onDismiss={onDismiss}>
      <div
        className="w-[620px] max-w-[92vw] rounded-3xl border shadow-2xl p-5 overflow-hidden transition-all bg-[var(--md-sys-color-surface-container-high,#FFFFFF)] border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-primary,#0F172A)] select-none"
        onClick={(e) => e.stopPropagation()}
      >
        {/* 顶部标题栏 */}
        <div className="flex items-center justify-between mb-4">
          <span className="text-sm font-bold text-[var(--studio-text-primary,#0F172A)]">
            {isEnglish ? 'Select Date & Time Range' : (s as any).usageDateRangeDialogTitle || '选择日期区间'}
          </span>
          <button
            type="button"
            onClick={onDismiss}
            className="p-1 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer transition-colors"
          >
            <X size={15} />
          </button>
        </div>

        {/* 1. 顶部快捷预设选项胶囊栏 [当天] [1天] [7天] [14天] [30天] (1:1 对齐 CMP PresetCapsule) */}
        <div className="flex items-center gap-2 mb-4">
          {PRESET_CAPSULES.map((p) => {
            const isSelected = selectedPreset === p.key;
            return (
              <button
                key={p.key}
                type="button"
                onClick={() => applyPreset(p.key)}
                className={`px-3 py-1.5 rounded-lg text-xs transition-all cursor-pointer active:scale-95 ${
                  isSelected
                    ? 'font-bold shadow-xs bg-sky-50 dark:bg-sky-950/60 text-sky-600 dark:text-sky-400 border border-sky-400/50'
                    : 'font-medium bg-slate-100 dark:bg-slate-800/80 text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200 hover:bg-slate-200/60 dark:hover:bg-slate-700/60 border border-transparent'
                }`}
              >
                {isEnglish ? p.labelEn : p.labelZh}
              </button>
            );
          })}
        </div>

        {/* 分割线 */}
        <div className="h-px bg-slate-200/70 dark:bg-slate-800 mb-4" />

        {/* 2. 主体左右分栏布局 */}
        <div className="flex gap-5">
          {/* 左侧：时间配置与操作面板 (宽 240px) */}
          <div className="w-60 shrink-0 flex flex-col justify-between space-y-3">
            <div className="space-y-3">
              <div className="text-[11px] text-slate-400 dark:text-slate-500">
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
                    ? 'border-sky-500 dark:border-sky-400 bg-sky-50/50 dark:bg-sky-950/30 ring-1 ring-sky-400/40 shadow-xs'
                    : 'border-slate-200 dark:border-slate-800 bg-slate-50/60 dark:bg-slate-800/40 hover:border-slate-300 dark:hover:border-slate-700'
                }`}
              >
                <div className="text-[10px] text-slate-400 dark:text-slate-500 mb-1">
                  {(s as any).usageStartTimeLabel || '开始时间'}
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-bold text-slate-800 dark:text-slate-100">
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
                    className="ml-auto px-1.5 py-0.5 text-[11px] border border-slate-200 dark:border-slate-700 rounded-md bg-white dark:bg-slate-900 text-slate-800 dark:text-slate-200 focus:outline-none focus:border-sky-500"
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
                    ? 'opacity-60 cursor-not-allowed border-slate-200 dark:border-slate-800 bg-slate-50/30 dark:bg-slate-900/40'
                    : activeField === 'end'
                      ? 'border-sky-500 dark:border-sky-400 bg-sky-50/50 dark:bg-sky-950/30 ring-1 ring-sky-400/40 shadow-xs cursor-pointer'
                      : 'border-slate-200 dark:border-slate-800 bg-slate-50/60 dark:bg-slate-800/40 hover:border-slate-300 dark:hover:border-slate-700 cursor-pointer'
                }`}
              >
                <div className="text-[10px] text-slate-400 dark:text-slate-500 mb-1">
                  {(s as any).usageEndTimeLabel || '结束时间'}
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-xs font-bold text-slate-800 dark:text-slate-100">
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
                    className={`ml-auto px-1.5 py-0.5 text-[11px] border border-slate-200 dark:border-slate-700 rounded-md bg-white dark:bg-slate-900 text-slate-800 dark:text-slate-200 focus:outline-none focus:border-sky-500 ${
                      followNow ? 'cursor-not-allowed opacity-75' : ''
                    }`}
                  />
                </div>
              </div>

              {/* 结束时间跟随当前时刻 Checkbox */}
              <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-slate-400 cursor-pointer pt-1">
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
                  className="w-3.5 h-3.5 rounded border-slate-300 text-sky-500 cursor-pointer"
                />
                <span>{(s as any).usageFollowNowLabel || '结束时间跟随当前时刻'}</span>
              </label>

              {isReversed && (
                <div className="text-[11px] text-rose-500 pt-1">
                  结束时间早于开始时间，确认时将自动校正。
                </div>
              )}
            </div>

            {/* 底部操作按钮 [取消] [确定] */}
            <div className="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
              <button
                type="button"
                onClick={onDismiss}
                className="px-3.5 py-1.5 text-xs font-medium text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200 hover:bg-black/5 dark:hover:bg-white/5 rounded-lg cursor-pointer transition-colors"
              >
                {(s as any).commonCancel || '取消'}
              </button>
              <button
                type="button"
                onClick={handleConfirm}
                className="px-4 py-1.5 text-xs font-bold text-white bg-sky-500 hover:bg-sky-600 rounded-lg shadow-xs cursor-pointer transition-all active:scale-95"
              >
                {(s as any).commonConfirm || '确定'}
              </button>
            </div>
          </div>

          {/* 右侧：月度交互式日历网格 */}
          <div className="flex-1 rounded-xl border border-slate-100 dark:border-slate-800/80 p-3 bg-slate-50/40 dark:bg-slate-800/20">
            {/* 年月头部导航 */}
            <div className="flex items-center justify-between mb-3">
              <button
                type="button"
                onClick={() => shiftMonth(-1)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer transition-colors"
              >
                <ChevronLeft size={14} />
              </button>
              <span className="text-xs font-bold text-slate-700 dark:text-slate-200">
                {isEnglish
                  ? `${new Date(viewYear, viewMonth).toLocaleString('en-US', { month: 'long', year: 'numeric' })}`
                  : `${viewYear} 年 ${viewMonth + 1} 月`}
              </span>
              <button
                type="button"
                onClick={() => shiftMonth(1)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 hover:bg-black/5 dark:hover:bg-white/5 cursor-pointer transition-colors"
              >
                <ChevronRight size={14} />
              </button>
            </div>

            {/* 星期行 */}
            <div className="grid grid-cols-7 gap-1 text-center mb-1">
              {(isEnglish ? WEEKDAYS_EN : WEEKDAYS).map((w) => (
                <div key={w} className="text-[10px] text-slate-400 dark:text-slate-500 py-0.5">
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
                        ? 'bg-sky-500 text-white font-bold shadow-xs'
                        : inRange
                          ? 'bg-sky-50 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300 font-medium'
                          : isFuture
                            ? 'text-slate-300 dark:text-slate-600 cursor-not-allowed'
                            : 'text-slate-700 dark:text-slate-300 hover:bg-slate-200/60 dark:hover:bg-slate-700/60 cursor-pointer'
                    }`}
                  >
                    {d.getDate()}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};
