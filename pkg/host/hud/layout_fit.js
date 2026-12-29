  function ensureHudPieceWidths() {
    if (!state.hudPieceWidths) {
      state.hudPieceWidths = {
        avgFull: 0,
        avgTrim1: 0,
        avgTrim2: 0,
        avgItem2: 0,
        ctxFull: 0,
        ctxNarrow: 0,
        ctxCompact: 0,
        sep: 9,
        opt: 24
      };
    }
    return state.hudPieceWidths;
  }

  function readReasonableChildWidth(el, maxW) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    var w = readBoxWidth(el);
    return (w > 0 && w < maxW) ? Math.ceil(w) : 0;
  }

  function recordVisibleHudPieceWidths(hud, containerW) {
    var pw = ensureHudPieceWidths();
    var els = state.els || {};
    var bound = containerW > 0 ? containerW : 2000;

    if (els.sessionAvg && !hud.classList.contains("is-hide-avg") && !hud.classList.contains("is-narrow") && !hud.classList.contains("is-hud-clipped")) {
      var avgW = readUnclippedSessionAvgWidth(els.sessionAvg);
      if (avgW > 0 && avgW < bound * 1.5) {
        var items = els.sessionAvgItems || [];
        var w0 = items[0] ? readReasonableChildWidth(items[0].wrap, bound) : 0;
        var w1 = items[1] ? readReasonableChildWidth(items[1].wrap, bound) : 0;
        var w2 = items[2] ? readReasonableChildWidth(items[2].wrap, bound) : 0;
        if (w2 > 0) {
          pw.avgItem2 = w2;
        }
        if (hud.classList.contains("is-trim-avg-2")) {
          pw.avgTrim2 = avgW;
          var baseW2 = Math.max(40, w0 || (avgW - 6));
          if (!pw.avgTrim1) {
            pw.avgTrim1 = Math.ceil(baseW2 * 2.02 + 6);
          }
          pw.avgFull = (pw.avgTrim1 && pw.avgItem2 > 0)
            ? Math.ceil(pw.avgTrim1 + 5 + pw.avgItem2)
            : (pw.avgFull || Math.ceil(baseW2 * 3.02 + 11));
        } else if (hud.classList.contains("is-trim-avg-1")) {
          pw.avgTrim1 = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 6;
          }
          pw.avgFull = pw.avgItem2 > 0
            ? Math.ceil(avgW + 5 + pw.avgItem2)
            : Math.ceil(avgW + 5 + Math.min(62, Math.max(48, Math.round(avgW * 0.45))));
        } else {
          pw.avgFull = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 6;
            if (w1 > 0) {
              pw.avgTrim1 = w0 + w1 + 11;
            }
          }
        }
      }
    }

    if (els.ctxSeg && !hud.classList.contains("is-minimal") && !hud.classList.contains("is-hud-clipped") && !hud.classList.contains("is-native-ctx")) {
      var ctxW = readReasonableChildWidth(els.ctxSeg, bound);
      if (ctxW > 0) {
        if (hud.classList.contains("is-compact")) {
          pw.ctxCompact = ctxW;
        } else if (hud.classList.contains("is-narrow")) {
          pw.ctxNarrow = ctxW;
        } else {
          pw.ctxFull = ctxW;
          var capW = els.capLabel ? readReasonableChildWidth(els.capLabel, ctxW) : 0;
          var capSepW = els.capSep ? readReasonableChildWidth(els.capSep, ctxW) : 0;
          if (capW > 0 && ctxW - capW - capSepW - 6 >= 36) {
            pw.ctxNarrow = Math.ceil(ctxW - capW - capSepW - 6);
          }
          var pctW = els.pctLabel ? readReasonableChildWidth(els.pctLabel, ctxW) : 0;
          if (pctW > 0 && pw.ctxNarrow > 0 && pw.ctxNarrow - pctW - 4 >= 20) {
            pw.ctxCompact = Math.ceil(pw.ctxNarrow - pctW - 4);
          }
        }
      }
    }

    if (els.optBtn && !hud.classList.contains("is-hud-clipped")) {
      var optW = readReasonableChildWidth(els.optBtn, bound);
      if (optW > 0) {
        pw.opt = optW;
      }
    }
    return pw;
  }

  function readHudInlinePadAndGap(hud, isCompact) {
    var padX = isCompact ? 0 : 2;
    var gap = isCompact ? 1 : 2;
    try {
      if (hud && typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(hud);
        if (cs) {
          if (cs.paddingLeft !== undefined || cs.paddingRight !== undefined) {
            padX = parsePx(cs.paddingLeft) + parsePx(cs.paddingRight);
          }
          var g = parsePx(cs.columnGap || cs.gap);
          if (g > 0 && !isCompact) {
            gap = g;
          }
        }
      }
    } catch (_) {
      // 使用默认内边距与间距
    }
    return { padX: padX, gap: gap };
  }

  function estimateHudWidthForTier(tierIdx, hud, pw) {
    if (tierIdx === 8) {
      return 0;
    }
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var nativeCtx = Boolean(hud && hud.classList && hud.classList.contains("is-native-ctx"));
    var hasCtx = Boolean(!nativeCtx && els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));
    var isCompact = tierIdx >= 5;
    var boxSpacing = readHudInlinePadAndGap(hud, isCompact);
    var padX = boxSpacing.padX;
    var gap = boxSpacing.gap;
    var parts = 0;
    var total = 0;

    if (hasAvg && tierIdx < 3) {
      var avgFull = pw.avgFull || 184;
      var avgW = avgFull;
      if (tierIdx === 1) {
        avgW = pw.avgTrim1 || Math.round(avgFull * 0.68);
      } else if (tierIdx === 2) {
        avgW = pw.avgTrim2 || Math.round(avgFull * 0.34);
      }
      total += avgW;
      parts += 1;
    }

    if (hasCtx && tierIdx < 6) {
      var ctxFull = pw.ctxFull || 116;
      var ctxW = ctxFull;
      if (tierIdx === 4) {
        ctxW = pw.ctxNarrow || Math.min(ctxFull, 54);
      } else if (tierIdx === 5) {
        ctxW = pw.ctxCompact || 21;
      }
      total += ctxW;
      parts += 1;
    }

    if (hasOpt) {
      if (hasCtx && tierIdx < 6) {
        total += isCompact ? 5 : (pw.sep || 9);
        parts += 1;
      }
      total += isCompact ? Math.min(pw.opt || 24, 22) : ((pw.opt || 24) + 12);
      parts += 1;
    }

    if (parts === 0) {
      return 0;
    }
    return Math.ceil(total + padX + gap * (parts - 1));
  }

  function syncTopBarResponsiveBreakpoints(w) {
    if (!state.topEl) {
      return;
    }
    var cl = state.topEl.classList;
    var curMedium = Boolean(cl && cl.contains("is-medium"));
    var curNarrow = Boolean(cl && cl.contains("is-narrow"));
    var curCompact = Boolean(cl && cl.contains("is-compact"));
    setClassFlag(state.topEl, "is-medium", w > 0 && (curMedium ? w < MEDIUM_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < MEDIUM_BREAKPOINT));
    setClassFlag(state.topEl, "is-narrow", w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT));
    setClassFlag(state.topEl, "is-compact", w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT));
  }

  function applyFallbackFit(hud, w) {
    // 无真实子元素盒模型宽度（如无头单测环境）时沿用底栏宽度断点
    var curNarrow = hud.classList.contains("is-narrow");
    var curCompact = hud.classList.contains("is-compact");
    var isNarrow = w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var isCompact = w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    var fallbackClasses = [];
    if (isNarrow) fallbackClasses.push("is-narrow");
    if (isCompact) fallbackClasses.push("is-compact");
    applyHudFitClasses(hud, fallbackClasses);
    if (hud.style && hud.style.maxWidth) {
      hud.style.maxWidth = "";
    }
    state.hudFitTier = isCompact ? 5 : (isNarrow ? 4 : 0);
    state.hudFitInitialized = true;
  }

  function pickHudFitTierPosition(tiers, hud, pw, hudBudget, prevTier, applyDownshiftHysteresis) {
    for (var i = 0; i < tiers.length; i++) {
      var tier = tiers[i];
      if (tier.idx === 8) {
        return i;
      }
      var estW = estimateHudWidthForTier(tier.idx, hud, pw);
      if (estW <= 0) {
        return i;
      }
      var limit = (applyDownshiftHysteresis && tier.idx < prevTier)
        ? Math.max(0, hudBudget - HUD_FIT_HYSTERESIS)
        : hudBudget;
      if (estW <= limit) {
        return i;
      }
    }
    return tiers.length - 1;
  }

  function updateCompactMode(footer, forceRemeasure) {
    if (!footer) {
      return;
    }
    var w = readBoxWidth(footer);
    var prevFooterW = state.lastCompactFooterW || 0;
    state.lastCompactFooterW = w;
    syncTopBarResponsiveBreakpoints(w);

    var hud = state.hudEl;
    if (!hud || !hud.classList) {
      return;
    }
    var hasNativeCtx = hasVisibleNativeContextIndicator(footer);
    var nativeCtxChanged = Boolean(hud.classList.contains("is-native-ctx") !== hasNativeCtx);
    setClassFlag(hud, "is-native-ctx", hasNativeCtx);
    state.lastNativeCtxVisible = hasNativeCtx;
    if (nativeCtxChanged && hasNativeCtx && state.els && state.els.ctxSeg) {
      setClassFlag(state.els.ctxSeg, "is-open", false);
      restoreContextPopoverHome();
    }
    var container = (hud.parentElement && readBoxWidth(hud.parentElement) > 0) ? hud.parentElement : footer;
    var containerW = readBoxWidth(container);
    var prevHostSig = state.hostReservedSig || "";
    var hostReserved = containerW > 0 ? resolveHostReservedWidth(container, hud, Boolean(forceRemeasure || nativeCtxChanged)) : 0;
    var hostSigChanged = prevHostSig !== (state.hostReservedSig || "");

    if (hostReserved <= 0) {
      applyFallbackFit(hud, w);
      return;
    }

    var pw = recordVisibleHudPieceWidths(hud, containerW);
    var hudBudget = Math.max(0, Math.floor(containerW - hostReserved));
    var prevTier = state.hudFitInitialized ? (state.hudFitTier || 0) : 0;
    var footerWidthChanged = Boolean(state.hudFitInitialized && prevFooterW > 0 && Math.abs(w - prevFooterW) > 0.5);
    var tiers = buildHudFitTiers(hud);
    var useHysteresis = !forceRemeasure && !hostSigChanged && footerWidthChanged && state.hudFitInitialized;
    var chosenPos = pickHudFitTierPosition(tiers, hud, pw, hudBudget, prevTier, useHysteresis);

    var chosen = tiers[chosenPos];
    var tierChanged = !state.hudFitInitialized || chosen.idx !== prevTier;
    if (tierChanged) {
      applyHudFitClasses(hud, chosen.classes);
      if (typeof syncOptimizePresetTriggerState === "function") {
        syncOptimizePresetTriggerState();
      }
    }
    // 若实测未裁剪宽度超预算，仅测量一次溢出差值并通过纯算术一次性跳到首个满足预算的档位，杜绝循环交替写 DOM 与回流测量
    if (chosen.idx < 8 && chosenPos + 1 < tiers.length) {
      if (tierChanged) {
        pw = recordVisibleHudPieceWidths(hud, containerW);
      }
      var actualW = measureHudInlineWidth(hud);
      if (actualW > hudBudget) {
        var extraSlack = Math.max(0, actualW - Math.max(1, estimateHudWidthForTier(chosen.idx, hud, pw)));
        var nextPos = tiers.length - 1;
        for (var j = chosenPos + 1; j < tiers.length; j++) {
          if (tiers[j].idx === 8 || estimateHudWidthForTier(tiers[j].idx, hud, pw) + extraSlack <= hudBudget) {
            nextPos = j;
            break;
          }
        }
        chosen = tiers[nextPos];
        applyHudFitClasses(hud, chosen.classes);
        if (typeof syncOptimizePresetTriggerState === "function") {
          syncOptimizePresetTriggerState();
        }
      }
    }

    state.hudFitTier = chosen.idx;
    state.hudFitInitialized = true;
    if (hud.style) {
      var nextMaxW = chosen.idx < 8 ? (hudBudget + "px") : "";
      if (hud.style.maxWidth !== nextMaxW) {
        hud.style.maxWidth = nextMaxW;
      }
    }
  }
