  function currentOptimizeModelLabel() {
    return String(pick(state.metrics, "optimize_model", "optimizeModel") || "").trim() || tHud("optDefaultMode");
  }

  function syncOptimizeTooltip(mode) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    var labels = {
      loading: { title: tHud("optLoading"), model: "" },
      success: { title: tHud("optSuccess"), model: "" },
      error: { title: tHud("optError"), model: "" },
      idle: { title: tHud("optIdle"), model: currentOptimizeModelLabel() }
    };
    var cfg = labels[mode] || labels.idle;
    btn.setAttribute("aria-label", cfg.model ? tHud("optAriaWithModel", { title: cfg.title, model: cfg.model }) : cfg.title);
    if (state.els.optTipTitle) {
      setTextIfChanged(state.els.optTipTitle, cfg.title);
    }
    if (state.els.optTipKbd) {
      var shortcutBadge = (mode === "idle" || mode === "loading") && typeof currentOptimizeShortcutBadge === "function"
        ? currentOptimizeShortcutBadge()
        : "";
      setTextIfChanged(state.els.optTipKbd, shortcutBadge);
      setClassFlag(state.els.optTipKbd, "is-hidden", !shortcutBadge);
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

  function getOptimizeScopeKey(convIdOrFooter) {
    var rawConv = typeof convIdOrFooter === "string"
      ? convIdOrFooter
      : detectConversationId(convIdOrFooter);
    var clean = sanitizeConvId(rawConv || "");
    if (clean) {
      return "conv:" + clean;
    }
    var href = (typeof window !== "undefined" && window.location && window.location.href) ? window.location.href : "";
    return "draft:" + String(href);
  }

  function getOptimizeSession(scopeKey, createIfMissing) {
    if (!scopeKey) {
      return null;
    }
    var entry = state.optimizeByConv.get(scopeKey) || null;
    if (!entry && createIfMissing) {
      entry = {
        key: scopeKey,
        optimizing: false,
        gen: 0,
        activeReqId: "",
        mode: "idle",
        resetTimer: null
      };
      state.optimizeByConv.set(scopeKey, entry);
    }
    return entry;
  }

  function isOptimizeSessionActive(scopeKey) {
    var entry = scopeKey ? state.optimizeByConv.get(scopeKey) : null;
    return Boolean(entry && entry.optimizing);
  }

  function syncOptimizeButtonVisibility(footer, knownInput) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var inputEl = knownInput === undefined ? findComposerInput(targetFooter) : knownInput;
    var isCurrentOptimizing = state.optimizeByConv.size > 0
      ? isOptimizeSessionActive(getOptimizeScopeKey(targetFooter))
      : false;
    var hasValue = Boolean(isCurrentOptimizing || hasComposerInputText(inputEl));
    var wasHidden = state.els.optBtn.classList.contains("is-hidden");
    setClassFlag(state.els.optBtn, "is-hidden", !hasValue);
    if (typeof syncOptimizePresetTriggerState === "function") {
      syncOptimizePresetTriggerState();
    }
    syncHudSepVisibility(state.els);
    if (wasHidden !== !hasValue && targetFooter) {
      updateCompactMode(targetFooter);
    }
  }

  function onComposerInputEvent(ev) {
    if (state.unmounted) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    if (ev) callOpt("onPredictionEdit", ev);
    if (state.octopus && ev && ev.target && (ev.type === "input" || ev.type === "compositionend")) {
      callOpt("octopusInput", ev.target);
    }
    if (ev && (ev.type === "paste" || ev.type === "cut")) {
      setTimeout(function () {
        syncOptimizeButtonVisibility(state.observedFooter);
      }, 0);
      return;
    }
    syncOptimizeButtonVisibility(state.observedFooter);
  }

  function applyOptimizeBtnDOMState(mode, footer) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    btn.classList.remove("is-loading", "is-success", "is-error");
    btn.removeAttribute("aria-disabled");
    if (mode === "loading") {
      btn.setAttribute("aria-busy", "true");
      btn.classList.add("is-loading");
      setOptimizeIconMode(state.els.sparkSvg, "loading");
      syncOptimizeTooltip("loading");
    } else if (mode === "success") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-success");
      setOptimizeIconMode(state.els.sparkSvg, "success");
      syncOptimizeTooltip("success");
    } else if (mode === "error") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-error");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("error");
    } else {
      btn.removeAttribute("aria-busy");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("idle");
    }
    syncOptimizeButtonVisibility(footer || state.observedFooter);
  }

  function syncOptimizeBtnForCurrentConv(footer) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var entry = state.optimizeByConv.size > 0
      ? state.optimizeByConv.get(getOptimizeScopeKey(targetFooter))
      : null;
    var mode = entry ? (entry.optimizing ? "loading" : (entry.mode || "idle")) : "idle";
    applyOptimizeBtnDOMState(mode, targetFooter);
  }

  function pruneOptimizeSessionIfIdle(scopeKey) {
    if (!scopeKey) {
      return;
    }
    var entry = state.optimizeByConv.get(scopeKey);
    if (entry && !entry.optimizing && !entry.resetTimer && entry.mode === "idle") {
      state.optimizeByConv.delete(scopeKey);
    }
  }

  function setOptimizeSessionState(scopeKey, mode) {
    var entry = getOptimizeSession(scopeKey, mode !== "idle");
    if (entry) {
      if (entry.resetTimer) {
        clearTimeout(entry.resetTimer);
        entry.resetTimer = null;
      }
      entry.mode = mode;
      pruneOptimizeSessionIfIdle(scopeKey);
    }
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      applyOptimizeBtnDOMState(mode, state.observedFooter);
    }
  }

  function scheduleOptimizeBtnReset(scopeKey, expectedGen, delayMs) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry) {
      return;
    }
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
    }
    entry.resetTimer = setTimeout(function () {
      entry.resetTimer = null;
      if (!state.unmounted && !entry.optimizing && entry.gen === expectedGen) {
        setOptimizeSessionState(scopeKey, "idle");
      }
    }, delayMs);
  }

  function formatChipsForClipboard(text, chips) {
    var out = String(text || "");
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var re = new RegExp("\\[\\[CHIP_" + i + "(?::[^\\]\\r\\n]*)?\\]\\]", "g");
      out = out.replace(re, chips[i].label || "");
    }
    return out;
  }

  function cancelOptimizeRequest(scopeKey, convId) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry || !entry.optimizing) {
      return;
    }
    entry.gen += 1;
    var reqId = entry.activeReqId;
    entry.activeReqId = "";
    entry.optimizing = false;

    if (reqId && state.pending.has(reqId)) {
      var pendingEntry = state.pending.get(reqId);
      state.pending.delete(reqId);
      if (pendingEntry && pendingEntry.timer) {
        clearTimeout(pendingEntry.timer);
      }
      if (pendingEntry && typeof pendingEntry.reject === "function") {
        pendingEntry.reject(new Error("canceled"));
      }
    }
    if (reqId && typeof window.__studioBridge === "function") {
      try {
        window.__studioBridge(JSON.stringify({
          reqId: nextBridgeReqId(),
          action: "cancel_optimize",
          conversationId: convId || detectConversationId(),
          targetReqId: reqId
        }));
      } catch (_) {
        // 忽略停止信号发送异常
      }
    }
    setOptimizeSessionState(scopeKey, "idle");
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      showToast(tHud("optStopped"), 1800);
    }
  }

  function restoreOptimizedDraft(snapshot) {
    if (state.unmounted || !snapshot) {
      return;
    }
    if (getOptimizeScopeKey(state.observedFooter) !== snapshot.originKey || isOptimizeSessionActive(snapshot.originKey)) {
      return;
    }
    var targetInput = (snapshot.inputEl && snapshot.inputEl.isConnected ? snapshot.inputEl : null) || findComposerInput();
    if (!targetInput) {
      showToast(tHud("optRestoreFailed"), 2400);
      return;
    }
    var live = serializeInputWithChips(targetInput);
    var curNorm = normalizeComparableInput(live.text);
    var matchesWritten = curNorm === snapshot.writtenNormalized ||
      (typeof stripListMarkersForCompare === "function" &&
        stripListMarkersForCompare(live.text) === stripListMarkersForCompare(snapshot.writtenText));
    if (!matchesWritten) {
      showToast(tHud("optRestoreChanged"), 2200);
      return;
    }
    var canCommitRestore = function () {
      return !state.unmounted &&
        getOptimizeScopeKey(state.observedFooter) === snapshot.originKey &&
        !isOptimizeSessionActive(snapshot.originKey) &&
        Boolean(targetInput && targetInput.isConnected);
    };
    var onDone = function (ok) {
      if (state.unmounted) {
        return;
      }
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast(ok ? tHud("optRestored") : tHud("optRestoreFailed"), ok ? 1800 : 2400);
    };
    var res = writeBackInputText(targetInput, snapshot.originText, snapshot.originChips, snapshot.originLexicalSnapshot, canCommitRestore);
    if (res && typeof res.then === "function") {
      res.then(onDone);
      return;
    }
    onDone(Boolean(res));
  }

  function showOptimizeSuccessToast(res, unchanged, undoSnapshot) {
    var usedModel = pick(res, "model_id", "modelId", "model") || "";
    var durMs = pick(res, "duration_ms", "durationMs");
    var msg = unchanged ? tHud("optAlreadyClear") : tHud("optDone");
    if (usedModel) {
      msg += " · " + usedModel;
    }
    if (durMs) {
      msg += " (" + formatDurationMs(durMs) + ")";
    }
    if (!unchanged && undoSnapshot) {
      showToast(msg, 6500, {
        label: tHud("optUndoAction"),
        onClick: function () {
          restoreOptimizedDraft(undoSnapshot);
        }
      });
      return;
    }
    showToast(msg, 2400);
  }

  function applyOptimizeReply(res, request) {
    var { originKey, entry, myGen, inputEl, originNormalized, originChips } = request;
    if (state.unmounted || myGen !== entry.gen) {
      return;
    }
    var optimized = pick(res, "optimized_text", "optimizedText", "optimized_prompt", "optimizedPrompt", "text", "result");
    if (typeof optimized !== "string" || !optimized.trim()) {
      throw new Error(tHud("optEmptyResult"));
    }
    var optimizedText = optimized.trim();

    if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
      entry.optimizing = false;
      entry.activeReqId = "";
      entry.mode = "idle";
      pruneOptimizeSessionIfIdle(originKey);
      return;
    }

    var targetInput = (inputEl && inputEl.isConnected ? inputEl : null) || findComposerInput();
    var liveSerialized = serializeInputWithChips(targetInput);
    var liveText = liveSerialized.text;
    if (!liveText) {
      setOptimizeSessionState(originKey, "idle");
      showToast(tHud("optInputCleared"), 2000);
      return;
    }
    if (normalizeComparableInput(liveText) !== originNormalized) {
      setOptimizeSessionState(originKey, "idle");
      showToast(tHud("optInputChanged"), 2200);
      return;
    }

    var unchanged = normalizeComparableInput(optimizedText) === originNormalized;
    var undoSnapshot = unchanged ? null : {
      originKey: originKey,
      inputEl: targetInput,
      originText: liveText,
      originChips: liveSerialized.chips || originChips,
      originLexicalSnapshot: liveSerialized.lexicalSnapshot,
      writtenText: optimizedText,
      writtenNormalized: normalizeComparableInput(optimizedText)
    };

    var finishSuccess = function (written) {
      if (state.unmounted || myGen !== entry.gen) {
        return;
      }
      if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
        entry.optimizing = false;
        entry.activeReqId = "";
        entry.mode = "idle";
        return;
      }
      if (!written) {
        return copyTextToClipboard(formatChipsForClipboard(optimizedText, liveSerialized.chips || originChips)).then(function (copied) {
          if (state.unmounted || myGen !== entry.gen) {
            return;
          }
          if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
            entry.optimizing = false;
            entry.activeReqId = "";
            entry.mode = "idle";
            return;
          }
          setOptimizeSessionState(originKey, "error");
          showToast(copied ? tHud("optCopiedFallback") : tHud("optWriteFailed"), 3200);
          scheduleOptimizeBtnReset(originKey, myGen, 2000);
        });
      }
      syncOptimizeButtonVisibility(state.observedFooter);
      setOptimizeSessionState(originKey, "success");
      showOptimizeSuccessToast(res, unchanged, undoSnapshot);
      scheduleOptimizeBtnReset(originKey, myGen, 1600);
    };

    if (unchanged) {
      placeCaretAtEnd(targetInput);
      return finishSuccess(true);
    }

    var canCommitFn = function () {
      if (state.unmounted || myGen !== entry.gen) {
        return false;
      }
      if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
        return false;
      }
      return Boolean(targetInput && targetInput.isConnected);
    };
    var writeResult = writeBackInputText(targetInput, optimizedText, liveSerialized.chips, liveSerialized.lexicalSnapshot, canCommitFn);
    if (writeResult && typeof writeResult.then === "function") {
      return writeResult.then(finishSuccess);
    }
    return finishSuccess(Boolean(writeResult));
  }

  var OPT_MAX_CHARS = 24000;
  var OPT_MAX_BYTES = 32768;

  function utf8ByteLength(text) {
    var str = String(text || "");
    if (typeof TextEncoder === "function") {
      try {
        return new TextEncoder().encode(str).length;
      } catch (_) {
        // 忽略沙箱环境 TextEncoder 异常，回退按 UTF-8 码点估算
      }
    }
    var bytes = 0;
    for (var i = 0; i < str.length; i++) {
      var code = str.charCodeAt(i);
      if (code < 0x80) {
        bytes += 1;
      } else if (code < 0x800) {
        bytes += 2;
      } else if (code >= 0xd800 && code <= 0xdbff && i + 1 < str.length) {
        bytes += 4;
        i += 1;
      } else {
        bytes += 3;
      }
    }
    return bytes;
  }

  function isTrivialPromptInput(rawText) {
    var stripped = String(rawText || "")
      .replace(/\[\[CHIP_\d+(?::[^\]\r\n]*)?\]\]/g, " ")
      .trim();
    if (!stripped) {
      return true;
    }
    return /^\/[A-Za-z0-9_.:-]+$/.test(stripped);
  }

  function handleOptimizeClick() {
    if (state.unmounted) {
      return;
    }
    var originConvId = detectConversationId();
    var originKey = getOptimizeScopeKey(originConvId);
    var currentEntry = getOptimizeSession(originKey, false);
    if (currentEntry && currentEntry.optimizing) {
      cancelOptimizeRequest(originKey, originConvId);
      return;
    }
    var inputEl = findComposerInput();
    var serialized = serializeInputWithChips(inputEl);
    var rawText = serialized.text;
    var originChips = serialized.chips;
    if (!rawText) {
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast(tHud("optEmptyInput"), 2200);
      return;
    }
    if (isTrivialPromptInput(rawText)) {
      showToast(tHud("optAlreadyClear"), 1800);
      return;
    }
    if (rawText.length > OPT_MAX_CHARS || utf8ByteLength(rawText) > OPT_MAX_BYTES) {
      showToast(tHud("optInputTooLong"), 2800);
      return;
    }

    var originNormalized = normalizeComparableInput(rawText);
    var entry = getOptimizeSession(originKey, true);
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
      entry.resetTimer = null;
    }
    var myGen = ++entry.gen;
    var reqId = nextBridgeReqId();
    entry.activeReqId = reqId;
    entry.optimizing = true;
    setOptimizeSessionState(originKey, "loading");

    var request = { originKey, entry, myGen, inputEl, originNormalized, originChips };
    var bridgePayload = { text: rawText, conversationId: originConvId };
    var presetIds = typeof getActiveOptimizePresetIds === "function" ? getActiveOptimizePresetIds() : [];
    if (presetIds.length > 0) {
      bridgePayload.presetIds = presetIds;
    }
    // The backend has 60 s including retries. Allow the final CDP reply time to arrive.
    callBridge("optimize_prompt", bridgePayload, 70000, reqId)
      .then(function (res) {
        return applyOptimizeReply(res, request);
      })
      .catch(function (err) {
        if (state.unmounted || myGen !== entry.gen) {
          return;
        }
        if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          return;
        }
        setOptimizeSessionState(originKey, "error");
        var errMsg = (err && err.message) || tHud("optFailed");
        if (errMsg === "请求 Studio 后端超时" || matchesHudMessage(errMsg, "errBridgeTimeout")) {
          errMsg = tHud("optTimeout");
        }
        showToast(errMsg, 3200);
        scheduleOptimizeBtnReset(originKey, myGen, 2000);
      })
      .finally(function () {
        if (myGen === entry.gen) {
          entry.optimizing = false;
          entry.activeReqId = "";
          if (entry.mode === "loading") {
            entry.mode = "idle";
          }
          pruneOptimizeSessionIfIdle(originKey);
        }
        syncOptimizeButtonVisibility(state.observedFooter);
      });
  }
