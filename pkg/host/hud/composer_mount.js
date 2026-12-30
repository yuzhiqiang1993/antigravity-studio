  function observeFooterResize(footer) {
    if (state.observedFooter !== footer || !state.themeInput || !state.themeInput.isConnected) {
      observeComposerTheme(footer);
    }
    if (state.observedFooter === footer) {
      updateCompactMode(footer);
      return;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    state.observedFooter = footer;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudFitInitialized = false;
    state.hudPieceWidths = null;
    updateCompactMode(footer);
    if (typeof ResizeObserver === "function" && footer) {
      state.resizeObserver = new ResizeObserver(function () {
        if (state.unmounted) {
          return;
        }
        var curW = readBoxWidth(footer);
        if (curW > 0 && curW === state.lastCompactFooterW && state.hudFitInitialized) {
          return;
        }
        updateCompactMode(footer);
        alignPoolDetails(state.els);
        if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
        repositionTopPopover(state.openHudPopover);
        if (state.octopus) {
          callOpt("positionOctopus");
        }
        if (state.els && state.els.ctxSeg && state.els.ctxSeg.classList.contains("is-open")) {
          alignContextPopover();
        }
        if (state.els && state.els.quotaPop && state.els.quotaPop.classList.contains("is-open")) {
          alignQuotaPopover();
        }
      });
      state.resizeObserver.observe(footer);
    }
  }

  function insertHUDIntoFooter(footer, hud) {
    var modelBtn = footer.querySelector(MODEL_TRIGGER_SELECTOR);
    var permBtn = footer.querySelector(PERMISSION_TRIGGER_SELECTOR);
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

  function removeAllByAttr(attr, keepNode) {
    var staleList = document.querySelectorAll("[" + attr + '="1"]');
    for (var i = 0; i < staleList.length; i++) {
      if (keepNode && staleList[i] === keepNode) {
        continue;
      }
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
      callOpt("removeOctopus");
      return;
    }

    var existingHud = footer.querySelector("[" + HUD_ATTR + '="1"]');
    var topAnchor = findTopAnchor(footer);
    var topParent = topAnchor && topAnchor.parentNode ? topAnchor.parentNode : null;

    var hasValidHud = Boolean(existingHud && state.hudEl === existingHud);
    var hasValidTop = Boolean(
      !topParent ||
      (state.topEl && state.topEl.isConnected && state.topEl.parentNode === topParent)
    );

    if (hasValidHud && hasValidTop) {
      applyCollapseState(state.topCollapsed);
      observeFooterResize(footer);
      syncTheme(footer);
      if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
      syncOptimizeButtonVisibility(footer);
      checkConversationSwitch();
      return;
    }

    closePoolDetails(state.els);
    if (!hasValidHud) {
      if (state.els) state.els.poolDetails = null;
      removeAllByAttr(HUD_ATTR);
      removeAllByAttr("data-studio-hud-portal", state.octopus && state.octopus.lane);
      pruneDetachedI18nBindings();
      var hud = buildHUD();
      insertHUDIntoFooter(footer, hud);
    }

    if (!hasValidTop) {
      removeAllByAttr(HUD_TOP_ATTR);
      pruneDetachedI18nBindings();
      var topBar = buildTopBar();
      insertTopBarAboveComposer(topAnchor, topBar);
    }

    applyCollapseState(state.topCollapsed);
    observeFooterResize(footer);
    syncTheme(footer);
    var activeConv = detectConversationId(footer);
    state.lastHref = window.location.href;
    state.lastConversationId = activeConv;
    var trigger = findModelTrigger(footer);
    state.lastDomCtxWin = readModelContextWindow(trigger);
    state.lastModelText = readModelTriggerLabel(trigger);
    syncOptimizeBtnForCurrentConv(footer);
    var cachedConv = state.metrics ? sanitizeConvId(pick(state.metrics, "conversation_id", "conversationId") || "") : "";
    if (state.metrics && activeConv && cachedConv === activeConv) {
      renderMetrics(state.metrics);
    } else {
      resetHUDToEmpty(activeConv);
    }
    requestMetrics(true);
  }
