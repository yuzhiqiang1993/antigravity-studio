import React, { useMemo, useState, useEffect } from 'react';
import { Calendar, ChevronLeft, ChevronRight } from 'lucide-react';
import { useTranslation } from '../i18n';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioSegmented } from './StudioSegmented';
import { StudioTextField } from './StudioTextField';
import { StudioCheckbox } from './StudioCheckbox';
import { StudioButton } from './StudioButton';
import { StudioIconButton } from './StudioIconButton';

/**
 * 复合型日期与时间范围选择面板弹窗
 *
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

export const StudioDateRangePicker: React.FC<StudioDateRangePickerProps> = ({ open, ...props }) =>
  open ? <DateRangeEditor {...props} /> : null;

function DateRangeEditor({ initial, onSelectPreset, onConfirm, onDismiss }: Omit<StudioDateRangePickerProps, 'open'>) {
  const { s, language } = useTranslation();
  const isEnglish = language === 'en-US';
  const [now] = useState(() => new Date());
  const { draft, patch, todayKey, startKey, effectiveEndKey, applyPreset, pickDay } = useRangeDraft(initial, now);
  const { startDate, endDate, startTime, endTime, followNow, activeField, selectedPreset, view } = draft;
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



  // 若选中了快捷预设则走 onSelectPreset，否则构造 CustomDateRange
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
      title={isEnglish ? 'Select Date & Time Range' : '选择日期区间'}
      icon={<Calendar size={18} />}
      maxWidth={620}
      onDismiss={onDismiss}
      contentClassName="pb-4"
      actions={<>
        <StudioButton size="sm" variant="text" onClick={onDismiss}>{s.commonCancel}</StudioButton>
        <StudioButton size="sm" variant="primary" onClick={handleConfirm} disabled={Boolean(rangeError)}>{s.commonConfirm}</StudioButton>
      </>}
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
                {s.usageSupportDateAndTime}
              </div>

              <RangeTimeField label={s.usageStartTimeLabel} date={startDate} time={startTime}
                selected={activeField === 'start'} onSelect={() => patch({ activeField: 'start', view: startDate })}
                onTime={startTime => patch({ startTime, selectedPreset: null })} />
              <RangeTimeField label={s.usageEndTimeLabel} date={followNow ? now : endDate}
                time={followNow ? toTimeKey(now) : endTime} selected={activeField === 'end'} disabled={followNow}
                onSelect={() => patch({ activeField: 'end', view: endDate })}
                onTime={endTime => patch({ endTime, selectedPreset: null })} />
              <StudioCheckbox checked={followNow} label={s.usageFollowNowLabel}
                onCheckedChange={checked => patch({ followNow: checked, activeField: checked ? 'start' : activeField, selectedPreset: null })} />

              {rangeError && (
                <div role="alert" className="text-[11px] text-[var(--studio-text-error)] font-medium pt-1">
                  {rangeError}
                </div>
              )}
            </div>

          </div>

          {/* 右侧：月度交互式日历网格 */}
          <RangeCalendar view={view} todayKey={todayKey} startKey={startKey} effectiveEndKey={effectiveEndKey}
            isEnglish={isEnglish} pickDay={pickDay} setView={view => patch({ view })} />
        </div>
    </StudioDialogScaffold>
  );
}

function useRangeDraft(initial: StudioDateRangePickerProps['initial'], now: Date) {
  const initialize = () => {
    const startDate = parseDateKey(initial?.start_date, now);
    return { startDate, endDate: parseDateKey(initial?.end_date, now), startTime: initial?.start_time || '00:00',
      endTime: initial?.end_time || toTimeKey(now), followNow: initial?.follow_now ?? true,
      activeField: 'start' as 'start' | 'end', selectedPreset: null as string | null, view: startDate };
  };
  const [draft, setDraft] = useState(initialize);
  useEffect(() => setDraft(initialize()), [initial, now]);
  const patch = (changes: Partial<typeof draft>) => setDraft(prev => ({ ...prev, ...changes }));
  const todayKey = toDateKey(now);
  const startKey = toDateKey(draft.startDate);
  const effectiveEndKey = draft.followNow ? todayKey : toDateKey(draft.endDate);
  const applyPreset = (key: string) => {
    const endDate = new Date();
    const startDate = new Date(endDate);
    if (key !== 'today') {
      const days = key === '24h' ? 1 : Number(key.replace('d', ''));
      // 单天预设是精确的 24 小时，多天预设按本地日历回退。
      if (days === 1) startDate.setTime(startDate.getTime() - 86_400_000);
      else startDate.setDate(startDate.getDate() - days);
    }
    patch({ startDate, endDate, view: startDate, selectedPreset: key, followNow: true,
      activeField: 'start', startTime: key === 'today' ? '00:00' : toTimeKey(startDate), endTime: toTimeKey(endDate) });
  };
  const pickDay = (day: Date) => {
    const key = toDateKey(day);
    if (key > todayKey) return;
    if (draft.activeField === 'start') {
      patch({ startDate: day, selectedPreset: null, ...(!draft.followNow && key > effectiveEndKey ? { endDate: day } : {}) });
    } else {
      patch({ endDate: day, selectedPreset: null, ...(key < startKey ? { startDate: day } : {}) });
    }
  };
  return { draft, patch, todayKey, startKey, effectiveEndKey, applyPreset, pickDay };
}


function RangeCalendar({ view, todayKey, startKey, effectiveEndKey, isEnglish, pickDay, setView }: {
  view: Date; todayKey: string; startKey: string; effectiveEndKey: string; isEnglish: boolean;
  pickDay: (day: Date) => void; setView: (month: Date) => void;
}) {
  const viewYear = view.getFullYear();
  const viewMonth = view.getMonth();
  const cells = useMemo(() => buildMonthGrid(viewYear, viewMonth), [viewYear, viewMonth]);
  const shiftMonth = (delta: number) => setView(new Date(viewYear, viewMonth + delta, 1));
  return (
    <div className="flex-1 rounded-xl border border-[var(--md-sys-color-outline-variant)]/80 p-3 bg-[var(--md-sys-color-surface-container-low)]">
      {/* 年月头部导航 */}
      <div className="flex items-center justify-between mb-3">
        <StudioIconButton size="xs" icon={<ChevronLeft size={14} />} contentDescription={isEnglish ? 'Previous month' : '上个月'} onClick={() => shiftMonth(-1)} />
        <span className="text-xs font-bold text-[var(--studio-text-primary)]">
          {isEnglish
            ? `${new Date(viewYear, viewMonth).toLocaleString('en-US', { month: 'long', year: 'numeric' })}`
            : `${viewYear} 年 ${viewMonth + 1} 月`}
        </span>
        <StudioIconButton size="xs" icon={<ChevronRight size={14} />} contentDescription={isEnglish ? 'Next month' : '下个月'} onClick={() => shiftMonth(1)} />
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
              aria-label={key}
              aria-pressed={isStart || isEnd}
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
  );
}


function RangeTimeField({ label, date, time, selected, disabled, onSelect, onTime }: {
  label: string; date: Date; time: string; selected: boolean; disabled?: boolean;
  onSelect: () => void; onTime: (value: string) => void;
}) {
  return (
    <div className={`flex items-center gap-2 rounded-xl border p-2.5 ${selected && !disabled
      ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)]'
      : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]'}`}>
      <button type="button" className="flex flex-1 flex-col items-start text-xs disabled:opacity-60"
        aria-pressed={selected} disabled={disabled} onClick={onSelect}>
        <span className="text-[10px] text-[var(--studio-text-muted)]">{label}</span>
        <strong>{formatDateWithSlash(date)}</strong>
      </button>
      <StudioTextField type="time" ariaLabel={label} height={26} fontSize={11} value={time}
        className="w-24" disabled={disabled} onValueChange={onTime} />
    </div>
  );
}
