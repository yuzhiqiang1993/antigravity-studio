import React from 'react';
import { Brain, Image as ImageIcon, FileText, Wrench, Info } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { ModelMetaInfoRows } from '../components/ModelMetaInfo';
import type { ModelMetaInfo } from '../types';

/**
 * 能力详情类弹窗集合（1:1 对齐 CMP `ModelCapabilityDialogs.kt`）。
 *
 * 三个弹窗共享同一套骨架：Header（图标 + 标题 + 模型名）→ 说明 → 明细列表 → 「知道了」。
 */

/** 弹窗骨架（统一使用 StudioDialogScaffold + Header + Footer 结构）。 */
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

  return (
    <StudioDialogScaffold
      title={title}
      subtitle={modelName}
      icon={icon}
      maxWidth={maxWidth}
      zIndex={9150}
      onDismiss={onDismiss}
      actions={
        <StudioButton
          variant="primary"
          size="sm"
          onClick={onDismiss}
        >
          {s.commonGotIt}
        </StudioButton>
      }
    >
      <div className="flex flex-col gap-4">
        {children}
      </div>
    </StudioDialogScaffold>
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
