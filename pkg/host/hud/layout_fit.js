  function ensureHudPieceWidths() {
    if (!state.hudPieceWidths) {
      state.hudPieceWidths = {
        avgFull: 0,
        avgTrim1: 0,
        avgTrim2: 0,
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
      var avgW = readReasonableChildWidth(els.sessionAvg, bound);
      if (avgW > 0) {
        var items = els.sessionAvgItems || [];
        var w0 = items[0] ? readReasonableChildWidth(items[0].wrap, avgW) : 0;
        var w1 = items[1] ? readReasonableChildWidth(items[1].wrap, avgW) : 0;
        if (hud.classList.contains("is-trim-avg-2")) {
          pw.avgTrim2 = avgW;
          var baseW2 = Math.max(40, w0 || (avgW - 7));
          if (!pw.avgTrim1) {
            pw.avgTrim1 = Math.ceil(baseW2 * 2.05 + 7);
          }
          if (!pw.avgFull) {
            pw.avgFull = Math.ceil(baseW2 * 3.08 + 13);
          }
        } else if (hud.classList.contains("is-trim-avg-1")) {
          pw.avgTrim1 = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 7;
          }
          if (!pw.avgFull) {
            pw.avgFull = Math.ceil(avgW * 1.48);
          }
        } else {
          pw.avgFull = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 7;
            if (w1 > 0) {
              pw.avgTrim1 = w0 + w1 + 13;
            }
          }
        }
      }
    }

    if (els.ctxSeg && !hud.classList.contains("is-minimal") && !hud.classList.contains("is-hud-clipped")) {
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
          if (capW > 0 && ctxW - capW - capSepW - 7 >= 36) {
            pw.ctxNarrow = Math.ceil(ctxW - capW - capSepW - 7);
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

  function estimateHudWidthForTier(tierIdx, hud, pw) {
    if (tierIdx === 8) {
      return 0;
    }
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var hasCtx = Boolean(els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));
    var isCompact = tierIdx >= 5;
    var padX = isCompact ? 0 : 4;
    var gap = isCompact ? 1 : 2;
    var parts = 0;
    var total = 0;

    if (hasAvg && tierIdx < 3) {
      var avgFull = pw.avgFull || 192;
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
      var ctxFull = pw.ctxFull || 121;
      var ctxW = ctxFull;
      if (tierIdx === 4) {
        ctxW = pw.ctxNarrow || Math.min(ctxFull, 56);
      } else if (tierIdx === 5) {
        ctxW = pw.ctxCompact || 24;
      }
      total += ctxW;
      parts += 1;
    }

    if (hasOpt) {
      if (hasCtx && tierIdx < 6) {
        total += isCompact ? 5 : (pw.sep || 9);
        parts += 1;
      }
      total += isCompact ? Math.min(pw.opt || 24, 22) : (pw.opt || 24);
      parts += 1;
    }

    if (parts === 0) {
      return 0;
    }
    return Math.ceil(total + padX + gap * (parts - 1));
  }

  function updateCompactMode(footer, forceRemeasure) {
    if (!footer) {
      return;
    }
    var w = readBoxWidth(footer);
    state.lastCompactFooterW = w;
    var topCurMedium = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-medium"));
    var topCurNarrow = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-narrow"));
    var topCurCompact = Boolean(state.topEl && state.topEl.classList && state.topEl.classList.contains("is-compact"));
    var topMedium = w > 0 && (topCurMedium ? w < MEDIUM_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < MEDIUM_BREAKPOINT);
    var topNarrow = w > 0 && (topCurNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var topCompact = w > 0 && (topCurCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    if (state.topEl) {
      setClassFlag(state.topEl, "is-medium", topMedium);
      setClassFlag(state.topEl, "is-narrow", topNarrow);
      setClassFlag(state.topEl, "is-compact", topCompact);
    }

    var hud = state.hudEl;
    if (!hud || !hud.classList) {
      return;
    }
    var container = (hud.parentElement && readBoxWidth(hud.parentElement) > 0) ? hud.parentElement : footer;
    var containerW = readBoxWidth(container);
    var prevHostSig = state.hostReservedSig || "";
    var hostReserved = containerW > 0 ? resolveHostReservedWidth(container, hud, Boolean(forceRemeasure)) : 0;
    var hostSigChanged = prevHostSig !== (state.hostReservedSig || "");

    if (hostReserved <= 0) {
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
      return;
    }

    var pw = recordVisibleHudPieceWidths(hud, containerW);
    var hudBudget = Math.max(0, Math.floor(containerW - hostReserved));
    var prevTier = state.hudFitInitialized ? (state.hudFitTier || 0) : 0;
    var tiers = buildHudFitTiers(hud);

    // 1. 纯数学预算选档（拖拽调整宽度期间零 classList 试探、零 display:none 切换、零布局抖动）
    var chosenPos = tiers.length - 1;
    for (var i = 0; i < tiers.length; i++) {
      var tier = tiers[i];
      if (tier.idx === 8) {
        chosenPos = i;
        break;
      }
      var estW = estimateHudWidthForTier(tier.idx, hud, pw);
      if (estW <= 0) {
        chosenPos = i;
        break;
      }
      var limit = (!forceRemeasure && !hostSigChanged && state.hudFitInitialized && tier.idx < prevTier)
        ? Math.max(0, hudBudget - HUD_FIT_HYSTERESIS)
        : hudBudget;
      if (estW <= limit) {
        chosenPos = i;
        break;
      }
    }

    var chosen = tiers[chosenPos];
    var tierChanged = !state.hudFitInitialized || chosen.idx !== prevTier;
    if (tierChanged) {
      applyHudFitClasses(hud, chosen.classes);
      // 仅在档位真实切换时读取一次实测宽度完成自校准，若略超预算则顺延一档，避免拖拽来回跳变
      while (chosen.idx < 8 && chosenPos + 1 < tiers.length) {
        recordVisibleHudPieceWidths(hud, containerW);
        var actualW = measureHudInlineWidth(hud);
        if (actualW <= 0 || actualW <= hudBudget) {
          break;
        }
        chosenPos += 1;
        chosen = tiers[chosenPos];
        applyHudFitClasses(hud, chosen.classes);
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
