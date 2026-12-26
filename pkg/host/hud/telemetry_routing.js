  var hudStrategyLabel = hudLabelLookup([
    "strategyFailover", "strategyResetFirst", "strategySticky", "strategyRoundRobin", "strategyOfficialDirect", "strategyGatewayRelay"
  ]);

  // 兼容后端不同时期的决策文案。左侧只用于匹配，右侧是 HUD 短文案的键。
  var DECISION_REASON_KEYS = {
    "按周额度重置时间优先": "routeWeeklyReset",
    "按周额度重置时间优先分配": "routeWeeklyReset",
    "沿用当前会话绑定账号": "routeSessionBinding",
    "已为当前会话绑定账号": "routeNewBinding",
    "当前模型权限临时切号（保留原绑定）": "routeModelScope",
    "优先使用客户端登录账号": "routeHostAccount",
    "未开启账号轮换，直连宿主账号": "routeRelayOff",
    "账号调度已关闭，使用宿主账号": "routeSchedulingOff",
    "单账号准入通过，使用账号": "routeSingleAccount",
    "主账号暂不可用，切至备用账号": "routeFailover",
    "已由网关转换并路由至服务商": "routeProvider",
    "继续使用当前接力备用账号": "routeKeepBackup",
    "请求异常自动重试，切换至下一备用账号": "routeRetryBackup",
    "主账号已恢复可用，切回宿主账号": "routePrimaryRestored",
    "辅助轻量请求，免占绑定": "routeUnbound",
    "辅助轻量请求，免占绑定分配": "routeUnbound",
    "继承父会话绑定账号": "routeParentBinding",
    "按负载均衡": "routeLoadBalanced",
    "按负载均衡分配": "routeLoadBalanced",
    "遇到错误重试，按负载均衡": "routeRetryBalanced",
    "遇到错误重试，按负载均衡分配": "routeRetryBalanced",
    "全部账号冷却中，启用保底账号": "routeCooldown",
    "断路器软放行试探": "routeRecoveryProbe",
    "单账号或未开启轮换，": "routeSingleAccount",
    "单账号或未开启轮换，使用": "routeSingleAccount",
    "单账号或未开启轮换": "routeSingleAccount",
    "按候选顺序分配给可用账号": "routeCandidate",
    "Prioritized by earliest weekly reset": "routeWeeklyReset",
    "Reused session account": "routeSessionBinding",
    "Bound session account": "routeNewBinding",
    "Temporary model-scoped account (binding preserved)": "routeModelScope",
    "Preferred client account": "routeHostAccount",
    "Relay off, using host account": "routeRelayOff",
    "Scheduling off, using host account": "routeSchedulingOff",
    "Single account admitted": "routeSingleAccount",
    "Keeping backup relay account": "routeKeepBackup",
    "Retrying on next backup account": "routeRetryBackup",
    "Primary restored, switched back": "routePrimaryRestored",
    "Primary restored, switched back to": "routePrimaryRestored",
    "Primary unavailable, failed over to": "routeFailover",
    "Converted and routed via provider": "routeProvider",
    "Primary unavailable, failed over": "routeFailover",
    "Auxiliary task routed without binding": "routeUnbound",
    "Inherited parent session account": "routeParentBinding",
    "Routed via round robin": "routeLoadBalanced",
    "Retried via round robin": "routeRetryBalanced",
    "All accounts cooling down, fallback": "routeCooldown",
    "Circuit breaker soft-bypass attempt": "routeRecoveryProbe",
    "Single account or relay off,": "routeSingleAccount",
    "Single account or relay off": "routeSingleAccount",
    "Fallback to eligible candidate": "routeCandidate"
  };

  function stripDecisionCarrierTail(text, carrierText) {
    if (!carrierText) {
      return text;
    }
    if (text === "由账号 " + carrierText + " 承接本轮请求" || text === "Handled by account " + carrierText) {
      return "";
    }
    if (text === "已触发账号池接力，由 " + carrierText + " 承接本轮请求" || text === "Account pool relay active via " + carrierText) {
      return tHud("routePoolRelay");
    }
    var idx = text.lastIndexOf(carrierText);
    if (idx >= 0 && idx + carrierText.length === text.length) {
      var head = text.slice(0, idx);
      head = head.replace(/(?:\s*(?:[：:]|(?:分配)?给|使用|至|\b(?:to|for|using)))+\s*$/i, "");
      return head.replace(/[：:\s]+$/, "").trim();
    }
    return text.replace(": " + carrierText, "").replace("：" + carrierText, "").trim();
  }

  function formatConciseDecisionReason(reason, carrierText, key, count) {
    if (!reason) {
      return "";
    }
    if (key && Object.prototype.hasOwnProperty.call(HUD_I18N[HUD_DEFAULT_LANGUAGE], key)) {
      var shortReason = key === "routeHandledBy" && carrierText ? "" : tHud(key);
      if (count > 0) {
        return tHud(count === 1 ? "routeRetriedSingle" : "routeRetriedPlural", { reason: shortReason, count: count }).trim();
      }
      return shortReason;
    }
    // 兼容旧版未提供键的指标。
    var out = String(reason).trim();
    var retry = out.match(/（已重试\s*(\d+)\s*次）$/) || out.match(/\s*\(retried\s+(\d+)\s+times?\)$/i);
    if (retry) out = out.slice(0, retry.index).trim();
    out = stripDecisionCarrierTail(out, carrierText);
    if (Object.prototype.hasOwnProperty.call(DECISION_REASON_KEYS, out)) {
      out = tHud(DECISION_REASON_KEYS[out]);
    }
    if (!retry) return out;
    return tHud(retry[1] === "1" ? "routeRetriedSingle" : "routeRetriedPlural", { reason: out, count: retry[1] }).trim();
  }

  // 对齐 Studio App quotaColorVar 规则：>=70 健康绿 / 30..69 警告橙 / <30 告警红
  function resolveQuotaTone(quotaText) {
    var m = String(quotaText || "").match(/(\d+(?:\.\d+)?)\s*%/);
    if (!m) {
      return "";
    }
    var pct = Number(m[1]);
    if (!Number.isFinite(pct)) {
      return "";
    }
    if (pct < 30) {
      return "danger";
    }
    if (pct < 70) {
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

    var displayStrategy = hudStrategyLabel(stratLabel);
    setTextIfChanged(e.strategyTag, displayStrategy);
    setClassFlag(e.strategyTag, "is-hidden", !stratLabel);
    e.strategyTag.classList.remove("is-relay", "is-muted");
    if (isRelayed || retryCount > 0) {
      e.strategyTag.classList.add("is-relay");
    } else if (
      matchesHudMessage(stratLabel, "strategyOfficialDirect") ||
      (stratKey === "" && (!routing || pick(routing, "is_official", "isOfficial") !== false))
    ) {
      e.strategyTag.classList.add("is-muted");
    }
    e.strategyTag.title = decisionReason || displayStrategy;

    setClassFlag(e.relayMark, "is-hidden", !(isRelayed && carrierText));
    setTextIfChanged(e.accountName, carrierText);
    setClassFlag(e.accountName, "is-hidden", !carrierText);
    setClassFlag(e.accountPill, "is-hidden", !carrierText);
    if (isRelayed && hostEmail && accEmail && hostEmail !== accEmail) {
      e.accountPill.title = tHud("relayAccountTip", { host: hostEmail, acc: accEmail });
    } else {
      e.accountPill.title = carrierText;
    }

    renderQuotaTelemetry(e, data, routing, perfData, ctxData, quotaText);

    setTextIfChanged(e.modelChip, displayModel);
    setClassFlag(e.modelChip, "is-hidden", !displayModel);
    e.modelChip.title = displayModel;
    setClassFlag(e.modelArrow, "is-hidden", !(displayModel && (stratLabel || carrierText)));

    renderRouteDetails(e, {
      stratLabel: displayStrategy, displayModel, upstreamModel, responseModel,
      decisionReason, carrierText, isRelayed, retryCount,
      reasonKey: pick(routing, "decision_reason_key", "decisionReasonKey")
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
    clearQuotaTelemetry(e);
    e.accountPill.title = "";
    setClassFlag(e.accountPill, "is-hidden", true);
    setClassFlag(e.modelArrow, "is-hidden", true);
    setTextIfChanged(e.modelChip, "");
    e.modelChip.title = "";
    setClassFlag(e.modelChip, "is-hidden", true);
    setClassFlag(e.hopBox, "is-hidden", true);
    setClassFlag(e.hopReason, "is-hidden", true);
    setClassFlag(e.foldRouteTop, "is-hidden", true);
    setTextIfChanged(e.foldRouteStrat, "");
    setTextIfChanged(e.foldRouteAcc, "");
    setTextIfChanged(e.foldRouteModel, "");
    setClassFlag(e.foldRouteModel, "is-hidden", true);
    setTextIfChanged(e.foldRouteEmpty, "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", false);
  }

  function renderRouteDetails(e, route) {
    var { stratLabel, displayModel, upstreamModel, responseModel,
      decisionReason, carrierText, isRelayed, retryCount } = route;
    var conciseReason = formatConciseDecisionReason(decisionReason, carrierText, route.reasonKey, retryCount);
    var hasHopQuota = Boolean(e.hopQuotaNode && !e.hopQuotaNode.classList.contains("is-hidden"));
    var hasFoldQuota = Boolean(e.foldRouteQuota && !e.foldRouteQuota.classList.contains("is-hidden"));

    setTextIfChanged(e.hopStratNode, stratLabel);
    setClassFlag(e.hopStratNode, "is-hidden", !stratLabel);
    setClassFlag(e.hopStratNode, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.hopStratNode, "is-warn", retryCount > 0);
    setTextIfChanged(e.hopAccNode, carrierText);
    e.hopAccNode.title = carrierText || "";
    setClassFlag(e.hopAccNode, "is-hidden", !carrierText);
    setClassFlag(e.pipeRow, "is-hidden", !(stratLabel || carrierText || hasHopQuota));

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
    setClassFlag(e.hopBox, "is-hidden", !(stratLabel || carrierText || hasHopQuota || displayModel || upstreamModel || responseModel || conciseReason));

    setTextIfChanged(e.foldRouteStrat, stratLabel);
    setClassFlag(e.foldRouteStrat, "is-hidden", !stratLabel);
    setClassFlag(e.foldRouteStrat, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.foldRouteStrat, "is-warn", retryCount > 0);
    setTextIfChanged(e.foldRouteAcc, carrierText);
    setClassFlag(e.foldRouteAcc, "is-hidden", !carrierText);
    var hasFoldTop = Boolean(stratLabel || carrierText || hasFoldQuota);
    setClassFlag(e.foldRouteTop, "is-hidden", !hasFoldTop);
    setTextIfChanged(e.foldRouteModel, displayModel);
    e.foldRouteModel.title = displayModel;
    setClassFlag(e.foldRouteModel, "is-hidden", !displayModel);
    var hasFoldAny = Boolean(hasFoldTop || displayModel);
    setTextIfChanged(e.foldRouteEmpty, hasFoldAny ? "" : "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", hasFoldAny);
  }
