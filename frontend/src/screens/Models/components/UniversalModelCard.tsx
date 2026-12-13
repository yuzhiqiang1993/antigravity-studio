import React, { useState } from 'react';
import {
  Image,
  Wrench,
  Brain,
  Layers,
  MoreVertical,
  Info,
  Pencil,
  Trash2,
  Gauge,
  RefreshCw,
  AlertTriangle,
} from 'lucide-react';
import {
  FastModeToggle,
  FastTierTestControl,
  renderConnectivityControl,
  ToolCallTestControl,
  type ToolCallTestControlProps,
} from './ModelCardConnectivity';
import { ModelBrandChip, MODEL_BRANDS } from './ModelBrand';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
} from '../../../components/ui/StudioMenu';
import { useTranslation } from '../../../i18n';
import { usePrivacyStore } from '../../../stores/usePrivacyStore';
import { maskTextEmails } from '../../../utils/privacy';
import type { ModelTestStatus, UniversalModelCardUiState } from '../../../domain/model/types';

export interface UniversalModelCardProps {
  state: UniversalModelCardUiState;
  testStatus: ModelTestStatus | null;
  toolTest?: Omit<ToolCallTestControlProps, 'modelName' | 'isPrivacyMode'> | null;
  fastTest?: Omit<ToolCallTestControlProps, 'modelName' | 'isPrivacyMode'> | null;
}

/** 计算可用上下文占模型物理总窗的刻度百分比（返回 null 表示不显示比例条填充）。 */
function computeAllocationRatio(state: UniversalModelCardUiState): number | null {
  const total = state.contextTokens;
  const effective = state.effectiveContextTokens;
  if (!total || total <= 0 || !effective || effective <= 0) return null;
  const pct = Math.round((effective / total) * 100);
  return Math.max(6, Math.min(100, pct));
}

/** 生成自适应主题的双色渐变进度条样式（停用模型退让为中性灰）。 */
function getAllocationBarStyle(ratio: number, isCustom: boolean, isEnabled: boolean): React.CSSProperties {
  if (!isEnabled) {
    return {
      width: `${ratio}%`,
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline) 52%, transparent)',
    };
  }
  return {
    width: `${ratio}%`,
    background: isCustom
      ? 'linear-gradient(90deg, var(--md-sys-color-primary) 0%, color-mix(in srgb, var(--md-sys-color-primary) 46%, var(--md-sys-color-tertiary)) 100%)'
      : 'linear-gradient(90deg, color-mix(in srgb, var(--md-sys-color-primary) 56%, var(--md-sys-color-secondary)) 0%, color-mix(in srgb, var(--md-sys-color-tertiary) 44%, var(--md-sys-color-primary)) 100%)',
  };
}

function useModelCardState(props: UniversalModelCardProps) {
  const { state, testStatus: effectiveTestStatus } = props;
  const { s } = useTranslation();
  const isPrivacyMode = usePrivacyStore((store) => store.isPrivacyMode);
  const [menuOpen, setMenuOpen] = useState(false);

  const isTesting = effectiveTestStatus?.status === 'PENDING';
  const hasConnectivitySlot = Boolean(state.onTest || effectiveTestStatus);
  const brand = MODEL_BRANDS[state.brand] ?? MODEL_BRANDS.CUSTOM;
  const hasMenuActions = Boolean(state.onEdit || state.onDelete || state.onTest);
  const contextLabel = state.outputLimitText
    ? `${state.contextLimitText}/${state.outputLimitText}`
    : state.contextLimitText;

  return {
    s,
    isPrivacyMode,
    menuOpen,
    setMenuOpen,
    effectiveTestStatus,
    isTesting,
    title: maskTextEmails(state.title, isPrivacyMode),
    subtitle: maskTextEmails(state.subtitle ?? '', isPrivacyMode),
    hasConnectivitySlot,
    hasMenuActions,
    contextLabel,
    brandColorVar: brand.colorVar,
  };
}

function renderTrailingAction(props: UniversalModelCardProps, card: ReturnType<typeof useModelCardState>) {
  const { state } = props;
  const { s, menuOpen, setMenuOpen, isTesting, hasMenuActions } = card;

  if (!hasMenuActions) {
    if (!state.onOpenInfoDetail) return null;
    return (
      <StudioTooltip text={s.modelsSpecsDesc} position="above">
        <button
          type="button"
          onClick={state.onOpenInfoDetail}
          aria-label={s.modelsSpecsDesc}
          className="inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-tertiary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] active:scale-[0.96]"
        >
          <Info size={14.5} />
        </button>
      </StudioTooltip>
    );
  }

  return (
    <div className="relative">
      <StudioTooltip text={s.accountsMoreActionsTooltip} position="above">
        <button
          type="button"
          onClick={() => setMenuOpen((open) => !open)}
          aria-label={s.accountsMoreActionsTooltip}
          aria-expanded={menuOpen}
          className="inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-[var(--studio-text-tertiary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] active:scale-[0.96]"
        >
          <MoreVertical size={15} />
        </button>
      </StudioTooltip>

      <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} align="right" minWidth={176}>
        {state.onTest && (
          <StudioDropdownMenuItem
            leadingIcon={
              isTesting ? (
                <RefreshCw size={14} className="animate-spin text-[var(--studio-status-warning)]" />
              ) : (
                <Gauge size={14} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />
              )
            }
            text={isTesting ? s.modelsTesting : s.modelsTestConnection}
            disabled={isTesting}
            onClick={() => {
              setMenuOpen(false);
              state.onTest!();
            }}
          />
        )}
        {state.onOpenInfoDetail && (
          <StudioDropdownMenuItem
            leadingIcon={<Info size={14} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />}
            text={s.modelsSpecsDesc}
            onClick={() => {
              setMenuOpen(false);
              state.onOpenInfoDetail!();
            }}
          />
        )}
        {state.onEdit && (
          <StudioDropdownMenuItem
            leadingIcon={<Pencil size={14} style={{ color: 'var(--md-sys-color-on-surface-variant)' }} />}
            text={s.modelsEditModel}
            onClick={() => {
              setMenuOpen(false);
              state.onEdit!();
            }}
          />
        )}
        {state.onDelete && (
          <>
            <StudioMenuDivider />
            <StudioDropdownMenuItem
              isDestructive
              leadingIcon={<Trash2 size={14} />}
              text={s.modelsDeleteModel}
              onClick={() => {
                setMenuOpen(false);
                state.onDelete!();
              }}
            />
          </>
        )}
      </StudioDropdownMenu>
    </div>
  );
}

function renderCardHeader(props: UniversalModelCardProps, card: ReturnType<typeof useModelCardState>) {
  const { state } = props;
  const { s, title, subtitle } = card;
  const switchDesc = state.isEnabled ? s.modelsEnabledDesc : s.modelsDisabledDesc;

  return (
    <div className="flex items-start justify-between gap-2.5">
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <span className={state.isEnabled ? 'shrink-0' : 'shrink-0 grayscale opacity-50 transition-all'}>
          <ModelBrandChip brand={state.brand} size={34} />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <div className="flex min-w-0 items-center gap-1.5">
            <span
              className="min-w-0 truncate text-[14.5px] font-semibold leading-snug"
              style={{ color: state.isEnabled ? 'var(--studio-text-primary)' : 'var(--studio-text-muted)' }}
              title={title}
            >
              {title}
            </span>
          </div>
          <span
            className="min-h-[16px] truncate font-mono text-[11.5px] leading-snug"
            style={{ color: 'var(--studio-text-muted)' }}
            title={subtitle && subtitle !== title ? subtitle : undefined}
          >
            {subtitle && subtitle !== title ? subtitle : '\u00A0'}
          </span>
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-1.5 pt-0.5">
        <StudioTooltip text={switchDesc} position="above">
          <StudioSwitch
            size="sm"
            checked={state.isEnabled}
            ariaLabel={`${title} · ${switchDesc}`}
            onChange={() => state.onToggleEnabled()}
          />
        </StudioTooltip>
        {renderTrailingAction(props, card)}
      </div>
    </div>
  );
}

function SpecMicroButton({
  icon,
  label,
  mono,
  truncateText,
  title,
  onClick,
}: {
  icon?: React.ReactNode;
  label: string;
  mono?: boolean;
  truncateText?: boolean;
  title?: string;
  onClick?: (() => void) | null;
}) {
  const interactive = typeof onClick === 'function';
  return (
    <button
      type="button"
      disabled={!interactive}
      onClick={interactive ? onClick! : undefined}
      title={title ?? label}
      className={`inline-flex h-[22px] items-center gap-0.5 rounded-md px-0.5 text-[11px] font-medium transition-colors ${
        truncateText ? 'min-w-0' : 'shrink-0'
      } ${
        interactive
          ? 'cursor-pointer text-[var(--studio-text-tertiary)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)]'
          : 'cursor-default text-[var(--studio-text-muted)]'
      }`}
    >
      {icon && <span className="flex shrink-0 items-center text-[var(--studio-text-muted)]">{icon}</span>}
      <span className={`${mono ? 'font-mono tabular-nums' : ''} ${truncateText ? 'truncate' : 'whitespace-nowrap'}`}>
        {label}
      </span>
    </button>
  );
}

function renderSpecRow(props: UniversalModelCardProps, card: ReturnType<typeof useModelCardState>) {
  const { state, toolTest } = props;
  const { s, contextLabel } = card;
  const reasoningText = state.reasoningVariants.length > 0
    ? state.reasoningVariants.join(' / ')
    : state.supportsReasoning
      ? s.modelsReasoning
      : '';
  const showStaticToolSpec = !state.isOfficial && state.supportsTools && !toolTest;

  const items: React.ReactNode[] = [];
  if (contextLabel) {
    items.push(
      <SpecMicroButton
        key="spec"
        label={contextLabel}
        mono
        title={`${s.modelsSpecsShort}: ${contextLabel}`}
        onClick={state.onOpenInfoDetail}
      />,
    );
  }
  if (state.supportsVision) {
    items.push(
      <SpecMicroButton
        key="vision"
        icon={<Image size={12} />}
        label={s.modelsVision}
        onClick={state.onOpenVisionDetail}
      />,
    );
  }
  if (showStaticToolSpec) {
    items.push(
      <SpecMicroButton
        key="tools-static"
        icon={<Wrench size={12} />}
        label={s.modelsTools}
      />,
    );
  }
  if (reasoningText) {
    items.push(
      <SpecMicroButton
        key="reasoning"
        icon={<Brain size={12} />}
        label={reasoningText}
        truncateText
        title={`${s.modelsReasoning}: ${reasoningText}`}
        onClick={state.onOpenReasoningDetail}
      />,
    );
  }

  return (
    <div className="flex min-h-[22px] min-w-0 items-center gap-1 overflow-hidden">
      {items.map((node, index) => (
        <React.Fragment key={index}>
          {index > 0 && (
            <span
              aria-hidden="true"
              className="shrink-0 text-[10px] leading-none select-none"
              style={{ color: 'var(--md-sys-color-outline-variant)' }}
            >
              ·
            </span>
          )}
          {node}
        </React.Fragment>
      ))}
    </div>
  );
}

function renderContextMeter(props: UniversalModelCardProps, card: ReturnType<typeof useModelCardState>) {
  const { state } = props;
  const { s } = card;
  const ratio = computeAllocationRatio(state);
  const trackBg =
    'color-mix(in srgb, var(--md-sys-color-primary) 9%, color-mix(in srgb, var(--md-sys-color-on-surface) 9%, transparent))';

  return (
    <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
      <button
        type="button"
        onClick={state.onEditCompressionPolicy}
        aria-label={`${s.modelsCompressionPolicyLabel}: ${state.compressionLabel}`}
        className="group/ctx flex w-full cursor-pointer flex-col gap-1.5 rounded-[10px] border border-transparent px-2.5 py-2 text-left transition-colors duration-150 hover:border-[var(--studio-badge-active-border)] active:scale-[0.99]"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 44%, transparent)',
        }}
      >
        <div className="flex w-full items-center justify-between gap-2">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="shrink-0 text-[11.5px] font-medium" style={{ color: 'var(--studio-text-muted)' }}>
              {s.modelsContextLimitLabel}
            </span>
            <span
              className={`truncate text-[12.5px] font-bold ${
                /\d/.test(state.compressionLabel) ? 'font-mono tabular-nums' : ''
              }`}
              style={{ color: state.isEnabled ? 'var(--studio-text-primary)' : 'var(--studio-text-muted)' }}
            >
              {state.compressionLabel}
            </span>
            {state.isCompressionCustom && (
              <span
                className={`inline-flex h-[18px] shrink-0 items-center rounded border px-1.5 text-[11px] font-semibold leading-none ${
                  state.isEnabled ? 'studio-badge-active' : 'studio-badge-neutral'
                }`}
              >
                {s.modelsContextCustomBadge}
              </span>
            )}
          </span>
          <Pencil
            size={11}
            className="shrink-0 transition-colors group-hover/ctx:text-[var(--studio-text-accent)]"
            style={{ color: 'var(--studio-text-muted)' }}
          />
        </div>
        <div className="h-1 w-full overflow-hidden rounded-full" style={{ backgroundColor: trackBg }}>
          {ratio !== null && (
            <div
              className="h-full rounded-full transition-all duration-300 ease-out"
              style={getAllocationBarStyle(ratio, state.isCompressionCustom, state.isEnabled)}
            />
          )}
        </div>
      </button>
    </StudioTooltip>
  );
}

function renderOfficialFooter(state: UniversalModelCardUiState, s: ReturnType<typeof useTranslation>['s']) {
  const isCongested = state.isEnabled && state.availabilityState === 'CONGESTED';
  const isHighTraffic = state.isEnabled && state.availabilityState === 'HIGH_TRAFFIC';
  const hasAlert = isCongested || isHighTraffic;
  const statusText = !state.isEnabled
    ? s.modelsOfficialStatusDisabled
    : isCongested
      ? s.modelsOfficialStatusCongested
      : isHighTraffic
        ? s.modelsOfficialStatusHighTraffic
        : s.modelsOfficialStatusNormal;
  const alertTooltip = isCongested
    ? s.modelAvailabilityCongestedTooltip
    : isHighTraffic
      ? s.modelAvailabilityHighTrafficTooltip
      : null;

  const statusNode = hasAlert ? (
    <StudioTooltip text={alertTooltip!} position="above">
      <span
        className="inline-flex h-6 min-w-0 items-center gap-1 rounded-[7px] border px-1.5 text-[11px] font-semibold leading-none whitespace-nowrap select-none"
        style={{
          backgroundColor: isCongested ? 'var(--studio-badge-error-bg)' : 'var(--studio-badge-warning-bg)',
          borderColor: isCongested ? 'var(--studio-badge-error-border)' : 'var(--studio-badge-warning-border)',
          color: isCongested ? 'var(--studio-badge-error-fg)' : 'var(--studio-badge-warning-fg)',
        }}
      >
        <AlertTriangle size={11} className="shrink-0" aria-hidden="true" />
        <span className="truncate">{statusText}</span>
      </span>
    </StudioTooltip>
  ) : (
    <span
      className="inline-flex h-6 min-w-0 items-center gap-1.5 text-[11.5px] font-medium"
      style={{ color: 'var(--studio-text-muted)' }}
    >
      <span
        className="h-[7px] w-[7px] shrink-0 rounded-full"
        style={{
          backgroundColor: state.isEnabled
            ? 'var(--studio-badge-success-dot)'
            : 'var(--md-sys-color-outline)',
        }}
      />
      <span className="truncate">{statusText}</span>
    </span>
  );

  return (
    <div
      className="mt-auto flex min-h-[34px] flex-wrap items-center justify-between gap-1.5 border-t pt-2.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)' }}
    >
      {statusNode}

      {state.isEnabled && state.supportsTools && (
        <span
          className="inline-flex h-6 shrink-0 items-center gap-1 text-[11.5px] font-medium leading-none select-none whitespace-nowrap"
          style={{ color: 'var(--studio-text-muted)' }}
        >
          <Wrench size={11} className="shrink-0" aria-hidden="true" />
          <span>{s.modelsOfficialToolsReady}</span>
        </span>
      )}
    </div>
  );
}

function renderCustomFooter(props: UniversalModelCardProps, card: ReturnType<typeof useModelCardState>) {
  const { state, toolTest, fastTest } = props;
  const { s, hasConnectivitySlot } = card;
  const hasProbes = hasConnectivitySlot || Boolean(toolTest) || Boolean(fastTest);

  return (
    <div
      className="mt-auto flex min-h-[34px] flex-wrap items-center justify-between gap-1 border-t pt-2.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)' }}
    >
      {state.canToggleFast ? (
        <span className={state.isEnabled ? 'inline-flex' : 'inline-flex opacity-70 transition-opacity hover:opacity-100'}>
          <FastModeToggle
            active={Boolean(state.showFast)}
            saving={Boolean(state.isFastSaving)}
            modelName={card.title}
            onToggle={state.onToggleFast}
          />
        </span>
      ) : !state.isEnabled ? (
        <span
          className="inline-flex h-6 min-w-0 shrink-0 items-center gap-1.5 text-[11.5px] font-medium whitespace-nowrap"
          style={{ color: 'var(--studio-text-muted)' }}
        >
          <span
            className="h-[7px] w-[7px] shrink-0 rounded-full"
            style={{ backgroundColor: 'var(--md-sys-color-outline)' }}
          />
          <span>{s.modelsOfficialStatusDisabled}</span>
        </span>
      ) : (
        <span
          className="inline-flex h-6 min-w-0 shrink-0 items-center gap-1 text-[11.5px] font-medium whitespace-nowrap"
          style={{ color: 'var(--studio-text-muted)' }}
        >
          <Layers size={11.5} className="shrink-0" aria-hidden="true" />
          <span>{s.modelsStandardTierLabel}</span>
        </span>
      )}

      {hasProbes && (
        <div
          className={`inline-flex min-w-0 flex-wrap items-center gap-[3px] ${
            state.isEnabled ? '' : 'opacity-65 saturate-50 transition-all hover:opacity-100 hover:saturate-100'
          }`}
        >
          {renderConnectivityControl(props, card)}
          {toolTest && (
            <ToolCallTestControl modelName={card.title} isPrivacyMode={card.isPrivacyMode} {...toolTest} />
          )}
          {fastTest && (
            <span className="studio-card-content-fade inline-flex">
              <FastTierTestControl modelName={card.title} isPrivacyMode={card.isPrivacyMode} {...fastTest} />
            </span>
          )}
        </div>
      )}
    </div>
  );
}

const UniversalModelCardComponent: React.FC<UniversalModelCardProps> = (props) => {
  const { state } = props;
  const card = useModelCardState(props);

  return (
    <div
      className={`group/card relative flex h-full min-w-0 w-full flex-col gap-3 rounded-2xl border px-3 py-3.5 transition-[border-color,box-shadow,background-color,transform] duration-200 ease-out ${
        card.menuOpen ? 'z-30' : 'z-0 hover:z-10 focus-within:z-10'
      } ${
        state.isEnabled
          ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_78%,transparent)] hover:-translate-y-0.5 hover:border-[color-mix(in_srgb,var(--model-card-brand)_42%,transparent)] hover:shadow-[0_8px_20px_-10px_rgba(15,23,42,0.12)]'
          : 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)]'
      }`}
      style={{
        backgroundColor: state.isEnabled
          ? 'var(--md-sys-color-surface)'
          : 'var(--md-sys-color-surface-container-low)',
        color: 'var(--studio-text-primary)',
        '--model-card-brand': card.brandColorVar,
      } as React.CSSProperties}
    >
      {renderCardHeader(props, card)}
      <div className="flex flex-col gap-2.5">
        {renderSpecRow(props, card)}
        {renderContextMeter(props, card)}
      </div>
      {state.isOfficial ? renderOfficialFooter(state, card.s) : renderCustomFooter(props, card)}
    </div>
  );
};

export const UniversalModelCard = React.memo(UniversalModelCardComponent);

/** 统一模型卡片流式网格：小窗 2 列，标窗 3 列，大窗 4 列自适应。 */
export function ModelCardGrid({ children }: { children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,286px),1fr))] gap-3">
      {children}
    </div>
  );
}
