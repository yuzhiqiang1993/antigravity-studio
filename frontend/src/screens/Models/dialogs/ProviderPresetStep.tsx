import React, { useMemo, useState } from 'react';
import { ArrowRight, Plus, Search, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/StudioSegmented';
import type { PresetCategory, PresetProviderTemplate, PresetTagType } from '../types';

export interface ProviderPresetStepProps {
  presets: PresetProviderTemplate[];
  selectedPresetId: string | null;
  onSelectPreset: (preset: PresetProviderTemplate) => void;
  onSelectCustom: (initialName?: string) => void;
  className?: string;
}

/** 分类顺序与标签 key（1:1 对齐 CMP `ProviderPresetStep` 的分类 Tab）。 */
const CATEGORY_TABS: { category: PresetCategory; labelKey: 'providerPresetCategoryAll' | 'providerPresetCategoryAggregator' | 'providerPresetCategoryRecommended' | 'providerPresetCategoryOfficial' | 'providerPresetCategoryLocalCustom' }[] = [
  { category: 'ALL', labelKey: 'providerPresetCategoryAll' },
  { category: 'RECOMMENDED', labelKey: 'providerPresetCategoryRecommended' },
  { category: 'OFFICIAL', labelKey: 'providerPresetCategoryOfficial' },
  { category: 'AGGREGATOR', labelKey: 'providerPresetCategoryAggregator' },
  { category: 'LOCAL_CUSTOM', labelKey: 'providerPresetCategoryLocalCustom' },
];

function tagBadgeLabel(preset: PresetProviderTemplate, isZh: boolean): string {
  if (isZh) return preset.tag_text;
  const map: Record<PresetTagType, string> = {
    OFFICIAL: 'Official',
    AGGREGATOR: 'Router',
    LOCAL: 'Local',
    CUSTOM: 'Custom',
  };
  return map[preset.tag_type] ?? preset.tag_text;
}

/**
 * Provider 预设选择步骤：
 * - 顶部分类药丸 Tab + 搜索框（支持名称、描述、域名与协议关键词过滤）；
 * - 3 列卡片展示完整服务商名称、类型标记与一行简介，避免名称被裁切。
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
        preset.id.toLowerCase().includes(lower) ||
        preset.name.toLowerCase().includes(lower) ||
        (preset.name_en ?? '').toLowerCase().includes(lower) ||
        (preset.description ?? '').toLowerCase().includes(lower) ||
        (preset.description_en ?? '').toLowerCase().includes(lower) ||
        (preset.protocol ?? '').toLowerCase().includes(lower) ||
        (preset.default_base_url ?? '').toLowerCase().includes(lower),
    );
  }, [presets, category, query]);

  const handleSearchKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== 'Enter') return;
    if (filteredPresets.length === 1) {
      const only = filteredPresets[0];
      if (only.is_custom_card || only.id === 'custom_openai') {
        onSelectCustom(query.trim() || undefined);
      } else {
        onSelectPreset(only);
      }
    } else if (filteredPresets.length === 0 && query.trim() !== '') {
      onSelectCustom(query.trim());
    }
  };

  return (
    <div className={`flex w-full flex-col gap-3.5 overflow-hidden px-6 py-4 ${className ?? ''}`}>
      {/* 分类 Tab + 搜索 */}
      <div className="flex w-full flex-wrap items-center justify-between gap-3">
        <StudioSegmented<PresetCategory>
          size="sm"
          value={category}
          onChange={setCategory}
          options={CATEGORY_TABS.map((tab) => ({
            value: tab.category,
            label: s[tab.labelKey],
          }))}
        />

        <div className="flex h-9 w-[240px] items-center gap-2 rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900/80 px-2.5 focus-within:border-sky-500 focus-within:ring-2 focus-within:ring-sky-500/15 transition-all">
          <Search size={14} className="shrink-0 text-[var(--studio-icon-muted)]" />
          <input
            autoFocus
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={handleSearchKeyDown}
            placeholder={s.providerSearchPlaceholder}
            className="min-w-0 flex-1 bg-transparent text-xs text-slate-800 dark:text-slate-100 placeholder-slate-400 dark:placeholder-slate-500 outline-none"
          />
          {query !== '' && (
            <button
              type="button"
              onClick={() => setQuery('')}
              aria-label="Clear search"
              className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--studio-icon-muted)] hover:text-slate-600 dark:hover:text-slate-200"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      {/* 3 列宽卡片网格：名称完整呈现 + 简介一行 */}
      <div className="min-h-0 flex-1 overflow-y-auto pr-0.5 pb-2">
        <div className="grid grid-cols-3 gap-2.5">
          {filteredPresets.map((preset) => {
            const isSelected = selectedPresetId === preset.id;
            const isCustomCard = preset.is_custom_card || preset.id === 'custom_openai';
            const displayName = isCustomCard
              ? s.providerPresetCustomName
              : isZh
                ? preset.name
                : preset.name_en || preset.name;
            const description = isZh
              ? preset.description
              : preset.description_en || preset.description;
            const iconChar = isZh ? preset.icon_char : (preset.icon_char || preset.name_en || preset.name).slice(0, 1);
            const badge = tagBadgeLabel(preset, isZh);

            return (
              <button
                key={preset.id}
                type="button"
                title={`${displayName} — ${description}`}
                onClick={() => (isCustomCard ? onSelectCustom() : onSelectPreset(preset))}
                className={`flex h-[62px] w-full cursor-pointer items-center gap-3 rounded-xl px-3.5 text-left transition-all duration-150 group ${
                  isCustomCard
                    ? 'border border-dashed border-sky-400/75 dark:border-sky-500/60 bg-sky-50/35 dark:bg-sky-950/25 hover:bg-sky-50/70 dark:hover:bg-sky-950/40'
                    : isSelected
                      ? 'border-2 border-sky-500 bg-sky-50/60 dark:bg-sky-950/40 shadow-2xs'
                      : 'border border-slate-200/85 dark:border-slate-700/65 bg-white dark:bg-slate-800/50 hover:bg-slate-50/90 dark:hover:bg-slate-800/85 hover:border-slate-300 dark:hover:border-slate-600'
                }`}
              >
                <span
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[13px] font-bold"
                  style={{
                    backgroundColor: isCustomCard
                      ? 'rgba(14, 165, 233, 0.14)'
                      : `color-mix(in srgb, ${preset.icon_color || '#0284C7'} 15%, transparent)`,
                    color: isCustomCard ? '#0284C7' : preset.icon_color || '#0284C7',
                  }}
                >
                  {isCustomCard ? <Plus size={16} /> : iconChar}
                </span>
                <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <div className="flex items-center justify-between gap-1.5">
                    <span
                      className={`min-w-0 truncate text-[13.5px] font-semibold ${
                        isCustomCard || isSelected
                          ? 'text-[var(--studio-text-accent)]'
                          : 'text-slate-800 dark:text-slate-100 group-hover:text-slate-900 dark:group-hover:text-white'
                      }`}
                    >
                      {displayName}
                    </span>
                    {!isCustomCard && badge && (
                      <span className="shrink-0 rounded bg-slate-100 dark:bg-slate-700/70 px-1.5 py-0.5 text-[10px] font-medium text-slate-500 dark:text-slate-300">
                        {badge}
                      </span>
                    )}
                  </div>
                  <span className="truncate text-[11.5px] text-slate-500 dark:text-slate-400">
                    {description}
                  </span>
                </div>
              </button>
            );
          })}
        </div>

        {filteredPresets.length === 0 && (
          <div className="flex w-full flex-col items-center gap-3 py-14">
            <span className="text-[13px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {s.providerNoModelsFound.replace('$query', query)}
            </span>
            {query.trim() !== '' && (
              <button
                type="button"
                onClick={() => onSelectCustom(query.trim())}
                className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-sky-300 dark:border-sky-700 bg-sky-50/70 dark:bg-sky-950/40 px-3 text-xs font-semibold text-[var(--studio-text-accent)] hover:bg-sky-100/70 dark:hover:bg-sky-900/50 transition-colors"
              >
                <span>{s.providerPresetSearchEmptyAction.replace('$query', query.trim())}</span>
                <ArrowRight size={13} />
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
};
