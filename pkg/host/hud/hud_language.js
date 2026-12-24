  var HUD_I18N = {
    "zh-CN": {
      newChat: "新会话",
      syncing: "同步中",
      idle: "空闲中",
      idleFrom: "空闲中 · 来源 {src}",
      running: "运行中",
      runningFrom: "运行中 · 来源 {src}",
      runningFallback: "正在执行",
      replying: "生成回复",
      octopusTyping: "准备干点什么大事？",
      octopusWaiting: "等待响应…",
      octopusThinking: "思考中…",
      octopusDeepThink: "深度思考 · {sec}s", octopusIdea: "想到了，开干", octopusReplying: "输出中…",
      octopusReplySpeed: "输出中 · {tps}", octopusReplyTurbo: "飙速输出 · {tps}", octopusWaitConfirm: "等你确认！",
      octopusCompacting: "整理记忆中…", octopusSwitching: "换号重试中…", octopusSwitched: "已切号续跑…",
      octopusToolFallback: "调用工具", octopusWorking: "执行中…", octopusRetrying: "重试中…",
      octopusErrQuota: "额度见底了", octopusErrRate: "限流了 (429)", octopusErrCtx: "上下文满了", octopusErrAuth: "鉴权失效",
      octopusErrBusy: "上游繁忙", octopusErrNet: "网络断了", octopusErrGeneric: "出错了",
      octopusSubagentSingle: "1 个子代理", octopusSubagentRunning: "1 个子代理运行中",
      octopusSubagentParallel: "{count} 个子代理并行", octopusSubagentBadge: "+{count} 子代理",
      inProgressTitle: "{label}（进行中）",
      boundLabel: "已绑定",
      currentSession: "当前会话",
      contextSafeSuffix: "（已保留上轮上下文）",
      alertContextOverflow: "上下文超限",
      alertQuotaExhausted: "额度耗尽",
      alertRateLimited: "限流 (429)",
      alertAuthError: "鉴权失败",
      alertServiceUnavailable: "上游繁忙",
      alertNetworkError: "网络中断",
      alertCanceled: "已取消",
      alertRetrying: "重试中",
      alertError: "最近异常",
      ctxTitle: "上下文",
      ctxUsed: "已用",
      ctxLimit: "上限",
      ctxRemaining: "剩余",
      ctxUsedPct: "已用 {pct}",
      ctxRatioTokens: "{used} / {limit}",
      ctxFree: "剩余",
      ctxDimSystem: "系统提示",
      ctxDimTools: "工具",
      ctxDimMcp: "MCP",
      ctxDimSkills: "技能",
      ctxDimMessages: "对话",
      ctxDimUser: "用户",
      ctxDimAssistant: "助手",
      ctxDimThinking: "思考",
      ctxDimSummaries: "摘要",
      ctxDimAttachments: "附件",
      ctxBreakdown: "占比明细",
      ctxUsageCol: "占用",
      ctxCompactTip: "压缩阈值 {val}",
      ctxAttachments: "{count} 个 ({tok})",
      ctxInputLevel: "输入量",
      ctxUncachedInput: "未缓存输入",
      ctxCacheHit: "缓存命中",
      ctxTurnOutput: "本轮输出",
      ctxTurns: "对话轮数",
      ctxCompactLimit: "压缩阈值",
      usageTitle: "额度",
      usageFamilyGemini: "Gemini",
      usageFamilyClaude: "Claude",
      usageWeeklyLimit: "周额度",
      usageWeeklyShort: "周",
      usageFiveHourLimit: "5 小时额度",
      usageFullWindow: "满额",
      usageExhaustedPrefix: "已用完 · ",
      usageResetTodayAt: "今天 {time}",
      usageActivePool: "当前",
      quotaPopTitle: "账号额度",
      quotaPopFoot: "各池独立计额",
      quotaJumpDispatch: "调度与用量 ›",
      quotaClickTip: "查看各池余量与重置时间",
      usageLeft: "剩余 {pct}",
      usageResetsIn: "{time}后重置",
      usageResetsSoon: "即将重置",
      usageRelayedTip: "当前使用 {acc}",
      usageDurDayHour: "{d} 天 {h} 小时",
      usageDurDay: "{d} 天",
      usageDurHourMin: "{h} 小时 {m} 分",
      usageDurHour: "{h} 小时",
      usageDurMin: "{m} 分",
      turnShortSingle: "{count} 轮",
      turnShortPlural: "{count} 轮",
      foldExpandTitle: "展开顶栏",
      foldCollapseTitle: "收起顶栏",
      foldTitle: "会话概览",
      foldClickExpand: "展开",
      foldIO: "输入 / 输出",
      foldCache: "缓存命中",
      foldLatency: "首字 / 耗时 / 速率",
      foldUsageCost: "累计用量 / 费用",
      topFoldTitle: "收起顶栏",
      privacyEnableTitle: "隐藏邮箱（一键隐私）",
      privacyDisableTitle: "隐私已开，点此显示完整邮箱",
      dispatchAndUsage: "调度与用量",
      routeModelLabel: "调用模型",
      routeUpstream: "实际发往",
      routeResponse: "实际响应",
      routeUnknown: "未记录",
      routeNotReported: "上游未回报",
      routeInternalModel: "内部标识",
      relayAccountTip: "宿主 {host} ⇄ 实际 {acc}",
      availableQuotaTip: "可用额度 {val}",
      totalUsage: "总用量",
      totalCost: "累计费用",
      turnCost: "本轮 {val}",
      turnUsage: "本轮 {val}",
      sessionCost: "会话累计 {val}",
      tokenBreakdown: "用量明细",
      colTurn: "本轮",
      colSession: "会话累计",
      kvUsage: "用量",
      kvCost: "费用",
      kvInput: "输入",
      kvOutput: "输出",
      kvCache: "缓存",
      kvTtft: "TTFT",
      kvDur: "耗时",
      kvSpeed: "速率",
      statTtft: "首字",
      statDur: "耗时",
      statSpeed: "速率",
      statAvg: "均值",
      sessionAverages: "当前会话均值",
      topCtxTitle: "上下文占用，点击看明细",
      subagentHead: "运行中的子代理",
      subagentFoot: "子代理合计",
      subagentRunning: "子代理运行中",
      subagentParallel: "{count} 代理并行",
      subagentLiveTitle: "{label}（等待子代理返回）",
      subagentPillSingle: "{count} 个子代理",
      subagentPillPlural: "{count} 个子代理",
      subagentTriggerTitle: "{count} 个子代理运行中，点击展开",
      subagentActiveBadge: "{count} 运行中",
      subagentDefaultName: "子代理",
      subagentStandbyDone: "已完成",
      subagentPolicyGlobalDefault: "全局默认",
      subagentPolicyGlobalInherit: "跟随主会话",
      subagentPolicyGlobalCustom: "全局指定",
      subagentPolicyRoleRule: "角色规则",
      subagentUsageTip: "子代理累计消耗 {val} Tokens",
      subagentCostTip: "子代理累计费用 {val}",
      liveElapsed: "已耗时 {val}",
      inTitleFmt: "未缓存 {uncached} · 缓存读取 {cr} · 缓存写入 {cw}",
      uncachedNote: "未缓存 {val}",
      outThinking: "含思考 {val}",
      thinkNote: "思考 {val}",
      cacheHitShort: "命中 {cr}",
      cacheWriteSuffix: " / 写入 {cw}",
      cacheWriteLabel: "写 {val}",
      cacheReadShort: "读 {val}",
      cacheWriteNote: "写入 {val}",
      cacheHitPctNote: "命中 {pct}%",
      cacheHitPctWriteNote: "命中 {pct}% · 写 {cw}",
      cacheWriteOnlyNote: "写入",
      cacheHitRateSuffix: " · 命中率 {pct}%",
      turnCacheWriteTip: "本轮写入缓存 {val}",
      sessCacheWriteTip: "累计写入缓存 {val}",
      ttftAvgTip: "当前会话平均首字延迟 {val}",
      ttftTip: "首字延迟 {val}",
      sessAvgTtftTip: "会话平均首字 {val}",
      tpsAvgTip: "本轮暂无数据，按会话均值 {val} tok/s",
      tpsTip: "输出速率 {val} tok/s",
      tpsEstTip: "估算速率 ≈{val} tok/s",
      tpsWindowSuffix: " · 采样 {win}",
      tpsE2eSuffix: " · 全程均速 {e2e} tok/s",
      sessAvgTpsTip: "会话速率中位数 {val} tok/s",
      sessP50BothTip: "会话速率 P50 · 实测 {exact} ({en}) · 估算 ≈{est} ({esn}) tok/s",
      sessP50ExactTip: "会话速率 P50 {val} tok/s（实测 {n} 条）",
      sessP50EstTip: "会话速率 P50 ≈{val} tok/s（估算 {n} 条）",
      durAvgSuffix: " (会话均值)",
      durAvgTip: "当前会话平均耗时 {val}",
      durTip: "总耗时 {val}",
      sessAvgDurTip: "会话平均耗时 {val}",
      usageSessTip: "本会话累计 {val} Tokens",
      usageTurnTip: "本轮实时 Tokens",
      stepsBoth: "{stepsText} · {reqsText}",
      stepsBothTitle: "{steps} 轮对话，共调用模型 {reqs} 次",
      stepsSingle: "{count} 轮对话",
      stepsPlural: "{count} 轮对话",
      reqsSingle: "{count} 次模型调用",
      reqsPlural: "{count} 次模型调用",
      reqsShortSingle: "{count} 次调用",
      reqsShortPlural: "{count} 次调用",
      stepsOnlyTitle: "共 {count} 轮对话",
      reqsOnlyTitle: "共调用模型 {count} 次",
      optDefaultMode: "默认轻量模型",
      optLoading: "优化中 · 点击停止",
      optSuccess: "提示词已优化",
      optError: "优化失败，点击重试",
      optIdle: "优化提示词",
      optAriaWithModel: "{title}（{model}）",
      optStopped: "已停止优化",
      optEmptyInput: "先写点内容再优化",
      optEmptyResult: "没拿到优化结果",
      optInputCleared: "输入框空了，没写回",
      optInputChanged: "刚改过内容，保留当前输入",
      optCopiedFallback: "没能直接写回，结果已复制",
      optWriteFailed: "没能写回输入框，再试一次",
      optAlreadyClear: "这段已经挺清楚，不用改",
      optDone: "提示词已优化",
      optUndoAction: "还原",
      optRestored: "已还原原草稿",
      optRestoreChanged: "刚改过内容，保留当前输入",
      optRestoreFailed: "没能还原原草稿",
      optFailed: "优化失败",
      optTimeout: "优化超时（60 秒），看看 Studio 连着没，再试一次",
      optInputTooLong: "字数超了（上限 24000 字 / 32KB），删减一点再试",
      errHudUnmounted: "HUD 已卸载",
      errBridgeNotReady: "还没连上 Studio",
      errBridgeTimeout: "请求 Studio 超时",
      errParseReply: "响应解析失败：{err}",
      errRequestFailed: "Studio 处理失败"
    },
    "en-US": {
      newChat: "New Chat",
      syncing: "Syncing",
      idle: "Idle",
      idleFrom: "Idle · {src}",
      running: "Running",
      runningFrom: "Running · {src}",
      runningFallback: "Session is executing a step",
      replying: "Replying",
      octopusTyping: "Got big plans?",
      octopusWaiting: "Waiting…",
      octopusThinking: "Thinking…",
      octopusDeepThink: "Deep thinking · {sec}s", octopusIdea: "Got it, on it!", octopusReplying: "Replying…",
      octopusReplySpeed: "Replying · {tps}", octopusReplyTurbo: "Turbo · {tps}", octopusWaitConfirm: "Confirm needed!",
      octopusCompacting: "Compacting memory…", octopusSwitching: "Switching account…", octopusSwitched: "Switched account…",
      octopusToolFallback: "Tool Call", octopusWorking: "Working…", octopusRetrying: "Retrying…",
      octopusErrQuota: "Quota exhausted", octopusErrRate: "Rate limited (429)", octopusErrCtx: "Context full", octopusErrAuth: "Auth failed",
      octopusErrBusy: "Upstream busy", octopusErrNet: "Network lost", octopusErrGeneric: "Request failed",
      octopusSubagentSingle: "1 subagent", octopusSubagentRunning: "1 subagent running",
      octopusSubagentParallel: "{count} subagents", octopusSubagentBadge: "+{count} agents",
      inProgressTitle: "{label} (in progress)",
      boundLabel: "Bound",
      currentSession: "Current Chat",
      contextSafeSuffix: " (context preserved from last valid turn)",
      alertContextOverflow: "Context Limit",
      alertQuotaExhausted: "Quota Exhausted",
      alertRateLimited: "Rate Limited (429)",
      alertAuthError: "Auth Failed",
      alertServiceUnavailable: "Upstream Busy",
      alertNetworkError: "Network Error",
      alertCanceled: "Canceled",
      alertRetrying: "Retrying",
      alertError: "Recent Error",
      ctxTitle: "Context Window",
      ctxUsed: "Used",
      ctxLimit: "Limit",
      ctxRemaining: "Remaining",
      ctxUsedPct: "{pct} used",
      ctxRatioTokens: "{used} / {limit}",
      ctxFree: "Free",
      ctxDimSystem: "System",
      ctxDimTools: "Tools",
      ctxDimMcp: "MCP",
      ctxDimSkills: "Skills",
      ctxDimMessages: "Messages",
      ctxDimUser: "User",
      ctxDimAssistant: "Assistant",
      ctxDimThinking: "Thinking",
      ctxDimSummaries: "Summaries",
      ctxDimAttachments: "Attachments",
      ctxBreakdown: "Breakdown",
      ctxUsageCol: "Tokens",
      ctxCompactTip: "Compact threshold {val}",
      ctxAttachments: "{count} ({tok})",
      ctxInputLevel: "Input Level",
      ctxUncachedInput: "Uncached Input",
      ctxCacheHit: "Cache Hit",
      ctxTurnOutput: "Turn Output",
      ctxTurns: "Turns",
      ctxCompactLimit: "Compact Limit",
      usageTitle: "Usage",
      usageFamilyGemini: "Gemini",
      usageFamilyClaude: "Claude",
      usageWeeklyLimit: "Weekly limit",
      usageWeeklyShort: "Wk",
      usageFiveHourLimit: "5-hour limit",
      usageFullWindow: "Full",
      usageExhaustedPrefix: "Exhausted · ",
      usageResetTodayAt: "Today {time}",
      usageActivePool: "Active",
      quotaPopTitle: "Account Quota",
      quotaPopFoot: "Tracked per pool",
      quotaJumpDispatch: "Dispatch & usage ›",
      quotaClickTip: "Click for pools & resets",
      usageLeft: "{pct} left",
      usageResetsIn: "Resets in {time}",
      usageResetsSoon: "Resets soon",
      usageRelayedTip: "Served by {acc}",
      usageDurDayHour: "{d}d {h}h",
      usageDurDay: "{d}d",
      usageDurHourMin: "{h}h {m}m",
      usageDurHour: "{h}h",
      usageDurMin: "{m}m",
      turnShortSingle: "{count} turn",
      turnShortPlural: "{count} turns",
      foldExpandTitle: "Expand top bar",
      foldCollapseTitle: "Collapse top bar",
      foldTitle: "Session Overview",
      foldClickExpand: "Expand",
      foldIO: "In / Out",
      foldCache: "Cache Hit",
      foldLatency: "TTFT / Dur / Speed",
      foldUsageCost: "Total / Cost",
      topFoldTitle: "Collapse top bar",
      privacyEnableTitle: "Hide account email (privacy)",
      privacyDisableTitle: "Privacy on (click to show email)",
      dispatchAndUsage: "Dispatch & Usage",
      routeModelLabel: "Called model",
      routeUpstream: "Sent to",
      routeResponse: "Response model",
      routeUnknown: "Not recorded",
      routeNotReported: "Not reported by upstream",
      routeInternalModel: "Internal identifier",
      relayAccountTip: "Host {host} ⇄ Served by {acc}",
      availableQuotaTip: "Quota {val}",
      totalUsage: "Total Usage",
      totalCost: "Total Cost",
      turnCost: "Turn {val}",
      turnUsage: "Turn {val}",
      sessionCost: "Session {val}",
      tokenBreakdown: "Tokens",
      colTurn: "Turn",
      colSession: "Session",
      kvUsage: "Usage",
      kvCost: "Cost",
      kvInput: "Input",
      kvOutput: "Output",
      kvCache: "Cache",
      kvTtft: "TTFT",
      kvDur: "Duration",
      kvSpeed: "Speed",
      statTtft: "TTFT",
      statDur: "Duration",
      statSpeed: "Speed",
      statAvg: "Avg",
      sessionAverages: "Current session averages",
      topCtxTitle: "Context window usage (click for details)",
      subagentHead: "Subagents",
      subagentFoot: "Active Subagents",
      subagentRunning: "Subagent Running",
      subagentParallel: "{count} Agents",
      subagentLiveTitle: "{label} (waiting for subagent result)",
      subagentPillSingle: "{count} Subagent",
      subagentPillPlural: "{count} Subagents",
      subagentTriggerTitle: "{count} subagent(s) running, click for details",
      subagentActiveBadge: "{count} Running",
      subagentDefaultName: "Subagent",
      subagentStandbyDone: "Standby / Done",
      subagentPolicyGlobalDefault: "Global Default",
      subagentPolicyGlobalInherit: "Inherit Main",
      subagentPolicyGlobalCustom: "Global Custom",
      subagentPolicyRoleRule: "Role Rule",
      subagentUsageTip: "Subagents used {val} tokens",
      subagentCostTip: "Subagents cost {val}",
      liveElapsed: "Elapsed {val}",
      inTitleFmt: "Uncached {uncached} · Cache read {cr} · Cache write {cw}",
      uncachedNote: "Uncached {val}",
      outThinking: "Incl. thinking {val}",
      thinkNote: "Think {val}",
      cacheHitShort: "Hit {cr}",
      cacheWriteSuffix: " / Write {cw}",
      cacheWriteLabel: "W {val}",
      cacheReadShort: "R {val}",
      cacheWriteNote: "Write {val}",
      cacheHitPctNote: "Hit {pct}%",
      cacheHitPctWriteNote: "Hit {pct}% · W {cw}",
      cacheWriteOnlyNote: "Write",
      cacheHitRateSuffix: " · Hit rate {pct}%",
      turnCacheWriteTip: "Turn cache write {val}",
      sessCacheWriteTip: "Session cache write {val}",
      ttftAvgTip: "Session avg TTFT {val}",
      ttftTip: "TTFT {val}",
      sessAvgTtftTip: "Session avg TTFT {val}",
      tpsAvgTip: "No turn data, fallback to session output speed {val} tok/s",
      tpsTip: "Output speed {val} tok/s",
      tpsEstTip: "Post-first-chunk delivery estimate ≈{val} tok/s",
      tpsWindowSuffix: " · {win} window",
      tpsE2eSuffix: " · E2E effective rate {e2e} tok/s",
      sessAvgTpsTip: "Session output speed P50 {val} tok/s",
      sessP50BothTip: "Session output speed P50 · Exact {exact} tok/s ({en}) · Est. ≈{est} tok/s ({esn})",
      sessP50ExactTip: "Session output speed P50 {val} tok/s ({n} exact)",
      sessP50EstTip: "Session output speed P50 ≈{val} tok/s ({n} est.)",
      durAvgSuffix: " (session avg)",
      durAvgTip: "Session avg duration {val}",
      durTip: "Duration {val}",
      sessAvgDurTip: "Session avg duration {val}",
      usageSessTip: "Session total {val} tokens",
      usageTurnTip: "Turn live tokens",
      stepsBoth: "{stepsText} · {reqsText}",
      stepsBothTitle: "{stepsText}, {reqsText}",
      stepsSingle: "{count} turn",
      stepsPlural: "{count} turns",
      reqsSingle: "{count} model call",
      reqsPlural: "{count} model calls",
      reqsShortSingle: "{count} call",
      reqsShortPlural: "{count} calls",
      stepsOnlyTitle: "{count} user turn(s) in this conversation",
      reqsOnlyTitle: "{count} model call(s) in this conversation",
      optDefaultMode: "Use the default lightweight model",
      optLoading: "Polishing · Click to stop",
      optSuccess: "Prompt polished",
      optError: "Polish failed, click to retry",
      optIdle: "Polish Prompt",
      optAriaWithModel: "{title} ({model})",
      optStopped: "Stopped prompt polish",
      optEmptyInput: "Enter a prompt to polish first",
      optEmptyResult: "No valid polished prompt returned",
      optInputCleared: "Input cleared, skipped write-back",
      optInputChanged: "Input changed, kept current text",
      optCopiedFallback: "Could not auto-fill input; polished prompt copied",
      optWriteFailed: "Could not auto-fill input, please retry",
      optAlreadyClear: "Prompt is already clear",
      optDone: "Prompt polished",
      optUndoAction: "Undo",
      optRestored: "Original draft restored",
      optRestoreChanged: "Input changed, kept current text",
      optRestoreFailed: "Could not restore original draft",
      optFailed: "Prompt polish failed",
      optTimeout: "Prompt polish timed out (60s); check Studio connection and retry",
      optInputTooLong: "Prompt is too long (limit: 24,000 chars / 32KB); shorten it and retry",
      errHudUnmounted: "HUD unmounted",
      errBridgeNotReady: "Studio Bridge not ready",
      errBridgeTimeout: "Studio backend request timed out",
      errParseReply: "Failed to parse backend response: {err}",
      errRequestFailed: "Studio request failed"
    }
  };

  function tHud(key, vars) {
    var dict = HUD_I18N[state.language] || HUD_I18N["zh-CN"];
    var tpl = Object.prototype.hasOwnProperty.call(dict, key) ? dict[key] : HUD_I18N["zh-CN"][key];
    if (tpl === undefined) {
      return String(key || "");
    }
    var out = String(tpl);
    if (vars && typeof vars === "object") {
      Object.keys(vars).forEach(function (k) {
        out = out.split("{" + k + "}").join(vars[k] === undefined || vars[k] === null ? "" : String(vars[k]));
      });
    }
    return out;
  }

  function applySingleI18nBinding(binding) {
    if (!binding || !binding.node) {
      return;
    }
    var val = tHud(binding.key);
    if (binding.attr) {
      if (binding.attr === "title") {
        if (binding.node.title !== val) {
          binding.node.title = val;
        }
      } else {
        binding.node.setAttribute(binding.attr, val);
      }
      return;
    }
    setTextIfChanged(binding.node, val);
  }

  function bindI18n(node, key, attr) {
    if (!node) {
      return node;
    }
    var binding = { node: node, key: key, attr: attr || "" };
    state.i18nBindings.push(binding);
    applySingleI18nBinding(binding);
    return node;
  }

  function pruneDetachedI18nBindings() {
    if (!Array.isArray(state.i18nBindings) || state.i18nBindings.length === 0) {
      return;
    }
    var kept = [];
    for (var i = 0; i < state.i18nBindings.length; i += 1) {
      var item = state.i18nBindings[i];
      if (item && item.node && item.node.isConnected !== false) {
        kept.push(item);
      }
    }
    state.i18nBindings = kept;
  }

  function applyLanguageBindings() {
    for (var i = 0; i < state.i18nBindings.length; i += 1) {
      applySingleI18nBinding(state.i18nBindings[i]);
    }
    if (typeof applyCollapseState === "function") {
      applyCollapseState(state.topCollapsed);
    }
    if (typeof syncOptimizeBtnForCurrentConv === "function") {
      syncOptimizeBtnForCurrentConv(state.observedFooter);
    }
    if (typeof syncPrivacyButtonState === "function") {
      syncPrivacyButtonState(detectHostPrivacyMode(state.metrics));
    }
  }

  function setHudLanguage(rawLang, shouldRerender) {
    if (!rawLang) {
      return false;
    }
    var next = normalizeHudLang(rawLang);
    try {
      if (typeof window !== "undefined") {
        window.__studioHudLang = next;
      }
    } catch (_) {
      // 忽略全局属性写入异常
    }
    if (next === state.language) {
      return false;
    }
    state.language = next;
    if (state.metrics && typeof state.metrics === "object") {
      state.metrics.language = next;
    }
    applyLanguageBindings();
    if (shouldRerender !== false && state.els) {
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      } else if (typeof resetHUDToEmpty === "function") {
        resetHUDToEmpty(detectConversationId(state.observedFooter));
      }
    }
    return true;
  }
