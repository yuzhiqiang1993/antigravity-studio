  Object.assign(HUD_I18N["zh-CN"], {
    poolTitle: "账号池额度", poolLabel: "{name}池", poolShortLabel: "{name}池",
    poolFullName: "{name} 账号池", poolMembers: "可用 {count}",
    poolActiveBadge: "调度中", poolOffBadge: "调度已关闭",
    poolReserve: "每号预留 {n}%", poolOffFoot: "未扣除换号预留 · 仅供参考",
    poolFootCombined: "1 Pro = 100% · 各池独立计额",
    poolOff: "调度已关闭 · 仅供参考", poolMissing: "暂无额度数据", poolDetail: "点击查看双池明细",
    sbPoolTitle: "账号池额度", sbHostTitle: "宿主账号", sbHostLabel: "宿主",
    sbHostQuotaLabel: "额度", sbExpand: "展开左侧卡片", sbCollapse: "收起左侧卡片",
    sbLauncherText: "额度", sbLauncherShowTip: "显示左侧额度卡片", sbLauncherHideTip: "隐藏左侧额度卡片",
    sbSettingsTitle: "配置左侧额度卡片", cfgTitleSidebar: "左侧额度卡片",
    cfgStateCollapse: "收起", cfgStateExpand: "展开",
    cfgVisibleOn: "显示", cfgVisibleOff: "隐藏", cfgHideSidebar: "隐藏卡片",
    cfgContentLabel: "显示内容", cfgItemPool: "账号池", cfgItemHost: "宿主账号",
    cfgItemHostQuota: "宿主额度", cfgFamilyLabel: "模型族", cfgWindowLabel: "窗口",
    cfgFollow: "跟随", cfgBoth: "双池", cfgWinBoth: "5h + 周", cfgWinWeek: "周",
    cfgMembers: "可用数", cfgSyncHint: "实时同步至 Studio",
    cfgSubscriptionHint: "账号池仅在官方订阅时显示", cfgSaveFailed: "显示设置保存失败"
  });
  Object.assign(HUD_I18N["en-US"], {
    poolTitle: "Account pool quota", poolLabel: "{name}", poolShortLabel: "{name}",
    poolFullName: "{name} account pool", poolMembers: "{count} available",
    poolActiveBadge: "Active", poolOffBadge: "Paused",
    poolReserve: "{n}% reserved / account", poolOffFoot: "Threshold not deducted · Reference only",
    poolFootCombined: "1 Pro = 100% · Per pool",
    poolOff: "Scheduling off · Reference only", poolMissing: "No quota data", poolDetail: "Click for pool details",
    sbPoolTitle: "Account Pool", sbHostTitle: "Host Account", sbHostLabel: "Host",
    sbHostQuotaLabel: "Quota", sbExpand: "Expand sidebar card", sbCollapse: "Collapse sidebar card",
    sbLauncherText: "Quota", sbLauncherShowTip: "Show sidebar quota card", sbLauncherHideTip: "Hide sidebar quota card",
    sbSettingsTitle: "Configure sidebar quota card", cfgTitleSidebar: "Sidebar Quota Card",
    cfgStateCollapse: "Compact", cfgStateExpand: "Expanded",
    cfgVisibleOn: "Show", cfgVisibleOff: "Hide", cfgHideSidebar: "Hide card",
    cfgContentLabel: "Show", cfgItemPool: "Pool", cfgItemHost: "Host",
    cfgItemHostQuota: "Host quota", cfgFamilyLabel: "Family", cfgWindowLabel: "Window",
    cfgFollow: "Auto", cfgBoth: "Both", cfgWinBoth: "5h + Wk", cfgWinWeek: "Wk",
    cfgMembers: "Count", cfgSyncHint: "Synced with Studio",
    cfgSubscriptionHint: "Pool quota shows on official routes only", cfgSaveFailed: "Could not save display settings"
  });

  function openPoolDetailsFrom(anchor, focusFamily) {
    var e = state.els;
    if (!e || !e.poolData) return;
    var wasOpen = e.poolAnchor === anchor;
    closeAllHudPopovers();
    if (wasOpen) return;
    if (!e.poolDetails) e.poolDetails = buildPoolDetails();
    e.poolAnchor = anchor;
    e.poolFocusFamily = focusFamily || "";
    anchor.setAttribute("aria-expanded", "true");
    var pop = e.poolDetails.pop;
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    syncPortalTheme(pop);
    renderPoolDetails(e);
    alignPoolDetails(e);
    setHudPopoverOpen(pop, true);
  }

  // 账号池按 Pro 累加，可超过 100%。色阶与进度条只看池内剩余比例。
  function poolWindow(raw) {
    if (!raw || !(raw.capacity > 0) || !Number.isFinite(raw.remaining)) return null;
    var total = Math.round(raw.capacity * 100) / 100;
    var left = Math.min(total, Math.max(0, raw.remaining));
    var pct = left / total * 100;
    var exactNum = left === 0 ? 0 : Math.max(0.01, Math.round(left * 100) / 100);
    var compact = exactNum >= total || exactNum < 1 ? exactNum : Math.min(Math.round(exactNum), Math.max(1, Math.ceil(total) - 1));
    var ratio = left === 0 ? 0 : (pct >= 100 ? 100 : Math.max(1, Math.round(pct)));
    return {
      pct: pct, ratioText: ratio + "%", compactText: compact + "%",
      mainText: exactNum + "%", capText: "/ " + total + "%",
      exactText: exactNum + "% / " + total + "%",
      tone: pct >= 70 ? "ok" : (pct >= 30 ? "warn" : "danger")
    };
  }

  function resolveSlotFamilies(slot, families, active) {
    if (slot.family === "both") {
      var ordered = active === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
      return ordered.map(function (k) {
        return families.find(function (f) { return f.family === k; });
      }).filter(Boolean);
    }
    var target = slot.family || active;
    var match = families.find(function (f) { return f.family === target; });
    if (match) return [match];
    if (slot.family) return [{ family: slot.family, members: 0, available: 0, fiveHour: null, weekly: null }];
    return families.length ? [families[0]] : [];
  }

  function appendPoolSegment(container, item, slot, isBoth, off, idx) {
    var seg = el("span", "agy-studio-hud-pool-seg" + (idx > 0 ? " is-secondary-seg" : ""));
    seg.setAttribute("data-family", item.family);
    var dot = el("span", "agy-studio-hud-pool-dot" + (off ? " is-off" : ""));
    dot.setAttribute("aria-hidden", "true");
    seg.appendChild(dot);
    var full = item.family === "claude" ? "Claude" : "Gemini";
    var label = el("span", "agy-studio-hud-pool-label", isBoth ? full[0] : tHud("poolLabel", { name: full }));
    var short = el("span", "agy-studio-hud-pool-short", isBoth ? full[0] : tHud("poolShortLabel", { name: full[0] }));
    seg.appendChild(label);
    seg.appendChild(short);
    var fiveHour = slot.window !== "weekly" ? item.fiveHour : null;
    var weekly = slot.window !== "5h" ? item.weekly : null;
    var pair = el("span", "agy-studio-hud-quota-pair");
    populateInlineDualQuota(pair, { fiveHour: fiveHour, weekly: weekly }, "—", "");
    seg.appendChild(pair);
    var hasCount = item.members > 0;
    if (hasCount && pick(slot, "show_members", "showMembers")) {
      seg.appendChild(el("span", "agy-studio-hud-pool-members", item.available + "/" + item.members));
    }
    if (!off && hasCount && item.available < item.members) {
      var alertDot = el("span", "agy-studio-hud-pool-alert " + (item.available === 0 ? "is-danger" : "is-warn"));
      alertDot.setAttribute("aria-hidden", "true");
      seg.appendChild(alertDot);
    }
    container.appendChild(seg);
  }

  function buildPoolTooltip(items, slot, off) {
    var parts = items.map(function (item) {
      var name = item.family === "claude" ? "Claude" : "Gemini";
      var segTip = [tHud("poolFullName", { name: name })];
      var w5 = slot.window !== "weekly" ? item.fiveHour : null;
      var ww = slot.window !== "5h" ? item.weekly : null;
      if (w5) segTip.push("5h " + w5.exactText);
      if (ww) segTip.push(tHud("usageWeeklyShort") + " " + ww.exactText);
      if (!w5 && !ww) segTip.push(tHud("poolMissing"));
      if (item.members > 0) segTip.push(tHud("poolMembers", { count: item.available + "/" + item.members }));
      return segTip.join(" · ");
    });
    if (off) parts.push(tHud("poolOff"));
    parts.push(tHud("poolDetail"));
    return parts.join(" | ");
  }

  function parsePoolQuotaInput(data) {
    var input = pick(data, "pool_quota", "poolQuota");
    var hidden = Boolean(input && pick(input, "hidden"));
    var families = [];
    // 旧版或切换中的快照可能仍带上一轮的池数据，不能按模型名称推断订阅。
    var subscription = pick(data, "source_kind", "sourceKind") !== "empty" && pick(data.routing, "is_official", "isOfficial") === true;
    if (subscription && input && Array.isArray(input.families)) {
      input.families.forEach(function (raw) {
        if (!raw || (raw.family !== "gemini" && raw.family !== "claude")) return;
        var fiveHour = poolWindow(pick(raw, "five_hour", "fiveHour"));
        var weekly = poolWindow(raw.weekly);
        if (fiveHour || weekly) {
          families.push({ family: raw.family, fiveHour: fiveHour, weekly: weekly, available: raw.available, members: raw.members });
        }
      });
    }
    return {
      subscription: subscription,
      hidden: hidden,
      families: families,
      sidebar: input ? pick(input, "sidebar") : null,
      hostAccount: input ? String(pick(input, "host_account", "hostAccount") || "").trim() : "",
      hostQuota: input ? pick(input, "host_quota", "hostQuota") : null,
      active: input ? (pick(input, "active_family", "activeFamily") || "") : "",
      threshold: input ? numVal(pick(input, "threshold"), 0) : 0
    };
  }

  function renderPoolQuota(e, data) {
    var parsed = parsePoolQuotaInput(data);
    state.usesSubscription = parsed.subscription;
    if (parsed.sidebar) state.lastPoolPrefs = {
      hidden: parsed.hidden,
      sidebar: parsed.sidebar
    };
    var families = parsed.families;
    renderSidebarPanel(e, data, parsed);
    e.poolData = families.length ? { families: families, threshold: parsed.threshold, active: parsed.active } : null;
    if (e.poolAnchor) {
      if (!e.poolData) closePoolDetails(e);
      else renderPoolDetails(e);
    }
    renderQuotaPoolEmbedSection(e);
    if (typeof refreshDisplaySettingsPopoverIfOpen === "function") {
      refreshDisplaySettingsPopoverIfOpen();
    }
  }

  function createPoolDetailWindow(labelKey, fixedText) {
    var row = createQuotaPopoverWindowRow(labelKey, fixedText);
    var main = el("span", "agy-studio-hud-pool-win-main");
    var cap = el("span", "agy-studio-hud-pool-win-cap");
    row.pct.appendChild(main);
    row.pct.appendChild(cap);
    return { row: row.row, reset: row.reset, main: main, cap: cap, barFill: row.barFill };
  }

  function createPoolDetailBlock(familyKey, titleKey) {
    var block = el("div", "agy-studio-hud-quota-pool is-hidden");
    block.setAttribute("data-family", familyKey);
    var head = el("div", "agy-studio-hud-quota-pool-head");
    var titleWrap = el("span", "agy-studio-hud-pool-pop-name");
    var dot = el("span", "agy-studio-hud-pool-dot");
    dot.setAttribute("aria-hidden", "true");
    titleWrap.appendChild(dot);
    titleWrap.appendChild(bindI18n(el("span", "agy-studio-hud-quota-pool-name"), titleKey));
    var countBadge = el("span", "agy-studio-hud-pool-pop-count");
    head.appendChild(titleWrap);
    head.appendChild(countBadge);
    var wins = el("div", "agy-studio-hud-quota-wins");
    var fiveHour = createPoolDetailWindow("", "5h");
    var weekly = createPoolDetailWindow("usageWeeklyShort");
    wins.appendChild(fiveHour.row);
    wins.appendChild(weekly.row);
    block.appendChild(head);
    block.appendChild(wins);
    return { block: block, dot: dot, countBadge: countBadge, fiveHour: fiveHour, weekly: weekly };
  }

  function renderPoolFamilyBlocks(blocks, wrap, poolData, focusFamily, showRatio) {
    var off = poolData.threshold === 0;
    var lead = focusFamily === "claude" || (focusFamily !== "gemini" && poolData.active === "claude") ? "claude" : "gemini";
    var order = lead === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
    order.forEach(function (key) {
      var block = blocks[key];
      var family = poolData.families.find(function (item) { return item.family === key; });
      setClassFlag(block.block, "is-hidden", !family);
      if (!family) return;
      setClassFlag(block.dot, "is-off", off);
      setTextIfChanged(block.countBadge, tHud("poolMembers", { count: family.available + "/" + family.members }));
      var tone = !off && family.members > 0 ? (family.available === 0 ? "danger" : (family.available < family.members ? "warn" : "ok")) : "";
      applyQuotaTone(block.countBadge, tone);
      ["fiveHour", "weekly"].forEach(function (windowKey) {
        var slot = block[windowKey];
        var win = family[windowKey];
        setClassFlag(slot.row, "is-hidden", !win);
        if (!win) return;
        setTextIfChanged(slot.reset, showRatio ? win.ratioText : "");
        setClassFlag(slot.reset, "is-hidden", !showRatio);
        setTextIfChanged(slot.main, win.mainText);
        setTextIfChanged(slot.cap, " " + win.capText);
        applyQuotaTone(slot.main, win.tone);
        applyQuotaTone(slot.barFill, win.tone);
        slot.barFill.style.width = win.pct.toFixed(2) + "%";
      });
    });
    var first = blocks[order[0]];
    if (first && first.block.parentNode === wrap && wrap.firstChild !== first.block) {
      wrap.insertBefore(first.block, wrap.firstChild);
    }
  }

  function buildQuotaPoolEmbedSection() {
    var sec = el("div", "agy-studio-hud-quota-poolsec is-hidden");
    var head = el("div", "agy-studio-hud-qp-head");
    var left = el("span", "agy-studio-hud-qp-title-wrap");
    left.appendChild(bindI18n(el("span", "agy-studio-hud-qp-title"), "cfgItemPool"));
    var statusDot = el("span", "agy-studio-hud-sb-live-dot");
    var statusText = el("span", "agy-studio-hud-qp-status");
    left.appendChild(statusDot);
    left.appendChild(statusText);
    var reserve = el("span", "agy-studio-hud-qp-reserve");
    head.appendChild(left);
    head.appendChild(reserve);
    var wrap = el("div", "agy-studio-hud-quota-pools agy-studio-hud-qp-pools");
    var gemini = createPoolDetailBlock("gemini", "usageFamilyGemini");
    var claude = createPoolDetailBlock("claude", "usageFamilyClaude");
    wrap.appendChild(gemini.block);
    wrap.appendChild(claude.block);
    sec.appendChild(head);
    sec.appendChild(wrap);
    return { sec: sec, wrap: wrap, statusDot: statusDot, statusText: statusText, reserve: reserve, gemini: gemini, claude: claude };
  }

  function renderQuotaPoolEmbedSection(e) {
    if (!e || !e.quotaPoolSec) return;
    var embed = e.quotaPoolSec;
    var isSbAnchored = Boolean(e.quotaPop && e.quotaPop.getAttribute("data-sb-anchor") === "1");
    var hasPool = Boolean(!isSbAnchored && e.poolData && e.poolData.families && e.poolData.families.length);
    setClassFlag(embed.sec, "is-hidden", !hasPool);
    if (e.quotaFootText) {
      setTextIfChanged(e.quotaFootText, tHud(hasPool ? "poolFootCombined" : "quotaPopFoot"));
    }
    if (!hasPool) return;
    var off = e.poolData.threshold === 0;
    setClassFlag(embed.statusDot, "is-off", off);
    setTextIfChanged(embed.statusText, tHud(off ? "poolOffBadge" : "poolActiveBadge"));
    setTextIfChanged(embed.reserve, off ? tHud("poolOffFoot") : tHud("poolReserve", { n: e.poolData.threshold }));
    renderPoolFamilyBlocks(embed, embed.wrap, e.poolData, "", false);
  }

  function buildPoolDetails() {
    var pop = el("div", "agy-studio-hud-popover agy-studio-hud-quota-pop agy-studio-hud-pool-pop");
    pop.setAttribute("role", "dialog");
    pop.setAttribute("data-studio-hud-portal", "1");
    bindI18n(pop, "poolTitle", "aria-label");
    var head = el("div", "agy-studio-hud-pop-head agy-studio-hud-quota-head");
    head.appendChild(bindI18n(el("span", "agy-studio-hud-quota-title"), "poolTitle"));
    var statusBadge = el("span", "agy-studio-hud-pool-status");
    head.appendChild(statusBadge);
    var wrap = el("div", "agy-studio-hud-quota-pools");
    var gemini = createPoolDetailBlock("gemini", "usageFamilyGemini");
    var claude = createPoolDetailBlock("claude", "usageFamilyClaude");
    wrap.appendChild(gemini.block);
    wrap.appendChild(claude.block);
    var foot = el("div", "agy-studio-hud-quota-foot");
    foot.appendChild(el("span", "agy-studio-hud-pool-unit", "1 Pro = 100%"));
    var footReserve = el("span", "");
    foot.appendChild(footReserve);
    pop.appendChild(head);
    pop.appendChild(wrap);
    pop.appendChild(foot);
    return { pop: pop, wrap: wrap, statusBadge: statusBadge, gemini: gemini, claude: claude, footReserve: footReserve };
  }

  function renderPoolDetails(e) {
    var details = e.poolDetails;
    var threshold = e.poolData.threshold;
    var off = threshold === 0;
    setTextIfChanged(details.statusBadge, tHud(off ? "poolOffBadge" : "poolActiveBadge"));
    setClassFlag(details.statusBadge, "is-off", off);
    setTextIfChanged(details.footReserve, off ? tHud("poolOffFoot") : tHud("poolReserve", { n: threshold }));
    renderPoolFamilyBlocks(details, details.wrap, e.poolData, e.poolFocusFamily, true);
  }

  function alignPoolDetails(e) {
    if (!e || !e.poolAnchor) return;
    var rect = e.poolAnchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var width = Math.min(324, vw - 16);
    var pop = e.poolDetails.pop;
    pop.style.width = width + "px";
    var preferLeft = rect.left < 64 ? rect.left : (rect.left + rect.width / 2 - width / 2);
    pop.style.left = Math.round(Math.max(8, Math.min(preferLeft, vw - width - 8))) + "px";
    var above = rect.top > vh - rect.bottom;
    pop.style.top = above ? "auto" : (rect.bottom + 7) + "px";
    pop.style.bottom = above ? (vh - rect.top + 7) + "px" : "auto";
    pop.style.maxHeight = Math.max(0, (above ? rect.top : vh - rect.bottom) - 15) + "px";
  }

  function closePoolDetails(e) {
    if (!e || !e.poolAnchor) return;
    e.poolAnchor.setAttribute("aria-expanded", "false");
    e.poolAnchor = null;
    e.poolFocusFamily = "";
    setHudPopoverOpen(e.poolDetails.pop, false);
  }
