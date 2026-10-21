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
      {/* 分类 Tab + 搜索 */}
      <div className="flex w-full flex-wrap items-center justify-between gap-3">
        <div
          className="flex items-center gap-0.5 rounded-lg border p-0.5"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 5%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
          }}
        >
          {CATEGORY_TABS.map((tab) => {
            const selected = category === tab.category;
            return (
              <button
                key={tab.category}
                type="button"
                onClick={() => setCategory(tab.category)}
                className={`cursor-pointer rounded-md px-3 py-1.5 text-[12px] transition-all duration-150 ${
                  selected ? 'font-semibold shadow-sm' : 'font-medium'
                }`}
                style={{
                  backgroundColor: selected ? 'var(--md-sys-color-surface, #FFFFFF)' : 'transparent',
                  color: selected
                    ? 'var(--md-sys-color-primary, #0284C7)'
                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                }}
              >
                {s[tab.labelKey]}
              </button>
            );
          })}
        </div>

        <div
          className="flex h-8 w-[220px] items-center gap-2 rounded-lg border px-2.5"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <Search size={14} className="shrink-0" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }} />
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={s.providerSearchPlaceholder}
            className="min-w-0 flex-1 bg-transparent text-[12px] outline-none"
            style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
          />
          {query !== '' && (
            <button
              type="button"
              onClick={() => setQuery('')}
              className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      {/* 预设网格 */}
      <div className="min-h-0 flex-1 overflow-y-auto pb-2">
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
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
                className="flex h-[42px] w-full cursor-pointer items-center gap-2.5 rounded-[10px] px-3 text-left transition-all duration-150 hover:brightness-[1.02] active:scale-[0.99]"
                style={{
                  backgroundColor: isCustomCard
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)'
                    : isSelected
                      ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)'
                      : 'var(--md-sys-color-surface, #FFFFFF)',
                  borderStyle: isCustomCard || !isSelected ? 'dashed' : 'solid',
                  borderWidth: 2,
                  borderColor: isCustomCard
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 75%, transparent)'
                    : isSelected
                      ? 'var(--md-sys-color-primary, #0284C7)'
                      : 'color-mix(in srgb, var(--md-sys-color-outline, #94A3B8) 65%, transparent)',
                }}
              >
                <span
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[12px] font-bold"
                  style={{
                    backgroundColor: `color-mix(in srgb, ${preset.icon_color || '#0284C7'} 12%, transparent)`,
                    color: preset.icon_color || '#0284C7',
                  }}
                >
                  {iconChar}
                </span>
                <span
                  className="min-w-0 flex-1 truncate text-[14px] font-semibold"
                  style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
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
