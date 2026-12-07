  var DECISION_REASON_SHORT_MAP = {
    "按周额度重置时间优先": "按周重置时间优先",
    "按周额度重置时间优先分配": "按周重置时间优先",
    "沿用当前会话绑定账号": "沿用会话绑定",
    "已为当前会话绑定账号": "新建会话绑定",
    "当前模型权限临时切号（保留原绑定）": "按模型权限临时切号",
    "优先使用客户端登录账号": "使用宿主当前账号",
    "未开启账号轮换，直连宿主账号": "未开轮换，直连宿主",
    "账号调度已关闭，使用宿主账号": "调度已关，直连宿主",
    "单账号准入通过，使用账号": "单账号直连",
    "继续使用当前接力备用账号": "沿用备用接力",
    "请求异常自动重试，切换至下一备用账号": "异常重试，切换备用",
    "主账号已恢复可用，切回宿主账号": "主账号恢复，已切回",
    "辅助轻量请求，免占绑定": "轻量任务，不占绑定",
    "辅助轻量请求，免占绑定分配": "轻量任务，不占绑定",
    "继承父会话绑定账号": "跟随主会话账号",
    "按负载均衡": "负载均衡轮询",
    "按负载均衡分配": "负载均衡轮询",
    "遇到错误重试，按负载均衡": "异常重试，负载均衡",
    "遇到错误重试，按负载均衡分配": "异常重试，负载均衡",
    "全部账号冷却中，启用保底账号": "全池冷却，启用保底",
    "断路器软放行试探": "冷却恢复试探",
    "单账号或未开启轮换，使用": "单账号直连",
    "单账号或未开启轮换": "单账号直连",
    "按候选顺序分配给可用账号": "按候选顺序分配",
    "Prioritized by earliest weekly reset": "Earliest weekly reset",
    "Reused session account": "Session binding",
    "Bound session account": "New session binding",
    "Temporary model-scoped account (binding preserved)": "Temp account for model scope",
    "Preferred client account": "Client active account",
    "Relay off, using host account": "Relay off · host",
    "Scheduling off, using host account": "Scheduling off · host",
    "Single account admitted": "Single account",
    "Keeping backup relay account": "Keeping backup relay",
    "Retrying on next backup account": "Retry · next backup",
    "Primary restored, switched back to": "Primary restored",
    "Auxiliary task routed without binding": "Lightweight · unbound",
    "Inherited parent session account": "Parent session binding",
    "Routed via round robin": "Load balanced",
    "Retried via round robin": "Retry · load balanced",
    "All accounts cooling down, fallback": "All cooling · fallback",
    "Circuit breaker soft-bypass attempt": "Recovery probe",
    "Single account or relay off": "Single account",
    "Fallback to eligible candidate": "Fallback candidate"
  };

  function stripDecisionCarrierTail(text, carrierText) {
    if (!carrierText) {
      return text;
    }
    if (text === "由账号 " + carrierText + " 承接本轮请求") {
      return "";
    }
    if (text === "已触发账号池接力，由 " + carrierText + " 承接本轮请求") {
      return "账号池接力";
    }
    var idx = text.lastIndexOf(carrierText);
    if (idx >= 0 && idx + carrierText.length === text.length) {
      var head = text.slice(0, idx);
      head = head.replace(/(?:\s*(?:[：:]|(?:分配)?给|使用|至|\b(?:to|for|using)))+\s*$/i, "");
      return head.replace(/[：:\s]+$/, "").trim();
    }
    return text.replace(": " + carrierText, "").replace("：" + carrierText, "").trim();
  }

  function formatConciseDecisionReason(reason, carrierText) {
    if (!reason) {
      return "";
    }
    var out = String(reason).trim();
    var retrySuffix = "";
    var zhRetry = out.match(/（已重试\s*\d+\s*次）$/);
    if (zhRetry) {
      retrySuffix = zhRetry[0];
      out = out.slice(0, out.length - retrySuffix.length).trim();
    } else {
      var enRetry = out.match(/\s*\(retried\s+\d+\s+times?\)$/i);
      if (enRetry) {
        retrySuffix = " " + enRetry[0].trim();
        out = out.slice(0, out.length - enRetry[0].length).trim();
      }
    }
    out = stripDecisionCarrierTail(out, carrierText);
    if (!out) {
      return retrySuffix.trim();
    }
    if (Object.prototype.hasOwnProperty.call(DECISION_REASON_SHORT_MAP, out)) {
      out = DECISION_REASON_SHORT_MAP[out];
    }
    return out + retrySuffix;
  }

  function resolveQuotaTone(quotaText) {
    var m = String(quotaText || "").match(/(\d+(?:\.\d+)?)\s*%/);
    if (!m) {
      return "";
    }
    var pct = Number(m[1]);
    if (!Number.isFinite(pct)) {
      return "";
    }
    if (pct <= 5) {
      return "danger";
    }
    if (pct <= 20) {
      return "warn";
    }
    return "ok";
  }

  function applyQuotaTone(node, tone) {
    if (!node || !node.classList) {
      return;
    }
    node.classList.remove("is-ok", "is-warn", "is-danger");
    if (tone) {
      node.classList.add("is-" + tone);
    }
  }

  function visibleRouteModel(raw) {
    var text = stripModelPrefixFE(raw);
    return /^(?:unknown$|(?:byok|variant|binding|catalog|runtime)-|model[_-]placeholder[_-]|m\d+$|tab_|chat_|internal_|checkpointer|summarizer)/i.test(text) ? "" : text;
  }

  function routeModelEvidence(raw, missingKey) {
    return visibleRouteModel(raw) || tHud(String(raw || "").trim() ? "routeInternalModel" : missingKey);
  }

  function renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, quotaBadge) {
    var routing = data ? pick(data, "routing") : null;
    var ctxModelID = pick(ctxData, "model_id", "modelId", "model") || "";
    var ctxModelName = pick(ctxData, "model_display_name", "modelDisplayName") || "";
    var hasRouteData = Boolean(
      rootSrcKind !== "empty" &&
      ((routing && typeof routing === "object") || (perfData && typeof perfData === "object") || ctxModelName || ctxModelID)
    );
    if (!hasRouteData) {
      clearRoutingTelemetry(e);
      return;
    }

    var rawStratLabel = routing ? String(pick(routing, "strategy_label", "strategyLabel") || "").trim() : "";
    var stratKey = routing ? String(pick(routing, "strategy") || "").trim().toUpperCase() : "";
    var stratLabel = (stratKey === "DIRECT_BYPASS" || rawStratLabel === "未经网关") ? "" : rawStratLabel;
    var isRelayed = Boolean(routing && pick(routing, "is_relayed", "isRelayed"));
    var retryCount = routing ? numVal(pick(routing, "retry_count", "retryCount"), 0) : 0;
    var privacyMode = detectHostPrivacyMode(data);
    var accEmail = routing ? String(pick(routing, "account_email", "accountEmail") || "").trim() : "";
    var hostEmail = routing ? String(pick(routing, "host_account_email", "hostAccountEmail") || "").trim() : "";
    if (privacyMode) {
      accEmail = maskHudEmail(accEmail);
      hostEmail = maskHudEmail(hostEmail);
    }
    var provider = routing ? String(pick(routing, "provider_name", "providerName") || "").trim() : "";
    var displayModel = pick(routing, "display_model", "displayModel");
    if (!routing) {
      var perfModel = pick(perfData, "model_id", "modelId");
      displayModel = perfModel && perfModel !== ctxModelID ? perfModel : ctxModelName || ctxModelID;
    }
    displayModel = visibleRouteModel(displayModel);
    var upstreamModel = pick(routing, "upstream_model_id", "upstreamModelId");
    var responseModel = pick(routing, "response_model_id", "responseModelId");
    var rawDecisionReason = routing ? String(pick(routing, "decision_reason", "decisionReason") || "").trim() : "";
    var decisionReason = rawDecisionReason.indexOf("未经过 Studio 代理网关") >= 0 ? "" : rawDecisionReason;
    if (privacyMode && decisionReason) {
      decisionReason = maskHudTextEmails(decisionReason, true);
    }
    var routingQuota = routing ? String(pick(routing, "quota_badge", "quotaBadge") || "").trim() : "";
    var quotaText = routingQuota || quotaBadge || "";
    if (quotaText === stratLabel) quotaText = "";
    var carrierText = accEmail || provider || hostEmail || "";

    setTextIfChanged(e.strategyTag, stratLabel);
    setClassFlag(e.strategyTag, "is-hidden", !stratLabel);
    e.strategyTag.classList.remove("is-relay", "is-muted");
    if (isRelayed || retryCount > 0) {
      e.strategyTag.classList.add("is-relay");
    } else if (
      stratLabel === "官方直连" ||
      stratLabel === "Official Direct" ||
      (stratKey === "" && (!routing || pick(routing, "is_official", "isOfficial") !== false))
    ) {
      e.strategyTag.classList.add("is-muted");
    }
    e.strategyTag.title = decisionReason || stratLabel;

    setClassFlag(e.relayMark, "is-hidden", !(isRelayed && carrierText));
    setTextIfChanged(e.accountName, carrierText);
    setClassFlag(e.accountName, "is-hidden", !carrierText);
    var quotaTone = resolveQuotaTone(quotaText);
    setTextIfChanged(e.quotaPill, quotaText);
    setClassFlag(e.quotaPill, "is-hidden", !quotaText);
    applyQuotaTone(e.quotaPill, quotaTone);
    setClassFlag(e.accountPill, "is-hidden", !(carrierText || quotaText));
    if (isRelayed && hostEmail && accEmail && hostEmail !== accEmail) {
      e.accountPill.title = tHud("relayAccountTip", { host: hostEmail, acc: accEmail }) + (quotaText ? " · " + quotaText : "");
    } else {
      e.accountPill.title = [carrierText, quotaText ? tHud("availableQuotaTip", { val: quotaText }) : ""].filter(Boolean).join(" · ");
    }

    setTextIfChanged(e.modelChip, displayModel);
    setClassFlag(e.modelChip, "is-hidden", !displayModel);
    e.modelChip.title = displayModel;
    setClassFlag(e.modelArrow, "is-hidden", !(displayModel && (stratLabel || carrierText || quotaText)));

    renderRouteDetails(e, {
      stratLabel, displayModel, upstreamModel, responseModel,
      decisionReason, carrierText, quotaText, quotaTone, isRelayed, retryCount
    });
  }

  function clearRoutingTelemetry(e) {
    setTextIfChanged(e.strategyTag, "");
    e.strategyTag.title = "";
    e.strategyTag.classList.remove("is-relay", "is-muted");
    setClassFlag(e.strategyTag, "is-hidden", true);
    setClassFlag(e.relayMark, "is-hidden", true);
    setTextIfChanged(e.accountName, "");
    setClassFlag(e.accountName, "is-hidden", true);
    setTextIfChanged(e.quotaPill, "");
    setClassFlag(e.quotaPill, "is-hidden", true);
    applyQuotaTone(e.quotaPill, "");
    applyQuotaTone(e.hopQuotaNode, "");
    applyQuotaTone(e.foldRouteQuota, "");
    e.accountPill.title = "";
    setClassFlag(e.accountPill, "is-hidden", true);
    setClassFlag(e.modelArrow, "is-hidden", true);
    setTextIfChanged(e.modelChip, "");
    e.modelChip.title = "";
    setClassFlag(e.modelChip, "is-hidden", true);
    setClassFlag(e.hopBox, "is-hidden", true);
    setClassFlag(e.hopQuotaNode, "is-hidden", true);
    setClassFlag(e.hopReason, "is-hidden", true);
    setClassFlag(e.foldRouteTop, "is-hidden", true);
    setTextIfChanged(e.foldRouteStrat, "");
    setTextIfChanged(e.foldRouteAcc, "");
    setTextIfChanged(e.foldRouteQuota, "");
    setTextIfChanged(e.foldRouteModel, "");
    setClassFlag(e.foldRouteModel, "is-hidden", true);
    setTextIfChanged(e.foldRouteEmpty, "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", false);
  }

  function renderRouteDetails(e, route) {
    var { stratLabel, displayModel, upstreamModel, responseModel,
      decisionReason, carrierText, quotaText, quotaTone, isRelayed, retryCount } = route;
    var conciseReason = formatConciseDecisionReason(decisionReason, carrierText);

    setTextIfChanged(e.hopStratNode, stratLabel);
    setClassFlag(e.hopStratNode, "is-hidden", !stratLabel);
    setClassFlag(e.hopStratNode, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.hopStratNode, "is-warn", retryCount > 0);
    setTextIfChanged(e.hopAccNode, carrierText);
    e.hopAccNode.title = carrierText || "";
    setClassFlag(e.hopAccNode, "is-hidden", !carrierText);
    setTextIfChanged(e.hopQuotaNode, quotaText);
    setClassFlag(e.hopQuotaNode, "is-hidden", !quotaText);
    applyQuotaTone(e.hopQuotaNode, quotaTone);
    setClassFlag(e.pipeRow, "is-hidden", !(stratLabel || carrierText || quotaText));

    for (var [node, text] of [
      [e.hopModelNode, displayModel || tHud("routeUnknown")],
      [e.hopUpstreamNode, routeModelEvidence(upstreamModel, "routeUnknown")],
      [e.hopResponseNode, routeModelEvidence(responseModel, "routeNotReported")]
    ]) {
      setTextIfChanged(node, text);
      node.title = text;
    }

    setTextIfChanged(e.hopReason, conciseReason);
    setClassFlag(e.hopReason, "is-hidden", !conciseReason);
    setClassFlag(e.hopBox, "is-hidden", !(stratLabel || carrierText || quotaText || displayModel || upstreamModel || responseModel || conciseReason));

    setTextIfChanged(e.foldRouteStrat, stratLabel);
    setClassFlag(e.foldRouteStrat, "is-hidden", !stratLabel);
    setClassFlag(e.foldRouteStrat, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.foldRouteStrat, "is-warn", retryCount > 0);
    setTextIfChanged(e.foldRouteAcc, carrierText);
    setClassFlag(e.foldRouteAcc, "is-hidden", !carrierText);
    setTextIfChanged(e.foldRouteQuota, quotaText);
    setClassFlag(e.foldRouteQuota, "is-hidden", !quotaText);
    applyQuotaTone(e.foldRouteQuota, quotaTone);
    var hasFoldTop = Boolean(stratLabel || carrierText || quotaText);
    setClassFlag(e.foldRouteTop, "is-hidden", !hasFoldTop);
    setTextIfChanged(e.foldRouteModel, displayModel);
    e.foldRouteModel.title = displayModel;
    setClassFlag(e.foldRouteModel, "is-hidden", !displayModel);
    var hasFoldAny = Boolean(hasFoldTop || displayModel);
    setTextIfChanged(e.foldRouteEmpty, hasFoldAny ? "" : "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", hasFoldAny);
  }
