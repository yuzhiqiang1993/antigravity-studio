  function nextBridgeReqId() {
    return "hud-" + (++state.reqSeq) + "-" + Date.now();
  }

  function callBridge(action, extraPayload, timeoutMs, customReqId) {
    return new Promise(function (resolve, reject) {
      if (state.unmounted) {
        reject(new Error(tHud("errHudUnmounted")));
        return;
      }
      if (typeof window.__studioBridge !== "function") {
        var notReadyErr = new Error(tHud("errBridgeNotReady"));
        notReadyErr.code = "BRIDGE_DISCONNECTED";
        reject(notReadyErr);
        return;
      }
      var reqId = customReqId || nextBridgeReqId();
      var timer = setTimeout(function () {
        if (state.pending.has(reqId)) {
          state.pending.delete(reqId);
          var timeoutErr = new Error(tHud("errBridgeTimeout"));
          timeoutErr.code = "BRIDGE_DISCONNECTED";
          reject(timeoutErr);
        }
      }, timeoutMs || 15000);

      state.pending.set(reqId, {
        resolve: resolve,
        reject: reject,
        timer: timer
      });

      var body = Object.assign(
        {
          reqId: reqId,
          action: action,
          conversationId: detectConversationId()
        },
        extraPayload || {}
      );
      try {
        window.__studioBridge(JSON.stringify(body));
      } catch (err) {
        clearTimeout(timer);
        state.pending.delete(reqId);
        reject(err);
      }
    });
  }

  function studioOnBridgeReplyHandler(reqId, resultJson) {
    var entry = state.pending.get(reqId);
    if (!entry) {
      return;
    }
    clearTimeout(entry.timer);
    state.pending.delete(reqId);

    var parsed = resultJson;
    if (typeof resultJson === "string") {
      try {
        parsed = resultJson ? JSON.parse(resultJson) : {};
      } catch (err) {
        entry.reject(new Error(tHud("errParseReply", { err: err.message })));
        return;
      }
    }
    if (parsed && (parsed.ok === false || (typeof parsed.error === "string" && parsed.error !== ""))) {
      entry.reject(new Error(parsed.error || tHud("errRequestFailed")));
      return;
    }
    entry.resolve(parsed || {});
  }
  window.__studioOnBridgeReply = studioOnBridgeReplyHandler;

  function studioOnMetricsUpdateHandler(payloadJson) {
    if (state.unmounted) {
      return;
    }
    var parsed = payloadJson;
    if (typeof payloadJson === "string") {
      try {
        parsed = payloadJson ? JSON.parse(payloadJson) : null;
      } catch (_) {
        return;
      }
    }
    // 带 kind 的通知不是指标快照，不能覆盖当前会话的遥测数据。
    if (!parsed || typeof parsed !== "object" || parsed.kind) {
      return;
    }
    var incomingLang = pick(parsed, "language");
    if (parsed.request_refresh === true || parsed.requestRefresh === true) {
      if (incomingLang) {
        setHudLanguage(incomingLang, true);
      }
      requestMetrics(true);
      return;
    }
    if (incomingLang) {
      setHudLanguage(incomingLang, false);
    }
    var targetConv = sanitizeConvId(pick(parsed, "conversation_id", "conversationId") || "");
    var currentConv = detectConversationId();
    if (!targetConv || !currentConv || targetConv !== currentConv) {
      return;
    }
    var incomingTs = numVal(pick(parsed, "updated_at", "updatedAt"), 0);
    if (incomingTs > 0 && state.lastAppliedAt > incomingTs) {
      return;
    }
    state.metricsGen += 1;
    if (incomingTs > 0) {
      state.lastAppliedAt = incomingTs;
    }
    state.metrics = parsed;
    scheduleRenderMetrics(parsed);
  }
  window.__studioOnMetricsUpdate = studioOnMetricsUpdateHandler;
