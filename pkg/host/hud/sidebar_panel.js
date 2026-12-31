  var HUD_SIDEBAR_ATTR = "data-studio-hud-sidebar";

  function isSidebarNodeHidden(node) {
    if (!node || (node.nodeType !== undefined && node.nodeType !== 1) || hasHiddenClass(node)) return true;
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(node) : null;
      if (cs && (cs.display === "none" || cs.visibility === "hidden")) return true;
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  function isLikelySidebarBox(node, footer) {
    if (!node || !node.tagName || node === document.body || node === document.documentElement) return false;
    if (footer && node.contains(footer)) return false;
    if (isSidebarNodeHidden(node)) return false;
    if (typeof node.getBoundingClientRect !== "function") return false;
    var rect = node.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return false;
    var vw = window.innerWidth || 1200;
    var vh = window.innerHeight || 600;
    var right = typeof rect.right === "number" ? rect.right : (rect.left + rect.width);
    var maxW = Math.min(Math.max(240, vw - 140), Math.max(760, vw * 0.6));
    return rect.left >= -24 && rect.left <= 48 && right >= 120 && rect.width >= 140 && rect.width <= maxW && rect.height >= Math.min(280, vh * 0.55);
  }

  function isFlexColumnOrNav(node) {
    var tag = node.tagName;
    if (tag === "ASIDE" || tag === "NAV") return true;
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(node) : null;
      return Boolean(cs && String(cs.display || "").indexOf("flex") >= 0 && cs.flexDirection === "column");
    } catch (_) {
      return false;
    }
  }

  function findSidebarRoot(footer) {
    var explicit = document.querySelector('[data-testid="app-sidebar"], [data-studio-sidebar-anchor="1"]');
    if (explicit && (!footer || !explicit.contains(footer)) && !isSidebarNodeHidden(explicit)) {
      return explicit;
    }
    var row = pickVisibleMatch(document.querySelectorAll('[data-testid="conversation-row-sidebar"]'));
    var best = null;
    var bestWithAnchor = null;
    var cur = row ? row.parentElement : null;
    for (var depth = 0; cur && depth < 14; depth++, cur = cur.parentElement) {
      if (!isLikelySidebarBox(cur, footer)) continue;
      if (!bestWithAnchor) {
        var match = findSidebarSettingsMatch(cur);
        if (match && match.anchor) bestWithAnchor = cur;
      }
      if (!best || (isFlexColumnOrNav(cur) && !isFlexColumnOrNav(best))) best = cur;
    }
    if (bestWithAnchor) return bestWithAnchor;
    if (best) return best;
    var fallbacks = document.querySelectorAll('aside, nav, [data-testid*="sidebar"]');
    for (var i = 0; i < fallbacks.length; i++) {
      if (isLikelySidebarBox(fallbacks[i], footer)) return fallbacks[i];
    }
    return null;
  }

  function findSidebarSettingsMatch(sidebar) {
    var sRect = typeof sidebar.getBoundingClientRect === "function" ? sidebar.getBoundingClientRect() : null;
    var buttons = sidebar.querySelectorAll('button, [role="button"], a');
    var matched = null;
    for (var i = buttons.length - 1; i >= 0; i--) {
      var btn = buttons[i];
      if (!btn || isSidebarNodeHidden(btn)) continue;
      if (btn.closest && btn.closest("[" + HUD_SIDEBAR_ATTR + '="1"]')) continue;
      var tid = String(btn.getAttribute("data-testid") || "").toLowerCase();
      var aria = String(btn.getAttribute("aria-label") || "").trim().toLowerCase();
      var text = String(btn.textContent || "").trim().toLowerCase();
      var cleanText = text.replace(/^[^a-z\u00c0-\u024f\u0400-\u04ff\u3040-\u30ff\u4e00-\u9fff\uac00-\ud7af]+/, "").trim();
      var isSettings = tid.indexOf("setting") >= 0
        || aria === "settings" || aria === "设置" || aria === "設定" || aria === "설정" || aria === "configuración" || aria === "configurações" || aria === "pengaturan" || aria === "cài đặt" || aria === "настройки"
        || cleanText === "settings" || cleanText === "设置" || cleanText === "設定" || cleanText === "설정" || cleanText === "configuración" || cleanText === "configurações" || cleanText === "pengaturan" || cleanText === "cài đặt" || cleanText === "настройки";
      if (!isSettings) continue;
      if (sRect && sRect.height > 0 && typeof btn.getBoundingClientRect === "function") {
        var bRect = btn.getBoundingClientRect();
        var sBottom = typeof sRect.bottom === "number" ? sRect.bottom : (sRect.top + sRect.height);
        var bBottom = typeof bRect.bottom === "number" ? bRect.bottom : (bRect.top + bRect.height);
        if (bRect && bBottom > 0 && bBottom < sBottom - 140) continue;
      }
      matched = btn;
      break;
    }
    if (!matched) return null;
    var direct = directChildOf(sidebar, matched);
    var anchor = direct && direct !== sidebar && !(typeof direct.querySelector === "function" && direct.querySelector('[data-testid="conversation-row-sidebar"]'))
      ? direct : null;
    return { btn: matched, anchor: anchor };
  }

  function findSidebarSettingsAnchor(sidebar) {
    var m = findSidebarSettingsMatch(sidebar);
    return m ? m.anchor : null;
  }

  function createSidebarLayersIcon() {
    var icon = svgEl("svg", { width: 13, height: 13, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": 1.85, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    icon.appendChild(svgEl("path", { d: "M12 2 2 7l10 5 10-5-10-5Z" }));
    icon.appendChild(svgEl("path", { d: "M2 17l10 5 10-5" }));
    icon.appendChild(svgEl("path", { d: "M2 12l10 5 10-5" }));
    return icon;
  }

  function ensureSidebarLauncher() {
    if (state.sidebarLauncher) return state.sidebarLauncher;
    var btn = el("button", "agy-studio-hud-sb-launcher is-hidden");
    btn.type = "button";
    btn.setAttribute("data-studio-hud-sb-launcher", "1");
    btn.appendChild(createSidebarLayersIcon());
    var label = bindI18n(el("span", "agy-studio-hud-sb-launcher-label"), "sbLauncherText");
    btn.appendChild(label);
    btn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      var prefs = readCurrentDisplayPrefs();
      var sb = prefs.sidebar;
      var hasAny = Boolean(sb && (sb.show_pool_quota || sb.show_host_account || sb.show_account_quota));
      var currentlyHidden = Boolean(prefs.hidden || !sb || !sb.enabled || !hasAny);
      if (currentlyHidden) {
        var nextSb = hasAny ? Object.assign({}, sb, { enabled: true }) : defaultSidebarPrefs();
        commitDisplayPrefs({ hidden: false, sidebar: nextSb });
      } else {
        commitDisplayPrefs({ hidden: true, sidebar: sb });
      }
    });
    state.sidebarLauncher = { btn: btn, label: label, ro: null, watched: null, watchedBtn: null };
    return state.sidebarLauncher;
  }

  function alignSidebarLauncher() {
    var launcher = state.sidebarLauncher;
    if (!launcher || state.unmounted) return;
    var sidebar = findSidebarRoot(state.observedFooter);
    var match = sidebar ? findSidebarSettingsMatch(sidebar) : null;
    if (!sidebar || !match || !document.body) {
      setClassFlag(launcher.btn, "is-hidden", true);
      return;
    }
    var sRect = typeof sidebar.getBoundingClientRect === "function" ? sidebar.getBoundingClientRect() : null;
    var bRect = typeof match.btn.getBoundingClientRect === "function" ? match.btn.getBoundingClientRect() : null;
    if (!sRect || !bRect || !(sRect.width > 0) || !(bRect.height > 0)) {
      setClassFlag(launcher.btn, "is-hidden", true);
      return;
    }
    if (launcher.btn.parentNode !== document.body) {
      document.body.appendChild(launcher.btn);
    }
    var sRight = typeof sRect.right === "number" ? sRect.right : (sRect.left + sRect.width);
    var left = Math.round(Math.max(40, sRight - 10)) + "px";
    var top = Math.round(bRect.top + (bRect.height - 24) / 2) + "px";
    if (launcher.btn.style.left !== left) launcher.btn.style.left = left;
    if (launcher.btn.style.top !== top) launcher.btn.style.top = top;
    setClassFlag(launcher.btn, "is-hidden", false);
    syncPortalTheme(launcher.btn);
    if (typeof ResizeObserver === "function" && (launcher.watched !== sidebar || launcher.watchedBtn !== match.btn)) {
      if (launcher.ro) launcher.ro.disconnect();
      launcher.ro = new ResizeObserver(alignSidebarLauncher);
      launcher.ro.observe(sidebar);
      launcher.ro.observe(match.btn);
      launcher.watched = sidebar;
      launcher.watchedBtn = match.btn;
    }
  }

  function syncSidebarOnDomChange() {
    if (state.unmounted || !state.els) return;
    if (state.sidebarLauncher) alignSidebarLauncher();
    var wantCard = Boolean(state.lastPoolPrefs && !state.lastPoolPrefs.hidden && state.lastPoolPrefs.sidebar && state.lastPoolPrefs.sidebar.enabled);
    if (wantCard && state.metrics && (!state.sidebarPanel || !state.sidebarPanel.root.isConnected)) {
      renderPoolQuota(state.els, state.metrics);
    }
  }

  function syncSidebarLauncher(userHidden) {
    if (state.unmounted) return;
    var launcher = ensureSidebarLauncher();
    var active = !userHidden;
    setClassFlag(launcher.btn, "is-active", active);
    launcher.btn.setAttribute("aria-pressed", String(active));
    var tip = tHud(active ? "sbLauncherHideTip" : "sbLauncherShowTip");
    launcher.btn.title = tip;
    launcher.btn.setAttribute("aria-label", tip);
    alignSidebarLauncher();
  }

  function createSidebarSettingsIcon() {
    var icon = svgEl("svg", { width: 11.5, height: 11.5, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": 2, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    icon.appendChild(svgEl("path", { d: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M2 14h4M10 8h4M18 16h4" }));
    return icon;
  }

  function buildSidebarHeader() {
    var head = el("div", "agy-studio-hud-sb-topbar");
    var headLeft = el("button", "agy-studio-hud-sb-toggle");
    headLeft.type = "button";
    headLeft.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      var prefs = readCurrentDisplayPrefs();
      prefs.sidebar.expanded = !prefs.sidebar.expanded;
      commitDisplayPrefs(prefs);
    });
    var titleEl = bindI18n(el("span", "agy-studio-hud-sb-title"), "sbPoolTitle");
    var statusDot = el("span", "agy-studio-hud-sb-live-dot");
    var statusText = el("span", "agy-studio-hud-sb-status-text");
    headLeft.appendChild(titleEl);
    headLeft.appendChild(statusDot);
    headLeft.appendChild(statusText);
    var summary = el("span", "agy-studio-hud-sb-summary");
    headLeft.appendChild(summary);

    var settingsBtn = el("button", "agy-studio-hud-sb-gear");
    settingsBtn.type = "button";
    settingsBtn.setAttribute("aria-haspopup", "dialog");
    settingsBtn.setAttribute("aria-expanded", "false");
    bindI18n(settingsBtn, "sbSettingsTitle", "title");
    bindI18n(settingsBtn, "sbSettingsTitle", "aria-label");
    settingsBtn.appendChild(createSidebarSettingsIcon());
    settingsBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof openDisplaySettingsPopover === "function") {
        openDisplaySettingsPopover(settingsBtn);
      }
    });
    head.appendChild(headLeft);
    head.appendChild(settingsBtn);
    return { head, titleEl, statusDot, statusText, settingsBtn, summary, toggle: headLeft };
  }

  function buildSidebarPanel() {
    var root = el("div", "agy-studio-hud-sidebar is-hidden");
    root.setAttribute(HUD_SIDEBAR_ATTR, "1");
    root.setAttribute("data-theme", detectTheme());

    var header = buildSidebarHeader();
    var poolBtn = el("button", "agy-studio-hud-sb-pool-sec is-hidden");
    poolBtn.type = "button";
    poolBtn.setAttribute("aria-haspopup", "dialog");
    poolBtn.setAttribute("aria-expanded", "false");
    var poolRows = el("div", "agy-studio-hud-sb-pool-rows");
    poolBtn.appendChild(poolRows);
    bindPopoverActivation(poolBtn, function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      openPoolDetailsFrom(poolBtn, "");
    });

    var divider = el("div", "agy-studio-hud-sb-divider is-hidden");
    var accSec = el("div", "agy-studio-hud-sb-acc-sec is-hidden");

    var hostRow = el("div", "agy-studio-hud-sb-row agy-studio-hud-sb-row-host is-hidden");
    var hostKey = bindI18n(el("span", "agy-studio-hud-sb-k"), "sbHostLabel");
    var hostVal = el("span", "agy-studio-hud-sb-v");
    hostRow.appendChild(hostKey);
    hostRow.appendChild(hostVal);

    var quotaBtn = el("button", "agy-studio-hud-sb-row agy-studio-hud-sb-quota-btn is-hidden");
    quotaBtn.type = "button";
    quotaBtn.appendChild(bindI18n(el("span", "agy-studio-hud-sb-k"), "sbHostQuotaLabel"));
    var quotaRight = el("span", "agy-studio-hud-sb-qright");
    var quotaPair = el("span", "agy-studio-hud-quota-pair");
    quotaRight.appendChild(quotaPair);
    quotaBtn.appendChild(quotaRight);
    bindPopoverActivation(quotaBtn, function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      openSidebarAccountQuotaPopover(quotaBtn);
    });

    accSec.appendChild(hostRow);
    accSec.appendChild(quotaBtn);
    var bodyWrap = el("div", "agy-studio-hud-sb-collapse");
    var bodyInner = el("div", "agy-studio-hud-sb-collapse-inner");
    bodyInner.appendChild(poolBtn);
    bodyInner.appendChild(divider);
    bodyInner.appendChild(accSec);
    bodyWrap.appendChild(bodyInner);
    root.appendChild(header.head);
    root.appendChild(bodyWrap);
    return {
      ...header, root, bodyWrap, poolBtn, poolRows,
      divider: divider, accSec: accSec,
      hostRow: { row: hostRow, key: hostKey, val: hostVal },
      quotaBtn: quotaBtn, quotaPair: quotaPair
    };
  }

  function openSidebarAccountQuotaPopover(anchor) {
    var els = state.els;
    var hostQ = state.lastHostQuotaState;
    if (!els || !els.quotaPop || !hostQ || !hostQ.hasAny) return;
    var wasOpen = els.quotaPop.classList.contains("is-open") && els.quotaPop.getAttribute("data-sb-anchor") === "1";
    closeAllHudPopovers();
    if (wasOpen) return;
    var pop = els.quotaPop;
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    syncPortalTheme(pop);
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.setAttribute("data-sb-anchor", "1");
    pop.classList.add("is-sb-fixed");
    if (state.metrics && typeof renderQuotaPopoverContent === "function") {
      renderQuotaPopoverContent(els, state.metrics, hostQ);
    }
    var rect = anchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var w = Math.min(324, vw - 16);
    pop.style.width = w + "px";
    pop.style.left = Math.round(Math.max(8, Math.min(rect.left, vw - w - 8))) + "px";
    pop.style.right = "auto";
    pop.style.bottom = Math.max(8, Math.round(vh - rect.top + 8)) + "px";
    setHudPopoverOpen(pop, true);
    if (typeof ensureQuotaRefreshTimer === "function") ensureQuotaRefreshTimer();
  }

  function restoreQuotaPopoverIfPortaled() {
    var els = state.els;
    if (!els || !els.quotaPop || els.quotaPop.getAttribute("data-sb-anchor") !== "1") return;
    var pop = els.quotaPop;
    pop.removeAttribute("data-sb-anchor");
    pop.removeAttribute("data-studio-hud-portal");
    pop.classList.remove("is-sb-fixed");
    pop.style.width = "";
    pop.style.bottom = "";
    if (els.topInner && pop.parentNode !== els.topInner) {
      els.topInner.appendChild(pop);
    }
  }

  function mountSidebarPanelIfNeeded() {
    if (state.unmounted) return false;
    var sidebar = findSidebarRoot(state.observedFooter);
    if (!sidebar) {
      if (state.sidebarPanel && state.sidebarPanel.root.parentNode) {
        state.sidebarPanel.root.parentNode.removeChild(state.sidebarPanel.root);
      }
      return false;
    }
    if (!state.sidebarPanel) {
      state.sidebarPanel = buildSidebarPanel();
    }
    var panel = state.sidebarPanel.root;
    var before = findSidebarSettingsAnchor(sidebar);
    if (panel.parentNode !== sidebar || (before && panel.nextSibling !== before)) {
      if (before && before.parentNode === sidebar) sidebar.insertBefore(panel, before);
      else sidebar.appendChild(panel);
      syncPortalTheme(panel);
    }
    return true;
  }

  function buildSidebarPoolFamilyRow(item, slot, off) {
    var row = el("div", "agy-studio-hud-sb-fam-row");
    row.setAttribute("data-family", item.family);
    var left = el("span", "agy-studio-hud-sb-pool-fam");
    left.appendChild(el("span", "agy-studio-hud-pool-dot" + (off ? " is-off" : "")));
    var full = tHud(item.family === "claude" ? "usageFamilyClaude" : "usageFamilyGemini");
    left.appendChild(el("span", "agy-studio-hud-sb-fam-name", full));
    left.appendChild(el("span", "agy-studio-hud-sb-fam-short", full[0]));
    row.appendChild(left);

    var right = el("span", "agy-studio-hud-sb-fam-right");
    var fiveHour = slot.window !== "weekly" ? item.fiveHour : null;
    var weekly = slot.window !== "5h" ? item.weekly : null;
    var pair = el("span", "agy-studio-hud-quota-pair");
    populateInlineDualQuota(pair, { fiveHour: fiveHour, weekly: weekly }, "—", "");
    right.appendChild(pair);
    if (item.members > 0 && slot.show_members) {
      var mEl = el("span", "agy-studio-hud-sb-fam-meta", item.available + "/" + item.members);
      if (!off && item.available < item.members) {
        mEl.classList.add(item.available === 0 ? "is-danger" : "is-warn");
      }
      right.appendChild(mEl);
    }
    row.appendChild(right);
    return row;
  }

  function renderSidebarPoolSection(panel, cfg, families, active, threshold) {
    var showPool = Boolean(pick(cfg, "show_pool_quota", "showPoolQuota")) && families.length > 0;
    setClassFlag(panel.poolBtn, "is-hidden", !showPool);
    var off = threshold === 0;
    setClassFlag(panel.statusDot, "is-off", off);
    setClassFlag(panel.statusDot, "is-hidden", !showPool);
    setTextIfChanged(panel.statusText, showPool ? tHud(off ? "poolOffBadge" : "poolActiveBadge") : "");
    setClassFlag(panel.statusText, "is-off", off);
    setClassFlag(panel.root, "has-pool", showPool);
    if (!showPool) {
      panel.poolSig = "";
      panel.poolBtn.title = "";
      panel.poolBtn.removeAttribute("aria-label");
      while (panel.summary.firstChild) panel.summary.removeChild(panel.summary.firstChild);
      while (panel.poolRows.firstChild) panel.poolRows.removeChild(panel.poolRows.firstChild);
      return false;
    }
    var slot = {
      family: pick(cfg, "pool_family", "poolFamily") || "",
      window: pick(cfg, "pool_window", "poolWindow") || "",
      show_members: Boolean(pick(cfg, "show_pool_members", "showPoolMembers"))
    };
    var items = resolveSlotFamilies(slot, families, active);
    var tip = buildPoolTooltip(items, slot, off);
    var sig = tip + "|" + slot.show_members + "|" + slot.window + "|" + off;
    if (panel.poolSig === sig) return true;
    panel.poolSig = sig;
    while (panel.summary.firstChild) panel.summary.removeChild(panel.summary.firstChild);
    if (items.length) appendPoolSegment(panel.summary, items[0], slot, false, off, 0);
    panel.poolBtn.title = tip;
    panel.poolBtn.setAttribute("aria-label", tip);
    while (panel.poolRows.firstChild) panel.poolRows.removeChild(panel.poolRows.firstChild);
    items.forEach(function (item) {
      panel.poolRows.appendChild(buildSidebarPoolFamilyRow(item, slot, off));
    });
    return true;
  }

  function resolveSidebarHostQuotaState(data, parsed) {
    if (parsed && parsed.hostQuota) {
      return buildQuotaStateFromSummary(parsed.hostQuota, parsed.active || "");
    }
    // 兼容旧版快照未单独下发 host_quota 时：仅在非接力、非 BYOK 场景复用会话单号额度，避免误显示接力号额度。
    var routing = data ? pick(data, "routing") : null;
    var isByok = Boolean(routing && pick(routing, "is_official", "isOfficial") === false);
    var isRelayed = Boolean(routing && pick(routing, "is_relayed", "isRelayed"));
    if (isByok || isRelayed) return null;
    var qData = data ? pick(data, "quota") : null;
    return qData ? buildQuotaStateFromSummary(qData, parsed ? parsed.active : "") : null;
  }

  function renderSidebarAccountSection(panel, cfg, data, parsed) {
    var showHost = Boolean(pick(cfg, "show_host_account", "showHostAccount"));
    var showQuota = Boolean(pick(cfg, "show_account_quota", "showAccountQuota"));
    var routing = data ? pick(data, "routing") : null;
    var privacy = detectHostPrivacyMode(data);
    var hostEmail = String(
      (parsed && parsed.hostAccount) ||
      (routing && pick(routing, "host_account_email", "hostAccountEmail")) ||
      (parsed && parsed.hostQuota && pick(parsed.hostQuota, "account_email", "accountEmail")) ||
      ""
    ).trim();
    var maskedHost = hostEmail ? (privacy && hostEmail.indexOf("@") > 0 ? maskHudEmail(hostEmail) : hostEmail) : "";

    if (maskedHost && parsed && (parsed.hostDisabled || parsed.hostExcluded)) {
      maskedHost = tHud(parsed.hostDisabled ? "hostDisabled" : "hostExcluded") + " · " + maskedHost;
    }
    var hostVis = Boolean(showHost && maskedHost);
    if (hostVis) {
      setTextIfChanged(panel.hostRow.val, maskedHost);
      panel.hostRow.row.title = maskedHost;
    } else {
      setTextIfChanged(panel.hostRow.val, "");
      panel.hostRow.row.title = "";
    }
    setClassFlag(panel.hostRow.row, "is-hidden", !hostVis);

    var hostQ = showQuota ? resolveSidebarHostQuotaState(data, parsed) : null;
    state.lastHostQuotaState = hostQ;
    var activePool = hostQ && hostQ.activePool;
    var quotaVis = Boolean(showQuota && activePool && (activePool.fiveHour || activePool.weekly));
    setClassFlag(panel.quotaBtn, "is-hidden", !quotaVis);
    if (quotaVis) {
      populateInlineDualQuota(panel.quotaPair, activePool, "", "");
      panel.quotaBtn.title = tHud("quotaClickTip");
    }
    var anyAcc = hostVis || quotaVis;
    setClassFlag(panel.accSec, "is-hidden", !anyAcc);
    return { any: anyAcc, hasQuota: quotaVis, maskedHost: maskedHost };
  }

  function hideSidebarPanel() {
    state.lastHostQuotaState = null;
    if (state.sidebarPanel) setClassFlag(state.sidebarPanel.root, "is-hidden", true);
  }

  function renderSidebarPanel(e, data, parsed) {
    var cfg = parsed && parsed.sidebar;
    var hasCfgItems = Boolean(cfg && (
      pick(cfg, "show_pool_quota", "showPoolQuota") ||
      pick(cfg, "show_host_account", "showHostAccount") ||
      pick(cfg, "show_account_quota", "showAccountQuota")
    ));
    var userHidden = Boolean(parsed.hidden || !cfg || !cfg.enabled || !hasCfgItems);
    syncSidebarLauncher(userHidden);
    if (userHidden) {
      hideSidebarPanel();
      return false;
    }
    if (!mountSidebarPanelIfNeeded() || !state.sidebarPanel) {
      state.lastHostQuotaState = null;
      return false;
    }
    var panel = state.sidebarPanel;
    var hasPool = renderSidebarPoolSection(panel, cfg, parsed.families, parsed.active, parsed.threshold);
    var accState = renderSidebarAccountSection(panel, cfg, data, parsed);
    setTextIfChanged(panel.titleEl, tHud(hasPool ? "sbPoolTitle" : "sbHostTitle"));
    if (!hasPool) {
      setTextIfChanged(panel.statusText, accState.maskedHost || "");
    }
    var visible = hasPool || accState.any;
    var expanded = Boolean(cfg.expanded);
    setClassFlag(panel.root, "is-collapsed", !expanded);
    if (panel.bodyWrap) panel.bodyWrap.setAttribute("aria-hidden", String(!expanded));
    panel.toggle.setAttribute("aria-expanded", String(expanded));
    panel.toggle.title = tHud(expanded ? "sbCollapse" : "sbExpand");
    panel.toggle.setAttribute("aria-label", panel.toggle.title);
    if ((!expanded || !hasPool) && e.poolAnchor === panel.poolBtn) closePoolDetails(e);
    if ((!expanded || !accState.hasQuota) && e.quotaPop && e.quotaPop.getAttribute("data-sb-anchor") === "1") closeAllHudPopovers();
    setClassFlag(panel.divider, "is-hidden", !(hasPool && accState.any));
    setClassFlag(panel.root, "is-hidden", !visible);
    if (visible) syncPortalTheme(panel.root);
    alignSidebarLauncher();
    return visible && hasPool;
  }

  function destroySidebarPanel() {
    state.lastHostQuotaState = null;
    if (state.sidebarLauncher) {
      if (state.sidebarLauncher.ro) state.sidebarLauncher.ro.disconnect();
      if (state.sidebarLauncher.btn.parentNode) state.sidebarLauncher.btn.parentNode.removeChild(state.sidebarLauncher.btn);
      state.sidebarLauncher = null;
    }
    if (state.sidebarPanel && state.sidebarPanel.root.parentNode) {
      state.sidebarPanel.root.parentNode.removeChild(state.sidebarPanel.root);
    }
    state.sidebarPanel = null;
    removeAllByAttr(HUD_SIDEBAR_ATTR);
    removeAllByAttr("data-studio-hud-sb-launcher");
  }
