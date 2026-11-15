(function () {
  "use strict";

  var HUD_ATTR = "data-studio-hud";
  var HUD_TOP_ATTR = "data-studio-hud-top";
  var STYLE_ID = "agy-studio-hud-style";
  var COLLAPSE_STORAGE_KEY = "agy_studio_hud_top_collapsed";
  var COMPACT_BREAKPOINT = 380;
  var NARROW_BREAKPOINT = 520;
  var BREAKPOINT_HYSTERESIS = 16;
  var REMOUNT_DEBOUNCE_MS = 24;

  function readCollapsedPref() {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        var raw = window.localStorage.getItem(COLLAPSE_STORAGE_KEY);
        return raw === "1" || raw === "true";
      }
    } catch (_) {
      // 忽略受限环境 localStorage 读取异常，默认展开
    }
    return false;
  }

  function writeCollapsedPref(collapsed) {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        window.localStorage.setItem(COLLAPSE_STORAGE_KEY, collapsed ? "1" : "0");
      }
    } catch (_) {
      // 忽略写入异常
    }
  }

  // 若存在旧版实例，先执行幂等卸载清理，保证热重载无残留监听与 DOM
  if (typeof window.__studioHudUnmount === "function") {
    try {
      window.__studioHudUnmount();
    } catch (_) {
      // 忽略旧实例卸载异常
    }
  }

  var state = {
    unmounted: false,
    reqSeq: 0,
    metricsGen: 0,
    lastAppliedAt: 0,
    lastUserActiveAt: Date.now(),
    pollTickCount: 0,
    pending: new Map(),
    metrics: null,
    lastSubagentRenderKey: "",
    lastHostRunning: false,
    lastConversationId: "",
    lastHref: window.location.href,
    lastDomCtxWin: "",
    lastModelText: "",
    topCollapsed: readCollapsedPref(),
    optimizing: false,
    optResetTimer: null,
    remountTimer: null,
    switchTimer: null,
    livePulseTimer: null,
    sendTimer: null,
    pollTimer: null,
    statusTimer: null,
    retryBridgeTimer: null,
    perfPopTimer: null,
    liveDurationTimer: null,
    liveTimerAnchor: null,
    liveLatencyBase: null,
    rafId: 0,
    rafFallback: false,
    pendingRenderData: null,
    observer: null,
    themeObserver: null,
    resizeObserver: null,
    observedFooter: null,
    hudEl: null,
    topEl: null,
    styleSheet: null,
    els: null,
    eventsBound: false,
    historyPatched: false,
    origPushState: null,
    origReplaceState: null
  };

  var CSS_TEXT = [
    ".agy-studio-hud, .agy-studio-hud-top{",
    "  --hud-fg: var(--vscode-foreground, #f1f5f9);",
    "  --hud-muted: var(--vscode-descriptionForeground, #a3b1c6);",
    "  --hud-bg: rgba(17,24,39,0.78);",
    "  --hud-bg-hover: rgba(255,255,255,0.065);",
    "  --hud-border: rgba(148,163,184,0.16);",
    "  --hud-hair: rgba(148,163,184,0.13);",
    "  --hud-pop-bg: rgba(18,23,35,0.985);",
    "  --hud-pop-border: rgba(148,163,184,0.22);",
    "  --hud-pop-shadow: 0 16px 40px -6px rgba(0,0,0,0.58), 0 4px 14px rgba(0,0,0,0.32), inset 0 1px 0 rgba(255,255,255,0.07);",
    "  --hud-grid-bg: rgba(255,255,255,0.042);",
    "  --hud-grid-border: rgba(148,163,184,0.12);",
    "  --hud-chip-bg: rgba(255,255,255,0.055);",
    "  --hud-accent: #818cf8;",
    "  --hud-accent-soft: rgba(129,140,248,0.13);",
    "  --hud-accent-border: rgba(129,140,248,0.24);",
    "  --hud-accent-2: #38bdf8;",
    "  --hud-trace-accent: #60a5fa;",
    "  --hud-trace-accent-soft: rgba(96,165,250,0.12);",
    "  --hud-ok: #5ec4a4;",
    "  --hud-ok-soft: rgba(94,196,164,0.12);",
    "  --hud-warn: #f59e0b;",
    "  --hud-warn-soft: rgba(245,158,11,0.11);",
    "  --hud-warn-border: rgba(245,158,11,0.22);",
    "  --hud-danger: #ef4444;",
    "  --hud-mono: ui-monospace, 'SF Mono', Menlo, Monaco, Consolas, monospace;",
    "  position: relative;",
    "  background: transparent;",
    "  border: none;",
    "  box-shadow: none;",
    "  color: var(--hud-fg);",
    "  font-family: var(--vscode-font-family, 'Inter', 'PingFang SC', system-ui, -apple-system, BlinkMacSystemFont, sans-serif);",
    "  font-size: 11px;",
    "  line-height: 1.25;",
    "  font-variant-numeric: tabular-nums;",
    "  font-feature-settings: 'tnum' 1;",
    "  user-select: none;",
    "  contain: style;",
    "  box-sizing: border-box;",
    "}",
    ".agy-studio-hud[data-theme='light'], .agy-studio-hud-top[data-theme='light']{",
    "  --hud-fg: var(--vscode-foreground, #0f172a);",
    "  --hud-muted: var(--vscode-descriptionForeground, #526074);",
    "  --hud-bg: rgba(255,255,255,0.92);",
    "  --hud-bg-hover: rgba(15,23,42,0.048);",
    "  --hud-border: rgba(15,23,42,0.09);",
    "  --hud-hair: rgba(15,23,42,0.075);",
    "  --hud-pop-bg: rgba(255,255,255,0.99);",
    "  --hud-pop-border: rgba(15,23,42,0.095);",
    "  --hud-pop-shadow: 0 14px 36px -6px rgba(15,23,42,0.14), 0 4px 12px -2px rgba(15,23,42,0.06), inset 0 1px 0 rgba(255,255,255,0.95);",
    "  --hud-grid-bg: rgba(15,23,42,0.032);",
    "  --hud-grid-border: rgba(15,23,42,0.065);",
    "  --hud-chip-bg: rgba(15,23,42,0.045);",
    "  --hud-accent: #4f46e5;",
    "  --hud-accent-soft: rgba(79,70,229,0.08);",
    "  --hud-accent-border: rgba(79,70,229,0.2);",
    "  --hud-accent-2: #0284c7;",
    "  --hud-trace-accent: #2563eb;",
    "  --hud-trace-accent-soft: rgba(37,99,235,0.08);",
    "  --hud-ok: #1b7a5e;",
    "  --hud-ok-soft: rgba(27,122,94,0.075);",
    "  --hud-warn: #9a5b13;",
    "  --hud-warn-soft: rgba(180,83,9,0.07);",
    "  --hud-warn-border: rgba(180,83,9,0.18);",
    "}",
    ".agy-studio-hud *, .agy-studio-hud-top *{ box-sizing: border-box; }",
    "/* 底部交互控件区：全面去框化，对齐宿主原生底栏按钮视觉语法 */",
    ".agy-studio-hud{",
    "  display: inline-flex;",
    "  align-items: center;",
    "  gap: 2px;",
    "  margin-left: 6px;",
    "  margin-right: auto;",
    "  padding: 1px 2px;",
    "  min-height: 24px;",
    "  max-width: 100%;",
    "  border-radius: 8px;",
    "  flex-shrink: 0;",
    "  min-width: 0;",
    "  font-size: 11.5px;",
    "  z-index: 30;",
    "}",
    ".agy-studio-hud-seg{",
    "  position: relative;",
    "  display: inline-flex;",
    "  align-items: center;",
    "  gap: 3.5px;",
    "  height: 24px;",
    "  padding: 0 6px;",
    "  min-width: 0;",
    "  border-radius: 7px;",
    "  cursor: pointer;",
    "  outline: none;",
    "  white-space: nowrap;",
    "  transition: background-color 0.14s ease, color 0.14s ease;",
    "}",
    ".agy-studio-hud-seg:hover, .agy-studio-hud-seg:focus-visible{ background: var(--hud-bg-hover); }",
    ".agy-studio-hud-ring-svg{ display: block; width: 13px; height: 13px; transform: rotate(-90deg); flex-shrink: 0; }",
    ".agy-studio-hud-ring-track{ fill: none; stroke: rgba(148,163,184,0.28); stroke-width: 2.1; }",
    ".agy-studio-hud-ring-fill{ fill: none; stroke: var(--hud-ok); stroke-width: 2.1; stroke-linecap: round; transition: stroke-dashoffset 0.25s cubic-bezier(0.16, 1, 0.3, 1), stroke 0.2s ease; }",
    ".agy-studio-hud-pct{ font-weight: 600; color: var(--hud-fg); }",
    ".agy-studio-hud-cap-sep{ margin: 0 -1.5px; font-size: 10.5px; color: var(--hud-muted); opacity: 0.48; }",
    ".agy-studio-hud-cap{ font-size: 10.5px; font-weight: 500; color: var(--hud-muted); }",
    ".agy-studio-hud-cap-sep.is-hidden, .agy-studio-hud-cap.is-hidden{ display: none; }",
    ".agy-studio-hud-sep{ width: 1px; height: 11px; margin: 0 4px; background: var(--hud-border); flex-shrink: 0; }",
    ".agy-studio-hud-btn{",
    "  position: relative;",
    "  display: inline-flex;",
    "  align-items: center;",
    "  justify-content: center;",
    "  width: 24px;",
    "  height: 24px;",
    "  padding: 0;",
    "  margin: 0;",
    "  border: none;",
    "  border-radius: 7px;",
    "  background: transparent;",
    "  color: var(--hud-fg);",
    "  font: inherit;",
    "  font-weight: 500;",
    "  cursor: pointer;",
    "  flex-shrink: 0;",
    "  white-space: nowrap;",
    "  outline: none;",
    "  transition: background-color 0.14s ease, color 0.14s ease, transform 0.12s cubic-bezier(0.2, 0.8, 0.2, 1), opacity 0.15s ease;",
    "}",
    ".agy-studio-hud-btn.is-hidden{ display: none; }",
    ".agy-studio-hud-btn:hover:not(:disabled):not(.is-loading), .agy-studio-hud-btn:focus-visible:not(:disabled):not(.is-loading){ background: var(--hud-bg-hover); }",
    ".agy-studio-hud-btn:hover:not(:disabled):not(.is-loading) .agy-studio-hud-spark, .agy-studio-hud-btn:focus-visible:not(:disabled):not(.is-loading) .agy-studio-hud-spark{ opacity: 0.96; }",
    ".agy-studio-hud-btn:active:not(:disabled):not(.is-loading){ transform: scale(0.95); }",
    ".agy-studio-hud-btn:disabled, .agy-studio-hud-btn.is-loading{ opacity: 0.72; cursor: wait; }",
    ".agy-studio-hud-btn.is-loading .agy-studio-hud-spark{ animation: agyStudioSpin 0.9s linear infinite; }",
    ".agy-studio-hud-btn.is-success{ color: var(--hud-ok); }",
    ".agy-studio-hud-btn.is-success .agy-studio-hud-spark{ color: var(--hud-ok); opacity: 1; }",
    ".agy-studio-hud-btn.is-error{ color: var(--hud-danger); }",
    ".agy-studio-hud-btn.is-error .agy-studio-hud-spark{ color: var(--hud-danger); opacity: 1; }",
    ".agy-studio-hud-spark{ display: inline-flex; align-items: center; justify-content: center; width: 13px; height: 13px; line-height: 1; color: var(--hud-fg); opacity: 0.72; transition: transform 0.14s ease, opacity 0.14s ease, color 0.14s ease; }",
    ".agy-studio-hud-spark-svg{ display: block; width: 13px; height: 13px; }",
    ".agy-studio-hud-opt-tip{",
    "  position: absolute;",
    "  bottom: calc(100% + 8px);",
    "  left: 0;",
    "  display: inline-flex;",
    "  align-items: center;",
    "  gap: 5px;",
    "  max-width: min(280px, calc(100vw - 24px));",
    "  padding: 5px 9px;",
    "  border-radius: 8px;",
    "  background: var(--hud-pop-bg);",
    "  border: 1px solid var(--hud-pop-border);",
    "  box-shadow: var(--hud-pop-shadow);",
    "  backdrop-filter: blur(14px) saturate(150%);",
    "  -webkit-backdrop-filter: blur(14px) saturate(150%);",
    "  font-size: 11px;",
    "  line-height: 1.3;",
    "  white-space: nowrap;",
    "  pointer-events: none;",
    "  opacity: 0;",
    "  visibility: hidden;",
    "  transform: translateY(4px) scale(0.97);",
    "  transform-origin: bottom left;",
    "  transition: opacity 0.14s cubic-bezier(0.16, 1, 0.3, 1), transform 0.14s cubic-bezier(0.16, 1, 0.3, 1), visibility 0.14s ease;",
    "  z-index: 99999;",
    "}",
    ".agy-studio-hud-opt-tip.align-right{ left: auto; right: 0; transform-origin: bottom right; }",
    ".agy-studio-hud-btn:hover .agy-studio-hud-opt-tip, .agy-studio-hud-btn:focus-visible .agy-studio-hud-opt-tip{ opacity: 1; visibility: visible; transform: translateY(0) scale(1); }",
    ".agy-studio-hud-opt-tip-title{ font-weight: 600; color: var(--hud-fg); flex-shrink: 0; }",
    ".agy-studio-hud-opt-tip-sep{ color: var(--hud-muted); opacity: 0.65; flex-shrink: 0; }",
    ".agy-studio-hud-opt-tip-model{ font-family: var(--hud-mono); font-size: 10px; font-weight: 500; color: var(--hud-accent); overflow: hidden; text-overflow: ellipsis; max-width: 156px; }",
    ".agy-studio-hud-opt-tip-sep.is-hidden, .agy-studio-hud-opt-tip-model.is-hidden{ display: none; }",
    ".agy-studio-hud-fold-btn{",
    "  position: relative;",
    "  display: inline-flex;",
    "  align-items: center;",
    "  justify-content: center;",
    "  gap: 4px;",
    "  height: 24px;",
    "  min-width: 24px;",
    "  padding: 0 6px;",
    "  margin: 0;",
    "  border: none;",
    "  border-radius: 7px;",
    "  background: transparent;",
    "  color: var(--hud-muted);",
    "  font: inherit;",
    "  cursor: pointer;",
    "  flex-shrink: 0;",
    "  outline: none;",
    "  transition: background-color 0.14s ease, color 0.14s ease, transform 0.12s ease;",
    "}",
    ".agy-studio-hud-fold-btn:hover, .agy-studio-hud-fold-btn:focus-visible{ background: var(--hud-bg-hover); color: var(--hud-fg); }",
    ".agy-studio-hud-fold-btn:active{ transform: scale(0.95); }",
    ".agy-studio-hud-fold-chevron{ display: block; transition: transform 0.2s cubic-bezier(0.34, 1.38, 0.64, 1); }",
    ".agy-studio-hud-fold-btn.is-expanded .agy-studio-hud-fold-chevron{ transform: rotate(180deg); color: var(--hud-fg); }",
    ".agy-studio-hud-fold-dot{ display: none; width: 6px; height: 6px; border-radius: 9999px; background: var(--hud-ok); flex-shrink: 0; }",
    ".agy-studio-hud.is-collapsed .agy-studio-hud-fold-dot, .agy-studio-hud.is-streaming .agy-studio-hud-fold-dot{ display: inline-block; }",
    ".agy-studio-hud.is-empty .agy-studio-hud-fold-dot{ background: var(--hud-muted); opacity: 0.7; }",
    ".agy-studio-hud-fold-btn.is-live .agy-studio-hud-fold-dot{ background: var(--hud-accent); box-shadow: 0 0 0 3px rgba(99,102,241,0.2); animation: agyStudioPulse 1.4s ease-in-out infinite; }",
    ".agy-studio-hud-fold-btn.is-warn .agy-studio-hud-fold-dot{ background: var(--hud-warn); }",
    ".agy-studio-hud-fold-btn.is-danger .agy-studio-hud-fold-dot{ background: var(--hud-danger); }",
    "/* 顶部外槽原生顶眉：借用宿主外框底槽作为唯一容器，静默态不抢占底栏浮层层级，支持 grid 轨道平滑折叠 */",
    ".agy-studio-hud-top{",
    "  display: grid;",
    "  grid-template-columns: minmax(0, 1fr);",
    "  grid-template-rows: 1fr;",
    "  width: 100%;",
    "  max-width: 100%;",
    "  margin: 0;",
    "  padding: 2px 14px 4px;",
    "  opacity: 1;",
    "  animation: agyStudioEnter 0.22s cubic-bezier(0.16, 1, 0.3, 1);",
    "  transition: grid-template-rows 0.22s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.16s ease, padding 0.22s cubic-bezier(0.22, 1, 0.36, 1);",
    "}",
    ".agy-studio-hud-top:hover, .agy-studio-hud-top:focus-within{ z-index: 60; }",
    ".agy-studio-hud:hover, .agy-studio-hud:focus-within{ z-index: 70; }",
    ".agy-studio-hud-top.is-collapsed{",
    "  grid-template-rows: 0fr;",
    "  padding-top: 0;",
    "  padding-bottom: 0;",
    "  opacity: 0;",
    "  transform: translateY(-4px);",
    "  pointer-events: none;",
    "}",
    ".agy-studio-hud-top-inner{",
    "  position: relative;",
    "  min-width: 0;",
    "  max-width: 100%;",
    "  min-height: 0;",
    "  overflow: visible;",
    "  display: flex;",
    "  flex-direction: column;",
    "  gap: 3.5px;",
    "}",
    ".agy-studio-hud-top.is-collapsed .agy-studio-hud-top-inner{ overflow: hidden; }",
    ".agy-studio-hud-top.is-empty .agy-studio-hud-top-inner{ opacity: 0.84; }",
    ".agy-studio-hud-route-row{ display: flex; align-items: center; justify-content: space-between; gap: 6px 10px; min-height: 20px; min-width: 0; max-width: 100%; }",
    ".agy-studio-hud-top-left{ display: flex; align-items: center; flex-wrap: nowrap; gap: 4px 6px; min-width: 0; flex: 1 1 0; overflow: hidden; }",
    ".agy-studio-hud-top-right{ display: inline-flex; align-items: center; flex-wrap: nowrap; gap: 4px 8px; margin-left: auto; flex-shrink: 0; }",
    ".agy-studio-hud-top-trigger{ position: relative; display: inline-flex; align-items: center; flex-wrap: nowrap; gap: 4px 6px; padding: 2px 5px; margin: -2px -5px -2px 0; border-radius: 7px; cursor: pointer; outline: none; transition: background-color 0.14s ease; min-width: 0; flex: 0 1 auto; max-width: 100%; overflow: hidden; }",
    ".agy-studio-hud-top-trigger:hover, .agy-studio-hud-top-trigger:focus-visible{ background: var(--hud-bg-hover); }",
    ".agy-studio-hud-src-chip{ display: inline-flex; align-items: center; gap: 5px; font-size: 10.5px; font-weight: 600; color: var(--hud-muted); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-src-chip.is-hidden{ display: none; }",
    ".agy-studio-hud-src-chip.is-idle{ font-weight: 500; }",
    ".agy-studio-hud-src-chip.is-live{ color: var(--hud-accent); }",
    ".agy-studio-hud-src-chip.is-warn{ color: var(--hud-warn); }",
    ".agy-studio-hud-src-chip.is-danger{ color: var(--hud-danger); }",
    ".agy-studio-hud-live-dot{ display: inline-block; width: 5.5px; height: 5.5px; border-radius: 9999px; background: var(--hud-ok); flex-shrink: 0; transition: background-color 0.2s ease, box-shadow 0.2s ease; }",
    ".agy-studio-hud-top.is-empty .agy-studio-hud-live-dot, .agy-studio-hud-src-chip.is-idle .agy-studio-hud-live-dot{ background: var(--hud-muted); opacity: 0.65; }",
    ".agy-studio-hud-src-chip.is-live .agy-studio-hud-live-dot{ background: var(--hud-accent); box-shadow: 0 0 0 3px rgba(99,102,241,0.2); animation: agyStudioPulse 1.4s ease-in-out infinite; }",
    ".agy-studio-hud-src-chip.is-warn .agy-studio-hud-live-dot{ background: var(--hud-warn); }",
    ".agy-studio-hud-src-chip.is-danger .agy-studio-hud-live-dot{ background: var(--hud-danger); }",
    ".agy-studio-hud-strategy-tag{ display: inline-flex; align-items: center; gap: 3px; padding: 1px 6px; border-radius: 5px; font-size: 10px; font-weight: 500; line-height: 1.35; background: var(--hud-chip-bg); border: 1px solid var(--hud-hair); color: var(--hud-muted); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-strategy-tag.is-relay{ background: var(--hud-chip-bg); border-color: var(--hud-border); color: var(--hud-fg); opacity: 0.72; }",
    ".agy-studio-hud-strategy-tag.is-muted{ background: var(--hud-chip-bg); border-color: transparent; color: var(--hud-muted); }",
    ".agy-studio-hud-strategy-tag.is-hidden{ display: none; }",
    ".agy-studio-hud-account-pill{ display: inline-flex; align-items: center; gap: 4px; font-size: 10.5px; font-weight: 500; color: var(--hud-fg); min-width: 48px; max-width: 180px; flex: 1 1 auto; }",
    ".agy-studio-hud-account-pill.is-hidden{ display: none; }",
    ".agy-studio-hud-relay-mark{ font-size: 10px; font-weight: 500; color: var(--hud-muted); opacity: 0.78; flex-shrink: 0; line-height: 1; }",
    ".agy-studio-hud-relay-mark.is-hidden{ display: none; }",
    ".agy-studio-hud-account-name{ overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }",
    ".agy-studio-hud-account-name.is-hidden{ display: none; }",
    ".agy-studio-hud-quota-pill{ font-size: 10px; font-weight: 600; color: var(--hud-ok); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-quota-pill.is-hidden{ display: none; }",
    ".agy-studio-hud-arrow-sep{ font-size: 10.5px; color: var(--hud-muted); opacity: 0.55; flex-shrink: 0; line-height: 1; }",
    ".agy-studio-hud-arrow-sep.is-hidden{ display: none; }",
    ".agy-studio-hud-model-chip{ display: inline-flex; align-items: center; font-family: var(--hud-mono); font-size: 10px; font-weight: 500; color: var(--hud-fg); opacity: 0.85; background: var(--hud-chip-bg); padding: 1.5px 6px; border-radius: 4.5px; max-width: 165px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; flex: 0 1 auto; }",
    ".agy-studio-hud-model-chip.is-hidden{ display: none; }",
    ".agy-studio-hud-subagent-trigger{ position: relative; display: inline-flex; align-items: center; gap: 4.5px; padding: 1.5px 7px; border-radius: 5.5px; font-size: 10px; font-weight: 500; line-height: 1.35; background: var(--hud-chip-bg); border: 1px solid var(--hud-hair); color: var(--hud-muted); cursor: pointer; outline: none; min-width: 0; flex-shrink: 0; white-space: nowrap; transition: background-color 0.14s ease, border-color 0.14s ease, color 0.14s ease; }",
    ".agy-studio-hud-subagent-trigger.is-hidden{ display: none; }",
    ".agy-studio-hud-subagent-trigger.is-live{ background: var(--hud-accent-soft); border-color: var(--hud-accent-border); color: var(--hud-accent); font-weight: 600; }",
    ".agy-studio-hud-subagent-trigger:hover, .agy-studio-hud-subagent-trigger:focus-visible{ background: var(--hud-bg-hover); border-color: var(--hud-accent-border); }",
    ".agy-studio-hud-subagent-trigger.is-live:hover, .agy-studio-hud-subagent-trigger.is-live:focus-visible{ background: var(--hud-accent-soft); }",
    ".agy-studio-hud-subagent-trigger .agy-studio-hud-live-dot.is-hidden{ display: none; }",
    ".agy-studio-hud-subagent-trigger.is-live .agy-studio-hud-live-dot{ background: var(--hud-accent); opacity: 1; box-shadow: 0 0 0 3px rgba(99,102,241,0.2); animation: agyStudioPulse 1.4s ease-in-out infinite; }",
    ".agy-studio-hud-sa-count{ display: inline-flex; align-items: center; justify-content: center; min-width: 15px; padding: 0 3.5px; border-radius: 4px; font-family: var(--hud-mono); font-size: 9.5px; font-weight: 600; background: rgba(148,163,184,0.18); color: var(--hud-fg); flex-shrink: 0; }",
    ".agy-studio-hud-sa-count.is-hidden{ display: none; }",
    ".agy-studio-hud-subagent-trigger.is-live .agy-studio-hud-sa-count{ background: var(--hud-accent); color: #ffffff; }",
    ".agy-studio-hud-sa-label{ overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }",
    ".agy-studio-hud-sa-meta{ font-family: var(--hud-mono); font-size: 9.5px; opacity: 0.78; flex-shrink: 0; white-space: nowrap; }",
    ".agy-studio-hud-sa-meta.is-hidden{ display: none; }",
    ".agy-studio-hud-sa-list{ display: flex; flex-direction: column; gap: 6px; max-height: 220px; overflow-y: auto; }",
    ".agy-studio-hud-sa-item{ border-radius: 8px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); padding: 6.5px 8.5px; display: flex; flex-direction: column; gap: 3px; }",
    ".agy-studio-hud-sa-item.is-live{ border-color: var(--hud-accent-border); }",
    ".agy-studio-hud-sa-item.is-error{ border-color: rgba(239,68,68,0.28); }",
    ".agy-studio-hud-sa-top{ display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; min-width: 0; }",
    ".agy-studio-hud-sa-name-wrap{ display: inline-flex; align-items: center; gap: 5.5px; min-width: 0; flex: 1; }",
    ".agy-studio-hud-sa-dot{ width: 5.5px; height: 5.5px; border-radius: 9999px; background: var(--hud-muted); flex-shrink: 0; opacity: 0.65; }",
    ".agy-studio-hud-sa-item.is-live .agy-studio-hud-sa-dot{ background: var(--hud-accent); opacity: 1; box-shadow: 0 0 0 2.5px rgba(99,102,241,0.2); animation: agyStudioPulse 1.4s ease-in-out infinite; }",
    ".agy-studio-hud-sa-item.is-done .agy-studio-hud-sa-dot{ background: var(--hud-ok); opacity: 0.9; }",
    ".agy-studio-hud-sa-item.is-error .agy-studio-hud-sa-dot{ background: var(--hud-danger); opacity: 0.95; }",
    ".agy-studio-hud-sa-name{ font-size: 11px; font-weight: 600; color: var(--hud-fg); line-height: 1.35; word-break: break-word; }",
    ".agy-studio-hud-sa-kind{ font-size: 9.5px; font-weight: 500; color: var(--hud-muted); flex-shrink: 0; }",
    ".agy-studio-hud-sa-state{ font-size: 10px; font-weight: 600; color: var(--hud-muted); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-sa-item.is-live .agy-studio-hud-sa-state{ color: var(--hud-accent); }",
    ".agy-studio-hud-sa-item.is-done .agy-studio-hud-sa-state{ color: var(--hud-ok); }",
    ".agy-studio-hud-sa-item.is-error .agy-studio-hud-sa-state{ color: var(--hud-danger); }",
    ".agy-studio-hud-sa-sub{ display: flex; align-items: center; justify-content: space-between; gap: 12px; font-family: var(--hud-mono); font-size: 9.5px; color: var(--hud-muted); min-width: 0; }",
    ".agy-studio-hud-sa-model{ overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; flex: 1; }",
    ".agy-studio-hud-sa-stats{ white-space: nowrap; flex-shrink: 0; color: var(--hud-fg); opacity: 0.85; }",
    ".agy-studio-hud-sa-foot{ margin-top: 8px; padding-top: 7px; border-top: 1px solid var(--hud-hair); display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 10px; color: var(--hud-muted); }",
    ".agy-studio-hud-sa-foot.is-hidden{ display: none; }",
    ".agy-studio-hud-sa-foot strong{ color: var(--hud-fg); font-weight: 600; font-family: var(--hud-mono); }",
    ".agy-studio-hud-metrics-row{ display: flex; align-items: center; flex-wrap: wrap; gap: 4px 10px; padding: 3.5px 6px 1.5px; margin: 0 -6px; border-radius: 0 0 7px 7px; border-top: 1px solid var(--hud-hair); min-width: 0; cursor: pointer; outline: none; transition: background-color 0.14s ease; }",
    ".agy-studio-hud-metrics-row:hover, .agy-studio-hud-metrics-row:focus-visible{ background: var(--hud-bg-hover); }",
    ".agy-studio-hud-metrics-tail{ margin-left: auto; font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; max-width: 100%; overflow: hidden; text-overflow: ellipsis; flex-shrink: 0; }",
    ".agy-studio-hud-metrics-tail.is-hidden{ display: none; }",
    ".agy-studio-hud-hair{ width: 1px; height: 9px; background: var(--hud-hair); flex-shrink: 0; }",
    ".agy-studio-hud-hair.is-hidden{ display: none; }",
    ".agy-studio-hud-kv{ display: inline-flex; align-items: baseline; gap: 3px; white-space: nowrap; min-width: 0; }",
    ".agy-studio-hud-k{ font-size: 10px; color: var(--hud-muted); font-weight: 400; opacity: 0.88; }",
    ".agy-studio-hud-v{ font-size: 11px; color: var(--hud-fg); font-weight: 600; letter-spacing: -0.01em; }",
    ".agy-studio-hud-v.is-muted{ color: var(--hud-muted); font-weight: 500; }",
    ".agy-studio-hud-v.is-live{ color: var(--hud-accent); }",
    ".agy-studio-hud-top-fold{ display: inline-flex; align-items: center; justify-content: center; width: 20px; height: 18px; padding: 0; border: none; border-radius: 5px; background: transparent; color: var(--hud-muted); cursor: pointer; flex-shrink: 0; transition: background-color 0.14s ease, color 0.14s ease, transform 0.12s ease; }",
    ".agy-studio-hud-top-fold:hover, .agy-studio-hud-top-fold:focus-visible{ background: var(--hud-bg-hover); color: var(--hud-fg); outline: none; }",
    ".agy-studio-hud-top-fold:active{ transform: scale(0.92); }",
    ".agy-studio-hud-popover{",
    "  position: absolute;",
    "  bottom: calc(100% + 9px);",
    "  left: 0;",
    "  width: 304px;",
    "  max-width: calc(100vw - 24px);",
    "  padding: 11px 13px;",
    "  border-radius: 13px;",
    "  background: var(--hud-pop-bg);",
    "  border: 1px solid var(--hud-pop-border);",
    "  box-shadow: var(--hud-pop-shadow);",
    "  backdrop-filter: blur(18px) saturate(160%);",
    "  -webkit-backdrop-filter: blur(18px) saturate(160%);",
    "  color: var(--hud-fg);",
    "  opacity: 0;",
    "  visibility: hidden;",
    "  transform: translateY(6px) scale(0.985);",
    "  transform-origin: bottom left;",
    "  transition: opacity 0.18s cubic-bezier(0.16, 1, 0.3, 1), transform 0.18s cubic-bezier(0.16, 1, 0.3, 1), visibility 0.18s ease;",
    "  pointer-events: none;",
    "  z-index: 99999;",
    "  white-space: normal;",
    "  text-align: left;",
    "  contain: style;",
    "}",
    ".agy-studio-hud-perf-pop{ width: min(100%, 388px); max-width: 100%; left: 0; bottom: calc(100% + 7px); padding: 11px 13px 12px; transform-origin: bottom left; transition: opacity 0.2s cubic-bezier(0.16, 1, 0.3, 1), transform 0.2s cubic-bezier(0.16, 1, 0.3, 1), visibility 0.2s ease; }",
    ".agy-studio-hud-ctx-pop{ width: 336px; padding: 11px 13px 12px; }",
    ".agy-studio-hud-fold-pop{ width: 376px; padding: 11px 13px 12px; }",
    ".agy-studio-hud-subagent-pop{ width: min(100%, 372px); max-width: 100%; left: 0; bottom: calc(100% + 7px); padding: 11px 13px 10px; transform-origin: bottom left; transition: opacity 0.2s cubic-bezier(0.16, 1, 0.3, 1), transform 0.2s cubic-bezier(0.16, 1, 0.3, 1), visibility 0.2s ease; }",
    ".agy-studio-hud-pop-head-l{ display: inline-flex; align-items: center; gap: 6px; min-width: 0; }",
    ".agy-studio-hud-pop-head-r{ display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }",
    ".agy-studio-hud-pop-dot{ width: 5.5px; height: 5.5px; border-radius: 9999px; background: var(--hud-accent); flex-shrink: 0; box-shadow: 0 0 0 3px rgba(129,140,248,0.22); animation: agyStudioPulse 1.3s ease-in-out infinite; }",
    ".agy-studio-hud-hop-box{ border-radius: 9px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); padding: 7px 10px; margin-bottom: 8px; display: flex; flex-direction: column; gap: 4px; }",
    ".agy-studio-hud-hop-box.is-hidden{ display: none; }",
    ".agy-studio-hud-pipe-row{ display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; }",
    ".agy-studio-hud-pipe-row.is-hidden{ display: none; }",
    ".agy-studio-hud-pipe-left{ display: inline-flex; align-items: center; gap: 6px; min-width: 0; flex: 1; }",
    ".agy-studio-hud-hop-node{ color: var(--hud-fg); font-weight: 600; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }",
    ".agy-studio-hud-hop-node.is-strat{ padding: 1.5px 6px; border-radius: 5px; font-size: 10px; font-weight: 600; background: var(--hud-chip-bg); border: 1px solid var(--hud-hair); color: var(--hud-fg); flex-shrink: 0; }",
    ".agy-studio-hud-hop-node.is-relay{ background: var(--hud-chip-bg); border-color: var(--hud-border); color: var(--hud-fg); opacity: 0.84; }",
    ".agy-studio-hud-hop-node.is-warn{ background: var(--hud-warn-soft); border-color: var(--hud-warn-border); color: var(--hud-warn); opacity: 1; }",
    ".agy-studio-hud-hop-node.is-acc{ font-family: var(--hud-mono); font-size: 11px; font-weight: 600; }",
    ".agy-studio-hud-hop-node.is-mono{ flex: 1; min-width: 0; font-family: var(--hud-mono); font-size: 10px; color: var(--hud-muted); font-weight: 500; }",
    ".agy-studio-hud-hop-node.is-hidden{ display: none; }",
    ".agy-studio-hud-pipe-quota{ font-family: var(--hud-mono); font-size: 10px; font-weight: 600; padding: 1.5px 6px; border-radius: 4px; color: var(--hud-ok); background: var(--hud-ok-soft); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-pipe-quota.is-hidden{ display: none; }",
    ".agy-studio-hud-pipe-sub{ display: flex; align-items: center; justify-content: flex-start; gap: 5px; font-size: 10px; color: var(--hud-muted); min-width: 0; }",
    ".agy-studio-hud-pipe-sub.is-hidden{ display: none; }",
    ".agy-studio-hud-pipe-short-reason{ white-space: nowrap; flex-shrink: 0; color: var(--hud-muted); font-weight: 500; }",
    ".agy-studio-hud-pipe-short-reason.is-hidden{ display: none; }",
    ".agy-studio-hud-hop-reason{ font-size: 10px; color: var(--hud-muted); line-height: 1.38; word-break: break-word; }",
    ".agy-studio-hud-hop-reason.is-hidden{ display: none; }",
    ".agy-studio-hud-model-chain{ display: flex; flex-direction: column; gap: 3px; padding-top: 5px; margin-top: 2px; border-top: 1px solid var(--hud-hair); font-size: 10px; }",
    ".agy-studio-hud-model-chain.is-hidden{ display: none; }",
    ".agy-studio-hud-mc-row{ display: flex; align-items: center; justify-content: space-between; gap: 10px; }",
    ".agy-studio-hud-mc-row.is-hidden{ display: none; }",
    ".agy-studio-hud-mc-k{ color: var(--hud-muted); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-mc-v{ font-family: var(--hud-mono); font-size: 10px; font-weight: 600; color: var(--hud-fg); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 248px; }",
    ".agy-studio-hud-hero-grid{ display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; margin-bottom: 8px; }",
    ".agy-studio-hud-hero-card{ padding: 7px 9.5px; border-radius: 9px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); display: flex; flex-direction: column; gap: 2px; min-width: 0; }",
    ".agy-studio-hud-hero-k{ font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-hero-v{ font-family: var(--hud-mono); font-size: 15px; font-weight: 700; letter-spacing: -0.02em; line-height: 1.25; color: var(--hud-fg); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-hero-v.is-muted{ color: var(--hud-muted); font-weight: 500; opacity: 0.72; }",
    ".agy-studio-hud-hero-sub{ font-family: var(--hud-mono); font-size: 10px; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; line-height: 1.3; }",
    ".agy-studio-hud-trace-matrix{ display: flex; flex-direction: column; }",
    ".agy-studio-hud-tm-head{ display: grid; grid-template-columns: minmax(44px, 0.52fr) minmax(0, 1fr) minmax(0, 1.08fr); align-items: center; gap: 8px; padding: 2px 2px 5px; border-bottom: 1px solid var(--hud-border); font-size: 10px; font-weight: 600; color: var(--hud-muted); }",
    ".agy-studio-hud-tm-head-turn, .agy-studio-hud-tm-head-sess{ text-align: right; }",
    ".agy-studio-hud-tm-head-sess{ color: var(--hud-fg); opacity: 0.88; }",
    ".agy-studio-hud-tm-row{ display: grid; grid-template-columns: minmax(44px, 0.52fr) minmax(0, 1fr) minmax(0, 1.08fr); align-items: start; gap: 8px; padding: 5px 2px; border-radius: 5px; transition: background-color 0.14s ease; cursor: default; }",
    ".agy-studio-hud-tm-row + .agy-studio-hud-tm-row{ border-top: 1px solid var(--hud-hair); }",
    ".agy-studio-hud-tm-row:hover{ background: var(--hud-bg-hover); }",
    ".agy-studio-hud-tm-label{ font-size: 11px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; line-height: 17px; }",
    ".agy-studio-hud-tm-cell{ display: flex; flex-direction: column; align-items: flex-end; gap: 1px; min-width: 0; text-align: right; }",
    ".agy-studio-hud-tm-val{ font-family: var(--hud-mono); font-size: 11.5px; font-weight: 650; color: var(--hud-fg); white-space: nowrap; line-height: 17px; font-variant-numeric: tabular-nums; transition: color 0.14s ease; }",
    ".agy-studio-hud-tm-val.is-muted{ color: var(--hud-muted); font-weight: 500; opacity: 0.72; }",
    ".agy-studio-hud-tm-val.is-cache{ color: var(--hud-fg); font-weight: 600; }",
    ".agy-studio-hud-tm-val.is-cost{ color: var(--hud-fg); font-weight: 700; }",
    ".agy-studio-hud-tm-val.is-live{ color: var(--hud-accent); }",
    ".agy-studio-hud-tm-note{ font-size: 9.5px; color: var(--hud-muted); white-space: nowrap; line-height: 1.2; }",
    ".agy-studio-hud-tm-note.is-hidden{ display: none; }",
    ".agy-studio-hud-perf-strip{ display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; margin-top: 8px; }",
    ".agy-studio-hud-ps-cell{ padding: 6.5px 8px; border-radius: 8px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); display: flex; flex-direction: column; gap: 2px; min-width: 0; }",
    ".agy-studio-hud-ps-label{ font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; }",
    ".agy-studio-hud-ps-val{ font-family: var(--hud-mono); font-size: 12px; font-weight: 700; color: var(--hud-fg); font-variant-numeric: tabular-nums; white-space: nowrap; line-height: 1.25; transition: color 0.14s ease; }",
    ".agy-studio-hud-ps-val.is-muted{ color: var(--hud-muted); font-weight: 500; opacity: 0.72; }",
    ".agy-studio-hud-ps-val.is-live{ color: var(--hud-accent); }",
    ".agy-studio-hud-ps-avg{ display: flex; align-items: center; gap: 3px; font-family: var(--hud-mono); font-size: 9.5px; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }",
    ".agy-studio-hud-ps-avg-val{ color: var(--hud-fg); opacity: 0.82; font-weight: 600; }",
    ".agy-studio-hud-ps-avg-val.is-muted{ color: var(--hud-muted); font-weight: 500; opacity: 0.72; }",
    ".agy-studio-hud-popover.align-right{ left: auto; right: 0; transform-origin: bottom right; }",
    ".agy-studio-hud-popover::after{ content: ''; position: absolute; left: 0; right: 0; bottom: -11px; height: 11px; }",
    ".agy-studio-hud-seg.is-open .agy-studio-hud-popover,",
    ".agy-studio-hud-perf-pop.is-open,",
    ".agy-studio-hud-subagent-pop.is-open,",
    ".agy-studio-hud.is-collapsed .agy-studio-hud-fold-btn:hover .agy-studio-hud-fold-pop, .agy-studio-hud.is-collapsed .agy-studio-hud-fold-btn:focus-within .agy-studio-hud-fold-pop{",
    "  opacity: 1; visibility: visible; transform: translateY(0) scale(1); pointer-events: auto;",
    "}",
    ".agy-studio-hud-pop-head{ display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 9px; font-weight: 600; font-size: 11.5px; letter-spacing: -0.01em; }",
    ".agy-studio-hud-pop-head > span:first-child{ white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-pop-badges{ display: inline-flex; align-items: center; gap: 5px; min-width: 0; }",
    ".agy-studio-hud-pop-badge{ font-size: 10px; font-weight: 500; color: var(--hud-muted); max-width: 112px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }",
    ".agy-studio-hud-pop-badge.is-hidden{ display: none; }",
    ".agy-studio-hud-pop-src{ font-size: 9.5px; font-weight: 600; padding: 1.5px 7px; border-radius: 9999px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); color: var(--hud-fg); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-pop-src.is-live{ background: var(--hud-accent-soft); border-color: var(--hud-accent-border); }",
    ".agy-studio-hud-pop-src.is-live, .agy-studio-hud-pop-badge.is-live{ color: var(--hud-accent); }",
    ".agy-studio-hud-pop-src.is-warn, .agy-studio-hud-v.is-warn, .agy-studio-hud-pop-badge.is-warn{ color: var(--hud-warn); }",
    ".agy-studio-hud-pop-src.is-danger, .agy-studio-hud-v.is-danger, .agy-studio-hud-pop-badge.is-danger{ color: var(--hud-danger); }",
    ".agy-studio-hud-ctx-meter{ padding: 7.5px 10px 8.5px; border-radius: 9px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); margin-bottom: 8px; display: flex; flex-direction: column; gap: 6px; }",
    ".agy-studio-hud-ctx-meter-top{ display: flex; align-items: center; justify-content: space-between; gap: 8px; min-width: 0; }",
    ".agy-studio-hud-ctx-model{ font-family: var(--hud-mono); font-size: 10.5px; font-weight: 500; color: var(--hud-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }",
    ".agy-studio-hud-ctx-model.is-hidden{ display: none; }",
    ".agy-studio-hud-ctx-pct{ font-family: var(--hud-mono); font-size: 11.5px; font-weight: 700; color: var(--hud-fg); font-variant-numeric: tabular-nums; flex-shrink: 0; margin-left: auto; }",
    ".agy-studio-hud-bar{ position: relative; width: 100%; height: 5.5px; border-radius: 9999px; background: rgba(148,163,184,0.18); overflow: hidden; }",
    ".agy-studio-hud-bar-fill{ height: 100%; width: 0%; border-radius: 9999px; background: var(--hud-ok); transition: width 0.25s cubic-bezier(0.16, 1, 0.3, 1), background-color 0.2s ease; }",
    ".agy-studio-hud-bar-threshold{ position: absolute; top: 0; bottom: 0; width: 1.5px; background: rgba(245,158,11,0.92); pointer-events: none; display: none; z-index: 2; }",
    ".agy-studio-hud-grid3{ display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 6px; margin-bottom: 9px; }",
    ".agy-studio-hud-stat{ padding: 6.5px 8.5px; border-radius: 8px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); min-width: 0; display: flex; flex-direction: column; gap: 2px; }",
    ".agy-studio-hud-stat-label{ font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-stat-val{ font-family: var(--hud-mono); font-size: 13.5px; font-weight: 700; color: var(--hud-fg); font-variant-numeric: tabular-nums; letter-spacing: -0.02em; line-height: 1.25; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-ctx-sec-head{ display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 2px 2px 5px; border-bottom: 1px solid var(--hud-border); font-size: 10px; font-weight: 600; color: var(--hud-muted); }",
    ".agy-studio-hud-ctx-sec-head > span:last-child{ color: var(--hud-fg); opacity: 0.88; }",
    ".agy-studio-hud-rows{ display: flex; flex-direction: column; }",
    ".agy-studio-hud-rows-sep{ height: 1px; background: var(--hud-hair); margin: 2px 0; }",
    ".agy-studio-hud-row{ display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 11px; padding: 4.5px 2px; border-radius: 5px; transition: background-color 0.14s ease; min-width: 0; }",
    ".agy-studio-hud-row + .agy-studio-hud-row{ border-top: 1px solid var(--hud-hair); }",
    ".agy-studio-hud-row.is-hidden{ display: none; }",
    ".agy-studio-hud-row-left{ display: inline-flex; align-items: center; gap: 6px; color: var(--hud-muted); font-weight: 500; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }",
    ".agy-studio-hud-dot{ width: 5px; height: 5px; border-radius: 9999px; flex-shrink: 0; opacity: 0.88; }",
    ".agy-studio-hud-row-val{ font-family: var(--hud-mono); font-size: 11px; font-weight: 600; color: var(--hud-fg); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex-shrink: 0; max-width: 196px; }",
    ".agy-studio-hud-fold-tip{ font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; flex-shrink: 0; }",
    ".agy-studio-hud-fold-route{ padding: 7.5px 10px; border-radius: 9px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); margin-bottom: 7px; display: flex; flex-direction: column; gap: 4px; min-width: 0; }",
    ".agy-studio-hud-fold-route-model{ font-family: var(--hud-mono); font-size: 10.5px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-fold-route-model.is-hidden{ display: none; }",
    ".agy-studio-hud-fold-route-empty{ font-size: 10.5px; color: var(--hud-muted); }",
    ".agy-studio-hud-fold-route-empty.is-hidden{ display: none; }",
    ".agy-studio-hud-fold-grid2{ display: grid; grid-template-columns: minmax(0, 1.18fr) minmax(0, 0.82fr); gap: 6px; }",
    ".agy-studio-hud-fold-card{ padding: 7px 9.5px; border-radius: 9px; background: var(--hud-grid-bg); border: 1px solid var(--hud-hair); display: flex; flex-direction: column; gap: 2.5px; min-width: 0; }",
    ".agy-studio-hud-fold-card-k{ font-size: 10px; font-weight: 500; color: var(--hud-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }",
    ".agy-studio-hud-fold-card-v{ font-family: var(--hud-mono); font-size: 11px; font-weight: 600; color: var(--hud-fg); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; line-height: 1.28; }",
    ".agy-studio-hud-toast{",
    "  position: absolute;",
    "  bottom: calc(100% + 9px);",
    "  right: 0;",
    "  max-width: 240px;",
    "  padding: 5px 10px;",
    "  border-radius: 8px;",
    "  background: var(--hud-pop-bg);",
    "  border: 1px solid var(--hud-pop-border);",
    "  box-shadow: var(--hud-pop-shadow);",
    "  backdrop-filter: blur(12px);",
    "  -webkit-backdrop-filter: blur(12px);",
    "  color: var(--hud-fg);",
    "  font-size: 11px;",
    "  white-space: nowrap;",
    "  overflow: hidden;",
    "  text-overflow: ellipsis;",
    "  pointer-events: none;",
    "  opacity: 0;",
    "  transform: translateY(4px);",
    "  transition: opacity 0.15s ease, transform 0.15s ease;",
    "  z-index: 99999;",
    "}",
    ".agy-studio-hud-toast.is-visible{ opacity: 1; transform: translateY(0); }",
    ".agy-studio-hud-top.is-narrow{ padding: 2px 5px 4px 6px; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-top-inner{ gap: 3px; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-route-row{ gap: 4px 8px; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-metrics-row{ gap: 3px 8px; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-top-left, .agy-studio-hud-top.is-narrow .agy-studio-hud-top-trigger{ flex-wrap: wrap; overflow: visible; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-account-pill{ max-width: 145px; }",
    ".agy-studio-hud-top.is-narrow .agy-studio-hud-model-chip{ max-width: 145px; }",
    ".agy-studio-hud-top.is-compact .agy-studio-hud-account-pill{ max-width: 112px; }",
    ".agy-studio-hud-top.is-compact .agy-studio-hud-model-chip{ max-width: 112px; }",
    ".agy-studio-hud.is-narrow .agy-studio-hud-cap, .agy-studio-hud.is-narrow .agy-studio-hud-cap-sep{ display: none; }",
    ".agy-studio-hud.is-compact{ gap: 1px; padding: 1px 0; }",
    ".agy-studio-hud.is-compact .agy-studio-hud-pct{ display: none; }",
    ".agy-studio-hud.is-compact .agy-studio-hud-btn{ width: 22px; padding: 0; }",
    ".agy-studio-hud.is-compact .agy-studio-hud-sep{ margin: 0 2px; }",
    ".agy-studio-hud.is-compact .agy-studio-hud-seg, .agy-studio-hud.is-compact .agy-studio-hud-fold-btn{ padding: 0 5px; }",
    "@keyframes agyStudioEnter{ from{ opacity: 0; transform: translateY(4px); } to{ opacity: 1; transform: translateY(0); } }",
    "@keyframes agyStudioSpin{ from{ transform: rotate(0deg); } to{ transform: rotate(360deg); } }",
    "@keyframes agyStudioPulse{ 0%, 100%{ opacity: 0.42; transform: scale(0.88); } 50%{ opacity: 1; transform: scale(1.22); } }",
    "@media (prefers-reduced-motion: reduce){",
    "  .agy-studio-hud, .agy-studio-hud *, .agy-studio-hud::before,",
    "  .agy-studio-hud-top, .agy-studio-hud-top *{ transition: none !important; animation: none !important; }",
    "}"
  ].join("\n");

  function ensureStyles() {
    if (document.getElementById(STYLE_ID)) {
      return;
    }
    try {
      var styleEl = document.createElement("style");
      styleEl.id = STYLE_ID;
      styleEl.textContent = CSS_TEXT;
      (document.head || document.documentElement).appendChild(styleEl);
      return;
    } catch (_) {
      // 若页面开启了极端严格 CSP 拦截 style.textContent，回退使用 Constructable Stylesheets
    }
    try {
      if (typeof CSSStyleSheet === "function" && Array.isArray(document.adoptedStyleSheets)) {
        var sheet = new CSSStyleSheet();
        sheet.replaceSync(CSS_TEXT);
        document.adoptedStyleSheets = document.adoptedStyleSheets.concat([sheet]);
        state.styleSheet = sheet;
      }
    } catch (_) {
      // 忽略样式回退错误
    }
  }

  function removeStyles() {
    var existing = document.getElementById(STYLE_ID);
    if (existing && existing.parentNode) {
      existing.parentNode.removeChild(existing);
    }
    if (state.styleSheet && Array.isArray(document.adoptedStyleSheets)) {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter(function (s) {
        return s !== state.styleSheet;
      });
      state.styleSheet = null;
    }
  }

  function detectTheme() {
    try {
      var root = document.documentElement;
      var body = document.body;
      var cls = ((root && root.className) || "") + " " + ((body && body.className) || "");
      if (/vscode-light|theme-light|\blight\b/i.test(cls) && !/dark/i.test(cls)) {
        return "light";
      }
      if (/vscode-dark|vscode-high-contrast|theme-dark|\bdark\b/i.test(cls)) {
        return "dark";
      }
      var target = body || root;
      if (target && typeof window.getComputedStyle === "function") {
        var bg = window.getComputedStyle(target).backgroundColor || "";
        var m = bg.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/i);
        if (m) {
          var r = Number(m[1]);
          var g = Number(m[2]);
          var b = Number(m[3]);
          var luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
          if (luminance > 0.6) {
            return "light";
          }
          if (luminance > 0) {
            return "dark";
          }
        }
      }
      if (typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: light)").matches) {
        return "light";
      }
    } catch (_) {
      // 忽略主题探测异常
    }
    return "dark";
  }

  function syncTheme() {
    var theme = detectTheme();
    if (state.hudEl && state.hudEl.getAttribute("data-theme") !== theme) {
      state.hudEl.setAttribute("data-theme", theme);
    }
    if (state.topEl && state.topEl.getAttribute("data-theme") !== theme) {
      state.topEl.setAttribute("data-theme", theme);
    }
    return theme;
  }

  function pick(obj) {
    if (!obj || typeof obj !== "object") {
      return undefined;
    }
    for (var i = 1; i < arguments.length; i++) {
      var k = arguments[i];
      if (Object.prototype.hasOwnProperty.call(obj, k) && obj[k] !== undefined && obj[k] !== null) {
        return obj[k];
      }
    }
    return undefined;
  }

  function numVal(v, fallback) {
    var n = Number(v);
    return Number.isFinite(n) ? n : fallback;
  }

  function formatTokens(n) {
    var v = Math.max(0, numVal(n, 0));
    if (v >= 1000000) {
      return (v / 1000000).toFixed(v >= 10000000 ? 1 : 2).replace(/\.0+$/, "") + "M";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(v >= 100000 ? 0 : 1).replace(/\.0$/, "") + "K";
    }
    return String(Math.round(v));
  }

  function formatCost(usd) {
    var v = Math.max(0, numVal(usd, 0));
    if (v === 0) {
      return "$0.00";
    }
    if (v >= 0.01) {
      return "$" + v.toFixed(3).replace(/0$/, "");
    }
    return "$" + v.toFixed(4);
  }

  function formatDurationMs(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "-";
    }
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.round((v % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + " s";
    }
    return Math.round(v) + " ms";
  }

  function formatCompactLatency(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "--";
    }
    if (v >= 60000) {
      return (v / 60000).toFixed(1) + "m";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + "s";
    }
    return Math.round(v) + "ms";
  }

  function formatLiveDurationCompact(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(2) + "s";
  }

  function formatLiveDurationPopover(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    return (v / 1000).toFixed(2) + " s";
  }

  function formatFoldLatencySummary(ttftValid, ttftText, durValid, durText, tpsValid, tpsText) {
    var parts = [];
    if (ttftValid) parts.push(ttftText);
    if (durValid) parts.push(durText);
    if (tpsValid) parts.push(tpsText);
    return parts.length > 0 ? parts.join(" · ") : "-";
  }

  function setTextIfChanged(node, text) {
    if (!node) {
      return;
    }
    var next = text === undefined || text === null ? "" : String(text);
    if (node.textContent !== next) {
      node.textContent = next;
    }
  }

  function setClassFlag(node, className, active) {
    if (!node || !node.classList) {
      return;
    }
    if (active) {
      node.classList.add(className);
    } else {
      node.classList.remove(className);
    }
  }

  function isPlaceholderConvId(raw) {
    if (!raw || typeof raw !== "string") {
      return false;
    }
    var lower = raw.trim().toLowerCase();
    return lower === "" ||
      lower === "conversation" ||
      lower === "new" ||
      lower === "new-chat" ||
      lower === "new_chat" ||
      lower === "default" ||
      lower === "placeholder" ||
      lower === "null" ||
      lower === "undefined";
  }

  function sanitizeConvId(raw) {
    if (typeof raw !== "string") {
      return "";
    }
    var v = raw.trim();
    if (!v || isPlaceholderConvId(v)) {
      return "";
    }
    if (v.length > 128 || v.indexOf("..") >= 0 || !/^[A-Za-z0-9._:-]+$/.test(v)) {
      return "";
    }
    return v;
  }

  function extractIdFromPropsObj(props) {
    if (!props || typeof props !== "object") {
      return "";
    }
    var direct = sanitizeConvId(
      props.cascadeId ||
      props.conversationId ||
      props.sessionId ||
      props["data-cascade-id"] ||
      props["data-conversation-id"] ||
      ""
    );
    if (direct) {
      return direct;
    }
    if (props.cascade && typeof props.cascade === "object") {
      var fromCascade = sanitizeConvId(props.cascade.cascadeId || props.cascade.conversationId || props.cascade.id || "");
      if (fromCascade) {
        return fromCascade;
      }
    }
    var containers = [props.cascadeContext, props.data, props.value];
    for (var i = 0; i < containers.length; i++) {
      var c = containers[i];
      if (!c || typeof c !== "object") {
        continue;
      }
      var fromCtx = sanitizeConvId(c.cascadeId || c.conversationId || c.sessionId || "");
      if (fromCtx) {
        return fromCtx;
      }
      if (c.cascadeContext && typeof c.cascadeContext === "object") {
        var deepCtx = sanitizeConvId(c.cascadeContext.cascadeId || c.cascadeContext.conversationId || "");
        if (deepCtx) {
          return deepCtx;
        }
      }
    }
    return "";
  }

  function extractReactFiberConversationId(footer) {
    try {
      var card = findComposerCard(footer);
      var input = findComposerInput(footer);
      var anchors = [];
      if (input) anchors.push(input);
      if (card && card !== input) anchors.push(card);
      if (footer && footer !== card) anchors.push(footer);

      for (var a = 0; a < anchors.length; a++) {
        var elNode = anchors[a];
        for (var depth = 0; elNode && depth < 12; depth++) {
          var keys = Object.keys(elNode);
          for (var k = 0; k < keys.length; k++) {
            var key = keys[k];
            if (key.indexOf("__reactProps$") === 0) {
              var foundProps = extractIdFromPropsObj(elNode[key]);
              if (foundProps) {
                return foundProps;
              }
            } else if (key.indexOf("__reactFiber$") === 0 || key.indexOf("__reactInternalInstance$") === 0) {
              var fiber = elNode[key];
              for (var hops = 0; fiber && hops < 24; hops++) {
                var fromMemo = extractIdFromPropsObj(fiber.memoizedProps);
                if (fromMemo) {
                  return fromMemo;
                }
                var fromPend = extractIdFromPropsObj(fiber.pendingProps);
                if (fromPend) {
                  return fromPend;
                }
                fiber = fiber.return;
              }
            }
          }
          elNode = elNode.parentElement;
        }
      }
    } catch (_) {
      // 忽略 React 内部属性访问异常
    }
    return "";
  }

  function detectDOMContextWindow(footer) {
    try {
      var scope = footer || findComposerFooter() || document;
      var btn = scope.querySelector('button[data-testid="model-selector-trigger"]');
      if (!btn && scope !== document) {
        var card = findComposerCard(scope);
        if (card) {
          btn = card.querySelector('button[data-testid="model-selector-trigger"]');
        }
      }
      if (!btn) {
        return "";
      }
      var raw = (btn.getAttribute("data-context-window") || "").trim();
      if (/^\d+(?:\.\d+)?\s*[kKmM]$/.test(raw)) {
        return raw;
      }
    } catch (_) {
      // 忽略模型容量属性读取异常
    }
    return "";
  }

  function detectConversationId(footer) {
    try {
      var localFooter = footer || findComposerFooter();

      // P1: 从当前 Composer 局部 DOM 节点沿 React Fiber / Props 向上提取真实的 cascadeId
      var fiberConv = extractReactFiberConversationId(localFooter);
      if (fiberConv) {
        return fiberConv;
      }

      // P2: 严格以当前 Footer 的祖先视图查找会话属性，严禁全局抓取侧边栏或隐藏页签
      var explicitBlankContainer = false;
      if (localFooter && typeof localFooter.closest === "function") {
        var container = localFooter.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
        if (container) {
          var rawContainerId = container.getAttribute("data-cascade-id") || container.getAttribute("data-conversation-id") || container.getAttribute("data-session-id") || "";
          if (isPlaceholderConvId(rawContainerId)) {
            explicitBlankContainer = rawContainerId.trim() !== "";
          } else {
            var cleanContainerId = sanitizeConvId(rawContainerId);
            if (cleanContainerId) {
              return cleanContainerId;
            }
          }
        }
        var ancestorWithId = localFooter.closest("[data-cascade-id], [data-conversation-id], [data-session-id]");
        if (ancestorWithId) {
          var rawAncestorId = ancestorWithId.getAttribute("data-cascade-id") || ancestorWithId.getAttribute("data-conversation-id") || ancestorWithId.getAttribute("data-session-id") || "";
          var cleanAncestorId = sanitizeConvId(rawAncestorId);
          if (cleanAncestorId) {
            return cleanAncestorId;
          }
        }
      }

      // P3: 当前路由 URL 参数与 UUID 路径
      var search = new URLSearchParams(window.location.search || "");
      var keys = ["conversationId", "conversation_id", "sessionId", "session_id", "cascadeId", "id"];
      for (var i = 0; i < keys.length; i++) {
        var v = sanitizeConvId(search.get(keys[i]) || "");
        if (v) {
          return v;
        }
      }
      var hash = window.location.hash || "";
      var qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        var hSearch = new URLSearchParams(hash.slice(qIdx + 1));
        for (var j = 0; j < keys.length; j++) {
          var hv = sanitizeConvId(hSearch.get(keys[j]) || "");
          if (hv) {
            return hv;
          }
        }
      }
      var full = (window.location.pathname || "") + " " + hash;
      var uuidMatch = full.match(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i);
      if (uuidMatch) {
        var urlUuid = sanitizeConvId(uuidMatch[0]);
        if (urlUuid) {
          return urlUuid;
        }
      }

      // P4: 若当前并非明确的新建空白占位符，仅当侧边栏存在唯一选中行时再兜底匹配
      if (!explicitBlankContainer) {
        var selectedRows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-selected="true"][data-cascade-id]');
        if (selectedRows && selectedRows.length === 1) {
          var rowId = sanitizeConvId(selectedRows[0].getAttribute("data-cascade-id") || "");
          if (rowId) {
            return rowId;
          }
        }
      }
    } catch (_) {
      // 忽略会话 ID 探测异常
    }
    return "";
  }

  function callBridge(action, extraPayload, timeoutMs) {
    return new Promise(function (resolve, reject) {
      if (state.unmounted) {
        reject(new Error("HUD 已卸载"));
        return;
      }
      if (typeof window.__studioBridge !== "function") {
        reject(new Error("Studio Bridge 未就绪"));
        return;
      }
      var reqId = "hud-" + (++state.reqSeq) + "-" + Date.now();
      var timer = setTimeout(function () {
        if (state.pending.has(reqId)) {
          state.pending.delete(reqId);
          reject(new Error("请求 Studio 后端超时"));
        }
      }, timeoutMs || 15000);

      state.pending.set(reqId, {
        resolve: resolve,
        reject: reject,
        timer: timer
      });

      var body = Object.assign(
        {
          reqId: reqId,
          action: action,
          conversationId: detectConversationId()
        },
        extraPayload || {}
      );
      try {
        window.__studioBridge(JSON.stringify(body));
      } catch (err) {
        clearTimeout(timer);
        state.pending.delete(reqId);
        reject(err);
      }
    });
  }

  window.__studioOnBridgeReply = function (reqId, resultJson) {
    var entry = state.pending.get(reqId);
    if (!entry) {
      return;
    }
    clearTimeout(entry.timer);
    state.pending.delete(reqId);

    var parsed = resultJson;
    if (typeof resultJson === "string") {
      try {
        parsed = resultJson ? JSON.parse(resultJson) : {};
      } catch (err) {
        entry.reject(new Error("解析后端响应失败: " + err.message));
        return;
      }
    }
    if (parsed && (parsed.ok === false || (typeof parsed.error === "string" && parsed.error !== ""))) {
      entry.reject(new Error(parsed.error || "Studio 请求处理失败"));
      return;
    }
    entry.resolve(parsed || {});
  };

  window.__studioOnMetricsUpdate = function (payloadJson) {
    if (state.unmounted) {
      return;
    }
    var parsed = payloadJson;
    if (typeof payloadJson === "string") {
      try {
        parsed = payloadJson ? JSON.parse(payloadJson) : null;
      } catch (_) {
        return;
      }
    }
    if (!parsed || typeof parsed !== "object") {
      return;
    }
    if (parsed.request_refresh === true || parsed.requestRefresh === true) {
      requestMetrics(true);
      return;
    }
    var targetConv = sanitizeConvId(pick(parsed, "conversation_id", "conversationId") || "");
    var currentConv = detectConversationId();
    if (!targetConv || !currentConv || targetConv !== currentConv) {
      return;
    }
    var incomingTs = numVal(pick(parsed, "updated_at", "updatedAt"), 0);
    if (incomingTs > 0 && state.lastAppliedAt > incomingTs) {
      return;
    }
    state.metricsGen += 1;
    if (incomingTs > 0) {
      state.lastAppliedAt = incomingTs;
    }
    state.metrics = parsed;
    scheduleRenderMetrics(parsed);
  };

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = String(text);
    }
    return node;
  }

  function svgEl(tag, attrs) {
    var node = document.createElementNS("http://www.w3.org/2000/svg", tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function createStatBlock(labelText) {
    var box = el("div", "agy-studio-hud-stat");
    var label = el("div", "agy-studio-hud-stat-label", labelText);
    var val = el("div", "agy-studio-hud-stat-val", "-");
    box.appendChild(label);
    box.appendChild(val);
    return { box: box, val: val };
  }

  function createRow(labelText, dotColor) {
    var row = el("div", "agy-studio-hud-row");
    var left = el("span", "agy-studio-hud-row-left");
    var dot = el("span", "agy-studio-hud-dot");
    dot.style.backgroundColor = dotColor || "#94a3b8";
    left.appendChild(dot);
    var label = el("span", "", labelText);
    left.appendChild(label);
    var val = el("span", "agy-studio-hud-row-val", "-");
    row.appendChild(left);
    row.appendChild(val);
    return { row: row, dot: dot, label: label, val: val };
  }

  function setRowItem(item, visible, labelText, dotColor, valText) {
    if (!item || !item.row) {
      return;
    }
    setClassFlag(item.row, "is-hidden", !visible);
    if (!visible) {
      return;
    }
    if (item.label && labelText !== undefined) {
      setTextIfChanged(item.label, labelText);
    }
    if (item.dot && dotColor && item.dot.style.backgroundColor !== dotColor) {
      item.dot.style.backgroundColor = dotColor;
    }
    if (item.val && valText !== undefined) {
      setTextIfChanged(item.val, valText);
    }
  }

  function createKVItem(label, initialVal) {
    var wrap = el("span", "agy-studio-hud-kv");
    var k = el("span", "agy-studio-hud-k", label);
    var v = el("span", "agy-studio-hud-v is-muted", initialVal || "-");
    wrap.appendChild(k);
    wrap.appendChild(v);
    return { wrap: wrap, key: k, val: v };
  }

  function setKVItem(item, val, titleText, muted) {
    if (!item || !item.val) {
      return;
    }
    var text = val !== undefined && val !== null && val !== "" ? String(val) : "-";
    setTextIfChanged(item.val, text);
    setClassFlag(item.val, "is-muted", muted !== undefined ? Boolean(muted) : text === "-");
    if (titleText !== undefined) {
      item.wrap.title = titleText || "";
    }
  }

  function createFoldSummaryCard(labelText) {
    var card = el("div", "agy-studio-hud-fold-card");
    var label = el("span", "agy-studio-hud-fold-card-k", labelText);
    var val = el("strong", "agy-studio-hud-fold-card-v", "-");
    card.appendChild(label);
    card.appendChild(val);
    return { row: card, val: val };
  }

  function createModelChainRow(labelText) {
    var row = el("div", "agy-studio-hud-mc-row is-hidden");
    var k = el("span", "agy-studio-hud-mc-k", labelText);
    var v = el("span", "agy-studio-hud-mc-v", "");
    row.appendChild(k);
    row.appendChild(v);
    return { row: row, val: v };
  }

  function setModelChainRow(item, visible, text) {
    if (!item || !item.row) {
      return;
    }
    setClassFlag(item.row, "is-hidden", !visible);
    if (visible && item.val) {
      setTextIfChanged(item.val, text);
      item.val.title = text;
    }
  }

  function createTraceMatrixRow(labelText) {
    var row = el("div", "agy-studio-hud-tm-row");
    var label = el("span", "agy-studio-hud-tm-label", labelText);
    var turnCell = el("div", "agy-studio-hud-tm-cell");
    var turnVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var turnNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    turnCell.appendChild(turnVal);
    turnCell.appendChild(turnNote);

    var sessCell = el("div", "agy-studio-hud-tm-cell");
    var sessVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var sessNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    sessCell.appendChild(sessVal);
    sessCell.appendChild(sessNote);

    row.appendChild(label);
    row.appendChild(turnCell);
    row.appendChild(sessCell);
    return {
      row: row,
      label: label,
      turn: { cell: turnCell, val: turnVal, note: turnNote },
      sess: { cell: sessCell, val: sessVal, note: sessNote }
    };
  }

  function createPerfStatTile(labelText) {
    var tile = el("div", "agy-studio-hud-ps-cell");
    var label = el("span", "agy-studio-hud-ps-label", labelText);
    var turnVal = el("span", "agy-studio-hud-ps-val is-muted", "-");
    var avgRow = el("div", "agy-studio-hud-ps-avg");
    avgRow.appendChild(el("span", "", "均值"));
    var sessVal = el("span", "agy-studio-hud-ps-avg-val is-muted", "-");
    avgRow.appendChild(sessVal);
    tile.appendChild(label);
    tile.appendChild(turnVal);
    tile.appendChild(avgRow);
    return {
      row: tile,
      label: label,
      turn: { cell: tile, val: turnVal, note: null },
      sess: { cell: avgRow, val: sessVal, note: null }
    };
  }

  function setTraceCell(cell, valText, noteText, tone, titleText) {
    if (!cell || !cell.val) {
      return;
    }
    var txt = valText !== undefined && valText !== null && valText !== "" ? String(valText) : "-";
    setTextIfChanged(cell.val, txt);
    setClassFlag(cell.val, "is-muted", txt === "-");
    setClassFlag(cell.val, "is-cache", tone === "cache" && txt !== "-");
    setClassFlag(cell.val, "is-cost", tone === "cost" && txt !== "-");
    setClassFlag(cell.val, "is-live", tone === "live" && txt !== "-");
    if (cell.note) {
      var note = noteText ? String(noteText) : "";
      setTextIfChanged(cell.note, note);
      setClassFlag(cell.note, "is-hidden", !note);
    }
    if (titleText !== undefined) {
      cell.cell.title = titleText || "";
    }
  }

  function formatConciseDecisionReason(reason, carrierText) {
    if (!reason) {
      return "";
    }
    var out = String(reason).trim();
    if (carrierText) {
      out = out.replace(": " + carrierText, "").replace("：" + carrierText, "").trim();
      if (out === "沿用当前会话绑定账号") {
        out = "沿用绑定账号";
      }
    }
    return out;
  }

  function stripModelPrefixFE(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var idx = s.lastIndexOf("/models/");
    if (idx >= 0) {
      s = s.slice(idx + 8);
    }
    return s.replace(/^(official-variant:|official-binding:|variant:|binding:|catalog:|runtime:|models\/)/, "").trim();
  }

  function closeAllHudPopovers(exceptOwner) {
    var els = state.els;
    if (!els) {
      return;
    }
    if (els.perfPop && els.perfPop !== exceptOwner) {
      els.perfPop.classList.remove("is-open");
    }
    if (els.ctxSeg && els.ctxSeg !== exceptOwner) {
      els.ctxSeg.classList.remove("is-open");
    }
    if (els.subagentPop && els.subagentPop !== exceptOwner) {
      els.subagentPop.classList.remove("is-open");
    }
  }

  function bindClickTogglePopover(triggerEl, popEl, ownerEl, alignFn, canOpenFn) {
    if (!triggerEl || !ownerEl) {
      return;
    }
    var toggle = function (ev) {
      if (popEl && ev && ev.target && typeof popEl.contains === "function" && popEl.contains(ev.target)) {
        return;
      }
      if (ev) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      }
      if (ownerEl.classList.contains("is-open")) {
        ownerEl.classList.remove("is-open");
        return;
      }
      if (canOpenFn && !canOpenFn()) {
        return;
      }
      closeAllHudPopovers(ownerEl);
      if (typeof alignFn === "function") {
        alignFn();
      }
      ownerEl.classList.add("is-open");
    };
    triggerEl.addEventListener("click", toggle);
    triggerEl.addEventListener("keydown", function (ev) {
      if (!ev || (ev.key !== "Enter" && ev.key !== " ")) {
        return;
      }
      if (ev.target && ev.target !== triggerEl) {
        return;
      }
      toggle(ev);
    });
  }

  function applyCollapseState(collapsed) {
    var next = Boolean(collapsed);
    state.topCollapsed = next;
    if (next) {
      closeAllHudPopovers();
    }
    if (state.topEl) {
      setClassFlag(state.topEl, "is-collapsed", next);
      state.topEl.setAttribute("aria-hidden", next ? "true" : "false");
    }
    if (state.hudEl) {
      setClassFlag(state.hudEl, "is-collapsed", next);
    }
    if (state.els && state.els.foldBtn) {
      setClassFlag(state.els.foldBtn, "is-expanded", !next);
      state.els.foldBtn.setAttribute("aria-expanded", next ? "false" : "true");
      state.els.foldBtn.title = next ? "展开顶部实时生成与用量信息条" : "收起顶部实时生成与用量信息条";
    }
  }

  function toggleTopBarCollapse() {
    var next = !state.topCollapsed;
    writeCollapsedPref(next);
    applyCollapseState(next);
  }

  function setOptimizeIconMode(svgNode, mode) {
    if (!svgNode) {
      return;
    }
    var nextMode = mode || "idle";
    if (svgNode.__hudMode === nextMode) {
      return;
    }
    svgNode.__hudMode = nextMode;
    while (svgNode.firstChild) {
      svgNode.removeChild(svgNode.firstChild);
    }
    if (nextMode === "loading") {
      svgNode.appendChild(svgEl("path", { d: "M21 12a9 9 0 1 1-6.219-8.56", "stroke-width": 2.1 }));
      return;
    }
    if (nextMode === "success") {
      svgNode.appendChild(svgEl("path", { d: "M20 6 9 17l-5-5", "stroke-width": 2.2 }));
      return;
    }
    svgNode.appendChild(svgEl("path", {
      d: "M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"
    }));
    svgNode.appendChild(svgEl("path", { d: "M20 3v4" }));
    svgNode.appendChild(svgEl("path", { d: "M22 5h-4" }));
    svgNode.appendChild(svgEl("path", { d: "M4 17v2" }));
    svgNode.appendChild(svgEl("path", { d: "M5 18H3" }));
  }

  function buildHUD() {
    var hud = el("div", "agy-studio-hud");
    hud.setAttribute(HUD_ATTR, "1");
    hud.setAttribute("data-theme", detectTheme());

    // 1. 底部原生控件：上下文占用环 + 百分比 · 已用/上限（合并于此）
    var ctxSeg = el("div", "agy-studio-hud-seg");
    ctxSeg.setAttribute("tabindex", "0");
    var r = 6;
    var circumference = 2 * Math.PI * r;
    var ringSvg = svgEl("svg", { class: "agy-studio-hud-ring-svg", viewBox: "0 0 16 16", "aria-hidden": "true" });
    var track = svgEl("circle", { class: "agy-studio-hud-ring-track", cx: 8, cy: 8, r: r });
    var fill = svgEl("circle", {
      class: "agy-studio-hud-ring-fill",
      cx: 8,
      cy: 8,
      r: r,
      "stroke-dasharray": circumference.toFixed(2),
      "stroke-dashoffset": circumference.toFixed(2)
    });
    ringSvg.appendChild(track);
    ringSvg.appendChild(fill);
    var pctLabel = el("span", "agy-studio-hud-pct", "--%");
    var capSep = el("span", "agy-studio-hud-cap-sep is-hidden", "·");
    var capLabel = el("span", "agy-studio-hud-cap is-hidden", "");
    ctxSeg.appendChild(ringSvg);
    ctxSeg.appendChild(pctLabel);
    ctxSeg.appendChild(capSep);
    ctxSeg.appendChild(capLabel);

    var ctxPop = el("div", "agy-studio-hud-popover agy-studio-hud-ctx-pop");
    var ctxHead = el("div", "agy-studio-hud-pop-head");
    ctxHead.appendChild(el("span", "", "上下文窗口占用"));
    var ctxBadges = el("div", "agy-studio-hud-pop-badges");
    var ctxSourceBadge = el("span", "agy-studio-hud-pop-src", "新会话");
    ctxBadges.appendChild(ctxSourceBadge);
    ctxHead.appendChild(ctxBadges);
    ctxPop.appendChild(ctxHead);

    var ctxMeter = el("div", "agy-studio-hud-ctx-meter");
    var ctxMeterTop = el("div", "agy-studio-hud-ctx-meter-top");
    var ctxModelBadge = el("span", "agy-studio-hud-ctx-model is-hidden", "");
    var ctxPopPct = el("span", "agy-studio-hud-ctx-pct", "--%");
    ctxMeterTop.appendChild(ctxModelBadge);
    ctxMeterTop.appendChild(ctxPopPct);
    var ctxBar = el("div", "agy-studio-hud-bar");
    var ctxBarFill = el("div", "agy-studio-hud-bar-fill");
    var ctxBarThreshold = el("div", "agy-studio-hud-bar-threshold");
    ctxBar.appendChild(ctxBarFill);
    ctxBar.appendChild(ctxBarThreshold);
    ctxMeter.appendChild(ctxMeterTop);
    ctxMeter.appendChild(ctxBar);
    ctxPop.appendChild(ctxMeter);

    var ctxGrid = el("div", "agy-studio-hud-grid3");
    var usedStat = createStatBlock("已用上下文");
    var limitStat = createStatBlock("窗口上限");
    var remStat = createStatBlock("可用余量");
    ctxGrid.appendChild(usedStat.box);
    ctxGrid.appendChild(limitStat.box);
    ctxGrid.appendChild(remStat.box);
    ctxPop.appendChild(ctxGrid);

    var ctxSecHead = el("div", "agy-studio-hud-ctx-sec-head");
    ctxSecHead.appendChild(el("span", "", "构成明细"));
    ctxSecHead.appendChild(el("span", "", "占用"));
    ctxPop.appendChild(ctxSecHead);

    var ctxRows = el("div", "agy-studio-hud-rows");
    var ctxRowItems = [
      createRow("User", "#5b82b8"),
      createRow("Assistant", "#7f76b3"),
      createRow("Thinking", "#b38246"),
      createRow("Tools", "#3a8e7a"),
      createRow("Summaries", "#7e8b9c"),
      createRow("Attachments", "#b36f7b")
    ];
    for (var i = 0; i < ctxRowItems.length; i++) {
      ctxRowItems[i].row.classList.add("is-hidden");
      ctxRows.appendChild(ctxRowItems[i].row);
    }
    ctxPop.appendChild(ctxRows);
    ctxSeg.appendChild(ctxPop);

    // 2. ✦ 增强提示词图标按钮（仅在输入框有值时显示，纯图标 + 悬停提示浮层）
    var optBtn = el("button", "agy-studio-hud-btn is-hidden");
    optBtn.type = "button";
    optBtn.setAttribute("aria-label", "优化提示词（Gemini Flash 极速）");
    var sparkIcon = el("span", "agy-studio-hud-spark");
    var sparkSvg = svgEl("svg", {
      class: "agy-studio-hud-spark-svg",
      width: 13,
      height: 13,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.85,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    setOptimizeIconMode(sparkSvg, "idle");
    sparkIcon.appendChild(sparkSvg);
    optBtn.appendChild(sparkIcon);

    var optTip = el("span", "agy-studio-hud-opt-tip");
    optTip.setAttribute("role", "tooltip");
    var optTipTitle = el("span", "agy-studio-hud-opt-tip-title", "优化提示词");
    var optTipSep = el("span", "agy-studio-hud-opt-tip-sep", "·");
    var optTipModel = el("span", "agy-studio-hud-opt-tip-model", "Gemini Flash 极速");
    optTip.appendChild(optTipTitle);
    optTip.appendChild(optTipSep);
    optTip.appendChild(optTipModel);
    optBtn.appendChild(optTip);

    // 3. 顶部遥测信息条折叠/展开开关（位于右侧，收放时前序控件水平位置保持静止）
    var foldBtn = el("button", "agy-studio-hud-fold-btn");
    foldBtn.type = "button";
    var foldDot = el("span", "agy-studio-hud-fold-dot");
    var foldChevron = svgEl("svg", {
      class: "agy-studio-hud-fold-chevron",
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.7,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    foldChevron.appendChild(svgEl("path", { d: "M4 6l4 4 4-4" }));
    foldBtn.appendChild(foldDot);
    foldBtn.appendChild(foldChevron);

    var foldPop = el("div", "agy-studio-hud-popover agy-studio-hud-fold-pop align-right");
    var foldPopHead = el("div", "agy-studio-hud-pop-head");
    foldPopHead.appendChild(el("span", "", "实时生成与用量摘要"));
    var foldPopSub = el("span", "agy-studio-hud-fold-tip", "点击展开");
    foldPopHead.appendChild(foldPopSub);
    foldPop.appendChild(foldPopHead);

    var foldRouteCard = el("div", "agy-studio-hud-fold-route");
    var foldRouteTop = el("div", "agy-studio-hud-pipe-row is-hidden");
    var foldRouteTopLeft = el("div", "agy-studio-hud-pipe-left");
    var foldRouteStrat = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var foldRouteAcc = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    foldRouteTopLeft.appendChild(foldRouteStrat);
    foldRouteTopLeft.appendChild(foldRouteAcc);
    var foldRouteQuota = el("span", "agy-studio-hud-pipe-quota is-hidden", "");
    foldRouteTop.appendChild(foldRouteTopLeft);
    foldRouteTop.appendChild(foldRouteQuota);
    var foldRouteModel = el("span", "agy-studio-hud-fold-route-model is-hidden", "");
    var foldRouteEmpty = el("span", "agy-studio-hud-fold-route-empty", "-");
    foldRouteCard.appendChild(foldRouteTop);
    foldRouteCard.appendChild(foldRouteModel);
    foldRouteCard.appendChild(foldRouteEmpty);
    foldPop.appendChild(foldRouteCard);

    var foldGrid2 = el("div", "agy-studio-hud-fold-grid2");
    var foldSumIO = createFoldSummaryCard("输入 / 输出");
    var foldSumCache = createFoldSummaryCard("缓存命中");
    var foldSumLatency = createFoldSummaryCard("首字 / 耗时 / 速率");
    var foldSumUsage = createFoldSummaryCard("会话累计 / 费用");
    foldGrid2.appendChild(foldSumIO.row);
    foldGrid2.appendChild(foldSumCache.row);
    foldGrid2.appendChild(foldSumLatency.row);
    foldGrid2.appendChild(foldSumUsage.row);
    foldPop.appendChild(foldGrid2);
    foldBtn.appendChild(foldPop);

    var toast = el("div", "agy-studio-hud-toast");

    var hudSep = el("span", "agy-studio-hud-sep");
    hud.appendChild(ctxSeg);
    hud.appendChild(hudSep);
    hud.appendChild(optBtn);
    hud.appendChild(foldBtn);
    hud.appendChild(toast);

    // 点击切换上下文详情弹窗（移除 hover 触发，避免无意识悬浮误触）
    var alignCtx = function () { adjustPopoverAlign(ctxSeg, ctxPop, 340); };
    var alignOptTip = function () { adjustPopoverAlign(optBtn, optTip, 220); };
    var alignFold = function () { adjustPopoverAlign(foldBtn, foldPop, 380); };
    bindClickTogglePopover(ctxSeg, ctxPop, ctxSeg, alignCtx);
    optBtn.addEventListener("mouseenter", alignOptTip);
    optBtn.addEventListener("focusin", alignOptTip);
    foldBtn.addEventListener("mouseenter", alignFold);
    foldBtn.addEventListener("focusin", alignFold);
    foldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });
    optBtn.addEventListener("mousedown", function (ev) {
      // 阻止按钮按下抢夺输入框焦点，保持编辑器活动选区与撤销栈连续
      ev.preventDefault();
    });
    optBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      handleOptimizeClick();
    });

    state.els = Object.assign(state.els || {}, {
      hud: hud,
      ctxSeg: ctxSeg,
      ctxPop: ctxPop,
      circumference: circumference,
      ringFill: fill,
      pctLabel: pctLabel,
      capSep: capSep,
      capLabel: capLabel,
      ctxModelBadge: ctxModelBadge,
      ctxPopPct: ctxPopPct,
      ctxSourceBadge: ctxSourceBadge,
      ctxBarFill: ctxBarFill,
      ctxBarThreshold: ctxBarThreshold,
      usedStat: usedStat.val,
      limitStat: limitStat.val,
      remStat: remStat.val,
      ctxRowItems: ctxRowItems,
      optBtn: optBtn,
      sparkIcon: sparkIcon,
      sparkSvg: sparkSvg,
      optTip: optTip,
      optTipTitle: optTipTitle,
      optTipSep: optTipSep,
      optTipModel: optTipModel,
      foldBtn: foldBtn,
      foldRouteTop: foldRouteTop,
      foldRouteStrat: foldRouteStrat,
      foldRouteAcc: foldRouteAcc,
      foldRouteQuota: foldRouteQuota,
      foldRouteModel: foldRouteModel,
      foldRouteEmpty: foldRouteEmpty,
      foldSumIO: foldSumIO.val,
      foldSumCache: foldSumCache.val,
      foldSumLatency: foldSumLatency.val,
      foldSumUsage: foldSumUsage.val,
      toast: toast
    });
    state.hudEl = hud;
    return hud;
  }

  function buildTopBar() {
    var top = el("div", "agy-studio-hud-top is-empty");
    top.setAttribute(HUD_TOP_ATTR, "1");
    top.setAttribute("data-theme", detectTheme());

    var topInner = el("div", "agy-studio-hud-top-inner");
    var routeRow = el("div", "agy-studio-hud-route-row");
    var topLeft = el("div", "agy-studio-hud-top-left");
    var topTrigger = el("div", "agy-studio-hud-top-trigger");
    topTrigger.setAttribute("tabindex", "0");

    var topSourceChip = el("span", "agy-studio-hud-src-chip");
    var liveDot = el("span", "agy-studio-hud-live-dot");
    var topSourceText = el("span", "", "新会话");
    topSourceChip.appendChild(liveDot);
    topSourceChip.appendChild(topSourceText);

    var strategyTag = el("span", "agy-studio-hud-strategy-tag is-hidden", "");
    var accountPill = el("span", "agy-studio-hud-account-pill is-hidden");
    var relayMark = el("span", "agy-studio-hud-relay-mark is-hidden", "⇄");
    var accountName = el("span", "agy-studio-hud-account-name is-hidden", "");
    var quotaPill = el("span", "agy-studio-hud-quota-pill is-hidden", "");
    accountPill.appendChild(relayMark);
    accountPill.appendChild(accountName);
    accountPill.appendChild(quotaPill);

    var modelArrow = el("span", "agy-studio-hud-arrow-sep is-hidden", "›");
    var modelChip = el("span", "agy-studio-hud-model-chip is-hidden", "");

    topTrigger.appendChild(topSourceChip);
    topTrigger.appendChild(strategyTag);
    topTrigger.appendChild(accountPill);
    topTrigger.appendChild(modelArrow);
    topTrigger.appendChild(modelChip);

    var perfPop = el("div", "agy-studio-hud-popover agy-studio-hud-perf-pop");
    var perfHead = el("div", "agy-studio-hud-pop-head");
    var perfHeadLeft = el("div", "agy-studio-hud-pop-head-l");
    perfHeadLeft.appendChild(el("span", "", "调度与用量"));
    var perfHeadRight = el("div", "agy-studio-hud-pop-head-r");
    var perfOriginBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src", "新会话");
    var perfScopeBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src is-hidden", "");
    perfHeadRight.appendChild(perfOriginBadge);
    perfHeadRight.appendChild(perfScopeBadge);
    perfHead.appendChild(perfHeadLeft);
    perfHead.appendChild(perfHeadRight);
    perfPop.appendChild(perfHead);

    var hopBox = el("div", "agy-studio-hud-hop-box is-hidden");
    var pipeRow = el("div", "agy-studio-hud-pipe-row");
    var pipeLeft = el("div", "agy-studio-hud-pipe-left");
    var hopStratNode = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var hopAccNode = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    pipeLeft.appendChild(hopStratNode);
    pipeLeft.appendChild(hopAccNode);
    var hopQuotaNode = el("span", "agy-studio-hud-pipe-quota is-hidden", "");
    pipeRow.appendChild(pipeLeft);
    pipeRow.appendChild(hopQuotaNode);

    var pipeSub = el("div", "agy-studio-hud-pipe-sub is-hidden");
    var pipeShortReason = el("span", "agy-studio-hud-pipe-short-reason is-hidden", "");
    var hopModelNode = el("span", "agy-studio-hud-hop-node is-mono is-hidden", "");
    pipeSub.appendChild(pipeShortReason);
    pipeSub.appendChild(hopModelNode);

    var hopReason = el("div", "agy-studio-hud-hop-reason is-hidden", "");
    var modelChainBox = el("div", "agy-studio-hud-model-chain is-hidden");
    var mcReqRow = createModelChainRow("请求模型");
    var mcRunRow = createModelChainRow("运行变体");
    var mcUpRow = createModelChainRow("上游实际");
    var mcRespRow = createModelChainRow("上游响应");
    modelChainBox.appendChild(mcReqRow.row);
    modelChainBox.appendChild(mcRunRow.row);
    modelChainBox.appendChild(mcUpRow.row);
    modelChainBox.appendChild(mcRespRow.row);

    hopBox.appendChild(pipeRow);
    hopBox.appendChild(hopReason);
    hopBox.appendChild(pipeSub);
    hopBox.appendChild(modelChainBox);
    perfPop.appendChild(hopBox);

    var heroGrid = el("div", "agy-studio-hud-hero-grid");
    var heroUsageCard = el("div", "agy-studio-hud-hero-card");
    heroUsageCard.appendChild(el("span", "agy-studio-hud-hero-k", "总用量"));
    var popTotalUsage = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroUsageSub = el("span", "agy-studio-hud-hero-sub", "-");
    heroUsageCard.appendChild(popTotalUsage);
    heroUsageCard.appendChild(heroUsageSub);

    var heroCostCard = el("div", "agy-studio-hud-hero-card");
    heroCostCard.appendChild(el("span", "agy-studio-hud-hero-k", "累计费用"));
    var heroSessCost = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroTurnCostSub = el("span", "agy-studio-hud-hero-sub", "本轮 -");
    heroCostCard.appendChild(heroSessCost);
    heroCostCard.appendChild(heroTurnCostSub);

    heroGrid.appendChild(heroUsageCard);
    heroGrid.appendChild(heroCostCard);
    perfPop.appendChild(heroGrid);

    var traceMatrix = el("div", "agy-studio-hud-trace-matrix");
    var tmHead = el("div", "agy-studio-hud-tm-head");
    tmHead.appendChild(el("span", "", "Token 明细"));
    tmHead.appendChild(el("span", "agy-studio-hud-tm-head-turn", "本轮"));
    tmHead.appendChild(el("span", "agy-studio-hud-tm-head-sess", "会话累计"));
    traceMatrix.appendChild(tmHead);

    var mxInput = createTraceMatrixRow("输入");
    var mxCache = createTraceMatrixRow("缓存");
    var mxOutput = createTraceMatrixRow("输出");
    traceMatrix.appendChild(mxInput.row);
    traceMatrix.appendChild(mxCache.row);
    traceMatrix.appendChild(mxOutput.row);
    perfPop.appendChild(traceMatrix);

    var perfStrip = el("div", "agy-studio-hud-perf-strip");
    var mxTtft = createPerfStatTile("首字");
    var mxDur = createPerfStatTile("耗时");
    var mxTps = createPerfStatTile("速率");
    perfStrip.appendChild(mxTtft.row);
    perfStrip.appendChild(mxDur.row);
    perfStrip.appendChild(mxTps.row);
    perfPop.appendChild(perfStrip);
    topLeft.appendChild(topTrigger);

    var subagentTrigger = el("div", "agy-studio-hud-subagent-trigger is-hidden");
    subagentTrigger.setAttribute("tabindex", "0");
    var subagentLiveDot = el("span", "agy-studio-hud-live-dot is-hidden");
    var subagentCount = el("span", "agy-studio-hud-sa-count is-hidden", "");
    var subagentLabel = el("span", "agy-studio-hud-sa-label", "");
    var subagentMeta = el("span", "agy-studio-hud-sa-meta is-hidden", "");
    subagentTrigger.appendChild(subagentLiveDot);
    subagentTrigger.appendChild(subagentCount);
    subagentTrigger.appendChild(subagentLabel);
    subagentTrigger.appendChild(subagentMeta);

    var subagentPop = el("div", "agy-studio-hud-popover agy-studio-hud-subagent-pop");
    var subagentHead = el("div", "agy-studio-hud-pop-head");
    subagentHead.appendChild(el("span", "", "所属子代理"));
    var subagentPopBadge = el("span", "agy-studio-hud-pop-src", "");
    subagentHead.appendChild(subagentPopBadge);
    var subagentList = el("div", "agy-studio-hud-sa-list");
    var subagentFoot = el("div", "agy-studio-hud-sa-foot is-hidden");
    subagentFoot.appendChild(el("span", "", "活跃子代理消耗"));
    var subagentFootVal = el("strong", "", "-");
    subagentFoot.appendChild(subagentFootVal);
    subagentPop.appendChild(subagentHead);
    subagentPop.appendChild(subagentList);
    subagentPop.appendChild(subagentFoot);
    topLeft.appendChild(subagentTrigger);

    var topRight = el("div", "agy-studio-hud-top-right");
    var usageKV = createKVItem("用量", "-");
    var costKV = createKVItem("费用", "-");
    var topFoldBtn = el("button", "agy-studio-hud-top-fold");
    topFoldBtn.type = "button";
    topFoldBtn.title = "收起顶部实时信息条";
    var topFoldSvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.7,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    topFoldSvg.appendChild(svgEl("path", { d: "M4 4.5h8" }));
    topFoldSvg.appendChild(svgEl("path", { d: "M5 10.5L8 7.5l3 3" }));
    topFoldBtn.appendChild(topFoldSvg);

    topRight.appendChild(usageKV.wrap);
    topRight.appendChild(costKV.wrap);
    topRight.appendChild(topFoldBtn);

    routeRow.appendChild(topLeft);
    routeRow.appendChild(topRight);

    var metricsRow = el("div", "agy-studio-hud-metrics-row");
    metricsRow.setAttribute("tabindex", "0");
    var inKV = createKVItem("输入", "-");
    var outKV = createKVItem("输出", "-");
    var cacheKV = createKVItem("缓存", "-");
    var ttftKV = createKVItem("TTFT", "-");
    var durKV = createKVItem("耗时", "-");
    var tpsKV = createKVItem("速率", "-");
    var stepsTail = el("span", "agy-studio-hud-metrics-tail is-hidden", "");
    metricsRow.appendChild(inKV.wrap);
    metricsRow.appendChild(outKV.wrap);
    metricsRow.appendChild(cacheKV.wrap);
    metricsRow.appendChild(el("span", "agy-studio-hud-hair"));
    metricsRow.appendChild(ttftKV.wrap);
    metricsRow.appendChild(durKV.wrap);
    metricsRow.appendChild(tpsKV.wrap);
    metricsRow.appendChild(stepsTail);

    topInner.appendChild(routeRow);
    topInner.appendChild(metricsRow);
    topInner.appendChild(perfPop);
    topInner.appendChild(subagentPop);
    top.appendChild(topInner);

    var alignSubagents = function () {
      try {
        var innerRect = topInner.getBoundingClientRect();
        var trigRect = subagentTrigger.getBoundingClientRect();
        if (innerRect && trigRect && innerRect.width > 0) {
          var popWidth = Math.min(innerRect.width, 372);
          var offsetLeft = trigRect.left - innerRect.left;
          var clampedLeft = Math.max(0, Math.min(offsetLeft, Math.max(0, innerRect.width - popWidth)));
          subagentPop.style.left = Math.round(clampedLeft) + "px";
          subagentPop.style.right = "auto";
        }
      } catch (_) {
        // 忽略布局测量异常
      }
    };
    var canOpenPerfPopover = function () { return !state.topCollapsed; };
    bindClickTogglePopover(topTrigger, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(metricsRow, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(subagentTrigger, subagentPop, subagentPop, alignSubagents);
    topFoldBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    });

    state.els = Object.assign(state.els || {}, {
      top: top,
      topInner: topInner,
      topTrigger: topTrigger,
      perfPop: perfPop,
      subagentPop: subagentPop,
      metricsRow: metricsRow,
      topSourceChip: topSourceChip,
      topSourceText: topSourceText,
      strategyTag: strategyTag,
      accountPill: accountPill,
      relayMark: relayMark,
      accountName: accountName,
      quotaPill: quotaPill,
      modelArrow: modelArrow,
      modelChip: modelChip,
      hopBox: hopBox,
      pipeRow: pipeRow,
      hopStratNode: hopStratNode,
      hopAccNode: hopAccNode,
      hopQuotaNode: hopQuotaNode,
      pipeSub: pipeSub,
      hopModelNode: hopModelNode,
      pipeShortReason: pipeShortReason,
      hopReason: hopReason,
      modelChainBox: modelChainBox,
      mcReqRow: mcReqRow,
      mcRunRow: mcRunRow,
      mcUpRow: mcUpRow,
      mcRespRow: mcRespRow,
      inKV: inKV,
      outKV: outKV,
      cacheKV: cacheKV,
      ttftKV: ttftKV,
      durKV: durKV,
      tpsKV: tpsKV,
      usageKV: usageKV,
      costKV: costKV,
      perfOriginBadge: perfOriginBadge,
      perfScopeBadge: perfScopeBadge,
      subagentTrigger: subagentTrigger,
      subagentLiveDot: subagentLiveDot,
      subagentCount: subagentCount,
      subagentLabel: subagentLabel,
      subagentMeta: subagentMeta,
      subagentPop: subagentPop,
      subagentPopBadge: subagentPopBadge,
      subagentList: subagentList,
      subagentFoot: subagentFoot,
      subagentFootVal: subagentFootVal,
      mxInput: mxInput,
      mxCache: mxCache,
      mxOutput: mxOutput,
      mxTtft: mxTtft,
      mxDur: mxDur,
      mxTps: mxTps,
      durRow: mxDur.turn.val,
      stepsTail: stepsTail,
      popTotalUsage: popTotalUsage,
      heroUsageSub: heroUsageSub,
      heroSessCost: heroSessCost,
      heroTurnCostSub: heroTurnCostSub
    });
    state.topEl = top;
    return top;
  }

  function adjustPopoverAlign(triggerEl, popEl, minWidthPx) {
    try {
      var rect = triggerEl.getBoundingClientRect();
      var vw = window.innerWidth || document.documentElement.clientWidth || 800;
      var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
        (typeof triggerEl.closest === "function" ? triggerEl.closest(".surface-composer-card, [data-testid='agent-input-box']") : null);
      var cardRect = cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
      var boundLeft = (cardRect && cardRect.width > 0) ? Math.max(0, cardRect.left + 6) : 8;
      var boundRight = (cardRect && cardRect.width > 0) ? Math.min(vw - 8, cardRect.right - 6) : (vw - 8);
      var maxAllowedWidth = Math.max(220, Math.floor(boundRight - boundLeft));
      var needed = Math.min(minWidthPx || 280, maxAllowedWidth);
      popEl.style.maxWidth = maxAllowedWidth + "px";

      var spaceRight = boundRight - rect.left;
      var spaceLeft = rect.right - boundLeft;
      if (spaceRight < needed && spaceLeft >= spaceRight) {
        popEl.classList.add("align-right");
        var overflowLeft = (rect.right - needed) - boundLeft;
        if (overflowLeft < 0) {
          popEl.style.right = Math.round(overflowLeft) + "px";
          popEl.style.left = "auto";
        } else {
          popEl.style.right = "";
          popEl.style.left = "";
        }
      } else {
        popEl.classList.remove("align-right");
        var overflowRight = (rect.left + needed) - boundRight;
        if (overflowRight > 0) {
          popEl.style.left = Math.round(-overflowRight) + "px";
          popEl.style.right = "auto";
        } else {
          popEl.style.left = "";
          popEl.style.right = "";
        }
      }
    } catch (_) {
      // 忽略布局测量异常
    }
  }

  function showToast(msg, durationMs) {
    if (!state.els || !state.els.toast) {
      return;
    }
    var t = state.els.toast;
    t.textContent = msg;
    t.classList.add("is-visible");
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
    }
    state.statusTimer = setTimeout(function () {
      if (state.els && state.els.toast) {
        state.els.toast.classList.remove("is-visible");
      }
    }, durationMs || 2600);
  }

  function stopLiveDurationTimer() {
    if (state.liveDurationTimer) {
      clearInterval(state.liveDurationTimer);
      state.liveDurationTimer = null;
    }
  }

  function syncLiveDurationAnchor(perfData, reportedDurMs) {
    var convKey = state.lastConversationId || (state.metrics && pick(state.metrics, "conversation_id", "conversationId")) || "_active";
    var serverStarted = perfData ? numVal(pick(perfData, "started_at_ms", "startedAtMs"), 0) : 0;
    var sessionKey = String(convKey) + "|" + (serverStarted > 0 ? String(Math.round(serverStarted)) : "streaming");
    var now = Date.now();
    var reported = Math.max(0, numVal(reportedDurMs, 0));
    var cur = state.liveTimerAnchor;
    if (cur && cur.key === sessionKey) {
      var curElapsed = Math.max(0, now - cur.startedAtClientMs);
      if (reported > curElapsed + 300) {
        cur.startedAtClientMs = now - reported;
      }
      if (reported > cur.maxElapsedMs) {
        cur.maxElapsedMs = reported;
      }
      return;
    }
    state.liveTimerAnchor = {
      key: sessionKey,
      startedAtClientMs: now - reported,
      maxElapsedMs: reported
    };
  }

  function readCurrentLiveDurationMs() {
    var cur = state.liveTimerAnchor;
    if (!cur) {
      return 0;
    }
    var elapsed = Math.max(cur.maxElapsedMs || 0, Math.max(0, Date.now() - cur.startedAtClientMs));
    cur.maxElapsedMs = elapsed;
    return elapsed;
  }

  function renderLiveDurationTick() {
    if (state.unmounted || !state.els || !state.metrics) {
      stopLiveDurationTimer();
      return;
    }
    var perfData = pick(state.metrics, "performance", "metrics");
    if ((!perfData || pick(perfData, "status") !== "streaming") && !state.lastHostRunning) {
      stopLiveDurationTimer();
      return;
    }
    if (typeof document !== "undefined" && document.hidden) {
      return;
    }
    var e = state.els;
    var liveMs = readCurrentLiveDurationMs();
    var durText = formatLiveDurationCompact(liveMs);
    var popDurText = formatLiveDurationPopover(liveMs);
    setKVItem(e.durKV, durText, "已耗时 " + popDurText, false);
    setClassFlag(e.durKV.val, "is-live", true);
    if (e.mxDur && e.mxDur.turn) {
      setTraceCell(e.mxDur.turn, popDurText, "", "live", "已耗时 " + popDurText);
    } else {
      setTextIfChanged(e.durRow, popDurText);
    }
    var base = state.liveLatencyBase;
    if (base) {
      setTextIfChanged(e.foldSumLatency, formatFoldLatencySummary(base.hasTtft, base.ttftText, true, durText, base.hasTps, base.tpsText));
    }
  }

  function ensureLiveDurationTimer() {
    if (state.liveDurationTimer || state.unmounted) {
      return;
    }
    state.liveDurationTimer = setInterval(renderLiveDurationTick, 50);
  }

  function resetHUDToEmpty(convId) {
    stopLiveDurationTimer();
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    state.lastAppliedAt = 0;
    state.lastSubagentRenderKey = "";
    state.lastHostRunning = false;
    state.pendingRenderData = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
    renderMetrics({
      conversation_id: convId || "",
      source_kind: "empty",
      source_label: convId ? "同步中" : "新会话",
      context: null,
      performance: null,
      routing: null,
      subagents: null
    });
  }

  function scheduleRenderMetrics(data) {
    if (state.unmounted || !state.els || !data) {
      return;
    }
    state.pendingRenderData = data;
    if (state.rafId) {
      return;
    }
    var flush = function () {
      state.rafId = 0;
      state.rafFallback = false;
      if (state.unmounted || !state.pendingRenderData) {
        return;
      }
      var next = state.pendingRenderData;
      state.pendingRenderData = null;
      renderMetrics(next);
    };
    if (typeof window.requestAnimationFrame === "function") {
      state.rafFallback = false;
      state.rafId = window.requestAnimationFrame(flush);
    } else {
      state.rafFallback = true;
      state.rafId = setTimeout(flush, 16);
    }
  }

  function applyAlertStyle(node, status) {
    if (!node || !node.classList) {
      return;
    }
    node.classList.remove("is-live", "is-warn", "is-danger");
    if (status === "streaming") {
      node.classList.add("is-live");
    } else if (
      status === "context_overflow" ||
      status === "quota_exhausted" ||
      status === "rate_limited" ||
      status === "auth_error" ||
      status === "error"
    ) {
      node.classList.add("is-danger");
    } else if (
      status === "retrying" ||
      status === "service_unavailable" ||
      status === "network_error" ||
      status === "canceled"
    ) {
      node.classList.add("is-warn");
    }
  }

  var SOURCE_ORIGIN_LABELS = {
    "网关实时": true,
    "实时同步": true,
    "本地记录": true,
    "本地估算": true,
    "生成中": true
  };

  var TOP_ALERT_LABELS = {
    context_overflow: "上下文超限",
    quota_exhausted: "配额耗尽",
    rate_limited: "限流 (429)",
    auth_error: "鉴权失败",
    service_unavailable: "上游繁忙",
    network_error: "网络中断",
    canceled: "已取消",
    retrying: "重试中",
    error: "最近异常"
  };

  var RECOVERABLE_ALERT_STATUSES = {
    rate_limited: true,
    service_unavailable: true,
    network_error: true,
    canceled: true,
    retrying: true
  };

  function isVisibleHostNode(node) {
    if (!node || !node.isConnected) {
      return false;
    }
    try {
      if (typeof node.getBoundingClientRect === "function") {
        var rect = node.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) {
          return false;
        }
      }
      if (typeof window.getComputedStyle === "function") {
        var st = window.getComputedStyle(node);
        if (st && (st.display === "none" || st.visibility === "hidden" || (st.opacity !== "" && st.opacity !== undefined && Number(st.opacity) === 0))) {
          return false;
        }
      }
    } catch (_) {
      return false;
    }
    return true;
  }

  function isVividRedColor(cssColor) {
    if (!cssColor || typeof cssColor !== "string") {
      return false;
    }
    var m = cssColor.match(/rgba?\(\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)/i);
    if (m) {
      var r = Number(m[1]);
      var g = Number(m[2]);
      var b = Number(m[3]);
      return r >= 170 && g <= 105 && b <= 105 && (r - g) >= 70 && (r - b) >= 70;
    }
    var srgb = cssColor.match(/color\(\s*srgb\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (srgb) {
      var sr = Number(srgb[1]);
      var sg = Number(srgb[2]);
      var sb = Number(srgb[3]);
      return sr >= 0.65 && sg <= 0.42 && sb <= 0.42 && (sr - sg) >= 0.25 && (sr - sb) >= 0.25;
    }
    var oklch = cssColor.match(/oklch\(\s*([0-9.]+%?)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (oklch) {
      var chroma = Number(oklch[2]);
      var hue = Number(oklch[3]);
      return chroma >= 0.14 && ((hue >= 10 && hue <= 42) || hue >= 345);
    }
    return false;
  }

  function detectHostComposerRunning(footer) {
    try {
      var scope = footer || findComposerFooter();
      if (!scope) {
        return false;
      }
      var card = findComposerCard(scope) || scope;
      if (!card || typeof card.querySelectorAll !== "function") {
        return false;
      }
      var buttons = card.querySelectorAll('button, [role="button"]');
      for (var i = 0; i < buttons.length; i++) {
        var btn = buttons[i];
        if (!btn || (state.hudEl && state.hudEl.contains(btn)) || (state.topEl && state.topEl.contains(btn))) {
          continue;
        }
        if (btn.disabled) {
          continue;
        }
        var testId = (btn.getAttribute("data-testid") || "").toLowerCase();
        var tooltipId = (btn.getAttribute("data-tooltip-id") || "").toLowerCase();
        var aria = (btn.getAttribute("aria-label") || "").trim();
        var title = (btn.getAttribute("title") || "").trim();
        if (
          testId.indexOf("cancel") >= 0 ||
          testId.indexOf("stop") >= 0 ||
          testId.indexOf("terminate") >= 0 ||
          tooltipId.indexOf("cancel") >= 0 ||
          tooltipId.indexOf("stop") >= 0 ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(aria) ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(title)
        ) {
          if (isVisibleHostNode(btn)) {
            return true;
          }
        }
        if (typeof window.getComputedStyle === "function" && isVisibleHostNode(btn)) {
          var icons = btn.querySelectorAll("div, span, svg, rect, path");
          for (var j = 0; j < icons.length && j < 16; j++) {
            var ic = icons[j];
            if (!ic || typeof ic.getBoundingClientRect !== "function") {
              continue;
            }
            var r = ic.getBoundingClientRect();
            if (!r || r.width <= 0 || r.height <= 0 || r.width > 24 || r.height > 24) {
              continue;
            }
            var cs = window.getComputedStyle(ic);
            if (
              cs &&
              (isVividRedColor(cs.backgroundColor) ||
                isVividRedColor(cs.color) ||
                isVividRedColor(cs.fill) ||
                isVividRedColor(cs.stroke))
            ) {
              return true;
            }
          }
        }
      }
    } catch (_) {
      // 忽略宿主停止按钮探测异常
    }
    return false;
  }

  function resolveTopStatusDisplay(opts) {
    var status = opts.status || "";
    var srcLabel = opts.srcLabel || "";
    var activeSub = Math.max(0, numVal(opts.activeSubagentCount, 0));
    var hostRunning = Boolean(opts.hostRunning);
    var subLiveText = activeSub === 1 ? "子代理运行中" : (activeSub + " 代理并行");
    if (!opts.hasPerf) {
      if (activeSub > 0) {
        return {
          showChip: true,
          idle: false,
          isSubagentLive: true,
          isHostLive: false,
          topText: subLiveText,
          popBadge: subLiveText,
          title: subLiveText + "（当前主会话挂起等待协作结果）",
          routeFallback: srcLabel || subLiveText
        };
      }
      if (hostRunning) {
        return {
          showChip: true,
          idle: false,
          isSubagentLive: false,
          isHostLive: true,
          topText: "运行中",
          popBadge: "运行中",
          title: srcLabel ? ("运行中 · 来源 " + srcLabel) : "当前会话正在执行步骤",
          routeFallback: srcLabel || "运行中"
        };
      }
      if (!opts.hasCtx || opts.rootSrcKind === "empty") {
        var emptyLabel = srcLabel || "新会话";
        return { showChip: true, idle: false, isSubagentLive: false, isHostLive: false, topText: emptyLabel, popBadge: emptyLabel, title: "", routeFallback: emptyLabel };
      }
      return {
        showChip: true,
        idle: true,
        isSubagentLive: false,
        isHostLive: false,
        topText: "空闲中",
        popBadge: srcLabel || "空闲中",
        title: srcLabel ? ("空闲中 · 来源 " + srcLabel) : "空闲中",
        routeFallback: srcLabel || "空闲中"
      };
    }
    if (status === "streaming") {
      var liveLabel = opts.actionLabel || (srcLabel && !SOURCE_ORIGIN_LABELS[srcLabel] ? srcLabel : "生成回复");
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: liveLabel,
        popBadge: liveLabel,
        title: opts.errHint || (opts.actionTarget ? liveLabel + " · " + opts.actionTarget : liveLabel + "（进行中）"),
        routeFallback: liveLabel
      };
    }
    if (TOP_ALERT_LABELS[status]) {
      var alertLabel = TOP_ALERT_LABELS[status];
      var baseTitle = opts.errHint || alertLabel;
      if (RECOVERABLE_ALERT_STATUSES[status] && opts.hasCtx) {
        baseTitle += "（上下文安全，已保留上轮有效水位）";
      }
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: alertLabel,
        popBadge: alertLabel,
        title: baseTitle,
        routeFallback: alertLabel
      };
    }
    if (activeSub > 0) {
      return {
        showChip: true,
        idle: false,
        isSubagentLive: true,
        isHostLive: false,
        topText: subLiveText,
        popBadge: subLiveText,
        title: subLiveText + "（当前主会话挂起等待协作结果）",
        routeFallback: srcLabel || subLiveText
      };
    }
    if (hostRunning) {
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: true,
        topText: "运行中",
        popBadge: "运行中",
        title: srcLabel ? ("运行中 · 来源 " + srcLabel) : "当前会话正在执行步骤",
        routeFallback: srcLabel || "运行中"
      };
    }
    return {
      showChip: true,
      idle: true,
      isSubagentLive: false,
      isHostLive: false,
      topText: "空闲中",
      popBadge: srcLabel || "空闲中",
      title: opts.errHint || (srcLabel ? ("空闲中 · 来源 " + srcLabel) : "空闲中"),
      routeFallback: srcLabel || "空闲中"
    };
  }

  function compactSubagentTarget(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var slash = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    if (slash >= 0 && slash < s.length - 1) {
      return s.slice(slash + 1);
    }
    return s;
  }

  function formatSubagentElapsed(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "";
    }
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(1) + "s";
  }

  function renderSubagents(e, subData) {
    if (!e || !e.subagentTrigger) {
      return;
    }
    var items = subData && Array.isArray(subData.items) ? subData.items : [];
    var activeCount = subData ? Math.max(0, numVal(pick(subData, "active_count", "activeCount"), 0)) : 0;

    var activeItems = [];
    for (var i = 0; i < items.length; i++) {
      if (items[i] && items[i].status === "streaming") {
        activeItems.push(items[i]);
      }
    }

    // 仅在当前确实存在运行中子代理时显示；无活跃子代理时完全隐藏
    if (!subData || activeCount <= 0 || (items.length > 0 && activeItems.length === 0)) {
      setClassFlag(e.subagentTrigger, "is-hidden", true);
      setClassFlag(e.subagentTrigger, "is-live", false);
      if (e.subagentPop) {
        setClassFlag(e.subagentPop, "is-open", false);
      }
      if (state.lastSubagentRenderKey !== "") {
        state.lastSubagentRenderKey = "";
        while (e.subagentList.firstChild) {
          e.subagentList.removeChild(e.subagentList.firstChild);
        }
      }
      return;
    }

    setClassFlag(e.subagentTrigger, "is-hidden", false);
    setClassFlag(e.subagentTrigger, "is-live", true);

    var liveCount = activeItems.length > 0 ? activeItems.length : activeCount;
    var pillText = liveCount + " 个子代理";

    setClassFlag(e.subagentLiveDot, "is-hidden", false);
    setTextIfChanged(e.subagentCount, "");
    setClassFlag(e.subagentCount, "is-hidden", true);
    setTextIfChanged(e.subagentLabel, pillText);
    setTextIfChanged(e.subagentMeta, "");
    setClassFlag(e.subagentMeta, "is-hidden", true);
    e.subagentTrigger.title = liveCount + " 个子代理运行中，点击查看实时详情";

    var popBadgeText = liveCount + " 运行中";
    setTextIfChanged(e.subagentPopBadge, popBadgeText);
    setClassFlag(e.subagentPopBadge, "is-live", true);

    var sumTokens = numVal(pick(subData, "total_tokens", "totalTokens"), 0);
    var sumCost = numVal(pick(subData, "estimated_cost_usd", "estimatedCostUsd"), 0);
    if (sumTokens > 0 || sumCost > 0) {
      var footParts = [];
      if (sumTokens > 0) footParts.push(formatTokens(sumTokens) + " Tokens");
      if (sumCost > 0) footParts.push(formatCost(sumCost));
      setTextIfChanged(e.subagentFootVal, footParts.join(" · "));
      setClassFlag(e.subagentFoot, "is-hidden", false);
    } else {
      setClassFlag(e.subagentFoot, "is-hidden", true);
    }

    var renderParts = [popBadgeText];
    for (var k = 0; k < activeItems.length; k++) {
      var it = activeItems[k];
      if (!it) continue;
      var iDur = numVal(pick(it, "duration_ms", "durationMs"), 0);
      var iDurRound = iDur > 0 ? Math.floor(iDur / 100) : 0;
      renderParts.push([
        it.id || k,
        it.role || "",
        pick(it, "type_name", "typeName") || "",
        it.status || "",
        pick(it, "action_label", "actionLabel") || "",
        pick(it, "action_target", "actionTarget") || "",
        pick(it, "display_model", "displayModel", "model_id", "modelId") || "",
        numVal(pick(it, "tokens_per_second", "tokensPerSecond"), 0).toFixed(1),
        iDurRound,
        numVal(pick(it, "total_tokens", "totalTokens"), 0),
        numVal(pick(it, "estimated_cost_usd", "estimatedCostUsd"), 0).toFixed(4)
      ].join("|"));
    }
    var renderKey = renderParts.join(";");
    if (renderKey === state.lastSubagentRenderKey) {
      return;
    }
    state.lastSubagentRenderKey = renderKey;

    while (e.subagentList.firstChild) {
      e.subagentList.removeChild(e.subagentList.firstChild);
    }
    for (var m = 0; m < activeItems.length; m++) {
      var sub = activeItems[m];
      if (!sub) continue;
      var subStatus = String(sub.status || "done");
      var itemCls = "agy-studio-hud-sa-item";
      if (subStatus === "streaming") itemCls += " is-live";
      else if (subStatus === "error") itemCls += " is-error";
      else itemCls += " is-done";

      var card = el("div", itemCls);
      var topRow = el("div", "agy-studio-hud-sa-top");
      var nameWrap = el("div", "agy-studio-hud-sa-name-wrap");
      nameWrap.appendChild(el("span", "agy-studio-hud-sa-dot"));
      var roleName = String(pick(sub, "role", "id") || "子代理");
      var saNameEl = el("span", "agy-studio-hud-sa-name", roleName);
      saNameEl.title = roleName;
      nameWrap.appendChild(saNameEl);
      var kindName = String(pick(sub, "type_name", "typeName") || "").trim();
      if (kindName && kindName !== roleName) {
        nameWrap.appendChild(el("span", "agy-studio-hud-sa-kind", "· " + kindName));
      }

      var actionTxt = String(pick(sub, "action_label", "actionLabel") || (subStatus === "streaming" ? "运行中" : "待命 / 已完成"));
      var subTps = numVal(pick(sub, "tokens_per_second", "tokensPerSecond"), 0);
      var subDur = numVal(pick(sub, "duration_ms", "durationMs"), 0);
      if (subStatus === "streaming") {
        var liveStatParts = [actionTxt];
        if (subDur > 0) {
          liveStatParts.push(formatSubagentElapsed(subDur));
        }
        if (subTps > 0) {
          liveStatParts.push((subTps >= 100 ? Math.round(subTps) : subTps.toFixed(1)) + " t/s");
        }
        actionTxt = liveStatParts.join(" · ");
      }
      topRow.appendChild(nameWrap);
      topRow.appendChild(el("span", "agy-studio-hud-sa-state", actionTxt));
      card.appendChild(topRow);

      var subModel = String(pick(sub, "display_model", "displayModel", "model_id", "modelId") || "").trim();
      var subTarget = compactSubagentTarget(pick(sub, "action_target", "actionTarget"));
      var leftSubParts = [];
      if (subModel) leftSubParts.push(subModel);
      if (subTarget) leftSubParts.push(subTarget);
      var subTok = numVal(pick(sub, "total_tokens", "totalTokens"), 0);
      var subCost = numVal(pick(sub, "estimated_cost_usd", "estimatedCostUsd"), 0);
      var statParts = [];
      if (subTok > 0) statParts.push(formatTokens(subTok));
      if (subCost > 0) statParts.push(formatCost(subCost));

      if (leftSubParts.length > 0 || statParts.length > 0) {
        var subRow = el("div", "agy-studio-hud-sa-sub");
        subRow.appendChild(el("span", "agy-studio-hud-sa-model", leftSubParts.join(" · ") || sub.id || ""));
        subRow.appendChild(el("span", "agy-studio-hud-sa-stats", statParts.join(" · ")));
        card.appendChild(subRow);
      }

      e.subagentList.appendChild(card);
    }
  }

  function applyTopStatusDisplay(e, disp, alertStatus, popTitle, originText) {
    setClassFlag(e.topSourceChip, "is-hidden", !disp.showChip);
    setClassFlag(e.topSourceChip, "is-idle", Boolean(disp.idle));
    setTextIfChanged(e.topSourceText, disp.topText);
    e.topSourceChip.title = disp.title;
    applyAlertStyle(e.topSourceChip, disp.showChip ? alertStatus : "");
    applyAlertStyle(e.foldBtn, alertStatus);
    var originLabel = String(originText || "").trim() || disp.popBadge || "新会话";
    if (e.perfOriginBadge) {
      setTextIfChanged(e.perfOriginBadge, originLabel);
      setClassFlag(e.perfOriginBadge, "is-hidden", !originLabel);
      e.perfOriginBadge.title = popTitle || originLabel;
    }
    var showRightBadge = Boolean(alertStatus && disp.popBadge && disp.popBadge !== originLabel);
    if (e.perfOriginBadge) {
      applyAlertStyle(e.perfOriginBadge, !showRightBadge ? alertStatus : "");
    }
    setTextIfChanged(e.perfScopeBadge, showRightBadge ? disp.popBadge : "");
    setClassFlag(e.perfScopeBadge, "is-hidden", !showRightBadge);
    e.perfScopeBadge.title = popTitle || "";
    applyAlertStyle(e.perfScopeBadge, showRightBadge ? alertStatus : "");
  }

  function renderMetrics(data) {
    if (!state.els || !data) {
      return;
    }
    var e = state.els;
    var ctxData = pick(data, "context", "breakdown");
    var perfData = pick(data, "performance", "metrics");
    var rootSrcKind = pick(data, "source_kind", "sourceKind") || "";
    var rootSrcLabel = pick(data, "source_label", "sourceLabel") || "";
    if (Object.prototype.hasOwnProperty.call(data, "optimize_model") || Object.prototype.hasOwnProperty.call(data, "optimizeModel")) {
      state.optimizeModelName = String(pick(data, "optimize_model", "optimizeModel") || "").trim();
    }
    if (!state.optimizing && e.optBtn && !e.optBtn.classList.contains("is-success") && !e.optBtn.classList.contains("is-error")) {
      syncOptimizeTooltip("idle");
    }

    // 1. 渲染底部上下文窗口环与比例摘要（已用/上限合并于底部圆环旁）
    var hasCtx = Boolean(ctxData && typeof ctxData === "object" && rootSrcKind !== "empty");
    if (!hasCtx) {
      e.ringFill.style.strokeDashoffset = e.circumference.toFixed(2);
      e.ringFill.style.stroke = "var(--hud-ok)";
      setTextIfChanged(e.pctLabel, "--%");
      setTextIfChanged(e.capLabel, "");
      setClassFlag(e.capSep, "is-hidden", true);
      setClassFlag(e.capLabel, "is-hidden", true);
      e.ctxBarFill.style.width = "0%";
      e.ctxBarFill.style.backgroundColor = "var(--hud-ok)";
      e.ctxBarThreshold.style.display = "none";
      setTextIfChanged(e.ctxPopPct, "--%");
      e.ctxPopPct.style.color = "";
      setTextIfChanged(e.ctxModelBadge, "");
      setClassFlag(e.ctxModelBadge, "is-hidden", true);
      setTextIfChanged(e.ctxSourceBadge, rootSrcLabel || "新会话");
      applyAlertStyle(e.ctxSourceBadge, "");
      setTextIfChanged(e.usedStat, "-");
      setTextIfChanged(e.limitStat, "-");
      setTextIfChanged(e.remStat, "-");
      for (var h = 0; h < e.ctxRowItems.length; h++) {
        setRowItem(e.ctxRowItems[h], false);
      }
    } else {
      var used = numVal(pick(ctxData, "used_tokens", "usedTokens", "total_tokens", "totalTokens", "estimated_tokens", "estimatedTokens"), 0);
      var limit = numVal(pick(ctxData, "limit_tokens", "limitTokens", "max_tokens", "maxTokens", "budget_tokens", "budgetTokens"), 0);
      var compThreshold = numVal(pick(ctxData, "compression_threshold", "compressionThreshold"), 0);
      var remaining = pick(ctxData, "remaining_tokens", "remainingTokens");
      if (remaining === undefined && limit > 0) {
        remaining = Math.max(0, limit - used);
      }
      var pct = pick(ctxData, "used_percent", "usedPercent", "percent");
      if (pct === undefined) {
        pct = limit > 0 ? (used / limit) * 100 : 0;
      }
      pct = Math.max(0, Math.min(100, numVal(pct, 0)));

      var earlyPerfStatus = perfData ? (pick(perfData, "status") || "") : "";
      var color = "var(--hud-ok)";
      if (earlyPerfStatus === "context_overflow" || pct >= 95) {
        color = "var(--hud-danger)";
      } else if ((compThreshold > 0 && used >= compThreshold) || pct >= 80) {
        color = "var(--hud-warn)";
      }

      var offset = e.circumference * (1 - pct / 100);
      e.ringFill.style.strokeDashoffset = offset.toFixed(2);
      e.ringFill.style.stroke = color;
      var pctDisplay = (pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)) + "%";
      setTextIfChanged(e.pctLabel, pctDisplay);

      var ctxModel = pick(ctxData, "model_id", "modelId", "model") || "";
      var ctxSrcLabel = pick(ctxData, "source_label", "sourceLabel") || rootSrcLabel || "已绑定";
      var ctxSummary = limit > 0 ? formatTokens(used) + "/" + formatTokens(limit) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.capLabel, ctxSummary);
      setClassFlag(e.capSep, "is-hidden", !ctxSummary);
      setClassFlag(e.capLabel, "is-hidden", !ctxSummary);

      e.ctxBarFill.style.width = pct.toFixed(1) + "%";
      e.ctxBarFill.style.backgroundColor = color;
      setTextIfChanged(e.ctxPopPct, pctDisplay);
      e.ctxPopPct.style.color = color === "var(--hud-ok)" ? "" : color;

      if (limit > 0 && compThreshold > 0 && compThreshold < limit) {
        e.ctxBarThreshold.style.left = Math.min(99, Math.max(1, (compThreshold / limit) * 100)).toFixed(1) + "%";
        e.ctxBarThreshold.style.display = "block";
        e.ctxBarThreshold.title = "压缩阈值 " + formatTokens(compThreshold);
      } else {
        e.ctxBarThreshold.style.display = "none";
      }

      setTextIfChanged(e.ctxModelBadge, ctxModel);
      setClassFlag(e.ctxModelBadge, "is-hidden", !ctxModel);
      e.ctxModelBadge.title = ctxModel;
      setTextIfChanged(e.ctxSourceBadge, ctxSrcLabel);
      applyAlertStyle(e.ctxSourceBadge, perfData && pick(perfData, "status") === "streaming" ? "streaming" : "");
      setTextIfChanged(e.usedStat, used > 0 ? formatTokens(used) : "-");
      setTextIfChanged(e.limitStat, limit > 0 ? formatTokens(limit) : "-");
      setTextIfChanged(e.remStat, remaining !== undefined && limit > 0 ? formatTokens(remaining) : "-");

      var breakdownKind = pick(ctxData, "breakdown_kind", "breakdownKind") || "";
      var items = e.ctxRowItems;
      if (breakdownKind === "gateway_5") {
        setRowItem(items[0], true, "System", "#5b82b8", formatTokens(numVal(pick(ctxData, "system_prompt_tokens", "systemPromptTokens"), 0)));
        setRowItem(items[1], true, "Tools", "#3a8e7a", formatTokens(numVal(pick(ctxData, "tools_tokens", "toolsTokens"), 0)));
        setRowItem(items[2], true, "MCP", "#7f76b3", formatTokens(numVal(pick(ctxData, "mcp_tokens", "mcpTokens"), 0)));
        setRowItem(items[3], true, "Skills", "#b38246", formatTokens(numVal(pick(ctxData, "skills_tokens", "skillsTokens"), 0)));
        setRowItem(items[4], true, "Messages", "#4f9478", formatTokens(numVal(pick(ctxData, "messages_tokens", "messagesTokens"), 0)));
        setRowItem(items[5], false);
      } else if (breakdownKind === "conversation_6") {
        var uTok = numVal(pick(ctxData, "user_tokens", "userTokens"), 0);
        var aTok = numVal(pick(ctxData, "assistant_tokens", "assistantTokens"), 0);
        var thTok = numVal(pick(ctxData, "thinking_tokens", "thinkingTokens"), 0);
        var tlTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens", "tool_tokens", "toolTokens"), 0);
        var sTok = numVal(pick(ctxData, "summaries_tokens", "summariesTokens"), 0);
        var attTok = numVal(pick(ctxData, "attachments_tokens", "attachmentsTokens", "attachment_tokens", "attachmentTokens"), 0);
        var attCnt = numVal(pick(ctxData, "attachment_count", "attachmentCount", "attachments_count", "attachmentsCount"), 0);
        setRowItem(items[0], true, "User", "#5b82b8", formatTokens(uTok));
        setRowItem(items[1], true, "Assistant", "#7f76b3", formatTokens(aTok));
        setRowItem(items[2], true, "Thinking", "#b38246", formatTokens(thTok));
        setRowItem(items[3], true, "Tools", "#3a8e7a", formatTokens(tlTok));
        setRowItem(items[4], true, "Summaries", "#7e8b9c", formatTokens(sTok));
        setRowItem(items[5], true, "Attachments", "#b36f7b", attCnt > 0 ? attCnt + " 个 (" + formatTokens(attTok) + ")" : formatTokens(attTok));
      } else {
        var stepsCount = numVal(pick(ctxData, "steps_count", "stepsCount"), 0);
        var pCacheRead = perfData ? numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0) : 0;
        var pInTotal = perfData ? numVal(pick(perfData, "input_tokens", "inputTokens"), 0) + pCacheRead + numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0) : used;
        var pOutTok = perfData ? numVal(pick(perfData, "output_tokens", "outputTokens"), 0) : 0;
        var pHitPctText = pInTotal > 0 && pCacheRead > 0 ? formatTokens(pCacheRead) + " (" + Math.round((pCacheRead / pInTotal) * 100) + "%)" : formatTokens(pCacheRead);
        setRowItem(items[0], used > 0, "输入水位", "#5b82b8", formatTokens(used));
        setRowItem(items[1], pCacheRead > 0, "缓存命中", "#4f9478", pHitPctText);
        setRowItem(items[2], pOutTok > 0, "本轮输出", "#7f76b3", formatTokens(pOutTok));
        setRowItem(items[3], stepsCount > 0, "交互轮次", "#3a8e7a", stepsCount + " 轮");
        setRowItem(items[4], compThreshold > 0, "压缩阈值", "#b38246", formatTokens(compThreshold));
        setRowItem(items[5], false);
      }
    }

  function renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, rootSrcLabel, quotaBadge) {
    var routing = data ? pick(data, "routing") : null;
    var ctxModelFallback = ctxData ? String(pick(ctxData, "model_id", "modelId", "model") || "").trim() : "";
    var hasRouteData = Boolean(
      rootSrcKind !== "empty" &&
      ((routing && typeof routing === "object") || (perfData && typeof perfData === "object") || ctxModelFallback !== "")
    );
    if (!hasRouteData) {
      setTextIfChanged(e.strategyTag, "");
      e.strategyTag.title = "";
      e.strategyTag.classList.remove("is-relay", "is-muted");
      setClassFlag(e.strategyTag, "is-hidden", true);
      setClassFlag(e.relayMark, "is-hidden", true);
      setTextIfChanged(e.accountName, "");
      setClassFlag(e.accountName, "is-hidden", true);
      setTextIfChanged(e.quotaPill, "");
      setClassFlag(e.quotaPill, "is-hidden", true);
      e.accountPill.title = "";
      setClassFlag(e.accountPill, "is-hidden", true);
      setClassFlag(e.modelArrow, "is-hidden", true);
      setTextIfChanged(e.modelChip, "");
      e.modelChip.title = "";
      setClassFlag(e.modelChip, "is-hidden", true);
      setClassFlag(e.hopBox, "is-hidden", true);
      setClassFlag(e.hopQuotaNode, "is-hidden", true);
      setClassFlag(e.pipeSub, "is-hidden", true);
      setClassFlag(e.pipeShortReason, "is-hidden", true);
      setClassFlag(e.hopReason, "is-hidden", true);
      setClassFlag(e.modelChainBox, "is-hidden", true);
      setClassFlag(e.foldRouteTop, "is-hidden", true);
      setTextIfChanged(e.foldRouteStrat, "");
      setTextIfChanged(e.foldRouteAcc, "");
      setTextIfChanged(e.foldRouteQuota, "");
      setTextIfChanged(e.foldRouteModel, "");
      setClassFlag(e.foldRouteModel, "is-hidden", true);
      setTextIfChanged(e.foldRouteEmpty, "-");
      setClassFlag(e.foldRouteEmpty, "is-hidden", false);
      return;
    }

    var rawStratLabel = routing ? String(pick(routing, "strategy_label", "strategyLabel") || "").trim() : "";
    var stratKey = routing ? String(pick(routing, "strategy") || "").trim().toUpperCase() : "";
    var stratLabel = (stratKey === "DIRECT_BYPASS" || rawStratLabel === "未经网关") ? "" : rawStratLabel;
    var isRelayed = Boolean(routing && pick(routing, "is_relayed", "isRelayed"));
    var retryCount = routing ? numVal(pick(routing, "retry_count", "retryCount"), 0) : 0;
    var accEmail = routing ? String(pick(routing, "account_email", "accountEmail") || "").trim() : "";
    var hostEmail = routing ? String(pick(routing, "host_account_email", "hostAccountEmail") || "").trim() : "";
    var provider = routing ? String(pick(routing, "provider_name", "providerName") || "").trim() : "";
    var reqModel = routing ? String(pick(routing, "requested_model_id", "requestedModelId") || "").trim() : "";
    var runModel = routing ? String(pick(routing, "runtime_model_id", "runtimeModelId") || "").trim() : "";
    var upModel = routing ? String(pick(routing, "upstream_model_id", "upstreamModelId") || "").trim() : "";
    var respModel = routing ? String(pick(routing, "response_model_id", "responseModelId") || "").trim() : "";
    var displayModel = routing ? String(pick(routing, "display_model", "displayModel") || "").trim() : "";
    if (!displayModel) {
      displayModel = stripModelPrefixFE(
        (perfData && pick(perfData, "model_id", "modelId")) ||
        ctxModelFallback ||
        ""
      );
    }
    var rawDecisionReason = routing ? String(pick(routing, "decision_reason", "decisionReason") || "").trim() : "";
    var decisionReason = rawDecisionReason.indexOf("未经过 Studio 代理网关") >= 0 ? "" : rawDecisionReason;
    var routingQuota = routing ? String(pick(routing, "quota_badge", "quotaBadge") || "").trim() : "";
    var quotaText = routingQuota || quotaBadge || "";
    var carrierText = accEmail || provider || hostEmail || "";

    setTextIfChanged(e.strategyTag, stratLabel);
    setClassFlag(e.strategyTag, "is-hidden", !stratLabel);
    e.strategyTag.classList.remove("is-relay", "is-muted");
    if (isRelayed || retryCount > 0) {
      e.strategyTag.classList.add("is-relay");
    } else if (stratLabel === "官方直连") {
      e.strategyTag.classList.add("is-muted");
    }
    e.strategyTag.title = decisionReason || stratLabel;

    setClassFlag(e.relayMark, "is-hidden", !(isRelayed && carrierText));
    setTextIfChanged(e.accountName, carrierText);
    setClassFlag(e.accountName, "is-hidden", !carrierText);
    setTextIfChanged(e.quotaPill, quotaText);
    setClassFlag(e.quotaPill, "is-hidden", !quotaText);
    setClassFlag(e.accountPill, "is-hidden", !(carrierText || quotaText));
    if (isRelayed && hostEmail && accEmail && hostEmail !== accEmail) {
      e.accountPill.title = "宿主账号 " + hostEmail + " ⇄ 实际承接 " + accEmail + (quotaText ? " · " + quotaText : "");
    } else {
      e.accountPill.title = [carrierText, quotaText ? ("可用额度 " + quotaText) : ""].filter(Boolean).join(" · ");
    }

    setTextIfChanged(e.modelChip, displayModel);
    setClassFlag(e.modelChip, "is-hidden", !displayModel);
    e.modelChip.title = upModel ? ("上游实际模型: " + upModel) : displayModel;
    setClassFlag(e.modelArrow, "is-hidden", !(displayModel && (stratLabel || carrierText || quotaText)));

    var hopStrat = stratLabel;
    var showReq = Boolean(reqModel);
    var showRun = Boolean(runModel && runModel !== reqModel && runModel !== upModel);
    var showUp = Boolean(upModel);
    var showResp = Boolean(respModel && respModel !== upModel);
    var hasModelRemap = Boolean(showRun || (showReq && showUp && reqModel !== upModel));
    var conciseReason = formatConciseDecisionReason(decisionReason, carrierText);
    var compactModelText = "";
    if (!hasModelRemap) {
      var baseModelName = upModel || reqModel || displayModel;
      if (baseModelName && showResp) {
        compactModelText = baseModelName + " → " + respModel;
      } else if (baseModelName) {
        compactModelText = baseModelName;
      }
    }
    var modelTitleParts = [];
    if (reqModel) modelTitleParts.push("请求 " + reqModel);
    if (showRun) modelTitleParts.push("变体 " + runModel);
    if (upModel && upModel !== reqModel) modelTitleParts.push("上游 " + upModel);
    if (showResp) modelTitleParts.push("响应 " + respModel);
    var modelFullTitle = modelTitleParts.join(" · ") || compactModelText;

    setTextIfChanged(e.hopStratNode, hopStrat);
    setClassFlag(e.hopStratNode, "is-hidden", !hopStrat);
    setClassFlag(e.hopStratNode, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.hopStratNode, "is-warn", retryCount > 0);
    setTextIfChanged(e.hopAccNode, carrierText);
    e.hopAccNode.title = carrierText || "";
    setClassFlag(e.hopAccNode, "is-hidden", !carrierText);
    setTextIfChanged(e.hopQuotaNode, quotaText);
    setClassFlag(e.hopQuotaNode, "is-hidden", !quotaText);
    setClassFlag(e.pipeRow, "is-hidden", !(hopStrat || carrierText || quotaText));

    var inlineShortReason = Boolean(conciseReason && conciseReason.length <= 14 && compactModelText && !hasModelRemap);
    setTextIfChanged(e.pipeShortReason, inlineShortReason ? (conciseReason + " ·") : "");
    setClassFlag(e.pipeShortReason, "is-hidden", !inlineShortReason);
    setTextIfChanged(e.hopModelNode, compactModelText);
    e.hopModelNode.title = modelFullTitle;
    setClassFlag(e.hopModelNode, "is-hidden", !compactModelText);
    setClassFlag(e.pipeSub, "is-hidden", !(compactModelText || inlineShortReason));

    var standaloneReason = inlineShortReason ? "" : conciseReason;
    setTextIfChanged(e.hopReason, standaloneReason);
    setClassFlag(e.hopReason, "is-hidden", !standaloneReason);
    setClassFlag(e.hopBox, "is-hidden", !(hopStrat || carrierText || quotaText || compactModelText || conciseReason || hasModelRemap));

    setModelChainRow(e.mcReqRow, hasModelRemap && showReq, reqModel);
    setModelChainRow(e.mcRunRow, hasModelRemap && showRun, runModel);
    setModelChainRow(e.mcUpRow, hasModelRemap && showUp, upModel);
    setModelChainRow(e.mcRespRow, hasModelRemap && showResp, respModel);
    setClassFlag(e.modelChainBox, "is-hidden", !hasModelRemap);

    setTextIfChanged(e.foldRouteStrat, stratLabel);
    setClassFlag(e.foldRouteStrat, "is-hidden", !stratLabel);
    setClassFlag(e.foldRouteStrat, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.foldRouteStrat, "is-warn", retryCount > 0);
    setTextIfChanged(e.foldRouteAcc, carrierText);
    setClassFlag(e.foldRouteAcc, "is-hidden", !carrierText);
    setTextIfChanged(e.foldRouteQuota, quotaText);
    setClassFlag(e.foldRouteQuota, "is-hidden", !quotaText);
    var hasFoldTop = Boolean(stratLabel || carrierText || quotaText);
    setClassFlag(e.foldRouteTop, "is-hidden", !hasFoldTop);
    setTextIfChanged(e.foldRouteModel, displayModel);
    e.foldRouteModel.title = modelFullTitle || displayModel || "";
    setClassFlag(e.foldRouteModel, "is-hidden", !displayModel);
    var hasFoldAny = Boolean(hasFoldTop || displayModel);
    setTextIfChanged(e.foldRouteEmpty, hasFoldAny ? "" : "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", hasFoldAny);
  }

    // 2. 渲染顶部外槽顶眉（全链路调度身份链 + 所属子代理 + 纯数字遥测轨）与折叠摘要
    var subagentsData = pick(data, "subagents");
    var activeSubCount = subagentsData ? Math.max(0, numVal(pick(subagentsData, "active_count", "activeCount"), 0)) : 0;
    var hostRunning = detectHostComposerRunning(state.observedFooter || findComposerFooter());
    state.lastHostRunning = hostRunning;
    var hasPerf = Boolean(perfData && typeof perfData === "object" && rootSrcKind !== "empty");
    if (!hasPerf) {
      stopLiveDurationTimer();
      state.liveTimerAnchor = null;
      state.liveLatencyBase = null;
      var emptyHasSubLive = activeSubCount > 0 || hostRunning;
      setClassFlag(e.hud, "is-streaming", emptyHasSubLive);
      setClassFlag(e.hud, "is-empty", !hasCtx && !emptyHasSubLive);
      setClassFlag(e.top, "is-streaming", emptyHasSubLive);
      setClassFlag(e.top, "is-empty", !hasCtx && !emptyHasSubLive);
      var emptyStatus = resolveTopStatusDisplay({
        hasPerf: false,
        hasCtx: hasCtx,
        rootSrcKind: rootSrcKind,
        srcLabel: rootSrcLabel,
        activeSubagentCount: activeSubCount,
        hostRunning: hostRunning
      });
      applyTopStatusDisplay(e, emptyStatus, (emptyStatus.isSubagentLive || emptyStatus.isHostLive) ? "streaming" : "", emptyStatus.title, rootSrcLabel || emptyStatus.popBadge);
      renderRoutingTelemetry(e, data, null, ctxData, rootSrcKind, emptyStatus.routeFallback, "");
      renderSubagents(e, subagentsData);

      var subOnlyTokens = subagentsData ? numVal(pick(subagentsData, "total_tokens", "totalTokens"), 0) : 0;
      var subOnlyCost = subagentsData ? numVal(pick(subagentsData, "estimated_cost_usd", "estimatedCostUsd"), 0) : 0;

      setKVItem(e.inKV, "-", "", true);
      setKVItem(e.outKV, "-", "", true);
      setClassFlag(e.outKV.val, "is-live", false);
      setKVItem(e.cacheKV, "-", "", true);
      setKVItem(e.ttftKV, "-", "", true);
      setKVItem(e.durKV, "-", "", true);
      setClassFlag(e.durKV.val, "is-live", false);
      setKVItem(e.tpsKV, "-", "", true);
      setClassFlag(e.tpsKV.val, "is-live", false);
      setKVItem(e.usageKV, subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-", subOnlyTokens > 0 ? ("子代理累计消耗 " + formatTokens(subOnlyTokens) + " Tokens") : "", subOnlyTokens <= 0);
      setKVItem(e.costKV, subOnlyCost > 0 ? formatCost(subOnlyCost) : "-", subOnlyCost > 0 ? ("子代理累计费用 " + formatCost(subOnlyCost)) : "", subOnlyCost <= 0);

      setTextIfChanged(e.foldSumIO, "-");
      setTextIfChanged(e.foldSumCache, "-");
      setTextIfChanged(e.foldSumLatency, "-");
      var subFoldParts = [];
      if (subOnlyTokens > 0) subFoldParts.push(formatTokens(subOnlyTokens));
      if (subOnlyCost > 0) subFoldParts.push(formatCost(subOnlyCost));
      setTextIfChanged(e.foldSumUsage, subFoldParts.length > 0 ? subFoldParts.join(" · ") : "-");

      setTraceCell(e.mxInput.turn, "-", "", "", "");
      setTraceCell(e.mxInput.sess, "-", "", "", "");
      setTraceCell(e.mxCache.turn, "-", "", "", "");
      setTraceCell(e.mxCache.sess, "-", "", "", "");
      setTraceCell(e.mxOutput.turn, "-", "", "", "");
      setTraceCell(e.mxOutput.sess, "-", "", "", "");
      setTraceCell(e.mxTtft.turn, "-", "", "", "");
      setTraceCell(e.mxTtft.sess, "-", "", "", "");
      setTraceCell(e.mxDur.turn, "-", "", "", "");
      setTraceCell(e.mxDur.sess, "-", "", "", "");
      setTraceCell(e.mxTps.turn, "-", "", "", "");
      setTraceCell(e.mxTps.sess, "-", "", "", "");
      var noPerfSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
      var noPerfText = noPerfSteps > 0 ? (noPerfSteps + " 轮对话") : "";
      setTextIfChanged(e.stepsTail, noPerfText);
      setClassFlag(e.stepsTail, "is-hidden", !noPerfText);
      e.stepsTail.title = noPerfSteps > 0 ? ("当前会话共发起 " + noPerfSteps + " 轮对话") : "";
      var subHeroUsage = subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-";
      setTextIfChanged(e.popTotalUsage, subHeroUsage);
      setClassFlag(e.popTotalUsage, "is-muted", subHeroUsage === "-");
      setTextIfChanged(e.heroUsageSub, noPerfText || "-");
      var subHeroCost = subOnlyCost > 0 ? formatCost(subOnlyCost) : "-";
      setTextIfChanged(e.heroSessCost, subHeroCost);
      setClassFlag(e.heroSessCost, "is-muted", subHeroCost === "-");
      setTextIfChanged(e.heroTurnCostSub, "本轮 -");
      return;
    }

    var ttft = pick(perfData, "first_token_ms", "firstTokenMs", "ttft_ms", "ttftMs");
    var ttftFallback = Boolean(pick(perfData, "first_token_fallback_used", "firstTokenFallbackUsed"));
    var tps = pick(perfData, "tokens_per_second", "tokensPerSecond", "tps");
    var tpsFallback = Boolean(pick(perfData, "tps_fallback_used", "tpsFallbackUsed"));
    var dur = pick(perfData, "duration_ms", "durationMs", "latency_ms", "latencyMs");
    var durFallback = Boolean(pick(perfData, "duration_fallback_used", "durationFallbackUsed"));
    var inTok = numVal(pick(perfData, "input_tokens", "inputTokens"), 0);
    var outTok = numVal(pick(perfData, "output_tokens", "outputTokens"), 0);
    var cacheRead = numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0);
    var cacheWrite = numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0);
    var reasTok = numVal(pick(perfData, "reasoning_tokens", "reasoningTokens"), 0);
    var estCost = pick(perfData, "estimated_cost_usd", "estimatedCostUsd", "cost_usd", "costUsd");
    var sessCost = pick(perfData, "session_cost_usd", "sessionCostUsd");
    var sessTokens = numVal(pick(perfData, "session_total_tokens", "sessionTotalTokens"), 0);
    var quotaBadge = String(pick(perfData, "quota_badge", "quotaBadge") || "").trim();
    var perfStatus = pick(perfData, "status") || "ok";
    var errHint = pick(perfData, "error_hint", "errorHint") || "";
    var perfSrcLabel = pick(perfData, "source_label", "sourceLabel") || rootSrcLabel || "当前会话";
    var perfActionLabel = String(pick(perfData, "action_label", "actionLabel") || "").trim();
    var perfActionTarget = String(pick(perfData, "action_target", "actionTarget") || "").trim();

    var tpsValid = tps !== undefined && numVal(tps, 0) > 0;
    var ttftValid = ttft !== undefined && numVal(ttft, 0) > 0;
    var durValid = dur !== undefined && numVal(dur, 0) > 0;
    var tpsNum = numVal(tps, 0);
    var ttftNum = numVal(ttft, 0);
    var durNum = numVal(dur, 0);

    var isStreaming = perfStatus === "streaming";
    if (isStreaming && ttftFallback) {
      ttftValid = false;
      ttftFallback = false;
    }
    var hasAnyLive = isStreaming || activeSubCount > 0 || (hostRunning && !TOP_ALERT_LABELS[perfStatus]);
    setClassFlag(e.hud, "is-streaming", hasAnyLive);
    setClassFlag(e.hud, "is-empty", false);
    setClassFlag(e.top, "is-streaming", hasAnyLive);
    setClassFlag(e.top, "is-empty", false);

    var liveStatus = resolveTopStatusDisplay({
      hasPerf: true,
      hasCtx: hasCtx,
      rootSrcKind: rootSrcKind,
      status: perfStatus,
      srcLabel: perfSrcLabel,
      actionLabel: perfActionLabel,
      actionTarget: perfActionTarget,
      errHint: errHint,
      activeSubagentCount: activeSubCount,
      hostRunning: hostRunning
    });
    var chipAlertStatus = isStreaming ? perfStatus : ((liveStatus.isSubagentLive || liveStatus.isHostLive) ? "streaming" : perfStatus);
    applyTopStatusDisplay(
      e,
      liveStatus,
      chipAlertStatus,
      errHint || (isStreaming && perfActionTarget ? liveStatus.topText + " · " + perfActionTarget : liveStatus.title),
      perfSrcLabel || rootSrcLabel
    );

    var promptTotal = inTok + cacheRead + cacheWrite;
    var inTitle = promptTotal > 0 ? ("未缓存 " + formatTokens(inTok) + " · 缓存读取 " + formatTokens(cacheRead) + " · 缓存写入 " + formatTokens(cacheWrite)) : "";
    setKVItem(e.inKV, promptTotal > 0 ? formatTokens(promptTotal) : "-", inTitle, promptTotal <= 0);

    var outTitle = reasTok > 0 ? ("含思考 " + formatTokens(reasTok)) : "";
    setKVItem(e.outKV, outTok > 0 ? formatTokens(outTok) : "-", outTitle, outTok <= 0);
    setClassFlag(e.outKV.val, "is-live", isStreaming && outTok > 0);

    var cacheSumText = "-";
    var cacheTip = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var hitRate = Math.round((cacheRead / promptTotal) * 100);
      cacheTip = "命中 " + formatTokens(cacheRead) + (cacheWrite > 0 ? " / 写入 " + formatTokens(cacheWrite) : "");
      cacheSumText = hitRate + "%·" + formatTokens(cacheRead);
      setKVItem(e.cacheKV, cacheSumText, cacheTip, false);
    } else if (cacheWrite > 0) {
      var writeText = "写 " + formatTokens(cacheWrite);
      cacheTip = "本轮写入缓存 " + formatTokens(cacheWrite);
      cacheSumText = writeText;
      setKVItem(e.cacheKV, writeText, cacheTip, false);
    } else {
      setKVItem(e.cacheKV, "-", "", true);
    }

    var ttftText = ttftValid ? (ttftFallback ? "~" : "") + formatCompactLatency(ttftNum) : "-";
    var tpsText = tpsValid ? (tpsFallback ? "~" : "") + (tpsNum >= 100 ? Math.round(tpsNum) : tpsNum.toFixed(1)) + " t/s" : "-";
    setKVItem(e.ttftKV, ttftText, ttftValid ? ((ttftFallback ? "当前会话平均首字延迟 " : "首字延迟 ") + formatDurationMs(ttftNum)) : "", !ttftValid);
    setKVItem(e.tpsKV, tpsText, tpsValid ? ((tpsFallback ? "当前步暂无数据，显示会话平均速率 " : "输出速率 ") + tpsNum.toFixed(1) + " tok/s") : "", !tpsValid);
    setClassFlag(e.tpsKV.val, "is-live", isStreaming && tpsValid && !tpsFallback);

    var durText = "-";
    var durRowText = "-";
    if (isStreaming || liveStatus.isHostLive) {
      syncLiveDurationAnchor(isStreaming ? perfData : null, isStreaming ? Math.max(0, durNum) : 0);
      var liveDurMs = readCurrentLiveDurationMs();
      durValid = true;
      durFallback = false;
      durText = formatLiveDurationCompact(liveDurMs);
      durRowText = formatLiveDurationPopover(liveDurMs);
      setKVItem(e.durKV, durText, "已耗时 " + durRowText, false);
      setClassFlag(e.durKV.val, "is-live", true);
      state.liveLatencyBase = {
        hasTtft: ttftValid,
        ttftText: ttftText,
        hasTps: tpsValid,
        tpsText: tpsText
      };
      ensureLiveDurationTimer();
    } else {
      stopLiveDurationTimer();
      state.liveTimerAnchor = null;
      state.liveLatencyBase = null;
      durText = durValid ? (durFallback ? "~" : "") + formatCompactLatency(durNum) : "-";
      durRowText = durValid ? formatDurationMs(durNum) + (durFallback ? " (会话均值)" : "") : "-";
      setKVItem(e.durKV, durText, durValid ? ((durFallback ? "当前会话平均耗时 " : "总耗时 ") + formatDurationMs(durNum)) : "", !durValid);
      setClassFlag(e.durKV.val, "is-live", false);
    }

    var displayUsage = sessTokens > 0 ? sessTokens : (promptTotal + outTok);
    var usageTip = sessTokens > 0 ? ("本会话累计消耗 " + formatTokens(sessTokens) + " Tokens") : (displayUsage > 0 ? "本轮实时 Tokens" : "");
    var usageDisplay = displayUsage > 0 ? formatTokens(displayUsage) : "-";
    setKVItem(e.usageKV, usageDisplay, usageTip, displayUsage <= 0);

    var estCostNum = estCost !== undefined ? numVal(estCost, 0) : 0;
    var sessCostNum = sessCost !== undefined ? numVal(sessCost, 0) : 0;
    var costDisplay = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    var costTip = (estCostNum > 0 ? "本轮 " + formatCost(estCostNum) : "") + (estCostNum > 0 && sessCostNum > 0 ? " · " : "") + (sessCostNum > 0 ? "会话累计 " + formatCost(sessCostNum) : "");
    setKVItem(e.costKV, costDisplay, costTip, costDisplay === "-");

    renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, perfSrcLabel, quotaBadge);
    renderSubagents(e, subagentsData);

    setTextIfChanged(e.foldSumIO, (promptTotal > 0 ? formatTokens(promptTotal) : "-") + " / " + (outTok > 0 ? formatTokens(outTok) : "-"));
    setTextIfChanged(e.foldSumCache, cacheSumText);
    setTextIfChanged(e.foldSumLatency, formatFoldLatencySummary(ttftValid, ttftText, durValid, durText, tpsValid, tpsText));
    var ucParts = [];
    if (usageDisplay !== "-") ucParts.push(usageDisplay);
    if (costDisplay !== "-") ucParts.push(costDisplay);
    setTextIfChanged(e.foldSumUsage, ucParts.length > 0 ? ucParts.join(" · ") : "-");

    var sessIn = numVal(pick(perfData, "session_input_tokens", "sessionInputTokens"), 0);
    var sessOut = numVal(pick(perfData, "session_output_tokens", "sessionOutputTokens"), 0);
    var sessCacheRead = numVal(pick(perfData, "session_cache_read_tokens", "sessionCacheReadTokens"), 0);
    var sessCacheWrite = numVal(pick(perfData, "session_cache_write_tokens", "sessionCacheWriteTokens"), 0);
    var sessReas = numVal(pick(perfData, "session_reasoning_tokens", "sessionReasoningTokens"), 0);
    if (sessTokens <= 0 && sessIn === 0 && sessOut === 0 && sessCacheRead === 0 && sessCacheWrite === 0 && (promptTotal > 0 || outTok > 0)) {
      sessIn = inTok;
      sessOut = outTok;
      sessCacheRead = cacheRead;
      sessCacheWrite = cacheWrite;
      sessReas = reasTok;
    }
    var sessPromptTotal = sessIn + sessCacheRead + sessCacheWrite;

    var turnInNote = (promptTotal > 0 && inTok > 0 && (cacheRead > 0 || cacheWrite > 0)) ? ("未缓存 " + formatTokens(inTok)) : "";
    var sessInNote = (sessPromptTotal > 0 && sessIn > 0 && (sessCacheRead > 0 || sessCacheWrite > 0)) ? ("未缓存 " + formatTokens(sessIn)) : "";
    var sessInTitle = sessPromptTotal > 0 ? ("未缓存 " + formatTokens(sessIn) + " · 缓存读取 " + formatTokens(sessCacheRead) + " · 缓存写入 " + formatTokens(sessCacheWrite)) : "";
    setTraceCell(e.mxInput.turn, promptTotal > 0 ? formatTokens(promptTotal) : "-", turnInNote, "", inTitle);
    setTraceCell(e.mxInput.sess, sessPromptTotal > 0 ? formatTokens(sessPromptTotal) : "-", sessInNote, "", sessInTitle);

    var turnCacheVal = "-";
    var turnCacheNote = "";
    var turnCacheTone = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var turnHitPct = Math.round((cacheRead / promptTotal) * 100);
      turnCacheVal = turnHitPct + "% · 读 " + formatTokens(cacheRead);
      if (cacheWrite > 0) turnCacheNote = "写入 " + formatTokens(cacheWrite);
      turnCacheTone = "cache";
    } else if (cacheWrite > 0) {
      turnCacheVal = "写 " + formatTokens(cacheWrite);
    }
    var sessCacheVal = "-";
    var sessCacheNote = "";
    var sessCacheTip = "";
    var sessCacheTone = "";
    if (sessCacheRead > 0) {
      var sessHitRate = sessPromptTotal > 0 ? Math.round((sessCacheRead / sessPromptTotal) * 100) : 0;
      sessCacheVal = (sessPromptTotal > 0 ? sessHitRate + "% · " : "") + "读 " + formatTokens(sessCacheRead);
      if (sessCacheWrite > 0) sessCacheNote = "写入 " + formatTokens(sessCacheWrite);
      sessCacheTip = "命中 " + formatTokens(sessCacheRead) + (sessCacheWrite > 0 ? " / 写入 " + formatTokens(sessCacheWrite) : "") + (sessPromptTotal > 0 ? " · 命中率 " + sessHitRate + "%" : "");
      sessCacheTone = "cache";
    } else if (sessCacheWrite > 0) {
      sessCacheVal = "写 " + formatTokens(sessCacheWrite);
      sessCacheTip = "累计写入缓存 " + formatTokens(sessCacheWrite);
    }
    setTraceCell(e.mxCache.turn, turnCacheVal, turnCacheNote, turnCacheTone, cacheTip);
    setTraceCell(e.mxCache.sess, sessCacheVal, sessCacheNote, sessCacheTone, sessCacheTip);

    var turnOutNote = reasTok > 0 ? ("思考 " + formatTokens(reasTok)) : "";
    var sessOutNote = sessReas > 0 ? ("思考 " + formatTokens(sessReas)) : "";
    setTraceCell(e.mxOutput.turn, outTok > 0 ? formatTokens(outTok) : "-", turnOutNote, isStreaming && outTok > 0 ? "live" : "", outTitle);
    setTraceCell(e.mxOutput.sess, sessOut > 0 ? formatTokens(sessOut) : "-", sessOutNote, "", sessReas > 0 ? ("思考 " + formatTokens(sessReas)) : "");

    var avgTtftNum = numVal(pick(perfData, "session_avg_first_token_ms", "sessionAvgFirstTokenMs"), 0);
    if (avgTtftNum <= 0 && ttftFallback && ttftValid) avgTtftNum = ttftNum;
    setTraceCell(e.mxTtft.turn, (ttftValid && !ttftFallback) ? formatDurationMs(ttftNum) : "-", "", "", (ttftValid && !ttftFallback) ? ("首字延迟 " + formatDurationMs(ttftNum)) : "");
    setTraceCell(e.mxTtft.sess, avgTtftNum > 0 ? formatDurationMs(avgTtftNum) : "-", "", "", avgTtftNum > 0 ? ("会话平均首字 " + formatDurationMs(avgTtftNum)) : "");

    var avgDurNum = numVal(pick(perfData, "session_avg_duration_ms", "sessionAvgDurationMs"), 0);
    if (avgDurNum <= 0 && !isStreaming && durFallback && durValid) avgDurNum = durNum;
    var isLiveDur = isStreaming || liveStatus.isHostLive;
    var durTurnDisplay = (durValid && !durFallback) ? formatDurationMs(durNum) : "-";
    if (isLiveDur && durRowText !== "-") durTurnDisplay = durRowText;
    setTraceCell(e.mxDur.turn, durTurnDisplay, "", isLiveDur ? "live" : "", "");
    setTraceCell(e.mxDur.sess, avgDurNum > 0 ? formatDurationMs(avgDurNum) : "-", "", "", avgDurNum > 0 ? ("会话平均耗时 " + formatDurationMs(avgDurNum)) : "");

    var avgTpsNum = numVal(pick(perfData, "session_avg_tokens_per_second", "sessionAvgTokensPerSecond"), 0);
    if (avgTpsNum <= 0 && tpsFallback && tpsValid) avgTpsNum = tpsNum;
    setTraceCell(e.mxTps.turn, (tpsValid && !tpsFallback) ? tpsNum.toFixed(1) + " t/s" : "-", "", isStreaming && tpsValid && !tpsFallback ? "live" : "", (tpsValid && !tpsFallback) ? tpsNum.toFixed(1) + " tok/s" : "");
    setTraceCell(e.mxTps.sess, avgTpsNum > 0 ? avgTpsNum.toFixed(1) + " t/s" : "-", "", "", avgTpsNum > 0 ? ("会话平均速率 " + avgTpsNum.toFixed(1) + " tok/s") : "");

    var sessSteps = numVal(pick(perfData, "session_steps_count", "sessionStepsCount"), 0);
    var sessReqs = numVal(pick(perfData, "session_request_count", "sessionRequestCount"), 0);
    var ctxSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var stepsText = "";
    var stepsTitle = "";
    var heroStepsSub = "";
    if (sessSteps > 0 && sessReqs > 0 && sessReqs !== sessSteps) {
      stepsText = sessSteps + " 轮对话 · " + sessReqs + " 次模型调用";
      stepsTitle = "你发起了 " + sessSteps + " 轮对话，后台共调用模型 " + sessReqs + " 次";
      heroStepsSub = sessSteps + " 轮 · " + sessReqs + " 次调用";
    } else if (sessSteps > 0) {
      stepsText = sessSteps + " 轮对话";
      stepsTitle = "当前会话共发起 " + sessSteps + " 轮对话";
      heroStepsSub = stepsText;
    } else if (sessReqs > 0) {
      stepsText = sessReqs + " 次模型调用";
      stepsTitle = "当前会话共调用模型 " + sessReqs + " 次";
      heroStepsSub = sessReqs + " 次调用";
    } else if (ctxSteps > 0) {
      stepsText = ctxSteps + " 轮对话";
      stepsTitle = "当前会话共发起 " + ctxSteps + " 轮对话";
      heroStepsSub = stepsText;
    }
    setTextIfChanged(e.stepsTail, stepsText);
    setClassFlag(e.stepsTail, "is-hidden", !stepsText);
    e.stepsTail.title = stepsTitle;
    setTextIfChanged(e.popTotalUsage, usageDisplay);
    setClassFlag(e.popTotalUsage, "is-muted", usageDisplay === "-");
    setTextIfChanged(e.heroUsageSub, heroStepsSub || (promptTotal > 0 ? "本轮 " + formatTokens(promptTotal + outTok) : "-"));
    var heroSessCostVal = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    setTextIfChanged(e.heroSessCost, heroSessCostVal);
    setClassFlag(e.heroSessCost, "is-muted", heroSessCostVal === "-");
    setTextIfChanged(e.heroTurnCostSub, estCostNum > 0 ? ("本轮 " + formatCost(estCostNum)) : "本轮 -");
  }

  function findComposerCard(footer) {
    if (footer && typeof footer.closest === "function") {
      var card = footer.closest('.surface-composer-card, [data-testid="agent-input-box"]');
      if (card) {
        return card;
      }
    }
    return document.querySelector(".surface-composer-card") || document.querySelector('[data-testid="agent-input-box"]');
  }

  function findComposerInput(footer) {
    var activeFooter = footer || findComposerFooter();
    var card = findComposerCard(activeFooter);
    var scopes = card ? [card, document] : [document];
    for (var s = 0; s < scopes.length; s++) {
      var list = scopes[s].querySelectorAll('[contenteditable="true"], textarea');
      var candidates = [];
      for (var i = 0; i < list.length; i++) {
        var candidate = list[i];
        if (!state.hudEl || !state.hudEl.contains(candidate)) {
          candidates.push(candidate);
        }
      }
      if (candidates.length > 0) {
        var active = document.activeElement;
        if (active && candidates.indexOf(active) !== -1) {
          return active;
        }
        return pickVisibleMatch(candidates);
      }
    }
    return null;
  }

  function readInputText(inputEl) {
    if (!inputEl) {
      return "";
    }
    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      return String(inputEl.value || "").trim();
    }
    var raw = typeof inputEl.innerText === "string" && inputEl.innerText !== "" ? inputEl.innerText : inputEl.textContent || "";
    return String(raw).replace(/[\u200B\uFEFF]/g, "").trim();
  }

  function normalizeComparableInput(text) {
    return String(text || "")
      .replace(/[\u200B\uFEFF]/g, "")
      .replace(/\r\n?/g, "\n")
      .replace(/\n{2,}/g, "\n")
      .trim();
  }

  function isInputTextMatched(inputEl, targetText) {
    return normalizeComparableInput(readInputText(inputEl)) === normalizeComparableInput(targetText);
  }

  function focusInputSafely(inputEl) {
    if (!inputEl || typeof inputEl.focus !== "function") {
      return;
    }
    try {
      inputEl.focus({ preventScroll: true });
    } catch (_) {
      inputEl.focus();
    }
  }

  function placeCaretAtEnd(inputEl) {
    try {
      var selAfter = typeof window.getSelection === "function" ? window.getSelection() : null;
      if (!selAfter || typeof document.createRange !== "function") {
        return;
      }
      var endRange = document.createRange();
      var lastText = null;
      if (typeof document.createTreeWalker === "function" && typeof NodeFilter !== "undefined") {
        var walker = document.createTreeWalker(inputEl, NodeFilter.SHOW_TEXT, null);
        var cur = walker.nextNode();
        while (cur) {
          lastText = cur;
          cur = walker.nextNode();
        }
      }
      if (lastText) {
        endRange.setStart(lastText, lastText.nodeValue ? lastText.nodeValue.length : 0);
        endRange.collapse(true);
      } else {
        endRange.selectNodeContents(inputEl);
        endRange.collapse(false);
      }
      selAfter.removeAllRanges();
      selAfter.addRange(endRange);
    } catch (_) {
      // 忽略选区调整失败
    }
  }

  function dispatchSyntheticInput(inputEl, text, usedEditorCommand) {
    if (!inputEl || typeof inputEl.dispatchEvent !== "function") {
      return;
    }
    try {
      inputEl.dispatchEvent(
        usedEditorCommand
          ? new InputEvent("input", { bubbles: true })
          : new InputEvent("input", {
              bubbles: true,
              cancelable: false,
              inputType: "insertText",
              data: text
            })
      );
    } catch (_) {
      if (typeof Event === "function") {
        inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      } else {
        inputEl.dispatchEvent({ type: "input", bubbles: true });
      }
    }
  }

  function selectAllInEditable(inputEl) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);
    var selection = typeof window.getSelection === "function" ? window.getSelection() : null;
    if (selection && typeof document.createRange === "function") {
      var range = document.createRange();
      range.selectNodeContents(inputEl);
      // 将选区端点收敛到真实文本节点起止位置，确保 Lexical / ProseMirror 正确映射全选范围
      if (typeof document.createTreeWalker === "function" && typeof NodeFilter !== "undefined") {
        try {
          var walker = document.createTreeWalker(inputEl, NodeFilter.SHOW_TEXT, null);
          var firstText = walker.nextNode();
          var lastText = firstText;
          var curNode = firstText;
          while (curNode) {
            lastText = curNode;
            curNode = walker.nextNode();
          }
          if (firstText && lastText) {
            range.setStart(firstText, 0);
            range.setEnd(lastText, lastText.nodeValue ? lastText.nodeValue.length : 0);
          }
        } catch (_) {
          // 回退保留 selectNodeContents
        }
      }
      selection.removeAllRanges();
      selection.addRange(range);
    }

    var active = document.activeElement;
    var focusedInside = Boolean(active && (active === inputEl || (typeof inputEl.contains === "function" && inputEl.contains(active))));
    if (focusedInside && typeof document.execCommand === "function") {
      try {
        document.execCommand("selectAll", false, null);
        // 防止宿主异常焦点状态下 selectAll 越界选中整页内容
        if (selection && selection.rangeCount > 0 && typeof inputEl.contains === "function") {
          var anchor = selection.anchorNode;
          var focus = selection.focusNode;
          if (!anchor || !focus || !inputEl.contains(anchor) || !inputEl.contains(focus)) {
            var safeRange = document.createRange();
            safeRange.selectNodeContents(inputEl);
            selection.removeAllRanges();
            selection.addRange(safeRange);
          }
        }
      } catch (_) {
        // 忽略 selectAll 执行异常
      }
    }

    try {
      if (typeof Event === "function" && typeof document.dispatchEvent === "function") {
        document.dispatchEvent(new Event("selectionchange"));
      }
    } catch (_) {
      // 忽略 selectionchange 派发异常
    }
    return true;
  }

  function isFullEditableSelection(inputEl) {
    try {
      var selection = typeof window.getSelection === "function" ? window.getSelection() : null;
      if (!selection || selection.rangeCount === 0 || selection.isCollapsed) {
        return false;
      }
      if (typeof inputEl.contains === "function") {
        if (!selection.anchorNode || !selection.focusNode || !inputEl.contains(selection.anchorNode) || !inputEl.contains(selection.focusNode)) {
          return false;
        }
      }
      var expected = normalizeComparableInput(readInputText(inputEl));
      if (!expected) {
        return true;
      }
      return normalizeComparableInput(selection.toString()) === expected;
    } catch (_) {
      return false;
    }
  }

  function tryReplaceEditableSelection(inputEl, text) {
    if (typeof document.execCommand === "function") {
      try {
        if (document.execCommand("insertText", false, text) && isInputTextMatched(inputEl, text)) {
          return true;
        }
      } catch (_) {
        // 忽略首次 insertText 异常
      }

      // 部分富文本在跨段选区下需先显式 delete 再 insertText
      try {
        selectAllInEditable(inputEl);
        document.execCommand("delete", false, null);
        if (document.execCommand("insertText", false, text) && isInputTextMatched(inputEl, text)) {
          return true;
        }
      } catch (_) {
        // 忽略 delete + insertText 异常
      }
    }

    // 兜底触发纯文本 paste 事件，兼容监听 PASTE_COMMAND 的编辑器
    if (typeof ClipboardEvent === "function" && typeof DataTransfer === "function") {
      try {
        selectAllInEditable(inputEl);
        var dt = new DataTransfer();
        dt.setData("text/plain", text);
        inputEl.dispatchEvent(new ClipboardEvent("paste", {
          bubbles: true,
          cancelable: true,
          clipboardData: dt
        }));
        if (isInputTextMatched(inputEl, text)) {
          return true;
        }
      } catch (_) {
        // 忽略合成 paste 异常
      }
    }
    return false;
  }

  function copyTextToClipboard(text) {
    try {
      if (typeof navigator !== "undefined" && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        return navigator.clipboard.writeText(text).then(function () { return true; }).catch(function () { return false; });
      }
    } catch (_) {
      // 忽略剪贴板权限异常
    }
    return Promise.resolve(false);
  }

  function writeBackInputText(inputEl, text) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);

    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      var proto = inputEl.tagName === "TEXTAREA" ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
      var desc = proto && Object.getOwnPropertyDescriptor(proto, "value");
      if (desc && typeof desc.set === "function") {
        desc.set.call(inputEl, text);
      } else {
        inputEl.value = text;
      }
      if (typeof inputEl.setSelectionRange === "function") {
        try {
          inputEl.setSelectionRange(text.length, text.length);
        } catch (_) {
          // 忽略非文本输入类型的光标设置异常
        }
      }
      if (typeof inputEl.dispatchEvent === "function") {
        inputEl.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertReplacementText", data: text }));
        inputEl.dispatchEvent(new Event("change", { bubbles: true }));
      }
      return isInputTextMatched(inputEl, text);
    }

    // 真实浏览器下先全选并让渡一帧给 Lexical / ProseMirror 同步 selectionchange，再通过编辑器通道全量替换
    if (typeof document.execCommand === "function" && typeof window.getSelection === "function") {
      selectAllInEditable(inputEl);
      return new Promise(function (resolve) {
        setTimeout(function () {
          if (state.unmounted || !inputEl.isConnected) {
            resolve(false);
            return;
          }
          if (!isFullEditableSelection(inputEl)) {
            selectAllInEditable(inputEl);
          }
          if (tryReplaceEditableSelection(inputEl, text)) {
            placeCaretAtEnd(inputEl);
            resolve(true);
            return;
          }
          // 仅在全部编辑器指令未生效时回退原生 DOM 写入，避免破坏受控状态与撤销栈
          inputEl.textContent = text;
          placeCaretAtEnd(inputEl);
          dispatchSyntheticInput(inputEl, text, false);
          resolve(isInputTextMatched(inputEl, text));
        }, 16);
      });
    }

    inputEl.textContent = text;
    placeCaretAtEnd(inputEl);
    dispatchSyntheticInput(inputEl, text, false);
    return isInputTextMatched(inputEl, text);
  }

  function currentOptimizeModelLabel() {
    var m = String(state.optimizeModelName || (state.metrics ? pick(state.metrics, "optimize_model", "optimizeModel") : "") || "").trim();
    return m || "Gemini Flash 极速";
  }

  function syncOptimizeTooltip(mode) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    var labels = {
      loading: { title: "正在优化提示词...", model: "" },
      success: { title: "提示词已优化", model: "" },
      error: { title: "优化失败，点击重试", model: "" },
      idle: { title: "优化提示词", model: currentOptimizeModelLabel() }
    };
    var cfg = labels[mode] || labels.idle;
    btn.setAttribute("aria-label", cfg.model ? (cfg.title + "（" + cfg.model + "）") : cfg.title);
    if (state.els.optTipTitle) {
      setTextIfChanged(state.els.optTipTitle, cfg.title);
    }
    var hasModel = Boolean(cfg.model);
    if (state.els.optTipSep) {
      setClassFlag(state.els.optTipSep, "is-hidden", !hasModel);
    }
    if (state.els.optTipModel) {
      setTextIfChanged(state.els.optTipModel, cfg.model);
      setClassFlag(state.els.optTipModel, "is-hidden", !hasModel);
    }
  }

  function syncOptimizeButtonVisibility(footer) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var inputEl = findComposerInput(footer || state.observedFooter);
    var hasValue = Boolean(state.optimizing || readInputText(inputEl).length > 0);
    setClassFlag(state.els.optBtn, "is-hidden", !hasValue);
  }

  function onComposerInputEvent(ev) {
    if (state.unmounted) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    if (ev && (ev.type === "paste" || ev.type === "cut")) {
      setTimeout(function () {
        syncOptimizeButtonVisibility(state.observedFooter);
      }, 0);
      return;
    }
    syncOptimizeButtonVisibility(state.observedFooter);
  }

  function setOptimizeBtnState(mode) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    if (state.optResetTimer) {
      clearTimeout(state.optResetTimer);
      state.optResetTimer = null;
    }
    var btn = state.els.optBtn;
    btn.classList.remove("is-loading", "is-success", "is-error");
    if (mode === "loading") {
      btn.setAttribute("aria-disabled", "true");
      btn.setAttribute("aria-busy", "true");
      btn.classList.add("is-loading");
      setOptimizeIconMode(state.els.sparkSvg, "loading");
      syncOptimizeTooltip("loading");
    } else if (mode === "success") {
      btn.removeAttribute("aria-disabled");
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-success");
      setOptimizeIconMode(state.els.sparkSvg, "success");
      syncOptimizeTooltip("success");
    } else if (mode === "error") {
      btn.removeAttribute("aria-disabled");
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-error");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("error");
    } else {
      btn.removeAttribute("aria-disabled");
      btn.removeAttribute("aria-busy");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("idle");
    }
    syncOptimizeButtonVisibility(state.observedFooter);
  }

  function scheduleOptimizeBtnReset(delayMs) {
    if (state.optResetTimer) {
      clearTimeout(state.optResetTimer);
    }
    state.optResetTimer = setTimeout(function () {
      state.optResetTimer = null;
      if (!state.optimizing && !state.unmounted) {
        setOptimizeBtnState("idle");
      }
    }, delayMs);
  }

  function handleOptimizeClick() {
    if (state.optimizing || state.unmounted) {
      return;
    }
    var inputEl = findComposerInput();
    var rawText = readInputText(inputEl);
    if (!rawText) {
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast("请先输入需要增强的提示词", 2200);
      return;
    }

    var originConvId = detectConversationId();
    var originNormalized = normalizeComparableInput(rawText);
    state.optimizing = true;
    setOptimizeBtnState("loading");

    callBridge("optimize_prompt", { text: rawText }, 45000)
      .then(function (res) {
        if (state.unmounted) {
          return;
        }
        var optimized = pick(res, "optimized_text", "optimizedText", "optimized_prompt", "optimizedPrompt", "text", "result");
        if (typeof optimized !== "string" || !optimized.trim()) {
          throw new Error("未返回有效的优化结果");
        }
        var optimizedText = optimized.trim();

        if (detectConversationId() !== originConvId) {
          setOptimizeBtnState("idle");
          return;
        }

        var targetInput = (inputEl && inputEl.isConnected ? inputEl : null) || findComposerInput();
        var liveText = readInputText(targetInput);
        if (!liveText) {
          setOptimizeBtnState("idle");
          showToast("输入框已清空，已跳过回填", 2000);
          return;
        }
        if (normalizeComparableInput(liveText) !== originNormalized) {
          setOptimizeBtnState("idle");
          showToast("输入内容已变更，已保留当前输入", 2200);
          return;
        }

        var finishSuccess = function (written) {
          if (state.unmounted) {
            return;
          }
          if (!written) {
            return copyTextToClipboard(optimizedText).then(function (copied) {
              if (state.unmounted) {
                return;
              }
              setOptimizeBtnState("error");
              showToast(copied ? "未能自动写入输入框，已复制优化结果" : "未能自动写入输入框，请重试", 3200);
              scheduleOptimizeBtnReset(2000);
            });
          }
          syncOptimizeButtonVisibility(state.observedFooter);
          setOptimizeBtnState("success");
          var usedModel = pick(res, "model_id", "modelId", "model") || "";
          var durMs = pick(res, "duration_ms", "durationMs");
          var msg = normalizeComparableInput(optimizedText) === originNormalized ? "提示词已足够清晰" : "提示词已增强";
          if (usedModel) {
            msg += " · " + usedModel;
          }
          if (durMs) {
            msg += " (" + formatDurationMs(durMs) + ")";
          }
          showToast(msg, 2400);
          scheduleOptimizeBtnReset(1600);
        };

        if (normalizeComparableInput(optimizedText) === originNormalized) {
          placeCaretAtEnd(targetInput);
          return finishSuccess(true);
        }

        var writeResult = writeBackInputText(targetInput, optimizedText);
        if (writeResult && typeof writeResult.then === "function") {
          return writeResult.then(finishSuccess);
        }
        return finishSuccess(Boolean(writeResult));
      })
      .catch(function (err) {
        if (state.unmounted) {
          return;
        }
        setOptimizeBtnState("error");
        showToast((err && err.message) || "提示词增强失败", 3200);
        scheduleOptimizeBtnReset(2000);
      })
      .finally(function () {
        state.optimizing = false;
        syncOptimizeButtonVisibility(state.observedFooter);
      });
  }

  function requestMetrics(force) {
    if (state.unmounted) {
      return;
    }
    if (typeof window.__studioBridge !== "function") {
      if (!state.retryBridgeTimer) {
        state.retryBridgeTimer = setTimeout(function () {
          state.retryBridgeTimer = null;
          requestMetrics(force);
        }, 180);
      }
      return;
    }
    var footer = findComposerFooter();
    var convId = detectConversationId(footer);
    if (!force && state.metrics && convId === state.lastConversationId) {
      return;
    }
    state.lastConversationId = convId;
    var reqGen = ++state.metricsGen;
    var domCtxWin = detectDOMContextWindow(footer);
    callBridge("get_metrics", { conversationId: convId, domContextWindow: domCtxWin }, 12000)
      .then(function (res) {
        if (state.unmounted || !res || reqGen !== state.metricsGen) {
          return;
        }
        var resConv = sanitizeConvId(pick(res, "conversation_id", "conversationId") || "");
        var liveConv = detectConversationId();
        if (resConv !== liveConv) {
          return;
        }
        var resTs = numVal(pick(res, "updated_at", "updatedAt"), 0);
        if (resTs > 0 && state.lastAppliedAt > resTs) {
          return;
        }
        if (resTs > 0) {
          state.lastAppliedAt = resTs;
        }
        state.metrics = res;
        scheduleRenderMetrics(res);
      })
      .catch(function () {
        // 静默忽略后台指标预取失败，避免打扰用户输入
      });
  }

  function pickVisibleMatch(nodeList) {
    if (!nodeList || nodeList.length === 0) {
      return null;
    }
    for (var i = 0; i < nodeList.length; i++) {
      var node = nodeList[i];
      try {
        var rect = node.getBoundingClientRect();
        if (rect && rect.width > 0 && rect.height > 0) {
          return node;
        }
      } catch (_) {
        // 忽略测量异常
      }
    }
    return nodeList[0];
  }

  function findComposerFooter() {
    var selectors = [
      ".surface-composer-card .agy-composer-footer",
      ".agy-composer-footer",
      '[data-testid="agent-input-box"] [class~="@container/input-footer"]',
      '[class~="@container/input-footer"]'
    ];
    for (var i = 0; i < selectors.length; i++) {
      try {
        var matched = pickVisibleMatch(document.querySelectorAll(selectors[i]));
        if (matched) {
          return matched;
        }
      } catch (_) {
        // 忽略个别宿主不支持的 CSS 选择器语法
      }
    }
    return null;
  }

  function directChildOf(parent, descendant) {
    var cur = descendant;
    while (cur && cur.parentElement && cur.parentElement !== parent) {
      cur = cur.parentElement;
    }
    return cur && cur.parentElement === parent ? cur : null;
  }

  function updateCompactMode(footer) {
    if (!footer) {
      return;
    }
    var w = 0;
    try {
      w = footer.getBoundingClientRect().width || footer.clientWidth || 0;
    } catch (_) {
      w = footer.clientWidth || 0;
    }
    var curNarrow = Boolean(state.hudEl && state.hudEl.classList && state.hudEl.classList.contains("is-narrow"));
    var curCompact = Boolean(state.hudEl && state.hudEl.classList && state.hudEl.classList.contains("is-compact"));
    var isNarrow = w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var isCompact = w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    if (state.hudEl) {
      setClassFlag(state.hudEl, "is-narrow", isNarrow);
      setClassFlag(state.hudEl, "is-compact", isCompact);
    }
    if (state.topEl) {
      setClassFlag(state.topEl, "is-narrow", isNarrow);
      setClassFlag(state.topEl, "is-compact", isCompact);
    }
  }

  function observeFooterResize(footer) {
    if (state.observedFooter === footer) {
      updateCompactMode(footer);
      return;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    state.observedFooter = footer;
    updateCompactMode(footer);
    if (typeof ResizeObserver === "function" && footer) {
      state.resizeObserver = new ResizeObserver(function () {
        updateCompactMode(footer);
      });
      state.resizeObserver.observe(footer);
    }
  }

  function insertHUDIntoFooter(footer, hud) {
    var modelBtn = footer.querySelector('button[data-testid="model-selector-trigger"]');
    var permBtn = footer.querySelector('button[data-testid="permissions-selector-trigger"]');
    var leftGroup = modelBtn ? directChildOf(footer, modelBtn) : null;
    var rightGroup = permBtn ? directChildOf(footer, permBtn) : null;

    if (leftGroup && rightGroup && leftGroup !== rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    if (leftGroup && rightGroup && leftGroup === rightGroup) {
      var permItem = directChildOf(leftGroup, permBtn);
      if (permItem) {
        leftGroup.insertBefore(hud, permItem);
        return;
      }
    }
    if (leftGroup) {
      footer.insertBefore(hud, leftGroup.nextSibling);
      return;
    }
    if (rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    footer.appendChild(hud);
  }

  function removeAllByAttr(attr) {
    var staleList = document.querySelectorAll("[" + attr + '="1"]');
    for (var i = 0; i < staleList.length; i++) {
      if (staleList[i].parentNode) {
        staleList[i].parentNode.removeChild(staleList[i]);
      }
    }
  }

  function findTopAnchor(footer) {
    var card = findComposerCard(footer);
    if (card && card.parentNode) {
      return card;
    }
    return footer && footer.parentNode ? footer : null;
  }

  function insertTopBarAboveComposer(anchor, topBar) {
    if (!anchor || !anchor.parentNode) {
      return false;
    }
    anchor.parentNode.insertBefore(topBar, anchor);
    return true;
  }

  function mountIfNeeded() {
    if (state.unmounted) {
      return;
    }
    ensureStyles();

    var footer = findComposerFooter();
    if (!footer) {
      return;
    }

    var theme = detectTheme();
    var existingHud = footer.querySelector("[" + HUD_ATTR + '="1"]');
    var topAnchor = findTopAnchor(footer);
    var topParent = topAnchor && topAnchor.parentNode ? topAnchor.parentNode : null;

    var hasValidHud = Boolean(existingHud && state.hudEl === existingHud);
    var hasValidTop = Boolean(
      !topParent ||
      (state.topEl && state.topEl.isConnected && state.topEl.parentNode === topParent)
    );

    if (hasValidHud && hasValidTop) {
      state.hudEl.setAttribute("data-theme", theme);
      if (state.topEl) {
        state.topEl.setAttribute("data-theme", theme);
      }
      applyCollapseState(state.topCollapsed);
      observeFooterResize(footer);
      syncOptimizeButtonVisibility(footer);
      checkConversationSwitch();
      return;
    }

    if (!hasValidHud) {
      removeAllByAttr(HUD_ATTR);
      var hud = buildHUD();
      insertHUDIntoFooter(footer, hud);
    } else {
      state.hudEl.setAttribute("data-theme", theme);
    }

    if (!hasValidTop) {
      removeAllByAttr(HUD_TOP_ATTR);
      var topBar = buildTopBar();
      insertTopBarAboveComposer(topAnchor, topBar);
    } else if (state.topEl) {
      state.topEl.setAttribute("data-theme", theme);
    }

    applyCollapseState(state.topCollapsed);
    observeFooterResize(footer);
    syncOptimizeButtonVisibility(footer);
    var activeConv = detectConversationId(footer);
    state.lastHref = window.location.href;
    state.lastConversationId = activeConv;
    state.lastDomCtxWin = detectDOMContextWindow(footer);
    state.lastModelText = detectModelTriggerLabel(footer);
    var cachedConv = state.metrics ? sanitizeConvId(pick(state.metrics, "conversation_id", "conversationId") || "") : "";
    if (state.metrics && activeConv && cachedConv === activeConv) {
      renderMetrics(state.metrics);
    } else {
      resetHUDToEmpty(activeConv);
    }
    requestMetrics(true);
  }

  function detectModelTriggerLabel(footer) {
    try {
      var scope = footer || findComposerFooter() || document;
      var btn = scope.querySelector('button[data-testid="model-selector-trigger"]');
      if (!btn && scope !== document) {
        var card = findComposerCard(scope);
        if (card) {
          btn = card.querySelector('button[data-testid="model-selector-trigger"]');
        }
      }
      if (btn && typeof btn.textContent === "string") {
        return btn.textContent.trim().slice(0, 80);
      }
    } catch (_) {
      // 忽略模型标题读取异常
    }
    return "";
  }

  function isActivelyStreamingGateway() {
    return Boolean(
      state.metrics &&
      state.metrics.performance &&
      state.metrics.performance.status === "streaming"
    );
  }

  function scheduleLivePulse(delayMs) {
    if (state.unmounted || state.livePulseTimer) {
      return;
    }
    state.livePulseTimer = setTimeout(function () {
      state.livePulseTimer = null;
      if (!state.unmounted && !document.hidden && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, delayMs || 280);
  }

  function hasExternalMutation(mutations, inputEl) {
    if (!mutations || mutations.length === 0) {
      return false;
    }
    for (var i = 0; i < mutations.length; i++) {
      var target = mutations[i] && mutations[i].target;
      if (!target) {
        continue;
      }
      if (state.hudEl && state.hudEl.contains(target)) {
        continue;
      }
      if (state.topEl && state.topEl.contains(target)) {
        continue;
      }
      if (inputEl && (target === inputEl || inputEl.contains(target))) {
        continue;
      }
      return true;
    }
    return false;
  }

  function checkConversationSwitch() {
    var footer = findComposerFooter();
    if (footer && state.observedFooter && footer !== state.observedFooter) {
      scheduleMount();
      return;
    }
    var href = window.location.href;
    var conv = detectConversationId(footer);
    var domWin = detectDOMContextWindow(footer);
    var modelLabel = detectModelTriggerLabel(footer);
    if (href !== state.lastHref || conv !== state.lastConversationId) {
      state.lastHref = href;
      state.lastConversationId = conv;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      state.metricsGen += 1;
      resetHUDToEmpty(conv);
      requestMetrics(true);
      return;
    }
    if (domWin !== state.lastDomCtxWin || modelLabel !== state.lastModelText) {
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      if (conv) {
        requestMetrics(true);
      }
    }
    var curHostRunning = detectHostComposerRunning(footer);
    if (curHostRunning !== state.lastHostRunning) {
      state.lastHostRunning = curHostRunning;
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
      if (conv && curHostRunning && !isActivelyStreamingGateway()) {
        scheduleLivePulse(160);
      }
    }
  }

  function scheduleMount() {
    if (state.unmounted || state.remountTimer) {
      return;
    }
    state.remountTimer = setTimeout(function () {
      state.remountTimer = null;
      mountIfNeeded();
    }, REMOUNT_DEBOUNCE_MS);
  }

  function onLocationChanged() {
    checkConversationSwitch();
    scheduleMount();
  }

  function onWindowResize() {
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }

  function onHostWakeRefresh() {
    if (state.unmounted || (typeof document !== "undefined" && document.hidden)) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    checkConversationSwitch();
    if (detectConversationId() !== "") {
      requestMetrics(true);
    }
  }

  function findClickableButton(node) {
    var cur = node;
    while (cur && cur.tagName) {
      if (cur.tagName === "BUTTON" || (typeof cur.getAttribute === "function" && cur.getAttribute("role") === "button")) {
        return cur;
      }
      cur = cur.parentElement;
    }
    return null;
  }

  function scheduleSendRefresh() {
    state.lastUserActiveAt = Date.now();
    if (state.sendTimer) {
      clearTimeout(state.sendTimer);
    }
    state.sendTimer = setTimeout(function () {
      state.sendTimer = null;
      syncOptimizeButtonVisibility(state.observedFooter);
      if (!state.unmounted && !document.hidden && !isActivelyStreamingGateway() && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, 180);
  }

  function isTargetInsideHudPopover(target) {
    var els = state.els;
    if (!els || !target) {
      return false;
    }
    var containers = [els.perfPop, els.subagentPop, els.topTrigger, els.metricsRow, els.ctxSeg, els.subagentTrigger];
    for (var i = 0; i < containers.length; i += 1) {
      var node = containers[i];
      if (node && typeof node.contains === "function" && node.contains(target)) {
        return true;
      }
    }
    return false;
  }

  function onComposerKeyDown(ev) {
    if (state.unmounted || !ev) {
      return;
    }
    if (ev.key === "Escape") {
      closeAllHudPopovers();
      return;
    }
    if (ev.key !== "Enter" || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.isComposing) {
      return;
    }
    var inputEl = findComposerInput();
    if (!inputEl || !ev.target || (ev.target !== inputEl && !inputEl.contains(ev.target))) {
      return;
    }
    scheduleSendRefresh();
  }

  function onComposerPointerClick(ev) {
    if (state.unmounted || !ev || !ev.target) {
      return;
    }
    if (!isTargetInsideHudPopover(ev.target)) {
      closeAllHudPopovers();
    }
    if ((state.hudEl && state.hudEl.contains(ev.target)) || (state.topEl && state.topEl.contains(ev.target))) {
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.contains(ev.target)) {
      return;
    }
    if (findClickableButton(ev.target)) {
      scheduleSendRefresh();
    }
  }

  function startObserver() {
    if (state.unmounted || state.observer) {
      return;
    }
    var target = document.body || document.documentElement;
    if (!target || typeof MutationObserver !== "function") {
      return;
    }
    state.observer = new MutationObserver(function (mutations) {
      if (state.unmounted) {
        return;
      }
      // 热路径防抖检查：保留 O(1) 节点存活判定，同时捕获无 URL 变化的切换与直连输出变化
      if (state.hudEl && state.hudEl.isConnected && (!state.topEl || state.topEl.isConnected) && state.observedFooter && state.observedFooter.isConnected) {
        syncOptimizeButtonVisibility(state.observedFooter);
        if (window.location.href !== state.lastHref) {
          onLocationChanged();
        } else if (!state.switchTimer) {
          state.switchTimer = setTimeout(function () {
            state.switchTimer = null;
            if (!state.unmounted) {
              checkConversationSwitch();
            }
          }, 50);
        }
        if (state.lastConversationId && !isActivelyStreamingGateway() && hasExternalMutation(mutations, findComposerInput(state.observedFooter))) {
          scheduleLivePulse(280);
        }
        return;
      }
      scheduleMount();
    });
    state.observer.observe(target, { childList: true, subtree: true });

    if (!state.themeObserver && typeof MutationObserver === "function") {
      try {
        state.themeObserver = new MutationObserver(function () {
          if (!state.unmounted) {
            syncTheme();
          }
        });
        var themeAttrOpts = { attributes: true, attributeFilter: ["class", "style", "data-theme"] };
        if (document.documentElement) {
          state.themeObserver.observe(document.documentElement, themeAttrOpts);
        }
        if (document.body && document.body !== document.documentElement) {
          state.themeObserver.observe(document.body, themeAttrOpts);
        }
      } catch (_) {
        state.themeObserver = null;
      }
    }

    if (!state.eventsBound) {
      state.eventsBound = true;
      window.addEventListener("popstate", onLocationChanged);
      window.addEventListener("hashchange", onLocationChanged);
      window.addEventListener("resize", onWindowResize);
      window.addEventListener("focus", onHostWakeRefresh);
      document.addEventListener("visibilitychange", onHostWakeRefresh);
      document.addEventListener("keydown", onComposerKeyDown, true);
      document.addEventListener("click", onComposerPointerClick, true);
      document.addEventListener("input", onComposerInputEvent, true);
      document.addEventListener("compositionend", onComposerInputEvent, true);
      document.addEventListener("change", onComposerInputEvent, true);
      document.addEventListener("paste", onComposerInputEvent, true);
      document.addEventListener("cut", onComposerInputEvent, true);
    }

    if (!state.pollTimer) {
      state.pollTimer = setInterval(function () {
        if (state.unmounted || (typeof document !== "undefined" && document.hidden)) {
          return;
        }
        checkConversationSwitch();
        state.pollTickCount = (state.pollTickCount + 1) % 3;
        var idleLong = Date.now() - state.lastUserActiveAt > 60000;
        var unfocused = typeof document.hasFocus === "function" && !document.hasFocus();
        if ((idleLong || unfocused) && state.pollTickCount !== 0 && !state.lastHostRunning) {
          return;
        }
        var staleStreaming = isActivelyStreamingGateway() && (Date.now() - (state.lastAppliedAt || 0) > 2200);
        if (detectConversationId() !== "" && (!isActivelyStreamingGateway() || staleStreaming)) {
          requestMetrics(true);
        }
      }, 1200);
    }

    if (!state.historyPatched && window.history) {
      state.historyPatched = true;
      if (typeof window.history.pushState === "function") {
        state.origPushState = window.history.pushState;
        window.history.pushState = function () {
          var ret = state.origPushState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
      }
      if (typeof window.history.replaceState === "function") {
        state.origReplaceState = window.history.replaceState;
        window.history.replaceState = function () {
          var ret = state.origReplaceState.apply(window.history, arguments);
          onLocationChanged();
          return ret;
        };
      }
    }
  }

  window.__studioHudUnmount = function () {
    state.unmounted = true;
    state.metricsGen += 1;
    if (state.remountTimer) {
      clearTimeout(state.remountTimer);
      state.remountTimer = null;
    }
    if (state.switchTimer) {
      clearTimeout(state.switchTimer);
      state.switchTimer = null;
    }
    if (state.livePulseTimer) {
      clearTimeout(state.livePulseTimer);
      state.livePulseTimer = null;
    }
    if (state.sendTimer) {
      clearTimeout(state.sendTimer);
      state.sendTimer = null;
    }
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
      state.statusTimer = null;
    }
    if (state.retryBridgeTimer) {
      clearTimeout(state.retryBridgeTimer);
      state.retryBridgeTimer = null;
    }
    if (state.perfPopTimer) {
      clearTimeout(state.perfPopTimer);
      state.perfPopTimer = null;
    }
    if (state.optResetTimer) {
      clearTimeout(state.optResetTimer);
      state.optResetTimer = null;
    }
    stopLiveDurationTimer();
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
    state.pendingRenderData = null;
    if (state.observer) {
      state.observer.disconnect();
      state.observer = null;
    }
    if (state.themeObserver) {
      state.themeObserver.disconnect();
      state.themeObserver = null;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    if (state.eventsBound) {
      state.eventsBound = false;
      window.removeEventListener("popstate", onLocationChanged);
      window.removeEventListener("hashchange", onLocationChanged);
      window.removeEventListener("resize", onWindowResize);
      window.removeEventListener("focus", onHostWakeRefresh);
      document.removeEventListener("visibilitychange", onHostWakeRefresh);
      document.removeEventListener("keydown", onComposerKeyDown, true);
      document.removeEventListener("click", onComposerPointerClick, true);
      document.removeEventListener("input", onComposerInputEvent, true);
      document.removeEventListener("compositionend", onComposerInputEvent, true);
      document.removeEventListener("change", onComposerInputEvent, true);
      document.removeEventListener("paste", onComposerInputEvent, true);
      document.removeEventListener("cut", onComposerInputEvent, true);
    }
    if (state.historyPatched && window.history) {
      state.historyPatched = false;
      if (typeof state.origPushState === "function") {
        window.history.pushState = state.origPushState;
      }
      if (typeof state.origReplaceState === "function") {
        window.history.replaceState = state.origReplaceState;
      }
      state.origPushState = null;
      state.origReplaceState = null;
    }
    state.pending.forEach(function (entry) {
      clearTimeout(entry.timer);
      entry.reject(new Error("HUD 已卸载"));
    });
    state.pending.clear();

    removeAllByAttr(HUD_ATTR);
    removeAllByAttr(HUD_TOP_ATTR);
    cleanupLegacyMarquee();
    removeStyles();
    state.metrics = null;
    state.lastSubagentRenderKey = "";
    state.lastHostRunning = false;
    state.optimizeModelName = "";
    state.lastConversationId = "";
    state.hudEl = null;
    state.topEl = null;
    state.observedFooter = null;
    state.els = null;
  };

  function cleanupLegacyMarquee() {
    removeAllByAttr("data-studio-hud-marquee");
    var stale = document.querySelectorAll('[data-studio-hud-rel="1"], [data-studio-hud-marquee-active="1"]');
    for (var i = 0; i < stale.length; i++) {
      if (typeof stale[i].removeAttribute === "function") {
        stale[i].removeAttribute("data-studio-hud-rel");
        stale[i].removeAttribute("data-studio-hud-marquee-active");
      }
    }
  }

  cleanupLegacyMarquee();
  mountIfNeeded();
  startObserver();
})();
