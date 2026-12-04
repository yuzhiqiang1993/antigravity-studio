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

  function renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, quotaBadge) {
    var routing = data ? pick(data, "routing") : null;
    var ctxModelFallback = ctxData ? String(pick(ctxData, "model_id", "modelId", "model") || "").trim() : "";
    var hasRouteData = Boolean(
      rootSrcKind !== "empty" &&
      ((routing && typeof routing === "object") || (perfData && typeof perfData === "object") || ctxModelFallback !== "")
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
    var reqModel = routing ? String(pick(routing, "requested_model_id", "requestedModelId") || "").trim() : "";
    var runModel = routing ? String(pick(routing, "runtime_model_id", "runtimeModelId") || "").trim() : "";
    var upModel = routing ? String(pick(routing, "upstream_model_id", "upstreamModelId") || "").trim() : "";
    var respModel = routing ? String(pick(routing, "response_model_id", "responseModelId") || "").trim() : "";
    var displayModel = routing ? String(pick(routing, "display_model", "displayModel") || "").trim() : "";
    if (!displayModel) {
      displayModel = stripModelPrefixFE(
        (perfData && pick(perfData, "model_id", "modelId")) ||
        ctxModelFallback ||
        ""
      );
    }
    var rawDecisionReason = routing ? String(pick(routing, "decision_reason", "decisionReason") || "").trim() : "";
    var decisionReason = rawDecisionReason.indexOf("未经过 Studio 代理网关") >= 0 ? "" : rawDecisionReason;
    if (privacyMode && decisionReason) {
      decisionReason = maskHudTextEmails(decisionReason, true);
    }
    var routingQuota = routing ? String(pick(routing, "quota_badge", "quotaBadge") || "").trim() : "";
    var quotaText = routingQuota || quotaBadge || "";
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
    e.modelChip.title = upModel ? tHud("upstreamModelTip", { model: upModel }) : displayModel;
    setClassFlag(e.modelArrow, "is-hidden", !(displayModel && (stratLabel || carrierText || quotaText)));

    renderRouteDetails(e, {
      stratLabel, reqModel, runModel, upModel, respModel, displayModel,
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
    setClassFlag(e.pipeSub, "is-hidden", true);
    setClassFlag(e.pipeShortReason, "is-hidden", true);
    setClassFlag(e.hopReason, "is-hidden", true);
    setClassFlag(e.modelChainBox, "is-hidden", true);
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
    var { stratLabel, reqModel, runModel, upModel, respModel, displayModel,
      decisionReason, carrierText, quotaText, quotaTone, isRelayed, retryCount } = route;
    var hopStrat = stratLabel;
    var showReq = Boolean(reqModel);
    var showRun = Boolean(runModel && runModel !== reqModel && runModel !== upModel);
    var showUp = Boolean(upModel);
    var showResp = Boolean(respModel && respModel !== upModel);
    var hasModelRemap = Boolean(showRun || (showReq && showUp && reqModel !== upModel));
    var conciseReason = formatConciseDecisionReason(decisionReason, carrierText);
    var compactModelText = "";
    if (!hasModelRemap) {
      var baseModelName = upModel || reqModel || displayModel;
      if (baseModelName && showResp) {
        compactModelText = baseModelName + " → " + respModel;
      } else if (baseModelName) {
        compactModelText = baseModelName;
      }
    }
    var modelTitleParts = [];
    if (reqModel) modelTitleParts.push(tHud("chainReqTip", { model: reqModel }));
    if (showRun) modelTitleParts.push(tHud("chainRunTip", { model: runModel }));
    if (upModel && upModel !== reqModel) modelTitleParts.push(tHud("chainUpTip", { model: upModel }));
    if (showResp) modelTitleParts.push(tHud("chainRespTip", { model: respModel }));
    var modelFullTitle = modelTitleParts.join(" · ") || compactModelText;

    setTextIfChanged(e.hopStratNode, hopStrat);
    setClassFlag(e.hopStratNode, "is-hidden", !hopStrat);
    setClassFlag(e.hopStratNode, "is-relay", Boolean(isRelayed && retryCount <= 0));
    setClassFlag(e.hopStratNode, "is-warn", retryCount > 0);
    setTextIfChanged(e.hopAccNode, carrierText);
    e.hopAccNode.title = carrierText || "";
    setClassFlag(e.hopAccNode, "is-hidden", !carrierText);
    setTextIfChanged(e.hopQuotaNode, quotaText);
    setClassFlag(e.hopQuotaNode, "is-hidden", !quotaText);
    applyQuotaTone(e.hopQuotaNode, quotaTone);
    setClassFlag(e.pipeRow, "is-hidden", !(hopStrat || carrierText || quotaText));

    var inlineShortReason = Boolean(conciseReason && conciseReason.length <= 14 && compactModelText && !hasModelRemap);
    setTextIfChanged(e.pipeShortReason, inlineShortReason ? (conciseReason + " ·") : "");
    setClassFlag(e.pipeShortReason, "is-hidden", !inlineShortReason);
    setTextIfChanged(e.hopModelNode, compactModelText);
    e.hopModelNode.title = modelFullTitle;
    setClassFlag(e.hopModelNode, "is-hidden", !compactModelText);
    setClassFlag(e.pipeSub, "is-hidden", !(compactModelText || inlineShortReason));

    var standaloneReason = inlineShortReason ? "" : conciseReason;
    setTextIfChanged(e.hopReason, standaloneReason);
    setClassFlag(e.hopReason, "is-hidden", !standaloneReason);
    setClassFlag(e.hopBox, "is-hidden", !(hopStrat || carrierText || quotaText || compactModelText || conciseReason || hasModelRemap));

    setModelChainRow(e.mcReqRow, hasModelRemap && showReq, reqModel);
    setModelChainRow(e.mcRunRow, hasModelRemap && showRun, runModel);
    setModelChainRow(e.mcUpRow, hasModelRemap && showUp, upModel);
    setModelChainRow(e.mcRespRow, hasModelRemap && showResp, respModel);
    setClassFlag(e.modelChainBox, "is-hidden", !hasModelRemap);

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
    e.foldRouteModel.title = modelFullTitle || displayModel || "";
    setClassFlag(e.foldRouteModel, "is-hidden", !displayModel);
    var hasFoldAny = Boolean(hasFoldTop || displayModel);
    setTextIfChanged(e.foldRouteEmpty, hasFoldAny ? "" : "-");
    setClassFlag(e.foldRouteEmpty, "is-hidden", hasFoldAny);
  }
