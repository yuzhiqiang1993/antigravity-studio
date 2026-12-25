  function isTopBarPopover(pop) {
    var els = state.els;
    if (!pop || !els) return false;
    if (pop === els.perfPop || pop === els.subagentPop) return true;
    return pop === els.quotaPop && pop.getAttribute("data-sb-anchor") !== "1";
  }

  function restoreTopPopoverHome(pop) {
    if (!pop || !pop.classList.contains("is-top-portal")) return;
    pop.classList.remove("is-top-portal");
    if (typeof pop.removeAttribute === "function") pop.removeAttribute("data-studio-hud-portal");
    pop.style.width = "";
    pop.style.left = "";
    pop.style.right = "";
    pop.style.bottom = "";
    pop.style.maxHeight = "";
    if (state.els && state.els.topInner && pop.parentNode !== state.els.topInner) {
      state.els.topInner.appendChild(pop);
    }
  }

  // 打开顶栏浮层时提升至 document.body 根层级，确保在任何宿主堆叠上下文下都稳定遮盖精灵（z-index: 32）。
  function portalTopPopover(pop) {
    var els = state.els;
    if (!els || !els.topInner || !isTopBarPopover(pop)) return false;
    var innerRect = typeof els.topInner.getBoundingClientRect === "function" ? els.topInner.getBoundingClientRect() : null;
    if (!innerRect || !(innerRect.width > 0) || !(innerRect.top > 0) || !document.body) return false;
    var vw = window.innerWidth || document.documentElement.clientWidth || 800;
    var vh = window.innerHeight || document.documentElement.clientHeight || 700;
    var innerRight = typeof innerRect.right === "number" ? innerRect.right : (innerRect.left + innerRect.width);
    var cap = pop === els.subagentPop ? 440 : (pop === els.quotaPop ? 344 : 340);
    var width = Math.min(innerRect.width, cap, vw - 16);
    var rawLeft = innerRect.left;
    if (pop === els.quotaPop && els.quotaTrigger && typeof els.quotaTrigger.getBoundingClientRect === "function") {
      var qRect = els.quotaTrigger.getBoundingClientRect();
      if (qRect && qRect.width > 0) {
        var qRight = typeof qRect.right === "number" ? qRect.right : (qRect.left + qRect.width);
        rawLeft = qRight - width;
      }
    } else if (pop === els.subagentPop) {
      var sRect = els.subagentTrigger && typeof els.subagentTrigger.getBoundingClientRect === "function" ? els.subagentTrigger.getBoundingClientRect() : null;
      var anchorRight = (sRect && sRect.width > 0) ? (typeof sRect.right === "number" ? sRect.right : sRect.left + sRect.width) : innerRight;
      rawLeft = anchorRight - width;
    }
    var minLeft = Math.max(8, innerRect.left);
    var maxLeft = Math.max(minLeft, Math.min(innerRight - width, vw - width - 8));
    var left = Math.round(Math.max(8, Math.min(Math.max(minLeft, rawLeft), maxLeft)));
    var bottom = Math.max(8, Math.round(vh - innerRect.top + 7));
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.classList.add("is-top-portal");
    pop.style.width = Math.round(width) + "px";
    pop.style.left = left + "px";
    pop.style.right = "auto";
    pop.style.bottom = bottom + "px";
    pop.style.maxHeight = Math.max(0, Math.floor(innerRect.top - 16)) + "px";
    if (typeof syncPortalTheme === "function") syncPortalTheme(pop);
    return true;
  }

  function repositionTopPopover(pop) {
    if (!pop || !pop.classList.contains("is-open") || !isTopBarPopover(pop)) return;
    if (!portalTopPopover(pop)) fitTopPopover(pop);
  }

  function setHudPopoverOpen(pop, open) {
    if (!pop || pop.classList.contains("is-open") === open) return;
    if (open) {
      if (isTopBarPopover(pop)) {
        if (!portalTopPopover(pop)) fitTopPopover(pop);
      } else {
        fitTopPopover(pop);
      }
      setClassFlag(pop, "is-open", true);
      state.openHudPopover = pop;
      return;
    }
    setClassFlag(pop, "is-open", false);
    restoreTopPopoverHome(pop);
    if (state.openHudPopover === pop) state.openHudPopover = null;
  }

  function fitTopPopover(pop) {
    var inner = state.els && state.els.topInner;
    if (!pop || !inner || pop.parentNode !== inner) return;
    var rect = inner.getBoundingClientRect();
    pop.style.maxHeight = Math.max(0, Math.floor(rect.top - 16)) + "px";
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

  function resolveComposerTopAnchor(triggerEl) {
    var topEl = state.topEl;
    if (topEl && !topEl.classList.contains("is-empty") && !topEl.classList.contains("is-collapsed") && typeof topEl.getBoundingClientRect === "function") {
      var topRect = topEl.getBoundingClientRect();
      if (topRect && topRect.height > 0) {
        return topRect;
      }
    }
    var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
      (triggerEl && typeof triggerEl.closest === "function" ? triggerEl.closest(".surface-composer-card, [data-testid='agent-input-box']") : null);
    return cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
  }

  function alignContextPopover() {
    var els = state.els;
    if (!els || !els.ctxSeg || !els.ctxPop) {
      return;
    }
    var ctxSeg = els.ctxSeg;
    var ctxPop = els.ctxPop;
    try {
      var hud = state.hudEl;
      var fixedFallback = Boolean(hud && (hud.classList.contains("is-minimal") || hud.classList.contains("is-hud-clipped") || hud.classList.contains("is-native-ctx")));
      var triggerRect = null;
      var anchorRect = null;
      if (fixedFallback) {
        var topCtxBtn = els.topCtxBtn;
        var btnRect = topCtxBtn && !topCtxBtn.classList.contains("is-hidden") && typeof topCtxBtn.getBoundingClientRect === "function" ? topCtxBtn.getBoundingClientRect() : null;
        if (btnRect && btnRect.width > 0 && btnRect.height > 0) {
          triggerRect = btnRect;
          anchorRect = btnRect;
        } else {
          anchorRect = resolveComposerTopAnchor(ctxSeg);
        }
      } else {
        var segRect = typeof ctxSeg.getBoundingClientRect === "function" ? ctxSeg.getBoundingClientRect() : null;
        if (segRect && segRect.width > 0 && segRect.height > 0 && typeof segRect.top === "number" && segRect.top > 0) {
          triggerRect = segRect;
          anchorRect = segRect;
        }
      }

      if (anchorRect && anchorRect.height > 0 && typeof anchorRect.top === "number") {
        var vw = window.innerWidth || document.documentElement.clientWidth || 800;
        var vh = window.innerHeight || document.documentElement.clientHeight || 700;
        var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
          (typeof ctxSeg.closest === "function" ? ctxSeg.closest(".surface-composer-card, [data-testid='agent-input-box']") : null);
        var cardRect = cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
        var boundLeft = (cardRect && cardRect.width > 0 && typeof cardRect.left === "number") ? Math.max(8, cardRect.left + 6) : 8;
        var boundRight = (cardRect && cardRect.width > 0 && typeof cardRect.left === "number") ? Math.min(vw - 8, (typeof cardRect.right === "number" ? cardRect.right : cardRect.left + cardRect.width) - 6) : (vw - 8);
        var maxW = Math.max(240, Math.floor(boundRight - boundLeft));
        var width = Math.min(336, maxW, vw - 16);
        var rawLeft;
        if (triggerRect) {
          var trigRight = typeof triggerRect.right === "number" ? triggerRect.right : (triggerRect.left + triggerRect.width);
          rawLeft = Math.round(trigRight - width);
          if (rawLeft < boundLeft) {
            rawLeft = Math.round(triggerRect.left);
          }
        } else {
          rawLeft = Math.round(anchorRect.left + (anchorRect.width - width) / 2);
        }
        var minLeft = Math.min(boundLeft, vw - width - 8);
        var maxLeft = Math.max(8, Math.min(boundRight - width, vw - width - 8));
        var left = Math.max(8, Math.min(Math.max(minLeft, rawLeft), maxLeft));
        var bottom = Math.max(8, Math.round(vh - anchorRect.top + 8));
        syncPortalTheme(ctxPop);
        if (document.body && ctxPop.parentNode !== document.body) {
          document.body.appendChild(ctxPop);
        }
        ctxPop.setAttribute("data-studio-hud-portal", "1");
        ctxPop.classList.add("is-fixed-anchor");
        ctxPop.style.left = "";
        ctxPop.style.right = "";
        ctxPop.style.maxWidth = "";
        ctxPop.style.setProperty("--hud-ctx-fixed-left", left + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-bottom", bottom + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-w", width + "px");
        return;
      }
      restoreContextPopoverHome();
      adjustPopoverAlign(ctxSeg, ctxPop, 336);
    } catch (_) {
      // 忽略布局测量异常
    }
  }
