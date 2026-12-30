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
    return /(?:send|submit|发送|傳送)/i.test(hint);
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

  var PREDICTION_INTERACTIVE_TAGS = { BUTTON: 1, A: 1, INPUT: 1, TEXTAREA: 1, SELECT: 1, SVG: 1 };
  var PREDICTION_INTERACTIVE_ROLES = {
    button: 1, link: 1, menu: 1, menuitem: 1, listbox: 1, option: 1, dialog: 1, tooltip: 1, tab: 1, combobox: 1
  };

  function isPredictionGhostNode(node) {
    return Boolean(node && prediction.view && prediction.view.ghost && prediction.view.ghost.contains(node));
  }

  function hidePredictionGhost() {
    var v = prediction.view;
    if (!v) return;
    prediction.view = null;
    if (v.resize) v.resize.disconnect();
    if (v.observer) v.observer.disconnect();
    if (v.onFocus && v.scope && typeof v.scope.removeEventListener === "function") {
      v.scope.removeEventListener("focusin", v.onFocus, true);
      v.scope.removeEventListener("focusout", v.onFocus, true);
    }
    if (v.ghost && v.ghost.parentNode) v.ghost.parentNode.removeChild(v.ghost);
    clearMarkedPlaceholders(v.placeholders, v.scope);
    if (v.input) v.input.removeAttribute("data-studio-predicting");
  }

  function hasQueuedMessagesInFiber(anchor) {
    if (!anchor || typeof Object.keys !== "function") return false;
    try {
      var keys = Object.keys(anchor);
      var fiberKey = "";
      for (var i = 0; i < keys.length; i += 1) {
        if (keys[i].indexOf("__reactFiber$") === 0 || keys[i].indexOf("__reactInternalInstance$") === 0) {
          fiberKey = keys[i];
          break;
        }
      }
      if (!fiberKey) return false;
      var cur = anchor[fiberKey];
      var propsKeys = ["queuedMessages", "queuedUserMessages", "messageQueue", "pendingMessages", "pendingUserMessages"];
      for (var depth = 0; cur && depth < 18; depth += 1, cur = cur.return) {
        var sources = [cur.memoizedProps, cur.pendingProps];
        for (var s = 0; s < sources.length; s += 1) {
          var obj = sources[s];
          if (!obj || typeof obj !== "object") continue;
          if (typeof obj.queuedCount === "number" && obj.queuedCount > 0) return true;
          for (var k = 0; k < propsKeys.length; k += 1) {
            var val = obj[propsKeys[k]];
            if (Array.isArray(val) && val.length > 0) return true;
          }
        }
      }
    } catch (_) { /* 忽略 Fiber 读取异常 */ }
    return false;
  }

  function hasHostQueuedMessages(card) {
    if (!card) return false;
    if (hasQueuedMessagesInFiber(card)) return true;
    var scope = (typeof card.closest === "function" && card.closest('[data-testid="conversation-view"]')) || card.parentElement || card;
    if (!scope || typeof scope.querySelectorAll !== "function") return false;
    try {
      var nodes = scope.querySelectorAll('[data-testid*="queue"], [data-testid*="queued"], [data-testid*="pending-message"], [aria-label*="queued"], [aria-label*="Queued"], [aria-label*="排队"]');
      for (var i = 0; i < nodes.length; i += 1) {
        var n = nodes[i];
        if (!n || (state.hudEl && state.hudEl.contains(n)) || (state.topEl && state.topEl.contains(n)) || isPredictionGhostNode(n)) continue;
        if (isVisibleHostNode(n) && String(n.textContent || "").trim() !== "") return true;
      }
    } catch (_) { /* 忽略宿主选择器异常 */ }
    return false;
  }

  function hasVisibleNativeGhostText(card) {
    if (!card || typeof card.querySelectorAll !== "function") return false;
    try {
      var nodes = card.querySelectorAll('[data-ghost-text], [data-testid="ghost-text"]');
      for (var i = 0; i < nodes.length; i += 1) {
        var n = nodes[i];
        if (!n || isPredictionGhostNode(n)) continue;
        if (isVisibleHostNode(n) && String(n.textContent || "").replace(/[\u200B\uFEFF]/g, "").trim() !== "") return true;
      }
    } catch (_) { /* 忽略探测异常 */ }
    return false;
  }

  function isLexicalEditorBlank(editor) {
    if (typeof editor.isComposing === "function" && editor.isComposing()) return false;
    var snapshot = editor.getEditorState();
    if (!snapshot) return false;
    if (snapshot._nodeMap && typeof snapshot._nodeMap.values === "function") {
      for (var node of snapshot._nodeMap.values()) {
        if (!node || typeof node.getType !== "function") return false;
        var nt = String(node.getType() || "");
        if (nt === "root" || nt === "paragraph" || nt === "linebreak" || nt === "artificial") continue;
        if (nt === "text" || nt === "ghost-text") {
          var raw = typeof node.__text === "string" ? node.__text : (typeof node.getTextContent === "function" ? node.getTextContent() : "");
          if (String(raw || "").replace(/[\u200B\uFEFF]/g, "").trim() !== "") return false;
          continue;
        }
        return false;
      }
      return true;
    }
    if (typeof snapshot.toJSON !== "function") return false;
    var root = snapshot.toJSON().root;
    return Boolean(root && root.children && root.children.every(function (block) {
      return block.type === "paragraph" && block.children && block.children.every(function (child) {
        if (child.type === "linebreak" || child.type === "artificial") return true;
        return (child.type === "text" || child.type === "ghost-text") && !String(child.text || "").replace(/[\u200B\uFEFF]/g, "").trim();
      });
    }));
  }

  function predictionInputEmpty(input, card) {
    if (!input || !input.isConnected || !card || !card.contains(input) || input.disabled || input.readOnly ||
        input.getAttribute("aria-disabled") === "true" || prediction.composing || !isVisibleHostNode(input) ||
        hasComposerInputText(input)) return false;
    // 预测仅避让真实媒体、引用芯片与可见非空原生灰字，不误伤工具栏图标或空占位节点。
    if (hasMediaDescendant(input) || input.querySelector('[data-lexical-decorator], [contenteditable="false"], [data-skill], [data-mention]') ||
        card.querySelector('[data-attachment-type], [data-testid*="attachment-chip"], [data-testid*="attachment-preview"]') ||
        hasVisibleNativeGhostText(card)) return false;
    var editor = findLexicalEditor(input);
    return editor ? isLexicalEditorBlank(editor) : true;
  }

  function safePredictionStyle(node) {
    if (!node || typeof window.getComputedStyle !== "function") return null;
    try { return window.getComputedStyle(node) || null; } catch (_) { return null; }
  }

  function safePredictionRect(node) {
    if (!node || typeof node.getBoundingClientRect !== "function") return null;
    try {
      var r = node.getBoundingClientRect();
      if (!r || !(r.width > 0) || !(r.height > 0)) return null;
      return { left: r.left, top: r.top, width: r.width, height: r.height, right: r.left + r.width, bottom: r.top + r.height };
    } catch (_) { return null; }
  }

  function rectOverlap(a, b) {
    if (!a || !b) return { x: 0, y: 0 };
    return {
      x: Math.min(a.right, b.right) - Math.max(a.left, b.left),
      y: Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top)
    };
  }

  function isPredictionInteractiveNode(node) {
    if (!node) return false;
    if (PREDICTION_INTERACTIVE_TAGS[String(node.tagName || "").toUpperCase()]) return true;
    var role = typeof node.getAttribute === "function" ? String(node.getAttribute("role") || "").trim().toLowerCase() : "";
    return Boolean(role && PREDICTION_INTERACTIVE_ROLES[role]);
  }

  function hasPredictionInteractiveDescendant(root) {
    var kids = root && root.children;
    if (!kids) return false;
    for (var i = 0; i < kids.length; i += 1) {
      var ch = kids[i];
      if (!ch || (ch.nodeType !== undefined && ch.nodeType !== 1)) continue;
      if (isPredictionInteractiveNode(ch) || hasPredictionInteractiveDescendant(ch)) return true;
    }
    return false;
  }

  function hasPredictionPlaceholderHint(node) {
    if (!node || typeof node.getAttribute !== "function") return false;
    var testId = String(node.getAttribute("data-testid") || "").toLowerCase();
    var cls = String(node.className || "").toLowerCase();
    return testId.indexOf("placeholder") >= 0 || cls.indexOf("placeholder") >= 0 ||
      node.getAttribute("data-placeholder") !== null || node.getAttribute("aria-placeholder") !== null;
  }

  function isHostPlaceholderCandidate(node, input, inputRect, footerRect) {
    var cs = safePredictionStyle(node);
    if (cs && cs.display === "none") return false;
    var cls = String(node.className || "").toLowerCase();
    var hasHint = hasPredictionPlaceholderHint(node);
    var pos = cs && cs.position ? String(cs.position).toLowerCase() : "";
    var pe = cs && cs.pointerEvents ? String(cs.pointerEvents).toLowerCase() : "";
    var isOverlay = pe === "none" || pos === "absolute" || pos === "fixed" ||
      cls.indexOf("pointer-events-none") >= 0 || cls.indexOf("select-none") >= 0 ||
      (typeof node.getAttribute === "function" && node.getAttribute("aria-hidden") === "true");
    var elRect = safePredictionRect(node);
    if (!inputRect) return hasHint || isOverlay;
    if (!elRect) return false;
    var ov = rectOverlap(inputRect, elRect);
    if (ov.x < 4 || ov.y < 4) return false;
    if (hasHint) return true;
    // 若节点同时覆盖到底部工具栏，属于整卡级蒙层而非输入区占位文字。
    if (footerRect && (footerRect.top >= inputRect.bottom - 2 || footerRect.bottom <= inputRect.top + 2)) {
      if (rectOverlap(footerRect, elRect).y >= 8) return false;
    }
    var nearStart = (cs && cs.direction === "rtl")
      ? elRect.right >= inputRect.right - Math.max(80, inputRect.width * 0.5)
      : elRect.left <= inputRect.left + Math.max(80, inputRect.width * 0.5);
    var coversBody = elRect.width >= inputRect.width * 0.45;
    if (isOverlay) return nearStart || coversBody;
    // 兼容 CSS Grid 同格叠放、无特定类名与 pointer-events 的纯文本占位节点。
    return node.parentElement === input.parentElement && nearStart &&
      elRect.left >= inputRect.left - 8 && elRect.top >= inputRect.top - 8 && elRect.top < inputRect.bottom - 4;
  }

  function findHostPlaceholderNodes(input, scope, ghost) {
    var out = [];
    if (!input || !scope) return out;
    var inputRect = safePredictionRect(input);
    var footer = state.observedFooter;
    var footerRect = footer ? safePredictionRect(footer) : null;
    function walk(parent) {
      var kids = parent && parent.children;
      if (!kids) return;
      for (var i = 0; i < kids.length; i += 1) {
        var node = kids[i];
        if (!node || (node.nodeType !== undefined && node.nodeType !== 1)) continue;
        if (node === input || node === ghost || node === footer || node === state.hudEl || node === state.topEl) continue;
        if (typeof node.contains === "function" && node.contains(input)) {
          walk(node);
          continue;
        }
        if (isPredictionInteractiveNode(node)) continue;
        if (footer && typeof node.contains === "function" && node.contains(footer)) {
          walk(node);
          continue;
        }
        var rawText = String(node.textContent || "").replace(/[\u200B\uFEFF]/g, "").trim();
        if (!rawText) continue;
        if (hasPredictionInteractiveDescendant(node)) {
          walk(node);
          continue;
        }
        if (isHostPlaceholderCandidate(node, input, inputRect, footerRect)) {
          out.push(node);
          continue;
        }
        walk(node);
      }
    }
    walk(scope);
    return out;
  }

  function clearMarkedPlaceholders(nodes, scope) {
    if (Array.isArray(nodes)) {
      for (var i = 0; i < nodes.length; i += 1) {
        if (nodes[i] && typeof nodes[i].removeAttribute === "function") {
          nodes[i].removeAttribute("data-studio-placeholder");
        }
      }
    }
    if (!scope || !scope.isConnected) return;
    (function cleanup(parent) {
      var kids = parent && parent.children;
      if (!kids) return;
      for (var j = 0; j < kids.length; j += 1) {
        var ch = kids[j];
        if (!ch || (ch.nodeType !== undefined && ch.nodeType !== 1)) continue;
        if (typeof ch.getAttribute === "function" && ch.getAttribute("data-studio-placeholder") !== null) {
          ch.removeAttribute("data-studio-placeholder");
        }
        cleanup(ch);
      }
    })(scope);
  }

  function syncPredictionPlaceholders(view) {
    if (!view || !view.input || !view.input.isConnected || !view.scope) return;
    var next = findHostPlaceholderNodes(view.input, view.scope, view.ghost);
    var prev = view.placeholders || [];
    for (var i = 0; i < prev.length; i += 1) {
      if (prev[i] && next.indexOf(prev[i]) === -1 && typeof prev[i].removeAttribute === "function") {
        prev[i].removeAttribute("data-studio-placeholder");
      }
    }
    for (var j = 0; j < next.length; j += 1) {
      if (next[j].getAttribute("data-studio-placeholder") === null) {
        next[j].setAttribute("data-studio-placeholder", "");
      }
    }
    view.placeholders = next;
  }

  function findPredictionHostContainer(input, card) {
    var cur = input && input.parentElement;
    if (!cur) return null;
    var stop = card && typeof card.contains === "function" && card.contains(input) ? card : null;
    var node = cur;
    for (var depth = 0; node && depth < 6; depth += 1) {
      var cs = safePredictionStyle(node);
      var pos = cs && cs.position ? String(cs.position).toLowerCase() : "";
      if (pos && pos !== "static") return node;
      if (node === stop) break;
      node = node.parentElement;
    }
    return cur;
  }

  function isOwnPredictionMutation(mutations, ghost) {
    if (!mutations || !mutations.length) return false;
    for (var i = 0; i < mutations.length; i += 1) {
      var m = mutations[i];
      if (!m) continue;
      if (ghost && m.target && typeof ghost.contains === "function" && ghost.contains(m.target)) continue;
      if (m.type === "childList") {
        var added = m.addedNodes || [];
        var removed = m.removedNodes || [];
        var onlyGhost = (added.length > 0 || removed.length > 0);
        for (var a = 0; a < added.length; a += 1) if (added[a] !== ghost) onlyGhost = false;
        for (var r = 0; r < removed.length; r += 1) if (removed[r] !== ghost) onlyGhost = false;
        if (onlyGhost) continue;
      }
      return false;
    }
    return true;
  }

  function positionPrediction() {
    var v = prediction.view;
    if (!v || !v.ghost || !v.input || !v.input.isConnected) return;
    var rect = v.input.getBoundingClientRect();
    var parent = v.ghost.offsetParent || v.container || v.input.parentElement;
    if (!parent) return;
    var base = parent.getBoundingClientRect();
    var css = window.getComputedStyle(v.input);
    var left = (parseFloat(css.paddingLeft) || 0) + (v.input.clientLeft || 0);
    var top = (parseFloat(css.paddingTop) || 0) + (v.input.clientTop || 0);
    var style = v.ghost.style;
    style.left = (rect.left - base.left + left + (parent.scrollLeft || 0) - (parent.clientLeft || 0)) + "px";
    style.top = (rect.top - base.top + top + (parent.scrollTop || 0) - (parent.clientTop || 0)) + "px";
    style.width = Math.max(0, rect.width - left - (parseFloat(css.paddingRight) || 0) - 4) + "px";
    style.color = css.color;
    style.fontFamily = css.fontFamily;
    style.fontSize = css.fontSize;
    style.fontWeight = css.fontWeight;
    style.lineHeight = css.lineHeight;
  }

  function showPredictionGhost(conv, input, text) {
    hidePredictionGhost();
    var card = findComposerCard(state.observedFooter);
    var container = findPredictionHostContainer(input, card);
    if (!container) return;
    var scope = card && typeof card.contains === "function" && card.contains(input) ? card : container;
    // 独立的兄弟节点不进入 Lexical 状态、宿主草稿、复制内容或撤销栈。
    var ghost = el("div", "agy-studio-prediction");
    var span = el("span");
    span.textContent = text;
    span.setAttribute("dir", "auto");
    var tab = el("kbd");
    tab.textContent = "Tab";
    ghost.appendChild(span);
    ghost.appendChild(tab);
    ghost.setAttribute("role", "status");
    ghost.setAttribute("aria-live", "polite");
    var view = {
      conv: conv,
      input: input,
      text: text,
      ghost: ghost,
      container: container,
      scope: scope,
      placeholders: [],
      resize: null,
      observer: null,
      onFocus: null
    };
    prediction.view = view;
    input.setAttribute("data-studio-predicting", "");
    container.appendChild(ghost);
    syncPredictionPlaceholders(view);
    positionPrediction();
    if (typeof scope.addEventListener === "function") {
      view.onFocus = function () {
        if (state.unmounted || prediction.view !== view) return;
        syncPredictionPlaceholders(view);
        positionPrediction();
      };
      scope.addEventListener("focusin", view.onFocus, true);
      scope.addEventListener("focusout", view.onFocus, true);
    }
    if (typeof ResizeObserver === "function") {
      view.resize = new ResizeObserver(function () {
        if (prediction.view !== view) return;
        syncPredictionPlaceholders(view);
        positionPrediction();
      });
      view.resize.observe(input);
      if (container !== input) view.resize.observe(container);
    }
    // 宿主常在清空或切态后异步挂载/改属性显隐占位文字，局部监听并在同帧隐藏。
    if (typeof MutationObserver === "function") {
      view.observer = new MutationObserver(function (mutations) {
        if (state.unmounted || prediction.view !== view) return;
        if (isOwnPredictionMutation(mutations, view.ghost)) return;
        if (!view.input.isConnected || !view.ghost.isConnected || hasComposerInputText(view.input) || hasVisibleNativeGhostText(card)) {
          hidePredictionGhost();
          return;
        }
        syncPredictionPlaceholders(view);
        positionPrediction();
      });
      view.observer.observe(scope, {
        childList: true,
        subtree: true,
        characterData: true,
        attributes: true,
        attributeFilter: ["class", "style", "hidden", "aria-hidden", "data-placeholder", "placeholder"]
      });
    }
  }
