  // enabled: null=未收到开关, true=开启, false=关闭；
  // running 记录本轮运行起点；inflight 记录防抖/请求中；cached 保存本轮已生成的候选以便清空后复显；view 为当前灰字浮层。
  var prediction = {
    enabled: null,
    running: null,
    inflight: null,
    cached: null,
    view: null,
    composing: false,
    lastSendAt: 0
  };

  function syncPredictionPreference(data) {
    if (!data) {
      prediction.enabled = null;
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    prediction.enabled = Boolean(pick(data, "prediction_enabled", "predictionEnabled"));
    if (!prediction.enabled) {
      resetPrediction();
      return;
    }
    syncCachedPredictionDisplay();
  }

  function hidePredictionGhost() {
    var v = prediction.view;
    if (!v) return;
    prediction.view = null;
    if (v.resize) v.resize.disconnect();
    if (v.ghost && v.ghost.parentNode) v.ghost.parentNode.removeChild(v.ghost);
    if (v.placeholder) v.placeholder.removeAttribute("data-studio-placeholder");
    if (v.input) v.input.removeAttribute("data-studio-predicting");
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

  function resetPrediction() {
    prediction.running = null;
    prediction.composing = false;
    cancelPredictionInflight();
    clearPredictionCache();
  }

  function dismissPredictionByUser() {
    cancelPredictionInflight();
    clearPredictionCache();
  }

  function notePredictionSend() {
    prediction.lastSendAt = Date.now();
    cancelPredictionInflight();
    clearPredictionCache();
  }

  function isPredictionSendButton(btn) {
    if (!btn || btn.disabled) return false;
    if (btn.type === "submit") return true;
    var hint = [btn.getAttribute("data-testid"), btn.getAttribute("aria-label"), btn.getAttribute("title")].join(" ");
    return /(?:send|submit|发送|傳送)/i.test(hint);
  }

  function isPredictionGhostNode(node) {
    return Boolean(node && prediction.view && prediction.view.ghost && prediction.view.ghost.contains(node));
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

  function hasQueuedComposerMessages(card) {
    if (prediction.lastSendAt > 0 && Date.now() - prediction.lastSendAt < 1200) return true;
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
    }
  }

  function syncPromptPrediction(view) {
    if (prediction.enabled === false) return resetPrediction();
    var conv = sanitizeConvId(pick(view.data, "conversation_id", "conversationId") || "");
    if (!conv || conv !== state.lastConversationId) return resetPrediction();
    var status = resolvePredictionStatus(view.perfData);
    var isRunning = status === "streaming" || view.hostRunning || view.activeSubCount > 0;
    if (isRunning) {
      cancelPredictionInflight();
      clearPredictionCache();
      if (!prediction.running || prediction.running.conv !== conv) prediction.running = { conv: conv, since: Date.now() };
      return;
    }
    if (status !== "ok") return resetPrediction();
    var card = findComposerCard(state.observedFooter);
    if (hasQueuedComposerMessages(card)) {
      cancelPredictionInflight();
      clearPredictionCache();
      return;
    }
    if (prediction.running && prediction.running.conv === conv) {
      if (prediction.enabled !== true) return;
      var run = prediction.running;
      prediction.running = null;
      var input = findComposerInput(state.observedFooter);
      if (!canDisplayPredictionForConv(conv, input)) return;
      startPredictionInflight(conv, run.since, Date.now(), input);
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
    p.timer = setTimeout(function () { requestPrediction(p); }, 450);
  }

  function requestPrediction(p) {
    if (p !== prediction.inflight) return;
    if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
    p.reqId = nextBridgeReqId();
    callBridge("predict_prompt", { conversationId: p.conv, sinceMs: p.since, endedMs: p.ended }, 14000, p.reqId)
      .then(function (res) {
        p.reqId = "";
        if (p !== prediction.inflight) return;
        if (res && res.pending === true && p.retries < 2) {
          p.retries += 1;
          if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
          p.timer = setTimeout(function () { requestPrediction(p); }, 800);
          return;
        }
        prediction.inflight = null;
        var text = res && typeof res.text === "string" ? res.text.trim() : "";
        if (!text || state.unmounted || prediction.enabled !== true || p.conv !== state.lastConversationId || p.conv !== detectConversationId()) return;
        prediction.cached = { conv: p.conv, text: text };
        syncCachedPredictionDisplay();
      })
      .catch(function () {
        if (p === prediction.inflight) prediction.inflight = null;
      });
  }

  function positionPrediction() {
    var v = prediction.view;
    if (!v || !v.ghost || !v.input || !v.input.isConnected) return;
    var rect = v.input.getBoundingClientRect();
    var parent = v.ghost.offsetParent || v.input.parentElement;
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
    var parent = input && input.parentElement;
    if (!parent) return;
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
    var placeholder = parent.querySelector('[data-testid*="placeholder"], [class*="placeholder" i], [class*="pointer-events-none"]');
    var hiddenPlaceholder = null;
    if (placeholder && !placeholder.contains(input) && !input.contains(placeholder) &&
        placeholder.textContent && window.getComputedStyle(placeholder).position === "absolute") {
      hiddenPlaceholder = placeholder;
      placeholder.setAttribute("data-studio-placeholder", "");
    }
    var view = { conv: conv, input: input, text: text, ghost: ghost, placeholder: hiddenPlaceholder, resize: null };
    prediction.view = view;
    input.setAttribute("data-studio-predicting", "");
    parent.appendChild(ghost);
    positionPrediction();
    if (typeof ResizeObserver === "function") {
      view.resize = new ResizeObserver(function () { positionPrediction(); });
      view.resize.observe(input);
      view.resize.observe(parent);
    }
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
      syncCachedPredictionDisplay();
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
        if (!state.unmounted) syncCachedPredictionDisplay();
      }, 0);
      return;
    }
    if (hasComposerInputText(input)) {
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    syncCachedPredictionDisplay();
  }

  function handlePredictionKey(ev) {
    var input = (prediction.view && prediction.view.input) || (prediction.inflight && prediction.inflight.input) || findComposerInput(state.observedFooter);
    if (!input || !ev.target || !input.contains(ev.target)) return false;
    if (ev.key === "Escape") {
      if (prediction.view || prediction.inflight) dismissPredictionByUser();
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
        if (!state.unmounted) syncCachedPredictionDisplay();
      }, 0);
      return false;
    }
    if (ev.key !== "Tab" || ev.repeat || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.defaultPrevented) return false;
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
