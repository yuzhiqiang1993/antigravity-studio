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
