  var HUD_I18N = {
    "zh-CN": {
      newChat: "新会话",
      syncing: "同步中",
      idle: "空闲中",
      idleFrom: "空闲中 · 来源 {src}",
      running: "运行中",
      runningFrom: "运行中 · 来源 {src}",
      runningFallback: "当前会话正在执行步骤",
      replying: "生成回复",
      inProgressTitle: "{label}（进行中）",
      boundLabel: "已绑定",
      currentSession: "当前会话",
      contextSafeSuffix: "（上下文安全，已保留上轮有效水位）",
      alertContextOverflow: "上下文超限",
      alertQuotaExhausted: "配额耗尽",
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
      ctxBreakdown: "构成明细",
      ctxUsageCol: "占用",
      ctxCompactTip: "压缩阈值 {val}",
      ctxAttachments: "{count} 个 ({tok})",
      ctxInputLevel: "输入水位",
      ctxUncachedInput: "未缓存输入",
      ctxCacheHit: "缓存命中",
      ctxTurnOutput: "本轮输出",
      ctxTurns: "交互轮次",
      ctxCompactLimit: "压缩阈值",
      usageTitle: "额度",
      usageFamilyGemini: "Gemini",
      usageFamilyClaude: "Claude",
      usageWeeklyLimit: "周额度",
      usageFiveHourLimit: "5 小时",
      usageLeft: "剩余 {pct}",
      usageResetsIn: "{time}后重置",
      usageResetsSoon: "即将重置",
      usageRelayedTip: "由调度账号 {acc} 承接",
      usageDurDayHour: "{d} 天 {h} 小时",
      usageDurDay: "{d} 天",
      usageDurHourMin: "{h} 小时 {m} 分",
      usageDurHour: "{h} 小时",
      usageDurMin: "{m} 分",
      turnShortSingle: "{count} 轮",
      turnShortPlural: "{count} 轮",
      foldExpandTitle: "展开顶部实时生成与用量信息条",
      foldCollapseTitle: "收起顶部实时生成与用量信息条",
      foldTitle: "实时生成与用量摘要",
      foldClickExpand: "点击展开",
      foldIO: "输入 / 输出",
      foldCache: "缓存命中",
      foldLatency: "首字 / 耗时 / 速率",
      foldUsageCost: "会话累计 / 费用",
      topFoldTitle: "收起顶部实时信息条",
      dispatchAndUsage: "调度与用量",
      chainReq: "请求模型",
      chainRun: "运行变体",
      chainUp: "上游实际",
      chainResp: "上游响应",
      chainReqTip: "请求 {model}",
      chainRunTip: "变体 {model}",
      chainUpTip: "上游 {model}",
      chainRespTip: "响应 {model}",
      upstreamModelTip: "上游实际模型: {model}",
      relayAccountTip: "宿主账号 {host} ⇄ 实际承接 {acc}",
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
      topCtxTitle: "上下文窗口占用（点击查看明细）",
      subagentHead: "所属子代理",
      subagentFoot: "活跃子代理消耗",
      subagentRunning: "子代理运行中",
      subagentParallel: "{count} 代理并行",
      subagentLiveTitle: "{label}（当前主会话挂起等待协作结果）",
      subagentPillSingle: "{count} 个子代理",
      subagentPillPlural: "{count} 个子代理",
      subagentTriggerTitle: "{count} 个子代理运行中，点击查看实时详情",
      subagentActiveBadge: "{count} 运行中",
      subagentDefaultName: "子代理",
      subagentStandbyDone: "待命 / 已完成",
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
      tpsAvgTip: "当前步暂无数据，显示会话平均速率 {val} tok/s",
      tpsTip: "输出速率 {val} tok/s",
      sessAvgTpsTip: "会话平均速率 {val} tok/s",
      durAvgSuffix: " (会话均值)",
      durAvgTip: "当前会话平均耗时 {val}",
      durTip: "总耗时 {val}",
      sessAvgDurTip: "会话平均耗时 {val}",
      usageSessTip: "本会话累计消耗 {val} Tokens",
      usageTurnTip: "本轮实时 Tokens",
      stepsBoth: "{stepsText} · {reqsText}",
      stepsBothTitle: "你发起了 {steps} 轮对话，后台共调用模型 {reqs} 次",
      stepsSingle: "{count} 轮对话",
      stepsPlural: "{count} 轮对话",
      reqsSingle: "{count} 次模型调用",
      reqsPlural: "{count} 次模型调用",
      reqsShortSingle: "{count} 次调用",
      reqsShortPlural: "{count} 次调用",
      stepsOnlyTitle: "当前会话共发起 {count} 轮对话",
      reqsOnlyTitle: "当前会话共调用模型 {count} 次",
      optDefaultMode: "跟随默认轻量模型",
      optLoading: "正在优化 · 点击停止",
      optSuccess: "提示词已优化",
      optError: "优化失败，点击重试",
      optIdle: "优化提示词",
      optAriaWithModel: "{title}（{model}）",
      optStopped: "已停止提示词增强",
      optEmptyInput: "请先输入需要增强的提示词",
      optEmptyResult: "未返回有效的优化结果",
      optInputCleared: "输入框已清空，已跳过回填",
      optInputChanged: "输入内容已变更，已保留当前输入",
      optCopiedFallback: "未能自动写入输入框，已复制优化结果",
      optWriteFailed: "未能自动写入输入框，请重试",
      optAlreadyClear: "提示词已足够清晰",
      optDone: "提示词已增强",
      optFailed: "提示词增强失败",
      optTimeout: "提示词优化超时（60 秒），请检查 Studio 连接或稍后重试",
      optInputTooLong: "提示词过长（上限 24000 字符 / 32KB），请精简后重试",
      errHudUnmounted: "HUD 已卸载",
      errBridgeNotReady: "Studio Bridge 未就绪",
      errBridgeTimeout: "请求 Studio 后端超时",
      errParseReply: "解析后端响应失败: {err}",
      errRequestFailed: "Studio 请求处理失败"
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
      usageWeeklyLimit: "Weekly",
      usageFiveHourLimit: "5-hour",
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
      foldExpandTitle: "Expand top live telemetry bar",
      foldCollapseTitle: "Collapse top live telemetry bar",
      foldTitle: "Live Generation & Usage",
      foldClickExpand: "Click to expand",
      foldIO: "In / Out",
      foldCache: "Cache Hit",
      foldLatency: "TTFT / Dur / Speed",
      foldUsageCost: "Total / Cost",
      topFoldTitle: "Collapse top bar",
      dispatchAndUsage: "Dispatch & Usage",
      chainReq: "Requested",
      chainRun: "Variant",
      chainUp: "Upstream",
      chainResp: "Response",
      chainReqTip: "Req {model}",
      chainRunTip: "Var {model}",
      chainUpTip: "Up {model}",
      chainRespTip: "Resp {model}",
      upstreamModelTip: "Upstream model: {model}",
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
      tpsAvgTip: "No turn data, session avg speed {val} tok/s",
      tpsTip: "Output speed {val} tok/s",
      sessAvgTpsTip: "Session avg speed {val} tok/s",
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
