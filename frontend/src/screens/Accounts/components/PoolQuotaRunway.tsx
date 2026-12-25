import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { dialogRoot } from '../../../components/lib/dialogRoot';
import { ChevronDownIcon } from '../../../components/icons/StudioIcons';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import {
  formatPoolCapacityPercent,
  modelTabFamilyKey,
  resolvePrimaryFiveHourQuota,
  quotaColorVar,
  type AccountModelTab,
  type PoolFamilyQuotaSummary,
  type PoolWindowQuota,
  type UltraTierPreference,
} from '../../../domain/quota/types';
import { PoolQuotaPanelContent } from './PoolQuotaPanel';

const PoolWindowCompactIndicator: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const ratioPercent = quota?.overallPercentage ?? 0;
  const color = quota != null ? quotaColorVar(ratioPercent) : 'transparent';
  return (
    <div className="flex items-center gap-1 whitespace-nowrap">
      <span
        className="text-[12px] font-medium"
        style={{ color: 'var(--md-sys-color-on-surface-variant)' }}
      >
        {label}
      </span>
      <span
        className="font-mono text-[13px] font-bold tabular-nums"
        style={{ color: quota != null ? color : 'var(--studio-text-muted)' }}
      >
        {quota != null ? `${formatPoolCapacityPercent(quota)}%` : '--'}
      </span>
    </div>
  );
};

function useAnchoredPopover(open: boolean, onClose: () => void, panelWidth: number) {
  const triggerRef = useRef<HTMLDivElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const [pos, setPos] = useState<{ top: number; left: number; maxHeight: number } | null>(null);
  const [visible, setVisible] = useState(false);

  const updatePos = useCallback(() => {
    const host = triggerRef.current;
    if (!host) return;
    const rect = host.getBoundingClientRect();
    const edge = PANEL_MARGIN;
    const gap = 6;
    const width = Math.min(panelWidth, window.innerWidth - edge * 2);
    const left = Math.max(edge, Math.min(rect.right - width, window.innerWidth - width - edge));
    const maxHeight = Math.max(240, window.innerHeight - rect.bottom - gap - edge);
    setPos({ top: rect.bottom + gap, left, maxHeight });
  }, [panelWidth]);

  useLayoutEffect(() => {
    if (!open) {
      setPos(null);
      setVisible(false);
      return;
    }
    updatePos();
    const raf = requestAnimationFrame(() => {
      updatePos();
      setVisible(true);
    });
    return () => {
      cancelAnimationFrame(raf);
      setVisible(false);
    };
  }, [open, updatePos]);

  useEffect(() => {
    if (!open) return;
    const onMouseDown = (e: MouseEvent) => {
      const target = e.target as Node | null;
      if (!target) return;
      const el = target instanceof Element ? target : target.parentElement;
      // 放行面板内嵌的 Ultra 档位下拉菜单（StudioDropdownMenu 渲染为 role="menu"）
      if (panelRef.current?.contains(target) || triggerRef.current?.contains(target) || el?.closest('[role="menu"]')) {
        return;
      }
      onClose();
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (document.querySelector('[role="menu"]')) return;
      e.stopPropagation();
      onClose();
    };
    const onScroll = (e: Event) => {
      const target = e.target as Node | null;
      if (target && panelRef.current?.contains(target)) return;
      updatePos();
    };
    document.addEventListener('mousedown', onMouseDown);
    document.addEventListener('keydown', onKeyDown, true);
    window.addEventListener('resize', updatePos);
    window.addEventListener('scroll', onScroll, true);
    return () => {
      document.removeEventListener('mousedown', onMouseDown);
      document.removeEventListener('keydown', onKeyDown, true);
      window.removeEventListener('resize', updatePos);
      window.removeEventListener('scroll', onScroll, true);
    };
  }, [open, onClose, updatePos]);

  return { triggerRef, panelRef, pos, visible };
}

interface PoolQuotaActionProps {
  summaries: PoolFamilyQuotaSummary[];
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  modelTab: AccountModelTab;
  relayEnabled: boolean;
  candidateMinPercent: number;
  isPrivacyMode?: boolean;
  isDark: boolean;
  canFilterPool?: boolean;
  isPoolFilterActive?: boolean;
  servingAccountIdsByFamily?: Partial<Record<'gemini' | 'claude', ReadonlySet<string>>>;
  onFilterPool?: (() => void) | null;
  onOpenSettings?: (() => void) | null;
  onSelectUltraTier?: ((acc: AccountInfo, ultraTier: UltraTierPreference) => void) | null;
  onOpenQuotaValue?: ((opts?: { family?: 'claude' | 'gemini' }) => void) | null;
}

const PANEL_WIDTH = 384;
const PANEL_MARGIN = 12;

function PoolQuotaTrigger({ summary, family, relayEnabled, isDark, open, onToggle }: {
  summary?: PoolFamilyQuotaSummary;
  family: 'gemini' | 'claude';
  relayEnabled: boolean;
  isDark: boolean;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const activeAccent = family === 'claude'
    ? 'var(--studio-brand-claude)'
    : 'var(--studio-brand-gemini)';

  const fiveHour = resolvePrimaryFiveHourQuota(summary);
  const weekly = summary?.weekly ?? null;
  const zeroSchedulable = Boolean(summary && summary.totalPoolMembers > 0 && summary.schedulableMembers === 0);
  const hasConstrained = Boolean(
    summary && summary.schedulableMembers < summary.totalPoolMembers,
  );

  return (
    <StudioTooltip
      text={t(relayEnabled ? 'accountsPoolQuotaTooltip' : 'accountsPoolQuotaTooltipDisabled')}
      enabled={!open}
    >
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-haspopup="dialog"
        className={`flex h-7 max-w-full cursor-pointer items-center gap-x-2 rounded-md border px-2 transition-all hover:brightness-[0.98] ${
          relayEnabled ? '' : 'opacity-75'
        }`}
        style={{
          backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant) ${isDark ? 35 : 50}%, transparent)`,
          borderColor: open
            ? 'color-mix(in srgb, var(--md-sys-color-primary) 55%, transparent)'
            : `color-mix(in srgb, var(--md-sys-color-outline-variant) ${isDark ? 35 : 45}%, transparent)`,
        }}
      >
        <span
          className="h-2 w-2 shrink-0 rounded-full transition-colors duration-200"
          style={{ backgroundColor: relayEnabled ? activeAccent : 'var(--studio-text-muted)' }}
        />
        <PoolWindowCompactIndicator label={t('accountsPoolQuotaFiveHourLabel')} quota={fiveHour} />
        <PoolWindowCompactIndicator label={t('accountsPoolQuotaWeeklyLabel')} quota={weekly} />
        {relayEnabled && hasConstrained && (
          <span
            aria-hidden="true"
            className="h-1.5 w-1.5 shrink-0 rounded-full"
            style={{
              backgroundColor: zeroSchedulable
                ? 'var(--studio-status-error)'
                : 'var(--studio-status-warning)',
            }}
          />
        )}
        <ChevronDownIcon
          size={14}
          className={`transition-transform duration-200 motion-reduce:transition-none ${open ? 'rotate-180' : ''}`}
          style={{ color: 'var(--studio-icon-base)' }}
        />
      </button>
    </StudioTooltip>
  );
}

/** 号池配额触发胶囊与态势面板（Portal 定位，支持外部点击/Esc 关闭与双族对比） */
export const PoolQuotaAction: React.FC<PoolQuotaActionProps> = (props) => {
  const { summaries, modelTab, relayEnabled, isDark } = props;
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const activeFamily = modelTabFamilyKey(modelTab);
  const [panelFamily, setPanelFamily] = useState(activeFamily);

  const handleClose = useCallback(() => setOpen(false), []);
  const { triggerRef, panelRef, pos, visible } = useAnchoredPopover(open, handleClose, PANEL_WIDTH);

  const handleToggle = () => {
    setOpen((prev) => {
      if (!prev) setPanelFamily(activeFamily);
      return !prev;
    });
  };

  const portalTarget = dialogRoot();

  return (
    <div ref={triggerRef} className="relative max-w-full">
      <PoolQuotaTrigger
        summary={summaries.find((s) => s.family === activeFamily)}
        family={activeFamily}
        relayEnabled={relayEnabled}
        isDark={isDark}
        open={open}
        onToggle={handleToggle}
      />

      {open && portalTarget && pos && createPortal(
        <div
          ref={panelRef}
          role="dialog"
          aria-label={t('accountsPoolQuotaOverview')}
          data-app-region="no-drag"
          className="fixed z-[9990] flex flex-col overflow-y-auto rounded-xl border p-3.5 shadow-2xl backdrop-blur-md select-none"
          style={{
            top: pos.top,
            left: pos.left,
            width: `min(${PANEL_WIDTH}px, calc(100vw - ${PANEL_MARGIN * 2}px))`,
            maxHeight: pos.maxHeight,
            backgroundColor: 'var(--md-sys-color-surface-container-high)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            boxShadow: '0 18px 40px -10px rgba(15, 23, 42, 0.28), 0 0 0 1px rgba(15, 23, 42, 0.06)',
            opacity: visible ? 1 : 0,
            transform: visible ? 'scale(1)' : 'scale(0.97)',
            transformOrigin: 'top right',
            transition: 'opacity 150ms ease-out, transform 150ms ease-out',
          }}
          onMouseDown={(e) => e.stopPropagation()}
        >
          <PoolQuotaPanelContent
            {...props}
            panelFamily={panelFamily}
            onSelectPanelFamily={setPanelFamily}
            onClose={handleClose}
          />
        </div>,
        portalTarget,
      )}
    </div>
  );
};
