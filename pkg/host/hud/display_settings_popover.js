  function defaultSidebarPrefs() {
    return {
      enabled: true, show_pool_quota: true, pool_family: "both", pool_window: "",
      show_pool_members: true, show_host_account: true, show_account_quota: true
    };
  }

  function readCurrentDisplayPrefs() {
    var cur = state.lastPoolPrefs || {};
    // 自定义布局中省略的布尔字段代表关闭，缺省模型族代表跟随当前模型。
    var sb = cur.sidebar ? Object.assign({}, cur.sidebar) : defaultSidebarPrefs();
    return { hidden: Boolean(cur.hidden), sidebar: sb };
  }

  function commitDisplayPrefs(next) {
    var sb = next.sidebar;
    var hasAny = Boolean(sb && (sb.show_pool_quota || sb.show_host_account || sb.show_account_quota));
    var hidden = Boolean(next.hidden) || !sb.enabled || !hasAny;
    var payload = {
      hide_pool_quota: hidden,
      pool_sidebar: hidden ? readCurrentDisplayPrefs().sidebar : sb
    };
    // 乐观更新本地快照，让左侧卡片零延迟反馈，再经 Bridge 持久化并由 Studio 广播同步。
    if (state.metrics && typeof state.metrics === "object") {
      var prevPool = pick(state.metrics, "pool_quota", "poolQuota") || {};
      state.metrics = Object.assign({}, state.metrics, {
        pool_quota: Object.assign({}, prevPool, {
          hidden: payload.hide_pool_quota,
          sidebar: payload.pool_sidebar
        })
      });
      cancelPendingRenderRaf();
      renderMetrics(state.metrics);
    }
    if (typeof callBridge !== "function") return;
    callBridge("save_display_prefs", payload, 8000).catch(function () {
      if (!state.unmounted) showToast(tHud("cfgSaveFailed"));
    }).then(function () {
      if (!state.unmounted) requestMetrics(true);
    });
  }

  function createCfgCheckIcon() {
    var svg = svgEl("svg", {
      width: 10,
      height: 10,
      viewBox: "0 0 12 12",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    svg.appendChild(svgEl("path", { d: "M2.5 6.3 5 8.8 9.6 3.4" }));
    return svg;
  }

  function createCfgSegment(options, value, onSelect) {
    var seg = el("div", "agy-studio-hud-cfg-seg");
    options.forEach(function (opt) {
      var active = opt.value === value;
      var btn = el("button", "agy-studio-hud-cfg-seg-btn" + (active ? " is-active" : ""), opt.label);
      btn.type = "button";
      btn.setAttribute("aria-pressed", active ? "true" : "false");
      btn.addEventListener("click", function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        if (!active) onSelect(opt.value);
      });
      seg.appendChild(btn);
    });
    return seg;
  }

  function createCfgCheckOption(label, active, onToggle) {
    var btn = el("button", "agy-studio-hud-cfg-option" + (active ? " is-active" : ""));
    btn.type = "button";
    btn.setAttribute("aria-pressed", active ? "true" : "false");
    var box = el("span", "agy-studio-hud-cfg-check");
    box.appendChild(createCfgCheckIcon());
    btn.appendChild(box);
    btn.appendChild(el("span", "agy-studio-hud-cfg-opt-text", label));
    btn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      onToggle(!active);
    });
    return btn;
  }

  function createCfgSettingRow(label, controlEl) {
    var row = el("div", "agy-studio-hud-cfg-kv");
    row.appendChild(el("span", "agy-studio-hud-cfg-kv-label", label));
    row.appendChild(controlEl);
    return row;
  }

  function renderSidebarSettingsBody(body, prefs) {
    var sb = prefs.sidebar;
    var patchSb = function (p) {
      var nextSb = Object.assign({}, sb, p, { enabled: true });
      commitDisplayPrefs({ hidden: false, sidebar: nextSb });
    };

    var contentSec = el("div", "agy-studio-hud-cfg-section");
    contentSec.appendChild(el("div", "agy-studio-hud-cfg-section-title", tHud("cfgContentLabel")));
    var grid = el("div", "agy-studio-hud-cfg-options");
    grid.appendChild(createCfgCheckOption(tHud("cfgItemPool"), Boolean(sb.show_pool_quota), function (v) { patchSb({ show_pool_quota: v }); }));
    grid.appendChild(createCfgCheckOption(tHud("cfgItemHost"), Boolean(sb.show_host_account), function (v) { patchSb({ show_host_account: v }); }));
    grid.appendChild(createCfgCheckOption(tHud("cfgItemHostQuota"), Boolean(sb.show_account_quota), function (v) { patchSb({ show_account_quota: v }); }));
    contentSec.appendChild(grid);
    body.appendChild(contentSec);

    if (sb.show_pool_quota) {
      var poolSec = el("div", "agy-studio-hud-cfg-section agy-studio-hud-cfg-pool-rows");
      poolSec.appendChild(createCfgSettingRow(tHud("cfgFamilyLabel"), createCfgSegment([
        { value: "both", label: tHud("cfgBoth") },
        { value: "", label: tHud("cfgFollow") },
        { value: "gemini", label: "Gemini" },
        { value: "claude", label: "Claude" }
      ], sb.pool_family || "", function (v) { patchSb({ pool_family: v }); })));
      poolSec.appendChild(createCfgSettingRow(tHud("cfgWindowLabel"), createCfgSegment([
        { value: "", label: tHud("cfgWinBoth") },
        { value: "5h", label: "5h" },
        { value: "weekly", label: tHud("cfgWinWeek") }
      ], sb.pool_window || "", function (v) { patchSb({ pool_window: v }); })));
      poolSec.appendChild(createCfgSettingRow(tHud("cfgMembers"), createCfgSegment([
        { value: "on", label: tHud("cfgVisibleOn") },
        { value: "off", label: tHud("cfgVisibleOff") }
      ], sb.show_pool_members ? "on" : "off", function (v) { patchSb({ show_pool_members: v === "on" }); })));
      body.appendChild(poolSec);
    }
  }

  function renderDisplaySettingsContent() {
    var pop = state.displaySettingsPop;
    if (!pop) return;
    var prefs = readCurrentDisplayPrefs();
    var signature = JSON.stringify([prefs, state.language, state.usesSubscription]);
    if (pop.prefsSignature === signature) return;
    pop.prefsSignature = signature;
    pop.setAttribute("aria-label", tHud("cfgTitleSidebar"));
    while (pop.firstChild) pop.removeChild(pop.firstChild);

    var head = el("div", "agy-studio-hud-cfg-head");
    head.appendChild(el("span", "agy-studio-hud-cfg-title", tHud("cfgTitleSidebar")));
    head.appendChild(createCfgSegment([
      { value: "compact", label: tHud("cfgStateCollapse") },
      { value: "expanded", label: tHud("cfgStateExpand") }
    ], prefs.sidebar.expanded ? "expanded" : "compact", function (mode) {
      commitDisplayPrefs({
        hidden: false,
        sidebar: Object.assign({}, prefs.sidebar, { enabled: true, expanded: mode === "expanded" })
      });
    }));
    pop.appendChild(head);

    var body = el("div", "agy-studio-hud-cfg-body");
    renderSidebarSettingsBody(body, prefs);
    pop.appendChild(body);

    var foot = el("div", "agy-studio-hud-cfg-foot");
    var hintWrap = el("span", "agy-studio-hud-cfg-hint");
    if (state.usesSubscription) {
      var dot = el("span", "agy-studio-hud-cfg-sync-dot");
      dot.setAttribute("aria-hidden", "true");
      hintWrap.appendChild(dot);
    }
    hintWrap.appendChild(el("span", "", tHud(state.usesSubscription ? "cfgSyncHint" : "cfgSubscriptionHint")));
    var hideBtn = el("button", "agy-studio-hud-cfg-hide", tHud("cfgHideSidebar"));
    hideBtn.type = "button";
    hideBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      commitDisplayPrefs({ hidden: true, sidebar: prefs.sidebar });
      closeDisplaySettingsPopover();
    });
    foot.appendChild(hintWrap);
    foot.appendChild(hideBtn);
    pop.appendChild(foot);
  }

  function alignDisplaySettingsPopover() {
    var pop = state.displaySettingsPop;
    var anchor = state.displaySettingsAnchor;
    if (!pop || !anchor) return;
    var card = state.sidebarPanel && state.sidebarPanel.root;
    var rect = (card && typeof card.getBoundingClientRect === "function") ? card.getBoundingClientRect() : anchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var width = Math.min(300, vw - 16);
    pop.style.width = width + "px";
    pop.style.left = Math.round(Math.max(8, Math.min(rect.left, vw - width - 8))) + "px";
    var above = rect.top > vh - rect.bottom;
    pop.style.top = above ? "auto" : Math.round(rect.bottom + 8) + "px";
    pop.style.bottom = above ? Math.round(vh - rect.top + 8) + "px" : "auto";
    pop.style.maxHeight = Math.max(0, (above ? rect.top : vh - rect.bottom) - 16) + "px";
  }

  function openDisplaySettingsPopover(anchor) {
    var wasSame = Boolean(state.displaySettingsPop && state.displaySettingsPop.classList.contains("is-open") && state.displaySettingsAnchor === anchor);
    closeAllHudPopovers();
    if (wasSame) return;
    if (!state.displaySettingsPop) {
      var pop = el("div", "agy-studio-hud-popover agy-studio-hud-cfg-pop");
      pop.setAttribute("role", "dialog");
      pop.setAttribute("data-studio-hud-portal", "1");
      state.displaySettingsPop = pop;
    }
    state.displaySettingsAnchor = anchor;
    anchor.setAttribute("aria-expanded", "true");
    if (state.displaySettingsPop.parentNode !== document.body) {
      document.body.appendChild(state.displaySettingsPop);
    }
    syncPortalTheme(state.displaySettingsPop);
    renderDisplaySettingsContent();
    alignDisplaySettingsPopover();
    setHudPopoverOpen(state.displaySettingsPop, true);
  }

  function closeDisplaySettingsPopover() {
    if (state.displaySettingsAnchor) {
      state.displaySettingsAnchor.setAttribute("aria-expanded", "false");
      state.displaySettingsAnchor = null;
    }
    if (state.displaySettingsPop) {
      setHudPopoverOpen(state.displaySettingsPop, false);
    }
  }

  function refreshDisplaySettingsPopoverIfOpen() {
    if (state.displaySettingsPop && state.displaySettingsPop.classList.contains("is-open")) {
      if (!state.sidebarPanel || !state.sidebarPanel.root.isConnected || state.sidebarPanel.root.classList.contains("is-hidden")) {
        closeDisplaySettingsPopover();
        return;
      }
      renderDisplaySettingsContent();
      alignDisplaySettingsPopover();
    }
  }

  function destroyDisplaySettingsPopover() {
    closeDisplaySettingsPopover();
    if (state.displaySettingsPop && state.displaySettingsPop.parentNode) {
      state.displaySettingsPop.parentNode.removeChild(state.displaySettingsPop);
    }
    state.displaySettingsPop = null;
  }
