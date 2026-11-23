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

  function renderSubagents(e, subData) {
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
      if (state.lastSubagentRenderKey !== "") {
        state.lastSubagentRenderKey = "";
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

    renderSubagentList(e, activeItems, popBadgeText);
  }

  function renderSubagentList(e, activeItems, popBadgeText) {
    var renderParts = [state.language, popBadgeText];
    for (var k = 0; k < activeItems.length; k++) {
      var it = activeItems[k];
      if (!it) continue;
      var iDur = numVal(pick(it, "duration_ms", "durationMs"), 0);
      var iDurRound = iDur > 0 ? Math.floor(iDur / 100) : 0;
      renderParts.push([
        it.id || k,
        it.role || "",
        pick(it, "type_name", "typeName") || "",
        pick(it, "role_bucket", "roleBucket") || "",
        pick(it, "policy_match", "policyMatch") || "",
        it.status || "",
        pick(it, "action_label", "actionLabel") || "",
        pick(it, "action_target", "actionTarget") || "",
        pick(it, "display_model", "displayModel", "model_id", "modelId") || "",
        numVal(pick(it, "tokens_per_second", "tokensPerSecond"), 0).toFixed(1),
        iDurRound,
        numVal(pick(it, "total_tokens", "totalTokens"), 0),
        numVal(pick(it, "estimated_cost_usd", "estimatedCostUsd"), 0).toFixed(4)
      ].join("|"));
    }
    var renderKey = renderParts.join(";");
    if (renderKey === state.lastSubagentRenderKey) {
      return;
    }
    state.lastSubagentRenderKey = renderKey;

    while (e.subagentList.firstChild) {
      e.subagentList.removeChild(e.subagentList.firstChild);
    }
    for (var m = 0; m < activeItems.length; m++) {
      var sub = activeItems[m];
      if (!sub) continue;
      var subStatus = String(sub.status || "done");
      var itemCls = "agy-studio-hud-sa-item";
      if (subStatus === "streaming") itemCls += " is-live";
      else if (subStatus === "error") itemCls += " is-error";
      else itemCls += " is-done";

      var card = el("div", itemCls);
      var topRow = el("div", "agy-studio-hud-sa-top");
      var nameWrap = el("div", "agy-studio-hud-sa-name-wrap");
      nameWrap.appendChild(el("span", "agy-studio-hud-sa-dot"));
      var roleName = String(pick(sub, "role", "id") || tHud("subagentDefaultName"));
      var saNameEl = el("span", "agy-studio-hud-sa-name", roleName);
      saNameEl.title = roleName;
      nameWrap.appendChild(saNameEl);
      var kindName = String(pick(sub, "type_name", "typeName") || "").trim();
      var roleBucket = String(pick(sub, "role_bucket", "roleBucket") || "").trim();
      var policyMatch = String(pick(sub, "policy_match", "policyMatch") || "").trim();
      var tagLabel = kindName && kindName !== roleName ? kindName : (roleBucket && roleBucket !== roleName.toLowerCase() ? roleBucket : "");
      if (tagLabel) {
        nameWrap.appendChild(el("span", "agy-studio-hud-sa-kind", "· " + tagLabel));
      }

      var actionTxt = String(pick(sub, "action_label", "actionLabel") || tHud(subStatus === "streaming" ? "running" : "subagentStandbyDone"));
      var subTps = numVal(pick(sub, "tokens_per_second", "tokensPerSecond"), 0);
      var subDur = numVal(pick(sub, "duration_ms", "durationMs"), 0);
      if (subStatus === "streaming") {
        var liveStatParts = [actionTxt];
        if (subDur > 0) {
          liveStatParts.push(formatSubagentElapsed(subDur));
        }
        if (subTps > 0) {
          liveStatParts.push((subTps >= 100 ? Math.round(subTps) : subTps.toFixed(1)) + " t/s");
        }
        actionTxt = liveStatParts.join(" · ");
      }
      topRow.appendChild(nameWrap);
      topRow.appendChild(el("span", "agy-studio-hud-sa-state", actionTxt));
      card.appendChild(topRow);

      var subModel = String(pick(sub, "display_model", "displayModel", "model_id", "modelId") || "").trim();
      var subTarget = compactSubagentTarget(pick(sub, "action_target", "actionTarget"));
      var leftSubParts = [];
      if (subModel) {
        leftSubParts.push(policyMatch ? (subModel + " (" + policyMatch + ")") : subModel);
      } else if (policyMatch) {
        leftSubParts.push(policyMatch);
      }
      if (subTarget) leftSubParts.push(subTarget);
      var subTok = numVal(pick(sub, "total_tokens", "totalTokens"), 0);
      var subCost = numVal(pick(sub, "estimated_cost_usd", "estimatedCostUsd"), 0);
      var statParts = [];
      if (subTok > 0) statParts.push(formatTokens(subTok));
      if (subCost > 0) statParts.push(formatCost(subCost));

      if (leftSubParts.length > 0 || statParts.length > 0) {
        var subRow = el("div", "agy-studio-hud-sa-sub");
        subRow.appendChild(el("span", "agy-studio-hud-sa-model", leftSubParts.join(" · ") || sub.id || ""));
        subRow.appendChild(el("span", "agy-studio-hud-sa-stats", statParts.join(" · ")));
        card.appendChild(subRow);
      }

      e.subagentList.appendChild(card);
    }
  }
