import React, { useMemo, useState } from 'react';
import { Search, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { PresetCategory, PresetProviderTemplate } from '../types';

export interface ProviderPresetStepProps {
  presets: PresetProviderTemplate[];
  selectedPresetId: string | null;
  onSelectPreset: (preset: PresetProviderTemplate) => void;
  onSelectCustom: () => void;
  className?: string;
}

/** 分类顺序与标签 key（1:1 对齐 CMP `ProviderPresetStep` 的分类 Tab）。 */
const CATEGORY_TABS: { category: PresetCategory; labelKey: 'providerPresetCategoryAll' | 'providerPresetCategoryAggregator' | 'providerPresetCategoryRecommended' | 'providerPresetCategoryOfficial' | 'providerPresetCategoryLocalCustom' }[] = [
  { category: 'ALL', labelKey: 'providerPresetCategoryAll' },
  { category: 'AGGREGATOR', labelKey: 'providerPresetCategoryAggregator' },
  { category: 'RECOMMENDED', labelKey: 'providerPresetCategoryRecommended' },
  { category: 'OFFICIAL', labelKey: 'providerPresetCategoryOfficial' },
  { category: 'LOCAL_CUSTOM', labelKey: 'providerPresetCategoryLocalCustom' },
];

/**
 * Provider 预设选择步骤（1:1 对齐 CMP `ProviderPresetStep.kt`）。
 *
 * - 顶部分类药丸 Tab（全部 / 聚合平台 / 常用推荐 / 官方厂商 / 本地自定义）+ 搜索框；
 * - 5 列网格预设卡片，自定义卡走虚线渐变边框，选中卡走实线主色边框；
 * - 预设数据全部来自后端 `GetProviderPresets()`，前端不做任何硬编码。
 */
export const ProviderPresetStep: React.FC<ProviderPresetStepProps> = ({
  presets,
  selectedPresetId,
  onSelectPreset,
  onSelectCustom,
  className,
}) => {
  const { s, language } = useTranslation();
  const isZh = language !== 'en-US';
  const [category, setCategory] = useState<PresetCategory>('ALL');
  const [query, setQuery] = useState('');

  const filteredPresets = useMemo(() => {
    const byCategory =
      category === 'ALL' ? presets : presets.filter((preset) => (preset.categories ?? []).includes(category));
    if (query.trim() === '') return byCategory;
    const lower = query.trim().toLowerCase();
    return byCategory.filter(
      (preset) =>
        preset.name.toLowerCase().includes(lower) ||
        (preset.name_en ?? '').toLowerCase().includes(lower) ||
        (preset.default_base_url ?? '').toLowerCase().includes(lower),
    );
  }, [presets, category, query]);

  return (
    <div className={`flex w-full flex-col gap-3 overflow-hidden px-6 py-4 ${className ?? ''}`}>
      {/* 分类 Tab + 搜索（1:1 对齐 CMP ProviderPresetStep） */}
      <div className="flex w-full flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-0.5 rounded-lg bg-slate-100/60 dark:bg-slate-800/50 p-0.5 border border-slate-200/50 dark:border-slate-700/50">
          {CATEGORY_TABS.map((tab) => {
            const selected = category === tab.category;
            return (
              <button
                key={tab.category}
                type="button"
                onClick={() => setCategory(tab.category)}
                className={`cursor-pointer rounded-md px-3 py-1.5 text-xs font-medium transition-all duration-150 ${
                  selected
                    ? 'bg-white dark:bg-slate-700 text-sky-600 dark:text-sky-400 shadow-sm'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                }`}
              >
                {s[tab.labelKey]}
              </button>
            );
          })}
        </div>

        <div className="flex h-9 w-[220px] items-center gap-2 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900/80 px-2.5">
          <Search size={14} className="shrink-0 text-slate-400 dark:text-slate-500" />
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={s.providerSearchPlaceholder}
            className="min-w-0 flex-1 bg-transparent text-xs text-slate-800 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 outline-none"
          />
          {query !== '' && (
            <button
              type="button"
              onClick={() => setQuery('')}
              className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      {/* 预设网格（5 列固定，对齐 CMP LazyVerticalGrid） */}
      <div className="min-h-0 flex-1 overflow-y-auto pb-2">
        <div className="grid grid-cols-5 gap-2.5">
          {filteredPresets.map((preset) => {
            const isSelected = selectedPresetId === preset.id;
            const isCustomCard = preset.is_custom_card || preset.id === 'custom_openai';
            const displayName = isCustomCard
              ? s.providerPresetCustomName
              : isZh
                ? preset.name
                : preset.name_en || preset.name;
            const iconChar = isZh ? preset.icon_char : (preset.icon_char || preset.name_en || preset.name).slice(0, 1);

            return (
              <button
                key={preset.id}
                type="button"
                title={isZh ? preset.description : preset.description_en || preset.description}
                onClick={() => (isCustomCard ? onSelectCustom() : onSelectPreset(preset))}
                className={`flex h-[42px] w-full cursor-pointer items-center gap-2.5 rounded-[10px] px-3 text-left transition-all duration-150 group ${
                  isCustomCard
                    ? 'border-2 border-dashed border-sky-400/70 dark:border-sky-500/60 bg-gradient-to-r from-sky-50/40 to-indigo-50/30 dark:from-sky-950/30 dark:to-indigo-950/20 hover:from-sky-50/60 hover:to-indigo-50/40 dark:hover:from-sky-950/40 dark:hover:to-indigo-950/30'
                    : isSelected
                      ? 'border-2 border-sky-500 bg-sky-50/60 dark:bg-sky-950/40 shadow-xs'
                      : 'border border-slate-200/80 dark:border-slate-700/60 bg-white dark:bg-slate-800/50 hover:bg-slate-50 dark:hover:bg-slate-800/80 hover:border-slate-300 dark:hover:border-slate-600'
                }`}
              >
                <span
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-xs font-bold"
                  style={{
                    backgroundColor: isCustomCard
                      ? 'rgba(14, 165, 233, 0.15)'
                      : `color-mix(in srgb, ${preset.icon_color || '#0284C7'} 16%, transparent)`,
                    color: isCustomCard ? '#0284C7' : preset.icon_color || '#0284C7',
                  }}
                >
                  {iconChar}
                </span>
                <span
                  className={`min-w-0 flex-1 truncate text-sm font-semibold ${
                    isCustomCard
                      ? 'text-sky-600 dark:text-sky-400'
                      : isSelected
                        ? 'text-sky-600 dark:text-sky-400'
                        : 'text-slate-800 dark:text-slate-100 group-hover:text-slate-900 dark:group-hover:text-white'
                  }`}
                >
                  {displayName}
                </span>
              </button>
            );
          })}
        </div>

        {filteredPresets.length === 0 && (
          <div className="flex w-full flex-col items-center gap-2 py-12">
            <span className="text-[13px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.providerNoModelsFound.replace('$query', query)}
            </span>
          </div>
        )}
      </div>
    </div>
  );
};
