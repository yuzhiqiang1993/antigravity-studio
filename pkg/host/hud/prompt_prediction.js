  var PREDICTION_SEND_COOLDOWN_MS = 600;
  var PREDICTION_PENDING_TTL_MS = 300000;
  var PREDICTION_NEW_CHAT_TTL_MS = 15000;
  var PREDICTION_INITIAL_DEBOUNCE_MS = 320;
  var PREDICTION_RETRY_DELAYS_MS = [450, 700, 1000, 1300, 1600];
  var PREDICTION_MAP_LIMIT = 32;

  // enabled: null=未收到开关, true=开启, false=关闭；
  // pendingByConv 跨切会话保留待预测轮次；turnSigByConv 记录各会话基线轮次签名以捕获漏掉 streaming 帧的快答；
  // inflight 记录防抖/请求中；cached 保存本轮已生成的候选以便清空后复显；view 为当前灰字浮层。
  var prediction = {
    enabled: null,
    pendingByConv: new Map(),
    turnSigByConv: new Map(),
    inflight: null,
    cached: null,
    view: null,
    composing: false,
    lastSendAt: 0,
    pendingNewChatAt: 0,
    cooldownTimer: null
  };

  function setBoundedPredictionEntry(map, key, value) {
    if (!map || !key) return;
    if (map.has(key)) map.delete(key);
    map.set(key, value);
    while (map.size > PREDICTION_MAP_LIMIT) {
      var oldest = map.keys().next().value;
      if (oldest === undefined) break;
      map.delete(oldest);
    }
  }

  function clearPredictionCooldownTimer() {
    if (prediction.cooldownTimer) {
      clearTimeout(prediction.cooldownTimer);
      prediction.cooldownTimer = null;
    }
  }

  function armPendingPrediction(conv, sinceMs) {
    if (!conv || prediction.enabled === false) return;
    var now = Date.now();
    var existing = prediction.pendingByConv.get(conv);
    if (existing) {
      existing.armedAt = now;
      if (existing.since <= 0 && sinceMs > 0) existing.since = sinceMs;
      return;
    }
    setBoundedPredictionEntry(prediction.pendingByConv, conv, { since: sinceMs > 0 ? sinceMs : 0, armedAt: now });
  }

  function getActivePendingPrediction(conv) {
    if (!conv) return null;
    var entry = prediction.pendingByConv.get(conv);
    if (!entry) return null;
    if (Date.now() - entry.armedAt > PREDICTION_PENDING_TTL_MS) {
      prediction.pendingByConv.delete(conv);
      return null;
    }
    return entry;
  }

  function notePredictionHostRunning(conv) {
    if (!conv || prediction.enabled === false) return;
    cancelPredictionInflight();
    clearPredictionCache();
    armPendingPrediction(conv, Date.now());
  }

  function syncPredictionPreference(data) {
    if (!data) {
      prediction.enabled = null;
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    prediction.enabled = Boolean(pick(data, "prediction_enabled", "predictionEnabled"));
    if (!prediction.enabled) {
      resetPrediction(true);
      return;
    }
    syncCachedPredictionDisplay();
    tryTriggerPendingPrediction(state.lastConversationId);
  }

  function cancelPredictionInflight() {
    var p = prediction.inflight;
    if (!p) return;
    prediction.inflight = null;
    clearTimeout(p.timer);
    if (!p.reqId) return;
    var pending = state.pending.get(p.reqId);
    if (pending) {
      state.pending.delete(p.reqId);
      clearTimeout(pending.timer);
      pending.reject(new Error("canceled"));
    }
    try {
      window.__studioBridge(JSON.stringify({ reqId: nextBridgeReqId(), action: "cancel_prediction", targetReqId: p.reqId }));
    } catch (_) { /* 宿主已断开。 */ }
  }

  function clearPredictionCache() {
    prediction.cached = null;
    hidePredictionGhost();
  }

  function resetPrediction(clearAll) {
    prediction.composing = false;
    clearPredictionCooldownTimer();
    cancelPredictionInflight();
    clearPredictionCache();
    if (clearAll) {
      prediction.pendingByConv.clear();
      prediction.turnSigByConv.clear();
      prediction.pendingNewChatAt = 0;
    }
  }

  function onPredictionConversationSwitch(nextConv) {
    resetPrediction(false);
    var conv = sanitizeConvId(nextConv || "");
    if (!conv) return;
    if (prediction.pendingNewChatAt > 0 && Date.now() - prediction.pendingNewChatAt <= PREDICTION_NEW_CHAT_TTL_MS) {
      armPendingPrediction(conv, prediction.pendingNewChatAt);
      prediction.pendingNewChatAt = 0;
    }
  }

  function dismissPredictionByUser() {
    clearPredictionCooldownTimer();
    if (state.lastConversationId) {
      prediction.pendingByConv.delete(state.lastConversationId);
    }
    cancelPredictionInflight();
    clearPredictionCache();
  }

  function notePredictionSend() {
    var now = Date.now();
    prediction.lastSendAt = now;
    clearPredictionCooldownTimer();
    cancelPredictionInflight();
    clearPredictionCache();
    var conv = sanitizeConvId(detectConversationId(state.observedFooter) || state.lastConversationId || "");
    if (!conv) {
      prediction.pendingNewChatAt = now;
    } else {
      prediction.pendingByConv.delete(conv);
    }
  }

  function isPredictionSendButton(btn) {
    if (!btn || btn.disabled) return false;
    if (btn.type === "submit") return true;
    var hint = [btn.getAttribute("data-testid"), btn.getAttribute("aria-label"), btn.getAttribute("title")].join(" ");
    return /(?:send|submit|发送|傳送|送信|전송|enviar|kirim|gửi|отправить)/i.test(hint);
  }

  function isWithinPredictionSendCooldown() {
    if (!(prediction.lastSendAt > 0)) return false;
    var elapsed = Date.now() - prediction.lastSendAt;
    return elapsed >= 0 && elapsed < PREDICTION_SEND_COOLDOWN_MS;
  }

  function hasQueuedComposerMessages(card) {
    return isWithinPredictionSendCooldown() || hasHostQueuedMessages(card);
  }

  function resolvePredictionStatus(perfData) {
    var status = pick(perfData, "status");
    if (status) return status;
    return hasSnapshotFields(perfData) ? "ok" : "";
  }

  function canDisplayPredictionForConv(conv, input) {
    if (state.unmounted || prediction.enabled !== true || !conv || conv !== state.lastConversationId ||
        conv !== detectConversationId() || !state.metrics || pick(state.metrics, "conversation_id", "conversationId") !== conv ||
        resolvePredictionStatus(pick(state.metrics, "performance", "metrics")) !== "ok" ||
        numVal(pick(pick(state.metrics, "subagents"), "active_count", "activeCount"), 0) > 0 ||
        detectHostComposerRunning(state.observedFooter) || !input || input !== findComposerInput(state.observedFooter)) return false;
    if (typeof input.closest === "function" &&
        input.closest('[data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]')) return false;
    var card = findComposerCard(state.observedFooter);
    if (hasQueuedComposerMessages(card)) return false;
    try {
      return predictionInputEmpty(input, card);
    } catch (_) { return false; }
  }

  function syncCachedPredictionDisplay() {
    var cached = prediction.cached;
    if (!cached) {
      hidePredictionGhost();
      return;
    }
    var input = findComposerInput(state.observedFooter);
    if (!canDisplayPredictionForConv(cached.conv, input)) {
      hidePredictionGhost();
      return;
    }
    if (prediction.view && prediction.view.input === input && prediction.view.text === cached.text &&
        prediction.view.ghost && prediction.view.ghost.isConnected) {
      syncPredictionPlaceholders(prediction.view);
      positionPrediction();
      return;
    }
    showPredictionGhost(cached.conv, input, cached.text);
  }

  function syncPredictionOnDomMutation() {
    if (state.unmounted) return;
    if (prediction.inflight && (!prediction.inflight.input.isConnected || hasComposerInputText(prediction.inflight.input))) {
      cancelPredictionInflight();
    }
    if (prediction.view && (!prediction.view.input.isConnected || !prediction.view.ghost.isConnected || hasComposerInputText(prediction.view.input))) {
      hidePredictionGhost();
    }
    if (prediction.cached) {
      syncCachedPredictionDisplay();
    } else if (state.lastConversationId && prediction.pendingByConv.has(state.lastConversationId)) {
      tryTriggerPendingPrediction(state.lastConversationId);
    }
  }

  function extractPredictionTurnSig(view) {
    if (!view) return "";
    var perf = view.perfData;
    var ctx = view.ctxData;
    var parts = [];
    if (perf) {
      var logId = String(pick(perf, "log_id", "logId") || "").trim();
      var ts = numVal(pick(perf, "timestamp"), 0);
      var steps = numVal(pick(perf, "session_steps_count", "sessionStepsCount"), 0);
      var reqs = numVal(pick(perf, "session_request_count", "sessionRequestCount"), 0);
      if (logId) parts.push("l:" + logId);
      if (ts > 0) parts.push("t:" + ts);
      if (steps > 0) parts.push("s:" + steps);
      if (reqs > 0) parts.push("r:" + reqs);
    }
    if (ctx) {
      var ctxSteps = numVal(pick(ctx, "steps_count", "stepsCount"), 0);
      if (ctxSteps > 0) parts.push("c:" + ctxSteps);
    }
    return parts.join("|");
  }

  function schedulePredictionCooldownRecheck(conv) {
    if (prediction.cooldownTimer || state.unmounted || !conv) return;
    var remain = Math.max(40, PREDICTION_SEND_COOLDOWN_MS - (Date.now() - prediction.lastSendAt) + 20);
    prediction.cooldownTimer = setTimeout(function () {
      prediction.cooldownTimer = null;
      if (!state.unmounted) tryTriggerPendingPrediction(conv);
    }, remain);
  }

  function tryTriggerPendingPrediction(conv) {
    if (state.unmounted || prediction.enabled !== true || !conv) return false;
    var pending = getActivePendingPrediction(conv);
    if (!pending) return false;
    if (prediction.inflight && prediction.inflight.conv === conv) return true;
    var card = findComposerCard(state.observedFooter);
    if (hasHostQueuedMessages(card)) {
      prediction.pendingByConv.delete(conv);
      cancelPredictionInflight();
      clearPredictionCache();
      return false;
    }
    if (isWithinPredictionSendCooldown()) {
      schedulePredictionCooldownRecheck(conv);
      return false;
    }
    var input = findComposerInput(state.observedFooter);
    if (!canDisplayPredictionForConv(conv, input)) return false;
    startPredictionInflight(conv, pending.since, Date.now(), input);
    return true;
  }

  function syncPromptPrediction(view) {
    if (prediction.enabled === false) return resetPrediction(true);
    var conv = sanitizeConvId(pick(view.data, "conversation_id", "conversationId") || "");
    if (!conv || conv !== state.lastConversationId) return resetPrediction(false);
    var status = resolvePredictionStatus(view.perfData);
    var isRunning = status === "streaming" || view.hostRunning || view.activeSubCount > 0;
    if (isRunning) {
      cancelPredictionInflight();
      clearPredictionCache();
      armPendingPrediction(conv, Date.now());
      return;
    }
    var turnSig = extractPredictionTurnSig(view);
    if (status === "error" || status === "canceled") {
      prediction.pendingByConv.delete(conv);
      if (turnSig) setBoundedPredictionEntry(prediction.turnSigByConv, conv, turnSig);
      resetPrediction(false);
      return;
    }
    if (status !== "ok") {
      // 尚未收到有效 perf 快照（如切会话后的 syncing 帧）时仅暂停展示，不销毁待预测状态。
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (turnSig) {
      var prevSig = prediction.turnSigByConv.get(conv);
      setBoundedPredictionEntry(prediction.turnSigByConv, conv, turnSig);
      // 轮询间隙漏掉极短 streaming 帧时，依据轮次步数/请求签名推进补挂一次预测。
      if (prevSig && prevSig !== turnSig && !prediction.pendingByConv.has(conv)) {
        clearPredictionCache();
        armPendingPrediction(conv, 0);
      }
    }
    var card = findComposerCard(state.observedFooter);
    if (hasHostQueuedMessages(card)) {
      prediction.pendingByConv.delete(conv);
      cancelPredictionInflight();
      clearPredictionCache();
      return;
    }
    if (getActivePendingPrediction(conv)) {
      if (prediction.enabled !== true) return;
      tryTriggerPendingPrediction(conv);
      return;
    }
    if (prediction.inflight && !canDisplayPredictionForConv(prediction.inflight.conv, prediction.inflight.input)) {
      cancelPredictionInflight();
    }
    syncCachedPredictionDisplay();
  }

  function startPredictionInflight(conv, since, ended, input) {
    cancelPredictionInflight();
    var p = { conv: conv, since: since, ended: ended, input: input, timer: null, reqId: "", retries: 0 };
    prediction.inflight = p;
    // 跨过网关退场期及宿主启动本地工具的短暂空档。
    p.timer = setTimeout(function () { requestPrediction(p); }, PREDICTION_INITIAL_DEBOUNCE_MS);
  }

  function requestPrediction(p) {
    if (p !== prediction.inflight) return;
    if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
    p.reqId = nextBridgeReqId();
    callBridge("predict_prompt", { conversationId: p.conv, sinceMs: p.since, endedMs: p.ended }, 14000, p.reqId)
      .then(function (res) {
        p.reqId = "";
        if (p !== prediction.inflight) return;
        if (res && res.pending === true) {
          if (p.retries < PREDICTION_RETRY_DELAYS_MS.length) {
            var delay = PREDICTION_RETRY_DELAYS_MS[p.retries];
            p.retries += 1;
            if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
            p.timer = setTimeout(function () { requestPrediction(p); }, delay);
            return;
          }
          prediction.pendingByConv.delete(p.conv);
          prediction.inflight = null;
          return;
        }
        prediction.inflight = null;
        prediction.pendingByConv.delete(p.conv);
        var text = res && typeof res.text === "string" ? res.text.trim() : "";
        if (!text || state.unmounted || prediction.enabled !== true || p.conv !== state.lastConversationId || p.conv !== detectConversationId()) return;
        prediction.cached = { conv: p.conv, text: text };
        syncCachedPredictionDisplay();
      })
      .catch(function () {
        if (p === prediction.inflight) prediction.inflight = null;
      });
  }

  function onPredictionEdit(ev) {
    if (state.unmounted || !ev) return;
    var input = (prediction.view && prediction.view.input) || (prediction.inflight && prediction.inflight.input) || findComposerInput(state.observedFooter);
    if (!input || !ev.target || !input.contains(ev.target)) return;
    if (ev.type === "compositionstart") {
      prediction.composing = true;
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (ev.type === "compositionend") {
      prediction.composing = false;
      if (prediction.cached) syncCachedPredictionDisplay();
      else tryTriggerPendingPrediction(state.lastConversationId);
      return;
    }
    if (ev.type === "beforeinput") {
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (ev.type === "paste" || ev.type === "cut") {
      cancelPredictionInflight();
      hidePredictionGhost();
      setTimeout(function () {
        if (state.unmounted) return;
        if (prediction.cached) syncCachedPredictionDisplay();
        else tryTriggerPendingPrediction(state.lastConversationId);
      }, 0);
      return;
    }
    if (hasComposerInputText(input)) {
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (prediction.cached) {
      syncCachedPredictionDisplay();
    } else {
      tryTriggerPendingPrediction(state.lastConversationId);
    }
  }

  function handlePredictionKey(ev) {
    var input = (prediction.view && prediction.view.input) || (prediction.inflight && prediction.inflight.input) || findComposerInput(state.observedFooter);
    if (!input || !ev.target || !input.contains(ev.target)) return false;
    if (ev.key === "Escape") {
      if (prediction.view || prediction.inflight || (state.lastConversationId && prediction.pendingByConv.has(state.lastConversationId))) {
        dismissPredictionByUser();
      }
      return false;
    }
    if (ev.key === "Enter" && !ev.shiftKey && !ev.altKey && !ev.ctrlKey && !ev.metaKey && !ev.isComposing && ev.keyCode !== 229) {
      if (hasComposerInputText(input)) notePredictionSend();
      return false;
    }
    if (ev.isComposing || ev.keyCode === 229) {
      cancelPredictionInflight();
      hidePredictionGhost();
      return false;
    }
    if (ev.key === "Backspace" || ev.key === "Delete") {
      cancelPredictionInflight();
      hidePredictionGhost();
      setTimeout(function () {
        if (state.unmounted) return;
        if (prediction.cached) syncCachedPredictionDisplay();
        else tryTriggerPendingPrediction(state.lastConversationId);
      }, 0);
      return false;
    }
    var isAcceptKey = ev.key === "Tab" || ev.key === "ArrowRight";
    if (!isAcceptKey || ev.repeat || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.defaultPrevented) return false;
    var v = prediction.view;
    if (!v || !v.ghost || !v.ghost.isConnected || !canDisplayPredictionForConv(v.conv, v.input) || state.openHudPopover ||
        document.querySelector('[role="listbox"] [aria-selected="true"], [role="menu"] [data-highlighted]')) {
      hidePredictionGhost();
      return false;
    }
    var live = serializeInputWithChips(v.input);
    hidePredictionGhost();
    if (live.text || live.chips.length) return false;
    ev.preventDefault();
    ev.stopPropagation();
    if (ev.stopImmediatePropagation) ev.stopImmediatePropagation();
    var targetConv = v.conv;
    var targetInput = v.input;
    var targetText = v.text;
    var canCommit = function () {
      return !state.unmounted && prediction.enabled === true && !prediction.composing && targetInput.isConnected &&
        detectConversationId() === targetConv && findComposerInput() === targetInput &&
        (readInputText(targetInput) === targetText || predictionInputEmpty(targetInput, findComposerCard(state.observedFooter)));
    };
    writeBackInputText(targetInput, targetText, [], live.lexicalSnapshot, canCommit);
    return true;
  }

  optHud.syncPromptPrediction = syncPromptPrediction;
  optHud.syncPredictionPreference = syncPredictionPreference;
  optHud.resetPrediction = resetPrediction;
  optHud.onPredictionConversationSwitch = onPredictionConversationSwitch;
  optHud.onPredictionEdit = onPredictionEdit;
  optHud.handlePredictionKey = handlePredictionKey;
  optHud.notePredictionHostRunning = notePredictionHostRunning;
  optHud.notePredictionSend = notePredictionSend;
  optHud.isPredictionSendButton = isPredictionSendButton;
  optHud.syncCachedPredictionDisplay = syncCachedPredictionDisplay;
  optHud.syncPredictionOnDomMutation = syncPredictionOnDomMutation;
  optHud.isPredictionGhostNode = isPredictionGhostNode;
  optHud.isPredictionEnabled = function () { return prediction.enabled !== false; };
