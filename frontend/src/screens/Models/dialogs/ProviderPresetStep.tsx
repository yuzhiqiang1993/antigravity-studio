import React, { useMemo, useState } from 'react';
import { ArrowRight, Plus, Search, X } from 'lucide-react';
import { Palettes } from '../../../theme/palettes';
import { useTranslation, type I18nKey } from '../../../i18n';
import { isChineseLanguage, localizedField } from '../../../i18n/language.ts';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import type { PresetTagType } from '../../../domain/model/types';
import type { PresetCategory, ProviderPresetTemplate } from '../../../types/ipc';

interface ProviderPresetStepProps {
  presets: ProviderPresetTemplate[];
  selectedPresetId: string | null;
  onSelectPreset: (preset: ProviderPresetTemplate) => void;
  onSelectCustom: (initialName?: string) => void;
  className?: string;
}

/** 分类顺序与标签 key。 */
const CATEGORY_TABS: { category: PresetCategory; labelKey: 'providerPresetCategoryAll' | 'providerPresetCategoryAggregator' | 'providerPresetCategoryRecommended' | 'providerPresetCategoryOfficial' | 'providerPresetCategoryLocalCustom' }[] = [
  { category: 'ALL', labelKey: 'providerPresetCategoryAll' },
  { category: 'RECOMMENDED', labelKey: 'providerPresetCategoryRecommended' },
  { category: 'OFFICIAL', labelKey: 'providerPresetCategoryOfficial' },
  { category: 'AGGREGATOR', labelKey: 'providerPresetCategoryAggregator' },
  { category: 'LOCAL_CUSTOM', labelKey: 'providerPresetCategoryLocalCustom' },
];

const TAG_BADGE_KEYS = {
  OFFICIAL: 'providerPresetTagOfficial',
  AGGREGATOR: 'providerPresetTagRouter',
  LOCAL: 'providerPresetTagLocal',
  CUSTOM: 'providerPresetCustomName',
} satisfies Record<PresetTagType, I18nKey>;

/**
 * Provider 预设选择步骤：
 * - 顶部分类药丸 Tab + 搜索框（支持名称、描述、域名与协议关键词过滤）；
 * - 3 列卡片展示完整服务商名称、类型标记与一行简介，避免名称被裁切。
 */

function usePresetSearch(props: ProviderPresetStepProps) {
  const { presets, onSelectPreset, onSelectCustom } = props;

  const { s, t, language } = useTranslation();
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

  return {
    s, t, language, category, setCategory, query, setQuery, filteredPresets, handleSearchKeyDown,
  };
}

function renderPresetGrid(props: ProviderPresetStepProps, search: ReturnType<typeof usePresetSearch>) {
  const { selectedPresetId, onSelectPreset, onSelectCustom } = props;
  const { s, t, language, query, filteredPresets } = search;
  // 服务商目录的 tag_text 保留了中文细分标签，其他语言按 tag_type 显示。
  const useChineseCatalogFields = isChineseLanguage(language);

  return (
    <div className="min-h-0 flex-1 overflow-y-auto pr-0.5 pb-2">
      <div className="grid grid-cols-3 gap-2.5">
        {filteredPresets.map((preset) => {
          const isSelected = selectedPresetId === preset.id;
          const isCustomCard = preset.is_custom_card || preset.id === 'custom_openai';
          const displayName = isCustomCard
            ? s.providerPresetCustomName
            : localizedField(language, { zh: preset.name, en: preset.name_en });
          const description = localizedField(language, { zh: preset.description, en: preset.description_en });
          const iconChar = useChineseCatalogFields ? preset.icon_char : (preset.icon_char || displayName).slice(0, 1);
          const badge = useChineseCatalogFields || !Object.prototype.hasOwnProperty.call(TAG_BADGE_KEYS, preset.tag_type)
            ? preset.tag_text
            : s[TAG_BADGE_KEYS[preset.tag_type as PresetTagType]];

          return (
            <button
              key={preset.id}
              type="button"
              title={`${displayName} — ${description}`}
              onClick={() => (isCustomCard ? onSelectCustom() : onSelectPreset(preset))}
              className={`flex h-[62px] w-full cursor-pointer items-center gap-3 rounded-xl px-3.5 text-left transition-all duration-150 group ${
                isCustomCard
                  ? 'border border-dashed border-[color-mix(in_srgb,var(--md-sys-color-primary)_55%,transparent)] bg-[color-mix(in_srgb,var(--studio-badge-active-bg)_55%,transparent)] hover:bg-[var(--studio-badge-active-hover-bg)]'
                  : isSelected
                    ? 'border-2 border-[var(--md-sys-color-primary)] bg-[var(--studio-badge-active-bg)] shadow-2xs'
                    : 'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] bg-[var(--md-sys-color-surface)] hover:bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-outline)]'
              }`}
            >
              <span
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[13px] font-bold"
                style={{
                  backgroundColor: isCustomCard
                    ? 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)'
                    : `color-mix(in srgb, ${preset.icon_color || Palettes.white.light.primary} 15%, transparent)`,
                  color: isCustomCard ? 'var(--studio-badge-active-fg)' : preset.icon_color || 'var(--studio-text-accent)',
                }}
              >
                {isCustomCard ? <Plus size={16} /> : iconChar}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <div className="flex items-center justify-between gap-1.5">
                  <span
                    className={`min-w-0 truncate text-[13.5px] font-semibold ${
                      isCustomCard || isSelected
                        ? 'text-[var(--studio-badge-active-fg)]'
                        : 'text-[var(--studio-text-primary)]'
                    }`}
                  >
                    {displayName}
                  </span>
                  {!isCustomCard && badge && (
                    <span className="shrink-0 rounded bg-[var(--md-sys-color-surface-variant)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--studio-text-secondary)]">
                      {badge}
                    </span>
                  )}
                </div>
                <span className="truncate text-[11.5px] text-[var(--studio-text-muted)]">
                  {description}
                </span>
              </div>
            </button>
          );
        })}
      </div>

      {filteredPresets.length === 0 && (
        <div className="flex w-full flex-col items-center gap-3 py-14">
          <span className="text-[13px]" style={{ color: 'var(--md-sys-color-on-surface-variant)' }}>
            {query.trim() ? t('providerPresetSearchNoResults', { query }) : s.providerPresetEmpty}
          </span>
          {query.trim() !== '' && (
            <button
              type="button"
              onClick={() => onSelectCustom(query.trim())}
              className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border px-3 text-xs font-semibold studio-badge-active hover:bg-[var(--studio-badge-active-hover-bg)] transition-colors"
            >
              <span>{t('providerPresetSearchEmptyAction', { query: query.trim() })}</span>
              <ArrowRight size={13} />
            </button>
          )}
        </div>
      )}
    </div>
  );
}

export const ProviderPresetStep: React.FC<ProviderPresetStepProps> = (props) => {
  const { className } = props;

  const search = usePresetSearch(props);
  const { s, category, setCategory, query, setQuery, handleSearchKeyDown } = search;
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

        <div className="flex h-9 w-[240px] items-center gap-2 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 focus-within:border-[var(--md-sys-color-primary)] focus-within:ring-2 focus-within:ring-[color-mix(in_srgb,var(--md-sys-color-primary)_15%,transparent)] transition-all">
          <Search size={14} className="shrink-0 text-[var(--studio-icon-muted)]" />
          <input
            autoFocus
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={handleSearchKeyDown}
            placeholder={s.providerSearchPlaceholder}
            className="min-w-0 flex-1 bg-transparent text-xs text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)] outline-none"
          />
          {query !== '' && (
            <button
              type="button"
              onClick={() => setQuery('')}
              aria-label={s.providerPresetClearSearch}
              className="flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)]"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      {/* 3 列宽卡片网格：名称完整呈现 + 简介一行 */}
      {renderPresetGrid(props, search)}
    </div>
  );
};
