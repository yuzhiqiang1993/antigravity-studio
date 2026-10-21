import React from 'react';
import type { I18nDictionary } from '../../../i18n';
import type { ModelMetaInfo as ModelMetaInfoData } from '../types';
import { formatTokenDisplay } from '../providerUtils';

export interface ModelMetaInfoRowsProps {
  meta: ModelMetaInfoData;
  s: I18nDictionary;
  className?: string;
}

/** 单行键值对（1:1 对齐 CMP `ModelInfoDialog.InfoRow`）。 */
const InfoRow: React.FC<{ label: string; value: string; mono?: boolean }> = ({ label, value, mono }) => (
  <div className="flex w-full items-center justify-between gap-4">
    <span className="shrink-0 text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
      {label}
    </span>
    <span
      className={`truncate text-[12px] font-semibold ${mono ? 'font-mono' : ''}`}
      style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
      title={value}
    >
      {value}
    </span>
  </div>
);

/**
 * 模型规格键值表（1:1 对齐 CMP `ModelInfoDialog` 内嵌的元信息卡片）。
 *
 * 上下文与输出上限直接读取后端下发的真实数值；未配置时回落对应 i18n 文案。
 */
export const ModelMetaInfoRows: React.FC<ModelMetaInfoRowsProps> = ({ meta, s, className }) => {
  const contextValue =
    meta.contextLimit !== undefined && meta.contextLimit !== null && meta.contextLimit > 0
      ? `${formatTokenDisplay(meta.contextLimit, s.commonNotSet)} (${meta.contextLimit})`
      : s.modelSpecsDynamicConfig;

  const outputValue =
    meta.outputLimit !== undefined && meta.outputLimit !== null && meta.outputLimit > 0
      ? `${formatTokenDisplay(meta.outputLimit, s.commonNotSet)} (${meta.outputLimit})`
      : s.modelSpecsDefaultLimit;

  const rolesValue = meta.roles.length > 0 ? meta.roles.join(', ') : s.modelSpecsDynamicConfig;

  return (
    <div
      className={`flex w-full flex-col gap-3 rounded-xl border px-4 py-3.5 ${className ?? ''}`}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
      }}
    >
      <InfoRow label={s.modelSpecsId} value={meta.id} mono />
      <InfoRow label={s.modelSpecsContextWindow} value={contextValue} />
      <InfoRow label={s.modelSpecsMaxOutput} value={outputValue} />
      <InfoRow label={s.modelSpecsRoles} value={rolesValue} />
    </div>
  );
};
