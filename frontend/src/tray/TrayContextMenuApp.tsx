import React, { useCallback, useMemo, useRef } from 'react';
import {
  Check,
  ChevronRight,
  ExternalLink,
  EyeOff,
  Layers,
  LayoutGrid,
} from 'lucide-react';
import { StudioBrandMark } from '../components/StudioBrandMark';
import { StudioSwitch } from '../components/StudioSwitch';
import { StudioTooltip } from '../components/StudioTooltip';
import { StudioApi } from '../ipc/bindings';
import {
  accountPoolStrategyLabel,
  type AccountPoolRelayStrategy,
} from '../utils/accountPoolStrategy';
import {
  getTrayBentoCardStyle,
  getTrayCopy,
  getTrayLedgerContainerStyle,
} from './trayTokens';
import {
  TrayAmbientGlow,
  TrayFooterBar,
  TrayGatewayStatusPill,
} from './TrayShellChrome';
import { useTrayFlyoutAutoSize } from './useTrayFlyoutAutoSize';
import { useTrayMenuRuntime } from './useTrayMenuRuntime';

const TRAY_CONTEXT_MENU_BASE_WIDTH = 264;

const MENU_STRATEGIES: AccountPoolRelayStrategy[] = [
  'RESET_FIRST',
  'FAILOVER_RELAY',
  'STICKY_SESSION',
  'ROUND_ROBIN',
];

type MenuModel = ReturnType<typeof useTrayMenuRuntime> & { copy: ReturnType<typeof getTrayCopy> };

function StrategyGrid({ effectiveRelayEnabled, activeStrategy, language, relaySaving, handleSelectStrategy, isDark }: MenuModel) {
  return (
    <div className="grid grid-cols-2 gap-1.5">
      {MENU_STRATEGIES.map((strategy) => {
        const isSelected = effectiveRelayEnabled && activeStrategy === strategy;
        const label = accountPoolStrategyLabel(strategy, undefined, language);
        return (
          <button
            key={strategy}
            type="button"
            disabled={relaySaving}
            onClick={() => handleSelectStrategy(strategy)}
            className="px-2 py-1.5 rounded-[8px] text-[11px] flex items-center justify-between gap-1 transition-all cursor-pointer active:scale-[0.98] disabled:cursor-not-allowed"
            style={
              isSelected
                ? {
                    background:
                      'color-mix(in srgb, var(--md-sys-color-primary) 15%, var(--md-sys-color-surface))',
                    border:
                      '1px solid color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent)',
                    color: 'var(--studio-text-accent)',
                    fontWeight: 600,
                  }
                : {
                    background: isDark
                      ? 'color-mix(in srgb, var(--md-sys-color-surface) 45%, transparent)'
                      : 'color-mix(in srgb, var(--md-sys-color-surface) 82%, transparent)',
                    border:
                      '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 45%, transparent)',
                    color: effectiveRelayEnabled
                      ? 'var(--studio-text-primary)'
                      : 'var(--studio-text-secondary)',
                    fontWeight: 500,
                  }
            }
          >
            <span className="truncate">{label}</span>
            {isSelected && <Check size={11} strokeWidth={2.5} className="shrink-0" />}
          </button>
        );
      })}
    </div>
  );
}

function RelayCard(props: MenuModel) {
  const { copy, isDark, effectiveRelayEnabled, accountCount, effectiveDisableReason, insufficientAccounts,
    relaySaving, handleToggleRelay } = props;
  const bentoCardStyle = useMemo(() => getTrayBentoCardStyle(isDark), [isDark]);
  return (
    <section className="rounded-[12px] p-2.5 space-y-2" style={bentoCardStyle}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0">
          <Layers
            size={13}
            strokeWidth={2}
            className="shrink-0 transition-colors"
            style={{
              color: effectiveRelayEnabled
                ? 'var(--studio-text-accent)'
                : 'var(--studio-text-secondary)',
            }}
          />
          <span className="text-[12px] font-semibold text-[var(--studio-text-primary)] whitespace-nowrap">
            {copy.contextMenu.schedulingTitle}
          </span>
          {!effectiveRelayEnabled && (
            <span
              className="px-1.5 py-[1px] rounded-full text-[11px] font-medium whitespace-nowrap"
              style={{
                background:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
                color: 'var(--studio-text-secondary)',
              }}
            >
              {copy.contextMenu.primaryOnly}
            </span>
          )}
        </div>

        <StudioTooltip
          text={copy.contextMenu.needMoreAccountsTooltip(
            accountCount ?? 0,
            effectiveDisableReason
          )}
          enabled={insufficientAccounts}
          position="below"
          maxWidth={220}
        >
          <StudioSwitch
            checked={effectiveRelayEnabled}
            disabled={relaySaving || insufficientAccounts}
            onChange={handleToggleRelay}
            size="sm"
          />
        </StudioTooltip>
      </div>

      <StrategyGrid {...props} />
    </section>
  );
}

function WindowActions({ ledgerCardStyle, copy, handleOpenTrayPanel, handleShowMainWindow, handleHideMainWindow, windowVisible }: {
  ledgerCardStyle: React.CSSProperties; copy: MenuModel['copy']; windowVisible: boolean;
  handleOpenTrayPanel: () => void; handleShowMainWindow: () => void; handleHideMainWindow: () => void;
}) {
  return (
    <section
      className="rounded-[12px] overflow-hidden divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]"
      style={ledgerCardStyle}
    >
      <button
        type="button"
        onClick={handleOpenTrayPanel}
        className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
      >
        <span className="inline-flex items-center gap-2 min-w-0">
          <LayoutGrid
            size={13}
            strokeWidth={2}
            className="shrink-0"
            style={{ color: 'var(--studio-text-accent)' }}
          />
          <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
            {copy.contextMenu.openTrayPanel}
          </span>
        </span>
        <ChevronRight
          size={13}
          strokeWidth={1.9}
          className="shrink-0 text-[var(--studio-text-secondary)]"
        />
      </button>

      <button
        type="button"
        onClick={handleShowMainWindow}
        className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
      >
        <span className="inline-flex items-center gap-2 min-w-0">
          <ExternalLink
            size={13}
            strokeWidth={1.9}
            className="shrink-0 text-[var(--studio-text-secondary)]"
          />
          <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
            {copy.contextMenu.openMainWindow}
          </span>
        </span>
      </button>

      {windowVisible && (
        <button
          type="button"
          onClick={handleHideMainWindow}
          className="w-full px-3 min-h-[36px] py-1.5 flex items-center justify-between gap-2 text-left transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_7%,transparent)]"
        >
          <span className="inline-flex items-center gap-2 min-w-0">
            <EyeOff
              size={13}
              strokeWidth={1.9}
              className="shrink-0 text-[var(--studio-text-secondary)]"
            />
            <span className="text-[12px] font-medium text-[var(--studio-text-primary)] truncate">
              {copy.contextMenu.hideMainWindow}
            </span>
          </span>
        </button>
      )}
    </section>
  );
}

export const TrayContextMenuApp: React.FC = () => {
  const menu = useTrayMenuRuntime();
  const { isDark, language, core } = menu;
  const { isOnline, proxyPort, inFlightCount, windowVisible, lightweightMode, lightweightSaving, handleToggleLightweight, handleQuitApp } = core;
  const copy = useMemo(() => getTrayCopy(language), [language]);
  const handleOpenTrayPanel = useCallback(() => {
    void StudioApi.openTrayPanel();
  }, []);

  const handleShowMainWindow = useCallback(() => {
    void StudioApi.closeTrayPopup();
    void StudioApi.showWindow();
  }, []);

  const handleHideMainWindow = useCallback(() => {
    void StudioApi.closeTrayPopup();
    void StudioApi.hideWindow();
  }, []);

  const ledgerCardStyle = useMemo(() => getTrayLedgerContainerStyle(isDark), [isDark]);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const headerRef = useRef<HTMLDivElement | null>(null);
  const middleRef = useRef<HTMLDivElement | null>(null);
  const middleContentRef = useRef<HTMLDivElement | null>(null);
  const observeRefs = useMemo(() => [rootRef, middleContentRef], []);

  const measureMenuSize = useCallback(() => {
    const rootEl = rootRef.current;
    const headerEl = headerRef.current;
    const middleEl = middleRef.current;
    if (!rootEl || !headerEl || !middleEl) return null;
    const footerEl = rootEl.querySelector('footer');
    const borderX = Math.max(0, rootEl.offsetWidth - rootEl.clientWidth);
    const borderY = Math.max(0, rootEl.offsetHeight - rootEl.clientHeight);
    const rootOverflowWidth =
      rootEl.scrollWidth > rootEl.clientWidth ? rootEl.scrollWidth + borderX : 0;
    const middleOverflowWidth =
      middleEl.scrollWidth > middleEl.clientWidth ? middleEl.scrollWidth + borderX : 0;
    const width = Math.max(TRAY_CONTEXT_MENU_BASE_WIDTH, rootOverflowWidth, middleOverflowWidth);
    const height = Math.ceil(
      headerEl.getBoundingClientRect().height +
        middleEl.scrollHeight +
        (footerEl ? footerEl.getBoundingClientRect().height : 0) +
        borderY
    );
    return { width, height };
  }, []);

  useTrayFlyoutAutoSize({
    kind: 'menu',
    measure: measureMenuSize,
    observeRefs,
    layoutKey: `${language}:${windowVisible ? 1 : 0}:${menu.effectiveRelayEnabled ? 1 : 0}`,
  });

  return (
    <div
      ref={rootRef}
      className="tray-popover-root w-full min-w-0 max-h-screen overflow-hidden flex flex-col select-none rounded-[16px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]"
    >
      <TrayAmbientGlow roundedClass="rounded-[16px]" />

      {/* 1. 顶栏状态头：品牌标识 + 网关状态微章 */}
      <div ref={headerRef} className="relative z-10 px-2.5 pt-2 pb-1.5 shrink-0">
        <button
          type="button"
          onClick={handleOpenTrayPanel}
          title={copy.contextMenu.openTrayPanel}
          className="w-full px-1.5 py-1 rounded-[10px] flex items-center justify-between gap-2 transition-colors cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)]"
        >
          <div className="flex items-center gap-1.5 min-w-0">
            <StudioBrandMark className="w-[17px] h-[17px] shrink-0" />
            <span className="text-[13px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
              Antigravity
            </span>
          </div>

          <TrayGatewayStatusPill
            isOnline={isOnline}
            proxyPort={proxyPort}
            inFlightCount={inFlightCount}
            offlineLabel={copy.header.offline}
          />
        </button>
      </div>

      {/* 2. 中部规整双模块区（账号调度态势卡 + 快捷操作账本） */}
      <div ref={middleRef} className="relative z-10 flex-1 min-h-0 overflow-y-auto px-2.5 pb-2.5">
        <div ref={middleContentRef} className="flex flex-col gap-2">
          <RelayCard {...menu} copy={copy} />
          <WindowActions {...{ ledgerCardStyle, copy, handleOpenTrayPanel, handleShowMainWindow, handleHideMainWindow, windowVisible }} />
        </div>
      </div>

      {/* 3. 单行合并紧凑操作底栏 Footer */}
      <TrayFooterBar
        isDark={isDark}
        paddingClass="px-3"
        lightweightMode={lightweightMode}
        lightweightSaving={lightweightSaving}
        lightweightLabel={copy.footer.lightweightMode}
        lightweightHint={copy.footer.lightweightHint}
        onToggleLightweight={handleToggleLightweight}
        quitLabel={copy.footer.quit}
        quitTitle={copy.contextMenu.quitApp}
        onQuit={handleQuitApp}
      />
    </div>
  );
};

export default TrayContextMenuApp;
