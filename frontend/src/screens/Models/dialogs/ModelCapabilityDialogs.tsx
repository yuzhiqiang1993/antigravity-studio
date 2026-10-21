import React, { useState } from 'react';
import { X, Brain, Image as ImageIcon, FileText, Wrench, Info } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { ModelMetaInfoRows } from '../components/ModelMetaInfo';
import type { ModelMetaInfo } from '../types';

/**
 * 能力详情类弹窗集合（1:1 对齐 CMP `ModelCapabilityDialogs.kt`）。
 *
 * 三个弹窗共享同一套骨架：Header（图标 + 标题 + 模型名）→ 说明 → 明细列表 → 「知道了」。
 */

/** 弹窗骨架（1:1 对齐 CMP 三处 `StudioDialogSurface` + Header + Footer 结构）。 */
interface CapabilityDialogShellProps {
  icon: React.ReactNode;
  title: string;
  modelName: string;
  onDismiss: () => void;
  children: React.ReactNode;
  maxWidth?: number;
}

const CapabilityDialogShell: React.FC<CapabilityDialogShellProps> = ({
  icon,
  title,
  modelName,
  onDismiss,
  children,
  maxWidth = 480,
}) => {
  const { s } = useTranslation();
  const [visible, setVisible] = useState(false);

  React.useEffect(() => {
    const timer = requestAnimationFrame(() => setVisible(true));
    return () => cancelAnimationFrame(timer);
  }, []);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onDismiss();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onDismiss]);

  return (
    <StudioModalBackdrop onDismiss={onDismiss} zIndex={9150}>
      <div
        className="flex max-h-[86vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl transition-all duration-200 ease-out"
        style={{
          width: `min(${maxWidth}px, 92vw)`,
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          color: 'var(--studio-text-primary, #0F172A)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
          transform: visible ? 'scale(1)' : 'scale(0.97)',
          opacity: visible ? 1 : 0,
        }}
        role="dialog"
        aria-modal="true"
        aria-label={title}
      >
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-5.5">
          {/* Header */}
          <div className="flex w-full items-center justify-between gap-3">
            <div className="flex min-w-0 items-center gap-3">
              <div
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] border"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 20%, transparent)',
                  color: 'var(--md-sys-color-primary, #0284C7)',
                }}
              >
                {icon}
              </div>
              <div className="flex min-w-0 flex-col gap-0.5">
                <span className="text-[16px] font-bold leading-tight">{title}</span>
                <span
                  className="truncate font-mono text-[12px]"
                  style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
                  title={modelName}
                >
                  {modelName}
                </span>
              </div>
            </div>

            <button
              type="button"
              onClick={onDismiss}
              aria-label={s.commonClose}
              className="flex h-[30px] w-[30px] shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            >
              <X size={16} />
            </button>
          </div>

          <div
            className="h-px w-full shrink-0"
            style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 45%, transparent)' }}
          />

          {children}

          <div className="flex w-full justify-end">
            <button
              type="button"
              onClick={onDismiss}
              className="h-[34px] cursor-pointer rounded-lg px-4 text-[12px] font-medium transition-all hover:brightness-[1.05] active:scale-[0.98]"
              style={{
                backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
                color: 'var(--md-sys-color-on-primary, #FFFFFF)',
              }}
            >
              {s.commonGotIt}
            </button>
          </div>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};

/** 明细条目（1:1 对齐 CMP `ModalityItem`）。 */
const DetailItem: React.FC<{
  icon: React.ReactNode;
  title: string;
  desc: string;
  enabled: boolean;
}> = ({ icon, title, desc, enabled }) => (
  <div
    className="flex w-full items-center gap-3 rounded-xl border px-3.5 py-3"
    style={{
      backgroundColor: enabled
        ? 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 22%, transparent)',
      borderColor: enabled
        ? 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 18%, transparent)',
    }}
  >
    <div
      className="flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-lg"
      style={{
        backgroundColor: enabled
          ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 8%, transparent)',
        color: enabled
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)',
      }}
    >
      {icon}
    </div>

    <div className="flex min-w-0 flex-col gap-0.5">
      <span
        className="text-[14px] font-semibold"
        style={{
          color: enabled
            ? 'var(--md-sys-color-on-surface, #0F172A)'
            : 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 40%, transparent)',
        }}
      >
        {title}
      </span>
      <span
        className="text-[12px]"
        style={{
          color: enabled
            ? 'var(--md-sys-color-on-surface-variant, #475569)'
            : 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 40%, transparent)',
        }}
      >
        {desc}
      </span>
    </div>
  </div>
);

export interface ReasoningDetailDialogProps {
  modelName: string;
  reasoningLevels: string[];
  onDismiss: () => void;
}

/** 推理档位详情弹窗（1:1 对齐 CMP `ReasoningDetailDialog`）。 */
export const ReasoningDetailDialog: React.FC<ReasoningDetailDialogProps> = ({
  modelName,
  reasoningLevels,
  onDismiss,
}) => {
  const { s } = useTranslation();

  const levelDescription = (level: string): string => {
    switch (level.toLowerCase()) {
      case 'high':
      case 'max':
      case 'x-high':
      case 'x_high':
        return s.modelReasoningHighDesc;
      case 'medium':
        return s.modelReasoningMediumDesc;
      case 'low':
        return s.modelReasoningLowDesc;
      default:
        return s.modelReasoningAdaptiveDesc;
    }
  };

  return (
    <CapabilityDialogShell
      icon={<Brain size={20} />}
      title={s.modelReasoningTitle}
      modelName={modelName}
      onDismiss={onDismiss}
    >
      <span className="text-[14px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
        {s.modelReasoningDesc}
      </span>

      <div className="flex w-full flex-col gap-2">
        {reasoningLevels.map((level) => (
          <div
            key={level}
            className="flex w-full items-center gap-2.5 rounded-xl border px-3.5 py-3"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
            }}
          >
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: 'var(--md-sys-color-primary, #0284C7)' }}
            />
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
                {s.modelReasoningLevel.replace('$level', level)}
              </span>
              <span className="text-[12px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {levelDescription(level)}
              </span>
            </div>
          </div>
        ))}
      </div>
    </CapabilityDialogShell>
  );
};

export interface MultimodalDetailDialogProps {
  modelName: string;
  supportsVision: boolean;
  onDismiss: () => void;
}

/** 多模态输入详情弹窗（1:1 对齐 CMP `MultimodalDetailDialog`）。 */
export const MultimodalDetailDialog: React.FC<MultimodalDetailDialogProps> = ({
  modelName,
  supportsVision,
  onDismiss,
}) => {
  const { s } = useTranslation();

  return (
    <CapabilityDialogShell
      icon={<ImageIcon size={20} />}
      title={s.modelVisionTitle}
      modelName={modelName}
      onDismiss={onDismiss}
    >
      <span className="text-[14px]" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
        {s.modelVisionDesc}
      </span>

      <div className="flex w-full flex-col gap-2">
        <DetailItem
          icon={<ImageIcon size={18} />}
          title={s.modelVisionImageTitle}
          desc={s.modelVisionImageDesc}
          enabled={supportsVision}
        />
        <DetailItem
          icon={<FileText size={18} />}
          title={s.modelVisionDocTitle}
          desc={s.modelVisionDocDesc}
          enabled
        />
        <DetailItem
          icon={<Wrench size={18} />}
          title={s.modelToolsFunctionTitle}
          desc={s.modelToolsFunctionDesc}
          enabled
        />
      </div>
    </CapabilityDialogShell>
  );
};

export interface ModelInfoDialogProps {
  meta: ModelMetaInfo;
  onDismiss: () => void;
}

/** 模型规格详情弹窗（1:1 对齐 CMP `ModelInfoDialog`）。 */
export const ModelInfoDialog: React.FC<ModelInfoDialogProps> = ({ meta, onDismiss }) => {
  const { s } = useTranslation();

  return (
    <CapabilityDialogShell
      icon={<Info size={20} />}
      title={s.modelSpecsTitle}
      modelName={meta.name}
      onDismiss={onDismiss}
      maxWidth={500}
    >
      <ModelMetaInfoRows meta={meta} s={s} />
    </CapabilityDialogShell>
  );
};
