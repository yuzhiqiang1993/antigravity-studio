  function isPlaceholderConvId(raw) {
    if (!raw || typeof raw !== "string") {
      return false;
    }
    var lower = raw.trim().toLowerCase();
    return lower === "" ||
      lower === "conversation" ||
      lower === "new" ||
      lower === "new-chat" ||
      lower === "new_chat" ||
      lower === "default" ||
      lower === "placeholder" ||
      lower === "null" ||
      lower === "undefined";
  }

  function sanitizeConvId(raw) {
    if (typeof raw !== "string") {
      return "";
    }
    var v = raw.trim();
    if (!v || isPlaceholderConvId(v)) {
      return "";
    }
    if (v.length > 128 || v.indexOf("..") >= 0 || !/^[A-Za-z0-9._:-]+$/.test(v)) {
      return "";
    }
    return v;
  }

  function extractIdFromPropsObj(props) {
    if (!props || typeof props !== "object") {
      return "";
    }
    var direct = sanitizeConvId(
      props.cascadeId ||
      props.conversationId ||
      props.sessionId ||
      props["data-cascade-id"] ||
      props["data-conversation-id"] ||
      ""
    );
    if (direct) {
      return direct;
    }
    if (props.cascade && typeof props.cascade === "object") {
      var fromCascade = sanitizeConvId(props.cascade.cascadeId || props.cascade.conversationId || props.cascade.id || "");
      if (fromCascade) {
        return fromCascade;
      }
    }
    var containers = [props.cascadeContext, props.data, props.value];
    for (var i = 0; i < containers.length; i++) {
      var c = containers[i];
      if (!c || typeof c !== "object") {
        continue;
      }
      var fromCtx = sanitizeConvId(c.cascadeId || c.conversationId || c.sessionId || "");
      if (fromCtx) {
        return fromCtx;
      }
      if (c.cascadeContext && typeof c.cascadeContext === "object") {
        var deepCtx = sanitizeConvId(c.cascadeContext.cascadeId || c.cascadeContext.conversationId || "");
        if (deepCtx) {
          return deepCtx;
        }
      }
    }
    return "";
  }

  function hasOwnProp(obj, key) {
    return Boolean(obj && Object.prototype.hasOwnProperty.call(obj, key));
  }

  function isExplicitBlankFiberProps(props) {
    if (!props || typeof props !== "object") {
      return false;
    }
    if (props.inExistingConversation === false || props.draftScopeKey === "__home__") {
      return true;
    }
    var hasConvKey = hasOwnProp(props, "cascadeId") || hasOwnProp(props, "conversationId");
    if (hasConvKey) {
      var rawCascade = hasOwnProp(props, "cascadeId") ? props.cascadeId : undefined;
      var rawConv = hasOwnProp(props, "conversationId") ? props.conversationId : undefined;
      var hasValidCascade = typeof rawCascade === "string" && sanitizeConvId(rawCascade) !== "";
      var hasValidConv = typeof rawConv === "string" && sanitizeConvId(rawConv) !== "";
      if (!hasValidCascade && !hasValidConv) {
        var cascadeBlank = !hasOwnProp(props, "cascadeId") || rawCascade == null || (typeof rawCascade === "string" && (rawCascade.trim() === "" || isPlaceholderConvId(rawCascade)));
        var convBlank = !hasOwnProp(props, "conversationId") || rawConv == null || (typeof rawConv === "string" && (rawConv.trim() === "" || isPlaceholderConvId(rawConv)));
        if (cascadeBlank && convBlank) {
          return true;
        }
      }
    }
    return false;
  }

  function isHomeNewChatView(footer) {
    if (!footer || typeof footer.closest !== "function") {
      return false;
    }
    if (footer.closest('.agy-home, [data-testid="home-view"], [data-testid="new-chat-view"]')) {
      return true;
    }
    var convView = footer.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
    if (!convView) {
      var dropScope = footer.closest("[data-media-drop-scope]");
      if (dropScope && typeof dropScope.querySelector === "function" && dropScope.querySelector('[data-testid="home-greeting"]')) {
        return true;
      }
    }
    return false;
  }

  function inspectReactFiberConversation(footer) {
    try {
      var card = findComposerCard(footer);
      var input = findComposerInput(footer);
      var anchors = [];
      if (input) anchors.push(input);
      if (card && card !== input) anchors.push(card);
      if (footer && footer !== card) anchors.push(footer);

      for (var a = 0; a < anchors.length; a++) {
        var elNode = anchors[a];
        for (var depth = 0; elNode && depth < 12; depth++) {
          var keys = Object.keys(elNode);
          for (var k = 0; k < keys.length; k++) {
            var key = keys[k];
            if (key.indexOf("__reactProps$") === 0) {
              var rp = elNode[key];
              if (isExplicitBlankFiberProps(rp)) {
                return { id: "", explicitBlank: true };
              }
              var foundProps = extractIdFromPropsObj(rp);
              if (foundProps) {
                return { id: foundProps, explicitBlank: false };
              }
            } else if (key.indexOf("__reactFiber$") === 0 || key.indexOf("__reactInternalInstance$") === 0) {
              var fiber = elNode[key];
              for (var hops = 0; fiber && hops < 24; hops++) {
                if (isExplicitBlankFiberProps(fiber.memoizedProps) || isExplicitBlankFiberProps(fiber.pendingProps)) {
                  return { id: "", explicitBlank: true };
                }
                var fromMemo = extractIdFromPropsObj(fiber.memoizedProps);
                if (fromMemo) {
                  return { id: fromMemo, explicitBlank: false };
                }
                var fromPend = extractIdFromPropsObj(fiber.pendingProps);
                if (fromPend) {
                  return { id: fromPend, explicitBlank: false };
                }
                fiber = fiber.return;
              }
            }
          }
          elNode = elNode.parentElement;
        }
      }
    } catch (_) {
      // 忽略 React 内部属性访问异常
    }
    return { id: "", explicitBlank: false };
  }

  function findModelTrigger(footer) {
    try {
      var scope = footer || findComposerFooter() || document;
      var btn = scope.querySelector(MODEL_TRIGGER_SELECTOR);
      if (btn || scope === document) return btn;
      var card = findComposerCard(scope);
      return card && card.querySelector(MODEL_TRIGGER_SELECTOR);
    } catch (_) {
      return null;
    }
  }

  function readModelTriggerLabel(btn) {
    return btn && typeof btn.textContent === "string" ? btn.textContent.trim().slice(0, 80) : "";
  }

  function readModelContextWindow(btn) {
    var raw = btn && typeof btn.getAttribute === "function" ? (btn.getAttribute("data-context-window") || "").trim() : "";
    return /^\d+(?:\.\d+)?\s*[kKmM]$/.test(raw) ? raw : "";
  }

  function detectConversationId(footer) {
    try {
      var localFooter = footer || ((state.observedFooter && state.observedFooter.isConnected) ? state.observedFooter : null) || findComposerFooter();

      // P0: 明确的新会话主页视图（如 .agy-home / home-greeting），禁止向外层 Fiber、URL 或侧边栏借用旧会话 ID
      if (isHomeNewChatView(localFooter)) {
        return "";
      }

      // P1: 从当前 Composer 局部 DOM 节点沿 React Fiber / Props 向上提取真实的 cascadeId；
      // 若 Composer 自身已显式声明无会话（如 inExistingConversation=false 或 cascadeId=undefined），立即停止，不向外层 Layout 穿刺。
      var fiberResult = inspectReactFiberConversation(localFooter);
      if (fiberResult.id) {
        return fiberResult.id;
      }
      if (fiberResult.explicitBlank) {
        return "";
      }

      // P2: 严格以当前 Footer 的祖先视图查找会话属性，严禁全局抓取侧边栏或隐藏页签
      var explicitBlankContainer = false;
      if (localFooter && typeof localFooter.closest === "function") {
        var container = localFooter.closest('[data-testid="conversation-view"], [data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]');
        if (container) {
          var rawContainerId = container.getAttribute("data-cascade-id") || container.getAttribute("data-conversation-id") || container.getAttribute("data-session-id") || "";
          var trimmedContainerId = rawContainerId.trim();
          if (trimmedContainerId !== "" && isPlaceholderConvId(trimmedContainerId)) {
            return "";
          }
          var cleanContainerId = sanitizeConvId(rawContainerId);
          if (cleanContainerId) {
            return cleanContainerId;
          }
          // 已位于会话视图内但未绑定有效 ID，禁止回退到 P4 侧边栏的旧选中行
          explicitBlankContainer = true;
        }
        var ancestorWithId = localFooter.closest("[data-cascade-id], [data-conversation-id], [data-session-id]");
        if (ancestorWithId) {
          var rawAncestorId = ancestorWithId.getAttribute("data-cascade-id") || ancestorWithId.getAttribute("data-conversation-id") || ancestorWithId.getAttribute("data-session-id") || "";
          var cleanAncestorId = sanitizeConvId(rawAncestorId);
          if (cleanAncestorId) {
            return cleanAncestorId;
          }
        }
      }

      // P3: 当前路由 URL 参数与 UUID 路径
      var search = new URLSearchParams(window.location.search || "");
      var keys = ["conversationId", "conversation_id", "sessionId", "session_id", "cascadeId", "id"];
      for (var i = 0; i < keys.length; i++) {
        var v = sanitizeConvId(search.get(keys[i]) || "");
        if (v) {
          return v;
        }
      }
      var hash = window.location.hash || "";
      var qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        var hSearch = new URLSearchParams(hash.slice(qIdx + 1));
        for (var j = 0; j < keys.length; j++) {
          var hv = sanitizeConvId(hSearch.get(keys[j]) || "");
          if (hv) {
            return hv;
          }
        }
      }
      var full = (window.location.pathname || "") + " " + hash;
      var uuidMatch = full.match(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i);
      if (uuidMatch) {
        var urlUuid = sanitizeConvId(uuidMatch[0]);
        if (urlUuid) {
          return urlUuid;
        }
      }

      // P4: 若当前并非明确的新建空白占位符，仅当侧边栏存在唯一选中行时再兜底匹配
      if (!explicitBlankContainer) {
        var selectedRows = document.querySelectorAll('[data-testid="conversation-row-sidebar"][data-selected="true"][data-cascade-id]');
        if (selectedRows && selectedRows.length === 1) {
          var rowId = sanitizeConvId(selectedRows[0].getAttribute("data-cascade-id") || "");
          if (rowId) {
            return rowId;
          }
        }
      }
    } catch (_) {
      // 忽略会话 ID 探测异常
    }
    return "";
  }
