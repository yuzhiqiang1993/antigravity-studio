import React from 'react';
import { AlertTriangle, Trash2 } from 'lucide-react';
import { useTranslation } from '../../../i18n';

export interface HostLocalApiKeyNoticeProps {
  disabled?: boolean;
  onClear?: () => void;
}

/** 宿主机本地原生 Gemini API Key 冲突提示条，显式触发受用户确认的清除动作。 */
export const HostLocalApiKeyNotice: React.FC<HostLocalApiKeyNoticeProps> = ({
  disabled = false,
  onClear,
}) => {
  const { s } = useTranslation();

  return (
    <div
      className="mt-1.5 flex items-start justify-between gap-2 rounded-lg border px-2 py-1.5 text-[10px] leading-snug"
      style={{
        borderColor: 'var(--studio-badge-warning-border)',
        backgroundColor: 'color-mix(in srgb, var(--studio-badge-warning-bg, #FEF3C7) 55%, transparent)',
        color: 'var(--studio-badge-warning-fg, #B45309)',
      }}
      onClick={(e) => e.stopPropagation()}
    >
      <div className="flex items-start gap-1.5 min-w-0">
        <AlertTriangle size={12} className="mt-0.5 shrink-0" />
        <div className="min-w-0">
          <div className="font-semibold">{s.hostLocalApiKeyBannerTitle}</div>
          <div className="opacity-90 break-words">{s.hostLocalApiKeyBannerDesc}</div>
        </div>
      </div>
      {onClear && (
        <button
          type="button"
          disabled={disabled}
          onClick={onClear}
          className="inline-flex h-6 shrink-0 items-center gap-1 rounded-[5px] border px-1.5 text-[10px] font-semibold transition-colors cursor-pointer disabled:cursor-not-allowed disabled:opacity-50"
          style={{
            borderColor: 'var(--studio-badge-warning-border)',
            backgroundColor: 'var(--md-sys-color-surface)',
            color: 'var(--studio-badge-warning-fg, #B45309)',
          }}
        >
          <Trash2 size={10} />
          <span>{s.hostLocalApiKeyClearBtn}</span>
        </button>
      )}
    </div>
  );
};
