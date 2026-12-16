  function compactSubagentTarget(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var slash = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\"));
    if (slash >= 0 && slash < s.length - 1) {
      return s.slice(slash + 1);
    }
    return s;
  }

  function formatSubagentElapsed(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "";
    }
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(1) + "s";
  }

  function formatSubagentPolicyLabel(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var lower = s.toLowerCase();
    if (lower === "global:official_default" || lower === "official_default") {
      return tHud("subagentPolicyGlobalDefault");
    }
    if (lower === "global:inherit" || lower === "inherit") {
      return tHud("subagentPolicyGlobalInherit");
    }
    if (lower === "global:custom") {
      return tHud("subagentPolicyGlobalCustom");
    }
    if (lower.indexOf("role:") === 0) {
      var roleSuffix = s.slice(5).trim();
      return roleSuffix ? tHud("subagentPolicyRoleRule") + " · " + roleSuffix : tHud("subagentPolicyRoleRule");
    }
    return s;
  }

  function buildSubagentRenderKey(activeItems, popBadgeText, privacyMode, includeLiveDuration) {
    var parts = [state.language, privacyMode ? "1" : "0", popBadgeText];
    for (var k = 0; k < activeItems.length; k++) {
      var it = activeItems[k];
      if (!it) continue;
      var iDur = includeLiveDuration ? numVal(pick(it, "duration_ms", "durationMs"), 0) : 0;
      var iDurRound = iDur > 0 ? Math.floor(iDur / 100) : 0;
      parts.push([
        it.id || k,
        it.role || "",
        pick(it, "type_name", "typeName") || "",
        pick(it, "role_bucket", "roleBucket") || "",
        pick(it, "policy_match", "policyMatch") || "",
        pick(it, "strategy_label", "strategyLabel", "strategy") || "",
        pick(it, "is_relayed", "isRelayed") ? "1" : "0",
        pick(it, "account_email", "accountEmail") || "",
        pick(it, "host_account_email", "hostAccountEmail") || "",
        pick(it, "provider_name", "providerName") || "",
        pick(it, "quota_badge", "quotaBadge") || "",
        it.status || "",
        pick(it, "action_label", "actionLabel") || "",
        pick(it, "action_target", "actionTarget") || "",
        pick(it, "display_model", "displayModel") || "",
        pick(it, "model_id", "modelId") || "",
        pick(it, "requested_model_id", "requestedModelId") || "",
        pick(it, "upstream_model_id", "upstreamModelId") || "",
        pick(it, "response_model_id", "responseModelId") || "",
        includeLiveDuration ? numVal(pick(it, "tokens_per_second", "tokensPerSecond"), 0).toFixed(1) : "",
        pick(it, "tps_estimated", "tpsEstimated") ? "1" : "0",
        iDurRound,
        numVal(pick(it, "total_tokens", "totalTokens"), 0),
        numVal(pick(it, "estimated_cost_usd", "estimatedCostUsd"), 0).toFixed(4)
      ].join("|"));
    }
    return parts.join(";");
  }

  function buildSubagentRouteRow(sub, privacyMode) {
    var rawStrat = String(pick(sub, "strategy_label", "strategyLabel") || "").trim();
    var stratKey = String(pick(sub, "strategy") || "").trim().toUpperCase();
    var stratLabel = (stratKey === "DIRECT_BYPASS" || rawStrat === "未经网关") ? "" : rawStrat;
    var isRelayed = Boolean(pick(sub, "is_relayed", "isRelayed"));
    var accEmail = String(pick(sub, "account_email", "accountEmail") || "").trim();
    var hostEmail = String(pick(sub, "host_account_email", "hostAccountEmail") || "").trim();
    if (privacyMode) {
      accEmail = maskHudEmail(accEmail);
      hostEmail = maskHudEmail(hostEmail);
    }
    var provider = String(pick(sub, "provider_name", "providerName") || "").trim();
    var quotaText = String(pick(sub, "quota_badge", "quotaBadge") || "").trim();
    if (quotaText === stratLabel) quotaText = "";
    var carrierText = accEmail || provider || hostEmail || "";
    if (!stratLabel && !carrierText && !quotaText) {
      return null;
    }

    var row = el("div", "agy-studio-hud-sa-route");
    var left = el("div", "agy-studio-hud-sa-route-l");
    if (stratLabel) {
      var stratEl = el("span", "agy-studio-hud-sa-strat" + (isRelayed ? " is-relay" : ""), stratLabel);
      stratEl.title = stratLabel;
      left.appendChild(stratEl);
    }
    if (isRelayed && carrierText) {
      left.appendChild(el("span", "agy-studio-hud-relay-mark", "⇄"));
    }
    if (carrierText) {
      var accEl = el("span", "agy-studio-hud-sa-acc", carrierText);
      if (isRelayed && hostEmail && accEmail && hostEmail !== accEmail) {
        accEl.title = tHud("relayAccountTip", { host: hostEmail, acc: accEmail });
      } else {
        accEl.title = carrierText;
      }
      left.appendChild(accEl);
    }
    row.appendChild(left);

    if (quotaText) {
      var quotaEl = el("span", "agy-studio-hud-sa-quota", quotaText);
      applyQuotaTone(quotaEl, resolveQuotaTone(quotaText));
      quotaEl.title = [carrierText, tHud("availableQuotaTip", { val: quotaText })].filter(Boolean).join(" · ");
      row.appendChild(quotaEl);
    }
    return row;
  }

  function buildSubagentModelRow(sub) {
    var rawRequested = pick(sub, "requested_model_id", "requestedModelId");
    var display = pick(sub, "display_model", "displayModel");
    var upstream = pick(sub, "upstream_model_id", "upstreamModelId");
    var response = pick(sub, "response_model_id", "responseModelId");
    var policy = formatSubagentPolicyLabel(pick(sub, "policy_match", "policyMatch"));
    var requested = visibleRouteModel(display) || visibleRouteModel(rawRequested);
    if (!requested && !display && !rawRequested && !upstream && !response) {
      requested = visibleRouteModel(pick(sub, "model_id", "modelId"));
    }
    if (!requested && !upstream && !response && !policy && !display && !rawRequested && !pick(sub, "model_id", "modelId")) return null;

    var reported = visibleRouteModel(response);
    var value = requested || tHud("routeUnknown");
    if (reported && reported !== requested) value += " → " + reported;
    var row = el("div", "agy-studio-hud-sa-model-row");
    var modelEl = el("span", "agy-studio-hud-sa-model", value);
    modelEl.title = [
      tHud("routeModelLabel") + " · " + (requested || tHud("routeUnknown")),
      tHud("routeUpstream") + " · " + routeModelEvidence(upstream, "routeUnknown"),
      tHud("routeResponse") + " · " + routeModelEvidence(response, "routeNotReported")
    ].join("\n");
    modelEl.setAttribute("aria-label", modelEl.title);
    row.appendChild(modelEl);
    if (policy) row.appendChild(el("span", "agy-studio-hud-sa-policy", policy));
    return row;
  }

  function buildSubagentCard(sub, privacyMode) {
    var subStatus = String(sub.status || "done");
    var itemCls = "agy-studio-hud-sa-item";
    if (subStatus === "streaming") itemCls += " is-live";
    else if (subStatus === "error") itemCls += " is-error";
    else itemCls += " is-done";

    var card = el("div", itemCls);
    var topRow = el("div", "agy-studio-hud-sa-top");
    var nameWrap = el("div", "agy-studio-hud-sa-name-wrap");
    nameWrap.appendChild(el("span", "agy-studio-hud-sa-dot"));

    var titleMain = el("div", "agy-studio-hud-sa-title-main");
    var roleName = String(pick(sub, "role", "id") || tHud("subagentDefaultName"));
    var saNameEl = el("span", "agy-studio-hud-sa-name", roleName);
    saNameEl.title = roleName;
    titleMain.appendChild(saNameEl);

    var kindName = String(pick(sub, "type_name", "typeName") || "").trim();
    var roleBucket = String(pick(sub, "role_bucket", "roleBucket") || "").trim();
    var tagLabel = kindName && kindName !== roleName ? kindName : (roleBucket && roleBucket !== roleName.toLowerCase() ? roleBucket : "");
    if (tagLabel) {
      titleMain.appendChild(el("span", "agy-studio-hud-sa-kind", tagLabel));
    }
    nameWrap.appendChild(titleMain);

    var actionTxt = String(pick(sub, "action_label", "actionLabel") || tHud(subStatus === "streaming" ? "running" : "subagentStandbyDone"));
    var stateEl = el("span", "agy-studio-hud-sa-state", actionTxt);
    stateEl.title = actionTxt;
    topRow.appendChild(nameWrap);
    topRow.appendChild(stateEl);
    card.appendChild(topRow);

    var routeRow = buildSubagentRouteRow(sub, privacyMode);
    if (routeRow) {
      card.appendChild(routeRow);
    }

    var modelRow = buildSubagentModelRow(sub);
    if (modelRow) card.appendChild(modelRow);

    var rawTarget = String(pick(sub, "action_target", "actionTarget") || "").trim();
    var subTarget = compactSubagentTarget(rawTarget);
    if (subTarget) {
      var targetEl = el("div", "agy-studio-hud-sa-target", "↳ " + subTarget);
      targetEl.title = rawTarget;
      card.appendChild(targetEl);
    }

    var subDur = numVal(pick(sub, "duration_ms", "durationMs"), 0);
    var subTps = numVal(pick(sub, "tokens_per_second", "tokensPerSecond"), 0);
    var subTpsEst = Boolean(pick(sub, "tps_estimated", "tpsEstimated"));
    var liveParts = [];
    if (subDur > 0) liveParts.push(formatSubagentElapsed(subDur));
    if (subTps > 0) liveParts.push((subTpsEst ? "≈" : "") + (subTps >= 100 ? Math.round(subTps) : subTps.toFixed(1)) + " t/s");

    var subTok = numVal(pick(sub, "total_tokens", "totalTokens"), 0);
    var subCost = numVal(pick(sub, "estimated_cost_usd", "estimatedCostUsd"), 0);
    var usageParts = [];
    if (subTok > 0) usageParts.push(formatTokens(subTok));
    if (subCost > 0) usageParts.push(formatCost(subCost));

    if (liveParts.length > 0 || usageParts.length > 0) {
      var metricsRow = el("div", "agy-studio-hud-sa-sub");
      var liveEl = el("span", "agy-studio-hud-sa-live-stats", liveParts.join(" · "));
      var statsEl = el("span", "agy-studio-hud-sa-stats", usageParts.join(" · "));
      metricsRow.appendChild(liveEl);
      metricsRow.appendChild(statsEl);
      card.appendChild(metricsRow);
    }
    return card;
  }

  function renderSubagents(e, subData, rootData) {
    if (!e || !e.subagentTrigger) {
      return;
    }
    var items = subData && Array.isArray(subData.items) ? subData.items : [];
    var activeCount = subData ? Math.max(0, numVal(pick(subData, "active_count", "activeCount"), 0)) : 0;

    var activeItems = [];
    for (var i = 0; i < items.length; i++) {
      if (items[i] && items[i].status === "streaming") {
        activeItems.push(items[i]);
      }
    }

    // 仅在当前确实存在运行中子代理时显示；无活跃子代理时完全隐藏
    if (!subData || activeCount <= 0 || (items.length > 0 && activeItems.length === 0)) {
      setClassFlag(e.subagentTrigger, "is-hidden", true);
      setClassFlag(e.subagentTrigger, "is-live", false);
      if (e.subagentPop) {
        setClassFlag(e.subagentPop, "is-open", false);
      }
      if (state.lastSubagentRenderKey !== "" || state.lastSubagentStructKey !== "") {
        state.lastSubagentRenderKey = "";
        state.lastSubagentStructKey = "";
        state.pendingSubagentRender = null;
        while (e.subagentList.firstChild) {
          e.subagentList.removeChild(e.subagentList.firstChild);
        }
      }
      return;
    }

    setClassFlag(e.subagentTrigger, "is-hidden", false);
    setClassFlag(e.subagentTrigger, "is-live", true);

    var liveCount = activeItems.length > 0 ? activeItems.length : activeCount;
    var pillText = tHud(liveCount === 1 ? "subagentPillSingle" : "subagentPillPlural", { count: liveCount });

    setClassFlag(e.subagentLiveDot, "is-hidden", false);
    setTextIfChanged(e.subagentCount, "");
    setClassFlag(e.subagentCount, "is-hidden", true);
    setTextIfChanged(e.subagentLabel, pillText);
    setTextIfChanged(e.subagentMeta, "");
    setClassFlag(e.subagentMeta, "is-hidden", true);
    e.subagentTrigger.title = tHud("subagentTriggerTitle", { count: liveCount });

    var popBadgeText = tHud("subagentActiveBadge", { count: liveCount });
    setTextIfChanged(e.subagentPopBadge, popBadgeText);
    setClassFlag(e.subagentPopBadge, "is-live", true);

    var sumTokens = numVal(pick(subData, "total_tokens", "totalTokens"), 0);
    var sumCost = numVal(pick(subData, "estimated_cost_usd", "estimatedCostUsd"), 0);
    if (sumTokens > 0 || sumCost > 0) {
      var footParts = [];
      if (sumTokens > 0) footParts.push(formatTokens(sumTokens) + " Tokens");
      if (sumCost > 0) footParts.push(formatCost(sumCost));
      setTextIfChanged(e.subagentFootVal, footParts.join(" · "));
      setClassFlag(e.subagentFoot, "is-hidden", false);
    } else {
      setClassFlag(e.subagentFoot, "is-hidden", true);
    }

    renderSubagentList(e, activeItems, popBadgeText, detectHostPrivacyMode(rootData || state.metrics));
  }

  function renderSubagentList(e, activeItems, popBadgeText, privacyMode) {
    var isPopOpen = Boolean(e && e.subagentPop && e.subagentPop.classList.contains("is-open"));
    var structKey = buildSubagentRenderKey(activeItems, popBadgeText, privacyMode, false);
    if (!isPopOpen && structKey === state.lastSubagentStructKey) {
      state.pendingSubagentRender = { activeItems: activeItems, popBadgeText: popBadgeText, privacyMode: privacyMode };
      return;
    }
    var renderKey = buildSubagentRenderKey(activeItems, popBadgeText, privacyMode, true);
    if (renderKey === state.lastSubagentRenderKey) {
      state.pendingSubagentRender = null;
      return;
    }
    state.lastSubagentRenderKey = renderKey;
    state.lastSubagentStructKey = structKey;
    state.pendingSubagentRender = null;

    while (e.subagentList.firstChild) {
      e.subagentList.removeChild(e.subagentList.firstChild);
    }
    for (var m = 0; m < activeItems.length; m++) {
      var sub = activeItems[m];
      if (!sub) continue;
      e.subagentList.appendChild(buildSubagentCard(sub, privacyMode));
    }
  }

  function flushPendingSubagentList() {
    if (!state.pendingSubagentRender || !state.els || !state.els.subagentList) {
      return;
    }
    var p = state.pendingSubagentRender;
    state.pendingSubagentRender = null;
    renderSubagentList(state.els, p.activeItems, p.popBadgeText, p.privacyMode);
  }
