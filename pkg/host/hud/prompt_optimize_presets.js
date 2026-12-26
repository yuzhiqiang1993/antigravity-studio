  var OPT_PRESETS_STORAGE_KEY = "agy_studio_hud_opt_presets_v1";
  var OPT_SCENE_PRESETS = [
    { id: "minimal", nameKey: "optPresetMinimal", descKey: "optPresetMinimalDesc" },
    { id: "engineering", nameKey: "optPresetEngineering", descKey: "optPresetEngineeringDesc" },
    { id: "bugfix", nameKey: "optPresetBugfix", descKey: "optPresetBugfixDesc" },
    { id: "review", nameKey: "optPresetReview", descKey: "optPresetReviewDesc" },
    { id: "ui", nameKey: "optPresetUi", descKey: "optPresetUiDesc" },
    { id: "writing", nameKey: "optPresetWriting", descKey: "optPresetWritingDesc" }
  ];

  var OPT_PRESET_ID_SET = Object.create(null);
  for (var _pi = 0; _pi < OPT_SCENE_PRESETS.length; _pi += 1) {
    OPT_PRESET_ID_SET[OPT_SCENE_PRESETS[_pi].id] = true;
  }

  function hasCustomStudioOptimizePrompt() {
    return Boolean(pick(state.metrics, "optimize_custom", "optimizeCustom"));
  }

  function sanitizeOptPresetIds(list) {
    if (!Array.isArray(list) || list.length === 0) {
      return [];
    }
    var seen = Object.create(null);
    var out = [];
    for (var i = 0; i < list.length; i += 1) {
      var id = String(list[i] || "").trim().toLowerCase();
      if (!id || seen[id] || !OPT_PRESET_ID_SET[id]) {
        continue;
      }
      seen[id] = true;
      out.push(id);
    }
    return out;
  }

  function readStoredOptPresetIds() {
    try {
      var raw = window.localStorage && window.localStorage.getItem(OPT_PRESETS_STORAGE_KEY);
      if (!raw) {
        return [];
      }
      return sanitizeOptPresetIds(JSON.parse(raw));
    } catch (_) {
      return [];
    }
  }

  function writeStoredOptPresetIds(ids) {
    try {
      if (!window.localStorage) {
        return;
      }
      if (!ids || ids.length === 0) {
        window.localStorage.removeItem(OPT_PRESETS_STORAGE_KEY);
      } else {
        window.localStorage.setItem(OPT_PRESETS_STORAGE_KEY, JSON.stringify(ids));
      }
    } catch (_) {
      // 忽略受限宿主存储异常
    }
  }

  function getActiveOptimizePresetIds() {
    if (!Array.isArray(state.optPresetIds)) {
      state.optPresetIds = readStoredOptPresetIds();
    }
    return state.optPresetIds.slice();
  }

  function setActiveOptimizePresetIds(nextIds) {
    var clean = sanitizeOptPresetIds(nextIds);
    state.optPresetIds = clean;
    writeStoredOptPresetIds(clean);
    syncOptimizePresetTriggerState();
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open")) {
      renderOptimizePresetPopover();
    }
  }

  function toggleOptimizePresetId(id) {
    var cur = getActiveOptimizePresetIds();
    var idx = cur.indexOf(id);
    if (idx >= 0) {
      cur.splice(idx, 1);
    } else {
      cur.push(id);
    }
    setActiveOptimizePresetIds(cur);
  }

  function buildOptimizeMenuTrigger() {
    var btn = el("button", "agy-studio-hud-opt-menu-btn is-hidden");
    btn.type = "button";
    btn.setAttribute("aria-haspopup", "true");
    btn.setAttribute("aria-expanded", "false");
    btn.setAttribute("aria-label", tHud("optPresetAria"));
    btn.title = tHud("optPresetTip");
    var chev = svgEl("svg", {
      class: "agy-studio-hud-opt-chev",
      width: 9,
      height: 9,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    chev.appendChild(svgEl("path", { d: "M4 6l4 4 4-4" }));
    btn.appendChild(chev);
    var dot = el("span", "agy-studio-hud-opt-preset-dot is-hidden");
    btn.appendChild(dot);
    btn.addEventListener("mousedown", function (ev) {
      if (ev && typeof ev.preventDefault === "function") {
        ev.preventDefault();
      }
    });
    btn.addEventListener("click", function (ev) {
      if (ev) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      }
      toggleOptimizePresetPopover(btn);
    });
    return { optMenuBtn: btn, optPresetDot: dot };
  }

  function syncOptimizePresetTriggerState() {
    var els = state.els;
    if (!els || !els.optMenuBtn) {
      return;
    }
    var ids = getActiveOptimizePresetIds();
    var hasActive = ids.length > 0;
    var hud = state.hudEl;
    var tightHud = Boolean(hud && hud.classList && (hud.classList.contains("is-compact") || hud.classList.contains("is-minimal")));
    var optHidden = !els.optBtn || els.optBtn.classList.contains("is-hidden");
    var optLoading = Boolean(els.optBtn && els.optBtn.classList.contains("is-loading"));
    setClassFlag(els.optMenuBtn, "is-hidden", tightHud || optHidden || optLoading);
    setClassFlag(els.optMenuBtn, "has-presets", hasActive);
    if (els.optPresetDot) {
      setClassFlag(els.optPresetDot, "is-hidden", !hasActive);
    }
    var hasStudioCustom = hasCustomStudioOptimizePrompt();
    var label = hasActive
      ? tHud("optPresetActiveTip", { count: ids.length })
      : tHud(hasStudioCustom ? "optPresetCustomTip" : "optPresetDefaultTip");
    els.optMenuBtn.setAttribute("aria-label", label);
    els.optMenuBtn.title = label;
    if (els.optBtn) {
      setClassFlag(els.optBtn, "has-presets", hasActive);
    }
  }

  function ensureOptimizePresetPopover() {
    if (state.optPresetPop && state.optPresetPop.isConnected) {
      return state.optPresetPop;
    }
    var pop = el("div", "agy-studio-hud-opt-pop");
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.setAttribute("role", "dialog");
    pop.addEventListener("mousedown", function (ev) {
      if (ev && typeof ev.preventDefault === "function") {
        ev.preventDefault();
      }
    });
    pop.addEventListener("click", function (ev) {
      if (ev && typeof ev.stopPropagation === "function") {
        ev.stopPropagation();
      }
    });
    (document.body || document.documentElement).appendChild(pop);
    state.optPresetPop = pop;
    return pop;
  }

  function createOptSparkSvg(className) {
    var ico = svgEl("svg", {
      class: className || "",
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.6,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    ico.appendChild(svgEl("path", { d: "M8 1.75L9.45 6.05L13.75 7.5L9.45 8.95L8 13.25L6.55 8.95L2.25 7.5L6.55 6.05L8 1.75Z" }));
    return ico;
  }

  function createOptCheckSvg() {
    var ico = svgEl("svg", {
      viewBox: "0 0 12 12",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    ico.appendChild(svgEl("path", { d: "M2.5 6.3L4.9 8.7L9.5 3.6" }));
    return ico;
  }

  function positionOptimizePresetPopover(anchorEl, pop) {
    if (!pop) {
      return;
    }
    var rect = anchorEl && typeof anchorEl.getBoundingClientRect === "function"
      ? anchorEl.getBoundingClientRect()
      : null;
    if (!rect || (rect.width === 0 && rect.height === 0)) {
      return;
    }
    var vw = window.innerWidth || 1200;
    var vh = window.innerHeight || 800;
    var pad = 10;
    var gap = 10;
    var popW = pop.offsetWidth || Math.min(332, Math.max(220, vw - pad * 2));
    var popH = pop.offsetHeight || 248;
    var left = Math.min(vw - popW - pad, Math.max(pad, rect.right - popW));
    var spaceAbove = rect.top - gap - pad;
    var spaceBelow = vh - rect.bottom - gap - pad;
    var placeBelow = spaceAbove < popH && spaceBelow > spaceAbove;
    setClassFlag(pop, "is-below", placeBelow);
    pop.style.left = Math.round(left) + "px";
    pop.style.right = "auto";
    if (placeBelow) {
      pop.style.top = Math.round(Math.min(vh - pad - 48, rect.bottom + gap)) + "px";
      pop.style.bottom = "auto";
    } else {
      pop.style.bottom = Math.round(Math.max(pad, vh - rect.top + gap)) + "px";
      pop.style.top = "auto";
    }
  }

  function repositionOptimizePresetPopover() {
    if (!state.optPresetPop || !state.optPresetPop.classList.contains("is-open")) {
      return;
    }
    var anchor = state.optPresetAnchor || (state.els && (state.els.optMenuBtn || state.els.optBtn));
    positionOptimizePresetPopover(anchor, state.optPresetPop);
  }

  function buildOptimizePresetHeader(activeCount) {
    var head = el("div", "agy-studio-hud-opt-pop-head");
    var left = el("div", "agy-studio-hud-opt-pop-head-l");
    var hasStudioCustom = hasCustomStudioOptimizePrompt();
    left.appendChild(createOptSparkSvg("agy-studio-hud-opt-pop-ico"));
    left.appendChild(el("span", "agy-studio-hud-opt-pop-title", tHud("optPresetTitle")));
    if (activeCount > 0) {
      left.appendChild(el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetCount", { count: activeCount })));
    } else if (hasStudioCustom) {
      var customBadge = el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetCustom"));
      customBadge.title = tHud("optPresetCustomHint");
      left.appendChild(customBadge);
    } else {
      var defBadge = el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetDefault"));
      defBadge.title = tHud("optPresetDefaultHint");
      left.appendChild(defBadge);
    }
    head.appendChild(left);
    if (activeCount > 0) {
      var clearLabel = tHud(hasStudioCustom ? "optPresetClear" : "optPresetReset");
      var clearBtn = el("button", "agy-studio-hud-opt-pop-clear", clearLabel);
      clearBtn.type = "button";
      clearBtn.addEventListener("click", function () {
        setActiveOptimizePresetIds([]);
      });
      head.appendChild(clearBtn);
    } else {
      head.appendChild(el("span", "agy-studio-hud-opt-pop-hint", tHud(hasStudioCustom ? "optPresetCustomCombine" : "optPresetCombine")));
    }
    return head;
  }

  function buildOptimizePresetChip(preset, isOn) {
    var item = el("button", "agy-studio-hud-opt-pop-chip" + (isOn ? " is-active" : ""));
    item.type = "button";
    item.setAttribute("data-opt-preset", preset.id);
    item.setAttribute("aria-pressed", isOn ? "true" : "false");
    item.title = tHud(preset.descKey);
    var top = el("span", "agy-studio-hud-opt-pop-chip-top");
    top.appendChild(el("span", "agy-studio-hud-opt-pop-chip-name", tHud(preset.nameKey)));
    var check = el("span", "agy-studio-hud-opt-pop-chip-check");
    check.appendChild(createOptCheckSvg());
    top.appendChild(check);
    item.appendChild(top);
    item.appendChild(el("span", "agy-studio-hud-opt-pop-chip-desc", item.title));
    item.addEventListener("click", function () {
      toggleOptimizePresetId(preset.id);
    });
    return item;
  }

  function buildOptimizePresetFooter() {
    var foot = el("div", "agy-studio-hud-opt-pop-foot");
    var modelMeta = el("span", "agy-studio-hud-opt-pop-model", currentOptimizeModelLabel());
    modelMeta.title = tHud("optPresetModelTip");
    foot.appendChild(modelMeta);
    var runBtn = el("button", "agy-studio-hud-opt-pop-run");
    runBtn.type = "button";
    runBtn.appendChild(createOptSparkSvg());
    runBtn.appendChild(el("span", "", tHud("optPresetRun")));
    var shortcutBadge = typeof currentOptimizeShortcutBadge === "function" ? currentOptimizeShortcutBadge() : "";
    if (shortcutBadge) {
      runBtn.appendChild(el("kbd", "agy-studio-hud-opt-pop-run-kbd", shortcutBadge));
    }
    runBtn.addEventListener("click", function () {
      closeOptimizePresetPopover();
      handleOptimizeClick();
    });
    foot.appendChild(runBtn);
    return foot;
  }

  function renderOptimizePresetPopover() {
    var pop = ensureOptimizePresetPopover();
    syncPortalTheme(pop);
    while (pop.firstChild) {
      pop.removeChild(pop.firstChild);
    }
    var activeIds = getActiveOptimizePresetIds();
    var activeSet = Object.create(null);
    for (var i = 0; i < activeIds.length; i += 1) {
      activeSet[activeIds[i]] = true;
    }
    pop.appendChild(buildOptimizePresetHeader(activeIds.length));
    var grid = el("div", "agy-studio-hud-opt-pop-grid");
    for (var j = 0; j < OPT_SCENE_PRESETS.length; j += 1) {
      var preset = OPT_SCENE_PRESETS[j];
      grid.appendChild(buildOptimizePresetChip(preset, Boolean(activeSet[preset.id])));
    }
    pop.appendChild(grid);
    pop.appendChild(buildOptimizePresetFooter());
  }

  function closeOptimizePresetPopover() {
    state.optPresetAnchor = null;
    if (state.optPresetPop) {
      setHudPopoverOpen(state.optPresetPop, false);
      state.optPresetPop.classList.remove("is-below");
    }
    if (state.els && state.els.optMenuBtn) {
      state.els.optMenuBtn.classList.remove("is-open");
      state.els.optMenuBtn.setAttribute("aria-expanded", "false");
    }
  }

  function openOptimizePresetPopover(anchorEl) {
    if (state.unmounted) {
      return;
    }
    closeAllHudPopovers(state.optPresetPop || "optPresetPop");
    var resolvedAnchor = anchorEl || (state.els && (state.els.optMenuBtn || state.els.optBtn));
    state.optPresetAnchor = resolvedAnchor;
    var pop = ensureOptimizePresetPopover();
    renderOptimizePresetPopover();
    positionOptimizePresetPopover(resolvedAnchor, pop);
    setHudPopoverOpen(pop, true);
    if (state.els && state.els.optMenuBtn) {
      state.els.optMenuBtn.classList.add("is-open");
      state.els.optMenuBtn.setAttribute("aria-expanded", "true");
    }
  }

  function toggleOptimizePresetPopover(anchorEl) {
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open")) {
      closeOptimizePresetPopover();
      return;
    }
    openOptimizePresetPopover(anchorEl);
  }

  function destroyOptimizePresetPopover() {
    closeOptimizePresetPopover();
    if (state.optPresetPop && state.optPresetPop.parentNode) {
      state.optPresetPop.parentNode.removeChild(state.optPresetPop);
    }
    state.optPresetPop = null;
  }
