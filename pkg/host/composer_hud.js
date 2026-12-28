// Generated from pkg/host/hud/* by scripts/hud/build-hud.mjs. Edit pkg/host/hud/* instead.
(function () {
  "use strict";

  var HUD_LANGUAGE_TAGS = {"zh-cn":"zh-CN","zh":"zh-CN","zh-tw":"zh-TW","zh-hant":"zh-TW","zh-hk":"zh-TW","zh-mo":"zh-TW","en-us":"en-US","en":"en-US","ja":"ja","ko":"ko","es":"es","pt-br":"pt-BR","pt":"pt-BR","id":"id","vi":"vi","ru":"ru"};
  var HUD_I18N = {};
  var HUD_PLURALS = {};
  var hudPluralRules = new Map();
  var HUD_DEFAULT_LANGUAGE = "en-US";

  function hudLocaleTag(raw) {
    return String(raw || "").trim().replace(/[.@:].*$/, "").replace(/_/g, "-").toLowerCase();
  }

  function normalizeHudLang(raw) {
    // 旧宿主未注入语言时首帧仍显示中文。显式语言先匹配完整标签，再按语种回退。
    if (!String(raw || "").trim()) return "zh-CN";
    var tag = hudLocaleTag(raw);
    while (tag) {
      if (Object.prototype.hasOwnProperty.call(HUD_LANGUAGE_TAGS, tag)) return HUD_LANGUAGE_TAGS[tag];
      var end = tag.lastIndexOf("-");
      if (end < 0) break;
      tag = tag.slice(0, end);
    }
    return HUD_DEFAULT_LANGUAGE;
  }

  function readInitialHudLang() {
    try {
      if (typeof window !== "undefined" && window.__studioHudLang) {
        return normalizeHudLang(window.__studioHudLang);
      }
      if (typeof globalThis !== "undefined" && globalThis.__studioHudLang) {
        return normalizeHudLang(globalThis.__studioHudLang);
      }
    } catch (_) {
      // 忽略全局语言读取异常
    }
    return normalizeHudLang("");
  }

  function formatHudMessage(template, vars) {
    if (!vars) return template;
    return template.replace(/\{(\w+)\}/g, function (match, name) {
      if (!Object.prototype.hasOwnProperty.call(vars, name)) return match;
      return vars[name] == null ? "" : String(vars[name]);
    });
  }

  function tHud(key, vars) {
    var fallback = HUD_I18N[HUD_DEFAULT_LANGUAGE];
    var dict = HUD_I18N[state.language] || fallback;
    var template = Object.prototype.hasOwnProperty.call(dict, key) ? dict[key] : fallback[key];
    var forms = HUD_PLURALS[state.language] && HUD_PLURALS[state.language][key];
    if (forms && vars) {
      var count = Number(vars[forms.param || "count"]);
      if (Number.isFinite(count)) {
        var rules = hudPluralRules.get(state.language);
        if (!rules) {
          rules = new Intl.PluralRules(state.language);
          hudPluralRules.set(state.language, rules);
        }
        template = forms[rules.select(count)] || template;
      }
    }
    return typeof template === "string" ? formatHudMessage(template, vars) : String(key || "");
  }

  function matchesHudMessage(text, key) {
    return Object.keys(HUD_I18N).some(function (lang) { return HUD_I18N[lang][key] === text; });
  }

  // 仅重译词典里已知的展示标签，透传宿主的自定义名称和诊断原文。
  function hudLabelLookup(keys) {
    var byLabel = Object.create(null);
    Object.keys(HUD_I18N).forEach(function (lang) {
      keys.forEach(function (key) {
        var label = HUD_I18N[lang][key];
        if (label) byLabel[label] = key;
      });
    });
    return function (text) { return byLabel[text] ? tHud(byLabel[text]) : text; };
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
    if (state.fileMenu && state.fileMenu.open) renderFileActionMenu();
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

  function setHudLanguage(rawLang) {
    if (!String(rawLang || "").trim()) {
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
    applyLanguageBindings();
    // 新快照会在同一帧覆盖旧数据。只收到语言通知时也要刷新已展开的浮层。
    scheduleRenderMetrics(state.metrics);
    return true;
  }

  HUD_I18N["zh-CN"] = {
    newChat: "新会话",
    syncing: "同步中",
    sourceGatewayLive: "网关实时",
    sourceLiveSync: "实时同步",
    sourceLocalEstimate: "本地估算",
    sourceLocalHistory: "本地记录",
    sourceStreaming: "生成中",
    idle: "空闲中",
    idleFrom: "空闲中 · 来源 {src}",
    running: "运行中",
    runningFrom: "运行中 · 来源 {src}",
    runningFallback: "正在执行",
    replying: "生成回复",

    octopusTyping: "准备干点什么大事？",
    octopusWaiting: "等待响应…",
    octopusThinking: "思考中…",
    octopusDeepThink: "深度思考 · {sec}s",
    octopusIdea: "想到了，开干",
    octopusReplying: "输出中…",
    octopusReplySpeed: "输出中 · {tps}",
    octopusReplyTurbo: "飙速输出 · {tps}",
    octopusWaitConfirm: "等你确认！",
    octopusCompacting: "整理记忆中…",
    octopusSwitching: "换号重试中…",
    octopusSwitched: "已切号续跑…",
    octopusToolFallback: "调用工具",
    octopusWorking: "执行中…",
    octopusRetrying: "重试中…",
    octopusErrQuota: "额度见底了",
    octopusErrRate: "限流了 (429)",
    octopusErrCtx: "上下文满了",
    octopusErrAuth: "鉴权失效",
    octopusErrBusy: "上游繁忙",
    octopusErrNet: "网络断了",
    octopusErrGeneric: "出错了",
    octopusSubagentSingle: "1 个子代理",
    octopusSubagentRunning: "1 个子代理运行中",
    octopusSubagentParallel: "{count} 个子代理并行",
    octopusSubagentBadge: "+{count} 子代理",

    inProgressTitle: "{label}（进行中）",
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
    ctxCompactTip: "压缩阈值 {val}",
    ctxAttachments: "{count} 个 ({tok})",
    ctxInputLevel: "输入量",
    ctxUncachedInput: "未缓存输入",
    ctxCacheHit: "缓存命中",
    ctxTurnOutput: "本轮输出",
    ctxTurns: "对话轮数",
    ctxCompactLimit: "压缩阈值",

    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "周额度",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "周",
    usageFullWindow: "满额",
    usageExhaustedPrefix: "已用完 · ",
    usageResetTodayAt: "今天 {time}",
    usageActivePool: "当前",
    quotaPopTitle: "账号额度",
    quotaPopFoot: "各池独立计额",
    quotaJumpDispatch: "调度与用量 ›",
    quotaClickTip: "查看各池余量与重置时间",
    usageResetsIn: "{time}后重置",
    usageResetsSoon: "即将重置",
    usageRelayedTip: "当前使用 {acc}",
    usageDurDayHour: "{d} 天 {h} 小时",
    usageDurDay: "{d} 天",
    usageDurHourMin: "{h} 小时 {m} 分",
    usageDurHour: "{h} 小时",
    usageDurMin: "{m} 分",

    turnShort: "{count} 轮",

    foldExpandTitle: "展开顶栏",
    foldCollapseTitle: "收起顶栏",
    foldTitle: "会话概览",
    foldClickExpand: "展开",
    foldIO: "输入 / 输出",
    foldCache: "缓存命中",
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
    subagentPill: "{count} 个子代理",
    subagentTriggerTitle: "{count} 个子代理运行中，点击展开",
    subagentActiveBadge: "{count} 运行中",
    subagentDefaultName: "子代理",
    subagentStandbyDone: "已完成",
    subagentPolicyGlobalDefault: "全局默认",
    subagentPolicyGlobalInherit: "跟随主会话",
    subagentPolicyGlobalCustom: "全局指定",
    subagentPolicyRoleRule: "角色规则",
    subagentTokenCount: "{count} Tokens",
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
    stepsBothTitle: "{stepsText}，共{reqsText}",
    steps: "{count} 轮对话",
    reqs: "调用模型 {count} 次",
    reqsShort: "{count} 次调用",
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
    optRestoreFailed: "没能恢复原草稿",
    optFailed: "优化失败",
    optTimeout: "优化超时（60 秒），看看 Studio 连着没，再试一次",
    optInputTooLong: "字数超了（上限 24000 字 / 32KB），删减一点再试",

    errHudUnmounted: "HUD 已卸载",
    errBridgeNotReady: "还没连上 Studio",
    errBridgeTimeout: "请求 Studio 超时",
    errParseReply: "响应解析失败：{err}",
    errRequestFailed: "Studio 处理失败",

    poolUnit: "1 Pro = 100%",
    poolTitle: "账号池额度",
    poolLabel: "{name}池",
    poolShortLabel: "{name}池",
    poolFullName: "{name} 账号池",
    poolMembers: "可用 {count}",
    poolActiveBadge: "调度中",
    poolOffBadge: "调度已关闭",
    poolReserve: "每号预留 {n}%",
    poolOffFoot: "未扣除换号预留 · 仅供参考",
    poolFootCombined: "1 Pro = 100% · 各池独立计额",
    poolOff: "调度已关闭 · 仅供参考",
    poolMissing: "暂无额度数据",
    poolDetail: "点击查看双池明细",

    sbPoolTitle: "账号池额度",
    sbHostTitle: "宿主账号",
    sbHostLabel: "宿主",
    sbHostQuotaLabel: "额度",
    sbExpand: "展开左侧卡片",
    sbCollapse: "收起左侧卡片",
    sbLauncherText: "额度",
    sbLauncherShowTip: "显示左侧额度卡片",
    sbLauncherHideTip: "隐藏左侧额度卡片",
    sbSettingsTitle: "配置左侧额度卡片",

    cfgTitleSidebar: "左侧额度卡片",
    cfgStateCollapse: "收起",
    cfgStateExpand: "展开",
    cfgVisibleOn: "显示",
    cfgVisibleOff: "隐藏",
    cfgHideSidebar: "隐藏卡片",
    cfgContentLabel: "显示内容",
    cfgItemPool: "账号池",
    hostDisabled: "已禁用",
    hostExcluded: "已排除",
    cfgItemHost: "宿主账号",
    cfgItemHostQuota: "宿主额度",
    cfgFamilyLabel: "模型族",
    cfgWindowLabel: "窗口",
    cfgFollow: "跟随",
    cfgBoth: "双池",
    cfgWinBoth: "5h + 周",
    cfgMembers: "可用数",
    cfgSyncHint: "实时同步至 Studio",
    cfgSaveFailed: "显示设置保存失败",

    fileRevealFinder: "在 Finder 中显示",
    fileRevealExplorer: "在文件资源管理器中显示",
    fileRevealManager: "在文件管理器中显示",
    fileOpen: "打开",
    fileOpenProtected: "安全保护 · 请通过{manager}打开",
    fileOpenWith: "打开方式",
    fileOpenWithLoading: "正在读取可用应用…",
    fileOpenWithEmpty: "未找到关联应用",
    fileDefaultTag: "默认",
    fileCopy: "复制文件",
    fileCopyAll: "复制本条消息全部文件 ({count})",
    fileCopyPath: "复制路径",
    fileCopyContent: "复制文件内容",
    fileSaveAs: "另存为…",
    fileLoadingMeta: "读取中…",
    fileNotFoundBadge: "未找到",
    fileNotFoundHint: "本地文件已移动或不存在，仍可复制路径",
    fileShiftHint: "Shift+右键打开原菜单",
    fileActionFailed: "文件操作失败",
    fileFinderName: "Finder",
    fileExplorerName: "资源管理器",
    fileManagerName: "文件管理器",

    optPresetMinimal: "极简直给",
    optPresetMinimalDesc: "一两句说清重点",
    optPresetEngineering: "严谨开发",
    optPresetEngineeringDesc: "复用代码，少乱改",
    optPresetBugfix: "排障修 Bug",
    optPresetBugfixDesc: "先找根因，别硬兜底",
    optPresetReview: "只读审查",
    optPresetReviewDesc: "只分析不改代码",
    optPresetUi: "UI 与交互",
    optPresetUiDesc: "排版、深浅色与适配",
    optPresetWriting: "平实表达",
    optPresetWritingDesc: "直接给结论，去套话",
    optPresetAria: "提示词场景模板",
    optPresetTip: "场景模板（可多选叠加）",
    optPresetActiveTip: "场景模板（已选 {count} 项）",
    optPresetCustomTip: "场景模板（已使用 Studio 自定义提示词，可临时叠加）",
    optPresetDefaultTip: "场景模板（使用默认提示词，可多选叠加）",
    optPresetTitle: "场景模板",
    optPresetCount: "已选 {count}",
    optPresetCustom: "已自定义",
    optPresetCustomHint: "默认使用 Studio 中保存的自定义提示词，可临时叠加下方的场景。",
    optPresetDefault: "通用默认",
    optPresetDefaultHint: "未选场景时使用默认提示词。可同时选择多个场景。",
    optPresetClear: "清空叠加",
    optPresetReset: "恢复默认",
    optPresetCustomCombine: "可临时叠加",
    optPresetCombine: "可多选叠加",
    optPresetModelTip: "在 Studio「客户端配置」中切换优化模型与自定义指令",
    optPresetRun: "立即优化",

    strategyFailover: "故障转移",
    strategyResetFirst: "重置优先",
    strategySticky: "粘性会话",
    strategyRoundRobin: "负载均衡",
    strategyOfficialDirect: "官方直连",
    strategyGatewayRelay: "网关转发",
    routeWeeklyReset: "按周重置时间优先",
    routeSessionBinding: "沿用会话绑定",
    routeNewBinding: "新建会话绑定",
    routeModelScope: "按模型权限临时切号",
    routeHostAccount: "使用宿主当前账号",
    routeRelayOff: "未开轮换，直连宿主",
    routeSchedulingOff: "调度已关，直连宿主",
    routeSingleAccount: "单账号直连",
    routeKeepBackup: "沿用备用接力",
    routeRetryBackup: "异常重试，切换备用",
    routePrimaryRestored: "主账号恢复，已切回",
    routeUnbound: "轻量任务，不占绑定",
    routeParentBinding: "跟随主会话账号",
    routeLoadBalanced: "负载均衡轮询",
    routeRetryBalanced: "异常重试，负载均衡",
    routeCooldown: "全池冷却，启用保底",
    routeRecoveryProbe: "冷却恢复试探",
    routeCandidate: "按候选顺序分配",
    routeFailover: "主账号暂不可用，切至备用账号",
    routeHandledBy: "账号处理",
    routePoolRelay: "账号池接力",
    routeProvider: "已由网关转换并路由至服务商",
    routeRetried: "{reason}（已重试 {count} 次）"
  };

  HUD_I18N["zh-TW"] = {
    newChat: "新對話",
    syncing: "同步中",
    sourceGatewayLive: "閘道即時",
    sourceLiveSync: "即時同步",
    sourceLocalEstimate: "本機估算",
    sourceLocalHistory: "本機紀錄",
    sourceStreaming: "產生中",
    idle: "閒置中",
    idleFrom: "閒置中 · 來源 {src}",
    running: "執行中",
    runningFrom: "執行中 · 來源 {src}",
    runningFallback: "正在執行步驟",
    replying: "回覆中",
    octopusTyping: "準備做點什麼？",
    octopusWaiting: "等待回應…",
    octopusThinking: "思考中…",
    octopusDeepThink: "深入思考 · {sec} 秒",
    octopusIdea: "有了，開工！",
    octopusReplying: "輸出中…",
    octopusReplySpeed: "輸出中 · {tps}",
    octopusReplyTurbo: "高速輸出 · {tps}",
    octopusWaitConfirm: "等你確認！",
    octopusCompacting: "整理記憶中…",
    octopusSwitching: "換個帳號重試…",
    octopusSwitched: "已換帳號，繼續跑…",
    octopusToolFallback: "呼叫工具",
    octopusWorking: "執行中…",
    octopusRetrying: "重試中…",
    octopusErrQuota: "額度用完了",
    octopusErrRate: "請求受限 (429)",
    octopusErrCtx: "上下文滿了",
    octopusErrAuth: "驗證失效",
    octopusErrBusy: "上游忙碌中",
    octopusErrNet: "網路斷線了",
    octopusErrGeneric: "出錯了",
    octopusSubagentSingle: "1 個子代理",
    octopusSubagentRunning: "1 個子代理執行中",
    octopusSubagentParallel: "{count} 個子代理並行",
    octopusSubagentBadge: "+{count} 子代理",
    inProgressTitle: "{label}（進行中）",
    currentSession: "目前對話",
    contextSafeSuffix: " （已保留上一輪有效上下文）",
    alertContextOverflow: "上下文超出上限",
    alertQuotaExhausted: "額度耗盡",
    alertRateLimited: "請求受限 (429)",
    alertAuthError: "驗證失敗",
    alertServiceUnavailable: "上游忙碌中",
    alertNetworkError: "網路中斷",
    alertCanceled: "已取消",
    alertRetrying: "重試中",
    alertError: "最近錯誤",
    ctxTitle: "上下文",
    ctxUsedPct: "已用 {pct}",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "剩餘",
    ctxDimSystem: "系統提示",
    ctxDimTools: "工具",
    ctxDimMcp: "MCP",
    ctxDimSkills: "技能",
    ctxDimMessages: "對話",
    ctxDimUser: "使用者",
    ctxDimAssistant: "助理",
    ctxDimThinking: "思考",
    ctxDimSummaries: "摘要",
    ctxDimAttachments: "附件",
    ctxCompactTip: "壓縮門檻 {val}",
    ctxAttachments: "{count} 個 ({tok})",
    ctxInputLevel: "輸入量",
    ctxUncachedInput: "未快取輸入",
    ctxCacheHit: "快取命中",
    ctxTurnOutput: "本輪輸出",
    ctxTurns: "對話輪數",
    ctxCompactLimit: "壓縮門檻",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "每週額度",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "週",
    usageFullWindow: "全額可用",
    usageExhaustedPrefix: "已用完 · ",
    usageResetTodayAt: "今天 {time}",
    usageActivePool: "目前",
    quotaPopTitle: "帳號額度",
    quotaPopFoot: "各池獨立計額",
    quotaJumpDispatch: "調度與用量 ›",
    quotaClickTip: "查看各池餘額與重設時間",
    usageResetsIn: "{time}後重設",
    usageResetsSoon: "即將重設",
    usageRelayedTip: "目前使用 {acc}",
    usageDurDayHour: "{d} 天 {h} 小時",
    usageDurDay: "{d} 天",
    usageDurHourMin: "{h} 小時 {m} 分",
    usageDurHour: "{h} 小時",
    usageDurMin: "{m} 分",
    turnShort: "{count} 輪",
    foldExpandTitle: "展開頂端列",
    foldCollapseTitle: "收合頂端列",
    foldTitle: "對話概覽",
    foldClickExpand: "展開",
    foldIO: "輸入 / 輸出",
    foldCache: "快取命中",
    foldUsageCost: "用量 / 費用",
    topFoldTitle: "收合頂端列",
    privacyEnableTitle: "隱藏電子郵件（一鍵隱私）",
    privacyDisableTitle: "隱私模式已開啟，點選顯示完整電子郵件",
    dispatchAndUsage: "調度與用量",
    routeModelLabel: "呼叫模型",
    routeUpstream: "實際傳送至",
    routeResponse: "實際回應模型",
    routeUnknown: "未記錄",
    routeNotReported: "上游未回報",
    routeInternalModel: "內部識別碼",
    relayAccountTip: "主機 {host} ⇄ 實際 {acc}",
    availableQuotaTip: "可用額度 {val}",
    totalUsage: "總用量",
    totalCost: "累計費用",
    turnCost: "本輪 {val}",
    turnUsage: "本輪 {val}",
    sessionCost: "對話累計 {val}",
    tokenBreakdown: "Token 明細",
    colTurn: "本輪",
    colSession: "對話累計",
    kvUsage: "用量",
    kvCost: "費用",
    kvInput: "輸入",
    kvOutput: "輸出",
    kvCache: "快取",
    kvTtft: "TTFT",
    kvDur: "耗時",
    kvSpeed: "速率",
    statTtft: "首字",
    statDur: "耗時",
    statSpeed: "速率",
    statAvg: "平均",
    sessionAverages: "目前對話平均值",
    topCtxTitle: "上下文用量，點選查看明細",
    subagentHead: "子代理",
    subagentFoot: "子代理合計",
    subagentRunning: "子代理執行中",
    subagentParallel: "{count} 個代理並行",
    subagentLiveTitle: "{label}（等待子代理回傳）",
    subagentPill: "{count} 子代理",
    subagentTriggerTitle: "{count} 個子代理執行中，點選展開",
    subagentActiveBadge: "{count} 個執行中",
    subagentDefaultName: "子代理",
    subagentStandbyDone: "待命 / 已完成",
    subagentPolicyGlobalDefault: "全域預設",
    subagentPolicyGlobalInherit: "跟隨主對話",
    subagentPolicyGlobalCustom: "全域指定",
    subagentPolicyRoleRule: "角色規則",
    subagentTokenCount: "{count} Tokens",
    subagentUsageTip: "子代理累計使用 {val} Tokens",
    subagentCostTip: "子代理累計費用 {val}",
    liveElapsed: "已耗時 {val}",
    inTitleFmt: "未快取 {uncached} · 快取讀取 {cr} · 快取寫入 {cw}",
    uncachedNote: "未快取 {val}",
    outThinking: "含思考 {val}",
    thinkNote: "思考 {val}",
    cacheHitShort: "命中 {cr}",
    cacheWriteSuffix: " / 寫入 {cw}",
    cacheWriteLabel: "寫 {val}",
    cacheWriteNote: "寫入 {val}",
    cacheHitPctNote: "命中 {pct}%",
    cacheHitPctWriteNote: "命中 {pct}% · 寫 {cw}",
    cacheWriteOnlyNote: "寫入",
    cacheHitRateSuffix: " · 命中率 {pct}%",
    turnCacheWriteTip: "本輪快取寫入 {val}",
    sessCacheWriteTip: "對話累計快取寫入 {val}",
    ttftAvgTip: "目前對話平均首字延遲 {val}",
    ttftTip: "首字延遲 {val}",
    sessAvgTtftTip: "對話平均首字延遲 {val}",
    tpsAvgTip: "本輪尚無資料，使用對話輸出速率 {val} tok/s",
    tpsTip: "輸出速率 {val} tok/s",
    tpsEstTip: "首個區塊後的傳送速率估算 ≈{val} tok/s",
    tpsWindowSuffix: " · 取樣 {win}",
    tpsE2eSuffix: " · 全程有效速率 {e2e} tok/s",
    sessAvgTpsTip: "對話輸出速率中位數 {val} tok/s",
    sessP50BothTip: "對話輸出速率 P50 · 實測 {exact} tok/s ({en}) · 估算 ≈{est} tok/s ({esn})",
    sessP50ExactTip: "對話輸出速率 P50 {val} tok/s（實測 {n} 筆）",
    sessP50EstTip: "對話輸出速率 P50 ≈{val} tok/s（估算 {n} 筆）",
    durAvgSuffix: " （對話平均）",
    durAvgTip: "目前對話平均耗時 {val}",
    durTip: "總耗時 {val}",
    sessAvgDurTip: "對話平均耗時 {val}",
    usageSessTip: "本對話累計 {val} Tokens",
    usageTurnTip: "本輪即時 Tokens",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}，共{reqsText}",
    steps: "{count} 輪對話",
    reqs: "呼叫模型 {count} 次",
    reqsShort: "{count} 次呼叫",
    stepsOnlyTitle: "本對話共 {count} 輪",
    reqsOnlyTitle: "本對話共呼叫模型 {count} 次",
    optDefaultMode: "預設輕量模型",
    optLoading: "最佳化中 · 點選停止",
    optSuccess: "提示詞已最佳化",
    optError: "最佳化失敗，點選重試",
    optIdle: "最佳化提示詞",
    optAriaWithModel: "{title}（{model}）",
    optStopped: "已停止最佳化",
    optEmptyInput: "請先輸入要最佳化的內容",
    optEmptyResult: "未取得有效的最佳化結果",
    optInputCleared: "輸入已清空，略過回填",
    optInputChanged: "內容已變更，保留目前輸入",
    optCopiedFallback: "無法自動填入，結果已複製",
    optWriteFailed: "無法自動填入，請重試",
    optAlreadyClear: "提示詞已經很清楚，無須修改",
    optDone: "提示詞已最佳化",
    optUndoAction: "還原",
    optRestored: "已還原原始草稿",
    optRestoreChanged: "內容已變更，保留目前輸入",
    optRestoreFailed: "無法還原原始草稿",
    optFailed: "提示詞最佳化失敗",
    optTimeout: "最佳化逾時（60 秒），請檢查 Studio 連線後重試。",
    optInputTooLong: "提示詞過長（上限 24,000 字元 / 32KB），請縮短後重試。",
    errHudUnmounted: "HUD 已卸載",
    errBridgeNotReady: "尚未連上 Studio Bridge",
    errBridgeTimeout: "Studio 後端請求逾時",
    errParseReply: "後端回應解析失敗：{err}",
    errRequestFailed: "Studio 請求失敗",
    poolUnit: "1 Pro = 100%",
    poolTitle: "帳號池額度",
    poolLabel: "{name}池",
    poolShortLabel: "{name}池",
    poolFullName: "{name} 帳號池",
    poolMembers: "可用 {count}",
    poolActiveBadge: "調度中",
    poolOffBadge: "已停用",
    poolReserve: "每個帳號預留 {n}%",
    poolOffFoot: "未扣預留 · 僅供參考",
    poolFootCombined: "1 Pro = 100% · 各池獨立計額",
    poolOff: "調度已關閉 · 僅供參考",
    poolMissing: "尚無額度資料",
    poolDetail: "點選查看帳號池明細",
    sbPoolTitle: "帳號池額度",
    sbHostTitle: "主機帳號",
    sbHostLabel: "主機",
    sbHostQuotaLabel: "額度",
    sbExpand: "展開側邊欄卡片",
    sbCollapse: "收合側邊欄卡片",
    sbLauncherText: "額度",
    sbLauncherShowTip: "顯示側邊欄額度卡片",
    sbLauncherHideTip: "隱藏側邊欄額度卡片",
    sbSettingsTitle: "設定側邊欄額度卡片",
    cfgTitleSidebar: "側欄額度卡片",
    cfgStateCollapse: "收合",
    cfgStateExpand: "展開",
    cfgVisibleOn: "顯示",
    cfgVisibleOff: "隱藏",
    cfgHideSidebar: "隱藏卡片",
    cfgContentLabel: "顯示內容",
    cfgItemPool: "帳號池",
    hostDisabled: "已停用",
    hostExcluded: "已排除",
    cfgItemHost: "主機帳號",
    cfgItemHostQuota: "主機額度",
    cfgFamilyLabel: "模型",
    cfgWindowLabel: "期間",
    cfgFollow: "自動",
    cfgBoth: "雙池",
    cfgWinBoth: "5h + 週",
    cfgMembers: "可用帳號",
    cfgSyncHint: "與 Studio 同步",
    cfgSaveFailed: "無法儲存顯示設定",
    fileRevealFinder: "在 Finder 中顯示",
    fileRevealExplorer: "在檔案總管中顯示",
    fileRevealManager: "在檔案管理員中顯示",
    fileOpen: "開啟",
    fileOpenProtected: "安全防護 · 請用{manager}開啟",
    fileOpenWith: "開啟方式",
    fileOpenWithLoading: "正在載入應用程式…",
    fileOpenWithEmpty: "無關聯應用程式",
    fileDefaultTag: "預設",
    fileCopy: "複製檔案",
    fileCopyAll: "複製訊息內全部檔案 ({count})",
    fileCopyPath: "複製路徑",
    fileCopyContent: "複製檔案內容",
    fileSaveAs: "另存新檔…",
    fileLoadingMeta: "檢查中…",
    fileNotFoundBadge: "找不到",
    fileNotFoundHint: "檔案已移動或不存在，仍可複製路徑。",
    fileShiftHint: "按 Shift+右鍵開啟系統選單",
    fileActionFailed: "檔案操作失敗",
    fileFinderName: "Finder",
    fileExplorerName: "檔案總管",
    fileManagerName: "檔案管理員",
    optPresetMinimal: "極簡直說",
    optPresetMinimalDesc: "一到三句說清重點",
    optPresetEngineering: "嚴謹開發",
    optPresetEngineeringDesc: "重用程式碼，減少修改",
    optPresetBugfix: "根因修復",
    optPresetBugfixDesc: "找出根因，不做權宜修補",
    optPresetReview: "唯讀審查",
    optPresetReviewDesc: "僅分析，不修改程式碼",
    optPresetUi: "UI 與互動",
    optPresetUiDesc: "版面、主題與螢幕適應",
    optPresetWriting: "平實表達",
    optPresetWritingDesc: "直說重點，避免套話",
    optPresetAria: "提示詞情境範本",
    optPresetTip: "情境範本（可複選組合）",
    optPresetActiveTip: "情境範本（已選 {count} 項）",
    optPresetCustomTip: "情境範本（使用 Studio 自訂提示詞，可暫時組合）",
    optPresetDefaultTip: "情境範本（使用預設提示詞，可複選組合）",
    optPresetTitle: "情境範本",
    optPresetCount: "已選 {count} 項",
    optPresetCustom: "已自訂",
    optPresetCustomHint: "目前使用 Studio 中儲存的自訂提示詞，可暫時組合下方情境。",
    optPresetDefault: "通用預設",
    optPresetDefaultHint: "未選取情境時會使用預設提示詞，可同時選取多個情境。",
    optPresetClear: "清除組合",
    optPresetReset: "恢復預設",
    optPresetCustomCombine: "可暫時組合",
    optPresetCombine: "可複選組合",
    optPresetModelTip: "在 Studio「用戶端設定」切換最佳化模型與自訂提示詞",
    optPresetRun: "立即最佳化",
    strategyFailover: "容錯移轉",
    strategyResetFirst: "重設優先",
    strategySticky: "對話綁定",
    strategyRoundRobin: "負載平衡",
    strategyOfficialDirect: "官方直連",
    strategyGatewayRelay: "閘道轉送",
    routeWeeklyReset: "週額度最早重設優先",
    routeSessionBinding: "沿用對話綁定",
    routeNewBinding: "建立新對話綁定",
    routeModelScope: "依模型權限暫時切換帳號",
    routeHostAccount: "使用主機目前帳號",
    routeRelayOff: "未啟用輪替，直連主機帳號",
    routeSchedulingOff: "調度已關閉，直連主機帳號",
    routeSingleAccount: "單一帳號直連",
    routeKeepBackup: "沿用備援接力",
    routeRetryBackup: "重試 · 切換備援",
    routePrimaryRestored: "主要帳號已恢復，已切回",
    routeUnbound: "輕量任務，不占用綁定",
    routeParentBinding: "跟隨主對話帳號",
    routeLoadBalanced: "負載平衡輪流調度",
    routeRetryBalanced: "重試 · 負載平衡",
    routeCooldown: "全池冷卻中，使用備援",
    routeRecoveryProbe: "冷卻恢復探測",
    routeCandidate: "依候選順序分配",
    routeFailover: "主要帳號暫時無法使用，切換至備援帳號",
    routeHandledBy: "由帳號處理",
    routePoolRelay: "帳號池接力",
    routeProvider: "已由閘道轉換並路由至服務供應商",
    routeRetried: "{reason}（已重試 {count} 次）",
  };

  HUD_I18N["en-US"] = {
    newChat: "New Chat",
    syncing: "Syncing",
    sourceGatewayLive: "Gateway Live",
    sourceLiveSync: "Live Sync",
    sourceLocalEstimate: "Local Estimate",
    sourceLocalHistory: "Local History",
    sourceStreaming: "Streaming",
    idle: "Idle",
    idleFrom: "Idle · {src}",
    running: "Running",
    runningFrom: "Running · {src}",
    runningFallback: "Session is executing a step",
    replying: "Replying",

    octopusTyping: "Got big plans?",
    octopusWaiting: "Waiting…",
    octopusThinking: "Thinking…",
    octopusDeepThink: "Deep thinking · {sec}s",
    octopusIdea: "Got it, on it!",
    octopusReplying: "Replying…",
    octopusReplySpeed: "Replying · {tps}",
    octopusReplyTurbo: "Turbo · {tps}",
    octopusWaitConfirm: "Confirm needed!",
    octopusCompacting: "Compacting memory…",
    octopusSwitching: "Switching account…",
    octopusSwitched: "Switched account…",
    octopusToolFallback: "Tool Call",
    octopusWorking: "Working…",
    octopusRetrying: "Retrying…",
    octopusErrQuota: "Quota exhausted",
    octopusErrRate: "Rate limited (429)",
    octopusErrCtx: "Context full",
    octopusErrAuth: "Auth failed",
    octopusErrBusy: "Upstream busy",
    octopusErrNet: "Network lost",
    octopusErrGeneric: "Request failed",
    octopusSubagentSingle: "1 subagent",
    octopusSubagentRunning: "1 subagent running",
    octopusSubagentParallel: "{count} subagents",
    octopusSubagentBadge: "+{count} agents",

    inProgressTitle: "{label} (in progress)",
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
    ctxCompactTip: "Compact threshold {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Input Level",
    ctxUncachedInput: "Uncached Input",
    ctxCacheHit: "Cache Hit",
    ctxTurnOutput: "Turn Output",
    ctxTurns: "Turns",
    ctxCompactLimit: "Compact Limit",

    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Weekly limit",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Wk",
    usageFullWindow: "Full",
    usageExhaustedPrefix: "Exhausted · ",
    usageResetTodayAt: "Today {time}",
    usageActivePool: "Active",
    quotaPopTitle: "Account Quota",
    quotaPopFoot: "Tracked per pool",
    quotaJumpDispatch: "Dispatch & usage ›",
    quotaClickTip: "Click for pools & resets",
    usageResetsIn: "Resets in {time}",
    usageResetsSoon: "Resets soon",
    usageRelayedTip: "Served by {acc}",
    usageDurDayHour: "{d}d {h}h",
    usageDurDay: "{d}d",
    usageDurHourMin: "{h}h {m}m",
    usageDurHour: "{h}h",
    usageDurMin: "{m}m",

    turnShort: "{count} turns",

    foldExpandTitle: "Expand top bar",
    foldCollapseTitle: "Collapse top bar",
    foldTitle: "Session Overview",
    foldClickExpand: "Expand",
    foldIO: "In / Out",
    foldCache: "Cache Hit",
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
    subagentPill: "{count} Subagents",
    subagentTriggerTitle: "View running subagents ({count})",
    subagentActiveBadge: "{count} Running",
    subagentDefaultName: "Subagent",
    subagentStandbyDone: "Standby / Done",
    subagentPolicyGlobalDefault: "Global Default",
    subagentPolicyGlobalInherit: "Inherit Main",
    subagentPolicyGlobalCustom: "Global Custom",
    subagentPolicyRoleRule: "Role Rule",
    subagentTokenCount: "{count} Tokens",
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
    steps: "{count} turns",
    reqs: "{count} model calls",
    reqsShort: "{count} calls",
    stepsOnlyTitle: "User turns in this conversation · {count}",
    reqsOnlyTitle: "Model calls in this conversation · {count}",

    optDefaultMode: "Default lightweight model",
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
    optCopiedFallback: "Could not auto-fill input. Polished prompt copied.",
    optWriteFailed: "Could not auto-fill input, please retry",
    optAlreadyClear: "Prompt is already clear",
    optDone: "Prompt polished",
    optUndoAction: "Undo",
    optRestored: "Original draft restored",
    optRestoreChanged: "Input changed, kept current text",
    optRestoreFailed: "Could not restore original draft",
    optFailed: "Prompt polish failed",
    optTimeout: "Prompt polish timed out (60s). Check your Studio connection and retry.",
    optInputTooLong: "Prompt too long (24,000 characters / 32KB max). Shorten it and retry.",

    errHudUnmounted: "HUD unmounted",
    errBridgeNotReady: "Studio Bridge not ready",
    errBridgeTimeout: "Studio backend request timed out",
    errParseReply: "Failed to parse backend response: {err}",
    errRequestFailed: "Studio request failed",

    poolUnit: "1 Pro = 100%",
    poolTitle: "Account pool quota",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "{name} account pool",
    poolMembers: "{count} available",
    poolActiveBadge: "Active",
    poolOffBadge: "Paused",
    poolReserve: "{n}% reserved / account",
    poolOffFoot: "Threshold not deducted · Reference only",
    poolFootCombined: "1 Pro = 100% · Per pool",
    poolOff: "Scheduling off · Reference only",
    poolMissing: "No quota data",
    poolDetail: "Click for pool details",

    sbPoolTitle: "Account Pool",
    sbHostTitle: "Host Account",
    sbHostLabel: "Host",
    sbHostQuotaLabel: "Quota",
    sbExpand: "Expand sidebar card",
    sbCollapse: "Collapse sidebar card",
    sbLauncherText: "Quota",
    sbLauncherShowTip: "Show sidebar quota card",
    sbLauncherHideTip: "Hide sidebar quota card",
    sbSettingsTitle: "Configure sidebar quota card",

    cfgTitleSidebar: "Sidebar Quota Card",
    cfgStateCollapse: "Compact",
    cfgStateExpand: "Expanded",
    cfgVisibleOn: "Show",
    cfgVisibleOff: "Hide",
    cfgHideSidebar: "Hide card",
    cfgContentLabel: "Show",
    cfgItemPool: "Pool",
    hostDisabled: "Disabled",
    hostExcluded: "Excluded",
    cfgItemHost: "Host",
    cfgItemHostQuota: "Host quota",
    cfgFamilyLabel: "Family",
    cfgWindowLabel: "Window",
    cfgFollow: "Auto",
    cfgBoth: "Both",
    cfgWinBoth: "5h + Wk",
    cfgMembers: "Count",
    cfgSyncHint: "Synced with Studio",
    cfgSaveFailed: "Could not save display settings",

    fileRevealFinder: "Reveal in Finder",
    fileRevealExplorer: "Show in File Explorer",
    fileRevealManager: "Show in File Manager",
    fileOpen: "Open",
    fileOpenProtected: "Protected · Open via {manager}",
    fileOpenWith: "Open With",
    fileOpenWithLoading: "Loading apps…",
    fileOpenWithEmpty: "No associated apps found",
    fileDefaultTag: "Default",
    fileCopy: "Copy File",
    fileCopyAll: "Copy All Files in Message ({count})",
    fileCopyPath: "Copy Path",
    fileCopyContent: "Copy File Content",
    fileSaveAs: "Save As…",
    fileLoadingMeta: "Checking…",
    fileNotFoundBadge: "Missing",
    fileNotFoundHint: "File not found. You can still copy its path.",
    fileShiftHint: "Shift+Right-Click for native menu",
    fileActionFailed: "File action failed",
    fileFinderName: "Finder",
    fileExplorerName: "Explorer",
    fileManagerName: "File Manager",

    optPresetMinimal: "Ultra Brief",
    optPresetMinimalDesc: "1-3 direct sentences",
    optPresetEngineering: "Scoped Dev",
    optPresetEngineeringDesc: "Reuse, no extra edits",
    optPresetBugfix: "Root-Cause Fix",
    optPresetBugfixDesc: "Root cause, no hacks",
    optPresetReview: "Read-Only Review",
    optPresetReviewDesc: "Audit without edits",
    optPresetUi: "UI & UX",
    optPresetUiDesc: "Layout & theme parity",
    optPresetWriting: "Plain Writing",
    optPresetWritingDesc: "Direct, plain wording",
    optPresetAria: "Prompt scene presets",
    optPresetTip: "Scene presets (combinable)",
    optPresetActiveTip: "Scene presets ({count} active)",
    optPresetCustomTip: "Scene presets (Studio custom active, combinable)",
    optPresetDefaultTip: "Scene presets (Default active, combinable)",
    optPresetTitle: "Scene Presets",
    optPresetCount: "{count} active",
    optPresetCustom: "Custom",
    optPresetCustomHint: "Your custom Studio prompt is active. Select scenes below to combine them.",
    optPresetDefault: "Default",
    optPresetDefaultHint: "The default prompt applies when no scenes are selected. You can combine multiple scenes.",
    optPresetClear: "Clear",
    optPresetReset: "Use Default",
    optPresetCustomCombine: "Combinable",
    optPresetCombine: "Combinable",
    optPresetModelTip: "Change model or custom prompt in Studio Client Config",
    optPresetRun: "Polish Now",

    strategyFailover: "Failover",
    strategyResetFirst: "Reset First",
    strategySticky: "Sticky Session",
    strategyRoundRobin: "Round Robin",
    strategyOfficialDirect: "Official Direct",
    strategyGatewayRelay: "Gateway Relay",
    routeWeeklyReset: "Earliest weekly reset",
    routeSessionBinding: "Session binding",
    routeNewBinding: "New session binding",
    routeModelScope: "Temp account for model scope",
    routeHostAccount: "Client active account",
    routeRelayOff: "Relay off · host",
    routeSchedulingOff: "Scheduling off · host",
    routeSingleAccount: "Single account",
    routeKeepBackup: "Keeping backup relay",
    routeRetryBackup: "Retry · next backup",
    routePrimaryRestored: "Primary restored",
    routeUnbound: "Lightweight · unbound",
    routeParentBinding: "Parent session binding",
    routeLoadBalanced: "Load balanced",
    routeRetryBalanced: "Retry · load balanced",
    routeCooldown: "All cooling · fallback",
    routeRecoveryProbe: "Recovery probe",
    routeCandidate: "Fallback candidate",
    routeFailover: "Failover · backup",
    routeHandledBy: "Handled by account",
    routePoolRelay: "Account pool relay",
    routeProvider: "Converted and routed via provider",
    routeRetried: "{reason} (retried {count} times)"
  };

  HUD_PLURALS["en-US"] = {
    turnShort: { one: "{count} turn" },
    subagentPill: { one: "{count} Subagent" },
    steps: { one: "{count} turn" },
    reqs: { one: "{count} model call" },
    reqsShort: { one: "{count} call" },
    routeRetried: { one: "{reason} (retried {count} time)" },
    octopusSubagentBadge: { one: "+{count} agent" },
    subagentTokenCount: { one: "{count} Token" },
  };

  HUD_I18N["ja"] = {
    newChat: "新しいチャット",
    syncing: "同期中",
    sourceGatewayLive: "ゲートウェイ同期",
    sourceLiveSync: "リアルタイム同期",
    sourceLocalEstimate: "ローカル推定",
    sourceLocalHistory: "ローカル履歴",
    sourceStreaming: "生成中",
    idle: "待機中",
    idleFrom: "待機中 · {src}",
    running: "実行中",
    runningFrom: "実行中 · {src}",
    runningFallback: "ステップを実行中",
    replying: "返信中",
    octopusTyping: "何を始めましょう？",
    octopusWaiting: "応答待ち…",
    octopusThinking: "思考中…",
    octopusDeepThink: "熟考中 · {sec}秒",
    octopusIdea: "ひらめきました！",
    octopusReplying: "出力中…",
    octopusReplySpeed: "出力中 · {tps}",
    octopusReplyTurbo: "高速出力 · {tps}",
    octopusWaitConfirm: "確認をお願いします！",
    octopusCompacting: "記憶を整理中…",
    octopusSwitching: "アカウント切替中…",
    octopusSwitched: "切り替えて続行中…",
    octopusToolFallback: "ツール呼び出し",
    octopusWorking: "実行中…",
    octopusRetrying: "再試行中…",
    octopusErrQuota: "クォータ切れ",
    octopusErrRate: "レート制限中 (429)",
    octopusErrCtx: "コンテキスト上限",
    octopusErrAuth: "認証切れ",
    octopusErrBusy: "上流が混雑中",
    octopusErrNet: "接続が切れました",
    octopusErrGeneric: "リクエスト失敗",
    octopusSubagentSingle: "サブエージェント1件",
    octopusSubagentRunning: "サブエージェント1件実行中",
    octopusSubagentParallel: "サブエージェント{count}件",
    octopusSubagentBadge: "+{count} サブ",
    inProgressTitle: "{label}（進行中）",
    currentSession: "現在のチャット",
    contextSafeSuffix: " （直前の有効なターンのコンテキストを保持）",
    alertContextOverflow: "コンテキスト上限",
    alertQuotaExhausted: "クォータ切れ",
    alertRateLimited: "レート制限 (429)",
    alertAuthError: "認証失敗",
    alertServiceUnavailable: "上流が混雑中",
    alertNetworkError: "通信エラー",
    alertCanceled: "キャンセル済み",
    alertRetrying: "再試行中",
    alertError: "最近のエラー",
    ctxTitle: "コンテキスト",
    ctxUsedPct: "{pct} 使用済み",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "残り",
    ctxDimSystem: "システム",
    ctxDimTools: "ツール",
    ctxDimMcp: "MCP",
    ctxDimSkills: "スキル",
    ctxDimMessages: "メッセージ",
    ctxDimUser: "ユーザー",
    ctxDimAssistant: "アシスタント",
    ctxDimThinking: "思考",
    ctxDimSummaries: "要約",
    ctxDimAttachments: "添付",
    ctxCompactTip: "圧縮しきい値 {val}",
    ctxAttachments: "{count}件 ({tok})",
    ctxInputLevel: "入力量",
    ctxUncachedInput: "未キャッシュ入力",
    ctxCacheHit: "キャッシュヒット",
    ctxTurnOutput: "今回の出力",
    ctxTurns: "ターン数",
    ctxCompactLimit: "圧縮しきい値",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "週間上限",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "週",
    usageFullWindow: "未使用",
    usageExhaustedPrefix: "残量なし · ",
    usageResetTodayAt: "今日 {time}",
    usageActivePool: "使用中",
    quotaPopTitle: "クォータ",
    quotaPopFoot: "プールごとに集計",
    quotaJumpDispatch: "ルーティングと使用量 ›",
    quotaClickTip: "各プールの残量とリセット時刻を表示",
    usageResetsIn: "{time}後にリセット",
    usageResetsSoon: "まもなくリセット",
    usageRelayedTip: "{acc} を使用中",
    usageDurDayHour: "{d}日 {h}時間",
    usageDurDay: "{d}日",
    usageDurHourMin: "{h}時間 {m}分",
    usageDurHour: "{h}時間",
    usageDurMin: "{m}分",
    turnShort: "{count}ターン",
    foldExpandTitle: "上部バーを展開",
    foldCollapseTitle: "上部バーを折りたたむ",
    foldTitle: "セッション概要",
    foldClickExpand: "展開",
    foldIO: "入力 / 出力",
    foldCache: "ヒット率",
    foldUsageCost: "使用量 / 費用",
    topFoldTitle: "上部バーを折りたたむ",
    privacyEnableTitle: "メールアドレスを非表示（プライバシー）",
    privacyDisableTitle: "プライバシー有効（クリックでメールアドレスを表示）",
    dispatchAndUsage: "ルーティングと使用量",
    routeModelLabel: "呼び出しモデル",
    routeUpstream: "送信先",
    routeResponse: "応答モデル",
    routeUnknown: "記録なし",
    routeNotReported: "上流からの報告なし",
    routeInternalModel: "内部識別子",
    relayAccountTip: "ホスト {host} ⇄ 使用先 {acc}",
    availableQuotaTip: "利用可能クォータ {val}",
    totalUsage: "総使用量",
    totalCost: "総費用",
    turnCost: "今回 {val}",
    turnUsage: "今回 {val}",
    sessionCost: "セッション累計 {val}",
    tokenBreakdown: "Token 内訳",
    colTurn: "今回",
    colSession: "セッション",
    kvUsage: "使用量",
    kvCost: "費用",
    kvInput: "入力",
    kvOutput: "出力",
    kvCache: "キャッシュ",
    kvTtft: "TTFT",
    kvDur: "時間",
    kvSpeed: "速度",
    statTtft: "TTFT",
    statDur: "時間",
    statSpeed: "速度",
    statAvg: "平均",
    sessionAverages: "現在のセッションの平均",
    topCtxTitle: "コンテキスト使用量（クリックで詳細）",
    subagentHead: "サブエージェント",
    subagentFoot: "サブエージェント合計",
    subagentRunning: "サブエージェント実行中",
    subagentParallel: "エージェント{count}件",
    subagentLiveTitle: "{label}（サブエージェントの結果待ち）",
    subagentPill: "サブ {count}件",
    subagentTriggerTitle: "実行中のサブエージェントを表示（{count}件）",
    subagentActiveBadge: "{count}件実行中",
    subagentDefaultName: "サブエージェント",
    subagentStandbyDone: "待機 / 完了",
    subagentPolicyGlobalDefault: "全体の既定",
    subagentPolicyGlobalInherit: "メインを継承",
    subagentPolicyGlobalCustom: "全体で指定",
    subagentPolicyRoleRule: "ロールルール",
    subagentTokenCount: "{count} Tokens",
    subagentUsageTip: "サブエージェントの使用量 {val} Tokens",
    subagentCostTip: "サブエージェントの費用 {val}",
    liveElapsed: "経過 {val}",
    inTitleFmt: "未キャッシュ {uncached} · キャッシュ読み取り {cr} · キャッシュ書き込み {cw}",
    uncachedNote: "未キャッシュ {val}",
    outThinking: "思考を含む {val}",
    thinkNote: "思考 {val}",
    cacheHitShort: "ヒット {cr}",
    cacheWriteSuffix: " / 書き込み {cw}",
    cacheWriteLabel: "W {val}",
    cacheWriteNote: "書き込み {val}",
    cacheHitPctNote: "ヒット {pct}%",
    cacheHitPctWriteNote: "ヒット {pct}% · W {cw}",
    cacheWriteOnlyNote: "書き込み",
    cacheHitRateSuffix: " · ヒット率 {pct}%",
    turnCacheWriteTip: "今回のキャッシュ書き込み {val}",
    sessCacheWriteTip: "セッションのキャッシュ書き込み {val}",
    ttftAvgTip: "現在のセッションの平均初回応答時間 {val}",
    ttftTip: "初回応答時間 {val}",
    sessAvgTtftTip: "セッションの平均初回応答時間 {val}",
    tpsAvgTip: "今回のデータがないためセッションの出力速度を使用 {val} tok/s",
    tpsTip: "出力速度 {val} tok/s",
    tpsEstTip: "最初のチャンク以降の推定配信速度 ≈{val} tok/s",
    tpsWindowSuffix: " · {win} ウィンドウ",
    tpsE2eSuffix: " · E2E実効速度 {e2e} tok/s",
    sessAvgTpsTip: "セッションの出力速度P50 {val} tok/s",
    sessP50BothTip: "セッションの出力速度P50 · 実測 {exact} tok/s ({en}) · 推定 ≈{est} tok/s ({esn})",
    sessP50ExactTip: "セッションの出力速度P50 {val} tok/s（実測{n}件）",
    sessP50EstTip: "セッションの出力速度P50 ≈{val} tok/s（推定{n}件）",
    durAvgSuffix: " （セッション平均）",
    durAvgTip: "現在のセッションの平均所要時間 {val}",
    durTip: "所要時間 {val}",
    sessAvgDurTip: "セッションの平均所要時間 {val}",
    usageSessTip: "セッション合計 {val} Tokens",
    usageTurnTip: "今回のリアルタイムTokens",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}、{reqsText}",
    steps: "{count}ターン",
    reqs: "モデル呼び出し{count}回",
    reqsShort: "{count}回呼び出し",
    stepsOnlyTitle: "この会話のユーザーターン数 · {count}",
    reqsOnlyTitle: "この会話のモデル呼び出し数 · {count}",
    optDefaultMode: "既定の軽量モデル",
    optLoading: "改善中 · クリックで停止",
    optSuccess: "プロンプトを改善しました",
    optError: "改善失敗 · クリックで再試行",
    optIdle: "プロンプトを改善",
    optAriaWithModel: "{title}（{model}）",
    optStopped: "改善を停止しました",
    optEmptyInput: "先にプロンプトを入力してください",
    optEmptyResult: "改善結果を取得できませんでした",
    optInputCleared: "入力が空のため反映しませんでした",
    optInputChanged: "変更された入力を保持しました",
    optCopiedFallback: "入力できず、結果をコピーしました",
    optWriteFailed: "入力できません。再試行してください",
    optAlreadyClear: "プロンプトはすでに明確です",
    optDone: "プロンプトを改善しました",
    optUndoAction: "元に戻す",
    optRestored: "元の下書きを復元しました",
    optRestoreChanged: "変更された入力を保持しました",
    optRestoreFailed: "下書きを復元できませんでした",
    optFailed: "プロンプトの改善に失敗しました",
    optTimeout: "タイムアウト（60秒）。Studio の接続を確認して再試行してください。",
    optInputTooLong: "長すぎます（上限24,000文字 / 32KB）。短くして再試行してください。",
    errHudUnmounted: "HUD はアンマウント済みです",
    errBridgeNotReady: "Studio Bridge は未接続です",
    errBridgeTimeout: "Studio が時間内に応答しませんでした",
    errParseReply: "応答を解析できませんでした: {err}",
    errRequestFailed: "Studio へのリクエストに失敗しました",
    poolUnit: "1 Pro = 100%",
    poolTitle: "プールのクォータ",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "{name} アカウントプール",
    poolMembers: "利用可 {count}",
    poolActiveBadge: "有効",
    poolOffBadge: "停止中",
    poolReserve: "各アカウントに{n}%を確保",
    poolOffFoot: "確保分は未控除 · 参考値",
    poolFootCombined: "1 Pro = 100% · プールごとに集計",
    poolOff: "ルーティング停止中 · 参考値",
    poolMissing: "クォータのデータなし",
    poolDetail: "クリックでプールの詳細を表示",
    sbPoolTitle: "プール",
    sbHostTitle: "ホストアカウント",
    sbHostLabel: "ホスト",
    sbHostQuotaLabel: "クォータ",
    sbExpand: "サイドバーのカードを展開",
    sbCollapse: "サイドバーのカードを折りたたむ",
    sbLauncherText: "クォータ",
    sbLauncherShowTip: "サイドバーのクォータカードを表示",
    sbLauncherHideTip: "サイドバーのクォータカードを非表示",
    sbSettingsTitle: "サイドバーのクォータカードを設定",
    cfgTitleSidebar: "クォータ表示",
    cfgStateCollapse: "コンパクト",
    cfgStateExpand: "展開",
    cfgVisibleOn: "表示",
    cfgVisibleOff: "非表示",
    cfgHideSidebar: "カードを非表示",
    cfgContentLabel: "表示内容",
    cfgItemPool: "プール",
    hostDisabled: "無効",
    hostExcluded: "対象外",
    cfgItemHost: "ホスト",
    cfgItemHostQuota: "ホスト枠",
    cfgFamilyLabel: "モデル",
    cfgWindowLabel: "期間",
    cfgFollow: "自動",
    cfgBoth: "両方",
    cfgWinBoth: "5h + 週",
    cfgMembers: "利用可能数",
    cfgSyncHint: "Studio と同期",
    cfgSaveFailed: "表示設定を保存できませんでした",
    fileRevealFinder: "Finder で表示",
    fileRevealExplorer: "エクスプローラーで表示",
    fileRevealManager: "ファイルマネージャーで表示",
    fileOpen: "開く",
    fileOpenProtected: "保護中 · {manager}で開く",
    fileOpenWith: "このアプリで開く",
    fileOpenWithLoading: "アプリを読み込み中…",
    fileOpenWithEmpty: "対応アプリなし",
    fileDefaultTag: "既定",
    fileCopy: "ファイルをコピー",
    fileCopyAll: "全ファイルをコピー ({count})",
    fileCopyPath: "パスをコピー",
    fileCopyContent: "ファイルの内容をコピー",
    fileSaveAs: "名前を付けて保存…",
    fileLoadingMeta: "確認中…",
    fileNotFoundBadge: "未検出",
    fileNotFoundHint: "ファイルが移動されたか、存在しません。パスはコピーできます。",
    fileShiftHint: "Shift+右クリックで標準メニューを表示",
    fileActionFailed: "ファイル操作に失敗しました",
    fileFinderName: "Finder",
    fileExplorerName: "エクスプローラー",
    fileManagerName: "ファイルマネージャー",
    optPresetMinimal: "簡潔に要点のみ",
    optPresetMinimalDesc: "1〜3文で端的に",
    optPresetEngineering: "範囲内で開発",
    optPresetEngineeringDesc: "再利用・最小限の変更",
    optPresetBugfix: "根本原因を修正",
    optPresetBugfixDesc: "場当たり的な修正なし",
    optPresetReview: "コードレビュー",
    optPresetReviewDesc: "コードは変更しない",
    optPresetUi: "UI と UX",
    optPresetUiDesc: "配置・配色・画面対応",
    optPresetWriting: "平易な文章",
    optPresetWritingDesc: "要点を直接、平易に",
    optPresetAria: "プロンプトのシーンプリセット",
    optPresetTip: "シーンプリセット（組み合わせ可能）",
    optPresetActiveTip: "シーンプリセット（{count}件選択中）",
    optPresetCustomTip: "シーンプリセット（Studio のカスタム設定を使用中、組み合わせ可能）",
    optPresetDefaultTip: "シーンプリセット（既定を使用中、組み合わせ可能）",
    optPresetTitle: "シーンプリセット",
    optPresetCount: "{count}件選択中",
    optPresetCustom: "カスタム",
    optPresetCustomHint: "Studio に保存したカスタムプロンプトを使用中です。下のシーンを組み合わせて適用できます。",
    optPresetDefault: "既定",
    optPresetDefaultHint: "シーン未選択時は既定のプロンプトを使います。複数のシーンを組み合わせられます。",
    optPresetClear: "クリア",
    optPresetReset: "既定に戻す",
    optPresetCustomCombine: "組み合わせ可",
    optPresetCombine: "組み合わせ可",
    optPresetModelTip: "Studio の「クライアント設定」でモデルやカスタムプロンプトを変更できます",
    optPresetRun: "今すぐ改善",
    strategyFailover: "自動切替",
    strategyResetFirst: "リセット順",
    strategySticky: "接続先固定",
    strategyRoundRobin: "負荷分散",
    strategyOfficialDirect: "公式直結",
    strategyGatewayRelay: "ゲートウェイ中継",
    routeWeeklyReset: "週次リセットが早い順",
    routeSessionBinding: "セッションの紐付けを継続",
    routeNewBinding: "新規セッションを紐付け",
    routeModelScope: "モデル権限に応じて一時的にアカウントを切り替え",
    routeHostAccount: "クライアントの現在のアカウントを使用",
    routeRelayOff: "中継無効 · ホストへ直接接続",
    routeSchedulingOff: "ルーティング無効 · ホストへ直接接続",
    routeSingleAccount: "単一アカウントで直接接続",
    routeKeepBackup: "バックアップ中継を継続",
    routeRetryBackup: "再試行 · 次のバックアップへ",
    routePrimaryRestored: "メインが復旧したため切り戻し",
    routeUnbound: "軽量タスク · 紐付けなし",
    routeParentBinding: "親セッションの紐付けを継承",
    routeLoadBalanced: "負荷分散で順次割り当て",
    routeRetryBalanced: "再試行 · 負荷分散",
    routeCooldown: "全候補クールダウン中 · フォールバック",
    routeRecoveryProbe: "クールダウン後の復旧確認",
    routeCandidate: "候補順に割り当て",
    routeFailover: "メインが利用不可のため、バックアップへ切り替え",
    routeHandledBy: "アカウントで処理",
    routePoolRelay: "アカウントプール中継",
    routeProvider: "ゲートウェイで変換し、プロバイダーへルーティング",
    routeRetried: "{reason}（{count}回再試行済み）",
  };

  HUD_I18N["ko"] = {
    newChat: "새 채팅",
    syncing: "동기화 중",
    sourceGatewayLive: "게이트웨이 동기화",
    sourceLiveSync: "실시간 동기화",
    sourceLocalEstimate: "로컬 추정",
    sourceLocalHistory: "로컬 기록",
    sourceStreaming: "생성 중",
    idle: "대기 중",
    idleFrom: "대기 중 · {src}",
    running: "실행 중",
    runningFrom: "실행 중 · {src}",
    runningFallback: "단계 실행 중",
    replying: "답변 중",
    octopusTyping: "멋진 계획이 있나요?",
    octopusWaiting: "응답 대기 중…",
    octopusThinking: "생각 중…",
    octopusDeepThink: "깊이 생각 중 · {sec}초",
    octopusIdea: "좋아요, 시작합니다!",
    octopusReplying: "출력 중…",
    octopusReplySpeed: "출력 중 · {tps}",
    octopusReplyTurbo: "고속 출력 · {tps}",
    octopusWaitConfirm: "확인해 주세요!",
    octopusCompacting: "기억 정리 중…",
    octopusSwitching: "계정 전환 중…",
    octopusSwitched: "전환 후 계속 실행…",
    octopusToolFallback: "도구 호출",
    octopusWorking: "실행 중…",
    octopusRetrying: "재시도 중…",
    octopusErrQuota: "할당량 소진",
    octopusErrRate: "요청 제한 중 (429)",
    octopusErrCtx: "컨텍스트 가득 참",
    octopusErrAuth: "인증 만료",
    octopusErrBusy: "상위 서비스 혼잡",
    octopusErrNet: "연결 끊김",
    octopusErrGeneric: "요청 실패",
    octopusSubagentSingle: "하위 에이전트 1개",
    octopusSubagentRunning: "하위 에이전트 1개 실행 중",
    octopusSubagentParallel: "하위 에이전트 {count}개",
    octopusSubagentBadge: "+{count} 에이전트",
    inProgressTitle: "{label} (진행 중)",
    currentSession: "현재 채팅",
    contextSafeSuffix: " (마지막 유효 턴의 컨텍스트 유지)",
    alertContextOverflow: "컨텍스트 한도 초과",
    alertQuotaExhausted: "할당량 소진",
    alertRateLimited: "요청 제한 (429)",
    alertAuthError: "인증 실패",
    alertServiceUnavailable: "상위 서비스 혼잡",
    alertNetworkError: "네트워크 오류",
    alertCanceled: "취소됨",
    alertRetrying: "재시도 중",
    alertError: "최근 오류",
    ctxTitle: "컨텍스트",
    ctxUsedPct: "{pct} 사용",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "남은 용량",
    ctxDimSystem: "시스템",
    ctxDimTools: "도구",
    ctxDimMcp: "MCP",
    ctxDimSkills: "스킬",
    ctxDimMessages: "메시지",
    ctxDimUser: "사용자",
    ctxDimAssistant: "어시스턴트",
    ctxDimThinking: "생각",
    ctxDimSummaries: "요약",
    ctxDimAttachments: "첨부 파일",
    ctxCompactTip: "압축 임계값 {val}",
    ctxAttachments: "{count}개 ({tok})",
    ctxInputLevel: "입력량",
    ctxUncachedInput: "캐시 미적용 입력",
    ctxCacheHit: "캐시 적중",
    ctxTurnOutput: "현재 턴 출력",
    ctxTurns: "턴 수",
    ctxCompactLimit: "압축 임계값",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "주간 할당량",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "주",
    usageFullWindow: "미사용",
    usageExhaustedPrefix: "소진 · ",
    usageResetTodayAt: "오늘 {time}",
    usageActivePool: "사용 중",
    quotaPopTitle: "계정 할당량",
    quotaPopFoot: "풀별 집계",
    quotaJumpDispatch: "라우팅 및 사용량 ›",
    quotaClickTip: "풀별 잔여량과 초기화 시간 보기",
    usageResetsIn: "{time} 후 초기화",
    usageResetsSoon: "곧 초기화",
    usageRelayedTip: "{acc} 사용 중",
    usageDurDayHour: "{d}일 {h}시간",
    usageDurDay: "{d}일",
    usageDurHourMin: "{h}시간 {m}분",
    usageDurHour: "{h}시간",
    usageDurMin: "{m}분",
    turnShort: "{count}턴",
    foldExpandTitle: "상단 바 펼치기",
    foldCollapseTitle: "상단 바 접기",
    foldTitle: "세션 개요",
    foldClickExpand: "펼치기",
    foldIO: "입력 / 출력",
    foldCache: "캐시 적중",
    foldUsageCost: "사용량 / 비용",
    topFoldTitle: "상단 바 접기",
    privacyEnableTitle: "이메일 숨기기 (개인정보 보호)",
    privacyDisableTitle: "개인정보 보호 켜짐 (클릭하여 이메일 표시)",
    dispatchAndUsage: "라우팅 및 사용량",
    routeModelLabel: "호출 모델",
    routeUpstream: "전송 대상",
    routeResponse: "응답 모델",
    routeUnknown: "기록 없음",
    routeNotReported: "상위 서비스 보고 없음",
    routeInternalModel: "내부 식별자",
    relayAccountTip: "호스트 {host} ⇄ 실제 사용 {acc}",
    availableQuotaTip: "사용 가능 할당량 {val}",
    totalUsage: "총사용량",
    totalCost: "총비용",
    turnCost: "현재 턴 {val}",
    turnUsage: "현재 턴 {val}",
    sessionCost: "세션 누계 {val}",
    tokenBreakdown: "Token 상세",
    colTurn: "현재 턴",
    colSession: "세션 누계",
    kvUsage: "사용량",
    kvCost: "비용",
    kvInput: "입력",
    kvOutput: "출력",
    kvCache: "캐시",
    kvTtft: "TTFT",
    kvDur: "시간",
    kvSpeed: "속도",
    statTtft: "첫 응답",
    statDur: "시간",
    statSpeed: "속도",
    statAvg: "평균",
    sessionAverages: "현재 세션 평균",
    topCtxTitle: "컨텍스트 사용량 (클릭하여 상세 보기)",
    subagentHead: "하위 에이전트",
    subagentFoot: "하위 에이전트 합계",
    subagentRunning: "하위 에이전트 실행 중",
    subagentParallel: "에이전트 {count}개",
    subagentLiveTitle: "{label} (하위 에이전트 결과 대기 중)",
    subagentPill: "에이전트 {count}개",
    subagentTriggerTitle: "실행 중인 하위 에이전트 보기 ({count}개)",
    subagentActiveBadge: "{count}개 실행 중",
    subagentDefaultName: "하위 에이전트",
    subagentStandbyDone: "대기 / 완료",
    subagentPolicyGlobalDefault: "전역 기본값",
    subagentPolicyGlobalInherit: "메인 설정 상속",
    subagentPolicyGlobalCustom: "전역 지정",
    subagentPolicyRoleRule: "역할 규칙",
    subagentTokenCount: "{count} Tokens",
    subagentUsageTip: "하위 에이전트 사용량 {val} Tokens",
    subagentCostTip: "하위 에이전트 비용 {val}",
    liveElapsed: "경과 {val}",
    inTitleFmt: "캐시 미적용 {uncached} · 캐시 읽기 {cr} · 캐시 쓰기 {cw}",
    uncachedNote: "캐시 미적용 {val}",
    outThinking: "생각 포함 {val}",
    thinkNote: "생각 {val}",
    cacheHitShort: "적중 {cr}",
    cacheWriteSuffix: " / 쓰기 {cw}",
    cacheWriteLabel: "W {val}",
    cacheWriteNote: "쓰기 {val}",
    cacheHitPctNote: "적중 {pct}%",
    cacheHitPctWriteNote: "적중 {pct}% · W {cw}",
    cacheWriteOnlyNote: "쓰기",
    cacheHitRateSuffix: " · 적중률 {pct}%",
    turnCacheWriteTip: "현재 턴 캐시 쓰기 {val}",
    sessCacheWriteTip: "세션 캐시 쓰기 {val}",
    ttftAvgTip: "현재 세션 평균 첫 응답 지연 {val}",
    ttftTip: "첫 응답 지연 {val}",
    sessAvgTtftTip: "세션 평균 첫 응답 지연 {val}",
    tpsAvgTip: "현재 턴 데이터가 없어 세션 출력 속도를 사용합니다: {val} tok/s",
    tpsTip: "출력 속도 {val} tok/s",
    tpsEstTip: "첫 청크 이후 추정 전송 속도 ≈{val} tok/s",
    tpsWindowSuffix: " · {win} 구간",
    tpsE2eSuffix: " · E2E 유효 속도 {e2e} tok/s",
    sessAvgTpsTip: "세션 출력 속도 P50 {val} tok/s",
    sessP50BothTip: "세션 출력 속도 P50 · 실측 {exact} tok/s ({en}) · 추정 ≈{est} tok/s ({esn})",
    sessP50ExactTip: "세션 출력 속도 P50 {val} tok/s (실측 {n}건)",
    sessP50EstTip: "세션 출력 속도 P50 ≈{val} tok/s (추정 {n}건)",
    durAvgSuffix: " (세션 평균)",
    durAvgTip: "현재 세션 평균 소요 시간 {val}",
    durTip: "소요 시간 {val}",
    sessAvgDurTip: "세션 평균 소요 시간 {val}",
    usageSessTip: "세션 합계 {val} Tokens",
    usageTurnTip: "현재 턴 실시간 Tokens",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count}턴",
    reqs: "모델 호출 {count}회",
    reqsShort: "{count}회 호출",
    stepsOnlyTitle: "이 대화의 사용자 턴 수 · {count}",
    reqsOnlyTitle: "이 대화의 모델 호출 수 · {count}",
    optDefaultMode: "기본 경량 모델",
    optLoading: "개선 중 · 클릭하여 중지",
    optSuccess: "프롬프트를 개선했습니다",
    optError: "개선 실패 · 클릭하여 재시도",
    optIdle: "프롬프트 개선",
    optAriaWithModel: "{title} ({model})",
    optStopped: "개선을 중지했습니다",
    optEmptyInput: "먼저 프롬프트를 입력해 주세요",
    optEmptyResult: "개선 결과를 받지 못했습니다",
    optInputCleared: "입력란이 비어 반영하지 않았습니다",
    optInputChanged: "변경한 입력을 유지했습니다",
    optCopiedFallback: "자동 입력 실패, 결과를 복사했습니다",
    optWriteFailed: "자동 입력 실패. 다시 시도해 주세요",
    optAlreadyClear: "프롬프트가 이미 명확합니다",
    optDone: "프롬프트를 개선했습니다",
    optUndoAction: "실행 취소",
    optRestored: "원본 초안을 복원했습니다",
    optRestoreChanged: "변경한 입력을 유지했습니다",
    optRestoreFailed: "원본 초안을 복원하지 못했습니다",
    optFailed: "프롬프트 개선에 실패했습니다",
    optTimeout: "시간 초과(60초). Studio 연결을 확인하고 다시 시도해 주세요.",
    optInputTooLong: "프롬프트가 너무 깁니다(최대 24,000자 / 32KB). 줄인 후 다시 시도해 주세요.",
    errHudUnmounted: "HUD가 마운트 해제되었습니다",
    errBridgeNotReady: "Studio Bridge가 연결되지 않았습니다",
    errBridgeTimeout: "Studio 요청 시간이 초과되었습니다",
    errParseReply: "응답 분석 실패: {err}",
    errRequestFailed: "Studio 요청에 실패했습니다",
    poolUnit: "1 Pro = 100%",
    poolTitle: "계정 풀 할당량",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "{name} 계정 풀",
    poolMembers: "가용 {count}개",
    poolActiveBadge: "활성",
    poolOffBadge: "중지됨",
    poolReserve: "계정당 {n}% 확보",
    poolOffFoot: "예비분 미차감 · 참고용",
    poolFootCombined: "1 Pro = 100% · 풀별 집계",
    poolOff: "라우팅 중지됨 · 참고용",
    poolMissing: "할당량 데이터 없음",
    poolDetail: "클릭하여 풀 상세 보기",
    sbPoolTitle: "계정 풀",
    sbHostTitle: "호스트 계정",
    sbHostLabel: "호스트",
    sbHostQuotaLabel: "할당량",
    sbExpand: "사이드바 카드 펼치기",
    sbCollapse: "사이드바 카드 접기",
    sbLauncherText: "할당량",
    sbLauncherShowTip: "사이드바 할당량 카드 표시",
    sbLauncherHideTip: "사이드바 할당량 카드 숨기기",
    sbSettingsTitle: "사이드바 할당량 카드 설정",
    cfgTitleSidebar: "할당량 카드",
    cfgStateCollapse: "접힘",
    cfgStateExpand: "펼침",
    cfgVisibleOn: "표시",
    cfgVisibleOff: "숨기기",
    cfgHideSidebar: "카드 숨기기",
    cfgContentLabel: "표시 내용",
    cfgItemPool: "계정 풀",
    hostDisabled: "비활성",
    hostExcluded: "제외됨",
    cfgItemHost: "호스트",
    cfgItemHostQuota: "호스트 한도",
    cfgFamilyLabel: "모델",
    cfgWindowLabel: "기간",
    cfgFollow: "자동",
    cfgBoth: "둘 다",
    cfgWinBoth: "5h + 주",
    cfgMembers: "가용 계정",
    cfgSyncHint: "Studio와 동기화",
    cfgSaveFailed: "표시 설정을 저장하지 못했습니다",
    fileRevealFinder: "Finder에서 보기",
    fileRevealExplorer: "파일 탐색기에서 보기",
    fileRevealManager: "파일 관리자에서 보기",
    fileOpen: "열기",
    fileOpenProtected: "보호됨 · {manager}에서 열기",
    fileOpenWith: "연결 프로그램",
    fileOpenWithLoading: "앱 불러오는 중…",
    fileOpenWithEmpty: "연결 앱 없음",
    fileDefaultTag: "기본값",
    fileCopy: "파일 복사",
    fileCopyAll: "메시지 파일 모두 복사 ({count})",
    fileCopyPath: "경로 복사",
    fileCopyContent: "파일 내용 복사",
    fileSaveAs: "다른 이름으로 저장…",
    fileLoadingMeta: "확인 중…",
    fileNotFoundBadge: "없음",
    fileNotFoundHint: "파일이 이동되었거나 존재하지 않습니다. 경로는 복사할 수 있습니다.",
    fileShiftHint: "Shift+우클릭으로 기본 메뉴 열기",
    fileActionFailed: "파일 작업에 실패했습니다",
    fileFinderName: "Finder",
    fileExplorerName: "파일 탐색기",
    fileManagerName: "파일 관리자",
    optPresetMinimal: "핵심만 간결하게",
    optPresetMinimalDesc: "1~3문장으로 명확하게",
    optPresetEngineering: "범위 내 개발",
    optPresetEngineeringDesc: "코드 재사용, 최소 수정",
    optPresetBugfix: "근본 원인 수정",
    optPresetBugfixDesc: "임시방편 없이 해결",
    optPresetReview: "읽기 전용 검토",
    optPresetReviewDesc: "수정 없이 분석",
    optPresetUi: "UI 및 UX",
    optPresetUiDesc: "레이아웃·테마·화면 대응",
    optPresetWriting: "담백한 글쓰기",
    optPresetWritingDesc: "직접적이고 쉬운 표현",
    optPresetAria: "프롬프트 상황 프리셋",
    optPresetTip: "상황 프리셋 (조합 가능)",
    optPresetActiveTip: "상황 프리셋 ({count}개 선택됨)",
    optPresetCustomTip: "상황 프리셋 (Studio 사용자 지정 적용 중, 조합 가능)",
    optPresetDefaultTip: "상황 프리셋 (기본값 적용 중, 조합 가능)",
    optPresetTitle: "상황 프리셋",
    optPresetCount: "{count}개 선택됨",
    optPresetCustom: "사용자 지정",
    optPresetCustomHint: "Studio에 저장한 사용자 지정 프롬프트를 사용 중입니다. 아래 상황을 조합하여 적용할 수 있습니다.",
    optPresetDefault: "기본값",
    optPresetDefaultHint: "선택한 상황이 없으면 기본 프롬프트를 사용합니다. 여러 상황을 함께 선택할 수 있습니다.",
    optPresetClear: "선택 해제",
    optPresetReset: "기본값 복원",
    optPresetCustomCombine: "조합 가능",
    optPresetCombine: "조합 가능",
    optPresetModelTip: "Studio의 클라이언트 설정에서 개선 모델과 사용자 지정 프롬프트를 변경합니다",
    optPresetRun: "지금 개선",
    strategyFailover: "장애 조치",
    strategyResetFirst: "초기화 우선",
    strategySticky: "세션 고정",
    strategyRoundRobin: "부하 분산",
    strategyOfficialDirect: "공식 직접 연결",
    strategyGatewayRelay: "게이트웨이 중계",
    routeWeeklyReset: "주간 초기화가 빠른 순",
    routeSessionBinding: "세션 연결 유지",
    routeNewBinding: "새 세션 연결",
    routeModelScope: "모델 권한에 따라 임시 계정 전환",
    routeHostAccount: "클라이언트의 현재 계정 사용",
    routeRelayOff: "중계 꺼짐 · 호스트 직접 연결",
    routeSchedulingOff: "라우팅 꺼짐 · 호스트 직접 연결",
    routeSingleAccount: "단일 계정 직접 연결",
    routeKeepBackup: "백업 중계 유지",
    routeRetryBackup: "재시도 · 다음 백업으로 전환",
    routePrimaryRestored: "주 계정 복구 후 복귀",
    routeUnbound: "경량 작업 · 연결 없음",
    routeParentBinding: "상위 세션 연결 따름",
    routeLoadBalanced: "부하 분산 순환 할당",
    routeRetryBalanced: "재시도 · 부하 분산",
    routeCooldown: "모든 계정 쿨다운 중 · 대체 경로",
    routeRecoveryProbe: "쿨다운 복구 확인",
    routeCandidate: "후보 순서대로 할당",
    routeFailover: "주 계정 사용 불가로 백업 계정 전환",
    routeHandledBy: "계정에서 처리",
    routePoolRelay: "계정 풀 중계",
    routeProvider: "게이트웨이에서 변환 후 제공업체로 라우팅",
    routeRetried: "{reason} ({count}회 재시도함)",
  };

  HUD_I18N["es"] = {
    newChat: "Nuevo chat",
    syncing: "Sincronizando",
    sourceGatewayLive: "Pasarela en vivo",
    sourceLiveSync: "Sincronización en vivo",
    sourceLocalEstimate: "Estimación local",
    sourceLocalHistory: "Historial local",
    sourceStreaming: "Generando",
    idle: "En espera",
    idleFrom: "En espera · {src}",
    running: "En ejecución",
    runningFrom: "En ejecución · {src}",
    runningFallback: "Ejecutando un paso",
    replying: "Respondiendo",
    octopusTyping: "¿Qué gran plan tienes?",
    octopusWaiting: "Esperando respuesta…",
    octopusThinking: "Pensando…",
    octopusDeepThink: "Pensando a fondo · {sec}s",
    octopusIdea: "¡Lo tengo, manos a la obra!",
    octopusReplying: "Respondiendo…",
    octopusReplySpeed: "Respondiendo · {tps}",
    octopusReplyTurbo: "A toda velocidad · {tps}",
    octopusWaitConfirm: "¡Falta tu confirmación!",
    octopusCompacting: "Ordenando la memoria…",
    octopusSwitching: "Cambiando de cuenta…",
    octopusSwitched: "Cuenta cambiada, sigo…",
    octopusToolFallback: "Uso de herramienta",
    octopusWorking: "Trabajando…",
    octopusRetrying: "Reintentando…",
    octopusErrQuota: "Cuota agotada",
    octopusErrRate: "Límite de solicitudes (429)",
    octopusErrCtx: "Contexto lleno",
    octopusErrAuth: "Falló la autenticación",
    octopusErrBusy: "Servicio de origen ocupado",
    octopusErrNet: "Se perdió la conexión",
    octopusErrGeneric: "Falló la solicitud",
    octopusSubagentSingle: "1 subagente",
    octopusSubagentRunning: "1 subagente en ejecución",
    octopusSubagentParallel: "{count} subagentes",
    octopusSubagentBadge: "+{count} agentes",
    inProgressTitle: "{label} (en curso)",
    currentSession: "Chat actual",
    contextSafeSuffix: " (contexto conservado del último turno válido)",
    alertContextOverflow: "Límite de contexto",
    alertQuotaExhausted: "Cuota agotada",
    alertRateLimited: "Límite de solicitudes (429)",
    alertAuthError: "Error de autenticación",
    alertServiceUnavailable: "Origen ocupado",
    alertNetworkError: "Error de red",
    alertCanceled: "Cancelado",
    alertRetrying: "Reintentando",
    alertError: "Error reciente",
    ctxTitle: "Contexto",
    ctxUsedPct: "{pct} usado",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "Libre",
    ctxDimSystem: "Sistema",
    ctxDimTools: "Herramientas",
    ctxDimMcp: "MCP",
    ctxDimSkills: "Habilidades",
    ctxDimMessages: "Mensajes",
    ctxDimUser: "Usuario",
    ctxDimAssistant: "Asistente",
    ctxDimThinking: "Razonamiento",
    ctxDimSummaries: "Resúmenes",
    ctxDimAttachments: "Adjuntos",
    ctxCompactTip: "Umbral de compresión {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Entrada total",
    ctxUncachedInput: "Entrada sin caché",
    ctxCacheHit: "Acierto de caché",
    ctxTurnOutput: "Salida del turno",
    ctxTurns: "Turnos",
    ctxCompactLimit: "Umbral de compresión",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Cuota semanal",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Sem.",
    usageFullWindow: "Cuota completa",
    usageExhaustedPrefix: "Agotada · ",
    usageResetTodayAt: "Hoy {time}",
    usageActivePool: "En uso",
    quotaPopTitle: "Cuota de la cuenta",
    quotaPopFoot: "Cada grupo se calcula aparte",
    quotaJumpDispatch: "Enrutamiento y uso ›",
    quotaClickTip: "Ver cuotas y reinicios por grupo",
    usageResetsIn: "Se restablece en {time}",
    usageResetsSoon: "Se restablece pronto",
    usageRelayedTip: "En uso: {acc}",
    usageDurDayHour: "{d}d {h}h",
    usageDurDay: "{d}d",
    usageDurHourMin: "{h}h {m}min",
    usageDurHour: "{h}h",
    usageDurMin: "{m}min",
    turnShort: "{count} turnos",
    foldExpandTitle: "Expandir barra superior",
    foldCollapseTitle: "Contraer barra superior",
    foldTitle: "Resumen de sesión",
    foldClickExpand: "Expandir",
    foldIO: "Entrada / Salida",
    foldCache: "Acierto de caché",
    foldUsageCost: "Uso / Costo",
    topFoldTitle: "Contraer barra superior",
    privacyEnableTitle: "Ocultar correo (privacidad)",
    privacyDisableTitle: "Privacidad activa (clic para mostrar el correo)",
    dispatchAndUsage: "Enrutamiento y uso",
    routeModelLabel: "Modelo solicitado",
    routeUpstream: "Destino real",
    routeResponse: "Modelo de respuesta",
    routeUnknown: "Sin registro",
    routeNotReported: "El origen no lo informó",
    routeInternalModel: "Identificador interno",
    relayAccountTip: "Cliente {host} ⇄ En uso {acc}",
    availableQuotaTip: "Cuota disponible {val}",
    totalUsage: "Uso total",
    totalCost: "Costo total",
    turnCost: "Turno {val}",
    turnUsage: "Turno {val}",
    sessionCost: "Sesión {val}",
    tokenBreakdown: "Tokens",
    colTurn: "Turno",
    colSession: "Sesión",
    kvUsage: "Uso",
    kvCost: "Costo",
    kvInput: "Entrada",
    kvOutput: "Salida",
    kvCache: "Caché",
    kvTtft: "TTFT",
    kvDur: "Tiempo",
    kvSpeed: "Velocidad",
    statTtft: "TTFT",
    statDur: "Tiempo",
    statSpeed: "Velocidad",
    statAvg: "Media",
    sessionAverages: "Medias de la sesión actual",
    topCtxTitle: "Uso del contexto (clic para ver detalles)",
    subagentHead: "Subagentes",
    subagentFoot: "Total de subagentes",
    subagentRunning: "Subagente en ejecución",
    subagentParallel: "{count} agentes",
    subagentLiveTitle: "{label} (esperando al subagente)",
    subagentPill: "{count} subagentes",
    subagentTriggerTitle: "Ver subagentes en ejecución ({count})",
    subagentActiveBadge: "{count} en ejecución",
    subagentDefaultName: "Subagente",
    subagentStandbyDone: "En espera / Finalizado",
    subagentPolicyGlobalDefault: "Predeterminado global",
    subagentPolicyGlobalInherit: "Heredar de la principal",
    subagentPolicyGlobalCustom: "Configuración global",
    subagentPolicyRoleRule: "Regla de rol",
    subagentTokenCount: "Tokens · {count}",
    subagentUsageTip: "Tokens usados por subagentes: {val}",
    subagentCostTip: "Costo de subagentes {val}",
    liveElapsed: "Tiempo transcurrido {val}",
    inTitleFmt: "Sin caché {uncached} · Lectura de caché {cr} · Escritura de caché {cw}",
    uncachedNote: "Sin caché {val}",
    outThinking: "Incluye razonamiento {val}",
    thinkNote: "Razonamiento {val}",
    cacheHitShort: "Acierto {cr}",
    cacheWriteSuffix: " / Escritura {cw}",
    cacheWriteLabel: "E {val}",
    cacheWriteNote: "Escritura {val}",
    cacheHitPctNote: "Acierto {pct}%",
    cacheHitPctWriteNote: "Acierto {pct}% · E {cw}",
    cacheWriteOnlyNote: "Escritura",
    cacheHitRateSuffix: " · Tasa de acierto {pct}%",
    turnCacheWriteTip: "Escritura en caché del turno {val}",
    sessCacheWriteTip: "Escritura en caché de la sesión {val}",
    ttftAvgTip: "TTFT medio de la sesión {val}",
    ttftTip: "TTFT {val}",
    sessAvgTtftTip: "TTFT medio de la sesión {val}",
    tpsAvgTip: "Sin datos del turno; velocidad de la sesión: {val} tok/s",
    tpsTip: "Velocidad de salida {val} tok/s",
    tpsEstTip: "Velocidad estimada tras el primer bloque ≈{val} tok/s",
    tpsWindowSuffix: " · Ventana de {win}",
    tpsE2eSuffix: " · Velocidad efectiva de extremo a extremo {e2e} tok/s",
    sessAvgTpsTip: "P50 de velocidad de la sesión {val} tok/s",
    sessP50BothTip: "P50 de velocidad de la sesión · Medida {exact} tok/s ({en}) · Estimada ≈{est} tok/s ({esn})",
    sessP50ExactTip: "P50 de velocidad de la sesión {val} tok/s (mediciones: {n})",
    sessP50EstTip: "P50 de velocidad de la sesión ≈{val} tok/s (estimaciones: {n})",
    durAvgSuffix: " (media de la sesión)",
    durAvgTip: "Tiempo medio de la sesión {val}",
    durTip: "Tiempo total {val}",
    sessAvgDurTip: "Tiempo medio de la sesión {val}",
    usageSessTip: "Tokens totales de la sesión: {val}",
    usageTurnTip: "Tokens del turno en tiempo real",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count} turnos",
    reqs: "{count} llamadas al modelo",
    reqsShort: "{count} llamadas",
    stepsOnlyTitle: "Turnos del usuario en esta conversación · {count}",
    reqsOnlyTitle: "Llamadas al modelo en esta conversación · {count}",
    optDefaultMode: "Modelo ligero por defecto",
    optLoading: "Mejorando · Clic para detener",
    optSuccess: "Prompt mejorado",
    optError: "No se pudo mejorar · Clic para reintentar",
    optIdle: "Mejorar prompt",
    optAriaWithModel: "{title} ({model})",
    optStopped: "Mejora detenida",
    optEmptyInput: "Escribe primero un prompt",
    optEmptyResult: "No se obtuvo una mejora válida",
    optInputCleared: "Entrada vacía; no se aplicó el resultado",
    optInputChanged: "Se conservó el texto que modificaste",
    optCopiedFallback: "No se pudo rellenar; resultado copiado",
    optWriteFailed: "No se pudo rellenar; vuelve a intentarlo",
    optAlreadyClear: "El prompt ya es claro",
    optDone: "Prompt mejorado",
    optUndoAction: "Deshacer",
    optRestored: "Borrador original restaurado",
    optRestoreChanged: "Se conservó el texto que modificaste",
    optRestoreFailed: "No se pudo restaurar el borrador",
    optFailed: "No se pudo mejorar el prompt",
    optTimeout: "La mejora tardó demasiado (60s). Revisa la conexión con Studio y vuelve a intentarlo.",
    optInputTooLong: "Prompt demasiado largo (máximo 24.000 caracteres / 32KB). Acórtalo y vuelve a intentarlo.",
    errHudUnmounted: "HUD desmontado",
    errBridgeNotReady: "Studio Bridge aún no está listo",
    errBridgeTimeout: "La solicitud a Studio tardó demasiado",
    errParseReply: "No se pudo interpretar la respuesta: {err}",
    errRequestFailed: "Falló la solicitud a Studio",
    poolUnit: "1 Pro = 100%",
    poolTitle: "Cuota del grupo de cuentas",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "Grupo de cuentas {name}",
    poolMembers: "Disponibles · {count}",
    poolActiveBadge: "Activo",
    poolOffBadge: "En pausa",
    poolReserve: "Reserva del {n}% por cuenta",
    poolOffFoot: "Sin descontar la reserva · Solo referencia",
    poolFootCombined: "1 Pro = 100% · Por grupo",
    poolOff: "Enrutamiento desactivado · Solo referencia",
    poolMissing: "Sin datos de cuota",
    poolDetail: "Ver detalles del grupo",
    sbPoolTitle: "Grupo de cuentas",
    sbHostTitle: "Cuenta del cliente",
    sbHostLabel: "Cliente",
    sbHostQuotaLabel: "Cuota",
    sbExpand: "Expandir tarjeta lateral",
    sbCollapse: "Contraer tarjeta lateral",
    sbLauncherText: "Cuota",
    sbLauncherShowTip: "Mostrar tarjeta lateral de cuota",
    sbLauncherHideTip: "Ocultar tarjeta lateral de cuota",
    sbSettingsTitle: "Configurar tarjeta lateral de cuota",
    cfgTitleSidebar: "Tarjeta de cuota",
    cfgStateCollapse: "Compacta",
    cfgStateExpand: "Expandida",
    cfgVisibleOn: "Mostrar",
    cfgVisibleOff: "Ocultar",
    cfgHideSidebar: "Ocultar tarjeta",
    cfgContentLabel: "Mostrar",
    cfgItemPool: "Grupo",
    hostDisabled: "Desactivada",
    hostExcluded: "Excluida",
    cfgItemHost: "Cliente",
    cfgItemHostQuota: "Cuota",
    cfgFamilyLabel: "Familia",
    cfgWindowLabel: "Período",
    cfgFollow: "Auto",
    cfgBoth: "Ambos",
    cfgWinBoth: "5h + Sem.",
    cfgMembers: "Disponibles",
    cfgSyncHint: "Sincronizado con Studio",
    cfgSaveFailed: "No se pudo guardar la vista",
    fileRevealFinder: "Mostrar en Finder",
    fileRevealExplorer: "Mostrar en el Explorador",
    fileRevealManager: "Mostrar en el gestor de archivos",
    fileOpen: "Abrir",
    fileOpenProtected: "Protegido: usa {manager}",
    fileOpenWith: "Abrir con",
    fileOpenWithLoading: "Cargando aplicaciones…",
    fileOpenWithEmpty: "Sin aplicaciones asociadas",
    fileDefaultTag: "Predeterminada",
    fileCopy: "Copiar archivo",
    fileCopyAll: "Copiar archivos del mensaje ({count})",
    fileCopyPath: "Copiar ruta",
    fileCopyContent: "Copiar contenido del archivo",
    fileSaveAs: "Guardar como…",
    fileLoadingMeta: "Comprobando…",
    fileNotFoundBadge: "No encontrado",
    fileNotFoundHint: "El archivo se movió o no existe. Aún puedes copiar su ruta.",
    fileShiftHint: "Shift+clic derecho para el menú del sistema",
    fileActionFailed: "Falló la operación con el archivo",
    fileFinderName: "Finder",
    fileExplorerName: "Explorador",
    fileManagerName: "Gestor de archivos",
    optPresetMinimal: "Muy breve",
    optPresetMinimalDesc: "1-3 frases directas",
    optPresetEngineering: "Desarrollo riguroso",
    optPresetEngineeringDesc: "Reutilizar, sin extras",
    optPresetBugfix: "Corregir la causa",
    optPresetBugfixDesc: "Sin atajos",
    optPresetReview: "Solo revisión",
    optPresetReviewDesc: "Analizar sin editar",
    optPresetUi: "UI y UX",
    optPresetUiDesc: "Diseño, claro y oscuro",
    optPresetWriting: "Redacción clara",
    optPresetWritingDesc: "Directo y sin rodeos",
    optPresetAria: "Preajustes del prompt",
    optPresetTip: "Preajustes combinables",
    optPresetActiveTip: "Preajustes ({count} activos)",
    optPresetCustomTip: "Preajustes (prompt personalizado de Studio activo; combinables)",
    optPresetDefaultTip: "Preajustes (prompt predeterminado; combinables)",
    optPresetTitle: "Preajustes",
    optPresetCount: "{count} activos",
    optPresetCustom: "Personalizado",
    optPresetCustomHint: "Tu prompt personalizado de Studio está activo. Puedes combinarlo temporalmente con los preajustes de abajo.",
    optPresetDefault: "Predeterminado",
    optPresetDefaultHint: "Si no eliges preajustes, se usa el prompt predeterminado. Puedes combinar varios.",
    optPresetClear: "Quitar selección",
    optPresetReset: "Usar predeterminado",
    optPresetCustomCombine: "Combinables",
    optPresetCombine: "Combinables",
    optPresetModelTip: "Cambia el modelo y el prompt de mejora en los ajustes del cliente en Studio",
    optPresetRun: "Mejorar ahora",
    strategyFailover: "Respaldo",
    strategyResetFirst: "Renovación",
    strategySticky: "Sesión fija",
    strategyRoundRobin: "Rotación",
    strategyOfficialDirect: "Conexión oficial",
    strategyGatewayRelay: "Vía pasarela",
    routeWeeklyReset: "Primero la cuota semanal que antes se restablezca",
    routeSessionBinding: "Mantener la cuenta de la sesión",
    routeNewBinding: "Cuenta vinculada a la sesión",
    routeModelScope: "Cambio temporal según permisos del modelo",
    routeHostAccount: "Usar la cuenta actual del cliente",
    routeRelayOff: "Sin relevo · cuenta del cliente",
    routeSchedulingOff: "Enrutamiento desactivado · cuenta del cliente",
    routeSingleAccount: "Conexión con una sola cuenta",
    routeKeepBackup: "Mantener cuenta de respaldo",
    routeRetryBackup: "Reintentar · siguiente cuenta de respaldo",
    routePrimaryRestored: "Cuenta principal recuperada",
    routeUnbound: "Tarea ligera · sin vínculo",
    routeParentBinding: "Seguir cuenta de la sesión principal",
    routeLoadBalanced: "Equilibrio de carga por turnos",
    routeRetryBalanced: "Reintentar · equilibrar carga",
    routeCooldown: "Todas en pausa por límites · usar reserva",
    routeRecoveryProbe: "Probar recuperación",
    routeCandidate: "Asignar por orden de candidatos",
    routeFailover: "Principal no disponible · usar respaldo",
    routeHandledBy: "Procesado por la cuenta",
    routePoolRelay: "Relevo entre cuentas del grupo",
    routeProvider: "La pasarela convirtió la solicitud y la envió al proveedor",
    routeRetried: "{reason} (tras {count} reintentos)",
  };

  HUD_PLURALS["es"] = {
    octopusSubagentBadge: { one: "+{count} agente" },
    octopusSubagentParallel: { one: "{count} subagente" },
    optPresetActiveTip: { one: "Preajustes ({count} activo)" },
    optPresetCount: { one: "{count} activo" },
    reqs: { one: "{count} llamada al modelo" },
    reqsShort: { one: "{count} llamada" },
    routeRetried: { one: "{reason} (tras {count} reintento)" },
    steps: { one: "{count} turno" },
    subagentParallel: { one: "{count} agente" },
    subagentPill: { one: "{count} subagente" },
    turnShort: { one: "{count} turno" },
  };

  HUD_I18N["pt-BR"] = {
    newChat: "Nova sessão",
    syncing: "Sincronizando",
    sourceGatewayLive: "Gateway em tempo real",
    sourceLiveSync: "Sincronização ao vivo",
    sourceLocalEstimate: "Estimativa local",
    sourceLocalHistory: "Histórico local",
    sourceStreaming: "Gerando",
    idle: "Em espera",
    idleFrom: "Em espera · {src}",
    running: "Em execução",
    runningFrom: "Em execução · {src}",
    runningFallback: "Executando uma etapa",
    replying: "Respondendo",
    octopusTyping: "Qual é o plano de hoje?",
    octopusWaiting: "Aguardando resposta…",
    octopusThinking: "Pensando…",
    octopusDeepThink: "Pensando a fundo · {sec}s",
    octopusIdea: "Entendi, vamos lá!",
    octopusReplying: "Respondendo…",
    octopusReplySpeed: "Respondendo · {tps}",
    octopusReplyTurbo: "A toda velocidade · {tps}",
    octopusWaitConfirm: "Falta sua confirmação!",
    octopusCompacting: "Organizando a memória…",
    octopusSwitching: "Trocando de conta…",
    octopusSwitched: "Conta trocada, seguindo…",
    octopusToolFallback: "Uso de ferramenta",
    octopusWorking: "Trabalhando…",
    octopusRetrying: "Tentando novamente…",
    octopusErrQuota: "Cota esgotada",
    octopusErrRate: "Limite de requisições (429)",
    octopusErrCtx: "Contexto cheio",
    octopusErrAuth: "Falha na autenticação",
    octopusErrBusy: "Serviço de origem ocupado",
    octopusErrNet: "Conexão perdida",
    octopusErrGeneric: "Falha na requisição",
    octopusSubagentSingle: "1 subagente",
    octopusSubagentRunning: "1 subagente em execução",
    octopusSubagentParallel: "{count} subagentes",
    octopusSubagentBadge: "+{count} agentes",
    inProgressTitle: "{label} (em andamento)",
    currentSession: "Sessão atual",
    contextSafeSuffix: " (contexto preservado da última rodada válida)",
    alertContextOverflow: "Limite de contexto",
    alertQuotaExhausted: "Cota esgotada",
    alertRateLimited: "Limite de requisições (429)",
    alertAuthError: "Falha na autenticação",
    alertServiceUnavailable: "Origem ocupada",
    alertNetworkError: "Erro de rede",
    alertCanceled: "Cancelado",
    alertRetrying: "Tentando novamente",
    alertError: "Erro recente",
    ctxTitle: "Contexto",
    ctxUsedPct: "{pct} usado",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "Livre",
    ctxDimSystem: "Sistema",
    ctxDimTools: "Ferramentas",
    ctxDimMcp: "MCP",
    ctxDimSkills: "Habilidades",
    ctxDimMessages: "Mensagens",
    ctxDimUser: "Usuário",
    ctxDimAssistant: "Assistente",
    ctxDimThinking: "Raciocínio",
    ctxDimSummaries: "Resumos",
    ctxDimAttachments: "Anexos",
    ctxCompactTip: "Limite de compactação {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Entrada total",
    ctxUncachedInput: "Entrada sem cache",
    ctxCacheHit: "Acerto de cache",
    ctxTurnOutput: "Saída da rodada",
    ctxTurns: "Rodadas",
    ctxCompactLimit: "Limite de compactação",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Cota semanal",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Sem.",
    usageFullWindow: "Cota completa",
    usageExhaustedPrefix: "Esgotada · ",
    usageResetTodayAt: "Hoje {time}",
    usageActivePool: "Em uso",
    quotaPopTitle: "Cota da conta",
    quotaPopFoot: "Cada grupo é calculado à parte",
    quotaJumpDispatch: "Roteamento e uso ›",
    quotaClickTip: "Ver cotas e renovações por grupo",
    usageResetsIn: "Renova em {time}",
    usageResetsSoon: "Renova em breve",
    usageRelayedTip: "Em uso: {acc}",
    usageDurDayHour: "{d}d {h}h",
    usageDurDay: "{d}d",
    usageDurHourMin: "{h}h {m}min",
    usageDurHour: "{h}h",
    usageDurMin: "{m}min",
    turnShort: "{count} rodadas",
    foldExpandTitle: "Expandir barra superior",
    foldCollapseTitle: "Recolher barra superior",
    foldTitle: "Resumo da sessão",
    foldClickExpand: "Expandir",
    foldIO: "Entrada / Saída",
    foldCache: "Acerto de cache",
    foldUsageCost: "Uso / Custo",
    topFoldTitle: "Recolher barra superior",
    privacyEnableTitle: "Ocultar e-mail (privacidade)",
    privacyDisableTitle: "Privacidade ativa (clique para mostrar o e-mail)",
    dispatchAndUsage: "Roteamento e uso",
    routeModelLabel: "Modelo solicitado",
    routeUpstream: "Destino real",
    routeResponse: "Modelo da resposta",
    routeUnknown: "Sem registro",
    routeNotReported: "Não informado pela origem",
    routeInternalModel: "Identificador interno",
    relayAccountTip: "Cliente {host} ⇄ Em uso {acc}",
    availableQuotaTip: "Cota disponível {val}",
    totalUsage: "Uso total",
    totalCost: "Custo total",
    turnCost: "Rodada {val}",
    turnUsage: "Rodada {val}",
    sessionCost: "Sessão {val}",
    tokenBreakdown: "Tokens",
    colTurn: "Rodada",
    colSession: "Sessão",
    kvUsage: "Uso",
    kvCost: "Custo",
    kvInput: "Entrada",
    kvOutput: "Saída",
    kvCache: "Cache",
    kvTtft: "TTFT",
    kvDur: "Tempo",
    kvSpeed: "Velocidade",
    statTtft: "TTFT",
    statDur: "Tempo",
    statSpeed: "Velocidade",
    statAvg: "Média",
    sessionAverages: "Médias da sessão atual",
    topCtxTitle: "Uso do contexto (clique para ver detalhes)",
    subagentHead: "Subagentes",
    subagentFoot: "Total dos subagentes",
    subagentRunning: "Subagente em execução",
    subagentParallel: "{count} agentes",
    subagentLiveTitle: "{label} (aguardando o subagente)",
    subagentPill: "{count} subagentes",
    subagentTriggerTitle: "Ver subagentes em execução ({count})",
    subagentActiveBadge: "{count} em execução",
    subagentDefaultName: "Subagente",
    subagentStandbyDone: "Em espera / Concluído",
    subagentPolicyGlobalDefault: "Padrão global",
    subagentPolicyGlobalInherit: "Herdar da principal",
    subagentPolicyGlobalCustom: "Configuração global",
    subagentPolicyRoleRule: "Regra de função",
    subagentTokenCount: "Tokens · {count}",
    subagentUsageTip: "Tokens usados por subagentes: {val}",
    subagentCostTip: "Custo dos subagentes {val}",
    liveElapsed: "Tempo decorrido {val}",
    inTitleFmt: "Sem cache {uncached} · Leitura do cache {cr} · Gravação no cache {cw}",
    uncachedNote: "Sem cache {val}",
    outThinking: "Inclui raciocínio {val}",
    thinkNote: "Raciocínio {val}",
    cacheHitShort: "Acerto {cr}",
    cacheWriteSuffix: " / Gravação {cw}",
    cacheWriteLabel: "G {val}",
    cacheWriteNote: "Gravação {val}",
    cacheHitPctNote: "Acerto {pct}%",
    cacheHitPctWriteNote: "Acerto {pct}% · G {cw}",
    cacheWriteOnlyNote: "Gravação",
    cacheHitRateSuffix: " · Taxa de acerto {pct}%",
    turnCacheWriteTip: "Gravação no cache da rodada {val}",
    sessCacheWriteTip: "Gravação no cache da sessão {val}",
    ttftAvgTip: "TTFT médio da sessão {val}",
    ttftTip: "TTFT {val}",
    sessAvgTtftTip: "TTFT médio da sessão {val}",
    tpsAvgTip: "Sem dados da rodada; velocidade da sessão: {val} tok/s",
    tpsTip: "Velocidade de saída {val} tok/s",
    tpsEstTip: "Velocidade estimada após o primeiro bloco ≈{val} tok/s",
    tpsWindowSuffix: " · Janela de {win}",
    tpsE2eSuffix: " · Velocidade efetiva de ponta a ponta {e2e} tok/s",
    sessAvgTpsTip: "P50 da velocidade da sessão {val} tok/s",
    sessP50BothTip: "P50 da velocidade da sessão · Medida {exact} tok/s ({en}) · Estimada ≈{est} tok/s ({esn})",
    sessP50ExactTip: "P50 da velocidade da sessão {val} tok/s (medições: {n})",
    sessP50EstTip: "P50 da velocidade da sessão ≈{val} tok/s (estimativas: {n})",
    durAvgSuffix: " (média da sessão)",
    durAvgTip: "Tempo médio da sessão {val}",
    durTip: "Tempo total {val}",
    sessAvgDurTip: "Tempo médio da sessão {val}",
    usageSessTip: "Total de tokens da sessão: {val}",
    usageTurnTip: "Tokens da rodada em tempo real",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count} rodadas",
    reqs: "{count} chamadas ao modelo",
    reqsShort: "{count} chamadas",
    stepsOnlyTitle: "Rodadas do usuário nesta conversa · {count}",
    reqsOnlyTitle: "Chamadas ao modelo nesta conversa · {count}",
    optDefaultMode: "Modelo leve padrão",
    optLoading: "Otimizando · Clique para parar",
    optSuccess: "Prompt otimizado",
    optError: "Falha ao otimizar · Clique para tentar de novo",
    optIdle: "Otimizar prompt",
    optAriaWithModel: "{title} ({model})",
    optStopped: "Otimização interrompida",
    optEmptyInput: "Digite um prompt primeiro",
    optEmptyResult: "Nenhuma melhoria válida foi retornada",
    optInputCleared: "Entrada vazia; resultado não aplicado",
    optInputChanged: "O texto que você alterou foi mantido",
    optCopiedFallback: "Não foi possível preencher; resultado copiado",
    optWriteFailed: "Falha ao preencher; tente novamente",
    optAlreadyClear: "O prompt já está claro",
    optDone: "Prompt otimizado",
    optUndoAction: "Desfazer",
    optRestored: "Rascunho original restaurado",
    optRestoreChanged: "O texto que você alterou foi mantido",
    optRestoreFailed: "Não foi possível restaurar o rascunho",
    optFailed: "Falha ao otimizar o prompt",
    optTimeout: "A otimização excedeu o tempo limite (60s). Confira a conexão com o Studio e tente novamente.",
    optInputTooLong: "Prompt muito longo (máximo de 24.000 caracteres / 32KB). Encurte e tente novamente.",
    errHudUnmounted: "HUD indisponível",
    errBridgeNotReady: "Ainda sem conexão com o Studio",
    errBridgeTimeout: "A requisição ao Studio excedeu o tempo limite",
    errParseReply: "Falha ao interpretar a resposta: {err}",
    errRequestFailed: "Falha na requisição ao Studio",
    poolUnit: "1 Pro = 100%",
    poolTitle: "Cota do grupo de contas",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "Grupo de contas {name}",
    poolMembers: "Disponíveis · {count}",
    poolActiveBadge: "Ativo",
    poolOffBadge: "Desativado",
    poolReserve: "Reserva de {n}% por conta",
    poolOffFoot: "Reserva não descontada · Referência",
    poolFootCombined: "1 Pro = 100% · Por grupo",
    poolOff: "Roteamento desativado · Referência",
    poolMissing: "Sem dados de cota",
    poolDetail: "Ver detalhes do grupo",
    sbPoolTitle: "Grupo de contas",
    sbHostTitle: "Conta do cliente",
    sbHostLabel: "Cliente",
    sbHostQuotaLabel: "Cota",
    sbExpand: "Expandir cartão lateral",
    sbCollapse: "Recolher cartão lateral",
    sbLauncherText: "Cota",
    sbLauncherShowTip: "Mostrar cartão lateral de cota",
    sbLauncherHideTip: "Ocultar cartão lateral de cota",
    sbSettingsTitle: "Configurar cartão lateral de cota",
    cfgTitleSidebar: "Cartão de cota",
    cfgStateCollapse: "Compacto",
    cfgStateExpand: "Expandido",
    cfgVisibleOn: "Mostrar",
    cfgVisibleOff: "Ocultar",
    cfgHideSidebar: "Ocultar cartão",
    cfgContentLabel: "Mostrar",
    cfgItemPool: "Grupo",
    hostDisabled: "Desativada",
    hostExcluded: "Excluída",
    cfgItemHost: "Conta do cliente",
    cfgItemHostQuota: "Cota do cliente",
    cfgFamilyLabel: "Família",
    cfgWindowLabel: "Período",
    cfgFollow: "Auto",
    cfgBoth: "Ambos",
    cfgWinBoth: "5h + Sem.",
    cfgMembers: "Disponíveis",
    cfgSyncHint: "Sincronizado com o Studio",
    cfgSaveFailed: "Não foi possível salvar a exibição",
    fileRevealFinder: "Mostrar no Finder",
    fileRevealExplorer: "Mostrar no Explorador",
    fileRevealManager: "Ver no gerenciador de arquivos",
    fileOpen: "Abrir",
    fileOpenProtected: "Protegido · Abra via {manager}",
    fileOpenWith: "Abrir com",
    fileOpenWithLoading: "Carregando aplicativos…",
    fileOpenWithEmpty: "Sem aplicativos associados",
    fileDefaultTag: "Padrão",
    fileCopy: "Copiar arquivo",
    fileCopyAll: "Copiar arquivos da mensagem ({count})",
    fileCopyPath: "Copiar caminho",
    fileCopyContent: "Copiar conteúdo do arquivo",
    fileSaveAs: "Salvar como…",
    fileLoadingMeta: "Verificando…",
    fileNotFoundBadge: "Não encontrado",
    fileNotFoundHint: "O arquivo foi movido ou não existe. Você ainda pode copiar o caminho.",
    fileShiftHint: "Shift+clique direito para o menu do sistema",
    fileActionFailed: "Falha na operação do arquivo",
    fileFinderName: "Finder",
    fileExplorerName: "Explorador",
    fileManagerName: "Gerenciador de arquivos",
    optPresetMinimal: "Bem breve",
    optPresetMinimalDesc: "1-3 frases diretas",
    optPresetEngineering: "Dev. criterioso",
    optPresetEngineeringDesc: "Reusar, mudar pouco",
    optPresetBugfix: "Corrigir a causa",
    optPresetBugfixDesc: "Causa raiz, sem remendos",
    optPresetReview: "Só revisão",
    optPresetReviewDesc: "Analisar sem editar",
    optPresetUi: "UI e interação",
    optPresetUiDesc: "Layout e temas coesos",
    optPresetWriting: "Escrita clara",
    optPresetWritingDesc: "Direto, sem enrolação",
    optPresetAria: "Cenários para o prompt",
    optPresetTip: "Cenários combináveis",
    optPresetActiveTip: "Cenários ({count} ativos)",
    optPresetCustomTip: "Cenários (prompt personalizado do Studio ativo; podem ser combinados)",
    optPresetDefaultTip: "Cenários (prompt padrão ativo; podem ser combinados)",
    optPresetTitle: "Cenários",
    optPresetCount: "{count} ativos",
    optPresetCustom: "Personalizado",
    optPresetCustomHint: "Seu prompt personalizado do Studio está ativo. Você pode combinar os cenários abaixo.",
    optPresetDefault: "Padrão",
    optPresetDefaultHint: "Sem cenários selecionados, o prompt padrão é usado. Você pode combinar vários cenários.",
    optPresetClear: "Limpar seleção",
    optPresetReset: "Usar padrão",
    optPresetCustomCombine: "Combináveis",
    optPresetCombine: "Combináveis",
    optPresetModelTip: "Altere o modelo de otimização ou o prompt personalizado nas configurações do cliente do Studio",
    optPresetRun: "Otimizar agora",
    strategyFailover: "Reserva",
    strategyResetFirst: "Renovação",
    strategySticky: "Sessão fixa",
    strategyRoundRobin: "Rodízio",
    strategyOfficialDirect: "Conexão oficial",
    strategyGatewayRelay: "Via gateway",
    routeWeeklyReset: "Priorizar a cota semanal que renova primeiro",
    routeSessionBinding: "Manter vínculo da sessão",
    routeNewBinding: "Novo vínculo da sessão",
    routeModelScope: "Troca temporária conforme as permissões do modelo",
    routeHostAccount: "Usar a conta atual do cliente",
    routeRelayOff: "Sem rotação · conta do cliente",
    routeSchedulingOff: "Roteamento desativado · conta do cliente",
    routeSingleAccount: "Conexão com uma única conta",
    routeKeepBackup: "Manter conta de reserva",
    routeRetryBackup: "Tentar de novo · próxima reserva",
    routePrimaryRestored: "Conta principal retomada",
    routeUnbound: "Tarefa leve · sem vínculo",
    routeParentBinding: "Seguir a conta da sessão principal",
    routeLoadBalanced: "Distribuição de carga em rodízio",
    routeRetryBalanced: "Tentar de novo · distribuir carga",
    routeCooldown: "Todas em espera · usar reserva",
    routeRecoveryProbe: "Testar recuperação",
    routeCandidate: "Atribuir na ordem dos candidatos",
    routeFailover: "Principal indisponível · usar reserva",
    routeHandledBy: "Processado pela conta",
    routePoolRelay: "Alternância entre contas do grupo",
    routeProvider: "O gateway converteu a requisição e a encaminhou ao provedor",
    routeRetried: "{reason} (após {count} novas tentativas)",
  };

  HUD_PLURALS["pt-BR"] = {
    octopusSubagentBadge: { one: "+{count} agente" },
    octopusSubagentParallel: { one: "{count} subagente" },
    optPresetActiveTip: { one: "Cenários ({count} ativo)" },
    optPresetCount: { one: "{count} ativo" },
    reqs: { one: "{count} chamada ao modelo" },
    reqsShort: { one: "{count} chamada" },
    routeRetried: { one: "{reason} (após {count} nova tentativa)" },
    steps: { one: "{count} rodada" },
    subagentParallel: { one: "{count} agente" },
    subagentPill: { one: "{count} subagente" },
    turnShort: { one: "{count} rodada" },
  };

  HUD_I18N["id"] = {
    newChat: "Chat baru",
    syncing: "Menyinkronkan",
    sourceGatewayLive: "Data terkini gateway",
    sourceLiveSync: "Sinkronisasi langsung",
    sourceLocalEstimate: "Perkiraan lokal",
    sourceLocalHistory: "Riwayat lokal",
    sourceStreaming: "Sedang menjawab",
    idle: "Siaga",
    idleFrom: "Siaga · {src}",
    running: "Berjalan",
    runningFrom: "Berjalan · {src}",
    runningFallback: "Sedang menjalankan langkah",
    replying: "Menjawab",
    octopusTyping: "Ada rencana besar?",
    octopusWaiting: "Menunggu respons…",
    octopusThinking: "Berpikir…",
    octopusDeepThink: "Berpikir mendalam · {sec} dtk",
    octopusIdea: "Sudah ketemu, mulai!",
    octopusReplying: "Menjawab…",
    octopusReplySpeed: "Menjawab · {tps}",
    octopusReplyTurbo: "Ngebut · {tps}",
    octopusWaitConfirm: "Perlu konfirmasimu!",
    octopusCompacting: "Merapikan memori…",
    octopusSwitching: "Ganti akun, coba lagi…",
    octopusSwitched: "Akun berganti, lanjut…",
    octopusToolFallback: "Panggilan alat",
    octopusWorking: "Bekerja…",
    octopusRetrying: "Mencoba lagi…",
    octopusErrQuota: "Kuota habis",
    octopusErrRate: "Permintaan dibatasi (429)",
    octopusErrCtx: "Konteks penuh",
    octopusErrAuth: "Autentikasi gagal",
    octopusErrBusy: "Layanan asal sibuk",
    octopusErrNet: "Jaringan terputus",
    octopusErrGeneric: "Permintaan gagal",
    octopusSubagentSingle: "1 subagen",
    octopusSubagentRunning: "1 subagen berjalan",
    octopusSubagentParallel: "{count} subagen paralel",
    octopusSubagentBadge: "+{count} subagen",
    inProgressTitle: "{label} (berlangsung)",
    currentSession: "Chat ini",
    contextSafeSuffix: " (konteks giliran valid terakhir disimpan)",
    alertContextOverflow: "Konteks melebihi batas",
    alertQuotaExhausted: "Kuota habis",
    alertRateLimited: "Permintaan dibatasi (429)",
    alertAuthError: "Autentikasi gagal",
    alertServiceUnavailable: "Layanan asal sibuk",
    alertNetworkError: "Jaringan terputus",
    alertCanceled: "Dibatalkan",
    alertRetrying: "Mencoba lagi",
    alertError: "Kesalahan terbaru",
    ctxTitle: "Konteks",
    ctxUsedPct: "Terpakai {pct}",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "Tersisa",
    ctxDimSystem: "Sistem",
    ctxDimTools: "Alat",
    ctxDimMcp: "MCP",
    ctxDimSkills: "Keterampilan",
    ctxDimMessages: "Pesan",
    ctxDimUser: "Pengguna",
    ctxDimAssistant: "Asisten",
    ctxDimThinking: "Penalaran",
    ctxDimSummaries: "Ringkasan",
    ctxDimAttachments: "Lampiran",
    ctxCompactTip: "Ambang pemadatan {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Volume masukan",
    ctxUncachedInput: "Masukan tanpa cache",
    ctxCacheHit: "Dari cache",
    ctxTurnOutput: "Keluaran giliran ini",
    ctxTurns: "Giliran",
    ctxCompactLimit: "Ambang pemadatan",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Kuota mingguan",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Mgg",
    usageFullWindow: "Kuota utuh",
    usageExhaustedPrefix: "Habis · ",
    usageResetTodayAt: "Hari ini {time}",
    usageActivePool: "Aktif",
    quotaPopTitle: "Kuota akun",
    quotaPopFoot: "Dihitung per grup",
    quotaJumpDispatch: "Perutean & penggunaan ›",
    quotaClickTip: "Lihat kuota dan waktu reset grup",
    usageResetsIn: "Reset dalam {time}",
    usageResetsSoon: "Segera direset",
    usageRelayedTip: "Dilayani oleh {acc}",
    usageDurDayHour: "{d} hari {h} jam",
    usageDurDay: "{d} hari",
    usageDurHourMin: "{h} jam {m} mnt",
    usageDurHour: "{h} jam",
    usageDurMin: "{m} mnt",
    turnShort: "{count} giliran",
    foldExpandTitle: "Perluas bilah atas",
    foldCollapseTitle: "Ciutkan bilah atas",
    foldTitle: "Ringkasan sesi",
    foldClickExpand: "Perluas",
    foldIO: "Masuk / Keluar",
    foldCache: "Dari cache",
    foldUsageCost: "Penggunaan / Biaya",
    topFoldTitle: "Ciutkan bilah atas",
    privacyEnableTitle: "Sembunyikan email (privasi)",
    privacyDisableTitle: "Privasi aktif (klik untuk melihat email)",
    dispatchAndUsage: "Perutean & penggunaan",
    routeModelLabel: "Model dipanggil",
    routeUpstream: "Dikirim ke",
    routeResponse: "Model respons",
    routeUnknown: "Tidak tercatat",
    routeNotReported: "Tidak dilaporkan layanan asal",
    routeInternalModel: "Pengenal internal",
    relayAccountTip: "Klien {host} ⇄ Dilayani oleh {acc}",
    availableQuotaTip: "Kuota tersedia {val}",
    totalUsage: "Total penggunaan",
    totalCost: "Total biaya",
    turnCost: "Giliran ini {val}",
    turnUsage: "Giliran ini {val}",
    sessionCost: "Sesi {val}",
    tokenBreakdown: "Token",
    colTurn: "Giliran ini",
    colSession: "Sesi",
    kvUsage: "Penggunaan",
    kvCost: "Biaya",
    kvInput: "Masukan",
    kvOutput: "Keluaran",
    kvCache: "Cache",
    kvTtft: "TTFT",
    kvDur: "Durasi",
    kvSpeed: "Kecepatan",
    statTtft: "TTFT",
    statDur: "Durasi",
    statSpeed: "Kecepatan",
    statAvg: "Rerata",
    sessionAverages: "Rerata sesi saat ini",
    topCtxTitle: "Pemakaian konteks (klik untuk detail)",
    subagentHead: "Subagen aktif",
    subagentFoot: "Total subagen",
    subagentRunning: "Subagen berjalan",
    subagentParallel: "{count} subagen paralel",
    subagentLiveTitle: "{label} (menunggu hasil subagen)",
    subagentPill: "{count} subagen",
    subagentTriggerTitle: "Lihat subagen yang berjalan ({count})",
    subagentActiveBadge: "{count} berjalan",
    subagentDefaultName: "Subagen",
    subagentStandbyDone: "Siaga / Selesai",
    subagentPolicyGlobalDefault: "Bawaan global",
    subagentPolicyGlobalInherit: "Ikuti sesi utama",
    subagentPolicyGlobalCustom: "Pilihan global",
    subagentPolicyRoleRule: "Aturan peran",
    subagentTokenCount: "{count} Token",
    subagentUsageTip: "Subagen memakai {val} Token",
    subagentCostTip: "Biaya subagen {val}",
    liveElapsed: "Waktu berlalu {val}",
    inTitleFmt: "Tanpa cache {uncached} · Baca cache {cr} · Tulis cache {cw}",
    uncachedNote: "Tanpa cache {val}",
    outThinking: "Termasuk penalaran {val}",
    thinkNote: "Penalaran {val}",
    cacheHitShort: "Cache {cr}",
    cacheWriteSuffix: " / Tulis {cw}",
    cacheWriteLabel: "T {val}",
    cacheWriteNote: "Tulis {val}",
    cacheHitPctNote: "Cache {pct}%",
    cacheHitPctWriteNote: "Cache {pct}% · T {cw}",
    cacheWriteOnlyNote: "Tulis",
    cacheHitRateSuffix: " · Rasio hit cache {pct}%",
    turnCacheWriteTip: "Tulis cache giliran ini {val}",
    sessCacheWriteTip: "Tulis cache sesi {val}",
    ttftAvgTip: "Rerata TTFT sesi {val}",
    ttftTip: "TTFT {val}",
    sessAvgTtftTip: "Rerata TTFT sesi {val}",
    tpsAvgTip: "Belum ada data giliran ini; memakai kecepatan sesi {val} tok/s",
    tpsTip: "Kecepatan keluaran {val} tok/s",
    tpsEstTip: "Perkiraan kecepatan setelah blok pertama ≈{val} tok/s",
    tpsWindowSuffix: " · Jendela {win}",
    tpsE2eSuffix: " · Kecepatan efektif menyeluruh {e2e} tok/s",
    sessAvgTpsTip: "P50 kecepatan keluaran sesi {val} tok/s",
    sessP50BothTip: "P50 kecepatan sesi · Terukur {exact} tok/s ({en}) · Perkiraan ≈{est} tok/s ({esn})",
    sessP50ExactTip: "P50 kecepatan sesi {val} tok/s (data terukur: {n})",
    sessP50EstTip: "P50 kecepatan sesi ≈{val} tok/s (data perkiraan: {n})",
    durAvgSuffix: " (rerata sesi)",
    durAvgTip: "Rerata durasi sesi {val}",
    durTip: "Total durasi {val}",
    sessAvgDurTip: "Rerata durasi sesi {val}",
    usageSessTip: "Total sesi {val} Token",
    usageTurnTip: "Token giliran ini secara langsung",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count} giliran",
    reqs: "{count} panggilan model",
    reqsShort: "{count} panggilan",
    stepsOnlyTitle: "Giliran pengguna dalam percakapan ini · {count}",
    reqsOnlyTitle: "Panggilan model dalam percakapan ini · {count}",
    optDefaultMode: "Model ringan bawaan",
    optLoading: "Menyempurnakan · Klik untuk berhenti",
    optSuccess: "Prompt disempurnakan",
    optError: "Gagal · Klik untuk mencoba lagi",
    optIdle: "Sempurnakan prompt",
    optAriaWithModel: "{title} ({model})",
    optStopped: "Penyempurnaan dihentikan",
    optEmptyInput: "Tulis prompt terlebih dahulu",
    optEmptyResult: "Tidak ada hasil penyempurnaan yang valid",
    optInputCleared: "Masukan kosong; hasil tidak diterapkan",
    optInputChanged: "Teks yang baru diubah tetap disimpan",
    optCopiedFallback: "Gagal mengisi masukan; hasil disalin",
    optWriteFailed: "Gagal mengisi masukan; coba lagi",
    optAlreadyClear: "Prompt sudah jelas",
    optDone: "Prompt disempurnakan",
    optUndoAction: "Urungkan",
    optRestored: "Draf asli dipulihkan",
    optRestoreChanged: "Teks yang baru diubah tetap disimpan",
    optRestoreFailed: "Gagal memulihkan draf asli",
    optFailed: "Gagal menyempurnakan prompt",
    optTimeout: "Penyempurnaan melewati batas waktu (60 dtk). Periksa koneksi Studio lalu coba lagi.",
    optInputTooLong: "Prompt terlalu panjang (maksimal 24.000 karakter / 32KB). Persingkat lalu coba lagi.",
    errHudUnmounted: "HUD dilepas",
    errBridgeNotReady: "Studio Bridge belum siap",
    errBridgeTimeout: "Permintaan ke Studio melewati batas waktu",
    errParseReply: "Gagal mengurai respons: {err}",
    errRequestFailed: "Permintaan ke Studio gagal",
    poolUnit: "1 Pro = 100%",
    poolTitle: "Kuota grup akun",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "Grup akun {name}",
    poolMembers: "Tersedia {count}",
    poolActiveBadge: "Aktif",
    poolOffBadge: "Nonaktif",
    poolReserve: "Cadangan {n}% per akun",
    poolOffFoot: "Cadangan belum dikurangi · Acuan saja",
    poolFootCombined: "1 Pro = 100% · Per grup",
    poolOff: "Perutean nonaktif · Acuan saja",
    poolMissing: "Belum ada data kuota",
    poolDetail: "Lihat detail grup",
    sbPoolTitle: "Grup akun",
    sbHostTitle: "Akun klien",
    sbHostLabel: "Klien",
    sbHostQuotaLabel: "Kuota",
    sbExpand: "Perluas kartu samping",
    sbCollapse: "Ciutkan kartu samping",
    sbLauncherText: "Kuota",
    sbLauncherShowTip: "Tampilkan kartu kuota samping",
    sbLauncherHideTip: "Sembunyikan kartu kuota samping",
    sbSettingsTitle: "Atur kartu kuota samping",
    cfgTitleSidebar: "Kartu kuota",
    cfgStateCollapse: "Ringkas",
    cfgStateExpand: "Lengkap",
    cfgVisibleOn: "Tampilkan",
    cfgVisibleOff: "Sembunyikan",
    cfgHideSidebar: "Sembunyikan kartu",
    cfgContentLabel: "Tampilkan",
    cfgItemPool: "Grup",
    hostDisabled: "Nonaktif",
    hostExcluded: "Dikecualikan",
    cfgItemHost: "Klien",
    cfgItemHostQuota: "Kuota klien",
    cfgFamilyLabel: "Keluarga",
    cfgWindowLabel: "Periode",
    cfgFollow: "Otomatis",
    cfgBoth: "Keduanya",
    cfgWinBoth: "5h + Mgg",
    cfgMembers: "Tersedia",
    cfgSyncHint: "Tersinkron dengan Studio",
    cfgSaveFailed: "Gagal menyimpan pengaturan tampilan",
    fileRevealFinder: "Tampilkan di Finder",
    fileRevealExplorer: "Tampilkan di Penjelajah File",
    fileRevealManager: "Tampilkan di Pengelola Berkas",
    fileOpen: "Buka",
    fileOpenProtected: "Dilindungi · Buka via {manager}",
    fileOpenWith: "Buka dengan",
    fileOpenWithLoading: "Memuat aplikasi…",
    fileOpenWithEmpty: "Tidak ada aplikasi terkait",
    fileDefaultTag: "Bawaan",
    fileCopy: "Salin berkas",
    fileCopyAll: "Salin semua berkas pesan ({count})",
    fileCopyPath: "Salin lokasi berkas",
    fileCopyContent: "Salin isi berkas",
    fileSaveAs: "Simpan sebagai…",
    fileLoadingMeta: "Memeriksa…",
    fileNotFoundBadge: "Tidak ada",
    fileNotFoundHint: "Berkas dipindahkan atau tidak ada. Lokasinya masih bisa disalin.",
    fileShiftHint: "Shift+klik kanan untuk menu sistem",
    fileActionFailed: "Tindakan berkas gagal",
    fileFinderName: "Finder",
    fileExplorerName: "Penjelajah File",
    fileManagerName: "Pengelola Berkas",
    optPresetMinimal: "Sangat ringkas",
    optPresetMinimalDesc: "1-3 kalimat langsung",
    optPresetEngineering: "Pemrograman teliti",
    optPresetEngineeringDesc: "Pakai ulang, minim edit",
    optPresetBugfix: "Akar masalah",
    optPresetBugfixDesc: "Cari akar masalah, bukan tambalan",
    optPresetReview: "Tinjau saja",
    optPresetReviewDesc: "Analisis tanpa mengedit",
    optPresetUi: "UI & interaksi",
    optPresetUiDesc: "Tata letak & tema serasi",
    optPresetWriting: "Tulisan lugas",
    optPresetWritingDesc: "Jelas, tanpa basa-basi",
    optPresetAria: "Skenario prompt",
    optPresetTip: "Skenario bisa digabung",
    optPresetActiveTip: "Skenario ({count} aktif)",
    optPresetCustomTip: "Skenario (prompt kustom Studio aktif; bisa digabung)",
    optPresetDefaultTip: "Skenario (prompt bawaan aktif; bisa digabung)",
    optPresetTitle: "Skenario",
    optPresetCount: "{count} aktif",
    optPresetCustom: "Kustom",
    optPresetCustomHint: "Prompt kustom yang disimpan di Studio sedang aktif. Gabungkan dengan skenario di bawah.",
    optPresetDefault: "Bawaan",
    optPresetDefaultHint: "Prompt bawaan dipakai saat tidak ada skenario dipilih. Beberapa skenario bisa digabung.",
    optPresetClear: "Hapus pilihan",
    optPresetReset: "Gunakan bawaan",
    optPresetCustomCombine: "Bisa digabung",
    optPresetCombine: "Bisa digabung",
    optPresetModelTip: "Ubah model penyempurnaan atau prompt kustom di Konfigurasi klien Studio",
    optPresetRun: "Sempurnakan",
    strategyFailover: "Cadangan",
    strategyResetFirst: "Urut reset",
    strategySticky: "Sesi tetap",
    strategyRoundRobin: "Merata",
    strategyOfficialDirect: "Langsung resmi",
    strategyGatewayRelay: "Penerusan gateway",
    routeWeeklyReset: "Utamakan kuota mingguan yang paling cepat direset",
    routeSessionBinding: "Pertahankan ikatan sesi",
    routeNewBinding: "Ikatan sesi baru",
    routeModelScope: "Ganti akun sementara sesuai izin model",
    routeHostAccount: "Pakai akun aktif klien",
    routeRelayOff: "Relay nonaktif · akun klien",
    routeSchedulingOff: "Perutean nonaktif · akun klien",
    routeSingleAccount: "Langsung dengan satu akun",
    routeKeepBackup: "Lanjutkan relay cadangan",
    routeRetryBackup: "Coba lagi · cadangan berikutnya",
    routePrimaryRestored: "Akun utama pulih, kembali",
    routeUnbound: "Tugas ringan · tanpa ikatan",
    routeParentBinding: "Ikuti akun sesi induk",
    routeLoadBalanced: "Pembagian beban bergilir",
    routeRetryBalanced: "Coba lagi · bagi beban",
    routeCooldown: "Semua dalam jeda · pakai cadangan",
    routeRecoveryProbe: "Uji pemulihan",
    routeCandidate: "Alokasikan sesuai urutan kandidat",
    routeFailover: "Akun utama tidak tersedia · pakai cadangan",
    routeHandledBy: "Ditangani oleh akun",
    routePoolRelay: "Relay antar akun dalam grup",
    routeProvider: "Gateway mengonversi lalu merutekan ke penyedia",
    routeRetried: "{reason} (sudah mencoba ulang {count} kali)",
  };

  HUD_I18N["vi"] = {
    newChat: "Trò chuyện mới",
    syncing: "Đang đồng bộ",
    sourceGatewayLive: "Trực tiếp từ cổng",
    sourceLiveSync: "Đồng bộ tức thời",
    sourceLocalEstimate: "Ước tính cục bộ",
    sourceLocalHistory: "Lịch sử cục bộ",
    sourceStreaming: "Đang tạo",
    idle: "Đang chờ",
    idleFrom: "Đang chờ · {src}",
    running: "Đang chạy",
    runningFrom: "Đang chạy · {src}",
    runningFallback: "Đang thực hiện một bước",
    replying: "Đang trả lời",
    octopusTyping: "Hôm nay làm gì lớn nào?",
    octopusWaiting: "Đang chờ phản hồi…",
    octopusThinking: "Đang suy nghĩ…",
    octopusDeepThink: "Suy nghĩ sâu · {sec} giây",
    octopusIdea: "Hiểu rồi, bắt tay thôi!",
    octopusReplying: "Đang trả lời…",
    octopusReplySpeed: "Đang trả lời · {tps}",
    octopusReplyTurbo: "Tăng tốc · {tps}",
    octopusWaitConfirm: "Chờ bạn xác nhận!",
    octopusCompacting: "Đang nén bộ nhớ…",
    octopusSwitching: "Đang đổi tài khoản…",
    octopusSwitched: "Đã đổi tài khoản, chạy tiếp…",
    octopusToolFallback: "Gọi công cụ",
    octopusWorking: "Đang làm việc…",
    octopusRetrying: "Đang thử lại…",
    octopusErrQuota: "Hết hạn mức",
    octopusErrRate: "Giới hạn yêu cầu (429)",
    octopusErrCtx: "Ngữ cảnh đã đầy",
    octopusErrAuth: "Xác thực thất bại",
    octopusErrBusy: "Dịch vụ nguồn đang bận",
    octopusErrNet: "Mất kết nối mạng",
    octopusErrGeneric: "Yêu cầu thất bại",
    octopusSubagentSingle: "1 tác nhân phụ",
    octopusSubagentRunning: "1 tác nhân phụ đang chạy",
    octopusSubagentParallel: "{count} tác nhân phụ",
    octopusSubagentBadge: "+{count} tác nhân",
    inProgressTitle: "{label} (đang thực hiện)",
    currentSession: "Phiên hiện tại",
    contextSafeSuffix: " (giữ ngữ cảnh từ lượt hợp lệ gần nhất)",
    alertContextOverflow: "Giới hạn ngữ cảnh",
    alertQuotaExhausted: "Hết hạn mức",
    alertRateLimited: "Giới hạn yêu cầu (429)",
    alertAuthError: "Lỗi xác thực",
    alertServiceUnavailable: "Dịch vụ nguồn bận",
    alertNetworkError: "Lỗi mạng",
    alertCanceled: "Đã hủy",
    alertRetrying: "Đang thử lại",
    alertError: "Lỗi gần đây",
    ctxTitle: "Ngữ cảnh",
    ctxUsedPct: "Đã dùng {pct}",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "Còn lại",
    ctxDimSystem: "Hệ thống",
    ctxDimTools: "Công cụ",
    ctxDimMcp: "MCP",
    ctxDimSkills: "Kỹ năng",
    ctxDimMessages: "Tin nhắn",
    ctxDimUser: "Người dùng",
    ctxDimAssistant: "Trợ lý",
    ctxDimThinking: "Suy luận",
    ctxDimSummaries: "Tóm tắt",
    ctxDimAttachments: "Tệp đính kèm",
    ctxCompactTip: "Ngưỡng nén {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Lượng đầu vào",
    ctxUncachedInput: "Đầu vào không đệm",
    ctxCacheHit: "Trúng bộ nhớ đệm",
    ctxTurnOutput: "Đầu ra lượt này",
    ctxTurns: "Số lượt",
    ctxCompactLimit: "Ngưỡng nén",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Hạn mức tuần",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Tuần",
    usageFullWindow: "Còn nguyên hạn mức",
    usageExhaustedPrefix: "Đã hết · ",
    usageResetTodayAt: "Hôm nay {time}",
    usageActivePool: "Đang dùng",
    quotaPopTitle: "Hạn mức tài khoản",
    quotaPopFoot: "Tính riêng từng nhóm",
    quotaJumpDispatch: "Định tuyến & sử dụng ›",
    quotaClickTip: "Xem hạn mức và giờ đặt lại của từng nhóm",
    usageResetsIn: "Đặt lại sau {time}",
    usageResetsSoon: "Sắp đặt lại",
    usageRelayedTip: "Đang dùng {acc}",
    usageDurDayHour: "{d} ngày {h} giờ",
    usageDurDay: "{d} ngày",
    usageDurHourMin: "{h} giờ {m} phút",
    usageDurHour: "{h} giờ",
    usageDurMin: "{m} phút",
    turnShort: "{count} lượt",
    foldExpandTitle: "Mở rộng thanh trên",
    foldCollapseTitle: "Thu gọn thanh trên",
    foldTitle: "Tổng quan phiên",
    foldClickExpand: "Mở rộng",
    foldIO: "Vào / Ra",
    foldCache: "Trúng bộ nhớ đệm",
    foldUsageCost: "Tổng sử dụng / Chi phí",
    topFoldTitle: "Thu gọn thanh trên",
    privacyEnableTitle: "Ẩn email (riêng tư)",
    privacyDisableTitle: "Đã bật riêng tư (nhấp để hiện email)",
    dispatchAndUsage: "Định tuyến & sử dụng",
    routeModelLabel: "Mô hình được gọi",
    routeUpstream: "Đích gửi thực tế",
    routeResponse: "Mô hình phản hồi",
    routeUnknown: "Chưa ghi nhận",
    routeNotReported: "Dịch vụ nguồn không báo cáo",
    routeInternalModel: "Mã định danh nội bộ",
    relayAccountTip: "Ứng dụng {host} ⇄ Đang dùng {acc}",
    availableQuotaTip: "Hạn mức khả dụng {val}",
    totalUsage: "Tổng sử dụng",
    totalCost: "Tổng chi phí",
    turnCost: "Lượt này {val}",
    turnUsage: "Lượt này {val}",
    sessionCost: "Phiên {val}",
    tokenBreakdown: "Token",
    colTurn: "Lượt này",
    colSession: "Phiên",
    kvUsage: "Sử dụng",
    kvCost: "Chi phí",
    kvInput: "Đầu vào",
    kvOutput: "Đầu ra",
    kvCache: "Bộ nhớ đệm",
    kvTtft: "TTFT",
    kvDur: "Thời gian",
    kvSpeed: "Tốc độ",
    statTtft: "TTFT",
    statDur: "Thời gian",
    statSpeed: "Tốc độ",
    statAvg: "Trung bình",
    sessionAverages: "Trung bình phiên hiện tại",
    topCtxTitle: "Mức dùng ngữ cảnh (nhấp để xem chi tiết)",
    subagentHead: "Tác nhân phụ",
    subagentFoot: "Tổng tác nhân phụ",
    subagentRunning: "Tác nhân phụ đang chạy",
    subagentParallel: "{count} tác nhân",
    subagentLiveTitle: "{label} (chờ kết quả tác nhân phụ)",
    subagentPill: "{count} tác nhân phụ",
    subagentTriggerTitle: "Xem tác nhân phụ đang chạy ({count})",
    subagentActiveBadge: "{count} đang chạy",
    subagentDefaultName: "Tác nhân phụ",
    subagentStandbyDone: "Chờ / Hoàn tất",
    subagentPolicyGlobalDefault: "Mặc định chung",
    subagentPolicyGlobalInherit: "Theo phiên chính",
    subagentPolicyGlobalCustom: "Tùy chỉnh chung",
    subagentPolicyRoleRule: "Quy tắc vai trò",
    subagentTokenCount: "{count} Token",
    subagentUsageTip: "Tác nhân phụ đã dùng {val} Token",
    subagentCostTip: "Chi phí tác nhân phụ {val}",
    liveElapsed: "Đã qua {val}",
    inTitleFmt: "Không đệm {uncached} · Đọc đệm {cr} · Ghi đệm {cw}",
    uncachedNote: "Không đệm {val}",
    outThinking: "Gồm suy luận {val}",
    thinkNote: "Suy luận {val}",
    cacheHitShort: "Trúng {cr}",
    cacheWriteSuffix: " / Ghi {cw}",
    cacheWriteLabel: "G {val}",
    cacheWriteNote: "Ghi {val}",
    cacheHitPctNote: "Trúng {pct}%",
    cacheHitPctWriteNote: "Trúng {pct}% · G {cw}",
    cacheWriteOnlyNote: "Ghi",
    cacheHitRateSuffix: " · Tỷ lệ trúng {pct}%",
    turnCacheWriteTip: "Ghi bộ nhớ đệm lượt này {val}",
    sessCacheWriteTip: "Ghi bộ nhớ đệm cả phiên {val}",
    ttftAvgTip: "TTFT trung bình phiên {val}",
    ttftTip: "TTFT {val}",
    sessAvgTtftTip: "TTFT trung bình phiên {val}",
    tpsAvgTip: "Chưa có dữ liệu lượt này; dùng tốc độ phiên {val} tok/s",
    tpsTip: "Tốc độ đầu ra {val} tok/s",
    tpsEstTip: "Tốc độ ước tính sau khối đầu tiên ≈{val} tok/s",
    tpsWindowSuffix: " · Khoảng đo {win}",
    tpsE2eSuffix: " · Tốc độ hiệu dụng đầu cuối {e2e} tok/s",
    sessAvgTpsTip: "P50 tốc độ đầu ra phiên {val} tok/s",
    sessP50BothTip: "P50 tốc độ đầu ra phiên · Chính xác {exact} tok/s ({en}) · Ước tính ≈{est} tok/s ({esn})",
    sessP50ExactTip: "P50 tốc độ đầu ra phiên {val} tok/s ({n} mẫu chính xác)",
    sessP50EstTip: "P50 tốc độ đầu ra phiên ≈{val} tok/s ({n} mẫu ước tính)",
    durAvgSuffix: " (trung bình phiên)",
    durAvgTip: "Thời gian trung bình phiên {val}",
    durTip: "Tổng thời gian {val}",
    sessAvgDurTip: "Thời gian trung bình phiên {val}",
    usageSessTip: "Tổng phiên {val} Token",
    usageTurnTip: "Token lượt này theo thời gian thực",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count} lượt",
    reqs: "{count} lần gọi mô hình",
    reqsShort: "{count} lần gọi",
    stepsOnlyTitle: "Lượt của người dùng trong cuộc trò chuyện · {count}",
    reqsOnlyTitle: "Lần gọi mô hình trong cuộc trò chuyện · {count}",
    optDefaultMode: "Mô hình nhẹ mặc định",
    optLoading: "Đang tối ưu · Nhấp để dừng",
    optSuccess: "Đã tối ưu câu lệnh",
    optError: "Tối ưu thất bại · Nhấp để thử lại",
    optIdle: "Tối ưu câu lệnh",
    optAriaWithModel: "{title} ({model})",
    optStopped: "Đã dừng tối ưu",
    optEmptyInput: "Hãy nhập câu lệnh cần tối ưu",
    optEmptyResult: "Không nhận được câu lệnh tối ưu hợp lệ",
    optInputCleared: "Ô nhập đã trống; không điền kết quả",
    optInputChanged: "Giữ nguyên nội dung bạn vừa sửa",
    optCopiedFallback: "Không thể tự điền; đã sao chép câu lệnh tối ưu",
    optWriteFailed: "Không tự điền được, hãy thử lại",
    optAlreadyClear: "Câu lệnh đã rõ ràng",
    optDone: "Đã tối ưu câu lệnh",
    optUndoAction: "Hoàn tác",
    optRestored: "Đã khôi phục bản nháp gốc",
    optRestoreChanged: "Giữ nguyên nội dung bạn vừa sửa",
    optRestoreFailed: "Không khôi phục được bản nháp gốc",
    optFailed: "Tối ưu câu lệnh thất bại",
    optTimeout: "Tối ưu hết thời gian chờ (60 giây). Hãy kiểm tra kết nối Studio rồi thử lại.",
    optInputTooLong: "Câu lệnh quá dài (tối đa 24.000 ký tự / 32KB). Hãy rút gọn rồi thử lại.",
    errHudUnmounted: "HUD đã được gỡ",
    errBridgeNotReady: "Studio Bridge chưa sẵn sàng",
    errBridgeTimeout: "Yêu cầu đến Studio quá thời gian chờ",
    errParseReply: "Không phân tích được phản hồi: {err}",
    errRequestFailed: "Yêu cầu đến Studio thất bại",
    poolUnit: "1 Pro = 100%",
    poolTitle: "Hạn mức nhóm tài khoản",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "Nhóm tài khoản {name}",
    poolMembers: "Khả dụng {count}",
    poolActiveBadge: "Hoạt động",
    poolOffBadge: "Tạm dừng",
    poolReserve: "Giữ lại {n}% mỗi tài khoản",
    poolOffFoot: "Chưa trừ phần giữ lại · Tham khảo",
    poolFootCombined: "1 Pro = 100% · Theo nhóm",
    poolOff: "Đã tắt định tuyến · Chỉ tham khảo",
    poolMissing: "Chưa có dữ liệu hạn mức",
    poolDetail: "Xem chi tiết nhóm",
    sbPoolTitle: "Nhóm tài khoản",
    sbHostTitle: "Tài khoản ứng dụng",
    sbHostLabel: "Ứng dụng",
    sbHostQuotaLabel: "Hạn mức",
    sbExpand: "Mở rộng thẻ bên",
    sbCollapse: "Thu gọn thẻ bên",
    sbLauncherText: "Hạn mức",
    sbLauncherShowTip: "Hiện thẻ hạn mức bên",
    sbLauncherHideTip: "Ẩn thẻ hạn mức bên",
    sbSettingsTitle: "Cài đặt thẻ hạn mức bên",
    cfgTitleSidebar: "Thẻ hạn mức",
    cfgStateCollapse: "Thu gọn",
    cfgStateExpand: "Mở rộng",
    cfgVisibleOn: "Hiện",
    cfgVisibleOff: "Ẩn",
    cfgHideSidebar: "Ẩn thẻ",
    cfgContentLabel: "Nội dung hiện",
    cfgItemPool: "Nhóm",
    hostDisabled: "Đã tắt",
    hostExcluded: "Đã loại khỏi nhóm",
    cfgItemHost: "Ứng dụng",
    cfgItemHostQuota: "Hạn mức",
    cfgFamilyLabel: "Họ mô hình",
    cfgWindowLabel: "Kỳ",
    cfgFollow: "Tự động",
    cfgBoth: "Cả hai",
    cfgWinBoth: "5h + Tuần",
    cfgMembers: "Khả dụng",
    cfgSyncHint: "Đồng bộ với Studio",
    cfgSaveFailed: "Không lưu được cài đặt hiển thị",
    fileRevealFinder: "Hiện trong Finder",
    fileRevealExplorer: "Hiện trong Trình khám phá tệp",
    fileRevealManager: "Hiện trong Trình quản lý tệp",
    fileOpen: "Mở",
    fileOpenProtected: "Được bảo vệ · Mở qua {manager}",
    fileOpenWith: "Mở bằng",
    fileOpenWithLoading: "Đang tải ứng dụng…",
    fileOpenWithEmpty: "Không có ứng dụng liên kết",
    fileDefaultTag: "Mặc định",
    fileCopy: "Sao chép tệp",
    fileCopyAll: "Sao chép mọi tệp của tin nhắn ({count})",
    fileCopyPath: "Sao chép đường dẫn",
    fileCopyContent: "Sao chép nội dung tệp",
    fileSaveAs: "Lưu thành…",
    fileLoadingMeta: "Đang kiểm tra…",
    fileNotFoundBadge: "Không tìm thấy",
    fileNotFoundHint: "Tệp đã di chuyển hoặc không tồn tại. Bạn vẫn có thể sao chép đường dẫn.",
    fileShiftHint: "Shift+nhấp chuột phải để mở menu gốc",
    fileActionFailed: "Thao tác tệp thất bại",
    fileFinderName: "Finder",
    fileExplorerName: "Trình khám phá tệp",
    fileManagerName: "Trình quản lý tệp",
    optPresetMinimal: "Ngắn gọn",
    optPresetMinimalDesc: "1-3 câu đi thẳng vào ý",
    optPresetEngineering: "Lập trình đúng phạm vi",
    optPresetEngineeringDesc: "Tái sử dụng, không sửa ngoài phạm vi",
    optPresetBugfix: "Sửa tận gốc",
    optPresetBugfixDesc: "Không vá tạm",
    optPresetReview: "Chỉ rà soát",
    optPresetReviewDesc: "Chỉ xem, không sửa mã",
    optPresetUi: "UI và tương tác",
    optPresetUiDesc: "Bố cục, sáng/tối, thích ứng màn hình",
    optPresetWriting: "Viết giản dị",
    optPresetWritingDesc: "Rõ ý, không sáo rỗng",
    optPresetAria: "Mẫu tình huống cho câu lệnh",
    optPresetTip: "Mẫu tình huống (có thể kết hợp)",
    optPresetActiveTip: "Mẫu tình huống (đã chọn {count})",
    optPresetCustomTip: "Mẫu tình huống (đang dùng câu lệnh tùy chỉnh Studio, có thể kết hợp)",
    optPresetDefaultTip: "Mẫu tình huống (đang dùng câu lệnh mặc định, có thể kết hợp)",
    optPresetTitle: "Mẫu tình huống",
    optPresetCount: "Đã chọn {count}",
    optPresetCustom: "Tùy chỉnh",
    optPresetCustomHint: "Đang dùng câu lệnh tùy chỉnh đã lưu trong Studio. Bạn có thể kết hợp với các tình huống bên dưới.",
    optPresetDefault: "Mặc định",
    optPresetDefaultHint: "Dùng câu lệnh mặc định khi chưa chọn tình huống. Bạn có thể chọn nhiều tình huống để kết hợp.",
    optPresetClear: "Bỏ chọn",
    optPresetReset: "Dùng mặc định",
    optPresetCustomCombine: "Có thể kết hợp",
    optPresetCombine: "Có thể kết hợp",
    optPresetModelTip: "Đổi mô hình tối ưu hoặc câu lệnh tùy chỉnh trong Cấu hình ứng dụng khách của Studio",
    optPresetRun: "Tối ưu ngay",
    strategyFailover: "Dự phòng",
    strategyResetFirst: "Đặt lại sớm",
    strategySticky: "Giữ phiên",
    strategyRoundRobin: "Cân bằng",
    strategyOfficialDirect: "Kết nối chính thức",
    strategyGatewayRelay: "Chuyển tiếp qua cổng",
    routeWeeklyReset: "Ưu tiên hạn mức tuần đặt lại sớm nhất",
    routeSessionBinding: "Giữ tài khoản đã gắn với phiên",
    routeNewBinding: "Gắn tài khoản cho phiên mới",
    routeModelScope: "Đổi tài khoản tạm theo quyền mô hình",
    routeHostAccount: "Dùng tài khoản hiện tại của ứng dụng",
    routeRelayOff: "Tắt chuyển tiếp · tài khoản ứng dụng",
    routeSchedulingOff: "Tắt định tuyến · tài khoản ứng dụng",
    routeSingleAccount: "Kết nối trực tiếp bằng một tài khoản",
    routeKeepBackup: "Giữ chuyển tiếp dự phòng",
    routeRetryBackup: "Thử lại · tài khoản dự phòng tiếp theo",
    routePrimaryRestored: "Đã phục hồi và quay về tài khoản chính",
    routeUnbound: "Tác vụ nhẹ · không liên kết",
    routeParentBinding: "Theo tài khoản phiên chính",
    routeLoadBalanced: "Luân phiên để cân bằng tải",
    routeRetryBalanced: "Thử lại · cân bằng tải",
    routeCooldown: "Tất cả đang nghỉ · dùng dự phòng",
    routeRecoveryProbe: "Thăm dò khôi phục",
    routeCandidate: "Phân bổ theo thứ tự ứng viên",
    routeFailover: "Tài khoản chính không khả dụng · dùng dự phòng",
    routeHandledBy: "Do tài khoản xử lý",
    routePoolRelay: "Chuyển tiếp giữa tài khoản trong nhóm",
    routeProvider: "Cổng đã chuyển đổi và định tuyến đến nhà cung cấp",
    routeRetried: "{reason} (đã thử lại {count} lần)",
  };

  HUD_I18N["ru"] = {
    newChat: "Новый чат",
    syncing: "Синхронизация",
    sourceGatewayLive: "Шлюз онлайн",
    sourceLiveSync: "Синхронизация онлайн",
    sourceLocalEstimate: "Локальная оценка",
    sourceLocalHistory: "Локальная история",
    sourceStreaming: "Генерация",
    idle: "Ожидание",
    idleFrom: "Ожидание · {src}",
    running: "Выполняется",
    runningFrom: "Выполняется · {src}",
    runningFallback: "Выполняется шаг сеанса",
    replying: "Отвечает",
    octopusTyping: "Что задумали?",
    octopusWaiting: "Жду ответа…",
    octopusThinking: "Думаю…",
    octopusDeepThink: "Думаю глубже · {sec} с",
    octopusIdea: "Есть идея, за дело!",
    octopusReplying: "Отвечаю…",
    octopusReplySpeed: "Отвечаю · {tps}",
    octopusReplyTurbo: "Турбо · {tps}",
    octopusWaitConfirm: "Нужно ваше подтверждение!",
    octopusCompacting: "Навожу порядок в памяти…",
    octopusSwitching: "Меняю аккаунт…",
    octopusSwitched: "Аккаунт сменён, продолжаю…",
    octopusToolFallback: "Вызов инструмента",
    octopusWorking: "Работаю…",
    octopusRetrying: "Пробую снова…",
    octopusErrQuota: "Квота исчерпана",
    octopusErrRate: "Лимит частоты (429)",
    octopusErrCtx: "Контекст заполнен",
    octopusErrAuth: "Сбой авторизации",
    octopusErrBusy: "Сервис занят",
    octopusErrNet: "Связь потеряна",
    octopusErrGeneric: "Ошибка запроса",
    octopusSubagentSingle: "1 субагент",
    octopusSubagentRunning: "1 субагент в работе",
    octopusSubagentParallel: "{count} субагентов",
    octopusSubagentBadge: "+{count} агентов",
    inProgressTitle: "{label} (выполняется)",
    currentSession: "Текущий чат",
    contextSafeSuffix: " (сохранён контекст последнего корректного хода)",
    alertContextOverflow: "Предел контекста",
    alertQuotaExhausted: "Квота исчерпана",
    alertRateLimited: "Лимит частоты (429)",
    alertAuthError: "Сбой авторизации",
    alertServiceUnavailable: "Сервис занят",
    alertNetworkError: "Ошибка сети",
    alertCanceled: "Отменено",
    alertRetrying: "Повторная попытка",
    alertError: "Недавняя ошибка",
    ctxTitle: "Контекст",
    ctxUsedPct: "Использовано {pct}",
    ctxRatioTokens: "{used} / {limit}",
    ctxFree: "Свободно",
    ctxDimSystem: "Система",
    ctxDimTools: "Инструменты",
    ctxDimMcp: "MCP",
    ctxDimSkills: "Навыки",
    ctxDimMessages: "Сообщения",
    ctxDimUser: "Пользователь",
    ctxDimAssistant: "Ассистент",
    ctxDimThinking: "Рассуждения",
    ctxDimSummaries: "Сводки",
    ctxDimAttachments: "Вложения",
    ctxCompactTip: "Порог сжатия {val}",
    ctxAttachments: "{count} ({tok})",
    ctxInputLevel: "Объём ввода",
    ctxUncachedInput: "Ввод без кэша",
    ctxCacheHit: "Попадание в кэш",
    ctxTurnOutput: "Вывод за ход",
    ctxTurns: "Ходы",
    ctxCompactLimit: "Порог сжатия",
    usageFamilyGemini: "Gemini",
    usageFamilyClaude: "Claude",
    usageWeeklyLimit: "Недельная квота",
    usageFiveHourShort: "5h",
    usageWeeklyShort: "Нед.",
    usageFullWindow: "Квота не потрачена",
    usageExhaustedPrefix: "Исчерпана · ",
    usageResetTodayAt: "Сегодня {time}",
    usageActivePool: "В работе",
    quotaPopTitle: "Квота аккаунта",
    quotaPopFoot: "Учёт отдельно по пулам",
    quotaJumpDispatch: "Маршрутизация и расход ›",
    quotaClickTip: "Показать квоты пулов и время сброса",
    usageResetsIn: "Сброс через {time}",
    usageResetsSoon: "Скоро сброс",
    usageRelayedTip: "Обслуживает {acc}",
    usageDurDayHour: "{d} дн. {h} ч",
    usageDurDay: "{d} дн.",
    usageDurHourMin: "{h} ч {m} мин",
    usageDurHour: "{h} ч",
    usageDurMin: "{m} мин",
    turnShort: "{count} ходов",
    foldExpandTitle: "Развернуть верхнюю панель",
    foldCollapseTitle: "Свернуть верхнюю панель",
    foldTitle: "Обзор сеанса",
    foldClickExpand: "Развернуть",
    foldIO: "Ввод / Вывод",
    foldCache: "Попадание в кэш",
    foldUsageCost: "Расход / Стоимость",
    topFoldTitle: "Свернуть верхнюю панель",
    privacyEnableTitle: "Скрыть почту аккаунта (приватность)",
    privacyDisableTitle: "Приватность включена (нажмите, чтобы показать почту)",
    dispatchAndUsage: "Маршрутизация и расход",
    routeModelLabel: "Запрошенная модель",
    routeUpstream: "Отправлено",
    routeResponse: "Модель ответа",
    routeUnknown: "Не записано",
    routeNotReported: "Сервис не сообщил",
    routeInternalModel: "Внутренний идентификатор",
    relayAccountTip: "Клиент {host} ⇄ Обслуживает {acc}",
    availableQuotaTip: "Доступная квота {val}",
    totalUsage: "Общий расход",
    totalCost: "Общая стоимость",
    turnCost: "За ход {val}",
    turnUsage: "За ход {val}",
    sessionCost: "За сеанс {val}",
    tokenBreakdown: "Токены",
    colTurn: "За ход",
    colSession: "За сеанс",
    kvUsage: "Расход",
    kvCost: "Стоимость",
    kvInput: "Ввод",
    kvOutput: "Вывод",
    kvCache: "Кэш",
    kvTtft: "TTFT",
    kvDur: "Время",
    kvSpeed: "Скорость",
    statTtft: "TTFT",
    statDur: "Время",
    statSpeed: "Скорость",
    statAvg: "Среднее",
    sessionAverages: "Средние значения текущего сеанса",
    topCtxTitle: "Расход контекста (нажмите для подробностей)",
    subagentHead: "Субагенты",
    subagentFoot: "Итого по субагентам",
    subagentRunning: "Субагент в работе",
    subagentParallel: "{count} агентов",
    subagentLiveTitle: "{label} (ожидание результата субагента)",
    subagentPill: "{count} субагентов",
    subagentTriggerTitle: "Показать работающих субагентов ({count})",
    subagentActiveBadge: "В работе: {count}",
    subagentDefaultName: "Субагент",
    subagentStandbyDone: "Ожидание / Готово",
    subagentPolicyGlobalDefault: "Общие по умолчанию",
    subagentPolicyGlobalInherit: "Как в основном сеансе",
    subagentPolicyGlobalCustom: "Задано глобально",
    subagentPolicyRoleRule: "Правило роли",
    subagentTokenCount: "Токены · {count}",
    subagentUsageTip: "Токены субагентов: {val}",
    subagentCostTip: "Стоимость работы субагентов {val}",
    liveElapsed: "Прошло {val}",
    inTitleFmt: "Без кэша {uncached} · Чтение кэша {cr} · Запись кэша {cw}",
    uncachedNote: "Без кэша {val}",
    outThinking: "С рассуждениями {val}",
    thinkNote: "Рассуждения {val}",
    cacheHitShort: "Из кэша {cr}",
    cacheWriteSuffix: " / Запись {cw}",
    cacheWriteLabel: "З {val}",
    cacheWriteNote: "Запись {val}",
    cacheHitPctNote: "Из кэша {pct}%",
    cacheHitPctWriteNote: "Из кэша {pct}% · З {cw}",
    cacheWriteOnlyNote: "Запись",
    cacheHitRateSuffix: " · Доля попаданий {pct}%",
    turnCacheWriteTip: "Запись в кэш за ход {val}",
    sessCacheWriteTip: "Запись в кэш за сеанс {val}",
    ttftAvgTip: "Средний TTFT сеанса {val}",
    ttftTip: "TTFT {val}",
    sessAvgTtftTip: "Средний TTFT сеанса {val}",
    tpsAvgTip: "Данных за ход нет; скорость вывода за сеанс {val} tok/s",
    tpsTip: "Скорость вывода {val} tok/s",
    tpsEstTip: "Оценка скорости после первого блока ≈{val} tok/s",
    tpsWindowSuffix: " · Окно {win}",
    tpsE2eSuffix: " · Сквозная эффективная скорость {e2e} tok/s",
    sessAvgTpsTip: "P50 скорости вывода за сеанс {val} tok/s",
    sessP50BothTip: "P50 скорости сеанса · Измерено {exact} tok/s ({en}) · Оценка ≈{est} tok/s ({esn})",
    sessP50ExactTip: "P50 скорости сеанса {val} tok/s (замеры: {n})",
    sessP50EstTip: "P50 скорости сеанса ≈{val} tok/s (оценки: {n})",
    durAvgSuffix: " (среднее за сеанс)",
    durAvgTip: "Среднее время за сеанс {val}",
    durTip: "Общее время {val}",
    sessAvgDurTip: "Среднее время за сеанс {val}",
    usageSessTip: "Токены за сеанс: {val}",
    usageTurnTip: "Расход токенов за ход",
    stepsBoth: "{stepsText} · {reqsText}",
    stepsBothTitle: "{stepsText}, {reqsText}",
    steps: "{count} ходов",
    reqs: "{count} вызовов модели",
    reqsShort: "{count} вызовов",
    stepsOnlyTitle: "Ходы пользователя в этом диалоге · {count}",
    reqsOnlyTitle: "Вызовы модели в этом диалоге · {count}",
    optDefaultMode: "Лёгкая модель по умолчанию",
    optLoading: "Улучшение · Стоп",
    optSuccess: "Промпт улучшен",
    optError: "Сбой · Повторить",
    optIdle: "Улучшить промпт",
    optAriaWithModel: "{title} ({model})",
    optStopped: "Улучшение остановлено",
    optEmptyInput: "Сначала введите промпт",
    optEmptyResult: "Корректный результат улучшения не получен",
    optInputCleared: "Поле очищено; результат не вставлен",
    optInputChanged: "Сохранён текст, который вы изменили",
    optCopiedFallback: "Не удалось вставить; результат скопирован",
    optWriteFailed: "Не удалось вставить; попробуйте ещё раз",
    optAlreadyClear: "Промпт уже понятен",
    optDone: "Промпт улучшен",
    optUndoAction: "Отменить",
    optRestored: "Исходный черновик восстановлен",
    optRestoreChanged: "Сохранён текст, который вы изменили",
    optRestoreFailed: "Не удалось восстановить черновик",
    optFailed: "Не удалось улучшить промпт",
    optTimeout: "Улучшение превысило время ожидания (60 с). Проверьте подключение Studio и повторите попытку.",
    optInputTooLong: "Промпт слишком длинный (не более 24 000 символов / 32KB). Сократите его и повторите попытку.",
    errHudUnmounted: "HUD выгружен",
    errBridgeNotReady: "Studio Bridge ещё не готов",
    errBridgeTimeout: "Превышено время ожидания запроса к Studio",
    errParseReply: "Не удалось разобрать ответ: {err}",
    errRequestFailed: "Ошибка запроса к Studio",
    poolUnit: "1 Pro = 100%",
    poolTitle: "Квота пула аккаунтов",
    poolLabel: "{name}",
    poolShortLabel: "{name}",
    poolFullName: "Пул аккаунтов {name}",
    poolMembers: "Доступно: {count}",
    poolActiveBadge: "Активен",
    poolOffBadge: "Пауза",
    poolReserve: "Резерв {n}% на аккаунт",
    poolOffFoot: "Резерв не вычтен · Справочно",
    poolFootCombined: "1 Pro = 100% · По пулам",
    poolOff: "Маршрутизация отключена · Справочно",
    poolMissing: "Нет данных о квоте",
    poolDetail: "Показать сведения о пуле",
    sbPoolTitle: "Пул аккаунтов",
    sbHostTitle: "Аккаунт клиента",
    sbHostLabel: "Клиент",
    sbHostQuotaLabel: "Квота",
    sbExpand: "Развернуть боковую карточку",
    sbCollapse: "Свернуть боковую карточку",
    sbLauncherText: "Квота",
    sbLauncherShowTip: "Показать боковую карточку квот",
    sbLauncherHideTip: "Скрыть боковую карточку квот",
    sbSettingsTitle: "Настроить боковую карточку квот",
    cfgTitleSidebar: "Карточка квот",
    cfgStateCollapse: "Кратко",
    cfgStateExpand: "Полно",
    cfgVisibleOn: "Показать",
    cfgVisibleOff: "Скрыть",
    cfgHideSidebar: "Скрыть карточку",
    cfgContentLabel: "Что показывать",
    cfgItemPool: "Пул",
    hostDisabled: "Отключён",
    hostExcluded: "Исключён",
    cfgItemHost: "Клиент",
    cfgItemHostQuota: "Квота",
    cfgFamilyLabel: "Семейство",
    cfgWindowLabel: "Период",
    cfgFollow: "Авто",
    cfgBoth: "Оба",
    cfgWinBoth: "5h + Нед.",
    cfgMembers: "Доступно",
    cfgSyncHint: "Синхронизация со Studio",
    cfgSaveFailed: "Не удалось сохранить настройки вида",
    fileRevealFinder: "Показать в Finder",
    fileRevealExplorer: "Показать в Проводнике",
    fileRevealManager: "Показать в папке",
    fileOpen: "Открыть",
    fileOpenProtected: "Защищён · Через {manager}",
    fileOpenWith: "Открыть с помощью",
    fileOpenWithLoading: "Загрузка приложений…",
    fileOpenWithEmpty: "Нет связанных приложений",
    fileDefaultTag: "По умолчанию",
    fileCopy: "Копировать файл",
    fileCopyAll: "Копировать все ({count})",
    fileCopyPath: "Копировать путь",
    fileCopyContent: "Копировать содержимое файла",
    fileSaveAs: "Сохранить как…",
    fileLoadingMeta: "Проверяем…",
    fileNotFoundBadge: "Нет файла",
    fileNotFoundHint: "Файл перемещён или отсутствует. Путь всё ещё можно скопировать.",
    fileShiftHint: "Shift+правый клик — системное меню",
    fileActionFailed: "Не удалось выполнить действие с файлом",
    fileFinderName: "Finder",
    fileExplorerName: "Проводник",
    fileManagerName: "Файловый менеджер",
    optPresetMinimal: "Очень кратко",
    optPresetMinimalDesc: "1-3 предложения",
    optPresetEngineering: "В рамках задачи",
    optPresetEngineeringDesc: "Переиспользовать код",
    optPresetBugfix: "Исправить сбой",
    optPresetBugfixDesc: "Устранить причину",
    optPresetReview: "Проверка кода",
    optPresetReviewDesc: "Без изменений",
    optPresetUi: "UI и UX",
    optPresetUiDesc: "Макет и темы в тон",
    optPresetWriting: "Писать понятно",
    optPresetWritingDesc: "Прямо, без штампов",
    optPresetAria: "Сценарии для промпта",
    optPresetTip: "Сценарии (можно сочетать)",
    optPresetActiveTip: "Сценарии (выбрано: {count})",
    optPresetCustomTip: "Сценарии (активен свой промпт Studio, можно сочетать)",
    optPresetDefaultTip: "Сценарии (активен стандартный промпт, можно сочетать)",
    optPresetTitle: "Сценарии",
    optPresetCount: "Выбрано: {count}",
    optPresetCustom: "Свой",
    optPresetCustomHint: "Сейчас используется ваш промпт из Studio. К нему можно добавить сценарии ниже.",
    optPresetDefault: "Стандартный",
    optPresetDefaultHint: "Если сценарии не выбраны, используется стандартный промпт. Можно сочетать несколько сценариев.",
    optPresetClear: "Снять выбор",
    optPresetReset: "По умолчанию",
    optPresetCustomCombine: "Можно сочетать",
    optPresetCombine: "Можно сочетать",
    optPresetModelTip: "Измените модель улучшения или свой промпт в настройках клиента Studio",
    optPresetRun: "Улучшить",
    strategyFailover: "Резерв",
    strategyResetFirst: "По сбросу",
    strategySticky: "Привязка",
    strategyRoundRobin: "Баланс",
    strategyOfficialDirect: "Официальный канал",
    strategyGatewayRelay: "Через шлюз",
    routeWeeklyReset: "Сначала самый ранний недельный сброс",
    routeSessionBinding: "Сохранить привязку сеанса",
    routeNewBinding: "Новая привязка сеанса",
    routeModelScope: "Временно сменить аккаунт по доступу к модели",
    routeHostAccount: "Использовать текущий аккаунт клиента",
    routeRelayOff: "Ретрансляция отключена · аккаунт клиента",
    routeSchedulingOff: "Маршрутизация отключена · аккаунт клиента",
    routeSingleAccount: "Прямое подключение с одним аккаунтом",
    routeKeepBackup: "Сохранить резервный канал",
    routeRetryBackup: "Повтор · следующий резерв",
    routePrimaryRestored: "Основной аккаунт восстановлен, вернулись к нему",
    routeUnbound: "Лёгкая задача · без привязки",
    routeParentBinding: "Использовать аккаунт родительского сеанса",
    routeLoadBalanced: "Распределение нагрузки по кругу",
    routeRetryBalanced: "Повтор · балансировка нагрузки",
    routeCooldown: "Все ждут восстановления · резерв",
    routeRecoveryProbe: "Проверка восстановления",
    routeCandidate: "По порядку кандидатов",
    routeFailover: "Основной аккаунт недоступен · резерв",
    routeHandledBy: "Обработано аккаунтом",
    routePoolRelay: "Передача между аккаунтами пула",
    routeProvider: "Шлюз преобразовал запрос и направил его провайдеру",
    routeRetried: "{reason} ({count} повторов)",
  };

  HUD_PLURALS["ru"] = {
    octopusSubagentBadge: { one: "+{count} агент", few: "+{count} агента" },
    octopusSubagentParallel: { one: "{count} субагент", few: "{count} субагента" },
    reqs: { one: "{count} вызов модели", few: "{count} вызова модели" },
    reqsShort: { one: "{count} вызов", few: "{count} вызова" },
    routeRetried: { one: "{reason} ({count} повтор)", few: "{reason} ({count} повтора)" },
    steps: { one: "{count} ход", few: "{count} хода" },
    subagentParallel: { one: "{count} агент", few: "{count} агента" },
    subagentPill: { one: "{count} субагент", few: "{count} субагента" },
    turnShort: { one: "{count} ход", few: "{count} хода" },
  };

  var MODEL_TRIGGER_SELECTOR = 'button[data-testid="model-selector-trigger"]';
  var PERMISSION_TRIGGER_SELECTOR = 'button[data-testid="permissions-selector-trigger"]';
  var COMPOSER_CARD_SELECTOR = '.surface-composer-card, [data-testid="agent-input-box"]';
  var HUD_ATTR = "data-studio-hud";
  var HUD_TOP_ATTR = "data-studio-hud-top";
  var STYLE_ID = "agy-studio-hud-style";
  var COLLAPSE_STORAGE_KEY = "agy_studio_hud_top_collapsed";
  var PRIVACY_STORAGE_KEY = "agy_studio_hud_privacy";
  var COMPACT_BREAKPOINT = 380;
  var NARROW_BREAKPOINT = 520;
  var MEDIUM_BREAKPOINT = 680;
  var BREAKPOINT_HYSTERESIS = 16;
  var REMOUNT_DEBOUNCE_MS = 24;
  var EDIT_SELECTION_SETTLE_MS = 16;
  var EDIT_COMMIT_SETTLE_MS = 24;
  var LIVE_PULSE_MS = 280;
  var METRICS_POLL_MS = 1200;
  var STREAM_STALE_MS = 2200;
  var USER_IDLE_MS = 60000;
  var IDLE_POLL_STRIDE = 3;

  function readCollapsedPref() {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        var raw = window.localStorage.getItem(COLLAPSE_STORAGE_KEY);
        return raw === "1" || raw === "true";
      }
    } catch (_) {
      // 忽略受限环境 localStorage 读取异常，默认展开
    }
    return false;
  }

  function writeCollapsedPref(collapsed) {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        window.localStorage.setItem(COLLAPSE_STORAGE_KEY, collapsed ? "1" : "0");
      }
    } catch (_) {
      // 忽略写入异常
    }
  }

  function readPrivacyPref() {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        var raw = window.localStorage.getItem(PRIVACY_STORAGE_KEY);
        if (raw === "1" || raw === "true") return true;
        if (raw === "0" || raw === "false") return false;
      }
    } catch (_) {
      // 忽略受限环境 localStorage 读取异常，回退跟随宿主偏好
    }
    return null;
  }

  function writePrivacyPref(enabled) {
    try {
      if (typeof window !== "undefined" && window.localStorage) {
        window.localStorage.setItem(PRIVACY_STORAGE_KEY, enabled ? "1" : "0");
      }
    } catch (_) {
      // 忽略写入异常
    }
  }

  // 若存在旧版实例，先执行幂等卸载清理，保证热重载无残留监听与 DOM
  if (typeof window.__studioHudUnmount === "function") {
    try {
      window.__studioHudUnmount();
    } catch (_) {
      // 忽略旧实例卸载异常
    }
  }

  var state = {
    unmounted: false,
    language: readInitialHudLang(),
    i18nBindings: [],
    reqSeq: 0,
    metricsGen: 0,
    appearanceGen: 0,
    octopusMode: "",
    octopusThemeKey: "",
    composerPet: null,
    petHash: "",
    petLocale: "",
    reduceMotion: false,
    octopus: null,
    octopusProgress: null,
    fileActionsEnabled: true,
    fileActionsPlatform: "",
    fileMenu: null,
    lastAppliedAt: 0,
    lastUserActiveAt: Date.now(),
    pollTickCount: 0,
    pending: new Map(),
    metrics: null,
    lastSubagentRenderKey: "",
    lastSubagentStructKey: "",
    pendingSubagentRender: null,
    lastQuotaState: null,
    quotaRefreshTimer: null,
    lastHostRunning: false,
    lastHostPrivacy: false,
    manualPrivacy: readPrivacyPref(),
    cachedAccountNavPrivacy: null,
    lastNativeCtxVisible: false,
    lastConversationId: "",
    lastHref: window.location.href,
    lastDomCtxWin: "",
    lastModelText: "",
    hudFitTier: 0,
    hudFitInitialized: false,
    hostReservedWidth: 0,
    hostReservedSig: "",
    hudPieceWidths: null,
    lastCompactFooterW: 0,
    lastWindowHeight: typeof window !== "undefined" ? (window.innerHeight || 0) : 0,
    topCollapsed: readCollapsedPref(),
    optimizeByConv: new Map(),
    remountTimer: null,
    switchTimer: null,
    livePulseTimer: null,
    sendTimer: null,
    pollTimer: null,
    statusTimer: null,
    retryBridgeTimer: null,
    perfPopTimer: null,
    foldPopOpenTimer: null,
    foldPopCloseTimer: null,
    suppressFoldHover: false,
    collapsedAtMs: 0,
    liveDurationTimer: null,
    liveTimerAnchor: null,
    liveLatencyBase: null,
    rafId: 0,
    rafFallback: false,
    themeRafId: 0,
    themeSyncDirty: false,
    pendingRenderData: null,
    observer: null,
    themeObserver: null,
    themeInput: null,
    resizeObserver: null,
    observedFooter: null,
    hudEl: null,
    topEl: null,
    styleSheet: null,
    els: null,
    eventsBound: false,
    historyPatched: false,
    origPushState: null,
    origReplaceState: null,
    patchedPushState: null,
    patchedReplaceState: null
  };


  var HUD_EMAIL_RE = /[A-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Z0-9-]+(?:\.[A-Z0-9-]+)+/gi;

  function maskHudEmail(email) {
    var value = String(email === undefined || email === null ? "" : email).trim();
    if (!value) {
      return "";
    }
    var atIndex = value.indexOf("@");
    if (atIndex <= 0) {
      return value;
    }
    var prefix = value.slice(0, atIndex);
    if (prefix.indexOf("***") >= 0) {
      return value;
    }
    // 与 Studio 的 kit.MaskEmail 一致，保留用于区分账号的尾号。
    var name = Array.from(prefix);
    var n = name.length;
    var head = n >= 10 ? 4 : n >= 7 ? 3 : Math.min(2, Math.floor(n / 2));
    var tail = n >= 10 ? 3 : Math.min(2, Math.floor((n - 1) / 2));
    return name.slice(0, head).join("") + "***" + name.slice(n - tail).join("") + value.slice(atIndex);
  }

  function maskHudTextEmails(text, enabled) {
    if (!enabled || !text) {
      return text;
    }
    return String(text).replace(HUD_EMAIL_RE, function (matched) {
      return maskHudEmail(matched);
    });
  }

  function readHostHideAccountPrefFromFiber(anchorNode) {
    if (!anchorNode || typeof Object.keys !== "function") {
      return null;
    }
    try {
      var keys = Object.keys(anchorNode);
      var fiberKey = "";
      for (var i = 0; i < keys.length; i += 1) {
        if (keys[i].indexOf("__reactFiber$") === 0) {
          fiberKey = keys[i];
          break;
        }
      }
      if (!fiberKey) {
        return null;
      }
      var cur = anchorNode[fiberKey];
      for (var depth = 0; cur && depth < 96; depth += 1, cur = cur.return) {
        var props = cur.memoizedProps;
        var val = props && props.value;
        if (!val || typeof val !== "object") {
          continue;
        }
        var prefState = typeof val.getState === "function" ? val.getState() : val;
        if (prefState && typeof prefState.getPrefValue === "function") {
          var pref = prefState.getPrefValue("hideAccountInfo");
          if (typeof pref === "boolean") {
            return pref;
          }
          if (pref === "true" || pref === "false") {
            return pref === "true";
          }
          return false;
        }
      }
    } catch (_) {
      // 忽略宿主 Fiber 读取异常
    }
    return null;
  }

  function readHostAccountNavPrivacy() {
    if (typeof document === "undefined" || typeof document.querySelector !== "function") {
      return state.cachedAccountNavPrivacy === true;
    }
    try {
      var navBtn = document.querySelector('[data-testid="settings-nav-item-Account"]');
      if (!navBtn) {
        return state.cachedAccountNavPrivacy === true;
      }
      var hasImg = typeof navBtn.querySelector === "function" && Boolean(navBtn.querySelector("img"));
      var text = typeof navBtn.textContent === "string" ? navBtn.textContent.trim() : "";
      var hidden = !hasImg && text === "Account";
      state.cachedAccountNavPrivacy = hidden;
      return hidden;
    } catch (_) {
      return state.cachedAccountNavPrivacy === true;
    }
  }

  function detectHostPrivacyMode(data) {
    if (typeof state.manualPrivacy === "boolean") {
      return state.manualPrivacy;
    }
    var explicit = data ? pick(data, "privacy_mode", "privacyMode") : undefined;
    if (typeof explicit === "boolean") {
      return explicit;
    }
    var fiberAnchor = state.observedFooter || (typeof document !== "undefined" ? document.body : null);
    var fromFiber = readHostHideAccountPrefFromFiber(fiberAnchor);
    if (fromFiber !== null) {
      return fromFiber;
    }
    return readHostAccountNavPrivacy();
  }

  function pick(obj) {
    if (!obj || typeof obj !== "object") {
      return undefined;
    }
    for (var i = 1; i < arguments.length; i++) {
      var k = arguments[i];
      if (Object.prototype.hasOwnProperty.call(obj, k) && obj[k] !== undefined && obj[k] !== null) {
        return obj[k];
      }
    }
    return undefined;
  }

  function numVal(v, fallback) {
    var n = Number(v);
    return Number.isFinite(n) ? n : fallback;
  }

  function formatTokens(n) {
    var v = Math.max(0, numVal(n, 0));
    if (v >= 1000000) {
      return (v / 1000000).toFixed(v >= 10000000 ? 1 : 2).replace(/\.0+$/, "") + "M";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(v >= 100000 ? 0 : 1).replace(/\.0$/, "") + "K";
    }
    return String(Math.round(v));
  }

  function formatCost(usd) {
    var v = Math.max(0, numVal(usd, 0));
    return "$" + v.toFixed(2);
  }

  function formatDurationMs(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "-";
    }
    if (v >= 60000) {
      var totalSeconds = Math.round(v / 1000);
      return Math.floor(totalSeconds / 60) + "m " + (totalSeconds % 60) + "s";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + " s";
    }
    return Math.round(v) + " ms";
  }

  function formatCompactTps(tps) {
    return (tps >= 100 ? Math.round(tps) : tps.toFixed(1)) + " t/s";
  }

  function formatCompactLatency(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v <= 0) {
      return "--";
    }
    if (v >= 60000) {
      return (v / 60000).toFixed(1) + "m";
    }
    if (v >= 1000) {
      return (v / 1000).toFixed(2) + "s";
    }
    return Math.round(v) + "ms";
  }

  function formatLiveDurationCompact(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m" + (secs < 10 ? "0" : "") + secs + "s";
    }
    return (v / 1000).toFixed(2) + "s";
  }

  function formatLiveDurationPopover(ms) {
    var v = Math.max(0, numVal(ms, 0));
    if (v >= 60000) {
      var mins = Math.floor(v / 60000);
      var secs = Math.floor((v % 60000) / 1000);
      return mins + "m " + secs + "s";
    }
    return (v / 1000).toFixed(2) + " s";
  }

  function setTextIfChanged(node, text) {
    if (!node) {
      return;
    }
    var next = text === undefined || text === null ? "" : String(text);
    if (node.textContent !== next) {
      node.textContent = next;
    }
  }

  function setClassFlag(node, className, active) {
    if (!node || !node.classList) {
      return;
    }
    if (active) {
      node.classList.add(className);
    } else {
      node.classList.remove(className);
    }
  }

  var hudColorProbeCtx = null;

  function getHudColorProbeCtx() {
    if (hudColorProbeCtx !== null) {
      return hudColorProbeCtx || null;
    }
    try {
      if (typeof document !== "undefined" && typeof document.createElement === "function") {
        var canvas = document.createElement("canvas");
        canvas.width = 1;
        canvas.height = 1;
        hudColorProbeCtx = canvas.getContext("2d", { willReadFrequently: true }) || false;
        return hudColorProbeCtx || null;
      }
    } catch (_) {
      hudColorProbeCtx = false;
    }
    return null;
  }

  function parseCssAlphaToken(raw) {
    if (raw === undefined || raw === null || raw === "") {
      return 1;
    }
    var s = String(raw).trim();
    if (s.charAt(s.length - 1) === "%") {
      var pct = Number(s.slice(0, -1));
      return Number.isFinite(pct) ? Math.max(0, Math.min(1, pct / 100)) : 1;
    }
    var val = Number(s);
    return Number.isFinite(val) ? Math.max(0, Math.min(1, val)) : 1;
  }

  function parseHexToRgba(hex) {
    var clean = hex.slice(1);
    if (clean.length === 3 || clean.length === 4) {
      var r3 = parseInt(clean[0] + clean[0], 16);
      var g3 = parseInt(clean[1] + clean[1], 16);
      var b3 = parseInt(clean[2] + clean[2], 16);
      var a3 = clean.length === 4 ? parseInt(clean[3] + clean[3], 16) / 255 : 1;
      return { r: r3, g: g3, b: b3, a: a3 };
    }
    if (clean.length === 6 || clean.length === 8) {
      var r6 = parseInt(clean.slice(0, 2), 16);
      var g6 = parseInt(clean.slice(2, 4), 16);
      var b6 = parseInt(clean.slice(4, 6), 16);
      var a6 = clean.length === 8 ? parseInt(clean.slice(6, 8), 16) / 255 : 1;
      return { r: r6, g: g6, b: b6, a: a6 };
    }
    return null;
  }

  function parseCssColorToRgba(raw) {
    var s = String(raw || "").trim();
    if (!s || s === "transparent" || s === "none" || s === "inherit" || s === "initial") {
      return null;
    }
    if (s.charAt(0) === "#") {
      return parseHexToRgba(s);
    }
    var m = s.match(/^rgba?\(\s*([\d.]+%?)[,\s]+([\d.]+%?)[,\s]+([\d.]+%?)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/i);
    if (m) {
      var ch = function (tok) {
        if (tok.charAt(tok.length - 1) === "%") {
          return Math.max(0, Math.min(255, Math.round(Number(tok.slice(0, -1)) * 2.55)));
        }
        return Math.max(0, Math.min(255, Number(tok)));
      };
      return { r: ch(m[1]), g: ch(m[2]), b: ch(m[3]), a: parseCssAlphaToken(m[4]) };
    }
    try {
      if (typeof window === "undefined" || !window.CSS || typeof window.CSS.supports !== "function" || !window.CSS.supports("color", s)) {
        return null;
      }
      var ctx = getHudColorProbeCtx();
      if (!ctx) {
        return null;
      }
      ctx.clearRect(0, 0, 1, 1);
      ctx.fillStyle = s;
      ctx.fillRect(0, 0, 1, 1);
      var px = ctx.getImageData(0, 0, 1, 1).data;
      return { r: px[0], g: px[1], b: px[2], a: px[3] / 255 };
    } catch (_) {
      return null;
    }
  }

  function linearizeSrgbChannel(c255) {
    var v = Math.max(0, Math.min(1, c255 / 255));
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  }

  function relativeLuminance(rgb) {
    return 0.2126 * linearizeSrgbChannel(rgb.r) + 0.7152 * linearizeSrgbChannel(rgb.g) + 0.0722 * linearizeSrgbChannel(rgb.b);
  }

  function contrastRatio(a, b) {
    var l1 = relativeLuminance(a);
    var l2 = relativeLuminance(b);
    return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
  }

  function isLightRgb(rgb) {
    return (0.299 * rgb.r + 0.587 * rgb.g + 0.114 * rgb.b) / 255 > 0.56;
  }

  function readCssVarColor(node, varNames) {
    if (!node || typeof window.getComputedStyle !== "function") {
      return "";
    }
    var style = window.getComputedStyle(node);
    if (!style || typeof style.getPropertyValue !== "function") {
      return "";
    }
    for (var i = 0; i < varNames.length; i++) {
      var val = String(style.getPropertyValue(varNames[i]) || "").trim();
      if (val && parseCssColorToRgba(val)) {
        return val;
      }
    }
    return "";
  }

  function detectThemeFromAttributes(root, body) {
    var attrNodes = [root, body];
    var attrNames = ["data-theme", "data-color-scheme", "data-vscode-theme-kind"];
    for (var i = 0; i < attrNodes.length; i++) {
      var elNode = attrNodes[i];
      if (!elNode || typeof elNode.getAttribute !== "function") {
        continue;
      }
      for (var j = 0; j < attrNames.length; j++) {
        var val = String(elNode.getAttribute(attrNames[j]) || "").trim().toLowerCase();
        if (!val) {
          continue;
        }
        if (val.indexOf("light") >= 0 && val.indexOf("dark") < 0) {
          return "light";
        }
        if (val.indexOf("dark") >= 0 && val.indexOf("light") < 0) {
          return "dark";
        }
      }
    }
    var tokens = (((root && root.className) || "") + " " + ((body && body.className) || "")).trim().split(/\s+/);
    var hasLightClass = false;
    var hasDarkClass = false;
    for (var k = 0; k < tokens.length; k++) {
      var tok = tokens[k].toLowerCase();
      if (!tok || tok.indexOf(":") >= 0) {
        continue;
      }
      if (tok === "light" || tok === "theme-light" || tok === "vscode-light" || tok === "vscode-high-contrast-light") {
        hasLightClass = true;
      } else if (tok === "dark" || tok === "theme-dark" || tok === "vscode-dark" || tok === "vscode-high-contrast") {
        hasDarkClass = true;
      }
    }
    if (hasLightClass && !hasDarkClass) {
      return "light";
    }
    if (hasDarkClass && !hasLightClass) {
      return "dark";
    }
    return "";
  }

  function detectThemeFromColors(footer, root, body) {
    if (typeof window.getComputedStyle !== "function") {
      return "";
    }
    if (root) {
      var csRoot = window.getComputedStyle(root);
      var scheme = String((csRoot && csRoot.colorScheme) || "").trim().toLowerCase();
      if (scheme === "light") {
        return "light";
      }
      if (scheme === "dark") {
        return "dark";
      }
    }
    var card = footer ? findComposerCard(footer) : null;
    var input = footer ? findComposerInput(footer) : null;
    var bgNodes = [card, footer, body, root];
    for (var i = 0; i < bgNodes.length; i++) {
      if (!bgNodes[i]) {
        continue;
      }
      var st = window.getComputedStyle(bgNodes[i]);
      if (st && st.backgroundImage && st.backgroundImage !== "none") {
        continue;
      }
      var bgRgb = parseCssColorToRgba(st && st.backgroundColor);
      if (bgRgb && bgRgb.a >= 0.35) {
        return isLightRgb(bgRgb) ? "light" : "dark";
      }
    }
    var varBg = parseCssColorToRgba(readCssVarColor(root, ["--card", "--background", "--vscode-editor-background"]));
    if (varBg && varBg.a >= 0.35) {
      return isLightRgb(varBg) ? "light" : "dark";
    }
    // 纯壁纸场景无法直接采底色时，以输入区/正文真实文字亮度反推极性（深色字必配浅色主题）
    var fgNodes = [input, card, footer, body, root];
    for (var j = 0; j < fgNodes.length; j++) {
      if (!fgNodes[j]) {
        continue;
      }
      var fgRgb = parseCssColorToRgba(window.getComputedStyle(fgNodes[j]).color);
      if (fgRgb && fgRgb.a >= 0.5) {
        var lum = (0.299 * fgRgb.r + 0.587 * fgRgb.g + 0.114 * fgRgb.b) / 255;
        if (lum < 0.45) {
          return "light";
        }
        if (lum > 0.55) {
          return "dark";
        }
      }
    }
    var varFg = parseCssColorToRgba(readCssVarColor(root, ["--foreground", "--card-foreground"]));
    if (varFg && varFg.a >= 0.5) {
      return isLightRgb(varFg) ? "dark" : "light";
    }
    return "";
  }

  function detectTheme(footer) {
    try {
      var root = document.documentElement;
      var body = document.body;
      var byAttr = detectThemeFromAttributes(root, body);
      if (byAttr) {
        return byAttr;
      }
      var byColor = detectThemeFromColors(footer || state.observedFooter, root, body);
      if (byColor) {
        return byColor;
      }
      if (typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: light)").matches) {
        return "light";
      }
    } catch (_) {
      // 忽略主题探测异常
    }
    return "dark";
  }

  function readComposerSurface(footer) {
    if (!footer || typeof window.getComputedStyle !== "function") {
      return null;
    }
    try {
      // 从输入区而非卡片外壳取色：IDE 的外壳和输入区可能是不同的表面。
      var node = findComposerInput(footer) || findComposerCard(footer) || footer;
      var foreground = window.getComputedStyle(node).color || "";
      var rgb = [0, 0, 0];
      var alpha = 0;
      for (var depth = 0; node && depth < 32; depth++, node = node.parentElement) {
        var style = window.getComputedStyle(node);
        // 遇到壁纸或渐变时：若已采到足够实体的卡片底色（如半透明卡片覆盖在壁纸上），归一使用该底色；否则返回 null 不猜底色。
        if (style.backgroundImage && style.backgroundImage !== "none") {
          if (alpha >= 0.72) {
            break;
          }
          return null;
        }
        var parsed = parseCssColorToRgba(style.backgroundColor);
        if (!parsed || parsed.a <= 0) {
          continue;
        }
        var weight = (1 - alpha) * parsed.a;
        rgb[0] += parsed.r * weight;
        rgb[1] += parsed.g * weight;
        rgb[2] += parsed.b * weight;
        alpha += weight;
        if (alpha >= 0.999) {
          break;
        }
      }
      if (alpha >= 0.72) {
        var outRgb = {
          r: Math.round(rgb[0] / alpha),
          g: Math.round(rgb[1] / alpha),
          b: Math.round(rgb[2] / alpha),
          a: 1
        };
        return {
          rgb: outRgb,
          background: "rgb(" + outRgb.r + ", " + outRgb.g + ", " + outRgb.b + ")",
          foreground: foreground,
          theme: isLightRgb(outRgb) ? "light" : "dark"
        };
      }
    } catch (_) {
      // 宿主重建输入区时可能暂时无法读取样式，回退既有主题。
    }
    return null;
  }

  function pickReadableForeground(footer, surface, theme) {
    var baseBg = surface ? surface.rgb : (theme === "light" ? { r: 255, g: 255, b: 255, a: 1 } : { r: 24, g: 27, b: 34, a: 1 });
    var candidates = [];
    if (surface && surface.foreground) {
      candidates.push(surface.foreground);
    }
    if (typeof window.getComputedStyle === "function") {
      var nodes = [
        footer ? findComposerInput(footer) : null,
        footer ? findComposerCard(footer) : null,
        footer,
        document.body,
        document.documentElement
      ];
      for (var i = 0; i < nodes.length; i++) {
        if (nodes[i]) {
          var c = window.getComputedStyle(nodes[i]).color || "";
          if (c) {
            candidates.push(c);
          }
        }
      }
      var varFg = readCssVarColor(document.documentElement, ["--foreground", "--card-foreground", "--vscode-foreground"]);
      if (varFg) {
        candidates.push(varFg);
      }
    }
    for (var j = 0; j < candidates.length; j++) {
      var parsed = parseCssColorToRgba(candidates[j]);
      if (parsed && parsed.a >= 0.65 && contrastRatio(parsed, baseBg) >= 4.5) {
        return candidates[j];
      }
    }
    return "";
  }

  function readHostColorVar(varNames, surface, theme, minContrast) {
    var raw = readCssVarColor(document.documentElement, varNames);
    if (!raw) {
      return "";
    }
    var parsed = parseCssColorToRgba(raw);
    if (!parsed || parsed.a < 0.7) {
      return "";
    }
    var baseBg = surface ? surface.rgb : (theme === "light" ? { r: 255, g: 255, b: 255, a: 1 } : { r: 24, g: 27, b: 34, a: 1 });
    if (contrastRatio(parsed, baseBg) < (minContrast || 3.0)) {
      return "";
    }
    return "rgb(" + Math.round(parsed.r) + ", " + Math.round(parsed.g) + ", " + Math.round(parsed.b) + ")";
  }

  function readHostAccentColor(surface, theme) {
    return readHostColorVar(["--primary", "--color-primary", "--vscode-textLink-foreground", "--vscode-focusBorder"], surface, theme, 3.0);
  }

  function pickAccentForeground(accentColor) {
    if (!accentColor) {
      return "";
    }
    var parsed = parseCssColorToRgba(accentColor);
    if (!parsed) {
      return "";
    }
    var lightText = { r: 255, g: 255, b: 255, a: 1 };
    var darkText = { r: 15, g: 23, b: 42, a: 1 };
    return contrastRatio(parsed, lightText) >= contrastRatio(parsed, darkText) ? "#ffffff" : "#0f172a";
  }

  function applyThemePropsToNode(node, theme, hasSurface, values) {
    if (!node) {
      return;
    }
    if (node.getAttribute("data-theme") !== theme) {
      node.setAttribute("data-theme", theme);
    }
    setClassFlag(node, "has-host-surface", hasSurface);
    Object.keys(values).forEach(function (name) {
      if (node.style.getPropertyValue(name) !== values[name]) {
        if (values[name]) {
          node.style.setProperty(name, values[name]);
        } else {
          node.style.removeProperty(name);
        }
      }
    });
  }

  function syncTheme(footer) {
    var activeFooter = footer || state.observedFooter;
    var surface = readComposerSurface(activeFooter);
    var theme = surface ? surface.theme : detectTheme(activeFooter);
    var fg = pickReadableForeground(activeFooter, surface, theme);
    var accent = readHostAccentColor(surface, theme);
    var values = {
      "--hud-host-surface": surface ? surface.background : "",
      "--hud-host-fg": fg,
      "--hud-host-accent": accent,
      "--hud-host-accent-fg": pickAccentForeground(accent)
    };
    var targets = [
      state.hudEl,
      state.topEl,
      state.sidebarPanel && state.sidebarPanel.root,
      state.sidebarLauncher && state.sidebarLauncher.btn,
      state.displaySettingsPop,
      state.els && state.els.perfPop,
      state.els && state.els.subagentPop,
      state.els && state.els.ctxPop,
      state.els && state.els.quotaPop,
      state.els && state.els.poolDetails && state.els.poolDetails.pop,
      state.optPresetPop,
      state.fileMenu && state.fileMenu.root,
      state.fileMenu && state.fileMenu.toast
    ];
    for (var i = 0; i < targets.length; i++) {
      applyThemePropsToNode(targets[i], theme, Boolean(surface), values);
    }
    syncOctopusTheme(theme, accent);
    return theme;
  }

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
      var localFooter = footer || findComposerFooter();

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
    setHudLanguage(pick(parsed, "language"));
    if (parsed.request_refresh === true || parsed.requestRefresh === true) {
      requestMetrics(true);
      return;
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

  var CSS_TEXT = ".agy-studio-hud,.agy-studio-hud-top,.agy-studio-hud-sidebar,.agy-studio-hud-sb-launcher,.agy-studio-hud-popover.is-top-portal,.agy-studio-hud-cfg-pop,.agy-studio-hud-ctx-pop,.agy-studio-hud-quota-pop,.agy-studio-hud-file-menu,.agy-studio-hud-file-toast,.agy-studio-hud-opt-pop{--hud-fg:var(--hud-host-fg,#e4e7ee);--hud-fg-strong:color-mix(in srgb,var(--hud-fg) 96%,#181a20);--hud-fg-body:color-mix(in srgb,var(--hud-fg) 88%,#181a20);--hud-sec:color-mix(in srgb,var(--hud-fg) 80%,#181a20);--hud-muted:color-mix(in srgb,var(--hud-fg) 68%,#181a20);--hud-bg:rgba(24,27,34,0.84);--hud-bg-hover:rgba(255,255,255,0.048);--hud-soft:rgba(255,255,255,0.045);--hud-border:rgba(255,255,255,0.11);--hud-hair:rgba(255,255,255,0.08);--hud-pop-bg:rgba(29,32,40,0.985);--hud-pop-border:rgba(255,255,255,0.13);--hud-pop-shadow:0 18px 44px -8px rgba(0,0,0,0.56),0 4px 14px rgba(0,0,0,0.28),inset 0 1px 0 rgba(255,255,255,0.07);--hud-grid-bg:var(--hud-soft);--hud-grid-border:transparent;--hud-chip-bg:rgba(255,255,255,0.042);--hud-accent:var(--hud-host-accent,#38bdf8);--hud-accent-fg:var(--hud-host-accent-fg,#0f172a);--hud-accent-soft:color-mix(in srgb,var(--hud-accent) 13%,transparent);--hud-accent-border:color-mix(in srgb,var(--hud-accent) 24%,transparent);--hud-accent-2:#38bdf8;--hud-trace-accent:var(--hud-accent);--hud-trace-accent-soft:var(--hud-accent-soft);--hud-ok:#5cc693;--hud-ok-soft:color-mix(in srgb,var(--hud-ok) 12%,transparent);--hud-warn:#e8af54;--hud-warn-soft:color-mix(in srgb,var(--hud-warn) 12%,transparent);--hud-warn-border:color-mix(in srgb,var(--hud-warn) 24%,transparent);--hud-danger:#f3797b;--hud-ring-ok:var(--hud-ok);--hud-ring-warn:var(--hud-warn);--hud-ring-danger:var(--hud-danger);--hud-family-gemini:#818cf8;--hud-family-claude:#fb923c;--hud-ctx-msg:#64748b;--hud-mono:ui-monospace, 'SF Mono',Menlo,Monaco,Consolas,monospace;color:var(--hud-fg);font-family:var(--vscode-font-family, 'Inter', 'PingFang SC',system-ui,-apple-system,BlinkMacSystemFont,sans-serif);font-size:11px;line-height:1.28;font-variant-numeric:tabular-nums;font-feature-settings: 'tnum' 1;user-select:none;contain:style;box-sizing:border-box}.agy-studio-hud,.agy-studio-hud-top{position:relative;background:transparent;border:none;box-shadow:none}[data-studio-placeholder],[data-studio-placeholder] *,[data-studio-placeholder]::before,[data-studio-placeholder]::after,[data-studio-predicting]::before,[data-studio-predicting]::after,[data-studio-predicting] *::before,[data-studio-predicting] *::after{visibility:hidden !important;opacity:0 !important}[data-studio-predicting]::placeholder,[data-studio-predicting] *::placeholder{color:transparent !important;opacity:0 !important}.agy-studio-prediction{position:absolute;z-index:1;display:flex;align-items:center;gap:8px;min-width:0;overflow:hidden;opacity:.62;pointer-events:none;user-select:none}.agy-studio-prediction > span{min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-prediction > kbd{flex:none;background:transparent;color:inherit;border:1px solid color-mix(in srgb,currentColor 45%,transparent);border-radius:4px;padding:0 4px;font:500 11px/15px system-ui,sans-serif}.agy-studio-hud[data-theme='light'],.agy-studio-hud-top[data-theme='light'],.agy-studio-hud-sidebar[data-theme='light'],.agy-studio-hud-sb-launcher[data-theme='light'],.agy-studio-hud-popover.is-top-portal[data-theme='light'],.agy-studio-hud-cfg-pop[data-theme='light'],.agy-studio-hud-ctx-pop[data-theme='light'],.agy-studio-hud-quota-pop[data-theme='light'],.agy-studio-hud-file-menu[data-theme='light'],.agy-studio-hud-file-toast[data-theme='light'],.agy-studio-hud-opt-pop[data-theme='light']{--hud-fg:var(--hud-host-fg,#18181b);--hud-fg-strong:color-mix(in srgb,var(--hud-fg) 96%,#ffffff);--hud-fg-body:color-mix(in srgb,var(--hud-fg) 90%,#ffffff);--hud-sec:color-mix(in srgb,var(--hud-fg) 80%,#ffffff);--hud-muted:color-mix(in srgb,var(--hud-fg) 68%,#ffffff);--hud-bg:rgba(255,255,255,0.94);--hud-bg-hover:rgba(15,23,42,0.045);--hud-soft:rgba(15,23,42,0.036);--hud-border:rgba(15,23,42,0.095);--hud-hair:rgba(15,23,42,0.085);--hud-pop-bg:rgba(255,255,255,0.99);--hud-pop-border:rgba(15,23,42,0.095);--hud-pop-shadow:0 14px 36px -8px rgba(15,23,42,0.11),0 3px 10px -2px rgba(15,23,42,0.045),inset 0 1px 0 rgba(255,255,255,0.96);--hud-grid-bg:var(--hud-soft);--hud-grid-border:transparent;--hud-chip-bg:rgba(15,23,42,0.042);--hud-accent:var(--hud-host-accent,#075985);--hud-accent-fg:var(--hud-host-accent-fg,#ffffff);--hud-ok:#1a764c;--hud-ok-soft:color-mix(in srgb,var(--hud-ok) 9%,transparent);--hud-warn:#a45909;--hud-warn-soft:color-mix(in srgb,var(--hud-warn) 9%,transparent);--hud-warn-border:color-mix(in srgb,var(--hud-warn) 24%,transparent);--hud-danger:#c02e36;--hud-ring-ok:var(--hud-ok);--hud-ring-warn:var(--hud-warn);--hud-ring-danger:var(--hud-danger);--hud-family-gemini:#4338ca;--hud-family-claude:#c2410c;--hud-ctx-msg:#94a3b8}.agy-studio-hud.has-host-surface,.agy-studio-hud-top.has-host-surface,.agy-studio-hud-sidebar.has-host-surface,.agy-studio-hud-sb-launcher.has-host-surface,.agy-studio-hud-popover.is-top-portal.has-host-surface,.agy-studio-hud-cfg-pop.has-host-surface,.agy-studio-hud-ctx-pop.has-host-surface,.agy-studio-hud-quota-pop.has-host-surface,.agy-studio-hud-file-menu.has-host-surface,.agy-studio-hud-file-toast.has-host-surface,.agy-studio-hud-opt-pop.has-host-surface{--hud-fg:var(--hud-host-fg,#e4e7ee);--hud-fg-strong:color-mix(in srgb,var(--hud-fg) 96%,var(--hud-host-surface));--hud-fg-body:color-mix(in srgb,var(--hud-fg) 88%,var(--hud-host-surface));--hud-sec:color-mix(in srgb,var(--hud-fg) 80%,var(--hud-host-surface));--hud-muted:color-mix(in srgb,var(--hud-fg) 68%,var(--hud-host-surface));--hud-bg-hover:color-mix(in srgb,var(--hud-fg) 4.2%,transparent);--hud-soft:color-mix(in srgb,#ffffff 4.5%,transparent);--hud-border:var(--vscode-contrastBorder,color-mix(in srgb,var(--hud-fg) 11%,transparent));--hud-hair:var(--vscode-contrastBorder,color-mix(in srgb,var(--hud-fg) 8%,transparent));--hud-chip-bg:color-mix(in srgb,var(--hud-fg) 3.6%,transparent);--hud-grid-bg:var(--hud-soft);--hud-pop-bg:color-mix(in srgb,var(--hud-host-surface) 92%,#ffffff 8%);--hud-pop-border:color-mix(in srgb,var(--hud-fg) 13%,transparent)}.agy-studio-hud[data-theme='light'].has-host-surface,.agy-studio-hud-top[data-theme='light'].has-host-surface,.agy-studio-hud-sidebar[data-theme='light'].has-host-surface,.agy-studio-hud-sb-launcher[data-theme='light'].has-host-surface,.agy-studio-hud-popover.is-top-portal[data-theme='light'].has-host-surface,.agy-studio-hud-cfg-pop[data-theme='light'].has-host-surface,.agy-studio-hud-ctx-pop[data-theme='light'].has-host-surface,.agy-studio-hud-quota-pop[data-theme='light'].has-host-surface,.agy-studio-hud-file-menu[data-theme='light'].has-host-surface,.agy-studio-hud-file-toast[data-theme='light'].has-host-surface,.agy-studio-hud-opt-pop[data-theme='light'].has-host-surface{--hud-fg:var(--hud-host-fg,#18181b);--hud-fg-strong:color-mix(in srgb,var(--hud-fg) 96%,var(--hud-host-surface));--hud-fg-body:color-mix(in srgb,var(--hud-fg) 90%,var(--hud-host-surface));--hud-sec:color-mix(in srgb,var(--hud-fg) 80%,var(--hud-host-surface));--hud-muted:color-mix(in srgb,var(--hud-fg) 68%,var(--hud-host-surface));--hud-soft:color-mix(in srgb,var(--hud-fg) 3.6%,var(--hud-host-surface));--hud-pop-bg:color-mix(in srgb,var(--hud-host-surface) 97%,#ffffff 3%);--hud-pop-border:color-mix(in srgb,var(--hud-fg) 9.5%,transparent)}.agy-studio-hud *,.agy-studio-hud-top *,.agy-studio-hud-sidebar *,.agy-studio-hud-sb-launcher *,.agy-studio-hud-popover.is-top-portal *,.agy-studio-hud-cfg-pop *,.agy-studio-hud-ctx-pop *,.agy-studio-hud-quota-pop *,.agy-studio-hud-file-menu *,.agy-studio-hud-file-toast *,.agy-studio-hud-opt-pop *{box-sizing:border-box}.agy-studio-hud{display:inline-flex;align-items:center;gap:2px;margin-left:auto;padding:0 1px;height:24px;min-height:24px;max-width:100%;border-radius:8px;flex:0 1 auto;min-width:0;font-size:11px;z-index:30}.agy-studio-hud-session-avg{display:inline-flex;align-items:center;column-gap:5px;height:24px;line-height:14px;flex-wrap:nowrap;white-space:nowrap;min-width:0;overflow:hidden}.agy-studio-hud-session-avg::after{content: '';flex:none;width:1px;height:11px;margin-right:1px;background:var(--hud-hair)}.agy-studio-hud-session-avg .agy-studio-hud-kv{flex-wrap:nowrap;white-space:nowrap;flex-shrink:0;gap:0 2.5px;line-height:14px}.agy-studio-hud-session-avg .agy-studio-hud-k{font-size:10.5px;line-height:14px;font-weight:400;color:var(--hud-muted)}.agy-studio-hud-session-avg .agy-studio-hud-v{font-size:11px;line-height:14px;font-weight:500;color:var(--hud-fg-body)}.agy-studio-hud-session-avg.is-hidden,.agy-studio-hud-session-avg .is-hidden{display:none}.agy-studio-hud-seg{position:relative;display:inline-flex;align-items:center;gap:4px;height:24px;padding:0 4px;flex:none;border-radius:7px;line-height:14px;cursor:pointer;outline:none;white-space:nowrap;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-seg:hover,.agy-studio-hud-seg:focus-visible,.agy-studio-hud-seg.is-open{background:var(--hud-bg-hover)}.agy-studio-hud-ring-svg{display:block;width:13px;height:13px;transform:rotate(-90deg);flex-shrink:0}.agy-studio-hud-ring-track{fill:none;stroke:color-mix(in srgb,var(--hud-fg) 16%,transparent);stroke-width:2}.agy-studio-hud-ring-fill{fill:none;stroke:var(--hud-ok);stroke-width:2;stroke-linecap:round;transition:stroke-dashoffset 0.25s cubic-bezier(0.16,1,0.3,1),stroke 0.2s ease}.agy-studio-hud-seg-text{display:inline-flex;align-items:baseline;gap:2.5px;line-height:14px}.agy-studio-hud-pct{font-size:11px;line-height:14px;font-weight:500;color:var(--hud-fg-body)}.agy-studio-hud-cap-sep{font-size:10.5px;line-height:14px;color:var(--hud-muted)}.agy-studio-hud-cap{font-size:10.5px;line-height:14px;font-weight:400;color:var(--hud-sec)}.agy-studio-hud-cap-sep.is-hidden,.agy-studio-hud-cap.is-hidden{display:none}.agy-studio-hud-sep{width:1px;height:11px;margin:0 3px;background:var(--hud-hair);flex-shrink:0}.agy-studio-hud-sep.is-hidden,.agy-studio-hud-sep:has(+ .agy-studio-hud-btn.is-hidden){display:none}.agy-studio-hud-btn{position:relative;display:inline-flex;align-items:center;justify-content:center;width:24px;height:24px;padding:0;margin:0;border:none;border-radius:7px;background:transparent;color:var(--hud-fg-body);font:inherit;font-weight:400;cursor:pointer;flex-shrink:0;white-space:nowrap;outline:none;transition:background-color 0.14s ease,color 0.14s ease,transform 0.12s cubic-bezier(0.2,0.8,0.2,1),opacity 0.15s ease}.agy-studio-hud-btn.is-hidden{display:none}.agy-studio-hud-btn:hover:not(:disabled),.agy-studio-hud-btn:focus-visible:not(:disabled){background:var(--hud-bg-hover)}.agy-studio-hud-btn:hover:not(:disabled) .agy-studio-hud-spark,.agy-studio-hud-btn:focus-visible:not(:disabled) .agy-studio-hud-spark{opacity:0.94}.agy-studio-hud-btn:active:not(:disabled){transform:scale(0.95)}.agy-studio-hud-btn:disabled{opacity:0.72;cursor:wait}.agy-studio-hud-btn.is-loading{opacity:0.86;cursor:pointer}.agy-studio-hud-btn.is-loading .agy-studio-hud-spark{animation:agyStudioSpin 0.9s linear infinite}.agy-studio-hud-btn.is-success{color:var(--hud-ok)}.agy-studio-hud-btn.is-success .agy-studio-hud-spark{color:var(--hud-ok);opacity:1}.agy-studio-hud-btn.is-error{color:var(--hud-danger)}.agy-studio-hud-btn.is-error .agy-studio-hud-spark{color:var(--hud-danger);opacity:1}.agy-studio-hud-spark{display:inline-flex;align-items:center;justify-content:center;width:13px;height:13px;line-height:1;color:var(--hud-fg);opacity:0.68;transition:transform 0.14s ease,opacity 0.14s ease,color 0.14s ease}.agy-studio-hud-spark-svg{display:block;width:13px;height:13px}.agy-studio-hud-opt-tip{position:absolute;bottom:calc(100% + 8px);left:0;display:inline-flex;align-items:center;gap:5px;width:max-content;max-width:min(280px,calc(100vw - 24px));padding:5px 10px;border-radius:9px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(18px) saturate(150%);-webkit-backdrop-filter:blur(18px) saturate(150%);font-size:11px;line-height:1.3;white-space:nowrap;pointer-events:none;opacity:0;visibility:hidden;transform:translateY(4px) scale(0.97);transform-origin:bottom left;transition:opacity 0.14s cubic-bezier(0.16,1,0.3,1),transform 0.14s cubic-bezier(0.16,1,0.3,1),visibility 0.14s ease;z-index:99999}.agy-studio-hud-opt-tip.align-right{left:auto;right:0;transform-origin:bottom right}.agy-studio-hud-btn:hover .agy-studio-hud-opt-tip,.agy-studio-hud-btn:focus-visible .agy-studio-hud-opt-tip{opacity:1;visibility:visible;transform:translateY(0) scale(1)}.agy-studio-hud-opt-tip-title{flex-shrink:0;max-width:62%;font-weight:550;color:var(--hud-fg-strong);white-space:normal;overflow-wrap:anywhere}.agy-studio-hud-opt-tip-kbd{display:inline-flex;align-items:center;padding:1px 4.5px;border-radius:4px;background:var(--hud-chip-bg);border:1px solid var(--hud-hair);font-family:var(--hud-mono);font-size:9.5px;font-weight:550;line-height:1.25;color:var(--hud-sec);flex-shrink:0}.agy-studio-hud-opt-tip-sep{color:var(--hud-muted);opacity:0.65;flex-shrink:0}.agy-studio-hud-opt-tip-model{font-family:var(--hud-mono);font-size:10px;font-weight:450;color:var(--hud-accent);min-width:0;max-width:156px;white-space:normal;overflow-wrap:anywhere}.agy-studio-hud-opt-tip-kbd.is-hidden,.agy-studio-hud-opt-tip-sep.is-hidden,.agy-studio-hud-opt-tip-model.is-hidden{display:none}.agy-studio-hud-fold-btn{position:relative;display:none;align-items:center;justify-content:center;gap:4px;height:20px;min-width:20px;padding:0 4px;margin:0;border:none;border-radius:6px;background:transparent;box-shadow:none;color:var(--hud-muted);opacity:0.72;font:inherit;cursor:pointer;flex-shrink:0;outline:none;transition:background-color 0.14s ease,color 0.14s ease,opacity 0.14s ease,transform 0.12s ease}.agy-studio-hud-top.is-collapsed:not(.is-empty) .agy-studio-hud-fold-btn{position:absolute;top:7px;right:10px;display:inline-flex;z-index:40}.agy-studio-hud-fold-btn:hover,.agy-studio-hud-fold-btn:focus-visible{background:var(--hud-bg-hover);color:var(--hud-fg-strong);opacity:1}.agy-studio-hud-fold-btn:active{transform:scale(0.92)}.agy-studio-hud-fold-chevron{display:block}.agy-studio-hud-fold-dot{display:none;width:5.5px;height:5.5px;border-radius:9999px;background:var(--hud-ok);flex-shrink:0}.agy-studio-hud-top.is-streaming .agy-studio-hud-fold-dot,.agy-studio-hud-fold-btn.is-live .agy-studio-hud-fold-dot,.agy-studio-hud-fold-btn.is-warn .agy-studio-hud-fold-dot,.agy-studio-hud-fold-btn.is-danger .agy-studio-hud-fold-dot{display:inline-block}.agy-studio-hud-fold-btn.is-live,.agy-studio-hud-fold-btn.is-warn,.agy-studio-hud-fold-btn.is-danger{opacity:0.92}.agy-studio-hud-seg.is-hidden,.agy-studio-hud-seg.is-hidden + .agy-studio-hud-sep{display:none}.agy-studio-hud.is-empty:has(> .agy-studio-hud-btn.is-hidden):not(:has(> .agy-studio-hud-toast.is-visible)){display:none}.agy-studio-hud-fold-btn.is-live .agy-studio-hud-fold-dot{background:var(--hud-accent);box-shadow:0 0 0 3px var(--hud-accent-soft);animation:agyStudioPulse 1.4s ease-in-out infinite}.agy-studio-hud-fold-btn.is-warn .agy-studio-hud-fold-dot{background:var(--hud-warn)}.agy-studio-hud-fold-btn.is-danger .agy-studio-hud-fold-dot{background:var(--hud-danger)}.agy-studio-hud-top{display:grid;grid-template-columns:minmax(0,1fr);grid-template-rows:1fr;width:100%;max-width:100%;margin:0;padding:3px 8px 7px;opacity:1;animation:agyStudioEnter 0.22s cubic-bezier(0.16,1,0.3,1);transition:grid-template-rows 0.22s cubic-bezier(0.22,1,0.36,1),padding 0.22s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-top:hover,.agy-studio-hud-top:focus-within{z-index:60}.agy-studio-hud-top:has(.agy-studio-hud-perf-pop.is-open),.agy-studio-hud-top:has(.agy-studio-hud-subagent-pop.is-open){z-index:95}.agy-studio-hud:hover,.agy-studio-hud:focus-within{z-index:70}.agy-studio-hud:has(.agy-studio-hud-seg.is-open){z-index:95}.agy-studio-hud-top.is-collapsed{grid-template-rows:0fr;padding-top:0;padding-bottom:0;overflow:visible;z-index:35}.agy-studio-hud-top.is-collapsed:hover,.agy-studio-hud-top.is-collapsed:focus-within{z-index:80}.agy-studio-hud-top-inner{position:relative;min-width:0;max-width:100%;min-height:0;overflow:visible;display:flex;flex-direction:column;gap:3px;transition:opacity 0.16s ease,transform 0.16s ease}.agy-studio-hud-top.is-collapsed .agy-studio-hud-top-inner{overflow:hidden;opacity:0;transform:translateY(-4px);pointer-events:none}.agy-studio-hud-top.is-empty{display:none}.agy-studio-hud-route-row{display:flex;align-items:center;justify-content:space-between;gap:6px 10px;min-height:20px;min-width:0;max-width:100%}.agy-studio-hud-top-left{display:flex;align-items:center;flex-wrap:nowrap;gap:5px;min-width:0;flex:1 1 0;overflow:hidden}.agy-studio-hud-top-right{display:inline-flex;align-items:center;flex-wrap:nowrap;gap:4px;margin-left:auto;padding-right:0;flex-shrink:0}.agy-studio-hud-top-trigger{position:relative;display:inline-flex;align-items:center;flex-wrap:nowrap;gap:5px;height:20px;padding:0 6px;margin:0;border-radius:7px;line-height:1;cursor:pointer;outline:none;transition:background-color 0.14s ease;min-width:0;flex:0 1 auto;max-width:100%;overflow:hidden}.agy-studio-hud-top-trigger:hover,.agy-studio-hud-top-trigger:focus-visible{background:var(--hud-bg-hover)}.agy-studio-hud-src-chip{display:inline-flex;align-items:center;gap:5px;height:18px;font-size:11px;line-height:1;font-weight:500;color:var(--hud-sec);white-space:nowrap;flex-shrink:0}.agy-studio-hud-src-chip.is-idle{font-weight:450;color:var(--hud-muted)}.agy-studio-hud-src-chip.is-live{color:var(--hud-accent);font-weight:550}.agy-studio-hud-src-chip.is-warn{color:var(--hud-warn);font-weight:550}.agy-studio-hud-src-chip.is-danger{color:var(--hud-danger);font-weight:550}.agy-studio-hud-live-dot{display:inline-block;width:5.5px;height:5.5px;border-radius:9999px;background:var(--hud-ok);flex-shrink:0;transition:background-color 0.2s ease,box-shadow 0.2s ease}.agy-studio-hud-src-chip.is-idle .agy-studio-hud-live-dot{background:var(--hud-muted);opacity:0.65}.agy-studio-hud-src-chip.is-live .agy-studio-hud-live-dot{background:var(--hud-accent);box-shadow:0 0 0 3px var(--hud-accent-soft);animation:agyStudioPulse 1.4s ease-in-out infinite}.agy-studio-hud-src-chip.is-warn .agy-studio-hud-live-dot{background:var(--hud-warn)}.agy-studio-hud-src-chip.is-danger .agy-studio-hud-live-dot{background:var(--hud-danger)}.agy-studio-hud-strategy-tag{display:inline-flex;align-items:center;gap:5px;height:18px;padding:0;border:none;border-radius:0;background:transparent;font-size:11px;font-weight:500;line-height:1;color:var(--hud-sec);white-space:nowrap;flex-shrink:0}.agy-studio-hud-strategy-tag.is-relay{color:var(--hud-accent)}.agy-studio-hud-strategy-tag.is-muted{color:var(--hud-muted);font-weight:450}.agy-studio-hud-account-pill{display:inline-flex;align-items:center;gap:5px;height:18px;font-size:11px;line-height:1;font-weight:550;color:var(--hud-fg-strong);min-width:0;max-width:none;flex:0 2 auto;overflow:hidden}.agy-studio-hud-src-chip:not(.is-hidden) + .agy-studio-hud-strategy-tag:not(.is-hidden)::before,.agy-studio-hud-src-chip:not(.is-hidden) ~ .agy-studio-hud-account-pill:not(.is-hidden)::before,.agy-studio-hud-strategy-tag:not(.is-hidden) + .agy-studio-hud-account-pill:not(.is-hidden)::before{content: '·';color:var(--hud-muted);opacity:0.45;font-weight:400;line-height:1;flex-shrink:0}.agy-studio-hud-relay-mark{font-size:10.5px;font-weight:500;color:var(--hud-accent);flex-shrink:0;line-height:1;margin-right:-1px}.agy-studio-hud-account-name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0;flex:0 1 auto;line-height:1.2}.agy-studio-hud-quota-pill{font-size:10.5px;font-weight:550;color:var(--hud-sec);white-space:nowrap;flex-shrink:0}.agy-studio-hud-quota-pill.is-ok{color:var(--hud-ok)}.agy-studio-hud-quota-pill.is-warn{color:var(--hud-warn);font-weight:550}.agy-studio-hud-quota-pill.is-danger{color:var(--hud-danger);font-weight:580}.agy-studio-hud-arrow-sep{display:inline-flex;align-items:center;height:18px;margin:0 1px 0 -5px;font-size:11px;color:var(--hud-muted);opacity:0.65;flex-shrink:0;line-height:1}.agy-studio-hud-model-chip{display:block;height:18px;font-family:var(--hud-mono);font-size:10.5px;font-weight:500;line-height:18px;color:color-mix(in srgb,var(--hud-accent) 82%,var(--hud-fg-strong));background:var(--hud-accent-soft);padding:0 6.5px;border-radius:5px;max-width:none;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0;flex:0 1 auto;cursor:pointer;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-model-chip:hover,.agy-studio-hud-model-chip:focus-visible{background:color-mix(in srgb,var(--hud-accent) 18%,transparent);outline:none}.agy-studio-hud-subagent-trigger{position:relative;display:inline-flex;align-items:center;gap:4.5px;padding:1.5px 7px;border-radius:6px;font-size:10px;font-weight:500;line-height:1.35;background:var(--hud-chip-bg);border:none;color:var(--hud-sec);cursor:pointer;outline:none;min-width:0;flex-shrink:0;white-space:nowrap;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-subagent-trigger.is-live{background:var(--hud-accent-soft);color:var(--hud-accent);font-weight:550}.agy-studio-hud-subagent-trigger:hover,.agy-studio-hud-subagent-trigger:focus-visible{background:var(--hud-bg-hover)}.agy-studio-hud-subagent-trigger.is-live .agy-studio-hud-live-dot{background:var(--hud-accent);opacity:1;box-shadow:0 0 0 3px var(--hud-accent-soft);animation:agyStudioPulse 1.4s ease-in-out infinite}.agy-studio-hud-sa-count{display:inline-flex;align-items:center;justify-content:center;min-width:15px;padding:0 3.5px;border-radius:4px;font-family:var(--hud-mono);font-size:9.5px;font-weight:550;background:var(--hud-soft);color:var(--hud-fg-body);flex-shrink:0}.agy-studio-hud-subagent-trigger.is-live .agy-studio-hud-sa-count{background:var(--hud-accent);color:var(--hud-accent-fg)}.agy-studio-hud-sa-label{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}.agy-studio-hud-sa-meta{font-family:var(--hud-mono);font-size:9.5px;opacity:0.78;flex-shrink:0;white-space:nowrap}.agy-studio-hud-src-chip.is-hidden,.agy-studio-hud-strategy-tag.is-hidden,.agy-studio-hud-account-pill.is-hidden,.agy-studio-hud-relay-mark.is-hidden,.agy-studio-hud-account-name.is-hidden,.agy-studio-hud-quota-pill.is-hidden,.agy-studio-hud-arrow-sep.is-hidden,.agy-studio-hud-model-chip.is-hidden,.agy-studio-hud-subagent-trigger.is-hidden,.agy-studio-hud-subagent-trigger .agy-studio-hud-live-dot.is-hidden,.agy-studio-hud-sa-count.is-hidden,.agy-studio-hud-sa-meta.is-hidden{display:none}.agy-studio-hud-sa-list{display:flex;flex-direction:column;gap:8px}.agy-studio-hud-sa-item{border-radius:11px;background:var(--hud-soft);border:1px solid var(--hud-hair);padding:10px 12px;display:flex;flex-direction:column;gap:6px}.agy-studio-hud-sa-top{display:flex;align-items:flex-start;justify-content:space-between;gap:10px;min-width:0}.agy-studio-hud-sa-name-wrap{display:flex;align-items:flex-start;gap:7px;min-width:0;flex:1}.agy-studio-hud-sa-dot{width:6px;height:6px;margin-top:5px;border-radius:9999px;background:var(--hud-muted);flex-shrink:0;opacity:0.65}.agy-studio-hud-sa-item.is-live .agy-studio-hud-sa-dot{background:var(--hud-accent);opacity:1;box-shadow:0 0 0 2.5px var(--hud-accent-soft);animation:agyStudioPulse 1.4s ease-in-out infinite}.agy-studio-hud-sa-item.is-done .agy-studio-hud-sa-dot{background:var(--hud-ok);opacity:0.9}.agy-studio-hud-sa-item.is-error .agy-studio-hud-sa-dot{background:var(--hud-danger);opacity:0.95}.agy-studio-hud-sa-title-main{display:flex;align-items:center;flex-wrap:wrap;gap:3px 6px;min-width:0;flex:1}.agy-studio-hud-sa-name{font-size:12px;font-weight:560;color:var(--hud-fg-strong);line-height:1.35;word-break:break-word}.agy-studio-hud-sa-kind{display:inline-flex;align-items:center;padding:0.5px 5.5px;border-radius:4.5px;background:var(--hud-chip-bg);font-size:9.5px;font-weight:450;color:var(--hud-muted);line-height:1.4;flex-shrink:0}.agy-studio-hud-sa-state{display:inline-flex;align-items:center;padding:1.5px 7px;border-radius:9999px;background:var(--hud-chip-bg);font-size:10px;font-weight:550;color:var(--hud-sec);white-space:nowrap;flex-shrink:0;line-height:1.35}.agy-studio-hud-sa-item.is-live .agy-studio-hud-sa-state{background:var(--hud-accent-soft);color:var(--hud-accent)}.agy-studio-hud-sa-item.is-done .agy-studio-hud-sa-state{background:var(--hud-ok-soft);color:var(--hud-ok)}.agy-studio-hud-sa-item.is-error .agy-studio-hud-sa-state{color:var(--hud-danger)}.agy-studio-hud-sa-route{display:flex;align-items:center;justify-content:space-between;gap:8px;min-width:0;padding:5px 8px;border-radius:7.5px;background:var(--hud-chip-bg)}.agy-studio-hud-sa-route-l{display:inline-flex;align-items:center;gap:5px;min-width:0;flex:1;overflow:hidden}.agy-studio-hud-sa-strat{padding:0.5px 5.5px;border-radius:4.5px;background:var(--hud-pop-bg);box-shadow:inset 0 0 0 1px var(--hud-hair);font-size:9.5px;font-weight:500;color:var(--hud-sec);white-space:nowrap;flex-shrink:0;line-height:1.4}.agy-studio-hud-sa-strat.is-relay{color:var(--hud-fg-body)}.agy-studio-hud-sa-acc{font-family:var(--hud-mono);font-size:10.5px;font-weight:500;color:var(--hud-fg-body);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}.agy-studio-hud-sa-quota{font-family:var(--hud-mono);font-size:10.5px;font-weight:550;color:var(--hud-sec);white-space:nowrap;flex-shrink:0}.agy-studio-hud-sa-quota.is-ok{color:var(--hud-ok)}.agy-studio-hud-sa-quota.is-warn{color:var(--hud-warn)}.agy-studio-hud-sa-quota.is-danger{color:var(--hud-danger)}.agy-studio-hud-sa-model-row{display:flex;align-items:center;justify-content:space-between;gap:8px;min-width:0}.agy-studio-hud-sa-model{font-family:var(--hud-mono);font-size:10.5px;font-weight:450;color:var(--hud-sec);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0;flex:1}.agy-studio-hud-sa-policy{padding:0.5px 5.5px;border-radius:4.5px;background:transparent;border:1px solid var(--hud-hair);font-size:9.5px;font-weight:450;color:var(--hud-muted);white-space:nowrap;flex-shrink:0;line-height:1.4}.agy-studio-hud-sa-target{font-family:var(--hud-mono);font-size:10px;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-sa-sub{display:flex;align-items:center;justify-content:space-between;gap:10px;padding-top:5px;border-top:1px solid var(--hud-hair);font-family:var(--hud-mono);font-size:10.5px;color:var(--hud-muted);min-width:0}.agy-studio-hud-sa-live-stats{white-space:nowrap;color:var(--hud-sec);font-weight:500}.agy-studio-hud-sa-item.is-live .agy-studio-hud-sa-live-stats{color:var(--hud-accent)}.agy-studio-hud-sa-stats{white-space:nowrap;flex-shrink:0;color:var(--hud-fg-body);font-weight:500;margin-left:auto}.agy-studio-hud-sa-foot{margin-top:9px;padding-top:8px;border-top:1px solid var(--hud-hair);display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:11px;color:var(--hud-muted)}.agy-studio-hud-sa-foot.is-hidden{display:none}.agy-studio-hud-sa-foot strong{color:var(--hud-fg-strong);font-weight:560;font-family:var(--hud-mono)}.agy-studio-hud-metrics-row{display:flex;align-items:center;flex-wrap:nowrap;overflow:hidden;gap:4px 10px;min-height:18px;padding:1px 6px;margin:0;border-radius:7px;border-top:none;min-width:0;cursor:pointer;outline:none;transition:background-color 0.14s ease}.agy-studio-hud-metrics-row:hover,.agy-studio-hud-metrics-row:focus-visible{background:var(--hud-bg-hover)}.agy-studio-hud-metrics-row .agy-studio-hud-kv{align-items:center;line-height:1}.agy-studio-hud-metrics-row .agy-studio-hud-k{font-size:10.5px;line-height:1;font-weight:400;color:var(--hud-muted)}.agy-studio-hud-metrics-row .agy-studio-hud-v{font-size:10.5px;line-height:1;font-weight:500;color:var(--hud-fg-body)}.agy-studio-hud-metrics-row .agy-studio-hud-v.is-ok{color:var(--hud-ok);font-weight:550}.agy-studio-hud-metrics-row .agy-studio-hud-v.is-warn{color:var(--hud-warn);font-weight:550}.agy-studio-hud-metrics-row .agy-studio-hud-v.is-live{color:var(--hud-accent);font-weight:550}.agy-studio-hud-metrics-right{display:inline-flex;align-items:center;gap:7px;margin-left:auto;min-width:0;flex-shrink:0}.agy-studio-hud-metrics-totals{display:inline-flex;align-items:center;gap:5px;flex-shrink:0}.agy-studio-hud-metrics-totals.is-hidden{display:none}.agy-studio-hud-metrics-totals .agy-studio-hud-kv{gap:5px}.agy-studio-hud-metrics-totals .agy-studio-hud-k{display:none}.agy-studio-hud-metrics-totals .agy-studio-hud-top-usage .agy-studio-hud-v{font-size:10.5px;color:var(--hud-fg-body);font-weight:500}.agy-studio-hud-metrics-totals .agy-studio-hud-top-cost .agy-studio-hud-v{font-size:10.5px;color:var(--hud-fg-strong);font-weight:600}.agy-studio-hud-metrics-totals .agy-studio-hud-top-usage:not(.is-hidden) + .agy-studio-hud-top-cost:not(.is-hidden)::before{content: '·';margin-right:0;color:var(--hud-muted);opacity:0.55;font-weight:400;line-height:1}.agy-studio-hud-metrics-totals:not(.is-hidden) + .agy-studio-hud-metrics-tail:not(.is-hidden)::before{content: '';display:inline-block;width:1px;height:9px;background:var(--hud-hair);flex-shrink:0}.agy-studio-hud-metrics-tail{display:inline-flex;align-items:center;gap:7px;font-size:10.5px;line-height:1;font-weight:450;color:var(--hud-sec);white-space:nowrap;max-width:100%;overflow:hidden;flex-shrink:0}.agy-studio-hud-metrics-tail.is-hidden,.agy-studio-hud-top-ctx.is-hidden{display:none}.agy-studio-hud-top-ctx{display:none;align-items:center;gap:4px;padding:1px 6px;border:none;border-radius:6px;background:var(--hud-chip-bg);color:var(--hud-fg-body);font:inherit;font-family:var(--hud-mono);font-size:10.5px;font-weight:500;cursor:pointer;flex-shrink:0;white-space:nowrap;transition:background-color 0.14s ease}.agy-studio-hud-top-ctx:hover,.agy-studio-hud-top-ctx:focus-visible{background:var(--hud-bg-hover);outline:none}.agy-studio-hud-top.is-footer-ctx-hidden .agy-studio-hud-top-ctx:not(.is-hidden){display:inline-flex}.agy-studio-hud-top-ctx-ring{display:block;width:11px;height:11px;transform:rotate(-90deg);flex-shrink:0}.agy-studio-hud-hair{width:1px;height:9px;background:var(--hud-hair);flex-shrink:0}.agy-studio-hud-hair.is-hidden{display:none}.agy-studio-hud-kv{display:inline-flex;align-items:baseline;gap:3.5px;white-space:nowrap;flex-shrink:0;min-width:0}.agy-studio-hud-kv.is-hidden{display:none}.agy-studio-hud-k{font-size:10.5px;color:var(--hud-muted);font-weight:400}.agy-studio-hud-v{font-size:11px;color:var(--hud-fg-body);font-weight:500;letter-spacing:-0.01em}.agy-studio-hud-top-cost .agy-studio-hud-v{color:var(--hud-fg-strong);font-weight:550}.agy-studio-hud-v.is-muted{color:var(--hud-muted);font-weight:400}.agy-studio-hud-v.is-live{color:var(--hud-accent)}.agy-studio-hud-top-fold{display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;padding:0;border:none;border-radius:5px;background:transparent;color:var(--hud-muted);cursor:pointer;flex-shrink:0;transition:background-color 0.14s ease,color 0.14s ease,transform 0.12s ease}.agy-studio-hud-top-fold svg{transition:transform 0.18s ease}.agy-studio-hud-top-fold:hover,.agy-studio-hud-top-fold:focus-visible{background:var(--hud-bg-hover);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-top-fold:active{transform:scale(0.92)}.agy-studio-hud-popover{position:absolute;bottom:calc(100% + 9px);left:0;width:320px;max-width:calc(100vw - 24px);padding:14px 16px;border-radius:14px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(20px) saturate(150%);-webkit-backdrop-filter:blur(20px) saturate(150%);color:var(--hud-fg);opacity:0;visibility:hidden;transform:translateY(6px) scale(0.985);transform-origin:bottom left;transition:opacity 0.18s cubic-bezier(0.16,1,0.3,1),transform 0.18s cubic-bezier(0.16,1,0.3,1),visibility 0.18s ease;pointer-events:none;z-index:99999;white-space:normal;text-align:left;contain:style}.agy-studio-hud-top-inner > .agy-studio-hud-popover{overflow-y:auto;overscroll-behavior:contain}.agy-studio-hud-popover.is-top-portal{position:fixed;top:auto;right:auto;max-width:calc(100vw - 16px);z-index:2147483640;overflow-y:auto;overscroll-behavior:contain}.agy-studio-hud-perf-pop{width:min(100%,340px);max-width:100%;left:0;bottom:calc(100% + 7px);padding:14px 16px;transform-origin:bottom left}.agy-studio-hud-seg:not(.is-open) > .agy-studio-hud-ctx-pop{left:auto;right:0}.agy-studio-hud-ctx-pop{width:336px;padding:14px 16px;bottom:calc(100% + 8px)}.agy-studio-hud-ctx-pop.is-fixed-anchor{position:fixed;left:var(--hud-ctx-fixed-left,12px);right:auto;bottom:var(--hud-ctx-fixed-bottom,12px);width:var(--hud-ctx-fixed-w,320px);max-width:calc(100vw - 16px);z-index:2147483640;transform-origin:bottom right}.agy-studio-hud-fold-pop{width:356px;padding:13px 15px 12px;bottom:calc(100% + 11px)}.agy-studio-hud-fold-pop::after{bottom:-13px;height:13px}.agy-studio-hud-subagent-pop{width:min(100%,440px);max-width:100%;left:auto;right:0;bottom:calc(100% + 7px);padding:14px 16px;transform-origin:bottom right}.agy-studio-hud-pop-head-l,.agy-studio-hud-pop-head-r{display:inline-flex;align-items:center;gap:6px;min-width:0}.agy-studio-hud-pop-head-r{flex-shrink:0}.agy-studio-hud-pop-dot{width:5.5px;height:5.5px;border-radius:9999px;background:var(--hud-accent);flex-shrink:0;box-shadow:0 0 0 3px var(--hud-accent-soft);animation:agyStudioPulse 1.3s ease-in-out infinite}.agy-studio-hud-perf-head{margin-bottom:10px}.agy-studio-hud-perf-title{font-size:11.5px;font-weight:500;color:var(--hud-muted);letter-spacing:0}.agy-studio-hud-soft-card{border-radius:0;background:transparent;border:none;padding:0;margin-bottom:10px;display:flex;flex-direction:column;gap:0}.agy-studio-hud-hop-box{border-radius:0;background:transparent;border-top:1px solid color-mix(in srgb,var(--hud-fg) 8%,transparent);padding:10px 0 0;margin-top:10px;display:flex;flex-direction:column;gap:4px}.agy-studio-hud-pipe-row{display:flex;align-items:center;justify-content:space-between;gap:8px;min-width:0}.agy-studio-hud-pipe-left{display:inline-flex;align-items:center;gap:6px;min-width:0;flex:1}.agy-studio-hud-hop-node{color:var(--hud-fg-body);font-weight:500;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}.agy-studio-hud-hop-node.is-strat{padding:1px 6px;border-radius:5px;font-size:10px;font-weight:450;background:var(--hud-chip-bg);border:none;color:var(--hud-sec);flex-shrink:0}.agy-studio-hud-hop-node.is-relay{color:var(--hud-fg-body)}.agy-studio-hud-hop-node.is-warn{background:var(--hud-warn-soft);color:var(--hud-warn)}.agy-studio-hud-hop-node.is-acc{font-size:11.5px;font-weight:500;color:var(--hud-fg-strong)}.agy-studio-hud-pipe-sub .agy-studio-hud-hop-node{text-align:right;font-size:10.5px;color:var(--hud-sec);font-weight:450}.agy-studio-hud-pipe-quota{font-family:var(--hud-mono);font-size:11px;font-weight:550;padding:0;background:transparent;color:var(--hud-sec);white-space:nowrap;flex-shrink:0}.agy-studio-hud-pipe-quota.is-ok{color:var(--hud-ring-ok)}.agy-studio-hud-pipe-quota.is-warn{color:var(--hud-ring-warn)}.agy-studio-hud-pipe-quota.is-danger{color:var(--hud-ring-danger)}.agy-studio-hud-pipe-sub{display:flex;align-items:center;justify-content:space-between;gap:6px;font-size:10.5px;color:var(--hud-muted);min-width:0}.agy-studio-hud-hop-reason{font-size:10.5px;color:var(--hud-muted);line-height:1.4;word-break:break-word}.agy-studio-hud-hop-box.is-hidden,.agy-studio-hud-pipe-row.is-hidden,.agy-studio-hud-hop-node.is-hidden,.agy-studio-hud-pipe-quota.is-hidden,.agy-studio-hud-pipe-sub.is-hidden,.agy-studio-hud-hop-reason.is-hidden{display:none}.agy-studio-hud-hero-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px;margin:0}.agy-studio-hud-hero-card{padding:0;border-radius:0;background:transparent;border:none;display:flex;flex-direction:column;gap:2px;min-width:0}.agy-studio-hud-hero-card-r{align-items:flex-end;text-align:right}.agy-studio-hud-hero-k{font-size:10.5px;font-weight:400;color:var(--hud-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-hero-v{font-family:var(--hud-mono);font-size:16px;font-weight:600;letter-spacing:-0.02em;line-height:1.2;color:var(--hud-fg-strong);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-hero-v.is-muted{color:var(--hud-muted);font-weight:450;opacity:0.72}.agy-studio-hud-hero-sub{font-family:var(--hud-mono);font-size:10px;font-weight:400;color:var(--hud-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;line-height:1.3}.agy-studio-hud-hero-sub.is-hidden{display:none}.agy-studio-hud-trace-matrix{display:flex;flex-direction:column;margin-bottom:10px;padding-top:10px;border-top:1px solid color-mix(in srgb,var(--hud-fg) 8%,transparent)}.agy-studio-hud-tm-head{display:grid;grid-template-columns:minmax(48px,0.72fr) minmax(0,1fr) minmax(0,1fr);align-items:center;gap:8px;padding:0 0 6px;font-size:11px;font-weight:450;color:var(--hud-muted)}.agy-studio-hud-tm-head-turn,.agy-studio-hud-tm-head-sess{text-align:right}.agy-studio-hud-tm-head-sess{color:var(--hud-sec)}.agy-studio-hud-tm-row{display:grid;grid-template-columns:minmax(48px,0.72fr) minmax(0,1fr) minmax(0,1fr);align-items:start;gap:8px;padding:4px 0;border-radius:6px;cursor:default}.agy-studio-hud-tm-label{font-size:12px;font-weight:450;color:var(--hud-fg-body);white-space:nowrap;line-height:18px}.agy-studio-hud-tm-cell{display:flex;flex-direction:column;align-items:flex-end;gap:1px;min-width:0;text-align:right}.agy-studio-hud-tm-val{font-family:var(--hud-mono);font-size:12px;font-weight:500;color:var(--hud-fg-strong);white-space:nowrap;line-height:18px;font-variant-numeric:tabular-nums;transition:color 0.14s ease}.agy-studio-hud-tm-val.is-muted{color:var(--hud-muted);font-weight:400;opacity:0.72}.agy-studio-hud-tm-val.is-cache{color:var(--hud-fg-strong);font-weight:500}.agy-studio-hud-tm-val.is-cost{color:var(--hud-fg-strong);font-weight:500}.agy-studio-hud-tm-val.is-live{color:var(--hud-accent)}.agy-studio-hud-tm-note{font-size:10px;font-weight:400;color:var(--hud-muted);white-space:nowrap;line-height:1.25}.agy-studio-hud-tm-note.is-hidden{display:none}.agy-studio-hud-perf-strip{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin-top:0;padding:10px 0 0;border-radius:0;background:transparent;border-top:1px solid color-mix(in srgb,var(--hud-fg) 8%,transparent)}.agy-studio-hud-ps-cell{padding:0;border-radius:0;background:transparent;border:none;display:flex;flex-direction:column;gap:2px;min-width:0}.agy-studio-hud-ps-label{font-size:10px;font-weight:400;color:var(--hud-muted);white-space:nowrap}.agy-studio-hud-ps-val{font-family:var(--hud-mono);font-size:12.5px;font-weight:550;color:var(--hud-fg-strong);font-variant-numeric:tabular-nums;white-space:nowrap;line-height:1.25;transition:color 0.14s ease}.agy-studio-hud-ps-val.is-muted{color:var(--hud-muted);font-weight:400;opacity:0.72}.agy-studio-hud-ps-val.is-live{color:var(--hud-accent)}.agy-studio-hud-ps-avg{display:flex;align-items:center;gap:3px;font-family:var(--hud-mono);font-size:10px;font-weight:400;color:var(--hud-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-variant-numeric:tabular-nums}.agy-studio-hud-ps-avg-val{color:var(--hud-sec);font-weight:500}.agy-studio-hud-ps-avg-val.is-muted{color:var(--hud-muted);font-weight:400;opacity:0.72}.agy-studio-hud-ps-cell:has(> .agy-studio-hud-ps-val.is-muted):not(:has(.agy-studio-hud-ps-avg-val.is-muted)) > .agy-studio-hud-ps-val{display:none}.agy-studio-hud-ps-cell:has(> .agy-studio-hud-ps-val.is-muted):not(:has(.agy-studio-hud-ps-avg-val.is-muted)) > .agy-studio-hud-ps-avg{flex-direction:column-reverse;align-items:flex-start;gap:2px}.agy-studio-hud-ps-cell:has(> .agy-studio-hud-ps-val.is-muted):not(:has(.agy-studio-hud-ps-avg-val.is-muted)) .agy-studio-hud-ps-avg-val{font-size:12.5px;font-weight:550;color:var(--hud-fg-strong);line-height:1.25}.agy-studio-hud-ps-cell:has(.agy-studio-hud-ps-avg-val.is-muted) > .agy-studio-hud-ps-avg{display:none}.agy-studio-hud-popover.align-right{left:auto;right:0;transform-origin:bottom right}.agy-studio-hud-popover::after{content: '';position:absolute;left:0;right:0;bottom:-11px;height:11px}.agy-studio-hud-seg.is-open .agy-studio-hud-popover,.agy-studio-hud-ctx-pop.is-open,.agy-studio-hud-perf-pop.is-open,.agy-studio-hud-subagent-pop.is-open{opacity:1;visibility:visible;transform:translateY(0) scale(1);pointer-events:auto}.agy-studio-hud-pop-head{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:11px;font-weight:600;font-size:12px;color:var(--hud-fg-strong);letter-spacing:-0.01em}.agy-studio-hud-pop-head > span:first-child{white-space:nowrap;flex-shrink:0}.agy-studio-hud-pop-badges{display:inline-flex;align-items:center;gap:5px;min-width:0}.agy-studio-hud-pop-badge{font-size:10.5px;font-weight:450;color:var(--hud-muted);max-width:112px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-pop-badge.is-hidden,.agy-studio-hud-pop-src.is-hidden{display:none}.agy-studio-hud-pop-src{font-size:10.5px;font-weight:400;padding:0;border-radius:0;background:transparent;border:none;color:var(--hud-muted);white-space:nowrap;flex-shrink:0}.agy-studio-hud-pop-src.is-live{background:transparent;font-weight:500}.agy-studio-hud-pop-src.is-live,.agy-studio-hud-pop-badge.is-live{color:var(--hud-accent)}.agy-studio-hud-pop-src.is-warn,.agy-studio-hud-v.is-warn,.agy-studio-hud-pop-badge.is-warn{color:var(--hud-warn)}.agy-studio-hud-pop-src.is-danger,.agy-studio-hud-v.is-danger,.agy-studio-hud-pop-badge.is-danger{color:var(--hud-danger)}.agy-studio-hud-ctx-head{margin-bottom:6px}.agy-studio-hud-ctx-title{font-size:11.5px;font-weight:500;color:var(--hud-muted);letter-spacing:0}.agy-studio-hud-ctx-meter{display:flex;flex-direction:column;gap:8px;margin-bottom:10px}.agy-studio-hud-ctx-meter-top{display:flex;align-items:baseline;justify-content:space-between;gap:8px;min-width:0}.agy-studio-hud-ctx-model{font-family:var(--hud-mono);font-size:10.5px;font-weight:450;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:175px}.agy-studio-hud-ctx-model.is-hidden,.agy-studio-hud-ctx-ratio.is-hidden,.agy-studio-hud-bar-fill.is-hidden,.agy-studio-hud-bar-segs.is-hidden,.agy-studio-hud-bar-seg.is-hidden{display:none}.agy-studio-hud-ctx-pct{font-size:14px;font-weight:600;color:var(--hud-fg-strong);font-variant-numeric:tabular-nums;flex-shrink:0;line-height:1.2;letter-spacing:-0.015em}.agy-studio-hud-ctx-ratio{font-family:var(--hud-mono);font-size:11.5px;font-weight:450;color:var(--hud-muted);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-bar{position:relative;width:100%;height:6px;border-radius:9999px;background:color-mix(in srgb,var(--hud-fg) 8%,transparent);overflow:hidden}.agy-studio-hud-bar-fill{height:100%;width:0%;border-radius:9999px;background:var(--hud-ring-ok);transition:width 0.25s cubic-bezier(0.16,1,0.3,1),background-color 0.2s ease}.agy-studio-hud-bar-segs{display:flex;align-items:stretch;width:100%;height:100%;gap:1.5px}.agy-studio-hud-bar-seg{height:100%;min-width:2px;transition:width 0.25s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-bar-seg:first-child{border-top-left-radius:9999px;border-bottom-left-radius:9999px}.agy-studio-hud-bar-threshold{position:absolute;top:0;bottom:0;width:1.5px;background:var(--hud-pop-bg);opacity:0.9;pointer-events:none;display:none;z-index:2}.agy-studio-hud-rows{display:flex;flex-direction:column;gap:1px}.agy-studio-hud-rows.is-generic .agy-studio-hud-dot{display:none}.agy-studio-hud-row{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12px;padding:3px 0;min-width:0}.agy-studio-hud-row.is-meta{font-size:11px;padding:2.5px 0}.agy-studio-hud-row.is-meta .agy-studio-hud-row-left{color:var(--hud-muted);font-weight:400}.agy-studio-hud-row.is-meta .agy-studio-hud-row-val{font-size:11px;font-weight:450;color:var(--hud-sec)}.agy-studio-hud-row:not(.is-meta) + .agy-studio-hud-row.is-meta{margin-top:5px;padding-top:7px;border-top:1px solid color-mix(in srgb,var(--hud-fg) 6%,transparent)}.agy-studio-hud-row-left{display:inline-flex;align-items:center;gap:7px;color:var(--hud-fg-body);font-weight:450;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-dot{width:6.5px;height:6.5px;border-radius:9999px;flex-shrink:0;opacity:0.9}.agy-studio-hud-row.is-free .agy-studio-hud-dot{background:color-mix(in srgb,var(--hud-fg) 7%,transparent) !important;box-shadow:inset 0 0 0 1px color-mix(in srgb,var(--hud-fg) 20%,transparent);opacity:1}.agy-studio-hud-row.is-free .agy-studio-hud-row-left,.agy-studio-hud-row.is-free .agy-studio-hud-row-val{color:var(--hud-muted);font-weight:400}.agy-studio-hud-row-val{font-family:var(--hud-mono);font-size:11.5px;font-weight:500;color:var(--hud-fg-body);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex-shrink:0;max-width:196px}.agy-studio-hud-fold-pop .agy-studio-hud-pop-head{margin-bottom:10px}.agy-studio-hud-fold-tip{font-size:10px;font-weight:400;color:var(--hud-muted);white-space:nowrap;flex-shrink:0}.agy-studio-hud-fold-route{padding:9px 0;border-top:1px solid var(--hud-hair);display:flex;flex-direction:column;gap:4px;min-width:0}.agy-studio-hud-fold-route-model{font-size:11px;font-weight:450;color:var(--hud-sec);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-fold-route-empty{font-size:11px;color:var(--hud-muted)}.agy-studio-hud-row.is-hidden,.agy-studio-hud-fold-route-model.is-hidden,.agy-studio-hud-fold-route-empty.is-hidden{display:none}.agy-studio-hud-fold-metrics{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,0.9fr) minmax(0,1.18fr);gap:10px;padding:9px 0;border-top:1px solid var(--hud-hair)}.agy-studio-hud-fold-perf{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;padding:9px 0 0;border-top:1px solid var(--hud-hair)}.agy-studio-hud-fold-card{display:flex;flex-direction:column;gap:3px;min-width:0}.agy-studio-hud-fold-card.is-end{align-items:flex-end;text-align:right}.agy-studio-hud-fold-card-k{font-size:10.5px;font-weight:450;color:var(--hud-muted);white-space:nowrap;line-height:1.25}.agy-studio-hud-fold-card-v{font-size:12px;font-weight:550;color:var(--hud-fg-body);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;line-height:1.3;letter-spacing:-0.01em}.agy-studio-hud-fold-card.is-emphasis .agy-studio-hud-fold-card-v{font-weight:600;color:var(--hud-fg-strong)}.agy-studio-hud-fold-card-v.is-muted{color:var(--hud-muted);font-weight:450;opacity:0.72}.agy-studio-hud-fold-card-v.is-live{color:var(--hud-accent)}.agy-studio-hud-toast{position:absolute;bottom:calc(100% + 9px);right:0;width:max-content;max-width:min(240px,90vw);padding:5px 10px;border-radius:9px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(12px);-webkit-backdrop-filter:blur(12px);color:var(--hud-fg-body);font-size:11px;white-space:normal;overflow-wrap:anywhere;line-height:1.45;pointer-events:none;opacity:0;transform:translateY(4px);transition:opacity 0.15s ease,transform 0.15s ease;z-index:99999}.agy-studio-hud-toast.is-visible{opacity:1;transform:translateY(0)}.agy-studio-hud-toast.has-action{display:inline-flex;align-items:center;gap:8px;max-width:min(310px,90vw);pointer-events:auto}.agy-studio-hud-toast-msg{min-width:0}.agy-studio-hud-toast-action{flex:0 0 auto;padding:1.5px 7px;border-radius:6px;border:1px solid var(--hud-pop-border);background:var(--hud-soft);color:var(--hud-fg-body);font:inherit;font-size:10.5px;font-weight:600;line-height:1.45;cursor:pointer;pointer-events:auto;transition:background-color 0.12s ease,border-color 0.12s ease}.agy-studio-hud-toast-action:hover{background:var(--hud-pop-border)}.agy-studio-hud-opt-menu-btn{position:relative;display:inline-flex;align-items:center;justify-content:center;width:15px;height:24px;margin-left:-2px;padding:0;border:none;border-radius:6px;background:transparent;color:var(--hud-muted);cursor:pointer;outline:none;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-opt-menu-btn.is-hidden,.agy-studio-hud-opt-preset-dot.is-hidden{display:none}.agy-studio-hud-opt-menu-btn:hover,.agy-studio-hud-opt-menu-btn:focus-visible,.agy-studio-hud-opt-menu-btn.is-open{background:var(--hud-bg-hover);color:var(--hud-fg-strong)}.agy-studio-hud-opt-menu-btn.has-presets{color:var(--hud-accent)}.agy-studio-hud-opt-chev{display:block;transition:transform 0.16s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-opt-menu-btn.is-open .agy-studio-hud-opt-chev{transform:rotate(180deg)}.agy-studio-hud-opt-preset-dot{position:absolute;top:4px;right:2px;width:4px;height:4px;border-radius:9999px;background:var(--hud-accent)}.agy-studio-hud-btn.has-presets .agy-studio-hud-spark{color:var(--hud-accent);opacity:0.96}.agy-studio-hud-opt-pop{position:fixed;width:min(332px,calc(100vw - 20px));max-height:calc(100vh - 24px);overflow-y:auto;padding:12px;border-radius:14px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(22px) saturate(160%);-webkit-backdrop-filter:blur(22px) saturate(160%);color:var(--hud-fg);display:flex;flex-direction:column;gap:10px;opacity:0;visibility:hidden;pointer-events:none;transform:translateY(6px) scale(0.98);transform-origin:bottom right;transition:opacity 0.16s cubic-bezier(0.16,1,0.3,1),transform 0.16s cubic-bezier(0.16,1,0.3,1),visibility 0.16s ease;z-index:2147483645;white-space:normal;text-align:left}.agy-studio-hud-opt-pop.is-below{transform:translateY(-6px) scale(0.98);transform-origin:top right}.agy-studio-hud-opt-pop.is-open{opacity:1;visibility:visible;pointer-events:auto;transform:translateY(0) scale(1)}.agy-studio-hud-opt-pop-head{display:flex;align-items:center;justify-content:space-between;gap:8px;padding-bottom:8px;border-bottom:1px solid var(--hud-hair)}.agy-studio-hud-opt-pop-head-l{display:inline-flex;align-items:center;gap:6px;min-width:0}.agy-studio-hud-opt-pop-ico{width:13px;height:13px;flex-shrink:0;color:var(--hud-accent)}.agy-studio-hud-opt-pop-title{font-size:12.5px;font-weight:600;color:var(--hud-fg-strong);letter-spacing:-0.01em;white-space:nowrap}.agy-studio-hud-opt-pop-hint{font-size:11px;font-weight:400;color:var(--hud-muted);white-space:nowrap}.agy-studio-hud-opt-pop-count{padding:1px 6px;border-radius:6px;background:var(--hud-chip-bg);color:var(--hud-fg-body);font-size:11px;font-weight:500;line-height:1.4;white-space:nowrap}.agy-studio-hud-opt-pop-clear{appearance:none;border:none;background:transparent;color:var(--hud-muted);font:inherit;font-size:11px;font-weight:500;cursor:pointer;padding:2px 6px;border-radius:6px;flex-shrink:0;transition:background-color 0.12s ease,color 0.12s ease}.agy-studio-hud-opt-pop-clear:hover,.agy-studio-hud-opt-pop-clear:focus-visible{background:var(--hud-bg-hover);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-opt-pop-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:7px}.agy-studio-hud-opt-pop-chip{appearance:none;position:relative;display:flex;flex-direction:column;align-items:stretch;gap:3px;min-width:0;padding:8px 9px;border-radius:10px;border:1px solid var(--hud-hair);background:var(--hud-soft);color:var(--hud-fg-body);font:inherit;text-align:left;cursor:pointer;outline:none;transition:border-color 0.14s ease,background-color 0.14s ease,box-shadow 0.14s ease,transform 0.1s ease}.agy-studio-hud-opt-pop-chip:hover{background:var(--hud-bg-hover);border-color:color-mix(in srgb,var(--hud-accent) 42%,var(--hud-pop-border))}.agy-studio-hud-opt-pop-chip:focus-visible{border-color:var(--hud-accent);box-shadow:0 0 0 2px var(--hud-accent-soft)}.agy-studio-hud-opt-pop-chip:active{transform:scale(0.985)}.agy-studio-hud-opt-pop-chip.is-active{border-color:color-mix(in srgb,var(--hud-accent) 68%,transparent);background:color-mix(in srgb,var(--hud-accent) 11%,var(--hud-pop-bg));box-shadow:inset 0 0 0 1px color-mix(in srgb,var(--hud-accent) 14%,transparent)}.agy-studio-hud-opt-pop-chip-top{display:flex;align-items:center;justify-content:space-between;gap:6px;min-width:0}.agy-studio-hud-opt-pop-chip-name{font-size:12px;font-weight:500;color:var(--hud-fg-strong);line-height:1.3;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-opt-pop-chip.is-active .agy-studio-hud-opt-pop-chip-name{font-weight:600}.agy-studio-hud-opt-pop-chip-check{display:inline-flex;align-items:center;justify-content:center;width:15px;height:15px;border-radius:9999px;flex-shrink:0;border:1.25px solid color-mix(in srgb,var(--hud-fg) 22%,transparent);background:transparent;color:transparent;transition:background-color 0.14s ease,border-color 0.14s ease,color 0.14s ease,transform 0.14s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-opt-pop-chip:hover .agy-studio-hud-opt-pop-chip-check{border-color:color-mix(in srgb,var(--hud-accent) 55%,transparent)}.agy-studio-hud-opt-pop-chip.is-active .agy-studio-hud-opt-pop-chip-check{border-color:var(--hud-accent);background:var(--hud-accent);color:var(--hud-accent-fg)}.agy-studio-hud-opt-pop-chip-check svg{width:9px;height:9px;opacity:0;transform:scale(0.7);transition:opacity 0.12s ease,transform 0.14s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-opt-pop-chip.is-active .agy-studio-hud-opt-pop-chip-check svg{opacity:1;transform:scale(1)}.agy-studio-hud-opt-pop-chip-desc{font-size:11px;font-weight:400;color:var(--hud-muted);line-height:1.35;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-opt-pop-chip.is-active .agy-studio-hud-opt-pop-chip-desc{color:var(--hud-sec)}.agy-studio-hud-opt-pop-foot{display:flex;align-items:center;justify-content:space-between;gap:10px;padding-top:9px;border-top:1px solid var(--hud-hair)}.agy-studio-hud-opt-pop-model{min-width:0;flex:1;font-family:var(--hud-mono);font-size:11px;font-weight:400;color:var(--hud-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-opt-pop-run{appearance:none;flex:0 0 auto;display:inline-flex;align-items:center;gap:4px;height:26px;padding:0 11px;border-radius:8px;border:none;background:var(--hud-accent);color:var(--hud-accent-fg);font:inherit;font-size:11.5px;font-weight:600;line-height:1;cursor:pointer;outline:none;transition:filter 0.12s ease,transform 0.1s ease,box-shadow 0.14s ease}.agy-studio-hud-opt-pop-run:hover{filter:brightness(1.06)}.agy-studio-hud-opt-pop-run:focus-visible{box-shadow:0 0 0 2px var(--hud-pop-bg),0 0 0 4px var(--hud-accent)}.agy-studio-hud-opt-pop-run:active{transform:scale(0.97)}.agy-studio-hud-opt-pop-run svg{width:11px;height:11px;flex-shrink:0}.agy-studio-hud-opt-pop-run-kbd{margin-left:2px;padding:1px 4.5px;border-radius:4px;background:color-mix(in srgb,var(--hud-accent-fg) 16%,transparent);font-family:var(--hud-mono);font-size:10px;font-weight:600;line-height:1.25;color:var(--hud-accent-fg);opacity:0.92}@media (max-width:300px){.agy-studio-hud-opt-pop-grid{grid-template-columns:minmax(0,1fr)}}.agy-studio-hud-top.is-medium .agy-studio-hud-metrics-tail{display:none}.agy-studio-hud-top.is-narrow{padding:2px 6px 6px}.agy-studio-hud-top.is-narrow .agy-studio-hud-top-inner{gap:2px}.agy-studio-hud-top.is-narrow .agy-studio-hud-route-row{gap:4px 8px}.agy-studio-hud-top.is-narrow .agy-studio-hud-metrics-row{gap:4px 8px}.agy-studio-hud-top.is-narrow .agy-studio-hud-model-chip,.agy-studio-hud-top.is-narrow .agy-studio-hud-arrow-sep,.agy-studio-hud-top.is-narrow .agy-studio-hud-strategy-tag,.agy-studio-hud-top.is-narrow .agy-studio-hud-top-usage,.agy-studio-hud-top.is-narrow .agy-studio-hud-m-out,.agy-studio-hud-top.is-narrow .agy-studio-hud-m-ttft{display:none}.agy-studio-hud-top.is-narrow .agy-studio-hud-top-cost::before{display:none}.agy-studio-hud-top.is-narrow .agy-studio-hud-account-pill{min-width:0;max-width:none}.agy-studio-hud-top.is-compact{padding:2px 4px 6px}.agy-studio-hud-top.is-compact .agy-studio-hud-route-row{gap:4px 6px}.agy-studio-hud-top.is-compact .agy-studio-hud-metrics-row{gap:4px 8px}.agy-studio-hud-top.is-compact .agy-studio-hud-account-pill{max-width:112px}.agy-studio-hud-top.is-compact .agy-studio-hud-m-cache,.agy-studio-hud-top.is-compact .agy-studio-hud-hair{display:none}.agy-studio-hud.is-trim-avg-1 .agy-studio-hud-session-avg > .agy-studio-hud-kv:nth-child(n+3){display:none}.agy-studio-hud.is-trim-avg-2 .agy-studio-hud-session-avg > .agy-studio-hud-kv:nth-child(n+2){display:none}.agy-studio-hud.is-hide-avg .agy-studio-hud-session-avg,.agy-studio-hud.is-narrow .agy-studio-hud-session-avg{display:none}.agy-studio-hud.is-narrow .agy-studio-hud-cap,.agy-studio-hud.is-narrow .agy-studio-hud-cap-sep{display:none}.agy-studio-hud.is-compact{gap:1px;padding:0}.agy-studio-hud.is-compact .agy-studio-hud-pct,.agy-studio-hud.is-compact .agy-studio-hud-seg-text{display:none}.agy-studio-hud.is-compact .agy-studio-hud-btn{width:22px;padding:0}.agy-studio-hud.is-compact .agy-studio-hud-opt-menu-btn{display:none}.agy-studio-hud.is-compact .agy-studio-hud-sep{margin:0 2px}.agy-studio-hud.is-compact .agy-studio-hud-seg{padding:0 4px}.agy-studio-hud.is-minimal .agy-studio-hud-seg:not(.is-open),.agy-studio-hud.is-minimal .agy-studio-hud-sep,.agy-studio-hud.is-native-ctx .agy-studio-hud-seg:not(.is-open),.agy-studio-hud.is-native-ctx .agy-studio-hud-sep{display:none}.agy-studio-hud.is-minimal .agy-studio-hud-seg.is-open,.agy-studio-hud.is-hud-clipped .agy-studio-hud-seg.is-open,.agy-studio-hud.is-native-ctx .agy-studio-hud-seg.is-open{display:block;position:fixed;left:0;top:0;width:0;height:0;padding:0;margin:0;background:transparent;pointer-events:none;z-index:99999}.agy-studio-hud.is-minimal .agy-studio-hud-seg.is-open > :not(.agy-studio-hud-popover),.agy-studio-hud.is-hud-clipped .agy-studio-hud-seg.is-open > :not(.agy-studio-hud-popover),.agy-studio-hud.is-native-ctx .agy-studio-hud-seg.is-open > :not(.agy-studio-hud-popover){display:none}.agy-studio-hud.is-hud-clipped:not(:has(> .agy-studio-hud-seg.is-open)):not(:has(> .agy-studio-hud-toast.is-visible)){display:none !important}.agy-studio-hud.is-hud-clipped:has(> .agy-studio-hud-seg.is-open){position:fixed;left:0;top:0;width:0;height:0;padding:0;overflow:visible;pointer-events:none}.agy-studio-hud.is-hud-clipped:has(> .agy-studio-hud-seg.is-open) > :not(.agy-studio-hud-seg.is-open){display:none !important}@keyframes agyStudioEnter{from{opacity:0;transform:translateY(4px)}to{opacity:1;transform:translateY(0)}}@keyframes agyStudioSpin{from{transform:rotate(0deg)}to{transform:rotate(360deg)}}@keyframes agyStudioPulse{0%,100%{opacity:0.42;transform:scale(0.88)}50%{opacity:1;transform:scale(1.22)}}@media (prefers-reduced-motion:reduce){.agy-studio-hud,.agy-studio-hud *,.agy-studio-hud::before,.agy-studio-hud-top,.agy-studio-hud-top *,.agy-studio-hud-ctx-pop,.agy-studio-hud-ctx-pop *,.agy-studio-hud-opt-pop,.agy-studio-hud-opt-pop *{transition:none !important;animation:none !important}}.agy-studio-hud-quota-trigger{position:relative;display:inline-flex;align-items:center;gap:4px;height:20px;padding:0 4px;margin:0;border:none;border-radius:6px;background:transparent;color:var(--hud-sec);font:inherit;cursor:pointer;outline:none;white-space:nowrap;flex:0 0 auto;transition:background-color 0.14s cubic-bezier(0.22,1,0.36,1),color 0.14s ease}.agy-studio-hud-quota-trigger:hover,.agy-studio-hud-quota-trigger:focus-visible,.agy-studio-hud-quota-trigger.is-open{background:var(--hud-bg-hover)}.agy-studio-hud-quota-trigger.is-readonly{cursor:default}.agy-studio-hud-quota-trigger.is-readonly:hover{background:transparent}.agy-studio-hud-quota-trigger.is-hidden{display:none}.agy-studio-hud-quota-pair{display:inline-flex;align-items:center;gap:5px;line-height:1}.agy-studio-hud-qwin{display:inline-flex;align-items:center;gap:3px;line-height:1}.agy-studio-hud-qwin.is-hidden{display:none}.agy-studio-hud-qwin-k{font-size:10.5px;line-height:1;font-weight:400;color:var(--hud-muted)}.agy-studio-hud-qwin-v{font-size:10.5px;line-height:1;font-weight:550;color:var(--hud-fg-body);letter-spacing:-0.01em}.agy-studio-hud-qwin.is-ok .agy-studio-hud-qwin-v{color:var(--hud-ok);font-weight:550}.agy-studio-hud-qwin.is-warn .agy-studio-hud-qwin-k{color:color-mix(in srgb,var(--hud-warn) 78%,var(--hud-muted))}.agy-studio-hud-qwin.is-warn .agy-studio-hud-qwin-v{color:var(--hud-warn);font-weight:580}.agy-studio-hud-qwin.is-danger .agy-studio-hud-qwin-k{color:color-mix(in srgb,var(--hud-danger) 82%,var(--hud-muted))}.agy-studio-hud-qwin.is-danger .agy-studio-hud-qwin-v{color:var(--hud-danger);font-weight:600}.agy-studio-hud-qwin-dot{color:var(--hud-muted);opacity:0.45;font-size:10.5px;line-height:1}.agy-studio-hud-qwin-dot.is-hidden{display:none}.agy-studio-hud-top:has(.agy-studio-hud-quota-pop.is-open){z-index:95}.agy-studio-hud-quota-pop{width:min(100%,344px);max-width:100%;left:0;bottom:calc(100% + 7px);padding:12px 14px 11px;transform-origin:bottom center}.agy-studio-hud-quota-pop.is-open{opacity:1;visibility:visible;transform:translateY(0) scale(1);pointer-events:auto}.agy-studio-hud-quota-head{margin-bottom:9px;padding-bottom:8px;border-bottom:1px solid var(--hud-hair)}.agy-studio-hud-quota-title{font-size:12px;font-weight:600;color:var(--hud-fg-strong);letter-spacing:-0.01em}.agy-studio-hud-quota-acc{font-size:10.5px;font-weight:450;color:var(--hud-muted);max-width:210px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-quota-acc.is-hidden{display:none}.agy-studio-hud-quota-pools{display:flex;flex-direction:column;gap:9px}.agy-studio-hud-quota-pool{display:flex;flex-direction:column;gap:5px}.agy-studio-hud-quota-pool.is-hidden{display:none}.agy-studio-hud-quota-pool.is-secondary{opacity:0.88}.agy-studio-hud-quota-pool:not(.is-hidden) ~ .agy-studio-hud-quota-pool:not(.is-hidden){padding-top:8px;border-top:1px solid color-mix(in srgb,var(--hud-fg) 6%,transparent)}.agy-studio-hud-quota-pool-head{display:flex;align-items:center;justify-content:space-between;gap:8px}.agy-studio-hud-quota-pool-name{font-size:11.5px;font-weight:600;color:var(--hud-fg-strong);letter-spacing:-0.01em}.agy-studio-hud-quota-pool-active{font-size:10px;font-weight:550;color:var(--hud-accent)}.agy-studio-hud-quota-pool-active.is-hidden{display:none}.agy-studio-hud-quota-wins{display:grid;grid-template-columns:repeat(auto-fit,minmax(126px,1fr));gap:10px}.agy-studio-hud-quota-win{display:flex;flex-direction:column;gap:3.5px;min-width:0}.agy-studio-hud-quota-win.is-hidden{display:none}.agy-studio-hud-quota-win-top{display:flex;align-items:baseline;justify-content:space-between;gap:6px;min-width:0}.agy-studio-hud-quota-win-label{font-size:10.5px;font-weight:500;color:var(--hud-muted);white-space:nowrap;flex-shrink:0}.agy-studio-hud-quota-win-reset{font-size:10px;font-weight:400;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;line-height:1.2}.agy-studio-hud-quota-win-reset.is-hidden{display:none}.agy-studio-hud-quota-win-pct{font-size:11.5px;font-weight:600;font-variant-numeric:tabular-nums;color:var(--hud-fg-strong);white-space:nowrap;flex-shrink:0}.agy-studio-hud-quota-win-pct.is-ok{color:var(--hud-ok)}.agy-studio-hud-quota-win-pct.is-warn{color:var(--hud-warn)}.agy-studio-hud-quota-win-pct.is-danger{color:var(--hud-danger)}.agy-studio-hud-quota-bar{width:100%;height:3.5px;border-radius:9999px;background:color-mix(in srgb,var(--hud-fg) 9%,transparent);overflow:hidden}.agy-studio-hud-quota-bar-fill{height:100%;width:0%;border-radius:9999px;background:var(--hud-ring-ok);transition:width 0.24s cubic-bezier(0.22,1,0.36,1),background-color 0.18s ease}.agy-studio-hud-quota-bar-fill.is-warn{background:var(--hud-ring-warn)}.agy-studio-hud-quota-bar-fill.is-danger{background:var(--hud-ring-danger)}.agy-studio-hud-quota-poolsec{margin-top:10px;padding-top:9px;border-top:1px solid var(--hud-hair);display:flex;flex-direction:column;gap:7px}.agy-studio-hud-quota-poolsec.is-hidden{display:none}.agy-studio-hud-qp-head{display:flex;align-items:center;justify-content:space-between;gap:8px}.agy-studio-hud-qp-title-wrap{display:inline-flex;align-items:center;gap:5px;min-width:0}.agy-studio-hud-qp-title{font-size:11.5px;font-weight:600;color:var(--hud-fg-strong)}.agy-studio-hud-qp-status,.agy-studio-hud-qp-reserve{font-size:10px;font-weight:450;color:var(--hud-muted);white-space:nowrap}.agy-studio-hud-qp-pools{gap:7px}.agy-studio-hud-qp-pools .agy-studio-hud-quota-pool:not(.is-hidden) ~ .agy-studio-hud-quota-pool:not(.is-hidden){padding-top:0;border-top:none}.agy-studio-hud-qp-pools .agy-studio-hud-quota-pool{gap:4px}.agy-studio-hud-qp-pools .agy-studio-hud-quota-bar{height:3px}.agy-studio-hud-quota-foot{margin-top:10px;padding-top:8px;border-top:1px solid var(--hud-hair);display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:10px;color:var(--hud-muted)}.agy-studio-hud-quota-foot.is-hidden{display:none}.agy-studio-hud-quota-jump{background:none;border:none;padding:1px 0;font:inherit;font-size:10.5px;font-weight:500;color:var(--hud-sec);cursor:pointer;transition:color 0.14s ease}.agy-studio-hud-quota-jump:hover,.agy-studio-hud-quota-jump:focus-visible{color:var(--hud-accent);outline:none}.agy-studio-hud-quota-jump.is-hidden{display:none}.agy-studio-hud-pipe-quota.is-clickable{cursor:pointer;padding:1.5px 5px;margin:-1.5px -5px;border-radius:5px;transition:background-color 0.14s ease}.agy-studio-hud-pipe-quota.is-clickable:hover,.agy-studio-hud-pipe-quota.is-clickable:focus-visible{background:var(--hud-bg-hover);outline:none}.agy-studio-hud-fold-wrap{position:relative;display:none}.agy-studio-hud-top.is-collapsed:not(.is-empty) .agy-studio-hud-fold-wrap{position:absolute;top:7px;right:10px;display:inline-flex;align-items:center;z-index:40}.agy-studio-hud-top.is-collapsed:not(.is-empty) .agy-studio-hud-fold-wrap .agy-studio-hud-fold-btn{position:relative;top:auto;right:auto;display:inline-flex}.agy-studio-hud-top.is-collapsed .agy-studio-hud-fold-pop.is-open{opacity:1;visibility:visible;transform:translateY(0) scale(1);pointer-events:auto}.agy-studio-hud-fold-expand-btn{background:none;border:none;padding:1px 4px;margin:-1px -4px;border-radius:5px;font:inherit;font-size:10.5px;font-weight:500;color:var(--hud-sec);cursor:pointer;white-space:nowrap;flex-shrink:0;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-fold-expand-btn:hover,.agy-studio-hud-fold-expand-btn:focus-visible{background:var(--hud-bg-hover);color:var(--hud-accent);outline:none}.agy-studio-hud-top.is-quota-only .agy-studio-hud-metrics-row,.agy-studio-hud-top.is-quota-only .agy-studio-hud-top-usage,.agy-studio-hud-top.is-quota-only .agy-studio-hud-top-cost{display:none}.agy-studio-hud-top.is-narrow .agy-studio-hud-qwin-dot{display:none}.agy-studio-hud-top.is-narrow .agy-studio-hud-quota-pair{gap:4px}.agy-studio-hud-top.is-compact .agy-studio-hud-top-trigger{flex-shrink:0;padding:0 3px;margin-left:0}.agy-studio-hud-top.is-compact .agy-studio-hud-quota-trigger{padding:0 4px;gap:4.5px}.agy-studio-hud-top.is-compact .agy-studio-hud-route-row:has(.agy-studio-hud-quota-trigger:not(.is-hidden)) .agy-studio-hud-account-pill,.agy-studio-hud-top.is-compact .agy-studio-hud-route-row:has(.agy-studio-hud-quota-trigger:not(.is-hidden)) .agy-studio-hud-src-text{display:none}.agy-studio-hud-top-sep{display:none;width:1px;height:10px;background:var(--hud-hair);flex-shrink:0}.agy-studio-hud-quota-trigger:not(.is-hidden) + .agy-studio-hud-top-sep{display:inline-block}.agy-studio-hud-top-actions{display:inline-flex;align-items:center;gap:2px;flex-shrink:0}.agy-studio-hud-privacy-btn{display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;padding:0;border:none;border-radius:5px;background:transparent;color:var(--hud-muted);cursor:pointer;flex-shrink:0;transition:background-color 0.14s ease,color 0.14s ease,transform 0.12s ease}.agy-studio-hud-privacy-btn:hover,.agy-studio-hud-privacy-btn:focus-visible{background:var(--hud-bg-hover);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-privacy-btn:active{transform:scale(0.92)}.agy-studio-hud-privacy-btn.is-active{background:var(--hud-accent-soft);color:var(--hud-accent)}.agy-studio-hud-privacy-btn.is-active:hover,.agy-studio-hud-privacy-btn.is-active:focus-visible{background:color-mix(in srgb,var(--hud-accent) 18%,transparent);color:var(--hud-accent)}.agy-studio-hud-pool-short{display:none}.agy-studio-hud-pool-seg{display:inline-flex;align-items:center;gap:4.5px}.agy-studio-hud-pool-dot{display:inline-block;width:6px;height:6px;border-radius:50%;flex-shrink:0;background:var(--hud-family-gemini)}[data-family='claude'] > .agy-studio-hud-pool-dot:not(.is-off),[data-family='claude'] .agy-studio-hud-pool-pop-name .agy-studio-hud-pool-dot:not(.is-off),[data-family='claude'] .agy-studio-hud-sb-pool-fam .agy-studio-hud-pool-dot:not(.is-off){background:var(--hud-family-claude)}.agy-studio-hud-pool-dot.is-off{background:var(--hud-muted);opacity:0.72}.agy-studio-hud-pool-label,.agy-studio-hud-pool-short{font-weight:550;color:var(--hud-fg-body)}.agy-studio-hud-sidebar .agy-studio-hud-qwin-v{font:600 10.5px/1 var(--hud-mono)}.agy-studio-hud-sidebar .agy-studio-hud-qwin.is-ok .agy-studio-hud-qwin-v{color:var(--hud-ok)}.agy-studio-hud-sidebar .agy-studio-hud-quota-pair{gap:5px}.agy-studio-hud-pool-members{font-family:var(--hud-mono);font-size:10px;color:var(--hud-muted);border-left:1px solid var(--hud-hair);padding-left:4.5px}.agy-studio-hud-sidebar{flex:0 0 auto;display:flex;flex-direction:column;margin:6px 10px;container-type:inline-size;padding:8px 10px;border-radius:10px;border:1px solid color-mix(in srgb,var(--hud-fg) 8%,transparent);background:color-mix(in srgb,var(--hud-fg) 2.6%,transparent);gap:0;min-width:0;transition:padding 0.2s cubic-bezier(0.22,1,0.36,1),margin-block 0.2s cubic-bezier(0.22,1,0.36,1),border-radius 0.2s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-sidebar.is-hidden{display:none}.agy-studio-hud-sb-topbar{display:flex;align-items:center;justify-content:space-between;gap:6px}.agy-studio-hud-sb-toggle{display:flex;flex:1;align-items:center;min-width:0;gap:6px;padding:0;margin:-3px 0;height:22px;background:transparent;border:0;border-radius:5px;color:var(--hud-muted);font:inherit;cursor:pointer}.agy-studio-hud-sb-toggle::after{content: '';flex:none;width:6px;height:6px;margin:0 6px 0 auto;border:solid currentColor;border-width:0 1.5px 1.5px 0;transform:translateY(-1.5px) rotate(45deg);transition:transform 0.22s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-sb-toggle[aria-expanded='false']::after{transform:translateY(1.5px) rotate(-135deg)}.agy-studio-hud-sb-toggle:hover{color:var(--hud-fg-strong)}.agy-studio-hud-sb-toggle:focus-visible{outline:1.5px solid var(--hud-accent);outline-offset:2px}.agy-studio-hud-sb-collapse{display:grid;grid-template-rows:1fr;margin-top:6px;opacity:1;transition:grid-template-rows 0.22s cubic-bezier(0.22,1,0.36,1),margin-top 0.22s cubic-bezier(0.22,1,0.36,1),opacity 0.18s ease}.agy-studio-hud-sb-collapse-inner{overflow:hidden;min-height:0;display:flex;flex-direction:column;gap:6px}.agy-studio-hud-sidebar.is-collapsed{padding:6px 10px;margin-block:5px;border-radius:9px}.agy-studio-hud-sidebar.is-collapsed .agy-studio-hud-sb-collapse{grid-template-rows:0fr;margin-top:0;opacity:0;pointer-events:none}.agy-studio-hud-sidebar.is-collapsed.has-pool .agy-studio-hud-sb-toggle > :not(.agy-studio-hud-sb-summary),.agy-studio-hud-sb-summary,.agy-studio-hud-sb-summary .agy-studio-hud-pool-alert{display:none}.agy-studio-hud-sidebar.is-collapsed.has-pool .agy-studio-hud-sb-summary{display:flex;align-items:center;min-width:0;white-space:nowrap;overflow:hidden}.agy-studio-hud-sb-summary .agy-studio-hud-pool-seg{gap:7px}.agy-studio-hud-sb-summary .agy-studio-hud-qwin-v{font-family:inherit}@container (max-width:229px){.agy-studio-hud-sb-summary .agy-studio-hud-pool-members{display:none}.agy-studio-hud-sb-summary .agy-studio-hud-pool-seg{gap:4px}}@container (max-width:206px){.agy-studio-hud-sb-summary .agy-studio-hud-pool-label{display:none}.agy-studio-hud-sb-summary .agy-studio-hud-pool-short{display:inline}}@container (max-width:170px){.agy-studio-hud-sb-summary .agy-studio-hud-qwin + .agy-studio-hud-qwin,.agy-studio-hud-sb-summary .agy-studio-hud-qwin-dot ~ .agy-studio-hud-qwin,.agy-studio-hud-sb-summary .agy-studio-hud-qwin-dot{display:none}}.agy-studio-hud-sb-title{flex-shrink:0;white-space:nowrap;font-size:11px;font-weight:600;color:var(--hud-fg-strong);letter-spacing:-0.01em}.agy-studio-hud-sb-live-dot{width:5px;height:5px;border-radius:50%;background:var(--hud-ok);flex-shrink:0}.agy-studio-hud-sb-live-dot.is-off{background:var(--hud-muted);opacity:0.65}.agy-studio-hud-sb-live-dot.is-hidden{display:none}.agy-studio-hud-sb-status-text{font-size:10px;font-weight:500;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0}.agy-studio-hud-sb-gear{display:inline-flex;align-items:center;justify-content:center;width:22px;height:22px;margin:-3px -4px -3px 0;padding:0;border:none;border-radius:6px;background:transparent;color:var(--hud-muted);cursor:pointer;flex-shrink:0;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-sb-gear:hover,.agy-studio-hud-sb-gear:focus-visible,.agy-studio-hud-sb-gear[aria-expanded='true']{background:var(--hud-bg-hover);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-sb-pool-sec{display:flex;flex-direction:column;width:calc(100% + 10px);padding:4px 5px;margin:-4px -5px;border:none;border-radius:8px;background:transparent;color:inherit;font:inherit;text-align:left;cursor:pointer;transition:background-color 0.14s ease}.agy-studio-hud-sb-pool-sec:hover,.agy-studio-hud-sb-pool-sec[aria-expanded='true']{background:var(--hud-bg-hover)}.agy-studio-hud-sb-pool-sec:focus-visible{outline:1.5px solid var(--hud-accent);outline-offset:-1px}.agy-studio-hud-sb-pool-sec.is-hidden,.agy-studio-hud-sb-divider.is-hidden,.agy-studio-hud-sb-acc-sec.is-hidden,.agy-studio-hud-sb-row.is-hidden{display:none}.agy-studio-hud-sb-pool-rows{display:flex;flex-direction:column;gap:4.5px}.agy-studio-hud-sb-fam-row{display:flex;align-items:center;justify-content:space-between;gap:6px;min-width:0;line-height:1.35}.agy-studio-hud-sb-pool-fam{display:inline-flex;align-items:center;gap:5px;flex-shrink:0}.agy-studio-hud-sb-fam-name,.agy-studio-hud-sb-fam-short{font-size:10.5px;font-weight:600;color:var(--hud-fg-strong)}.agy-studio-hud-sb-fam-short{display:none}.agy-studio-hud-sb-fam-right{display:inline-flex;align-items:center;gap:6px;min-width:0;white-space:nowrap}.agy-studio-hud-sb-fam-meta{font-family:var(--hud-mono);font-size:10px;font-weight:500;font-variant-numeric:tabular-nums;color:var(--hud-muted);border-left:1px solid var(--hud-hair);padding-left:6px;min-width:26px;text-align:right}.agy-studio-hud-sb-fam-meta.is-warn{color:var(--hud-warn)}.agy-studio-hud-sb-fam-meta.is-danger{color:var(--hud-danger)}@container (max-width:215px){.agy-studio-hud-sb-fam-name{display:none}.agy-studio-hud-sb-fam-short{display:inline}}.agy-studio-hud-sb-divider{height:1px;background:var(--hud-hair);margin:0}.agy-studio-hud-sb-acc-sec{display:flex;flex-direction:column;gap:4px;min-width:0}.agy-studio-hud-sb-row{display:flex;align-items:center;justify-content:space-between;gap:8px;min-width:0;font-size:10.5px;line-height:1.35}.agy-studio-hud-sb-k{flex-shrink:0;font-size:10px;color:var(--hud-muted);white-space:nowrap}.agy-studio-hud-sb-v{font-size:10.5px;font-weight:500;color:var(--hud-fg-body);min-width:0;overflow-wrap:anywhere;text-align:right}.agy-studio-hud-sb-quota-btn{width:calc(100% + 10px);padding:3px 5px;margin:-1px -5px -2px;border:none;border-radius:6px;background:transparent;color:inherit;font:inherit;cursor:pointer;transition:background-color 0.14s ease}.agy-studio-hud-sb-quota-btn:hover{background:var(--hud-bg-hover)}.agy-studio-hud-sb-qright{display:inline-flex;align-items:center;gap:4px}.agy-studio-hud-quota-pop.is-sb-fixed{position:fixed;z-index:2147483640;transform-origin:bottom left}.agy-studio-hud-sb-launcher{position:fixed;z-index:60;transform:translateX(-100%);display:inline-flex;align-items:center;justify-content:center;gap:4.5px;height:24px;padding:0 7px;border:none;border-radius:6px;background:transparent;color:var(--hud-sec);font:inherit;font-size:11px;font-weight:500;line-height:1;white-space:nowrap;cursor:pointer;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-sb-launcher.is-hidden{display:none}.agy-studio-hud-sb-launcher:hover,.agy-studio-hud-sb-launcher:focus-visible{background:var(--hud-accent-soft);color:var(--hud-accent);outline:none}.agy-studio-hud-sb-launcher.is-active{width:24px;padding:0;color:var(--hud-muted)}.agy-studio-hud-sb-launcher.is-active .agy-studio-hud-sb-launcher-label{display:none}.agy-studio-hud-sb-launcher.is-active:hover,.agy-studio-hud-sb-launcher.is-active:focus-visible{background:var(--hud-bg-hover);color:var(--hud-fg-strong)}.agy-studio-hud-cfg-pop{position:fixed;z-index:2147483641;padding:12px 13px 10px;border-radius:12px;overflow-y:auto;max-width:calc(100vw - 16px);font-variant-numeric:tabular-nums;transform-origin:bottom left}.agy-studio-hud-cfg-pop.is-open{opacity:1;visibility:visible;transform:translateY(0) scale(1);pointer-events:auto}.agy-studio-hud-cfg-head{display:flex;align-items:center;justify-content:space-between;gap:10px;padding-bottom:10px;border-bottom:1px solid var(--hud-hair)}.agy-studio-hud-cfg-title{font-size:12px;font-weight:600;color:var(--hud-fg-strong);letter-spacing:-0.01em}.agy-studio-hud-cfg-body{display:flex;flex-direction:column;gap:10px;padding:10px 0}.agy-studio-hud-cfg-section{display:flex;flex-direction:column;gap:7px}.agy-studio-hud-cfg-section-title{font-size:11px;font-weight:500;color:var(--hud-muted)}.agy-studio-hud-cfg-options{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:5px}.agy-studio-hud-cfg-option{display:inline-flex;align-items:center;justify-content:center;gap:4.5px;height:28px;padding:0 5px;border-radius:8px;border:1px solid color-mix(in srgb,var(--hud-fg) 9%,transparent);background:color-mix(in srgb,var(--hud-fg) 2.5%,transparent);color:var(--hud-sec);font:inherit;font-size:11px;font-weight:500;cursor:pointer;transition:background-color 0.16s cubic-bezier(0.22,1,0.36,1),border-color 0.16s cubic-bezier(0.22,1,0.36,1),color 0.16s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-cfg-option:hover{background:var(--hud-bg-hover);color:var(--hud-fg-strong)}.agy-studio-hud-cfg-option:focus-visible{outline:1.5px solid var(--hud-accent);outline-offset:1px}.agy-studio-hud-cfg-option.is-active{border-color:color-mix(in srgb,var(--hud-accent) 42%,transparent);background:var(--hud-accent-soft);color:var(--hud-accent);font-weight:600}.agy-studio-hud-cfg-check{display:inline-flex;align-items:center;justify-content:center;width:13px;height:13px;border-radius:4px;border:1px solid color-mix(in srgb,var(--hud-fg) 20%,transparent);color:transparent;flex-shrink:0;transition:background-color 0.16s cubic-bezier(0.22,1,0.36,1),border-color 0.16s cubic-bezier(0.22,1,0.36,1),color 0.16s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-cfg-option.is-active .agy-studio-hud-cfg-check{border-color:transparent;background:var(--hud-accent);color:var(--hud-accent-fg)}.agy-studio-hud-cfg-opt-text{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-cfg-pool-rows{padding-top:9px;border-top:1px solid var(--hud-hair);gap:7px}.agy-studio-hud-cfg-kv{display:flex;align-items:center;justify-content:space-between;gap:10px}.agy-studio-hud-cfg-kv-label{flex-shrink:0;font-size:11px;font-weight:500;color:var(--hud-muted)}.agy-studio-hud-cfg-seg{display:inline-flex;align-items:center;padding:2px;border-radius:8px;background:color-mix(in srgb,var(--hud-fg) 5.5%,transparent);gap:1px}.agy-studio-hud-cfg-seg-btn{height:22px;padding:0 7.5px;border:none;border-radius:6px;background:transparent;color:var(--hud-muted);font:inherit;font-size:11px;font-weight:500;white-space:nowrap;cursor:pointer;transition:background-color 0.16s cubic-bezier(0.22,1,0.36,1),color 0.16s cubic-bezier(0.22,1,0.36,1),box-shadow 0.16s cubic-bezier(0.22,1,0.36,1)}.agy-studio-hud-cfg-seg-btn:hover{color:var(--hud-fg-strong)}.agy-studio-hud-cfg-seg-btn:focus-visible{outline:1.5px solid var(--hud-accent);outline-offset:-1px}.agy-studio-hud-cfg-seg-btn.is-active{background:color-mix(in srgb,var(--hud-fg) 13%,var(--hud-pop-bg));color:var(--hud-fg-strong);font-weight:600;box-shadow:0 1px 2px rgba(0,0,0,0.22),inset 0 0.5px 0 rgba(255,255,255,0.08)}.agy-studio-hud-cfg-pop[data-theme='light'] .agy-studio-hud-cfg-seg-btn.is-active{background:var(--hud-pop-bg);box-shadow:0 1px 2px rgba(15,23,42,0.1),0 0 0 0.5px rgba(15,23,42,0.06)}.agy-studio-hud-cfg-foot{display:flex;align-items:center;justify-content:space-between;gap:8px;padding-top:8px;border-top:1px solid var(--hud-hair)}.agy-studio-hud-cfg-hint{display:inline-flex;align-items:center;gap:5px;min-width:0;font-size:10.5px;color:var(--hud-muted)}.agy-studio-hud-cfg-sync-dot{width:5px;height:5px;border-radius:50%;background:var(--hud-ok);flex-shrink:0}.agy-studio-hud-cfg-hide{flex-shrink:0;height:22px;padding:0 7px;border:none;border-radius:6px;background:transparent;color:var(--hud-muted);font:inherit;font-size:10.5px;font-weight:500;cursor:pointer;transition:background-color 0.14s ease,color 0.14s ease}.agy-studio-hud-cfg-hide:hover,.agy-studio-hud-cfg-hide:focus-visible{background:color-mix(in srgb,var(--hud-danger) 12%,transparent);color:var(--hud-danger);outline:none}.agy-studio-hud-pool-pop{position:fixed;z-index:2147483640;overflow-y:auto;max-width:calc(100vw - 16px)}.agy-studio-hud-pool-status{padding:2px 7px;border-radius:9999px;font-size:10px;font-weight:600;background:var(--hud-accent-soft);color:var(--hud-accent)}.agy-studio-hud-pool-status.is-off{background:var(--hud-chip-bg);color:var(--hud-muted)}.agy-studio-hud-pool-pop-name{display:inline-flex;align-items:center;gap:6px}.agy-studio-hud-pool-pop-count{font-size:10.5px;font-weight:500;color:var(--hud-sec)}.agy-studio-hud-pool-pop-count.is-ok{color:var(--hud-ok)}.agy-studio-hud-pool-pop-count.is-warn{color:var(--hud-warn)}.agy-studio-hud-pool-pop-count.is-danger{color:var(--hud-danger)}.agy-studio-hud-pool-win-main{font-weight:600;color:var(--hud-fg-strong)}.agy-studio-hud-pool-win-main.is-ok{color:var(--hud-ok)}.agy-studio-hud-pool-win-main.is-warn{color:var(--hud-warn)}.agy-studio-hud-pool-win-main.is-danger{color:var(--hud-danger)}.agy-studio-hud-pool-win-cap{font-size:10px;font-weight:450;color:var(--hud-muted)}.agy-studio-hud-pool-unit{font-size:10px;color:var(--hud-muted)}@media (prefers-reduced-motion:reduce){.agy-studio-hud-sidebar,.agy-studio-hud-sb-toggle::after,.agy-studio-hud-sb-collapse,.agy-studio-hud-sb-launcher,.agy-studio-hud-cfg-option,.agy-studio-hud-cfg-check,.agy-studio-hud-cfg-seg-btn,.agy-studio-hud-cfg-hide{transition:none}}.agy-studio-hud-file-menu{position:fixed;top:0;left:0;z-index:2147483645;width:256px;max-width:calc(100vw - 20px);max-height:calc(100vh - 20px);overflow-y:auto;padding:6px;border-radius:12px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(22px) saturate(160%);-webkit-backdrop-filter:blur(22px) saturate(160%);color:var(--hud-fg);opacity:0;transform:scale(0.97);transform-origin:top left;transition:opacity 0.12s ease,transform 0.12s cubic-bezier(0.16,1,0.3,1);display:flex;flex-direction:column;gap:2px}.agy-studio-hud-file-menu.is-open{opacity:1;transform:scale(1)}.agy-studio-hud-fm-head{padding:5px 8px 6px;margin-bottom:2px;border-bottom:1px solid var(--hud-hair);display:flex;flex-direction:column;gap:2px;min-width:0}.agy-studio-hud-fm-head-top{display:flex;align-items:center;gap:6px;min-width:0}.agy-studio-hud-fm-name{font-size:12px;font-weight:600;color:var(--hud-fg-strong);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex:1;min-width:0}.agy-studio-hud-fm-badge{font-family:var(--hud-mono);font-size:10px;font-weight:500;color:var(--hud-muted);background:var(--hud-chip-bg);padding:1.5px 5px;border-radius:5px;white-space:nowrap;flex-shrink:0}.agy-studio-hud-fm-badge.is-missing{color:var(--hud-danger);background:color-mix(in srgb,var(--hud-danger) 12%,transparent)}.agy-studio-hud-fm-dir{font-family:var(--hud-mono);font-size:10px;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding-left:20px}.agy-studio-hud-fm-item{appearance:none;border:none;background:transparent;width:100%;display:flex;align-items:center;justify-content:space-between;gap:8px;padding:6px 8px;border-radius:7px;color:var(--hud-fg-body);font-family:inherit;font-size:12px;font-weight:450;line-height:1.3;text-align:left;cursor:pointer;transition:background-color 0.1s ease,color 0.1s ease}.agy-studio-hud-fm-item:hover:not(.is-disabled),.agy-studio-hud-fm-item:focus-visible:not(.is-disabled){background:var(--hud-accent-soft);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-fm-item.is-primary{color:var(--hud-fg-strong);font-weight:550}.agy-studio-hud-fm-item.is-primary .agy-studio-hud-fm-ico{color:var(--hud-accent)}.agy-studio-hud-fm-item.is-sub{padding:5px 8px 5px 12px;font-size:11.5px}.agy-studio-hud-fm-item.is-disabled{opacity:0.56;cursor:not-allowed}.agy-studio-hud-fm-item-l{display:inline-flex;align-items:center;gap:7px;min-width:0;flex:1}.agy-studio-hud-fm-item-label{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-fm-item-hint{font-family:var(--hud-mono);font-size:10.5px;color:var(--hud-muted);white-space:nowrap;flex-shrink:0;max-width:96px;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-fm-ico{width:14px;height:14px;flex-shrink:0;color:var(--hud-sec)}.agy-studio-hud-fm-sep{height:1px;margin:3px 6px;background:var(--hud-hair)}.agy-studio-hud-fm-sublist{margin:1px 0 2px 10px;padding-left:6px;border-left:1.5px solid var(--hud-hair);display:flex;flex-direction:column;gap:1px;max-height:176px;overflow-y:auto}.agy-studio-hud-fm-note{padding:5px 8px;font-size:11px;color:var(--hud-muted);line-height:1.38}.agy-studio-hud-fm-note.is-warn{color:var(--hud-warn)}.agy-studio-hud-fm-foot{margin-top:2px;padding:4px 8px 2px;border-top:1px solid var(--hud-hair);font-size:10px;color:var(--hud-muted);opacity:0.85;text-align:center}.agy-studio-hud-file-toast{position:fixed;right:18px;bottom:18px;z-index:2147483646;max-width:min(360px,calc(100vw - 36px));padding:7px 12px;border-radius:10px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(16px);-webkit-backdrop-filter:blur(16px);color:var(--hud-fg-strong);font-size:12px;font-weight:500;line-height:1.35;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;pointer-events:none;opacity:0;transform:translateY(6px);transition:opacity 0.16s ease,transform 0.16s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-file-toast.is-visible{opacity:1;transform:translateY(0)}.agy-studio-hud-file-toast.is-warn{border-color:var(--hud-warn-border);color:var(--hud-warn)}.agy-studio-hud-file-toast.is-error{border-color:color-mix(in srgb,var(--hud-danger) 28%,transparent);color:var(--hud-danger)}.agy-studio-octo{--octo-size-base:44px;--octo-size-narrow:36px;--octo-size:var(--octo-size-base);--octo-speed-scale:1;--octo-rows:8;--octo-offset:0;--octo-wait-row:2;--octo-ground-y:9%;--octo-water:#3894ea;--octo-glint:#076ed0;--octo-paper:#f4faff;--octo-ink:#1259a4;--octo-sheet:url('data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAgAAAAIACAMAAADDpiTIAAAAV1BMVEUAAAAIGE4LLpAOS80UZfcghv8wq/9K2f+Z9f/n//////+Uz/+y5f/P9P/m+/8IUdYVOZU5LLxWa/1Rlf8h6fwTespe+/87WdUQNXAxe/+y7f//5JD/p42rZYVaAAAAAXRSTlMAQObYZgAAPclJREFUeNrtnemW5CiShWWdIpXundW/5/2fdMIldmy5gC+RlXDO1HR3xQeGmYEDkrjbtsoqq6yyyiqrrLLKKqusssoqq6yyyl9c6Kss/q/lidxXGa9C5ck2Tm/fruB78x/2P8I7XwYjqPKncRM8UMH35if9Nx8/m9/3/TiOr3/uQxHU+K+uu2OCRyrQ7f80P+c/JIFm+UcFxz///HNnKjhZwAEC/+j7vt/vd8E0m0cqUOx/1DDFn/92jp/wH5xAsv8I5+9NDddPi+UAkb+iB/uPad8hFcj81YEp/quGSZ7GeSJkAKr+f4A/H8WYwR4V/P5dV3C5H+gAy4O41v4+035MwHH+uDJwov3jcMP+8z/tk/5HZtBjPxPoXtZw+h/KYIG/cPrxKDTWPgEVyLzvwDB//a7uM+2fVQz5L2TvMcyfvQcGgAszSFvBo9eWA1V+87wWf4O3KhD5h+9jB2io/weFDBzjkQQW+YAbART4FD4gAXZfwaMGqv0PONDi1UWoyRsVSPzXuphogvcOnOcn/QckEMsX4QP5vAbK6tIcAPDGHvZF/CMBPtd+lr9D/ivyfyB+MF9VsHMd6HDA63jJi+/ipQokfp/maetPoH6+qcARPwBQBz6LP5gdKeJAof1ZXqyA57n8mePRBJrj5Qow+5/Hxwmc9M2w3f4sH88D2Aoknol/B0/EnqnB9uN8VsHu6yB/+lH633Ygy0dcOo2QeB//sBcWN7N2+1O874BcgcVHF3TxzvUn0CzvK4j+pvIxg2l/wR/B/26MP3dg+VnS3s3vlB0lDvBF/8UKTN7IYIHfm/FHr+HzBDr/4h7cReVZ3N7Hh/Gb4b3t0xP5J/TfDIDAGxks8WED+vVLCCYQz5+j8TjsEZhs9HNYeRZnOpDlM3yaFzazhv3+LEXeDMP9Fyqw+V09DpL4dBZ5QAkk8Xt6UGjOIHv8Edm4sxjVfoHPfwjneGEzC9s/zfMV6PzZgZjN/XyRf6wDZ/liDTnQf5GneiXUyftfz+JkndvF4PYP8NVSnqvA4A/LgI72rQSy+2/woYKUMq6r/wVfroT6+bDwtt4ks+w3KtB5+yzL4M2zyK72GQf2xE8LwH/vqaR1u+0/mS9WQgO8r2KMDwunCfuvOiZ4X8cUP9s+cBQbK/hv4rN1N9EMD7ymyvDZoocG7Y8Lpwn7rzqm+r/bzyIM/0+2D8f/f/evCjxTLBvm+Otvfv7s4s9HeHkF+/4E+wUjLD5WIBgB84IRfXxrxGz8sgru4rRxNpv+0c2f3e7gjye3f1LJiLf3P6FaAryjfZ4/K/jf3YnThlIBxFeVvJ1P1Ad5fgZ5My8m0O/f/7vXE/fW8SB38X8o7yv44v+3g8/uF//v469SLD3AZHo5T383Pxu/zgRwbSH6LO+meerk06OXMb6qRD+G0ex/1EGT/kMSMFbwz86UogdNBzr5gfb3ad5RH58/eql4vP+pEkfV13uE2v+ow8ggs//VMQTbgX9SaeeQogd8B3BeT2CWp9KD3fbH16r948AR3lF2Mg33/9gTHp6L7D9/tl+98HxKosz/jQGa/fFIZdvgAHJfZeYOsDpA7Acr2ZNRIwD8R3l4AAQ+TofXC0m9fJpZe/ofHv+dc0j+SgnGFyMgdr82QLM/PIq4fgb4AD7431mhTfVg0wGADzgbwM72j0H742Q+x7ebbJR3boov3F9/NoX4n6QMrCqg39wSkmAHlHzhwON6sKIHoGq/icAxZj/RkP05n8+qOE9xEt3zz9Mm/S8nAOs/P4UhDpAW4PXrBCBfBCBbWcHtU9X+cYzZn2oY5v3/6+p/7UBhDVfx+Rak8X9tAN9+2IFUCfhIQY0vkkRYgFcd0Hk7AEb79fp92v739t/awfB8vgVxpN/yILQfBluTQWwH/uuL2+tzBKwDEs89CeUCoLYPBEDmicmASb6j/3wHOvnB9rktqFTBf//xFXAXS1g1aDz7LkwbAK19xAEKv03Z/2ReehftJTyXQdKrQP/9559QAbuHIxrniwwQ3mVSeeAUyOD3GT43YNR/1+6H2YB38TTBSycA1RTipAqcbIDNH7oBSPtkZbDFE6lvg2p8FoHmBAHmr+VYc4LQxTMnEGD/YwbxFVhvHqVTkGFeMwDg47tBbAIh7V8pzCew+eYVzfU//AVzBNTFC3/SET/egKyGH9LldmobNq8bYPPxoYoRAbn9c1XM4za/Tfa/dOD7edIz6FHDjx/15nZrb1gb5w0DbL54MjPA52cQg/2PLhjhN/4E5W28dIRT//vNuIF2mDcMQHkxAqb9/BFQT/+5I6BOXr4Y4U38RtP3CD/hHuOJCsgYJ6/Fn9D/Vbb5i8xXAFdZZZVVVllllVVWWWWVVVZZZZVVVllllVVWWWWVVVZZZZVVVllllVW29ULItl4J+XP06xUeUB/X24cq+L79fwv/Sv166M1LmQfUx6327QqM/gMvz77Of2/h1WuZ7AgqPCHjT2vfFu827Acq0PsPyG8b11qZ+u/YtViv4yX9+fRpzqB+/cke4zyifKrzoPy7wm+IfLfGmwlk8cPx66iA1Z8PiXWM6tcToL2t8b4GIAEkHsoglQcyyOJR/XcxgNb3D1L8pAuyQP15UL1d0a9HxNsVfrtEH2z1cYn3CvKm+rfM+++jdPVmlbcTSPYfhdtFoPxp4xeuaLIHMKc/HxRnoBmU16+/5MuRGZzjr+FviXcr/BX+r//NTCCB31TJQKR9SP5b9F+4YkufQZT4XZ+nCpKNpv789V+QBGD5S/LG0q7WeK/5Yc9gPO9/gewvyESejuvTVkN+W7Kf/MU/ZgLw/nc+fscQn8YvIB8v6s8D6uMSHyqwB7DAb4QtamTeobIjEu91Q0z5bqH/Llz8o3pQ8//1gaseQYmP2qlAAtj686D69O82gYA9EMvD+uMifxxoAontH9kqSuqG0v89+z4W0n/P1Ovj+LMiqPPAEgTQn8fVxzMLhuTjuR4M8qf6jL2QVtunXvXx0n/lHSe8CRJvai6ivDWFA/rzHQHYmQQa4gcTaC8TANiKY/bLCzHYf5D89x5Fl03NRbh9YwqH9ee7+PEEcnwCgSOY5dWFNGa/PI+i/sP043n5eXwGYdtXp3BYf76Lbx0gXnPA848BXOrPQ/FrA0jGTg6w34swWvLzuv8A+e/Es5qVvAtw3kwgXn/eSiOez5cwPnvNABa8n8Ap6SCaM3DJu6Qfrx5H6fZH/ffdTgDef1FG15b/Trzj48+5AObtBEr680cU3fyC4nGi9QuW69d71UWqr2tH+cf+mcJOSjuOFPkQf1X8XebTb3EwQVcfr/hsKZJd1s2YwPN7nT7iXsDiKROvthIo6c8fYQH7CEA8TjR+wQr9+msBnmQsgRm04H0PkubDIJ+2YsJKWOSTgH1WA84nAffoA0P+u+DT/iHdIG0kAMuTH0uyC1X9+SyA0mGExFMhGWGP4IYnbC+r8tl9p9JKWLU/HMYAv6Cs/6IH5dMAgc/vytu1SVDnr+b9fXvmDNLozyf5+XNSMJYwAq8/kVN5YC9r8PUvsbYEZHh7K2Px3oOI/LfAZ1K6jAuA/lO6K09PgGoRdcWdjCdivH59K18OBPBe2s9VoG+i1fgDexghfjP8MckXZ1GcC8T4FWfxUAJl+vOc/jgZv2CFfj0jP88HUOApLr2NkzyFv/Knw/8t3xd/hjf14/vaF5XnmPixuBjASn+eVxhRfsFq/XpO/10LYMEf2gW3G9J+uGN2RyeA2v4gvTHB+zr6+Vx1ZKR97zoOl3+CeP35WuVLuLNb4Hu0K3M+05eBxTOr9tP9sDTEJ+mNcX7nVDMQfjdvkcZ5wuXjOf35bZvht1w+HuePtOjZeM1u2P6sB4IRFk+icDjANwmsyccb7QtGwP23Hfg6/fqz2x388eT2TyoZ8b7+U81rCfA6/1v8jP48xFeVvJ1P1Ad5fgZ5My8m0Mf06xf/Wf6b6Nc3fKd+ett+n347b/8sj7zZ/T38L+jPz/LI52ACD6rHy+2D+vOq/TUvb6Hk/tOmaTeLPJpBYvtjCdBId3YG0DlZfbOP79FeZNvv0J+v+KhS4yIv6xZJ7adK8lfCWuEaiecjqatnF/3v2ALI+vN2AE39elt5T+Ih8USt/Vr+XRrANZ8/evEWiNJdYvupEudfDiFJPZzlUxKVryQx4st8/2Ma4AOQ1Z/f8Rm05tEACnyuOzbUfi2cxUm/WfZ7C8SDFZ7PEiAkYH40ivApicophBE/5uxPD3AP/SDQ1J/vCyCvPTnDJ+3CQT4JZ3HKYQB/6V4JwkM8n2cQURTvZoSTTD5MIcRPIZL9ka5OouvfEFt/vs4ARb1Y5tWXkRu+1pcNv0Xsb2LLt7+exaAw+XYHEh+ssfET+l/Lv7MfaAL+81OIX5Ko6uEtXz2LalchvP48E0Ehg2T9eka70ZRP93y9/vSxu14IbJdANS+tP6UB3NovLmCtBMz6T4V+uzaBCf5P/yETniRNvjzwjHprsknTb/9drUDTV6fZ+whlBvF8GUDyv0UHs4xm+Xb9GWazZg7neHH9ySiH8fajOxCt/67Qb+/gvxZ+VQIRic/V2ParKTBpd7arEEF/PryPGVIxbWmqDBL4KoBhUdQuoxW+8f9jNuN+ATleWH/qA7h4Ao7Lt8v2E7SErvmvNG8SSPsaom3/+hY1S6DcpnIQsPrzcQmaTWHHzj6glPTrfR1H/iOaPeHdNosXAsglAMd3yM/z7ePy8Yr913cB1MkXSqm2fHzD51tQn0ClTdUartWfjy+yZFMYESsAKunX+w1EsQDlltEiz28gmjlc56GX+TQe0a83eaccznF8MwYofpbAqbfLfJVA3frzVxXEXFRQvG6q6Ne3L0NxE5DCW3O4wSPxU/kkvz7I5+rdfPxs3l1bAFZ8XeWLSXRMv75wIAm7aI2vvsxkF7Fo+8YU6oQAGvd66Xy1Be3n0yEEL15u82kLsHfHL27CiQb166MDBfllkz+yjxu4nZnd/qH9CJqvPpVzcKc2fL4FZQ4RIT7/6dtHeEoLyv74pRloVH8+OFB6QdPgC/+zk5jVftqB8pOowW9pA8LfX2jx8fyVHcEIzy9fu9qXxdft/se/GNSf9ykk1mDw+W+gkMNG+yF6JEyiBr+FTyL4ANq8cAbfxWvq8xgvf5Vr8tazeevxcZy+pFnUen6962+4mu0f8T1H4QJA8/anuIsd6b8+glFeudhg4B2eZ/JwExP4LjwIwZvHX3HWbRjvxKDxq2TZP5FH8o/guwK47pr/w/UCVgBXWWWVVVZZZZVVVllllVVWWWWVVVZZZZVVVllllVVWWWVbTxNX+ZfGf0pXeSXQH/8+AKA+/tIE+nO8/D15LADyZ7iAeLHKYwnUc7vPN/T/x/XrZR4KgMgj0rdG+5M8lMCq/5BXV2d59V4nu4IX8lAASf4EC1EfV9qnufbBBFb9ByTQNK/qz9sVvI4nVD6e5a8b43dAvFhon7AEUvtPs7ydQJr/SJRrQvTr/Zc5gAE8v03yJIotIXwQH7fEi8X26YATSPafG7Z/g7THVd6hCSzo1zuoApHfaI73mk9WACQ+fONsq48L/GNUESRfz/OndsE+3H9yc/6P0g/IDMTr1+9QBRIfKxjkvWIKEgCOpwMVnxX4x9XlYALxvLukv4EEFtqf8n+QTEMSQNSvh6YggU8C6GM8Lj/O8rZgi8Hj4rkiv9va4Xr7muIdxNva0aL+fLhlw6xA5INm0Rjfoz7N8B3x5/ke8WTW/kyyjoyrCiQe0X5W+DB+rARk9efzAWga8BJ+RL04V6/vSACWRz8oFHg3ab8r1T/fw+f682gFAl+I/g3wg/Lzv2X59i5+VD39Wfys/YMJzOvPj/FjAZTbx+THdzEAnTyn3kyI/PxOxQQ8yrs5/+O8oD8/ngBuMoD+frP6JxzUj488e6YD84z/pArA9qd5NIHcVAKmCtARhPJY/2MAKMY/XnZ6WPLliadGNLaXZ45kLPVsqX39QA/lAfn2IZ7Xn6dyC0azvHIgyfMuXHaeyZCa8uH3TLqUkW8f5eNVu5b6Mctn13cb/C7waALN8pn+fBLNpHQHbQfv3FHykP9yPv2UuV09DuH5fDfnZvl4y5ElnszyRgab7We3P76C5/Xnj3wp4e+g7eGjaGauo9nF7zTHE9Xy7VP8bibAj9P7P5L9+dNIgG/6X92UZScQzyf5EcMBlf585v/rlp1jlAcTsOa3mjfkxyu+kW+f42UDYgDOf3sv7Y/5Y/Ns/7/+bS5ioyWAxOcaNtYMwujPh8NEaAbieV0/3uQN/XiDd3N8sRbX1LPvRSn5OBqov/+FEKwh3z7ES/r1rXx5H7+18ue2fnxlf61/burHq/Ef4YEKuASQHkdZfGs/lXiH/1nzrQTe80V4I0TbxRMjZGv6L+fDwhsTvmL5620QmuDtwxQ2/qmYjyMM+00Hmv0nVP49s99JKlcdvOuVP8/4XLlvhE/CfTuaQK39Vx0TvK9jit8n28f143P9+UI8Y4qnIb5Q7htrPy6ciIbtv+qgKf/ZT6N0frZ9OP6S/vw2x29JPh7nc5GibROFsyH7qdSw7+dJFA7v5AUj+nhNPt7ov+3A1+nXn93u4I8nt39SyYi39z+hWgK8o32en9Gfh/iqkrfzifogz88gb+bFBPqYfv3iP8t/E/36xX+WZ/TnwVyyeJrl6e/mXx0/WX/e5dqD47z5PZzFu7fzuU4m8D0W336qRD9G0ew/LhXRl8eP15/fC+3BYd6owOb3t/NHpd3oSNceZdtPlTgStbsN+49LRZQM9Xe1/80rVUwHOP35XL2ccPn5dg7au+TjmTms9GCv/RSF01rZTJRPFfABFPhjT3j8wIsTP+b5lES5hjInvizZH49UNiMDOf35/FGELB5u80m5DgqgJn2HBEDSXvTTYSv+BvFpZrUCWI6V6EBHJAhnyTyXwa0Bmv3hUURS/msz0NavPx0oiYej/OP3jA0gwGcRbOXDQT4ekOnq4xbfbrJR3rkpvlL/7vc/SRnI69eXC0jas1WRboDA75J6uM5THYHj6LKfqFR9455toXw+q+LtUy28xogfA+3LGYj4L1P+szKwWoImB5SrItEAYQF6Ou7g1MN1Pq+AMmFtmHftK5lqAij8JqpXa3ypvS0soSo+34IQ1dJ/lQF8+1FrkSrpPp0vkqSQj5fEw1W+WD4THwGdbzYQXfYzGwA9fjbPqldrPCJfX/P5YHOGAUL7YbA14u+8/HalP+8DdRTy8YoBLB9WsaSrt2k8u4FA7Wc2ENIepodXxJ95fv8Mz21BpQoa/fniVgrbAJ73gp1tBjQBFHlAPNzg7e+abN48BUF56V20l/BcBkuv8mj69VYFJp9nwAgPnOK8ks8rGPFftgdmta9xniZ4Wbzd1p/P5eNFCzT+0A2A2rcy2LSf1LdBNT6LAKsfD/HXcoxVr4Z55gSi037BAEB/PmwidfV3hYfU40VelY/H7HeA+rz0axcjMOa/8BeidjrIC3/SYb8gvm3rz5ebSBrgdfV4i49nEEYEFPvPMwhJfd7gDR8DPH2Y18Xbbf15sjxg8fskX5xB0JD96f3Q/v5v2f51iN/YDfz7eOEEoUN/Xq/A5Ok5vBgB0P5dvMASe21h3H/GxQhv4udvO6fpi4in+EkB+KUfv/3lgg8rgKusssoqq6yyyiqrrLLKKqusssoqq6yy/TsOCpcZ382MN5pMN+sjQKz9YTP8W7/DZpTt95tRgNPe+ED8J01+3GFL8+0PmxH4UTPK9vvNqPhJb3wiAWYD6J6SQOMBDLyb5AfNqPk/bwZwz5nCJ9ufCKDzN9zTE9rvN6MC/741wLPan1wDPKv9yTXAKqusssoH9Of/1Tz06uCf3X9Vf/5P55ELm3Tevi9It9+04OP+069Vsu3HrmUa5O0AqjwSP4M35c8t/83xtnjurP81/XrEfp2faT98GmSqNys8Il+v2E+QerPuP90Cy3+WB2zeGsCC/nwMwGEaIPFYAkv81XMkgEL7hMivq/Zj6tdq/80KLB5IIKn/180AoP/u950T+3Oo/fe7oFZonG6IPClyXZj9k/xG9Iz+GxWo7c/wPvLIAOb05zPNNdMBPB/WJpcB3e3Hu++BGViw//E/jPPBAZb8udL/AxhBsv1e9GuQv6wHpkBefz6KhgEzGM+XCUS9fJA8mrJf1huD7N9jDUN8+DRRt0C234WbY4wEEP23EzKAef157z9Zcc3kwQQS+CB5YwZQtR+Tr2f56ABb/lzkwyfuQ/7zon1fCaB6QPMfIWsYXn8+05wyPCjyIYHsBGB5sHnEfv0TUp6vNL8GeBdFa1QLNPvD5U5GAtn+A/m8Bqrkl7d+PlhwGrBTF0+VfO+2jdvfofz1uxDtpBkeEO3C+q97APEfPICzdSQsQG/z3gDq40fl659k/0Zl/MUYgO3D8vVi/0H5eIbvGUHxah4C5eMVvhJw72ofjh9qPxxAFwNY3LUs7qWx9uW9GNp/W77d8B+UQHIFWPv9AeR55qK6OfvBAcjw4aKiY7z/2l5G7j/1yr8nntj4Qx2I0p9V/0UPKHxnAuz3XLo0ax+0P+fjAs4yX+Ip8pp2t8wX/tMqsPqfXZRiyZ8nnhGdBBMo6o+lnzJVvTzxdL/+r5YvK66LV/Nvj+0f0f5wlkWA/Xtu/9feiQDzRT5sIdMtWX184T+lAoHfs/wB5eNzft+b8Wsl0KV8/iPqz2dLGdUDyQA641/xWwogfx6cJfClfu216n38/VkWkIA5/6ji2sBb5ot8iH+4hbWbp1o/Xpevr/kwbI7sHmI9AXg+3SBtOfC0L5vDav1xO4Op+A3IDjOuAPLnwYFPfcz4UkdVbV/kdfNlnqL8u7qXVttPBoh7MYmvLkoz5d8F3uU3SBszCKN/Xm/lVPlwihlQn6Xt8nlwPoPtrf55cYm1NQPyvGq+xZt7aZi35esZ/jqLiPfN6/6X2q+uewcSQLJfdyDFOaCKv/pELG8/s7/VPwfsL/rP8voStvYfAWcxGl9uhe09kBB/RL6d58utgJVA5SKe0Z+32m/5MgBcAhT8ni+CGyFc2/49b5/hydjC7JX9uHw8z5O9FbZ46yxS56utgBLAF+nXlwHgzoMlntV46bK/U34949MNtWN8Jt3xTP8N8E/Qn5/kywRkzoN1HhbP5Hka5FmFm972r4XXrP/eFL9h/XmDLw0gUbpP4re59rdJfrr/0/5/dfwg/fkJnp7RPiB/vvgJ3tSfB8RXX8orHVj8HP9x/frFf5b/Jvr135HvWQJI7c/y7+q/rD9Pn+U/aT+kv260P8uT9TRc4UcSwHUL0Jv8XPv293yvs18Sb7T4TGnXGerzSvuV/KekvKXYD+WBqT9fOoBV/9Z5opn2HeD/Dvt7eS//3scfldKuIn6utN/If54HqZz6tWS/TyP9lShNfz5IrTiC5ecZ3g6AyAPql4j9E7yXfw//TZ+B2faJNPV5iS/SyIWWbfn5vXTdWcuhTiGa/nwUXXKSejzCFxEkIwDtL16VAcSIv9rtE5oAJOqmXR83qTMwzzfi3whfJxDx6vFy+5SpyObSi4Z8u6Vfb8nP/1a0C68/V9WzOZ6K49w6BGD74hAW+FK9PkbQsfnPtV/Jz6cXSnaMbzIwiMPp8vO/9QFsBxDTr+/kfQKFH4RyTSHwVQCjemSdwWr71RB+TIYOa79aPpazqhLA2H71oX7I/0a5yvBfLv/Oru4FXpNu1ALYrqB19XiQp7gkcfoMxC9g6fwh46cgtf1iBF4/h2D77PLRHsH1BqJZvrBLMMV/eQBs/fnfcf/QjMAYeka+ndGfz9avtnw7wBcDSIxfzvtdUMCrdTVh7btSd5ha+cjO/uv5X/HmBgJof4zPtqH1O6FcAGX9eswAlL9mkDYALZ92QdYUpLbfmN8OYd3+Vnycm4Elnnutv89/hMjXt3y+DXX2KYCiXw8Z0MdTMwMxvNb/MgRq+6dorD6EDfuRd7kUfpv0nylfz/NCAonq64b+PNEkr9xjZvFWB0y+eZmKxtuXBqDRf0fyt+Umn6mvs+LpUPvZLROuV38+20IN86S8FtDDix6Q+eJ1SjGDrfZJf5tQ45N8PX97F8Kr8vVI++EMSVdfl2822iH1dpkPCcQ6EOeJM8Di/QvVcgIh7TtlAJhvbpHfAFnq9fLNWtqfQO1LZ0iY/rypHm/zPoH4IWDy5SaWOvmvrwPjEYSewXL716raiuAP+XI/JUQ2X6inj7S/60kC6c9P8YFlHWjzRgcsntIRxBC/Favqkf7HE21hjrZ5Tf0cih97hNOjPz/F6wkE8VoHLN6YwoD+Z4cYg/7T1OvhV0+lixngFyem7xEe55kTgDcaYIwAsI4pfKnXNycAn7kInbYVwT/2JvpVVllllVVWWWWVVVZZZZVVVllllVVWWWWVVVZZZZVVVllllVVWWWWVVbY/T79+8Z/liX59lRn9eoVHXp1U2wf04781/2H/I/wvXwYjqPJ0faQx3r5dwffmJ/03Hz+b/3r7/Xa77c0nlaADNP7xcfZtgkcq0O3/ND/nPySBZvlHBQ/659FWcH1ebztA4B99d+7//u//dP14hUcqUOy/VJcm+PPTsjl+wn9wAsn+I5z/2dRwomYARP6KHuw/pv0DqUDmrw5M8acC/BRP43y47klPINX/D/CXsUCg6/unn79+1RUcxyX6ZHaA5UFca9/tE+1fCTjF364MnGj/djuG/XfG7zjm/O+QGdQn0M+yhtP/UAYL/NdneaJaEdg+ARXIvO/AMH/+ru77TPtfVQz6z4+f/TbMe8kufAZqK4iCZ5r8uMYj8u8Gb6pfS/wjfIpiG9L+jUz1dpVHEljk/fixBqDAp/ChM8hZQ1XBhgXA4slaA6u8pX4t8F/rYqIJ3jtwnp/0H5BALJ8uisL5vAaqrtraxnlzD/oS/pEAn2ufjjn/Ffk/ED+Yryo4mAp6HPA6XvxK+k28KF8u8G6ap60/gfr5qoKva/qIHwCYA5/H3xxBm2Gw/VlerIDnufyZ47EEmuXlCjD7n8fHCZz0zbDd/iwfzwPYCiSeyZ8OntofIMGBs3xWwd3XcbnL1XfPmQ5k+XRznXAaIfE+/mEvLG5mxfYdxaPEIb7ov1yBxScd3B7+4CYQI4FmeV9B8Hfo/6EHQOBvIf7HGH/uwPxeOJROfqd0lCifJoH9P6+64ioweSODBd61dz++hs8T6H7WUN6p48/iEAcWfBi/Ed+726fn8M7ftz3bfzMAAh8ScO/jwwb065cQTCCeP0fj7WaPQK88muaw8izOdCDLZ/g0L+m/6/b7sxRFPx7tvyRfbvLxwvcuPp1F3tQRYPFuDw8K7RnkHn9ENu4sRrVf4POt8Bwvydej9k/zgny5yp8diNnczxf5xzpwli/WkAP9F3mqV0KdvP/1dKb+u2G/m+GrpTx746zO36wOdLRvJZARP5sPFaSUObr6X/DlSqif9wtvUz7dst+681vl7bMsgzfPIrva5+7MNvq/0wYF4PiZSlq3H4B+vcSj8vVK+4iQNc+HhdOE/Vcdbpz3dUzxs+0DR7GxgiPxrkd/XuORSzBbPi56gOaF9uPCacL+q46p/u/2swjD/5Ptw/F3X7vHn0F1xnXoz+v89Tf3exd/PsLLK/j16wn2C0ZYfKxAMALmBSP6+NaI2fhlFfwUp42z2fSPbv7sdgd/e3L7J5WMeHv/E6olwDvaF/mvHeLPQ5w2lAogvqrk7XyiPsjzM8ibeTEBvp4gfFUwol+/+D+a9xWcT5DG9OcX/y/gveCcqV//AZ7+bn42fp0JcLSF6LP8Mc1TJ58evYzxVSX6MYxm/6MOmvRfTwI+ami1K0v58Ub7tI/vb3930/xBffwtO4WoeLz/X5X4x3/lK+J1Roj2X7thZ2SQ1n+/o9ZfiaPKZ8SIVxYvqasd4Hjn8AAwPBUZ0G8/Je1wGuWPTIwd7/9tj/4LLZM7ypN1hU8P8HLpu9oAzf6QiOVXInoHWPnxzAFWBzhVo+xZmBkAVlapIwACH6fD5uNZiHfpXLWj/+Hx3yV+fsTDcZAvRkDsfm2AZn94FHEk6Uri+B9Z4bXzMgfU8us2H3A2gJ3t38bsD9JzvP8gPp9V+3mX3khyM/6vVOlx/5OUgVUF9INbQlL1s4LyRQBu14MVPQBV+7VynLuN2Z+Uw4Z54vVTDZ4K4TJGuarX/7ueAKz/rgT0T+b0DkgLcEm82+CLAIQXUnrap6r9223M/lTDML8J+vE6XzpQWMNVfL4FafzfqF+z7YcdSJWAjxTU+OOoBOyZ5VstP6/wztkBMNo/ms+su+xvNxCzfE//eQe2S+Caz7Ygjr3ogEz7b36kNBnEduA/vhzO7coGQOyAxHNPQrkAKO07BwRA5onJgEm+o/98Bzr5wfZDEln8o4L/HL4Cx0i9WzVoPPsuTBsArX3EAQr/eJlq3H7EgA5eehftJTyXQdKrQP85jlABcfeiEI3zRQYI7zKpPHAKZPBuhs8NGPNf2MIxG/Aungb5NALYCvIp5JAMOGQDbP6mG4C0T1YGWzyR+jaoxmcRYK/fgvhrOdacIHTxzAkE2P+YQXwFlv6830KIBti8agDAx3eD2ARC2r9SmE9gi08RGOv/6cDrBKI+AurimwOA7vjxBmQHSf8hWXxbNADgdQNsPj5UEYeA0f51BsHjNh98PNr/uAf7EC8fgcQa/BRChvz7KG8YYPN+RetGeX8GMdP/a0E/yG+qePnreTLU05HnxlO8YQDKixEw7eePgHr6zx0BdfLyxQhv4qflz+kZ9xjTpPz8uP78JL7k47dvcZH5CuAqq6yyyiqrrLLKKqusssoqq6yyyiqrrLLKKqusssoqq6yyyiqrrLLKtl4I2dYrIX+Ofr3CA+rjevtQBd+3/2/hX6lfD715KfOA+rjVvl2B0X/g5dnX+e8tvKo/b0dQ4QkZf1r7tni3YT9Qgd5/QH5b5239d4Ofix92YRyrP58+zRnUrz/Z2ziPKJ/qPCj/rvAbIt+t8WYCWfxw/DoqYPXnw9Xjt1H9egK0tzXe1wAkgMRDGaTyQAZZPKr/fkgBtMV3+fhJF2SB+vOgeruiX4+Ityv8dooe7Lb6uMR7BXlT/VvmT+/B6s3H0BQk+4/C7SJQ/rTxC1c02QOY058/FUMIG0CCfv3j4gJsBuf4S0DdEu9W+Cv8Xx9Pmgkk8JsqGYi0D8p/C/4LV2zpM4gcP3/byi9jhSjpz1+KK0gCsPwleWNpV2u813yxZzCe33z4zS/IRJ5ul3KJJb8t2E/+4h8zAWT5+Uf8bkN8UIyy52BNfx5QH5f4UAEygMUEQu5Alvnr7pQJ3uuGmPLdQv8fETxrUD2o+f/6wFWPoMRH7VQgAWz9eVB9+lebQMgShONh/XGRf/ieJvhTvjStoqRuKP3fs+9jIf33TL0+jj8rgjoPLUFM/XlcfTyzwLonyeIH4l/wp/qMvZBW26de9fHSf+UdJ7wJEm9qLqK8NYUD+vMdATiYBBriBxPoKBMA2Ipj9ssLMdh/kPx34AHNRbh9YwqH9ee7+NEESjygeofy6kIas1+eR1H/YfrxvPw8PoOw7atTOKw/38W3DhCvOeD5xwAu9eeh+LUBJGMnB9jvRSgt+Xndf4D8d+JZzUreBThvJhCvP2+lEc8H1dG4eAICWPB+Aqekg2jOwCUf1lCq+Ltpf9R/d3YC8P6LMrq2/HfiDz7+nAtg3k6gpD9/i6KbX1A8TrR+wXL9+ttVAdXXtaP8Y/9MYSelHUeKfIi/14/v5aMDjmCCrj5e8enuxvyybsYEns+ufky3hw7xlIlXWwmU9OdvQXTzuqbeHycav2CFfv21AA/u/zrNAAZQzvu7zyhegjrIp62YsBIW+SRgn9WA80nA3V8Xf51HKvLfBZ/2D+kGaSMBWJ78WJJdqOrPRx1SJ55GSTxtefzsEdzwhO1lVT6771RaCav2h8MY4BeU9V/0oHwaIPD5XXnpsjUlAXj+ehjj79szZ5BGfz7Jz38NaXMJI/D6EzmVB/ayBl//EmtLQIa3tzIW7z2IyH8LfCaly7gA6D8FJSQrAapF1DVpkPFEjNevb+XngQD+LO2v9M/NGbjmw9MsfA8jxG+Gv03yxVkU5wIxfsVZPJRAmf48pz9Oxi9YoV/PyM/zART4cMFr7j7xxl+BvxKww/8t3xd/hjf14/vaF5XnmPixuBjASn/e3w5bKxnJv2C1fr2niwcxWgALPtwP63rk04v2wx2zzqxAsD9Ib7hx3tfRz+eqIyPte/dzuPwTxOvP1ypfwp3dAt+jXZnzadGDi2dW7ceFE9EQnxQEx/mH2pQZf453zrpFGucJl4/n9Oe3bYbfcvl4nL+lRc/Ga3bD9mc9EIyweBKFwwG+SWBNPt5oXzAC7r/twNfp15/d7uBvT27/pJIR7+s/1byWAK/zP8AP689DfFXJ2/lEfZDnZ5A382ICfEy/fvGf5b+Jfn3Dd+qnt+336bfz9s/yyJvd38P/gv78LI98DibwoHq83D6oP6/aX/PyFkruP22adrPIoxkktj+WAI10Z2cAj0NW3+zjncOk78T2YwW4/rzno0rNVceDl3WLpPZTJfkrYa1wjcTzkdTVs4v+920BBP15O4AajwRQ4SHxRK39Wv7dGsCBzx697N4CUbqLb//ayV4HaV6/M7yRoqqHZ3xKovKVJFU9/KhidxzgL5iiP98VwL2dA7sCuO+M9LE77JdR2fZr4SxO+s2y31sQHmg3ujM8n2XRpb9K/o0CSz5+zzwftI7KKYQRP+bsj8OvPofi1ItV/fm+APLakzN80i4c5JPuFqccBvCX7pUgPMTzeQbRJZzmOO1mgA8SysRPIZL9ka5OouvfEFt/vs4ARb1Y5tWXkRu+1pf1Q5j/TWz59tczupKNX2t/o18fHqyx8RP6X8u/sx9oAv7zv2H+sYaqHt7y1bOodhXC68+38qMkZJCsX89oN5ry6Z6v159et+56IbBdAtW8tP6UBnBrv7iAtRIw6z8V+u3aBCb4P/2Hs+/5KyUGz6i3Jps0/fYf1Qo05m92NF9lEM+XATyH3nHVUbuV5V14kFUM4fPrqHoO53gnbSAY5TDefnQHovX/SOu/Pv5r4VclEJH4XI1tv5oCk3bn9V6sk+IX3nv0C8j4RQ0l9c46gwT9+moDERZF7TJa5Bn/P2Yz7heQ44X1pz6A8/Y75Ntl+wlaQtf8mebxcS6pV/9w/IMK8fIJlNtUDgJWfz4uQbMp7LazAqCSfr3fQNzyH9FzVcxMQCwvBJBLAI7vkJ/n28fl4xX7r+8CqJPP9qA7IB/f8HEHkhKotKlaw7X68/FFlmwKI2IFQCX9er+BKBag3DJa5PkNRDOH6zz0Mp/G5/LrY3xSX5dm8IZvxgDFzxI49XaZrxKoW3/+OkMh5qICIky/vn0ZipuAFN6aww1+Q/awGp/k1wf5XL2bj5/JnxkkaGfrfDGJjunXFw4kYRet8dWXmewiFm3fmEIPIYDmrSgaX21B+/lwCOFk8XKD9+guiq/r9odj0EH9+uhAQX7Z5G+OtDkIaP+m/QiSeQhUzMGytLl8CERX+Pjr12w+Hqfx2uc27/+EhuKXZiDnxvTngwOPg08hgy/8L01iavtpBypOohp/eiBuYmjr7b//Kbx24m6I55evXe3L4ut2/2OODOrP+xRyTqjB4PPfQGESM9oP0SNpEtX57fokQpiCAV44g+/iNfV5jFe+yrV469m89fg4pJA4i1rPr/3eb5dmQav9sKORxpB9+9NjFysFcAPfGpnklYsNBt7heSYPNzGB+wSSBgHQPP8krqeOGVobwavg97RP5JH8I/iuAK675v9wvYAVwFVWWWWVVVZZZZVVVllllVVWWWWVVVZZZZVVVllllVVW2dbTxFX+pfFH1MdXAv173wcA1MdfmkB/jpe/J48FQP4MFxAvVnksgXpu9/mG/v+4fr3MQwEQeUT61mh/kocSWPUf8urqLK/qz9sVvJCHAijygPKv3j7NtQ8msOo/IIGmeVV/3q7gdTyh8vEsf4mP74B4sdA+YQmk9p9meTuBNP+RKNeE6Nf7L3MAA3h+m+RP0Shcf14QH7fEi8X26QYnkOy/Y9j+DdIeV/kDTWBBv/6AKhD5jeZ4r/lkBUDig/g0IF7M849RRdShfl2Ljz8ubHDD/adjzv9ecw2bgXj9ercjFUh8EEAf5b1iChIAjrcFWwz+cXU5mEA8f2oX2DOI3P4+4/8gmYYkgCz/jlQg8KGCUb5DfpyVT7cFO3S+QzxX4ndbO1xvX1O8s3l3fZWDz6BVAIL4p1GByAfNojG+R32a4Xviz/I94sms/ZlkHWG/IA2PaD8rfBg/4AxaqqfnAxCbwZ7Nj6gX5+r1HQnA8ugHhQI/pL7N8nYCPY3P9efRCgS+EP0b4Afl53/tc+rlv/Y59fSMn2p/1v7BBOb158f4sQDK7WPy48cuy7d38cyFBpZ6dsWzEgTj9vf5D09AQX9+NAFkHgtAlG+vf8JB/fjIt8338Iz/pQrA9qd5LIEyfigBUwXoCEJ5rP8xABTjHy87vVny5YmnRjS2l68vlgXUs6X29QM9lAfk24d4Xn+eyi0YzfLKgSTPH+Gy8yRDasuH/8ykS10r3z7Kx6t2LfVjlo8uMPm7wKMJNMtn+vNJNJPSHbQd/FcNJQ/5L+fj3YfxlqsuPl3dGOXbx/l4y5Elnpzxef6oDhDad+318a/hef35KJp5yu9ed9D28Hu4KTTTIe3jd5rjiWr59ileNiDwt9P7t2R//jTS2XzT/+qmLDuBeD7JjxgOqPTnM/9f9/TcRnkwAWs+O8wi7TxM4Bv59jleNiAG4PYoP0v7Y/7YPNv/xxlfvEBYTwCJd9kFwtYMwujPh8NEaAbieV0/3uQN/XiDP+b4Yi2uqWf/LErJx9FA/f0vhGAN+fYhXtKvb+XL+/itlT+39eMr+2v9c1M/nuu/m+E32wAuAaTHURbf2k+l/R3+Z823EvieL8IbIdounhghW9N/OR+0ljDhK5Y/n8TvNMHbhzFs/FMxH0cY9psOtPq/Eyr/ntmf7pfdh/njwnH584zPlftG+CTcZ1cg2n/V4cZ5X8cU7ybbd7B+fK4/X4hnTPE0xBfKfWPtx4UT0bD9Vx005T/7aZTOz7YPx1/Sn9/m+C3Jx+N8LlK0baJwNmQ/lRr2/TyJwuGdvGBEH6/Jxxv9tx34Ov36s9sd/O3J7Z9UMuLt/U+olgDvaF/kh/XnIb6q5O18oj7I8zPIm3kxAT6mX7/4z/LfRL9+8Z/lGf15MJcsnmZ5+rv5V8dP1p8/cu3Bcd78Hs7ij7fzuU4m9D0V136qRD9G0ey/XSqib4tfrj+flAt75ONb3qrA5LvUy5/D3yrtxoN07VG2/YdOjdcLI1G7W7P/2g07I4O0/vsdNZniqZz+fK5ejhvQ8qX2oCn/zsxhhQHd9nvtRVY2E+VTBVYAC/62RwfGByus+DHPpwd4uYYyJ74s2R8SkTY4AxnpvlJ6zzJAlI+XXo43+S2PYL/9hXYytd/OQnzSfrQCWI6V6MCDSBDOknkug1sDNPvDo4ik/NdmoK1ffzpQEg9H+cfvGRtAgM8i2MqHY7yfDd1hqI8rPKecjPMuvZE0wpfCayP+JykDef36cgFJe7Yq0g0Q+EfHWfVwnadaHvF267KfKFf+Y4WnYD6+0NLVPtXCa4z4MdB+/btOXf6Lyn+cdBurP3+U8vFbrmitGiAsQM8A3Dj1cJ3PK/CzWR9/tK9kqgmg8JuoXq3xpfa2sISq+HwLQlRL/1UG8O1HrUWqxCN1/sgeIZ3LxzYCxKg/s7yXy60DQFr+VDyzgcDt5zcAevxsnlWv1nhEvr7msy0Is4Nq1N+59m9+pDTi77z8dqU/7xeQt0I+XjGA5cMqlnT1No1nNxCo/cwGQtrD9PCK+DPPu8/wIYks+1n9+SxlEAN43gt2thnQBFDkAfFwg7e/a7J4QL0c5aV30V7Ccxksvcqj6ddbFZh8ngEjPHCK80o+r2DEf9kemNW+xnma4GXxdlt/PpePFy3Q+JtuANS+lcGm/aS+DarxWQSE68cA/lqOserVMM+cQHTaLxhg68/HTSSr/o7wmnq8zavy8Zj9h6w+b/EpAmP+27x2tqSdjvLNAUC3/YL4tq0/nzaRvPq7yTtdPd7i4xmEOARM+88zCEl93uCDj92g/+Ie7GP8vmsV2Prz8iEKyO+TvF/RulE+7GgG+5/Ww4P8xm7g38cLJwgd+vN6BSZPz+HFCID2S/rx6GsL4/4zLkZ4Ez9/2zlNX0Q8xU8KwC/9+O0vF3xYAVxllVVWWWWVVVZZZZVVVllllVVWWWWV7d9xULjM+G5mvNFkugtqdZ3tD5vh3/odNqNsv9+MApz2xgfiP2ky/brP8Vf7w2YEftSMsv1+Myp+0hufSIDZAP56SgKNBzDwvyb5QTNq/s+bAX49ZwqfbH8igBc4akbZfr8ZFfj3rQGe1f7kGuBZ7U+uAVZZZZVVPqA//6/moVcH/+z+q/rzfzqPXNik8/Z9Qbr9pgUf95+mP4/Yr/OT7dsBVHkkfgZvyp9b/pvjbfHcWf9r+vWI/To/0374NMhUb1Z4RL5esZ8g9Wbdf7oFlv8sD9g8mReesfrzMQA30wCJxxJY4q+eIwEU2idEfl21H1O/VvtvVmDxQAJJ/b9uBgD997OpgQgRsJf5THVtpH1S5Low+x+fzk/wG9Ez+m9UoLY/w/vIIwOY05+/AgAI2Iu8TyBvQHf7/u57aAYW7H98Oj/OBwfY8udi/2/ACJLt96Jfg/xpvQOmQF5/PoqGATMYz5cJRL18kDyasl/WG4PsvxxAo3y4eFK3QLb/0b4DEkD0307YAFYCICuumTyYQAIfJG/MAKr2Y/L1WgIh8uciHz5xH/KfF+37SiLVA5r/aIMGMKc/n2lOGR4U+ZBA4AxW84EAAmjZT9YegOErza8BPuSPYYFmf7jcyUgg238gn9dQiP6B9ld8CMBpgKMunir53m0bt79D+Svjbc0nnQdEu7D+6x5A/AcP4GwdCQvYy7wrDaA+fky+/mn2b1TGX4wB2D4oX6/0H5JvZ/meERQvuGsMwDI45ysB96726RhLANF+MICJL+WL5L001r68FxP7v1On/LvOYwkkV4C1rxkAaS96nsi1DpixHxyADB8uKrqN91/by8j9p17598QTM37AAEbpz6r/ogcUvjMB7j9z6dKsfdD+nP9awDlCzJd4irym3S3zhf+0Cqz+Z5fdWvLniWdEJ8EEivpj0f5DVS9P/N2bUMuXFdfFq/l3j+3fov3hLIsA+++5/V97JwLMF/mwhQy3sPbyhf+uu5qN+BV8vPsx0/E11bsT73IeS6BL+fwW9ed3KvTPgQ7cf+b69bmAPSnnwRl/j3wU7bzOgqEEzPlHFdcG3jJf5Ped8pMg6uap1o/X5etrPgybW5ThtRKA59MN0pYDb4+SzWG1/jiawQV/OcDf9caeBwf+fpWSp+ISa7V9kdfNl3mK8u/qXlptPxkg7sUkPu5EYgLp8u0CfzowXNduzCCM/nm9l1Tlw++S/jplAdT4e6t//vC/GkGbV823eHMvbfLGXkznr7OIeN+84X/B/uq6dyABeP153gPlEuTOxV99Ipa3n9nf6p8D9hf9Z3l9CVv7j4CzGI0vt8L2HkiIPyLfzvPlVsBKoHIR7/3naIPbb/kyAFwCFPw9XwQ3Qri2/fe8fYYnYwtzr+zH5eN5nuytsMVbZ5E6X20FlACK+vNz+vVlAnLnwRJ/XQ66m0epcvvXwgmWX8/4dEOtG+Iz6Q4367853s3rz8/xpQHcebDOw+KZPE+DfBLumGj/WnhN+v9d8RvWnzf40gASpfskfptrf5vkp/s/7f9Xxw/Sn5/g6RntA/Lni5/jdf15QPvzpbzSgcXP8R/Xr1/8Z/lvol//HfmeJYDU/iz/rv7L+vP0Wf6T9kP660b7szxZT8MVfiQBjm4BepOfa9/+nu919l9aq4epHFfzmdLu4XT1eaX9Sv5TUt5S7IfyQNOfZ9QrDfVvjicabv96BkhPtL+X9/LvffwtE/+81BtF8XOp/VO5tZL/PA9SdfXyo9AY9mmkvxKl6c97AdBcO9CSb2f4ngBUPCC/arevv1Rm8NdbOXEs6TMw2z5l4t+McpXA52l0KveFY2lDfn7PXeeT8aZOIZr+fBBdylLYyEBD+o85FFB5H0BtCsLaJzQBSNRNuz5uMkbwTqLymyCcJfB1AhGvHi+3T5ngdi69aMi3W/r1lvz8D0W78PpzVT2bFZXaz6fBQgaD7YtDWOBL9foo3Haw+c+1X8nP7/GFEofxTQb6DDLk53/oA9gOoKlfP8L7BAozSLmmEPgqgFE9ss5gtf1qCD8mwwNrv1o+xlnVCmBsv5KfD/nfBMnwXy7/zq7uBV6UbjQC2K6gdfV4kL8SiP0RlPgygW5pXa3pz/8Q1v9+CD9qAdt39fIrfiKuJkC9gXCH9U624b88ALb+/I+4f6hHYPqJYOTbGf35ONwPQL4d4NOyRItf5E/fnzEPeFpXlxWo7buj1B2mVj5St79Vn1fzv+LNDYTd/hjvsm1o/U4oF0BZvx4zAOWvGaQNQMvHvZSzpiC1/cb8dgjr9lMzArgZWOK51/r7/EeIfH3LZ9tQK36Gfj1kQB9PzQzE8Fr/yxCo7T/4mz6EDft3IIAKv036z5Sv53khgUT1dVV/3jmiSV65x8zirQ6YfPMyFY23Lw1Atf9Rvl5Wr9f4LR1CsOLpUPvZLRNHr/58toUa5kl5LaCHFz0g88XrlGIGW+2T/jahxif5etZ9CK/L1yPthzMktgLkEEMzAOBDArEOtPm4ieUMsHj/QrWcQEj7hzIALP78Cye5D+FV8XakfSedIWH682n7O8qnBJK/CFH4bBPrxC9CRJ5uLjuC6OfPEXC92slH0OK3eKLtlG8KFT59FOjG2t+1DAL156f4wLIOtHmjAxZ/nsPKCQS0f66qpQEA9D98Fiyo1wO8pn4OxY89wunRn5/i9QSCeK0DFq/PoUj//ZZy1H5DvR5+9VS6mAF+cWL6HuFxnjkBeKMBxggA65jCl3p9cwLwmYvQaVsR/GNvol9llVVWWWWVVVZZZZVVVllllVWGy/8DFuqW+LCnQOgAAAAASUVORK5CYII=');position:fixed;z-index:32;height:68px;overflow:visible;contain:style;pointer-events:none;user-select:none}.agy-studio-octo[hidden]{display:none}.agy-studio-octo[data-theme='dark']{--octo-offset:-4;--octo-water:#52dafa;--octo-glint:#86f9ff;--octo-paper:#102944;--octo-ink:#acf4ff}.agy-studio-octo *{pointer-events:none;box-sizing:border-box}.agy-studio-octo-track{position:absolute;bottom:0;--octo-inset:max(4%,20px);left:var(--octo-inset);width:calc(100% - 2 * var(--octo-inset) - var(--octo-size));height:var(--octo-size)}.agy-studio-octo-body{position:relative;width:var(--octo-size);height:var(--octo-size);transform-origin:50% 92%;transform:translateY(var(--octo-ground-y))}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='wake']{animation:agyOctoTransWake .28s cubic-bezier(.22,1,.36,1)}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='sleep']{animation:agyOctoTransSleep .26s cubic-bezier(.22,1,.36,1)}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='wait']{animation:agyOctoTransWait .26s cubic-bezier(.22,1,.36,1)}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='boost']{animation:agyOctoTransBoost .22s cubic-bezier(.22,1,.36,1)}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='turn']{animation:agyOctoTransTurn .2s cubic-bezier(.22,1,.36,1)}.agy-studio-octo:not(.is-still) .agy-studio-octo-body[data-trans='shift']{animation:agyOctoTransShift .21s cubic-bezier(.22,1,.36,1)}.agy-studio-octo-sprite{position:absolute;inset:0;--octo-base:calc(var(--octo-offset) * var(--octo-size));background:var(--octo-sheet) no-repeat 0 calc(var(--octo-base) - var(--octo-size)) / 800% calc(var(--octo-rows) * 100%);image-rendering:pixelated;transform-origin:50% 85%;animation:agyOctoFrames calc(1.3s / var(--octo-speed-scale)) steps(8,end) infinite,agyOctoBob calc(1.3s / var(--octo-speed-scale)) ease-in-out infinite}.agy-studio-octo.is-smooth .agy-studio-octo-sprite,.agy-studio-octo.is-smooth .agy-studio-octo-mini{image-rendering:auto}.agy-studio-octo:not(.is-face-right)[data-direction='right'] .agy-studio-octo-sprite,.agy-studio-octo.is-face-right[data-direction='left'] .agy-studio-octo-sprite{scale:-1 1}.agy-studio-octo-body::before{content: '';position:absolute;inset:83% 9% auto;height:3px;border-radius:50%;background:color-mix(in srgb,var(--octo-water) 24%,transparent);border-bottom:1px solid color-mix(in srgb,var(--octo-water) 50%,transparent)}.agy-studio-octo.no-ripple .agy-studio-octo-body::before{display:none}.agy-studio-octo-squad{position:absolute;bottom:0;left:calc(100% + 2px);display:flex;align-items:flex-end;gap:1px}.agy-studio-octo-squad:empty{display:none}.agy-studio-octo[data-direction='right'] .agy-studio-octo-squad{left:auto;right:calc(100% + 2px);flex-direction:row-reverse}.agy-studio-octo-squad.is-crowd{gap:0}.agy-studio-octo-mini{--mini-size:calc(var(--octo-size) * .56);--mini-base:calc(var(--octo-offset) * var(--mini-size));width:var(--mini-size);height:var(--mini-size);flex:none;opacity:.86;background:var(--octo-sheet) no-repeat 0 calc(var(--mini-base) - var(--mini-size)) / 800% calc(var(--octo-rows) * 100%);image-rendering:pixelated;animation:agyOctoMiniFrames calc(1.15s / var(--octo-speed-scale)) steps(8,end) infinite,agyOctoBob calc(1.15s / var(--octo-speed-scale)) ease-in-out infinite}.agy-studio-octo-squad.is-crowd .agy-studio-octo-mini{--mini-size:calc(var(--octo-size) * .5);margin-inline:-1px}.agy-studio-octo-mini:nth-child(5n+2){animation-delay:-.27s;opacity:.82}.agy-studio-octo-mini:nth-child(5n+3){animation-delay:-.54s;opacity:.78}.agy-studio-octo-mini:nth-child(5n+4){animation-delay:-.81s;opacity:.74}.agy-studio-octo-mini:nth-child(5n+5){animation-delay:-1.08s;opacity:.7}.agy-studio-octo-mini.is-tool{background-position-y:calc(var(--mini-base) - 2 * var(--mini-size));animation-duration:calc(1.05s / var(--octo-speed-scale)),calc(1.05s / var(--octo-speed-scale))}.agy-studio-octo-mini.is-thinking{background-position-y:calc(var(--mini-base) - 3 * var(--mini-size));animation:agyOctoMiniThink calc(1.55s / var(--octo-speed-scale)) steps(6,end) infinite,agyOctoBob calc(2.4s / var(--octo-speed-scale)) ease-in-out infinite}.agy-studio-octo:not(.is-face-right)[data-direction='right'] .agy-studio-octo-mini,.agy-studio-octo.is-face-right[data-direction='left'] .agy-studio-octo-mini{scale:-1 1}.agy-studio-octo-caption{position:absolute;left:50%;bottom:calc(100% + 4px);translate:-50% 0;display:inline-flex;align-items:center;gap:5px;max-width:min(290px,calc(var(--octo-lane-w,330px) * 0.88));white-space:nowrap;font:600 11px/18px system-ui,sans-serif;padding:0 7px;color:var(--octo-ink);background:var(--octo-paper);--rim:color-mix(in srgb,var(--octo-water) 50%,var(--octo-paper));border:1px solid var(--rim);border-radius:7px;box-shadow:0 2px 4px #0b416418}.agy-studio-octo-caption[hidden]{display:none}.agy-studio-octo-caption-text{overflow:hidden;text-overflow:ellipsis;max-width:210px}.agy-studio-octo-caption-sub{flex:none;display:inline-flex;align-items:center;gap:3px;padding-left:5px;border-left:1px solid color-mix(in srgb,var(--octo-water) 34%,transparent);color:var(--octo-glint);font-size:10.5px}.agy-studio-octo-caption-sub[hidden]{display:none}.agy-studio-octo-caption-sub::before,.agy-studio-octo[data-pose='subagent']:not(.is-idea) .agy-studio-octo-caption::before{content: '';display:inline-block;width:5px;height:5px;border-radius:50%;background:var(--octo-glint);flex:none}.agy-studio-octo-caption::after{content: '';position:absolute;bottom:-4px;left:calc(50% - 3px);width:6px;height:6px;background:var(--octo-paper);border-right:1px solid var(--rim);border-bottom:1px solid var(--rim);transform:rotate(45deg)}.agy-studio-octo.is-warn .agy-studio-octo-caption{--octo-paper:#fdf6ea;--octo-ink:#a45909;--rim:#d9a45b}.agy-studio-octo[data-theme='dark'].is-warn .agy-studio-octo-caption{--octo-paper:#2c2112;--octo-ink:#e8af54;--rim:#9c7438}.agy-studio-octo.is-danger .agy-studio-octo-caption{--octo-paper:#fdf2f3;--octo-ink:#c02e36;--rim:#dc7e83}.agy-studio-octo[data-theme='dark'].is-danger .agy-studio-octo-caption{--octo-paper:#2d1619;--octo-ink:#f3797b;--rim:#a34c52}.agy-studio-octo.is-idea .agy-studio-octo-caption::before{content: '✦';display:inline-block;color:var(--octo-glint)}.agy-studio-octo.is-idea:not(.is-still) .agy-studio-octo-caption{animation:agyOctoIdea .32s ease-out both}@keyframes agyOctoIdea{0%{opacity:0;transform:translateY(3px) scale(.86)}58%{opacity:1;transform:translateY(-1px) scale(1.05)}100%{opacity:1;transform:none}}.agy-studio-octo-signal{position:absolute;top:22%;left:100%;color:var(--octo-glint);font:700 11px/1 ui-monospace,monospace}.agy-studio-octo[data-direction='right'] .agy-studio-octo-signal{left:auto;right:100%}.agy-studio-octo:not(.no-bubbles):not(.is-stationary):is([data-pose='walk'],[data-pose='reply'],[data-pose='tool'],[data-pose='subagent']) .agy-studio-octo-signal::before,.agy-studio-octo:not(.no-bubbles):not(.is-stationary):is([data-pose='walk'],[data-pose='reply'],[data-pose='tool'],[data-pose='subagent']) .agy-studio-octo-signal::after{content: '';position:absolute;width:4px;height:4px;top:19px;border-radius:50%;border:1px solid var(--octo-water);animation:agyOctoBubble 1.55s ease-out infinite}.agy-studio-octo:not(.no-bubbles):not(.is-stationary):is([data-pose='walk'],[data-pose='reply'],[data-pose='tool'],[data-pose='subagent']) .agy-studio-octo-signal::after{animation-delay:-.75s;scale:.6}.agy-studio-octo[data-direction='right'] .agy-studio-octo-signal::before,.agy-studio-octo[data-direction='right'] .agy-studio-octo-signal::after{right:0;--octo-drift:-8px}.agy-studio-octo[data-pose='reply'] .agy-studio-octo-sprite{animation-duration:calc(.8s / var(--octo-speed-scale)),calc(.8s / var(--octo-speed-scale));filter:drop-shadow(0 0 2px color-mix(in srgb,var(--octo-water) 55%,transparent))}.agy-studio-octo.is-turbo .agy-studio-octo-sprite{animation-duration:calc(.52s / var(--octo-speed-scale)),calc(.52s / var(--octo-speed-scale));filter:drop-shadow(0 0 4px color-mix(in srgb,var(--octo-glint) 78%,transparent))}.agy-studio-octo.is-turbo .agy-studio-octo-signal::before,.agy-studio-octo.is-turbo .agy-studio-octo-signal::after{animation-duration:1.02s}.agy-studio-octo[data-pose='wait'] .agy-studio-octo-sprite{background-position-y:calc(var(--octo-base) - var(--octo-wait-row) * var(--octo-size));animation:agyOctoFrames 1.05s steps(8,end) infinite,agyOctoWave 1.15s ease-in-out infinite}.agy-studio-octo.has-wait-row[data-pose='wait'] .agy-studio-octo-sprite{animation:agyOctoFrames 1.05s steps(8,end) infinite,agyOctoWaitGrounded 1.35s ease-in-out infinite}.agy-studio-octo[data-pose='tool'] .agy-studio-octo-sprite{background-position-y:calc(var(--octo-base) - 2 * var(--octo-size));animation-duration:calc(1.05s / var(--octo-speed-scale)),calc(1.05s / var(--octo-speed-scale))}.agy-studio-octo.is-steady-pace .agy-studio-octo-sprite{animation-name:agyOctoFrames,none;animation-duration:calc(1.85s / var(--octo-speed-scale)),calc(1.85s / var(--octo-speed-scale))}.agy-studio-octo.is-steady-pace:is([data-pose='reply'],[data-pose='tool']) .agy-studio-octo-sprite{animation-name:agyOctoFrames,none;animation-duration:calc(1.85s / var(--octo-speed-scale)),calc(1.85s / var(--octo-speed-scale));filter:none}.agy-studio-octo.is-steady-pace:is([data-pose='think'],.is-sub-think) .agy-studio-octo-sprite{animation-name:agyOctoThink,none;animation-duration:calc(2.2s / var(--octo-speed-scale)),calc(2.8s / var(--octo-speed-scale))}.agy-studio-octo.is-steady-pace[data-pose='wait'] .agy-studio-octo-sprite{animation-name:agyOctoFrames,none;animation-duration:calc(1.55s / var(--octo-speed-scale)),calc(1.85s / var(--octo-speed-scale))}.agy-studio-octo.is-steady-pace[data-pose='typing'] .agy-studio-octo-sprite{animation-duration:calc(2.4s / var(--octo-speed-scale))}.agy-studio-octo.is-waiting-idle[data-pose='walk'] .agy-studio-octo-sprite{background-position-y:var(--octo-base);animation:agyOctoFrames calc(2.4s / var(--octo-speed-scale)) steps(8,end) infinite}.agy-studio-octo:is(.is-stationary,.is-steady-pace):not(.is-still) .agy-studio-octo-body[data-trans='shift']{animation:agyOctoTransSoft .28s ease-out}.agy-studio-octo:is(.is-stationary,.is-steady-pace):not(.is-still) .agy-studio-octo-body:is([data-trans='wake'],[data-trans='sleep'],[data-trans='wait'],[data-trans='turn']){animation:agyOctoTransCalm .32s ease-out}.agy-studio-octo[data-pose='typing'] .agy-studio-octo-sprite{background-position-y:var(--octo-base);animation:agyOctoFrames 2.25s steps(8,end) infinite;transform:translateY(1px)}.agy-studio-octo:is([data-pose='think'],[data-pose='sleep'],.is-sub-think) .agy-studio-octo-sprite{background-position-y:calc(var(--octo-base) - 3 * var(--octo-size));animation:none}.agy-studio-octo:is([data-pose='think'],.is-sub-think) .agy-studio-octo-sprite{animation:agyOctoThink calc(1.55s / var(--octo-speed-scale)) steps(6,end) infinite,agyOctoBob calc(2.4s / var(--octo-speed-scale)) ease-in-out infinite}.agy-studio-octo.is-stationary .agy-studio-octo-sprite{animation-name:agyOctoFrames,none}.agy-studio-octo.is-stationary:is([data-pose='think'],.is-sub-think) .agy-studio-octo-sprite{animation-name:agyOctoThink,none}.agy-studio-octo.is-stationary .agy-studio-octo-mini:not(.is-thinking){animation-name:agyOctoMiniFrames,none}.agy-studio-octo.is-stationary .agy-studio-octo-mini.is-thinking{animation-name:agyOctoMiniThink,none}.agy-studio-octo:is([data-result='done'],[data-result='error']) .agy-studio-octo-signal::after{content: '✦';position:absolute;top:-9px;left:-20px;font-size:15px;animation:agyOctoShine .95s both}.agy-studio-octo[data-direction='right'][data-pose='sleep'] .agy-studio-octo-signal::after{left:auto;right:-20px}.agy-studio-octo[data-result='error'] .agy-studio-octo-signal::after{content: '!';width:13px;line-height:13px;text-align:center;background:#c02e36;color:#fff;border-radius:50%}.agy-studio-octo.is-builtin[data-pose='sleep'] .agy-studio-octo-sprite{transform:scaleY(.76)}.agy-studio-octo:not(.is-builtin)[data-pose='sleep'] .agy-studio-octo-sprite{animation:agyOctoSleepBreathe 3.2s ease-in-out infinite}.agy-studio-octo[data-pose='sleep'] .agy-studio-octo-signal::before{content: 'Zzz';display:block;animation:agyOctoBob 3s ease-in-out infinite}@keyframes agyOctoFrames{to{background-position-x:calc(-8 * var(--octo-size))}}@keyframes agyOctoMiniFrames{to{background-position-x:calc(-8 * var(--mini-size))}}@keyframes agyOctoThink{from{background-position-x:calc(-2 * var(--octo-size))}to{background-position-x:calc(-8 * var(--octo-size))}}@keyframes agyOctoMiniThink{from{background-position-x:calc(-2 * var(--mini-size))}to{background-position-x:calc(-8 * var(--mini-size))}}@keyframes agyOctoBob{50%{transform:translateY(-1.6px)}}@keyframes agyOctoWave{0%,100%{transform:none}45%{transform:translateY(-3.5px) rotate(-5deg)}}@keyframes agyOctoWaitGrounded{0%,100%{transform:none}45%{transform:translateY(-1.2px) scale(1.01,.99)}}@keyframes agyOctoSleepBreathe{0%,100%{transform:scaleY(1)}50%{transform:scaleY(.965)}}@keyframes agyOctoBubble{0%{transform:translate(0,0);opacity:0}23%{opacity:.78}100%{transform:translate(var(--octo-drift,8px),-18px);opacity:0}}@keyframes agyOctoShine{0%,100%{opacity:0;transform:scale(.4)}36%{opacity:1;transform:scale(1.18)}}@keyframes agyOctoTransWake{0%{transform:translateY(var(--octo-ground-y)) scale(1.1,.84)}45%{transform:translateY(calc(var(--octo-ground-y) - 4.5px)) scale(.93,1.09)}78%{transform:translateY(calc(var(--octo-ground-y) + .5px)) scale(1.03,.97)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransSleep{0%{transform:translateY(calc(var(--octo-ground-y) - 2px)) scale(.96,1.05)}55%{transform:translateY(calc(var(--octo-ground-y) + 1.5px)) scale(1.08,.88)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransWait{0%{transform:translateY(var(--octo-ground-y)) scale(1.07,.91)}42%{transform:translateY(calc(var(--octo-ground-y) - 5px)) scale(.94,1.08)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransBoost{0%{transform:translateY(var(--octo-ground-y)) scale(1.09,.88)}50%{transform:translateY(calc(var(--octo-ground-y) - 3px)) scale(.96,1.06)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransTurn{0%{transform:translateY(var(--octo-ground-y)) scale(.9,1.06)}55%{transform:translateY(calc(var(--octo-ground-y) - 1.5px)) scale(1.04,.96)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransShift{0%{transform:translateY(var(--octo-ground-y)) scale(1.05,.93)}52%{transform:translateY(calc(var(--octo-ground-y) - 2.5px)) scale(.97,1.04)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}@keyframes agyOctoTransSoft{0%{opacity:.88}100%{opacity:1}}@keyframes agyOctoTransCalm{0%{transform:translateY(var(--octo-ground-y)) scale(1.015,.985)}100%{transform:translateY(var(--octo-ground-y)) scale(1,1)}}.agy-studio-octo.is-still .agy-studio-octo-body,.agy-studio-octo.is-still .agy-studio-octo-sprite,.agy-studio-octo.is-still .agy-studio-octo-mini,.agy-studio-octo.is-still .agy-studio-octo-signal::before,.agy-studio-octo.is-still .agy-studio-octo-signal::after{animation:none !important;transform:none;rotate:none}.agy-studio-octo.is-still .agy-studio-octo-signal{display:none}.agy-studio-octo.is-still:not([data-pose='sleep']) .agy-studio-octo-sprite{background-position:0 var(--octo-base);filter:none}@media (prefers-reduced-motion:reduce){.agy-studio-octo-body,.agy-studio-octo-sprite,.agy-studio-octo-mini,.agy-studio-octo-signal::before,.agy-studio-octo-signal::after{animation:none !important}}.agy-studio-octo.is-narrow .agy-studio-octo-track{--octo-size:var(--octo-size-narrow);--octo-inset:max(7%,24px)}.agy-studio-octo.is-narrow .agy-studio-octo-caption-text{max-width:118px}";

  // 主题与声明式宠物配置来自当前窗口的 get_metrics 回复。按会话广播的快照可能同时送到 IDE 和 App。
  function syncOctopusPreference(reply) {
    var petCfg = reply && reply.composer_pet;
    if (petCfg && typeof petCfg === "object") {
      if (petCfg.unchanged) {
        if (!state.composerPet || state.composerPet.hash !== petCfg.hash) {
          state.composerPet = null;
          state.petHash = "";
        }
      } else {
        state.composerPet = petCfg;
        state.petHash = petCfg.hash || "";
      }
      var petMode = (state.composerPet && state.composerPet.mode) || petCfg.mode;
      state.octopusMode = petMode === "light" || petMode === "dark" || petMode === "both" ? petMode : "";
    } else {
      state.composerPet = null;
      state.petHash = "";
      var mode = reply && reply.octopus_mode;
      state.octopusMode = mode === "light" || mode === "dark" || mode === "both" ? mode : "";
    }
    state.petLocale = normalizePetLocale(reply && reply.pet_locale);
    var rawScale = numVal(reply && reply.pet_size_scale, 0);
    state.petSizeScale = rawScale >= 75 && rawScale <= 150 ? Math.round(rawScale) : 100;
    var rawSpeed = numVal(reply && reply.pet_speed_scale, 0);
    state.petSpeedScale = rawSpeed >= 50 && rawSpeed <= 200 ? Math.round(rawSpeed) : 100;
    state.petStageThresholds = Array.isArray(reply && reply.pet_stage_thresholds) && reply.pet_stage_thresholds.length > 0
      ? reply.pet_stage_thresholds
      : null;
    state.reduceMotion = Boolean(reply && reply.reduce_motion);
    syncOctopus();
  }

  function activePetSlot(theme) {
    var cfg = state.composerPet;
    if (!cfg) return null;
    var slot = theme === "dark" ? cfg.dark : cfg.light;
    if (!slot) return null;
    return {
      cfg: cfg,
      slot: slot,
      sprite: slot.sprite_data_url || cfg.shared_sprite || ""
    };
  }

  function resolvePetStage(cfg, slot, metrics) {
    if (!slot || !Array.isArray(slot.stages) || slot.stages.length === 0) {
      return { index: 0, stage: null, sprite: "" };
    }
    if (!metrics || pick(metrics, "source_kind", "sourceKind") === "empty") {
      return { index: 0, stage: null, sprite: "" };
    }
    var perf = pick(metrics, "performance", "metrics");
    var ctx = pick(metrics, "context", "breakdown");
    var turns = Math.max(
      perf ? numVal(pick(perf, "session_steps_count", "sessionStepsCount"), 0) : 0,
      perf ? numVal(pick(perf, "session_request_count", "sessionRequestCount"), 0) : 0,
      ctx ? numVal(pick(ctx, "steps_count", "stepsCount"), 0) : 0
    );
    var ctxPct = 0;
    if (ctx) {
      var rawPct = pick(ctx, "used_percent", "usedPercent", "percent");
      if (rawPct !== undefined && rawPct !== null && rawPct !== "") {
        ctxPct = Math.max(0, Math.min(100, numVal(rawPct, 0)));
      } else {
        var used = numVal(pick(ctx, "used_tokens", "usedTokens", "total_tokens", "totalTokens", "estimated_tokens", "estimatedTokens"), 0);
        var limit = numVal(pick(ctx, "limit_tokens", "limitTokens", "max_tokens", "maxTokens", "budget_tokens", "budgetTokens"), 0);
        if (limit > 0) ctxPct = Math.max(0, Math.min(100, (used / limit) * 100));
      }
    }
    var sharedStages = cfg && cfg.shared_stage_sprites;
    var overrides = Array.isArray(state.petStageThresholds) && state.petStageThresholds.length > 0 ? state.petStageThresholds : null;
    for (var i = slot.stages.length - 1; i >= 0; i--) {
      var st = slot.stages[i];
      if (!st) continue;
      var matched = false;
      if (overrides) {
        var customPct = numVal(overrides[i], 0);
        matched = customPct > 0 && ctxPct >= customPct;
      } else {
        var byTurns = st.min_turns > 0 && turns >= st.min_turns;
        var byCtx = st.min_context_pct > 0 && ctxPct >= st.min_context_pct;
        matched = byTurns || byCtx;
      }
      if (matched) {
        var sp = st.sprite_data_url || (sharedStages && st.id ? sharedStages[st.id] : "") || "";
        return { index: i + 1, stage: st, sprite: sp };
      }
    }
    return { index: 0, stage: null, sprite: "" };
  }

  function normalizePetLocale(raw) {
    var cleaned = hudLocaleTag(raw);
    if (!cleaned) return "";
    var parts = cleaned.split("-");
    var p = parts[0];
    if (p === "zh") {
      for (var i = 1; i < parts.length; i++) {
        if (parts[i] === "tw" || parts[i] === "hk" || parts[i] === "mo" || parts[i] === "hant") return "zh-TW";
      }
      return "zh-CN";
    }
    if (p === "ja" || p === "ko" || p === "fr" || p === "de" || p === "es" || p === "ru" || p === "id" || p === "vi") return p;
    if (p === "pt") return "pt-BR";
    return "en";
  }

  function petLocaleFallbackChain() {
    // 主题语言由当前窗口的 get_metrics 指定，旧宿主未下发时才跟随 HUD。
    var locale = state.petLocale || normalizePetLocale(state.language);
    if (locale === "zh-TW") return [locale, "zh-CN", "en"];
    return locale === "en" ? ["en"] : [locale, "en"];
  }

  function lookupPetCaption(map, chain, key) {
    if (!map) return "";
    for (var i = 0; i < chain.length; i++) {
      var loc = chain[i];
      if (map[loc] && map[loc][key]) return map[loc][key];
    }
    return "";
  }

  function petCaption(customKey, fallbackKey, vars) {
    var pet = state.octopus;
    var chain = petLocaleFallbackChain();
    var tpl = lookupPetCaption(pet && pet.stage && pet.stage.captions, chain, customKey) ||
      lookupPetCaption(pet && pet.slot && pet.slot.captions, chain, customKey);
    if (!tpl) return fallbackKey ? tHud(fallbackKey, vars) : "";
    return formatHudMessage(String(tpl), vars);
  }

  function buildSubagentSkinPool(resolved, theme, stageIndex) {
    var slot = resolved && resolved.slot;
    var cfg = resolved && resolved.cfg;
    if (!slot || slot.builtin || stageIndex <= 0) return [];
    var stages = Array.isArray(slot.stages) ? slot.stages : [];
    var sharedStages = cfg && cfg.shared_stage_sprites;
    var makeEntry = function (id, eff, sprite) {
      if (!sprite) return null;
      var dual = Boolean(eff && eff.dual_sheet);
      var rpm = eff && eff.rows_per_mode === 5 ? 5 : 4;
      var totalRows = dual ? rpm * 2 : rpm;
      var offset = dual && theme === "dark" ? -rpm : 0;
      return {
        key: (state.petHash || "custom") + "|" + theme + "|" + id,
        stageId: id,
        sprite: sprite,
        totalRows: totalRows,
        offset: offset
      };
    };
    // 严格低于当前主角色的阶段，按直属下级往初级倒序排（如资深 -> [中级, 初级]；中级 -> [初级]）。
    var pool = [];
    for (var i = Math.min(stageIndex - 1, stages.length) - 1; i >= 0; i--) {
      var st = stages[i];
      if (!st) continue;
      var stSprite = st.sprite_data_url || (sharedStages && st.id ? sharedStages[st.id] : "") || "";
      var stEntry = makeEntry(st.id || ("stage-" + (i + 1)), st, stSprite);
      if (stEntry) pool.push(stEntry);
    }
    var baseEntry = makeEntry("base", slot, resolved.sprite || "");
    if (baseEntry) pool.push(baseEntry);
    return pool;
  }

  function resolveEffectivePetSizes(slot, stage) {
    var eff = stage || slot;
    var base = (eff && eff.display_size) || (slot && slot.display_size) || 44;
    var narrow = (eff && eff.narrow_size) || (slot && slot.narrow_size) || 36;
    var scale = state.petSizeScale >= 75 && state.petSizeScale <= 150 ? state.petSizeScale : 100;
    if (scale === 100) {
      return {
        display: (eff && eff.display_size) || (slot && slot.display_size) || 0,
        narrow: (eff && eff.narrow_size) || (slot && slot.narrow_size) || 0,
        effDisplay: base,
        effNarrow: narrow
      };
    }
    var scaledBase = Math.max(24, Math.min(96, Math.round((base * scale) / 100)));
    var scaledNarrow = Math.max(20, Math.min(72, Math.round((narrow * scale) / 100)));
    return {
      display: scaledBase,
      narrow: scaledNarrow,
      effDisplay: scaledBase,
      effNarrow: scaledNarrow
    };
  }

  function applyPetSkin(pet, theme, metrics) {
    var resolved = activePetSlot(theme);
    var slot = resolved && resolved.slot;
    var stageRes = resolvePetStage(resolved && resolved.cfg, slot, metrics);
    var stage = stageRes.stage;
    pet.slot = slot || null;
    pet.stage = stage || null;

    var convKey = String(state.lastConversationId || (metrics && pick(metrics, "conversation_id", "conversationId")) || "");
    var prevIndex = typeof pet.lastStageIndex === "number" ? pet.lastStageIndex : -1;
    var sameConv = pet.lastStageConv === convKey && prevIndex >= 0;
    var promoted = Boolean(stage && sameConv && stageRes.index > prevIndex);
    var demoted = Boolean(sameConv && stageRes.index < prevIndex);
    pet.lastStageConv = convKey;
    pet.lastStageIndex = stageRes.index;

    var stageId = stage && stage.id ? stage.id : "";
    var scaleTag = state.petSizeScale >= 75 && state.petSizeScale <= 150 ? state.petSizeScale : 100;
    var speedTag = state.petSpeedScale >= 50 && state.petSpeedScale <= 200 ? state.petSpeedScale : 100;
    var skinKey = (state.petHash || "builtin") + "|" + theme + "|" + stageId + "|" + scaleTag + "|" + speedTag;
    if (pet.skinKey === skinKey) return;
    pet.skinKey = skinKey;
    pet.subSkins = buildSubagentSkinPool(resolved, theme, stageRes.index);
    var style = pet.lane.style;
    var setVar = function (k, v) { if (v !== "" && v !== undefined && v !== null) style.setProperty(k, String(v)); else style.removeProperty(k); };
    var activeSprite = (stage && stageRes.sprite) || (resolved && resolved.sprite) || "";
    var useCustom = Boolean(slot && !slot.builtin && activeSprite);
    setVar("--octo-sheet", useCustom ? 'url("' + activeSprite + '")' : "");
    var eff = stage || slot;
    var dual = !slot || slot.builtin || Boolean(eff && eff.dual_sheet);
    var rowsPerMode = slot && !slot.builtin && eff && eff.rows_per_mode === 5 ? 5 : 4;
    var totalRows = dual ? rowsPerMode * 2 : rowsPerMode;
    setVar("--octo-rows", String(totalRows));
    setVar("--octo-offset", dual && theme === "dark" ? String(-rowsPerMode) : "0");
    setVar("--octo-wait-row", rowsPerMode >= 5 ? "4" : "2");
    var sizes = resolveEffectivePetSizes(slot, stage);
    pet.effDisplaySize = sizes.effDisplay;
    pet.effNarrowSize = sizes.effNarrow;
    var groundY = stage && typeof stage.ground_offset_y === "number" ? stage.ground_offset_y : (slot ? slot.ground_offset_y : "");
    var rendering = (eff && eff.rendering) || (slot && slot.rendering) || "";
    var facing = (eff && eff.facing) || (slot && slot.facing) || "";
    setVar("--octo-size-base", sizes.display ? sizes.display + "px" : "");
    setVar("--octo-size-narrow", sizes.narrow ? sizes.narrow + "px" : "");
    setVar("--octo-speed-scale", speedTag === 100 ? "" : String(Number((speedTag / 100).toFixed(2))));
    setVar("--octo-ground-y", groundY !== "" ? groundY + "%" : "");
    var pal = slot && slot.palette;
    setVar("--octo-water", pal && pal.water ? pal.water : "");
    setVar("--octo-glint", pal && pal.glint ? pal.glint : "");
    setVar("--octo-paper", pal && pal.paper ? pal.paper : "");
    setVar("--octo-ink", pal && pal.ink ? pal.ink : "");
    pet.lane.setAttribute("data-stage", stageId);
    setClassFlag(pet.lane, "is-builtin", !useCustom);
    setClassFlag(pet.lane, "has-wait-row", rowsPerMode >= 5);
    setClassFlag(pet.lane, "is-smooth", rendering === "auto");
    setClassFlag(pet.lane, "is-face-right", facing === "right");
    setClassFlag(pet.lane, "no-ripple", Boolean(slot && slot.ripple === false));
    setClassFlag(pet.lane, "no-bubbles", Boolean(slot && slot.bubbles === false));
    setClassFlag(pet.lane, "is-steady-pace", Boolean(slot && slot.pace_mode === "steady"));
    setClassFlag(pet.lane, "is-waiting-idle", Boolean(slot && slot.waiting_pose === "idle"));

    if (promoted) {
      triggerOctopusTransition(pet, "wake");
      if (petCaption("stageUp")) {
        clearTimeout(pet.stageUpTimer);
        pet.stageUpTimer = setTimeout(function () {
          pet.stageUpTimer = null;
          if (state.octopus === pet) syncOctopus();
        }, 3200);
      }
    } else if (demoted) {
      // 上下文压缩后回退低阶（回春）：清除残余晋级提示并给一个轻柔过渡。
      clearTimeout(pet.stageUpTimer);
      pet.stageUpTimer = null;
      triggerOctopusTransition(pet, "shift");
    }
  }

  function syncOctopusTheme(theme, accent) {
    var key = theme + "|" + accent;
    var changed = state.octopusThemeKey && state.octopusThemeKey !== key;
    state.octopusThemeKey = key;
    if (state.octopusMode && (changed || !state.octopus || state.octopus.lane.hidden)) {
      syncOctopus();
      if (changed) positionOctopus();
    }
    if (changed && state.metrics) {
      // 同一明暗模式下改选预设或打开代码/Diff 面板注入样式表时，仅向后端核对主题，
      // 不抢先销毁正在巡游的精灵，避免点击文件时被误刷新回左侧起点。
      requestMetrics(true);
    }
  }

  function rectBottom(r) {
    return typeof r.bottom === "number" ? r.bottom : r.top + r.height;
  }

  function hasShellChrome(node) {
    if (typeof window.getComputedStyle !== "function") return false;
    var cs = window.getComputedStyle(node);
    if (!cs) return false;
    var bg = String(cs.backgroundColor || "").trim().toLowerCase();
    if (bg && bg !== "transparent" && bg !== "rgba(0, 0, 0, 0)" && bg !== "rgba(0,0,0,0)") return true;
    return parseFloat(cs.borderTopWidth) > 0 || parseFloat(cs.borderTopLeftRadius) >= 6 || Boolean(cs.boxShadow && cs.boxShadow !== "none");
  }

  // 右栏全屏时主输入框可能仍有尺寸，挂在 body 的精灵不会跟着它被裁剪或遮住。
  function isOctopusCardVisible(card, rect) {
    if (card.closest('[hidden], [inert], [aria-hidden="true"]')) return false;
    if (typeof card.checkVisibility === "function") {
      if (!card.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return false;
    } else if (!isVisibleHostNode(card)) return false;
    if (typeof document.elementFromPoint !== "function") return true;
    var box = rect || card.getBoundingClientRect();
    // 中心被小浮窗挡住时再检查两侧，保留普通分屏和 HUD 弹窗下的巡游。
    return [0.5, 0.15, 0.85].some(function (fraction) {
      var hit = document.elementFromPoint(box.left + box.width * fraction, box.top + box.height / 2);
      return hit && (card.contains(hit) || hit.closest("[data-studio-hud-portal]"));
    });
  }

  function resolveOctopusAnchor(pet, top) {
    var cardRect = pet.card.getBoundingClientRect();
    if (!isOctopusCardVisible(pet.card, cardRect)) return null;
    var base = top.classList.contains("is-empty") ? pet.card : top;
    var baseRect = base === pet.card ? cardRect : base.getBoundingClientRect();
    var left = baseRect.left, width = baseRect.width, topY = baseRect.top;
    var cardRight = cardRect.left + cardRect.width, cardBot = rectBottom(cardRect);
    var shell = null;
    // 1. 若宿主在 HUD 顶栏上方插入了原生工作区/分支栏，沿同父节点流式前置兄弟抬升顶边。
    var parent = base.parentElement;
    var siblings = parent && parent.children;
    if (siblings && siblings.length > 1) {
      var idx = Array.prototype.indexOf.call(siblings, base);
      for (var i = idx - 1; i >= 0; i--) {
        var prev = siblings[i];
        if (!prev || prev.hidden || prev.getAttribute("aria-hidden") === "true" || prev.getAttribute("data-testid") === "home-greeting") continue;
        if (typeof window.getComputedStyle === "function") {
          var pcs = window.getComputedStyle(prev);
          if (pcs && (pcs.display === "none" || pcs.position === "absolute" || pcs.position === "fixed")) continue;
        }
        var pr = prev.getBoundingClientRect();
        if (!pr || pr.height <= 0 || pr.height > 96 || pr.width <= 0) continue;
        if (rectBottom(pr) > topY + 12 || topY - rectBottom(pr) > 12) break;
        if (pr.left < cardRect.left - 28 || pr.left + pr.width > cardRight + 28) break;
        topY = Math.min(topY, pr.top);
      }
    }
    // 2. 向上定位包裹输入框与原生顶栏的紧贴圆角外壳，排除整页视图与问候语容器。
    var cur = top.parentElement;
    for (var depth = 0; cur && depth < 4; depth++, cur = cur.parentElement) {
      if (cur === document.body || cur === document.documentElement) break;
      var tid = cur.getAttribute && cur.getAttribute("data-testid");
      if (tid === "conversation-view" || tid === "home-view" || tid === "new-chat-view" ||
          tid === "subagent-tab-conversation" || tid === "side-question-tab-conversation") break;
      if (cur.querySelector && cur.querySelector('[data-testid="home-greeting"]')) break;
      var sr = cur.getBoundingClientRect();
      if (!sr || sr.width <= 0 || sr.height <= 0) continue;
      if (Math.abs(sr.left - cardRect.left) > 28 || Math.abs((sr.left + sr.width) - cardRight) > 28) continue;
      if (rectBottom(sr) < cardBot - 4 || rectBottom(sr) > cardBot + 28) continue;
      if (sr.top > topY + 2 || baseRect.top - sr.top > 200) continue;
      if (hasShellChrome(cur)) { shell = cur; left = sr.left; width = sr.width; topY = Math.min(topY, sr.top); }
    }
    return { left: left, width: width, top: topY, height: baseRect.height, shell: shell };
  }

  function isSubagentThinking(item) {
    if (!item) return false;
    var kind = String(pick(item, "action_kind", "actionKind") || "").trim().toLowerCase();
    if (kind === "thinking") return true;
    if (kind) return false;
    var label = String(pick(item, "action_label", "actionLabel") || "").trim();
    return label === "模型思考" || label === "思考" || label === "思考中" || label === "Thinking";
  }

  function isSubagentTool(item) {
    if (!item) return false;
    var kind = String(pick(item, "action_kind", "actionKind") || "").trim().toLowerCase();
    return kind === "tool_call" || kind === "local_tool" || kind === "background_task";
  }

  function octopusActiveSubagents(metrics) {
    var sub = pick(metrics, "subagents");
    if (!sub) return { count: 0, items: [], allThinking: false };
    var activeCount = Math.max(0, numVal(pick(sub, "active_count", "activeCount"), 0));
    var items = Array.isArray(sub.items) ? sub.items : [];
    var live = [];
    for (var i = 0; i < items.length; i++) {
      if (items[i] && items[i].status === "streaming") live.push(items[i]);
    }
    if (activeCount <= 0 || (items.length > 0 && live.length === 0)) return { count: 0, items: [], allThinking: false };
    var allThinking = live.length > 0;
    for (var j = 0; j < live.length; j++) {
      if (!isSubagentThinking(live[j])) { allThinking = false; break; }
    }
    return { count: live.length > 0 ? live.length : activeCount, items: live, allThinking: allThinking };
  }

  function octopusShortTarget(raw) {
    var text = String(raw || "").replace(/\s+/g, " ").trim();
    if (!text) return "";
    if (/^https?:\/\//i.test(text)) {
      text = text.replace(/^https?:\/\//i, "").split(/[/?#]/)[0] || text;
    } else if (text.indexOf(" ") < 0 && (text.indexOf("/") >= 0 || text.indexOf("\\") >= 0)) {
      text = compactSubagentTarget(text);
    }
    return text.length > 18 ? text.slice(0, 17) + "…" : text;
  }

  function octopusJoinDetail(label, target) {
    var cleanLabel = String(label || "").trim();
    var shortTarget = octopusShortTarget(target);
    if (!shortTarget || !cleanLabel || cleanLabel.toLowerCase() === shortTarget.toLowerCase()) return cleanLabel;
    return cleanLabel + " · " + shortTarget;
  }

  var OCTOPUS_ERROR_KEYS = {
    quota_exhausted: ["errQuota", "octopusErrQuota"],
    rate_limited: ["errRate", "octopusErrRate"],
    context_overflow: ["errCtx", "octopusErrCtx"],
    auth_error: ["errAuth", "octopusErrAuth"],
    service_unavailable: ["errBusy", "octopusErrBusy"],
    network_error: ["errNet", "octopusErrNet"],
    error: ["errGeneric", "octopusErrGeneric"]
  };

  function octopusReplyProfile(perf) {
    var fallback = Boolean(pick(perf, "tps_fallback_used", "tpsFallbackUsed"));
    var tps = fallback ? 0 : numVal(pick(perf, "tokens_per_second", "tokensPerSecond", "tps"), 0);
    if (tps <= 0) return { rate: 1.45, turbo: false, text: "" };
    var est = Boolean(pick(perf, "tps_estimated", "tpsEstimated"));
    var fmt = (est ? "≈" : "") + formatCompactTps(tps);
    if (tps >= 100) return { rate: 2.15, turbo: true, text: petCaption("replyTurbo", "octopusReplyTurbo", { tps: fmt }) };
    if (tps >= 35) return { rate: 1.55, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
    return { rate: 1.15, turbo: false, text: petCaption("replySpeed", "octopusReplySpeed", { tps: fmt }) };
  }

  function octopusCaptionState(pet, perf, routing, subs) {
    var activity = pet.activity;
    var stageUpText = pet.stageUpTimer && petCaption("stageUp");
    if (!activity) {
      if (pet.alertKeys) return { text: petCaption(pet.alertKeys[0], pet.alertKeys[1]), sub: "", idea: false, tone: "danger" };
      if (stageUpText) return { text: stageUpText, sub: "", idea: true, tone: "" };
      var idleText = pet.typingTimer ? petCaption("typing", "octopusTyping") : petCaption("sleep");
      return { text: idleText, sub: "", idea: false, tone: "" };
    }
    var badge = subs.count > 0 ? tHud("octopusSubagentBadge", { count: subs.count }) : "";
    if (activity === "wait") {
      var waitTarget = octopusShortTarget(pick(perf, "action_target", "actionTarget"));
      var waitBase = petCaption("waitConfirm", "octopusWaitConfirm");
      var waitText = waitTarget ? waitBase.replace(/[！!]$/, "") + " · " + waitTarget : waitBase;
      return { text: waitText, sub: badge, idea: false, tone: "warn" };
    }
    if (stageUpText) return { text: stageUpText, sub: badge, idea: true, tone: "" };
    if (activity === "think") {
      var sec = octopusThinkingElapsedSec(pet, perf);
      var thinkText = sec >= 15 ? petCaption("deepThinking", "octopusDeepThink", { sec: sec }) : petCaption("thinking", "octopusThinking");
      return { text: thinkText, sub: badge, idea: false, tone: "" };
    }
    if (pet.ideaTimer) return { text: petCaption("idea", "octopusIdea"), sub: badge, idea: true, tone: "" };
    if (activity === "subagent") {
      if (subs.count > 1) {
        var multiText = tHud("octopusSubagentParallel", { count: subs.count });
        return { text: subs.allThinking ? multiText + " · " + petCaption("thinking", "octopusThinking") : multiText, sub: "", idea: false, tone: "" };
      }
      var first = subs.items[0];
      if (subs.allThinking) return { text: tHud("octopusSubagentSingle") + " · " + petCaption("thinking", "octopusThinking"), sub: "", idea: false, tone: "" };
      var subAction = first ? String(pick(first, "action_label", "actionLabel") || "").trim() : "";
      var subTarget = first ? pick(first, "action_target", "actionTarget") : "";
      var subRole = first ? String(pick(first, "role") || "").trim() : "";
      var detail = subAction && subAction !== tHud("running") && subAction !== "运行中" && subAction !== "Running"
        ? octopusJoinDetail(subAction, subTarget) : octopusShortTarget(subRole);
      var text = detail ? tHud("octopusSubagentSingle") + " · " + detail : tHud("octopusSubagentRunning");
      return { text: text, sub: "", idea: false, tone: "" };
    }
    var status = pick(perf, "status");
    var kind = pick(perf, "action_kind", "actionKind");
    var label = String(pick(perf, "action_label", "actionLabel") || "").trim();
    var target = pick(perf, "action_target", "actionTarget");
    var isRelayed = Boolean(pick(routing, "is_relayed", "isRelayed"));
    var retryCount = numVal(pick(routing, "retry_count", "retryCount"), 0);
    if (activity === "tool") {
      return { text: octopusJoinDetail(label || petCaption("toolFallback", "octopusToolFallback"), target), sub: badge, idea: false, tone: "" };
    }
    if (activity === "reply") {
      if (pet.replyText) return { text: pet.replyText, sub: badge, idea: false, tone: "" };
      var replyLabel = label && label !== tHud("replying") && label !== "生成回复" && label !== "Replying"
        ? octopusJoinDetail(label, target) : petCaption("replying", "octopusReplying");
      return { text: replyLabel, sub: badge, idea: false, tone: "" };
    }
    if (kind === "compression_task") return { text: petCaption("compacting", "octopusCompacting"), sub: badge, idea: false, tone: "" };
    if (status === "retrying" || kind === "retrying") {
      var retryText = isRelayed || retryCount > 0 ? petCaption("switching", "octopusSwitching") : petCaption("retrying", "octopusRetrying");
      return { text: retryText, sub: badge, idea: false, tone: "warn" };
    }
    if (kind === "waiting") {
      return { text: petCaption("waiting", "octopusWaiting"), sub: badge, idea: false, tone: "" };
    }
    if (kind === "dispatching" && isRelayed && retryCount > 0) {
      return { text: petCaption("switched", "octopusSwitched"), sub: badge, idea: false, tone: "warn" };
    }
    return { text: octopusJoinDetail(label || petCaption("working", "octopusWorking"), target), sub: badge, idea: false, tone: "" };
  }

  function renderOctopusSquad(pet, subs) {
    var allowed = !pet.slot || pet.slot.subagent_squad !== false;
    var visible = allowed ? Math.min(20, Math.max(0, subs.count)) : 0;
    while (pet.squad.children.length > visible) pet.squad.removeChild(pet.squad.children[pet.squad.children.length - 1]);
    while (pet.squad.children.length < visible) pet.squad.appendChild(el("span", "agy-studio-octo-mini"));
    setClassFlag(pet.squad, "is-crowd", visible >= 5);
    var subSkins = Array.isArray(pet.subSkins) ? pet.subSkins : [];
    for (var i = 0; i < visible; i++) {
      var node = pet.squad.children[i];
      var item = subs.items[i];
      setClassFlag(node, "is-thinking", isSubagentThinking(item));
      setClassFlag(node, "is-tool", isSubagentTool(item));
      var subSkin = subSkins.length > 0 ? subSkins[i % subSkins.length] : null;
      var wantKey = subSkin ? subSkin.key : "";
      if (node.__subSkinKey !== wantKey) {
        node.__subSkinKey = wantKey;
        if (subSkin) {
          node.style.setProperty("--octo-sheet", 'url("' + subSkin.sprite + '")');
          node.style.setProperty("--octo-rows", String(subSkin.totalRows));
          node.style.setProperty("--octo-offset", String(subSkin.offset));
          node.setAttribute("data-sub-stage", subSkin.stageId);
        } else {
          node.style.removeProperty("--octo-sheet");
          node.style.removeProperty("--octo-rows");
          node.style.removeProperty("--octo-offset");
          node.removeAttribute("data-sub-stage");
        }
      }
    }
  }

  function applyOctopusCaption(pet, perf, routing, subs) {
    var cap = octopusCaptionState(pet, perf, routing, subs);
    setTextIfChanged(pet.captionText, cap.text);
    setTextIfChanged(pet.captionSub, cap.sub);
    pet.captionSub.hidden = !cap.sub;
    pet.caption.hidden = !cap.text && !cap.sub;
    setClassFlag(pet.lane, "is-idea", cap.idea);
    setClassFlag(pet.lane, "is-warn", cap.tone === "warn");
    setClassFlag(pet.lane, "is-danger", cap.tone === "danger");
    renderOctopusSquad(pet, subs);
  }

  var OCTOPUS_LEG_DURATION = 10400;

  // 状态切换与折返时的轻量物理弹性过渡（通过 CSS class 触发，不占用 Web Animations 句柄，且减少动态效果时由 CSS 自动关闭）。
  function triggerOctopusTransition(pet, kind) {
    if (!pet || !pet.body) return;
    if (state.reduceMotion || Boolean(pet.motion && pet.motion.matches) || pet.lane.hidden) return;
    clearTimeout(pet.transTimer);
    pet.transTimer = null;
    pet.body.removeAttribute("data-trans");
    // 下一帧写入 data-trans 以稳定重触发同类型 CSS 弹性过渡，零布局同步回流。
    var apply = function () {
      if (state.octopus !== pet) return;
      pet.body.setAttribute("data-trans", kind);
      pet.transTimer = setTimeout(function () {
        pet.transTimer = null;
        if (state.octopus === pet && pet.body) pet.body.removeAttribute("data-trans");
      }, 300);
    };
    if (typeof window.requestAnimationFrame === "function") {
      window.requestAnimationFrame(apply);
    } else {
      apply();
    }
  }

  function saveOctopusProgress(pet) {
    if (!pet) return;
    var right = Boolean(pet.right);
    var time = 0;
    if (pet.trip) {
      var cur = Number(pet.trip.currentTime);
      if (Number.isFinite(cur) && cur >= 0) {
        if (cur >= OCTOPUS_LEG_DURATION) {
          right = !right;
          time = 0;
        } else {
          time = cur;
        }
      }
    } else if (pet.pendingTime > 0) {
      time = pet.pendingTime;
    } else if (state.octopusProgress && typeof state.octopusProgress.time === "number") {
      right = Boolean(state.octopusProgress.right);
      time = state.octopusProgress.time;
    }
    state.octopusProgress = { right: right, time: time };
  }

  function removeOctopus(clearProgress) {
    var pet = state.octopus;
    if (clearProgress) {
      state.octopusProgress = null;
    } else if (pet) {
      saveOctopusProgress(pet);
    }
    if (!pet) return;
    state.octopus = null;
    clearTimeout(pet.typingTimer);
    clearTimeout(pet.ideaTimer);
    clearTimeout(pet.alertTimer);
    clearTimeout(pet.stageUpTimer);
    clearTimeout(pet.transTimer);
    clearTimeout(pet.poseTimer);
    clearInterval(pet.thinkTimer);
    if (pet.controls) pet.controls.disconnect();
    if (pet.trip) pet.trip.cancel();
    if (pet.resize) pet.resize.disconnect();
    if (pet.motion && pet.motion.removeEventListener) pet.motion.removeEventListener("change", syncOctopus);
    window.removeEventListener("resize", positionOctopus);
    document.removeEventListener("scroll", positionOctopus, true);
    if (pet.lane.parentNode) pet.lane.parentNode.removeChild(pet.lane);
  }

  // 切换会话时仅清空上个会话的动作、气泡、计时器与子代理，保留当前巡游位置与朝向并原地休眠。
  function resetOctopusForConversation() {
    var pet = state.octopus;
    if (!pet) return;
    clearTimeout(pet.typingTimer);
    pet.typingTimer = null;
    clearTimeout(pet.ideaTimer);
    pet.ideaTimer = null;
    pet.ideaPending = false;
    clearTimeout(pet.alertTimer);
    pet.alertTimer = null;
    pet.alertKeys = null;
    clearTimeout(pet.stageUpTimer);
    pet.stageUpTimer = null;
    clearTimeout(pet.poseTimer);
    pet.poseTimer = null;
    pet.pendingPose = null;
    pet.lastStageIndex = -1;
    pet.lastStageConv = "";
    clearInterval(pet.thinkTimer);
    pet.thinkTimer = null;
    pet.thinkStartAt = 0;
    pet.activity = "";
    pet.waitingPace = false;
    pet.subThinking = false;
    pet.replyRate = 1.45;
    pet.replyTurbo = false;
    pet.replyText = "";
    pet.lane.setAttribute("data-result", "");
    var theme = state.topEl && state.topEl.getAttribute("data-theme");
    if (theme) applyPetSkin(pet, theme, null);
    applyOctopusCaption(pet, null, null, { count: 0, items: [], allThinking: false });
    paintOctopus(pet);
  }

  function suspendOctopus() {
    var pet = state.octopus;
    if (!pet || pet.lane.hidden) return;
    pet.lane.hidden = true;
    pet.lastBox = null;
    if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
  }

  function observeOctopusAnchors(pet, card, top) {
    if (pet.resize) {
      pet.resize.disconnect();
      pet.resize = null;
    }
    pet.observed = [];
    if (typeof ResizeObserver === "function") {
      pet.resize = new ResizeObserver(positionOctopus);
      var watch = function (node) {
        if (!node || pet.observed.indexOf(node) >= 0) return;
        pet.observed.push(node);
        pet.resize.observe(node);
      };
      watch(card);
      watch(top);
      // 监听从输入卡片到 body 的祖先分栏容器：居中输入框水平平移时自身宽高不变，
      // 必须靠外层分栏宽度变化在当帧 Paint 前同步触发对齐，避免拖边框时精灵滞后闪动。
      var anc = card && card.parentElement;
      for (var depth = 0; anc && depth < 16 && anc !== document.documentElement; depth++, anc = anc.parentElement) {
        watch(anc);
        if (anc === document.body) break;
      }
      if (top && top.parentElement) watch(top.parentElement);
    }
    if (pet.controls) {
      pet.controls.disconnect();
      pet.controls = null;
    }
    // 宿主可能复用同一个发送按钮，只改属性。只在章鱼挂载时跟踪输入区控件。
    if (typeof MutationObserver === "function") {
      pet.controls = new MutationObserver(function (changes) {
        if (pet !== state.octopus) return;
        if (changes.some(function (change) {
          var node = change.target;
          return !state.hudEl.contains(node) && !pet.top.contains(node) && !node.closest('[contenteditable="true"], textarea');
        })) checkHostRunning(state.observedFooter, state.lastConversationId);
      });
      pet.controls.observe(card, {
        subtree: true, childList: true, attributes: true,
        attributeFilter: ["aria-label", "title", "data-testid", "data-tooltip-id", "disabled", "hidden", "class", "style"]
      });
    }
  }

  // 宿主切分屏/打开 Diff 面板重建输入区容器时，原地重绑观察器并保留巡游动画进度与方向。
  function rebindOctopus(pet, card, top) {
    pet.card = card;
    pet.top = top;
    pet.shell = null;
    pet.lastBox = null;
    observeOctopusAnchors(pet, card, top);
    positionOctopus();
  }

  // 输入卡片外层可能裁剪子元素，复用 HUD 浮层方式，跟随真实顶栏而非窗口底边。
  function positionOctopus(event) {
    var pet = state.octopus;
    if (!pet) return;
    // 滚动消息流、代码块或侧栏不移动输入框，跳过无关重算并保持精灵可见。
    var scroller = event && event.type === "scroll" && event.target;
    if (scroller && scroller !== document && scroller !== window && typeof scroller.contains === "function" && !scroller.contains(pet.card)) {
      return;
    }
    var top = state.topEl;
    if (!pet.card.isConnected || !top || !top.isConnected) {
      suspendOctopus();
      scheduleMount();
      return;
    }
    var anchor = resolveOctopusAnchor(pet, top);
    if (!anchor) return suspendOctopus();
    if (anchor.shell && anchor.shell !== pet.shell && pet.resize) {
      pet.shell = anchor.shell;
      if (!pet.observed || pet.observed.indexOf(anchor.shell) < 0) {
        if (!pet.observed) pet.observed = [];
        pet.observed.push(anchor.shell);
        pet.resize.observe(anchor.shell);
      }
    }
    var left = Math.max(0, Math.round(anchor.left * 2) / 2);
    var clippedLeft = Math.max(0, -anchor.left);
    var maxW = Math.max(0, (window.innerWidth || Infinity) - left);
    var width = Math.max(0, Math.min(maxW, Math.round((anchor.width - clippedLeft) * 2) / 2));
    var y = Math.round(anchor.top * 2) / 2 - (anchor.shell ? 1 : 4);
    var lane = pet.lane;
    var narrow = pet.isNarrow ? width < 436 : width <= 420;
    pet.isNarrow = narrow;
    setClassFlag(lane, "is-narrow", narrow);
    var effSizes = resolveEffectivePetSizes(pet.slot, pet.stage);
    var petSize = narrow ? (pet.effNarrowSize || effSizes.effNarrow) : (pet.effDisplaySize || effSizes.effDisplay);
    var laneHeight = Math.max(68, petSize + 24);
    var hidden = Boolean(width < 144 || y < laneHeight || y >= (window.innerHeight || Infinity) || anchor.height <= 0);
    var topPx = y - laneHeight;
    var prev = pet.lastBox;
    var visChanged = !prev || prev.hidden !== hidden || Boolean(lane.hidden) !== hidden;
    if (visChanged) lane.hidden = hidden;
    if (!hidden) {
      if (!prev || prev.hidden || prev.left !== left) lane.style.left = left + "px";
      if (!prev || prev.hidden || prev.width !== width) {
        lane.style.width = width + "px";
        if (typeof lane.style.setProperty === "function") lane.style.setProperty("--octo-lane-w", width + "px");
      }
      if (!prev || prev.hidden || prev.height !== laneHeight) lane.style.height = laneHeight + "px";
      if (!prev || prev.hidden || prev.top !== topPx) lane.style.top = topPx + "px";
    }
    var widthChanged = Boolean(prev && !prev.hidden && !hidden && prev.width !== width);
    pet.lastBox = { hidden: hidden, left: left, top: topPx, width: width, height: laneHeight };
    if (widthChanged && pet.trip && pet.trip.playState === "paused") {
      var curTime = Number(pet.trip.currentTime);
      if (Number.isFinite(curTime) && curTime >= 0) {
        try { pet.trip.currentTime = curTime; } catch (_) {}
      }
    }
    if (visChanged) paintOctopus(pet);
  }

  function mountOctopus(card) {
    var lane = el("div", "agy-studio-octo");
    lane.setAttribute("aria-hidden", "true");
    lane.setAttribute("data-studio-hud-portal", "1");
    var track = el("div", "agy-studio-octo-track");
    var body = el("div", "agy-studio-octo-body");
    body.appendChild(el("span", "agy-studio-octo-sprite"));
    var squad = body.appendChild(el("span", "agy-studio-octo-squad"));
    body.appendChild(el("span", "agy-studio-octo-signal"));
    var caption = body.appendChild(el("span", "agy-studio-octo-caption"));
    caption.hidden = true;
    var captionText = caption.appendChild(el("span", "agy-studio-octo-caption-text"));
    var captionSub = caption.appendChild(el("span", "agy-studio-octo-caption-sub"));
    track.appendChild(body);
    lane.appendChild(track);
    var saved = state.octopusProgress;
    var pet = state.octopus = {
      lane: lane, track: track, body: body, card: card, top: state.topEl, squad: squad,
      caption: caption, captionText: captionText, captionSub: captionSub, activity: "",
      right: saved ? Boolean(saved.right) : true,
      pendingTime: saved && saved.time > 0 ? saved.time : 0,
      motion: typeof window.matchMedia === "function" ? window.matchMedia("(prefers-reduced-motion: reduce)") : null
    };
    state.octopusProgress = null;
    lane.setAttribute("data-direction", pet.right ? "right" : "left");
    document.body.appendChild(lane);
    if (pet.motion && pet.motion.addEventListener) pet.motion.addEventListener("change", syncOctopus);
    observeOctopusAnchors(pet, card, state.topEl);
    window.addEventListener("resize", positionOctopus);
    document.addEventListener("scroll", positionOctopus, true);
    positionOctopus();
    return pet;
  }

  // 轨道宽度扣掉一个精灵，百分比位移可在窗口缩放时保留行程。每段仅在折返时执行 JS。
  function startOctopusLeg(pet, initialTime) {
    var end = pet.right ? "translateX(100%)" : "translateX(0%)";
    var start = pet.right ? "translateX(0%)" : "translateX(100%)";
    pet.lane.setAttribute("data-direction", pet.right ? "right" : "left");
    pet.trip = pet.track.animate([{ transform: start }, { transform: end }], {
      duration: OCTOPUS_LEG_DURATION, fill: "both", easing: "cubic-bezier(.31,.17,.69,.83)"
    });
    if (initialTime > 0 && initialTime < OCTOPUS_LEG_DURATION) {
      try { pet.trip.currentTime = initialTime; } catch (_) {}
    }
    pet.pendingTime = 0;
    pet.rate = 1;
    pet.trip.onfinish = function () {
      if (pet !== state.octopus || pet.trip !== this) return;
      pet.trip.cancel();
      pet.right = !pet.right;
      startOctopusLeg(pet, 0);
      triggerOctopusTransition(pet, "turn");
      paintOctopus(pet);
    };
  }

  function isPetPoseStationary(pet, pose) {
    var list = (pet && pet.stage && Array.isArray(pet.stage.stationary_poses))
      ? pet.stage.stationary_poses
      : (pet && pet.slot && pet.slot.stationary_poses);
    if (!Array.isArray(list) || list.length === 0) return false;
    if (pose === "subagent" && pet.subThinking) return list.indexOf("think") >= 0;
    return list.indexOf(pose) >= 0;
  }

  function isPetSteadyPace(pet) {
    return Boolean(pet && pet.slot && pet.slot.pace_mode === "steady");
  }

  function petCustomNormalSpeed(pet) {
    var raw = pet && pet.slot && typeof pet.slot.normal_speed === "number" ? pet.slot.normal_speed : 0;
    if (!Number.isFinite(raw) || raw <= 0) return 0;
    return Number(Math.max(0.25, Math.min(1.5, raw)).toFixed(2));
  }

  function petPoseDebounceMs(pet) {
    var ms = pet && pet.slot && typeof pet.slot.pose_debounce_ms === "number" ? pet.slot.pose_debounce_ms : 0;
    return ms > 0 ? Math.min(2000, Math.round(ms)) : 0;
  }

  function clearPendingPose(pet) {
    if (!pet) return;
    clearTimeout(pet.poseTimer);
    pet.poseTimer = null;
    pet.pendingPose = null;
  }

  function scheduleOctopusActivityChange(pet, activity, subThinking, isThinking, perf) {
    var debounceMs = petPoseDebounceMs(pet);
    if (debounceMs <= 0 || !pet.activity || !activity || activity === "wait") {
      clearPendingPose(pet);
      applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf);
      return;
    }
    var nextKey = activity + "|" + (subThinking ? "1" : "0");
    if (pet.pendingPose && pet.pendingPose.key === nextKey) return;
    clearPendingPose(pet);
    pet.pendingPose = { key: nextKey, activity: activity, subThinking: subThinking, isThinking: isThinking };
    pet.poseTimer = setTimeout(function () {
      if (state.octopus !== pet) return;
      var pending = pet.pendingPose;
      clearPendingPose(pet);
      if (!pending) return;
      if (pet.activity !== pending.activity || Boolean(pet.subThinking) !== pending.subThinking) {
        var curEmpty = pick(state.metrics, "source_kind", "sourceKind") === "empty";
        var curPerf = curEmpty ? null : pick(state.metrics, "performance", "metrics");
        applyOctopusActivityChange(pet, pending.activity, pending.subThinking, pending.isThinking, curPerf);
        syncOctopus();
      }
    }, debounceMs);
  }

  function paintOctopus(pet) {
    var reduced = state.reduceMotion || Boolean(pet.motion && pet.motion.matches);
    var pose = pet.activity || (pet.typingTimer ? "typing" : "sleep");
    var stationary = !reduced && Boolean(pet.activity) && isPetPoseStationary(pet, pose);
    var steadyPace = isPetSteadyPace(pet);
    if (reduced) {
      if (pet.trip) pet.trip.cancel();
      pet.trip = null;
      pet.pendingTime = 0;
      state.octopusProgress = null;
      pet.right = true;
      pet.lane.setAttribute("data-direction", "left");
    } else if (!pet.activity || pose === "wait" || stationary || pet.lane.hidden) {
      if (!pet.trip && pet.pendingTime > 0 && !pet.lane.hidden && typeof pet.track.animate === "function") {
        startOctopusLeg(pet, pet.pendingTime);
      }
      if (pet.trip && pet.trip.playState === "running") pet.trip.pause();
    } else if (typeof pet.track.animate === "function") {
      if (!pet.trip) startOctopusLeg(pet, pet.pendingTime);
      var slow = pose === "think" || (pose === "subagent" && pet.subThinking);
      var customNormal = petCustomNormalSpeed(pet);
      var steadyNormal = customNormal || 0.65;
      var baseRate = slow ? 0.4 : steadyPace ? steadyNormal : pose === "reply" ? (pet.replyRate || 1.45) : (pose === "walk" && pet.waitingPace) ? 0.8 : (customNormal || 1.1);
      var speedScale = state.petSpeedScale >= 50 && state.petSpeedScale <= 200 ? state.petSpeedScale / 100 : 1;
      var rate = Number((baseRate * speedScale).toFixed(3));
      if (pet.rate !== rate) {
        pet.trip.updatePlaybackRate(rate);
        pet.rate = rate;
      }
      if (pet.trip.playState === "paused") pet.trip.play();
    }
    setClassFlag(pet.lane, "is-still", reduced);
    setClassFlag(pet.lane, "is-stationary", stationary);
    setClassFlag(pet.lane, "is-sub-think", pose === "subagent" && Boolean(pet.subThinking));
    setClassFlag(pet.lane, "is-turbo", !steadyPace && pose === "reply" && Boolean(pet.replyTurbo));
    var prevPose = pet.lane.getAttribute("data-pose");
    if (prevPose !== pose) {
      pet.lane.setAttribute("data-pose", pose);
      if (prevPose && !reduced) {
        var transKind = prevPose === "sleep" ? "wake"
          : pose === "sleep" ? "sleep"
          : pose === "wait" ? "wait"
          : (!steadyPace && pose === "reply" && pet.replyTurbo) ? "boost"
          : "shift";
        triggerOctopusTransition(pet, transKind);
      }
    }
  }

  function octopusInput(target) {
    var pet = state.octopus;
    if (pet.activity || !pet.card.contains(target)) return;
    var input = findComposerInput(state.observedFooter);
    if (!input || !input.contains(target)) return;
    var wasTyping = Boolean(pet.typingTimer);
    clearTimeout(pet.typingTimer);
    pet.typingTimer = hasComposerInputText(input) ? setTimeout(function () {
      pet.typingTimer = null;
      if (state.octopus === pet) syncOctopus();
    }, 1350) : null;
    if (wasTyping !== Boolean(pet.typingTimer)) syncOctopus();
  }

  function octopusActivity(perf, running, subCount) {
    var status = pick(perf, "status");
    if (status === "streaming") {
      var kind = pick(perf, "action_kind", "actionKind");
      var label = String(pick(perf, "action_label", "actionLabel") || "").trim();
      if (label === "等待确认" || label === "Wait Confirm") return "wait";
      if (kind === "thinking") return "think";
      if (kind === "tool_call" || kind === "local_tool" || kind === "background_task") return "tool";
      if (kind === "responding" || (!kind && pick(perf, "output_tokens", "outputTokens") > 0)) return "reply";
      return "walk";
    }
    if (status === "retrying") return "walk";
    if (subCount > 0) return "subagent";
    return running ? "walk" : "";
  }

  // 仅统计真实进入思考阶段的耗时：优先使用后端上报的 action_started_at_ms，避免把等待响应/重试时间算进深度思考。
  function octopusReportedThinkMs(perf) {
    if (pick(perf, "status") !== "streaming") return 0;
    var actionStart = numVal(pick(perf, "action_started_at_ms", "actionStartedAtMs"), 0);
    if (actionStart > 0) return Math.max(0, Date.now() - actionStart);
    return Math.max(0, numVal(pick(perf, "duration_ms", "durationMs"), 0));
  }

  function octopusThinkingElapsedSec(pet, perf) {
    var reportedMs = octopusReportedThinkMs(perf);
    var localMs = pet.thinkStartAt ? Math.max(0, Date.now() - pet.thinkStartAt) : 0;
    var hasActionStart = numVal(pick(perf, "action_started_at_ms", "actionStartedAtMs"), 0) > 0;
    var elapsedMs = hasActionStart ? reportedMs : Math.max(reportedMs, localMs);
    return Math.floor(elapsedMs / 1000);
  }

  function applyOctopusActivityChange(pet, activity, subThinking, isThinking, perf) {
    var prevActivity = pet.activity;
    clearTimeout(pet.typingTimer);
    pet.typingTimer = null;
    var status = pick(perf, "status");
    if (activity) {
      clearTimeout(pet.alertTimer);
      pet.alertTimer = null;
      pet.alertKeys = null;
    }
    // 长思考满 15 秒自动过渡为“深度思考 · Ns”，离开思考立即停表。
    clearInterval(pet.thinkTimer);
    pet.thinkTimer = null;
    if (activity === "think") {
      pet.thinkStartAt = Date.now() - octopusReportedThinkMs(perf);
      pet.thinkTimer = setInterval(function () {
        if (state.octopus === pet && pet.activity === "think") syncOctopus();
      }, 1000);
    } else {
      pet.thinkStartAt = 0;
    }
    // 思考与下一次工具调用之间可能短暂只有宿主运行信号。等实际动作到达再提示。
    if (!activity || isThinking || activity === "wait" || TOP_ALERT_KEYS[status]) {
      clearTimeout(pet.ideaTimer);
      pet.ideaTimer = null;
      pet.ideaPending = isThinking;
    } else if (pet.ideaPending && (activity === "tool" || activity === "reply" || activity === "subagent")) {
      pet.ideaPending = false;
      pet.ideaTimer = setTimeout(function () {
        pet.ideaTimer = null;
        if (state.octopus === pet) syncOctopus();
      }, 1250);
    }
    var result = "";
    if (!activity && status === "ok") result = "done";
    if (!activity && TOP_ALERT_KEYS[status] && status !== "canceled") {
      result = "error";
      if (prevActivity && OCTOPUS_ERROR_KEYS[status]) {
        pet.alertKeys = OCTOPUS_ERROR_KEYS[status];
        clearTimeout(pet.alertTimer);
        pet.alertTimer = setTimeout(function () {
          pet.alertTimer = null;
          pet.alertKeys = null;
          if (state.octopus === pet) syncOctopus();
        }, 4500);
      }
    }
    pet.lane.setAttribute("data-result", result);
    pet.activity = activity;
    pet.subThinking = subThinking;
  }

  function syncOctopus() {
    var top = state.topEl;
    var theme = top && top.getAttribute("data-theme");
    if (!state.octopusMode || (state.octopusMode !== "both" && state.octopusMode !== theme) ||
        state.unmounted || document.hidden || state.topCollapsed || !top || !top.isConnected || !document.body) {
      removeOctopus(!state.octopusMode || state.unmounted);
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.isConnected) return removeOctopus();
    var pet = state.octopus;
    if (pet && !pet.lane.isConnected) {
      removeOctopus();
      pet = null;
    }
    if (pet && (pet.card !== card || pet.top !== top)) {
      rebindOctopus(pet, card, top);
    } else if (pet && pet.lane.hidden) {
      positionOctopus();
    }
    pet = state.octopus || mountOctopus(card);
    if (pet.lane.getAttribute("data-theme") !== theme) pet.lane.setAttribute("data-theme", theme);
    var prevSkin = pet.skinKey;
    applyPetSkin(pet, theme, state.metrics);
    if (prevSkin !== pet.skinKey && !pet.lane.hidden) positionOctopus();
    var isEmpty = pick(state.metrics, "source_kind", "sourceKind") === "empty";
    var perf = isEmpty ? null : pick(state.metrics, "performance", "metrics");
    var routing = isEmpty ? null : pick(state.metrics, "routing");
    var subs = isEmpty ? { count: 0, items: [], allThinking: false } : octopusActiveSubagents(state.metrics);
    // 顶栏已汇总当前会话的网关、宿主和活跃子代理。结果提示与休眠同时显示。
    var activity = octopusActivity(perf, state.lastHostRunning || top.classList.contains("is-streaming"), subs.count);
    var subThinking = activity === "subagent" && subs.allThinking;
    var isThinking = activity === "think" || subThinking;
    var actionKind = String(pick(perf, "action_kind", "actionKind") || "").trim().toLowerCase();
    pet.waitingPace = activity === "walk" && actionKind === "waiting";
    var reply = activity === "reply" ? octopusReplyProfile(perf) : { rate: 1.45, turbo: false, text: "" };
    pet.replyRate = reply.rate;
    pet.replyTurbo = reply.turbo;
    pet.replyText = reply.text;
    if (pet.activity !== activity || Boolean(pet.subThinking) !== subThinking) {
      scheduleOctopusActivityChange(pet, activity, subThinking, isThinking, perf);
    } else {
      clearPendingPose(pet);
    }
    applyOctopusCaption(pet, perf, routing, subs);
    paintOctopus(pet);
  }

  function isTopBarPopover(pop) {
    var els = state.els;
    if (!pop || !els) return false;
    if (pop === els.perfPop || pop === els.subagentPop) return true;
    return pop === els.quotaPop && pop.getAttribute("data-sb-anchor") !== "1";
  }

  function restoreTopPopoverHome(pop) {
    if (!pop || !pop.classList.contains("is-top-portal")) return;
    pop.classList.remove("is-top-portal");
    if (typeof pop.removeAttribute === "function") pop.removeAttribute("data-studio-hud-portal");
    pop.style.width = "";
    pop.style.left = "";
    pop.style.right = "";
    pop.style.bottom = "";
    pop.style.maxHeight = "";
    if (state.els && state.els.topInner && pop.parentNode !== state.els.topInner) {
      state.els.topInner.appendChild(pop);
    }
  }

  // 打开顶栏浮层时提升至 document.body 根层级，确保在任何宿主堆叠上下文下都稳定遮盖精灵（z-index: 32）。
  function portalTopPopover(pop) {
    var els = state.els;
    if (!els || !els.topInner || !isTopBarPopover(pop)) return false;
    var innerRect = typeof els.topInner.getBoundingClientRect === "function" ? els.topInner.getBoundingClientRect() : null;
    if (!innerRect || !(innerRect.width > 0) || !(innerRect.top > 0) || !document.body) return false;
    var vw = window.innerWidth || document.documentElement.clientWidth || 800;
    var vh = window.innerHeight || document.documentElement.clientHeight || 700;
    var innerRight = typeof innerRect.right === "number" ? innerRect.right : (innerRect.left + innerRect.width);
    var cap = pop === els.subagentPop ? 440 : (pop === els.quotaPop ? 344 : 340);
    var width = Math.min(innerRect.width, cap, vw - 16);
    var rawLeft = innerRect.left;
    if (pop === els.quotaPop && els.quotaTrigger && typeof els.quotaTrigger.getBoundingClientRect === "function") {
      var qRect = els.quotaTrigger.getBoundingClientRect();
      if (qRect && qRect.width > 0) {
        var qRight = typeof qRect.right === "number" ? qRect.right : (qRect.left + qRect.width);
        rawLeft = qRight - width;
      }
    } else if (pop === els.subagentPop) {
      var sRect = els.subagentTrigger && typeof els.subagentTrigger.getBoundingClientRect === "function" ? els.subagentTrigger.getBoundingClientRect() : null;
      var anchorRight = (sRect && sRect.width > 0) ? (typeof sRect.right === "number" ? sRect.right : sRect.left + sRect.width) : innerRight;
      rawLeft = anchorRight - width;
    }
    var minLeft = Math.max(8, innerRect.left);
    var maxLeft = Math.max(minLeft, Math.min(innerRight - width, vw - width - 8));
    var left = Math.round(Math.max(8, Math.min(Math.max(minLeft, rawLeft), maxLeft)));
    var bottom = Math.max(8, Math.round(vh - innerRect.top + 7));
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.classList.add("is-top-portal");
    pop.style.width = Math.round(width) + "px";
    pop.style.left = left + "px";
    pop.style.right = "auto";
    pop.style.bottom = bottom + "px";
    pop.style.maxHeight = Math.max(0, Math.floor(innerRect.top - 16)) + "px";
    if (typeof syncPortalTheme === "function") syncPortalTheme(pop);
    return true;
  }

  function repositionTopPopover(pop) {
    if (!pop || !pop.classList.contains("is-open") || !isTopBarPopover(pop)) return;
    if (!portalTopPopover(pop)) fitTopPopover(pop);
  }

  function setHudPopoverOpen(pop, open) {
    if (!pop || pop.classList.contains("is-open") === open) return;
    if (open) {
      if (isTopBarPopover(pop)) {
        if (!portalTopPopover(pop)) fitTopPopover(pop);
      } else {
        fitTopPopover(pop);
      }
      setClassFlag(pop, "is-open", true);
      state.openHudPopover = pop;
      return;
    }
    setClassFlag(pop, "is-open", false);
    restoreTopPopoverHome(pop);
    if (state.openHudPopover === pop) state.openHudPopover = null;
  }

  function fitTopPopover(pop) {
    var inner = state.els && state.els.topInner;
    if (!pop || !inner || pop.parentNode !== inner) return;
    var rect = inner.getBoundingClientRect();
    pop.style.maxHeight = Math.max(0, Math.floor(rect.top - 16)) + "px";
  }

  function adjustPopoverAlign(triggerEl, popEl, minWidthPx) {
    try {
      var rect = triggerEl.getBoundingClientRect();
      var vw = window.innerWidth || document.documentElement.clientWidth || 800;
      var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
        (typeof triggerEl.closest === "function" ? triggerEl.closest(COMPOSER_CARD_SELECTOR) : null);
      var cardRect = cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
      var boundLeft = (cardRect && cardRect.width > 0) ? Math.max(0, cardRect.left + 6) : 8;
      var boundRight = (cardRect && cardRect.width > 0) ? Math.min(vw - 8, cardRect.right - 6) : (vw - 8);
      var maxAllowedWidth = Math.max(220, Math.floor(boundRight - boundLeft));
      var needed = Math.min(minWidthPx || 280, maxAllowedWidth);
      popEl.style.maxWidth = needed + "px";

      var spaceRight = boundRight - rect.left;
      var spaceLeft = rect.right - boundLeft;
      if (spaceRight < needed && spaceLeft >= spaceRight) {
        popEl.classList.add("align-right");
        var overflowLeft = (rect.right - needed) - boundLeft;
        if (overflowLeft < 0) {
          popEl.style.right = Math.round(overflowLeft) + "px";
          popEl.style.left = "auto";
        } else {
          popEl.style.right = "";
          popEl.style.left = "";
        }
      } else {
        popEl.classList.remove("align-right");
        var overflowRight = (rect.left + needed) - boundRight;
        if (overflowRight > 0) {
          popEl.style.left = Math.round(-overflowRight) + "px";
          popEl.style.right = "auto";
        } else {
          popEl.style.left = "";
          popEl.style.right = "";
        }
      }
    } catch (_) {
      // 忽略布局测量异常
    }
  }

  function resolveComposerTopAnchor(triggerEl) {
    var topEl = state.topEl;
    if (topEl && !topEl.classList.contains("is-empty") && !topEl.classList.contains("is-collapsed") && typeof topEl.getBoundingClientRect === "function") {
      var topRect = topEl.getBoundingClientRect();
      if (topRect && topRect.height > 0) {
        return topRect;
      }
    }
    var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
      (triggerEl && typeof triggerEl.closest === "function" ? triggerEl.closest(COMPOSER_CARD_SELECTOR) : null);
    return cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
  }

  function alignContextPopover() {
    var els = state.els;
    if (!els || !els.ctxSeg || !els.ctxPop) {
      return;
    }
    var ctxSeg = els.ctxSeg;
    var ctxPop = els.ctxPop;
    try {
      var hud = state.hudEl;
      var fixedFallback = Boolean(hud && (hud.classList.contains("is-minimal") || hud.classList.contains("is-hud-clipped") || hud.classList.contains("is-native-ctx")));
      var triggerRect = null;
      var anchorRect = null;
      if (fixedFallback) {
        var topCtxBtn = els.topCtxBtn;
        var btnRect = topCtxBtn && !topCtxBtn.classList.contains("is-hidden") && typeof topCtxBtn.getBoundingClientRect === "function" ? topCtxBtn.getBoundingClientRect() : null;
        if (btnRect && btnRect.width > 0 && btnRect.height > 0) {
          triggerRect = btnRect;
          anchorRect = btnRect;
        } else {
          anchorRect = resolveComposerTopAnchor(ctxSeg);
        }
      } else {
        var segRect = typeof ctxSeg.getBoundingClientRect === "function" ? ctxSeg.getBoundingClientRect() : null;
        if (segRect && segRect.width > 0 && segRect.height > 0 && typeof segRect.top === "number" && segRect.top > 0) {
          triggerRect = segRect;
          anchorRect = segRect;
        }
      }

      if (anchorRect && anchorRect.height > 0 && typeof anchorRect.top === "number") {
        var vw = window.innerWidth || document.documentElement.clientWidth || 800;
        var vh = window.innerHeight || document.documentElement.clientHeight || 700;
        var cardEl = (state.observedFooter && findComposerCard(state.observedFooter)) ||
          (typeof ctxSeg.closest === "function" ? ctxSeg.closest(COMPOSER_CARD_SELECTOR) : null);
        var cardRect = cardEl && typeof cardEl.getBoundingClientRect === "function" ? cardEl.getBoundingClientRect() : null;
        var boundLeft = (cardRect && cardRect.width > 0 && typeof cardRect.left === "number") ? Math.max(8, cardRect.left + 6) : 8;
        var boundRight = (cardRect && cardRect.width > 0 && typeof cardRect.left === "number") ? Math.min(vw - 8, (typeof cardRect.right === "number" ? cardRect.right : cardRect.left + cardRect.width) - 6) : (vw - 8);
        var maxW = Math.max(240, Math.floor(boundRight - boundLeft));
        var width = Math.min(336, maxW, vw - 16);
        var rawLeft;
        if (triggerRect) {
          var trigRight = typeof triggerRect.right === "number" ? triggerRect.right : (triggerRect.left + triggerRect.width);
          rawLeft = Math.round(trigRight - width);
          if (rawLeft < boundLeft) {
            rawLeft = Math.round(triggerRect.left);
          }
        } else {
          rawLeft = Math.round(anchorRect.left + (anchorRect.width - width) / 2);
        }
        var minLeft = Math.min(boundLeft, vw - width - 8);
        var maxLeft = Math.max(8, Math.min(boundRight - width, vw - width - 8));
        var left = Math.max(8, Math.min(Math.max(minLeft, rawLeft), maxLeft));
        var bottom = Math.max(8, Math.round(vh - anchorRect.top + 8));
        syncPortalTheme(ctxPop);
        if (document.body && ctxPop.parentNode !== document.body) {
          document.body.appendChild(ctxPop);
        }
        ctxPop.setAttribute("data-studio-hud-portal", "1");
        ctxPop.classList.add("is-fixed-anchor");
        ctxPop.style.left = "";
        ctxPop.style.right = "";
        ctxPop.style.maxWidth = "";
        ctxPop.style.setProperty("--hud-ctx-fixed-left", left + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-bottom", bottom + "px");
        ctxPop.style.setProperty("--hud-ctx-fixed-w", width + "px");
        return;
      }
      restoreContextPopoverHome();
      adjustPopoverAlign(ctxSeg, ctxPop, 336);
    } catch (_) {
      // 忽略布局测量异常
    }
  }

  function ensureStyles() {
    if (document.getElementById(STYLE_ID) || state.styleSheet) {
      return;
    }
    try {
      var styleEl = document.createElement("style");
      styleEl.id = STYLE_ID;
      styleEl.textContent = CSS_TEXT;
      (document.head || document.documentElement).appendChild(styleEl);
      return;
    } catch (_) {
      // 若页面开启了极端严格 CSP 拦截 style.textContent，回退使用 Constructable Stylesheets
    }
    try {
      if (typeof CSSStyleSheet === "function" && Array.isArray(document.adoptedStyleSheets)) {
        var sheet = new CSSStyleSheet();
        sheet.replaceSync(CSS_TEXT);
        document.adoptedStyleSheets = document.adoptedStyleSheets.concat([sheet]);
        state.styleSheet = sheet;
      }
    } catch (_) {
      // 忽略样式回退错误
    }
  }

  function removeStyles() {
    var existing = document.getElementById(STYLE_ID);
    if (existing && existing.parentNode) {
      existing.parentNode.removeChild(existing);
    }
    if (state.styleSheet && Array.isArray(document.adoptedStyleSheets)) {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter(function (s) {
        return s !== state.styleSheet;
      });
      state.styleSheet = null;
    }
  }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = String(text);
    }
    return node;
  }

  function svgEl(tag, attrs) {
    var node = document.createElementNS("http://www.w3.org/2000/svg", tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function createStatBlock(labelKey) {
    var box = el("div", "agy-studio-hud-stat");
    var label = bindI18n(el("div", "agy-studio-hud-stat-label", ""), labelKey);
    var val = el("div", "agy-studio-hud-stat-val", "-");
    box.appendChild(label);
    box.appendChild(val);
    return { box: box, val: val };
  }

  function createContextRingSvg(r, svgClass) {
    var circumference = 2 * Math.PI * r;
    var ringSvg = svgEl("svg", { class: svgClass || "agy-studio-hud-ring-svg", viewBox: "0 0 16 16", "aria-hidden": "true" });
    var track = svgEl("circle", { class: "agy-studio-hud-ring-track", cx: 8, cy: 8, r: r });
    var fill = svgEl("circle", {
      class: "agy-studio-hud-ring-fill",
      cx: 8,
      cy: 8,
      r: r,
      "stroke-dasharray": circumference.toFixed(2),
      "stroke-dashoffset": circumference.toFixed(2)
    });
    ringSvg.appendChild(track);
    ringSvg.appendChild(fill);
    return { ringSvg: ringSvg, fill: fill, circumference: circumference };
  }

  function createRow(labelText, dotColor) {
    var row = el("div", "agy-studio-hud-row");
    var left = el("span", "agy-studio-hud-row-left");
    var dot = el("span", "agy-studio-hud-dot");
    dot.style.backgroundColor = dotColor || "#94a3b8";
    left.appendChild(dot);
    var label = el("span", "", labelText);
    left.appendChild(label);
    var val = el("span", "agy-studio-hud-row-val", "-");
    row.appendChild(left);
    row.appendChild(val);
    return { row: row, dot: dot, label: label, val: val };
  }

  function setRowItem(item, visible, labelText, dotColor, valText) {
    if (!item || !item.row) {
      return;
    }
    setClassFlag(item.row, "is-hidden", !visible);
    if (!visible) {
      return;
    }
    if (item.label && labelText !== undefined) {
      setTextIfChanged(item.label, labelText);
    }
    if (item.dot && dotColor && item.dot.style.backgroundColor !== dotColor) {
      item.dot.style.backgroundColor = dotColor;
    }
    if (item.val && valText !== undefined) {
      setTextIfChanged(item.val, valText);
    }
  }

  function createKVItem(labelKey, initialVal) {
    var wrap = el("span", "agy-studio-hud-kv");
    var k = bindI18n(el("span", "agy-studio-hud-k", ""), labelKey);
    var v = el("span", "agy-studio-hud-v is-muted", initialVal || "-");
    wrap.appendChild(k);
    wrap.appendChild(v);
    return { wrap: wrap, key: k, val: v };
  }

  function setKVItem(item, val, titleText, muted) {
    if (!item || !item.val) {
      return;
    }
    var text = val !== undefined && val !== null && val !== "" ? String(val) : "-";
    setTextIfChanged(item.val, text);
    setClassFlag(item.val, "is-muted", muted !== undefined ? Boolean(muted) : text === "-");
    if (titleText !== undefined) {
      item.wrap.title = titleText || "";
    }
  }

  function createFoldSummaryCard(labelKey) {
    var card = el("div", "agy-studio-hud-fold-card");
    var label = bindI18n(el("span", "agy-studio-hud-fold-card-k", ""), labelKey);
    var val = el("strong", "agy-studio-hud-fold-card-v", "-");
    card.appendChild(label);
    card.appendChild(val);
    return { row: card, val: val };
  }

  function createTraceMatrixRow(labelKey) {
    var row = el("div", "agy-studio-hud-tm-row");
    var label = bindI18n(el("span", "agy-studio-hud-tm-label", ""), labelKey);
    var turnCell = el("div", "agy-studio-hud-tm-cell");
    var turnVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var turnNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    turnCell.appendChild(turnVal);
    turnCell.appendChild(turnNote);

    var sessCell = el("div", "agy-studio-hud-tm-cell");
    var sessVal = el("span", "agy-studio-hud-tm-val is-muted", "-");
    var sessNote = el("span", "agy-studio-hud-tm-note is-hidden", "");
    sessCell.appendChild(sessVal);
    sessCell.appendChild(sessNote);

    row.appendChild(label);
    row.appendChild(turnCell);
    row.appendChild(sessCell);
    return {
      row: row,
      label: label,
      turn: { cell: turnCell, val: turnVal, note: turnNote },
      sess: { cell: sessCell, val: sessVal, note: sessNote }
    };
  }

  function createPerfStatTile(labelKey) {
    var tile = el("div", "agy-studio-hud-ps-cell");
    var label = bindI18n(el("span", "agy-studio-hud-ps-label", ""), labelKey);
    var turnVal = el("span", "agy-studio-hud-ps-val is-muted", "-");
    var avgRow = el("div", "agy-studio-hud-ps-avg");
    avgRow.appendChild(bindI18n(el("span", "", ""), "statAvg"));
    var sessVal = el("span", "agy-studio-hud-ps-avg-val is-muted", "-");
    avgRow.appendChild(sessVal);
    tile.appendChild(label);
    tile.appendChild(turnVal);
    tile.appendChild(avgRow);
    return {
      row: tile,
      label: label,
      turn: { cell: tile, val: turnVal, note: null },
      sess: { cell: avgRow, val: sessVal, note: null }
    };
  }

  function setTraceCell(cell, valText, noteText, tone, titleText) {
    if (!cell || !cell.val) {
      return;
    }
    var txt = valText !== undefined && valText !== null && valText !== "" ? String(valText) : "-";
    setTextIfChanged(cell.val, txt);
    setClassFlag(cell.val, "is-muted", txt === "-");
    setClassFlag(cell.val, "is-cache", tone === "cache" && txt !== "-");
    setClassFlag(cell.val, "is-cost", tone === "cost" && txt !== "-");
    setClassFlag(cell.val, "is-live", tone === "live" && txt !== "-");
    if (cell.note) {
      var note = noteText ? String(noteText) : "";
      setTextIfChanged(cell.note, note);
      setClassFlag(cell.note, "is-hidden", !note);
    }
    if (titleText !== undefined) {
      cell.cell.title = titleText || "";
    }
  }

  function stripModelPrefixFE(raw) {
    var s = String(raw || "").trim();
    if (!s) {
      return "";
    }
    var idx = s.lastIndexOf("/models/");
    if (idx >= 0) {
      s = s.slice(idx + 8);
    }
    return s.replace(/^(official-variant:|official-binding:|variant:|binding:|catalog:|runtime:|models\/)/, "").trim();
  }

  function restoreContextPopoverHome() {
    var els = state.els;
    if (!els || !els.ctxPop) {
      return;
    }
    var ctxPop = els.ctxPop;
    setHudPopoverOpen(ctxPop, false);
    ctxPop.classList.remove("is-fixed-anchor");
    if (typeof ctxPop.removeAttribute === "function") {
      ctxPop.removeAttribute("data-studio-hud-portal");
    }
    if (els.ctxSeg && ctxPop.parentNode !== els.ctxSeg) {
      els.ctxSeg.appendChild(ctxPop);
    }
  }

  function syncPortalTheme(portalEl) {
    var src = state.hudEl || state.topEl;
    if (!portalEl || !src) {
      return;
    }
    var theme = src.getAttribute("data-theme");
    if (theme && portalEl.getAttribute("data-theme") !== theme) {
      portalEl.setAttribute("data-theme", theme);
    }
    setClassFlag(portalEl, "has-host-surface", src.classList.contains("has-host-surface"));
    ["--hud-host-surface", "--hud-host-fg", "--hud-host-accent", "--hud-host-accent-fg"].forEach(function (name) {
      var val = src.style.getPropertyValue(name);
      if (val) {
        portalEl.style.setProperty(name, val);
      } else {
        portalEl.style.removeProperty(name);
      }
    });
  }

  function closeAllHudPopovers(exceptOwner) {
    var els = state.els;
    if (!els) {
      return;
    }
    closePoolDetails(els);
    if (typeof closeDisplaySettingsPopover === "function") closeDisplaySettingsPopover();
    if (typeof restoreQuotaPopoverIfPortaled === "function") restoreQuotaPopoverIfPortaled();
    if (els.perfPop && els.perfPop !== exceptOwner) {
      setHudPopoverOpen(els.perfPop, false);
    }
    if (els.ctxSeg && els.ctxSeg !== exceptOwner) {
      els.ctxSeg.classList.remove("is-open");
      restoreContextPopoverHome();
    }
    if (els.subagentPop && els.subagentPop !== exceptOwner) {
      setHudPopoverOpen(els.subagentPop, false);
    }
    if (els.foldPop && els.foldPop !== exceptOwner && typeof closeFoldPopover === "function") {
      closeFoldPopover();
    }
    if (state.optPresetPop && state.optPresetPop !== exceptOwner && typeof closeOptimizePresetPopover === "function") {
      closeOptimizePresetPopover();
    }
    if (els.quotaPop && els.quotaPop !== exceptOwner) {
      setHudPopoverOpen(els.quotaPop, false);
      if (els.quotaTrigger) {
        els.quotaTrigger.classList.remove("is-open");
        els.quotaTrigger.setAttribute("aria-expanded", "false");
      }
      if (typeof stopQuotaRefreshTimer === "function") {
        stopQuotaRefreshTimer();
      }
    }
  }

  function togglePopoverState(ev, popEl, ownerEl, alignFn, canOpenFn) {
    if (!ownerEl || (popEl && ev && ev.target && typeof popEl.contains === "function" && popEl.contains(ev.target))) {
      return;
    }
    if (ev) {
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
    }
    var isCtxOwner = Boolean(state.els && ownerEl === state.els.ctxSeg);
    var isQuotaOwner = Boolean(state.els && ownerEl === state.els.quotaPop);
    if (ownerEl.classList.contains("is-open") && !(isQuotaOwner && ownerEl.getAttribute("data-sb-anchor") === "1")) {
      if (isCtxOwner) ownerEl.classList.remove("is-open");
      else setHudPopoverOpen(popEl, false);
      if (isCtxOwner) {
        restoreContextPopoverHome();
      }
      if (isQuotaOwner && state.els) {
        if (typeof restoreQuotaPopoverIfPortaled === "function") restoreQuotaPopoverIfPortaled();
        if (state.els.quotaTrigger) {
          state.els.quotaTrigger.classList.remove("is-open");
          state.els.quotaTrigger.setAttribute("aria-expanded", "false");
        }
        if (typeof stopQuotaRefreshTimer === "function") {
          stopQuotaRefreshTimer();
        }
      }
      return;
    }
    if (canOpenFn && !canOpenFn()) {
      return;
    }
    closeAllHudPopovers(ownerEl);
    if (isQuotaOwner && typeof restoreQuotaPopoverIfPortaled === "function") {
      restoreQuotaPopoverIfPortaled();
    }
    if (typeof alignFn === "function") {
      alignFn();
    }
    if (isCtxOwner) ownerEl.classList.add("is-open");
    setHudPopoverOpen(popEl, true);
    if (isQuotaOwner && state.els) {
      if (state.els.quotaTrigger) {
        state.els.quotaTrigger.classList.add("is-open");
        state.els.quotaTrigger.setAttribute("aria-expanded", "true");
      }
      if (state.metrics && typeof renderQuotaPopoverContent === "function") {
        renderQuotaPopoverContent(state.els, state.metrics, state.lastQuotaState);
      }
      if (typeof ensureQuotaRefreshTimer === "function") {
        ensureQuotaRefreshTimer();
      }
    }
  }

  function bindPopoverActivation(triggerEl, handler) {
    if (!triggerEl) {
      return;
    }
    triggerEl.addEventListener("click", handler);
    triggerEl.addEventListener("keydown", function (ev) {
      if (!ev || (ev.key !== "Enter" && ev.key !== " ") || (ev.target && ev.target !== triggerEl)) {
        return;
      }
      handler(ev);
    });
  }

  function bindClickTogglePopover(triggerEl, popEl, ownerEl, alignFn, canOpenFn) {
    if (!triggerEl || !ownerEl) {
      return;
    }
    bindPopoverActivation(triggerEl, function (ev) {
      togglePopoverState(ev, popEl, ownerEl, alignFn, canOpenFn);
    });
  }

  function bindDeferredContextToggle(triggerEl) {
    bindPopoverActivation(triggerEl, function (ev) {
      var els = state.els;
      if (!els || !els.ctxSeg || !els.ctxPop) {
        return;
      }
      togglePopoverState(ev, els.ctxPop, els.ctxSeg, alignContextPopover);
    });
  }

  function applyCollapseState(collapsed) {
    var next = Boolean(collapsed);
    var changed = next !== state.topCollapsed;
    if (changed) {
      closeAllHudPopovers();
      if (next) {
        // 收起瞬间折叠耳标会落到原鼠标下方，抑制悬停弹出，直到鼠标先移出或收起动画后再主动移入。
        state.suppressFoldHover = true;
        state.collapsedAtMs = Date.now();
      } else {
        state.suppressFoldHover = false;
        if (state.els && state.els.foldBtn && typeof state.els.foldBtn.blur === "function") {
          state.els.foldBtn.blur();
        }
      }
    }
    state.topCollapsed = next;
    if (changed) syncOctopus();
    if (state.topEl) {
      setClassFlag(state.topEl, "is-collapsed", next);
      if (state.els && state.els.topInner) state.els.topInner.inert = next;
    }
    if (state.hudEl) {
      setClassFlag(state.hudEl, "is-collapsed", next);
    }
    if (state.els && state.els.foldBtn) {
      setClassFlag(state.els.foldBtn, "is-expanded", !next);
      state.els.foldBtn.setAttribute("aria-expanded", next ? "false" : "true");
      state.els.foldBtn.title = tHud(next ? "foldExpandTitle" : "foldCollapseTitle");
    }
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }

  function syncHudSepVisibility(els) {
    var e = els || state.els;
    if (!e || !e.hudSep || !e.ctxSeg || !e.optBtn) {
      return;
    }
    var showSep = !e.ctxSeg.classList.contains("is-hidden") && !e.optBtn.classList.contains("is-hidden");
    setClassFlag(e.hudSep, "is-hidden", !showSep);
  }

  function toggleTopBarCollapse() {
    var next = !state.topCollapsed;
    writeCollapsedPref(next);
    applyCollapseState(next);
  }

  function setOptimizeIconMode(svgNode, mode) {
    if (!svgNode) {
      return;
    }
    var nextMode = mode || "idle";
    if (svgNode.__hudMode === nextMode) {
      return;
    }
    svgNode.__hudMode = nextMode;
    while (svgNode.firstChild) {
      svgNode.removeChild(svgNode.firstChild);
    }
    if (nextMode === "loading") {
      svgNode.appendChild(svgEl("path", { d: "M21 12a9 9 0 1 1-6.219-8.56", "stroke-width": 2.1 }));
      return;
    }
    if (nextMode === "success") {
      svgNode.appendChild(svgEl("path", { d: "M20 6 9 17l-5-5", "stroke-width": 2.2 }));
      return;
    }
    svgNode.appendChild(svgEl("path", {
      d: "M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"
    }));
    svgNode.appendChild(svgEl("path", { d: "M20 3v4" }));
    svgNode.appendChild(svgEl("path", { d: "M22 5h-4" }));
    svgNode.appendChild(svgEl("path", { d: "M4 17v2" }));
    svgNode.appendChild(svgEl("path", { d: "M5 18H3" }));
  }

  function hideToastNow() {
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
      state.statusTimer = null;
    }
    if (!state.els || !state.els.toast) {
      return;
    }
    var t = state.els.toast;
    t.classList.remove("is-visible");
    t.classList.remove("has-action");
  }

  function scheduleToastHide(delayMs) {
    if (state.statusTimer) {
      clearTimeout(state.statusTimer);
    }
    state.statusTimer = setTimeout(function () {
      state.statusTimer = null;
      hideToastNow();
    }, delayMs || 2600);
  }

  function ensureToastHoverHandlers(toastEl) {
    if (!toastEl || toastEl.__studioHoverBound) {
      return;
    }
    toastEl.__studioHoverBound = true;
    toastEl.addEventListener("mouseenter", function () {
      if (!toastEl.classList.contains("has-action")) {
        return;
      }
      if (state.statusTimer) {
        clearTimeout(state.statusTimer);
        state.statusTimer = null;
      }
    });
    toastEl.addEventListener("mouseleave", function () {
      if (!toastEl.classList.contains("has-action") || !toastEl.classList.contains("is-visible")) {
        return;
      }
      scheduleToastHide(2400);
    });
  }

  function showToast(msg, durationMs, action) {
    if (!state.els || !state.els.toast) return;
    var t = state.els.toast;
    ensureToastHoverHandlers(t);
    var hasAction = Boolean(action && action.label && typeof action.onClick === "function");
    if (!hasAction) {
      t.classList.remove("has-action");
      t.textContent = msg;
    } else {
      t.classList.add("has-action");
      while (t.firstChild) t.removeChild(t.firstChild);
      t.appendChild(el("span", "agy-studio-hud-toast-msg", msg));
      var actBtn = el("button", "agy-studio-hud-toast-action", action.label);
      actBtn.type = "button";
      actBtn.addEventListener("mousedown", function (ev) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      });
      actBtn.addEventListener("click", function (ev) {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        hideToastNow();
        action.onClick();
      });
      t.appendChild(actBtn);
    }
    t.classList.add("is-visible");
    scheduleToastHide(durationMs || (hasAction ? 6500 : 2600));
  }

  function buildContextControl() {
    // 1. 底部原生控件：上下文占用环 + 百分比 · 已用/上限（合并于此）
    var ctxSeg = el("div", "agy-studio-hud-seg is-hidden");
    ctxSeg.setAttribute("tabindex", "0");
    var ring = createContextRingSvg(6, "agy-studio-hud-ring-svg");
    var circumference = ring.circumference;
    var ringSvg = ring.ringSvg;
    var fill = ring.fill;
    var segText = el("span", "agy-studio-hud-seg-text");
    var pctLabel = el("span", "agy-studio-hud-pct", "--%");
    var capSep = el("span", "agy-studio-hud-cap-sep is-hidden", "·");
    var capLabel = el("span", "agy-studio-hud-cap is-hidden", "");
    segText.appendChild(pctLabel);
    segText.appendChild(capSep);
    segText.appendChild(capLabel);
    ctxSeg.appendChild(ringSvg);
    ctxSeg.appendChild(segText);

    var ctxPop = el("div", "agy-studio-hud-popover agy-studio-hud-ctx-pop");
    var ctxHead = el("div", "agy-studio-hud-pop-head agy-studio-hud-ctx-head");
    ctxHead.appendChild(bindI18n(el("span", "agy-studio-hud-ctx-title", ""), "ctxTitle"));
    var ctxBadges = el("div", "agy-studio-hud-pop-badges");
    var ctxModelBadge = el("span", "agy-studio-hud-ctx-model is-hidden", "");
    var ctxSourceBadge = el("span", "agy-studio-hud-pop-src is-hidden", "");
    ctxBadges.appendChild(ctxModelBadge);
    ctxBadges.appendChild(ctxSourceBadge);
    ctxHead.appendChild(ctxBadges);
    ctxPop.appendChild(ctxHead);

    var ctxMeter = el("div", "agy-studio-hud-ctx-meter");
    var ctxMeterTop = el("div", "agy-studio-hud-ctx-meter-top");
    var ctxPopPct = el("span", "agy-studio-hud-ctx-pct", "--%");
    var ctxPopRatio = el("span", "agy-studio-hud-ctx-ratio is-hidden", "");
    ctxMeterTop.appendChild(ctxPopPct);
    ctxMeterTop.appendChild(ctxPopRatio);

    var ctxBar = el("div", "agy-studio-hud-bar");
    var ctxBarFill = el("div", "agy-studio-hud-bar-fill");
    var ctxBarSegsWrap = el("div", "agy-studio-hud-bar-segs is-hidden");
    var ctxBarSegs = [];
    for (var s = 0; s < 6; s++) {
      var segBar = el("span", "agy-studio-hud-bar-seg is-hidden");
      ctxBarSegsWrap.appendChild(segBar);
      ctxBarSegs.push(segBar);
    }
    var ctxBarThreshold = el("div", "agy-studio-hud-bar-threshold");
    ctxBar.appendChild(ctxBarFill);
    ctxBar.appendChild(ctxBarSegsWrap);
    ctxBar.appendChild(ctxBarThreshold);
    ctxMeter.appendChild(ctxMeterTop);
    ctxMeter.appendChild(ctxBar);
    ctxPop.appendChild(ctxMeter);

    var ctxRows = el("div", "agy-studio-hud-rows");
    var ctxRowItems = [
      createRow("", "#4F86F7"),
      createRow("", "#6366F1"),
      createRow("", "#8B5CF6"),
      createRow("", "#0EA5E9"),
      createRow("", "var(--hud-ctx-msg)"),
      createRow("", "#E07A9A")
    ];
    for (var i = 0; i < ctxRowItems.length; i++) {
      ctxRowItems[i].row.classList.add("is-hidden");
      ctxRows.appendChild(ctxRowItems[i].row);
    }
    var ctxFreeRow = createRow("", "");
    ctxFreeRow.row.classList.add("is-free", "is-hidden");
    bindI18n(ctxFreeRow.label, "ctxFree");
    ctxRows.appendChild(ctxFreeRow.row);
    ctxPop.appendChild(ctxRows);
    ctxSeg.appendChild(ctxPop);
    return {
      ctxSeg, ctxPop, circumference, ringFill: fill, pctLabel, capSep, capLabel,
      ctxModelBadge, ctxPopPct, ctxPopRatio, ctxSourceBadge,
      ctxBarFill, ctxBarSegsWrap, ctxBarSegs, ctxBarThreshold,
      ctxRows, ctxRowItems, ctxFreeRow
    };
  }

  function buildOptimizeControl() {
    // 2. ✦ 增强提示词图标按钮（仅在输入框有值时显示，纯图标 + 悬停提示浮层）
    var optBtn = el("button", "agy-studio-hud-btn is-hidden");
    optBtn.type = "button";
    var initOptTitle = tHud("optIdle");
    var initOptModel = currentOptimizeModelLabel();
    optBtn.setAttribute("aria-label", tHud("optAriaWithModel", { title: initOptTitle, model: initOptModel }));
    var sparkIcon = el("span", "agy-studio-hud-spark");
    var sparkSvg = svgEl("svg", {
      class: "agy-studio-hud-spark-svg",
      width: 13,
      height: 13,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.85,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    setOptimizeIconMode(sparkSvg, "idle");
    sparkIcon.appendChild(sparkSvg);
    optBtn.appendChild(sparkIcon);

    var optTip = el("span", "agy-studio-hud-opt-tip align-right");
    optTip.setAttribute("role", "tooltip");
    var optTipTitle = el("span", "agy-studio-hud-opt-tip-title", initOptTitle);
    var initShortcut = typeof currentOptimizeShortcutBadge === "function" ? currentOptimizeShortcutBadge() : "";
    var optTipKbd = el("kbd", "agy-studio-hud-opt-tip-kbd" + (initShortcut ? "" : " is-hidden"), initShortcut);
    var optTipSep = el("span", "agy-studio-hud-opt-tip-sep", "·");
    var optTipModel = el("span", "agy-studio-hud-opt-tip-model", initOptModel);
    optTip.appendChild(optTipTitle);
    optTip.appendChild(optTipKbd);
    optTip.appendChild(optTipSep);
    optTip.appendChild(optTipModel);
    optBtn.appendChild(optTip);
    return {
      optBtn, sparkIcon, sparkSvg, optTip, optTipTitle, optTipKbd, optTipSep, optTipModel
    };
  }

  function buildHUD() {
    var hud = el("div", "agy-studio-hud is-empty");
    hud.setAttribute(HUD_ATTR, "1");
    hud.setAttribute("data-theme", detectTheme());

    var context = buildContextControl();
    var optimize = buildOptimizeControl();
    var optMenu = buildOptimizeMenuTrigger();
    var { ctxSeg, ctxPop } = context;
    var { optBtn, optTip } = optimize;
    var { optMenuBtn } = optMenu;

    var toast = el("div", "agy-studio-hud-toast");

    var sessionAvg = el("span", "agy-studio-hud-session-avg is-hidden");
    sessionAvg.setAttribute("role", "group");
    bindI18n(sessionAvg, "sessionAverages", "aria-label");
    bindI18n(sessionAvg, "sessionAverages", "title");
    var sessionAvgItems = ["statTtft", "statDur", "statSpeed"].map(function (key) {
      var item = createKVItem(key);
      sessionAvg.appendChild(item.wrap);
      return item;
    });

    var hudSep = el("span", "agy-studio-hud-sep is-hidden");
    hud.appendChild(sessionAvg);
    hud.appendChild(ctxSeg);
    hud.appendChild(hudSep);
    hud.appendChild(optBtn);
    hud.appendChild(optMenuBtn);
    hud.appendChild(toast);

    // 点击切换上下文详情弹窗（移除 hover 触发，避免无意识悬浮误触）
    var alignOptTip = function () { adjustPopoverAlign(optBtn, optTip, 280); };
    bindClickTogglePopover(ctxSeg, ctxPop, ctxSeg, alignContextPopover);
    optBtn.addEventListener("mouseenter", alignOptTip);
    optBtn.addEventListener("focusin", alignOptTip);
    optBtn.addEventListener("mousedown", function (ev) {
      // 阻止按钮按下抢夺输入框焦点，保持编辑器活动选区与撤销栈连续
      ev.preventDefault();
    });
    optBtn.addEventListener("contextmenu", function (ev) {
      if (ev) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      }
      openOptimizePresetPopover(optBtn);
    });
    optBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      handleOptimizeClick();
    });

    state.els = Object.assign(state.els || {}, { hud, hudSep, sessionAvg, sessionAvgItems }, context, optimize, optMenu, { toast });
    state.hudEl = hud;
    return hud;
  }

  function buildFoldControl() {
    // 顶部遥测信息条折叠态右上角展开耳标（用独立 div 包裹同级 foldBtn 与 foldPop，避免点击摘要误触展开）
    var foldWrap = el("div", "agy-studio-hud-fold-wrap");
    var foldBtn = el("button", "agy-studio-hud-fold-btn");
    foldBtn.type = "button";
    var foldDot = el("span", "agy-studio-hud-fold-dot");
    var foldChevron = svgEl("svg", {
      class: "agy-studio-hud-fold-chevron",
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.65,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    foldChevron.appendChild(svgEl("path", { d: "M4.5 9.75 8 6.25l3.5 3.5" }));
    foldBtn.appendChild(foldDot);
    foldBtn.appendChild(foldChevron);

    var foldPop = el("div", "agy-studio-hud-popover agy-studio-hud-fold-pop align-right");
    var foldPopHead = el("div", "agy-studio-hud-pop-head");
    foldPopHead.appendChild(bindI18n(el("span", "", ""), "foldTitle"));
    var foldExpandBtn = bindI18n(el("button", "agy-studio-hud-fold-expand-btn", ""), "foldClickExpand");
    foldExpandBtn.type = "button";
    foldPopHead.appendChild(foldExpandBtn);
    foldPop.appendChild(foldPopHead);

    var foldRouteCard = el("div", "agy-studio-hud-fold-route");
    var foldRouteTop = el("div", "agy-studio-hud-pipe-row is-hidden");
    var foldRouteTopLeft = el("div", "agy-studio-hud-pipe-left");
    var foldRouteStrat = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var foldRouteAcc = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    foldRouteTopLeft.appendChild(foldRouteStrat);
    foldRouteTopLeft.appendChild(foldRouteAcc);
    var foldRouteQuota = el("span", "agy-studio-hud-pipe-quota agy-studio-hud-quota-pair is-hidden", "");
    foldRouteTop.appendChild(foldRouteTopLeft);
    foldRouteTop.appendChild(foldRouteQuota);
    var foldRouteModel = el("span", "agy-studio-hud-fold-route-model is-hidden", "");
    var foldRouteEmpty = el("span", "agy-studio-hud-fold-route-empty", "-");
    foldRouteCard.appendChild(foldRouteTop);
    foldRouteCard.appendChild(foldRouteModel);
    foldRouteCard.appendChild(foldRouteEmpty);
    foldPop.appendChild(foldRouteCard);

    var foldMetrics = el("div", "agy-studio-hud-fold-metrics");
    var foldSumIO = createFoldSummaryCard("foldIO");
    var foldSumCache = createFoldSummaryCard("foldCache");
    var foldSumUsage = createFoldSummaryCard("foldUsageCost");
    foldSumUsage.row.classList.add("is-end", "is-emphasis");
    foldMetrics.appendChild(foldSumIO.row);
    foldMetrics.appendChild(foldSumCache.row);
    foldMetrics.appendChild(foldSumUsage.row);
    foldPop.appendChild(foldMetrics);

    var foldPerf = el("div", "agy-studio-hud-fold-perf");
    var foldSumTtft = createFoldSummaryCard("statTtft");
    var foldSumDur = createFoldSummaryCard("statDur");
    var foldSumTps = createFoldSummaryCard("statSpeed");
    foldSumTps.row.classList.add("is-end");
    foldPerf.appendChild(foldSumTtft.row);
    foldPerf.appendChild(foldSumDur.row);
    foldPerf.appendChild(foldSumTps.row);
    foldPop.appendChild(foldPerf);

    foldWrap.appendChild(foldBtn);
    foldWrap.appendChild(foldPop);
    return {
      foldWrap, foldPop, foldBtn, foldExpandBtn, foldRouteTop, foldRouteStrat, foldRouteAcc, foldRouteQuota,
      foldRouteModel, foldRouteEmpty, foldSumIO: foldSumIO.val, foldSumCache: foldSumCache.val,
      foldSumUsage: foldSumUsage.val, foldSumTtft: foldSumTtft.val, foldSumDur: foldSumDur.val, foldSumTps: foldSumTps.val
    };
  }

  function clearFoldPopoverTimers() {
    if (state.foldPopOpenTimer) {
      clearTimeout(state.foldPopOpenTimer);
      state.foldPopOpenTimer = null;
    }
    if (state.foldPopCloseTimer) {
      clearTimeout(state.foldPopCloseTimer);
      state.foldPopCloseTimer = null;
    }
  }

  function closeFoldPopover() {
    clearFoldPopoverTimers();
    if (state.els && state.els.foldPop) {
      state.els.foldPop.classList.remove("is-open");
    }
  }

  function bindFoldPopoverInteractions(foldWrap, foldBtn, foldPop, foldExpandBtn) {
    var openFoldPop = function () {
      if (state.unmounted || !state.topCollapsed || state.suppressFoldHover || (state.els && state.els.poolAnchor)) {
        return;
      }
      adjustPopoverAlign(foldWrap, foldPop, 356);
      closeAllHudPopovers(foldPop);
      foldPop.classList.add("is-open");
    };
    foldWrap.addEventListener("mouseenter", function () {
      if (state.unmounted || !state.topCollapsed) {
        return;
      }
      if (state.suppressFoldHover) {
        if (Date.now() - (state.collapsedAtMs || 0) < 450) {
          return;
        }
        state.suppressFoldHover = false;
      }
      if (state.foldPopCloseTimer) {
        clearTimeout(state.foldPopCloseTimer);
        state.foldPopCloseTimer = null;
      }
      if (foldPop.classList.contains("is-open") || state.foldPopOpenTimer) {
        return;
      }
      state.foldPopOpenTimer = setTimeout(function () {
        state.foldPopOpenTimer = null;
        openFoldPop();
      }, 280);
    });
    foldWrap.addEventListener("mouseleave", function () {
      if (state.foldPopOpenTimer) {
        clearTimeout(state.foldPopOpenTimer);
        state.foldPopOpenTimer = null;
      }
      state.suppressFoldHover = false;
      if (!foldPop.classList.contains("is-open")) {
        return;
      }
      if (state.foldPopCloseTimer) {
        clearTimeout(state.foldPopCloseTimer);
      }
      state.foldPopCloseTimer = setTimeout(function () {
        state.foldPopCloseTimer = null;
        foldPop.classList.remove("is-open");
      }, 140);
    });
    foldBtn.addEventListener("keyup", function (ev) {
      if (ev && ev.key === "Tab" && state.topCollapsed && !state.suppressFoldHover) {
        openFoldPop();
      }
    });
    var expandFromFold = function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      toggleTopBarCollapse();
    };
    foldBtn.addEventListener("click", expandFromFold);
    if (foldExpandBtn) {
      foldExpandBtn.addEventListener("click", expandFromFold);
    }
  }

  function createQuotaPopoverWindowRow(labelKey) {
    var row = el("div", "agy-studio-hud-quota-win is-hidden");
    var top = el("div", "agy-studio-hud-quota-win-top");
    var label = bindI18n(el("span", "agy-studio-hud-quota-win-label", ""), labelKey);
    var pct = el("span", "agy-studio-hud-quota-win-pct", "");
    top.appendChild(label);
    top.appendChild(pct);
    var bar = el("div", "agy-studio-hud-quota-bar");
    var barFill = el("div", "agy-studio-hud-quota-bar-fill");
    bar.appendChild(barFill);
    var reset = el("span", "agy-studio-hud-quota-win-reset is-hidden", "");
    row.appendChild(top);
    row.appendChild(bar);
    row.appendChild(reset);
    return { row: row, reset: reset, pct: pct, barFill: barFill };
  }

  function createQuotaPopoverPool(familyKey, titleKey) {
    var block = el("div", "agy-studio-hud-quota-pool is-hidden");
    block.setAttribute("data-family", familyKey);
    var head = el("div", "agy-studio-hud-quota-pool-head");
    var nameWrap = el("span", "agy-studio-hud-pool-pop-name");
    var dot = el("span", "agy-studio-hud-pool-dot");
    dot.setAttribute("aria-hidden", "true");
    nameWrap.appendChild(dot);
    nameWrap.appendChild(bindI18n(el("span", "agy-studio-hud-quota-pool-name", ""), titleKey));
    head.appendChild(nameWrap);
    var activeTag = bindI18n(el("span", "agy-studio-hud-quota-pool-active is-hidden", ""), "usageActivePool");
    head.appendChild(activeTag);
    var wins = el("div", "agy-studio-hud-quota-wins");
    var fiveHour = createQuotaPopoverWindowRow("usageFiveHourShort");
    var weekly = createQuotaPopoverWindowRow("usageWeeklyShort");
    wins.appendChild(fiveHour.row);
    wins.appendChild(weekly.row);
    block.appendChild(head);
    block.appendChild(wins);
    return { family: familyKey, block: block, activeTag: activeTag, fiveHour: fiveHour, weekly: weekly };
  }

  function buildQuotaPopover() {
    var quotaPop = el("div", "agy-studio-hud-popover agy-studio-hud-quota-pop");
    quotaPop.setAttribute("role", "dialog");
    var head = el("div", "agy-studio-hud-pop-head agy-studio-hud-quota-head");
    head.appendChild(bindI18n(el("span", "agy-studio-hud-quota-title", ""), "quotaPopTitle"));
    var quotaPopAcc = el("span", "agy-studio-hud-quota-acc is-hidden", "");
    head.appendChild(quotaPopAcc);
    var quotaPoolsWrap = el("div", "agy-studio-hud-quota-pools");
    var gemini = createQuotaPopoverPool("gemini", "usageFamilyGemini");
    var claude = createQuotaPopoverPool("claude", "usageFamilyClaude");
    quotaPoolsWrap.appendChild(gemini.block);
    quotaPoolsWrap.appendChild(claude.block);
    var quotaPoolSec = typeof buildQuotaPoolEmbedSection === "function" ? buildQuotaPoolEmbedSection() : null;
    var foot = el("div", "agy-studio-hud-quota-foot");
    var quotaFootText = bindI18n(el("span", "", ""), "quotaPopFoot");
    foot.appendChild(quotaFootText);
    var quotaJumpBtn = bindI18n(el("button", "agy-studio-hud-quota-jump is-hidden", ""), "quotaJumpDispatch");
    quotaJumpBtn.type = "button";
    foot.appendChild(quotaJumpBtn);
    quotaPop.appendChild(head);
    quotaPop.appendChild(quotaPoolsWrap);
    if (quotaPoolSec) quotaPop.appendChild(quotaPoolSec.sec);
    quotaPop.appendChild(foot);
    return {
      quotaPop: quotaPop,
      quotaPopAcc: quotaPopAcc,
      quotaPoolsWrap: quotaPoolsWrap,
      quotaPools: { gemini: gemini, claude: claude },
      quotaPoolSec: quotaPoolSec,
      quotaFootText: quotaFootText,
      quotaJumpBtn: quotaJumpBtn
    };
  }

  function buildRouteTrigger() {
    var topTrigger = el("div", "agy-studio-hud-top-trigger");
    topTrigger.setAttribute("tabindex", "0");

    var topSourceChip = el("span", "agy-studio-hud-src-chip");
    var liveDot = el("span", "agy-studio-hud-live-dot");
    var topSourceText = el("span", "agy-studio-hud-src-text", tHud("newChat"));
    topSourceChip.appendChild(liveDot);
    topSourceChip.appendChild(topSourceText);

    var strategyTag = el("span", "agy-studio-hud-strategy-tag is-hidden", "");
    var accountPill = el("span", "agy-studio-hud-account-pill is-hidden");
    var relayMark = el("span", "agy-studio-hud-relay-mark is-hidden", "⇄");
    var accountName = el("span", "agy-studio-hud-account-name is-hidden", "");
    accountPill.appendChild(relayMark);
    accountPill.appendChild(accountName);

    topTrigger.appendChild(topSourceChip);
    topTrigger.appendChild(strategyTag);
    topTrigger.appendChild(accountPill);

    var quotaTrigger = el("button", "agy-studio-hud-quota-trigger is-hidden");
    quotaTrigger.type = "button";
    quotaTrigger.setAttribute("aria-expanded", "false");
    var quotaPill = el("span", "agy-studio-hud-quota-pill agy-studio-hud-quota-pair is-hidden", "");
    quotaTrigger.appendChild(quotaPill);

    var modelArrow = el("span", "agy-studio-hud-arrow-sep is-hidden", "›");
    var modelChip = el("span", "agy-studio-hud-model-chip is-hidden", "");
    modelChip.setAttribute("tabindex", "0");
    return {
      topTrigger, topSourceChip, topSourceText, strategyTag, accountPill, relayMark,
      accountName, quotaTrigger, quotaPill, modelArrow, modelChip
    };
  }

  function buildRoutePopover() {
    var perfPop = el("div", "agy-studio-hud-popover agy-studio-hud-perf-pop");
    var perfHead = el("div", "agy-studio-hud-pop-head agy-studio-hud-perf-head");
    var perfHeadLeft = el("div", "agy-studio-hud-pop-head-l");
    perfHeadLeft.appendChild(bindI18n(el("span", "agy-studio-hud-perf-title", ""), "dispatchAndUsage"));
    var perfHeadRight = el("div", "agy-studio-hud-pop-head-r");
    var perfOriginBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src", tHud("newChat"));
    var perfScopeBadge = el("span", "agy-studio-hud-pop-badge agy-studio-hud-pop-src is-hidden", "");
    perfHeadRight.appendChild(perfOriginBadge);
    perfHeadRight.appendChild(perfScopeBadge);
    perfHead.appendChild(perfHeadLeft);
    perfHead.appendChild(perfHeadRight);
    perfPop.appendChild(perfHead);

    var hopBox = el("div", "agy-studio-hud-hop-box is-hidden");
    var pipeRow = el("div", "agy-studio-hud-pipe-row");
    var pipeLeft = el("div", "agy-studio-hud-pipe-left");
    var hopStratNode = el("span", "agy-studio-hud-hop-node is-strat is-hidden", "");
    var hopAccNode = el("span", "agy-studio-hud-hop-node is-acc is-hidden", "");
    pipeLeft.appendChild(hopStratNode);
    pipeLeft.appendChild(hopAccNode);
    var hopQuotaNode = el("button", "agy-studio-hud-pipe-quota agy-studio-hud-quota-pair is-hidden", "");
    hopQuotaNode.type = "button";
    pipeRow.appendChild(pipeLeft);
    pipeRow.appendChild(hopQuotaNode);

    function appendModelRow(labelKey, valueClass) {
      var row = el("div", "agy-studio-hud-pipe-sub");
      var value = el("span", "agy-studio-hud-hop-node " + valueClass);
      row.appendChild(bindI18n(el("span"), labelKey));
      row.appendChild(value);
      hopBox.appendChild(row);
      return value;
    }

    hopBox.appendChild(pipeRow);
    var hopModelNode = appendModelRow("routeModelLabel", "is-model");
    var hopUpstreamNode = appendModelRow("routeUpstream", "is-upstream");
    var hopResponseNode = appendModelRow("routeResponse", "is-response");
    var hopReason = el("div", "agy-studio-hud-hop-reason is-hidden", "");
    hopBox.appendChild(hopReason);
    return {
      perfPop, perfOriginBadge, perfScopeBadge, hopBox, pipeRow, hopStratNode, hopAccNode,
      hopQuotaNode, hopModelNode, hopUpstreamNode, hopResponseNode, hopReason
    };
  }

  function appendPerformanceDetails(perfPop, hopBox) {
    var softCard = el("div", "agy-studio-hud-soft-card");
    var heroGrid = el("div", "agy-studio-hud-hero-grid");
    var heroUsageCard = el("div", "agy-studio-hud-hero-card");
    heroUsageCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalUsage"));
    var popTotalUsage = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroUsageSub = el("span", "agy-studio-hud-hero-sub", "-");
    heroUsageCard.appendChild(popTotalUsage);
    heroUsageCard.appendChild(heroUsageSub);

    var heroCostCard = el("div", "agy-studio-hud-hero-card agy-studio-hud-hero-card-r");
    heroCostCard.appendChild(bindI18n(el("span", "agy-studio-hud-hero-k", ""), "totalCost"));
    var heroSessCost = el("span", "agy-studio-hud-hero-v is-muted", "-");
    var heroTurnCostSub = el("span", "agy-studio-hud-hero-sub", tHud("turnCost", { val: "-" }));
    heroCostCard.appendChild(heroSessCost);
    heroCostCard.appendChild(heroTurnCostSub);

    heroGrid.appendChild(heroUsageCard);
    heroGrid.appendChild(heroCostCard);
    softCard.appendChild(heroGrid);
    if (hopBox) {
      softCard.appendChild(hopBox);
    }
    perfPop.appendChild(softCard);

    var traceMatrix = el("div", "agy-studio-hud-trace-matrix");
    var tmHead = el("div", "agy-studio-hud-tm-head");
    tmHead.appendChild(bindI18n(el("span", "", ""), "tokenBreakdown"));
    tmHead.appendChild(bindI18n(el("span", "agy-studio-hud-tm-head-turn", ""), "colTurn"));
    tmHead.appendChild(bindI18n(el("span", "agy-studio-hud-tm-head-sess", ""), "colSession"));
    traceMatrix.appendChild(tmHead);

    var mxInput = createTraceMatrixRow("kvInput");
    var mxCache = createTraceMatrixRow("kvCache");
    var mxOutput = createTraceMatrixRow("kvOutput");
    traceMatrix.appendChild(mxInput.row);
    traceMatrix.appendChild(mxCache.row);
    traceMatrix.appendChild(mxOutput.row);
    perfPop.appendChild(traceMatrix);

    var perfStrip = el("div", "agy-studio-hud-perf-strip");
    var mxTtft = createPerfStatTile("statTtft");
    var mxDur = createPerfStatTile("statDur");
    var mxTps = createPerfStatTile("statSpeed");
    perfStrip.appendChild(mxTtft.row);
    perfStrip.appendChild(mxDur.row);
    perfStrip.appendChild(mxTps.row);
    perfPop.appendChild(perfStrip);
    return {
      popTotalUsage, heroUsageSub, heroSessCost, heroTurnCostSub, mxInput, mxCache, mxOutput,
      mxTtft, mxDur, mxTps, durRow: mxDur.turn.val
    };
  }

  function buildSubagentControl() {
    var subagentTrigger = el("div", "agy-studio-hud-subagent-trigger is-hidden");
    subagentTrigger.setAttribute("tabindex", "0");
    var subagentLiveDot = el("span", "agy-studio-hud-live-dot is-hidden");
    var subagentCount = el("span", "agy-studio-hud-sa-count is-hidden", "");
    var subagentLabel = el("span", "agy-studio-hud-sa-label", "");
    var subagentMeta = el("span", "agy-studio-hud-sa-meta is-hidden", "");
    subagentTrigger.appendChild(subagentLiveDot);
    subagentTrigger.appendChild(subagentCount);
    subagentTrigger.appendChild(subagentLabel);
    subagentTrigger.appendChild(subagentMeta);

    var subagentPop = el("div", "agy-studio-hud-popover agy-studio-hud-subagent-pop");
    var subagentHead = el("div", "agy-studio-hud-pop-head");
    subagentHead.appendChild(bindI18n(el("span", "", ""), "subagentHead"));
    var subagentPopBadge = el("span", "agy-studio-hud-pop-src", "");
    subagentHead.appendChild(subagentPopBadge);
    var subagentList = el("div", "agy-studio-hud-sa-list");
    var subagentFoot = el("div", "agy-studio-hud-sa-foot is-hidden");
    subagentFoot.appendChild(bindI18n(el("span", "", ""), "subagentFoot"));
    var subagentFootVal = el("strong", "", "-");
    subagentFoot.appendChild(subagentFootVal);
    subagentPop.appendChild(subagentHead);
    subagentPop.appendChild(subagentList);
    subagentPop.appendChild(subagentFoot);
    return {
      subagentTrigger, subagentLiveDot, subagentCount, subagentLabel, subagentMeta,
      subagentPop, subagentPopBadge, subagentList, subagentFoot, subagentFootVal
    };
  }

  function buildTopSummary(quotaTrigger) {
    var topRight = el("div", "agy-studio-hud-top-right");
    var privacyBtn = el("button", "agy-studio-hud-privacy-btn");
    privacyBtn.type = "button";
    privacyBtn.setAttribute("aria-pressed", "false");
    var privacySvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 24 24",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.9,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    privacyBtn.appendChild(privacySvg);

    var topFoldBtn = el("button", "agy-studio-hud-top-fold");
    topFoldBtn.type = "button";
    bindI18n(topFoldBtn, "topFoldTitle", "title");
    var topFoldSvg = svgEl("svg", {
      width: 12,
      height: 12,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.65,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    topFoldSvg.appendChild(svgEl("path", { d: "M4.5 6.25 8 9.75l3.5-3.5" }));
    topFoldBtn.appendChild(topFoldSvg);

    var topActions = el("div", "agy-studio-hud-top-actions");
    topActions.appendChild(privacyBtn);
    topActions.appendChild(topFoldBtn);
    if (quotaTrigger) {
      topRight.appendChild(quotaTrigger);
      var topSep = el("span", "agy-studio-hud-top-sep");
      topSep.setAttribute("aria-hidden", "true");
      topRight.appendChild(topSep);
    }
    topRight.appendChild(topActions);
    return { topRight, privacyBtn, privacySvg, topFoldBtn };
  }

  function buildMetricsRow(subagentTrigger) {
    var metricsRow = el("div", "agy-studio-hud-metrics-row");
    metricsRow.setAttribute("tabindex", "0");
    var inKV = createKVItem("kvInput", "-");
    inKV.wrap.classList.add("agy-studio-hud-m-in");
    var outKV = createKVItem("kvOutput", "-");
    outKV.wrap.classList.add("agy-studio-hud-m-out");
    var cacheKV = createKVItem("kvCache", "-");
    cacheKV.wrap.classList.add("agy-studio-hud-m-cache");
    var mHair = el("span", "agy-studio-hud-hair");
    var ttftKV = createKVItem("kvTtft", "-");
    ttftKV.wrap.classList.add("agy-studio-hud-m-ttft");
    var durKV = createKVItem("kvDur", "-");
    durKV.wrap.classList.add("agy-studio-hud-m-dur");
    var tpsKV = createKVItem("kvSpeed", "-");
    tpsKV.wrap.classList.add("agy-studio-hud-m-tps");
    var metricsRight = el("div", "agy-studio-hud-metrics-right");
    var metricsTotals = el("span", "agy-studio-hud-metrics-totals is-hidden");
    var usageKV = createKVItem("kvUsage", "-");
    usageKV.wrap.classList.add("agy-studio-hud-top-usage", "is-hidden");
    var costKV = createKVItem("kvCost", "-");
    costKV.wrap.classList.add("agy-studio-hud-top-cost", "is-hidden");
    metricsTotals.appendChild(usageKV.wrap);
    metricsTotals.appendChild(costKV.wrap);
    var stepsTail = el("span", "agy-studio-hud-metrics-tail is-hidden", "");
    var topCtxBtn = el("button", "agy-studio-hud-top-ctx is-hidden");
    topCtxBtn.type = "button";
    bindI18n(topCtxBtn, "topCtxTitle", "title");
    bindI18n(topCtxBtn, "topCtxTitle", "aria-label");
    var topRing = createContextRingSvg(5.5, "agy-studio-hud-top-ctx-ring");
    var topCtxPct = el("span", "agy-studio-hud-top-ctx-pct", "--%");
    topCtxBtn.appendChild(topRing.ringSvg);
    topCtxBtn.appendChild(topCtxPct);
    metricsRow.appendChild(inKV.wrap);
    metricsRow.appendChild(outKV.wrap);
    metricsRow.appendChild(cacheKV.wrap);
    metricsRow.appendChild(mHair);
    metricsRow.appendChild(ttftKV.wrap);
    metricsRow.appendChild(durKV.wrap);
    metricsRow.appendChild(tpsKV.wrap);
    if (subagentTrigger) {
      metricsRight.appendChild(subagentTrigger);
    }
    metricsRight.appendChild(metricsTotals);
    metricsRight.appendChild(stepsTail);
    metricsRight.appendChild(topCtxBtn);
    metricsRow.appendChild(metricsRight);
    return {
      metricsRow, mHair, inKV, outKV, cacheKV, ttftKV, durKV, tpsKV,
      metricsTotals, usageKV, costKV, stepsTail,
      topCtxBtn, topCtxRingFill: topRing.fill, topCtxCircumference: topRing.circumference, topCtxPct
    };
  }

  function alignSubagentPopover(topInner, subagentTrigger, subagentPop) {
    if (typeof flushPendingSubagentList === "function") flushPendingSubagentList();
    try {
      var innerRect = topInner.getBoundingClientRect();
      var trigRect = subagentTrigger.getBoundingClientRect();
      if (innerRect && trigRect && innerRect.width > 0 && trigRect.width > 0) {
        var popWidth = Math.min(innerRect.width, 440);
        var offsetLeft = trigRect.right - innerRect.left - popWidth;
        var clampedLeft = Math.max(0, Math.min(offsetLeft, Math.max(0, innerRect.width - popWidth)));
        subagentPop.style.left = Math.round(clampedLeft) + "px";
        subagentPop.style.right = "auto";
      } else {
        subagentPop.style.left = "auto";
        subagentPop.style.right = "0px";
      }
    } catch (_) {
      // 忽略布局测量异常
    }
  }

  function buildTopBar() {
    var top = el("div", "agy-studio-hud-top is-empty");
    top.setAttribute(HUD_TOP_ATTR, "1");
    top.setAttribute("data-theme", detectTheme());

    var topInner = el("div", "agy-studio-hud-top-inner");
    var routeRow = el("div", "agy-studio-hud-route-row");
    var topLeft = el("div", "agy-studio-hud-top-left");
    var route = buildRouteTrigger();
    var { topTrigger, quotaTrigger, modelArrow, modelChip } = route;
    var popover = buildRoutePopover();
    var { perfPop, hopBox, hopQuotaNode } = popover;
    var details = appendPerformanceDetails(perfPop, hopBox);
    var quota = buildQuotaPopover();
    var { quotaPop, quotaJumpBtn } = quota;
    topLeft.appendChild(topTrigger);
    topLeft.appendChild(modelArrow);
    topLeft.appendChild(modelChip);

    var subagents = buildSubagentControl();
    var { subagentTrigger, subagentPop } = subagents;

    var { topRight, privacyBtn, privacySvg, topFoldBtn } = buildTopSummary(quotaTrigger);
    routeRow.appendChild(topLeft);
    routeRow.appendChild(topRight);

    var metrics = buildMetricsRow(subagentTrigger);
    var { metricsRow } = metrics;

    topInner.appendChild(routeRow);
    topInner.appendChild(metricsRow);
    topInner.appendChild(perfPop);
    topInner.appendChild(quotaPop);
    topInner.appendChild(subagentPop);
    top.appendChild(topInner);

    var fold = buildFoldControl();
    var { foldWrap, foldBtn, foldPop, foldExpandBtn } = fold;
    top.appendChild(foldWrap);

    var canOpenPerfPopover = function () { return !state.topCollapsed; };
    var canOpenQuotaPopover = function () { return !state.topCollapsed && Boolean(state.lastQuotaState && state.lastQuotaState.hasAny); };
    bindClickTogglePopover(topTrigger, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(modelChip, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(metricsRow, perfPop, perfPop, null, canOpenPerfPopover);
    bindClickTogglePopover(quotaTrigger, quotaPop, quotaPop, alignQuotaPopover, canOpenQuotaPopover);
    bindClickTogglePopover(hopQuotaNode, quotaPop, quotaPop, alignQuotaPopover, canOpenQuotaPopover);
    quotaJumpBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      togglePopoverState(null, perfPop, perfPop, null, canOpenPerfPopover);
    });
    bindDeferredContextToggle(metrics.topCtxBtn);
    bindClickTogglePopover(subagentTrigger, subagentPop, subagentPop, function () { alignSubagentPopover(topInner, subagentTrigger, subagentPop); });
    privacyBtn.addEventListener("click", function (ev) { ev.preventDefault(); ev.stopPropagation(); toggleHudPrivacy(); });
    topFoldBtn.addEventListener("click", function (ev) { ev.preventDefault(); ev.stopPropagation(); closeAllHudPopovers(); toggleTopBarCollapse(); });
    bindFoldPopoverInteractions(foldWrap, foldBtn, foldPop, foldExpandBtn);

    state.els = Object.assign(state.els || {}, { top, topInner, privacyBtn, privacySvg }, route, popover, quota, details, subagents, metrics, fold);
    syncPrivacyButtonState(detectHostPrivacyMode(state.metrics));
    state.topEl = top;
    return top;
  }

  function stopLiveDurationTimer() {
    if (state.liveDurationTimer) {
      clearInterval(state.liveDurationTimer);
      state.liveDurationTimer = null;
    }
  }

  function syncLiveDurationAnchor(perfData, reportedDurMs) {
    var convKey = state.lastConversationId || (state.metrics && pick(state.metrics, "conversation_id", "conversationId")) || "_active";
    var serverStarted = perfData ? numVal(pick(perfData, "started_at_ms", "startedAtMs"), 0) : 0;
    var sessionKey = String(convKey) + "|" + (serverStarted > 0 ? String(Math.round(serverStarted)) : "streaming");
    var now = Date.now();
    var reported = Math.max(0, numVal(reportedDurMs, 0));
    var cur = state.liveTimerAnchor;
    if (cur && cur.key === sessionKey) {
      var curElapsed = Math.max(0, now - cur.startedAtClientMs);
      if (reported > curElapsed + 300) {
        cur.startedAtClientMs = now - reported;
      }
      if (reported > cur.maxElapsedMs) {
        cur.maxElapsedMs = reported;
      }
      return;
    }
    state.liveTimerAnchor = {
      key: sessionKey,
      startedAtClientMs: now - reported,
      maxElapsedMs: reported
    };
  }

  function readCurrentLiveDurationMs() {
    var cur = state.liveTimerAnchor;
    if (!cur) {
      return 0;
    }
    var elapsed = Math.max(cur.maxElapsedMs || 0, Math.max(0, Date.now() - cur.startedAtClientMs));
    cur.maxElapsedMs = elapsed;
    return elapsed;
  }

  function renderLiveDurationTick() {
    if (state.unmounted || !state.els || !state.metrics) {
      stopLiveDurationTimer();
      return;
    }
    var perfData = pick(state.metrics, "performance", "metrics");
    if ((!perfData || pick(perfData, "status") !== "streaming") && !state.lastHostRunning) {
      stopLiveDurationTimer();
      return;
    }
    if (typeof document !== "undefined" && document.hidden) {
      return;
    }
    var e = state.els;
    var liveMs = readCurrentLiveDurationMs();
    var durText = formatLiveDurationCompact(liveMs);
    var popDurText = formatLiveDurationPopover(liveMs);
    var elapsedTitle = tHud("liveElapsed", { val: popDurText });
    setKVItem(e.durKV, durText, elapsedTitle, false);
    setClassFlag(e.durKV.val, "is-live", true);
    if (e.mxDur && e.mxDur.turn) {
      setTraceCell(e.mxDur.turn, popDurText, "", "live", elapsedTitle);
    } else {
      setTextIfChanged(e.durRow, popDurText);
    }
    if (e.foldSumDur) {
      setTextIfChanged(e.foldSumDur, durText);
      setClassFlag(e.foldSumDur, "is-muted", false);
      setClassFlag(e.foldSumDur, "is-live", true);
    }
  }

  function ensureLiveDurationTimer() {
    if (state.liveDurationTimer || state.unmounted) {
      return;
    }
    state.liveDurationTimer = setInterval(renderLiveDurationTick, 50);
  }

  function cancelPendingRenderRaf() {
    state.pendingRenderData = null;
    if (state.rafId) {
      if (!state.rafFallback && typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.rafId);
      } else {
        clearTimeout(state.rafId);
      }
      state.rafId = 0;
    }
  }

  function resetHUDToEmpty(convId) {
    onPredictionConversationSwitch(convId);
    resetOctopusForConversation();
    stopLiveDurationTimer();
    syncOptimizeBtnForCurrentConv(state.observedFooter);
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    state.lastAppliedAt = 0;
    state.lastSubagentRenderKey = "";
    state.lastSubagentStructKey = "";
    state.pendingSubagentRender = null;
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.hudPieceWidths = null;
    cancelPendingRenderRaf();
    state.metrics = {
      conversation_id: convId || "",
      optimize_model: pick(state.metrics, "optimize_model", "optimizeModel"),
      optimize_custom: pick(state.metrics, "optimize_custom", "optimizeCustom"),
      optimize_shortcut: pick(state.metrics, "optimize_shortcut", "optimizeShortcut"),
      language: state.language,
      source_kind: "empty",
      source_label: convId ? tHud("syncing") : tHud("newChat"),
      context: null,
      performance: null,
      routing: null,
      subagents: null,
      quota: null
    };
    clearQuotaTelemetry(state.els);
    closeAllHudPopovers();
    if (typeof closeFileActionMenu === "function") {
      closeFileActionMenu();
    }
    renderMetrics(state.metrics);
  }

  function scheduleRenderMetrics(data) {
    if (state.unmounted || !state.els || !data) {
      return;
    }
    state.pendingRenderData = data;
    if (state.rafId) {
      return;
    }
    var flush = function () {
      state.rafId = 0;
      state.rafFallback = false;
      if (state.unmounted || !state.pendingRenderData) {
        return;
      }
      var next = state.pendingRenderData;
      state.pendingRenderData = null;
      renderMetrics(next);
    };
    if (typeof window.requestAnimationFrame === "function") {
      state.rafFallback = false;
      state.rafId = window.requestAnimationFrame(flush);
    } else {
      state.rafFallback = true;
      state.rafId = setTimeout(flush, 16);
    }
  }

  function applyTopStatusDisplay(e, disp, alertStatus, popTitle, originText) {
    setClassFlag(e.topSourceChip, "is-hidden", !disp.showChip);
    setClassFlag(e.topSourceChip, "is-idle", Boolean(disp.idle));
    setTextIfChanged(e.topSourceText, disp.topText);
    e.topSourceChip.title = disp.title;
    applyAlertStyle(e.topSourceChip, disp.showChip ? alertStatus : "");
    applyAlertStyle(e.foldBtn, alertStatus);
    var cleanOrigin = String(originText || "").trim();
    if (isHiddenOriginLabel(cleanOrigin)) {
      cleanOrigin = "";
    }
    var cleanPopBadge = disp.popBadge || "";
    if (isHiddenOriginLabel(cleanPopBadge)) {
      cleanPopBadge = "";
    }
    var originLabel = cleanOrigin || cleanPopBadge || (disp.showChip ? "" : tHud("newChat"));
    if (e.perfOriginBadge) {
      setTextIfChanged(e.perfOriginBadge, originLabel);
      setClassFlag(e.perfOriginBadge, "is-hidden", !originLabel);
      e.perfOriginBadge.title = originLabel ? (popTitle || originLabel) : "";
    }
    var showRightBadge = Boolean(alertStatus && cleanPopBadge && cleanPopBadge !== originLabel);
    if (e.perfOriginBadge) {
      applyAlertStyle(e.perfOriginBadge, !showRightBadge ? alertStatus : "");
    }
    setTextIfChanged(e.perfScopeBadge, showRightBadge ? cleanPopBadge : "");
    setClassFlag(e.perfScopeBadge, "is-hidden", !showRightBadge);
    e.perfScopeBadge.title = showRightBadge ? (popTitle || "") : "";
    applyAlertStyle(e.perfScopeBadge, showRightBadge ? alertStatus : "");
  }

  function formatStepsLabel(count) {
    return tHud("steps", { count: count });
  }

  function formatReqsLabel(count) {
    return tHud("reqs", { count: count });
  }

  function formatReqsShortLabel(count) {
    return tHud("reqsShort", { count: count });
  }

  function formatTurnShortLabel(count) {
    return tHud("turnShort", { count: count });
  }

  function renderSessionAverages(e, ttftMs, durationMs, tps, tpsEstimated, tpsTip) {
    var tpsVal = tps > 0 && ((tpsEstimated ? "≈" : "") + formatCompactTps(tps));
    var values = [ttftMs > 0 && formatDurationMs(ttftMs), durationMs > 0 && formatDurationMs(durationMs), tpsVal];
    setClassFlag(e.sessionAvg, "is-hidden", !values.some(Boolean));
    e.sessionAvgItems.forEach(function (item, i) {
      setClassFlag(item.wrap, "is-hidden", !values[i]);
      if (values[i]) setKVItem(item, values[i], i === 2 ? (tpsTip || "") : "");
    });
  }

  function hasSnapshotFields(value) {
    return value != null && typeof value === "object" && Object.keys(value).length > 0;
  }

  function normalizeDomModelFallback(rawLabel) {
    var cleaned = String(rawLabel || "")
      .replace(/[▾▴⌄⌃∨∧▼▲›‹]/g, " ")
      .replace(/\s+/g, " ")
      .trim()
      .replace(/^(?:orchestrator\s+)+/i, "")
      .trim();
    if (!cleaned || cleaned.length > 80) {
      return "";
    }
    var lower = cleaned.toLowerCase();
    if (lower === "model" || lower === "select model" || lower === "choose model" || cleaned === "选择模型" || cleaned === "切换模型") {
      return "";
    }
    var slug = stripModelPrefixFE(cleaned)
      .replace(/\[[^\]]*\]/g, "")
      .toLowerCase()
      .replace(/[\s_()[\]]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "");
    return /[a-z]/.test(slug) && slug.length >= 3 ? slug : "";
  }

  function sanitizeMetricsOnBridgeDisconnect(domModelLabel) {
    var cur = state.metrics;
    if (!cur) return;
    if (pick(cur, "source_kind", "sourceKind") === "empty") {
      if (pick(cur, "pool_quota", "poolQuota")) resetHUDToEmpty(state.lastConversationId);
      return;
    }
    var domModel = normalizeDomModelFallback(domModelLabel);
    var prevRouting = pick(cur, "routing");
    var prevPerf = pick(cur, "performance", "metrics");
    var prevCtx = pick(cur, "context", "breakdown");
    var fallbackModel = domModel || stripModelPrefixFE(
      (prevRouting && pick(prevRouting, "display_model", "displayModel", "requested_model_id", "requestedModelId")) ||
      (prevCtx && pick(prevCtx, "model_id", "modelId")) ||
      (prevPerf && pick(prevPerf, "model_id", "modelId")) ||
      ""
    );
    var next = Object.assign({}, cur, {
      routing: fallbackModel ? {
        is_official: true,
        requested_model_id: fallbackModel,
        runtime_model_id: fallbackModel,
        display_model: fallbackModel
      } : null,
      subagents: null,
      quota: null,
      pool_quota: null,
      poolQuota: null
    });
    if (prevPerf && typeof prevPerf === "object") {
      next.performance = Object.assign({}, prevPerf, {
        quota_badge: "",
        quotaBadge: "",
        model_id: fallbackModel || pick(prevPerf, "model_id", "modelId") || "",
        status: pick(prevPerf, "status") === "streaming" ? "ok" : (pick(prevPerf, "status") || "ok")
      });
    }
    if (prevCtx && domModel && domModel !== normalizeDomModelFallback(pick(prevCtx, "model_id", "modelId", "model"))) {
      // 断线时只能确认选中的模型；旧快照的窗口仍属于上一模型。
      next.context = null;
      next.breakdown = null;
    }
    state.metrics = next;
    scheduleRenderMetrics(next);
  }

  function requestMetrics(force) {
    if (state.unmounted) {
      return;
    }
    if (typeof window.__studioBridge !== "function") {
      syncOctopusPreference(null);
      syncPredictionPreference(null);
      if (!state.retryBridgeTimer) {
        state.retryBridgeTimer = setTimeout(function () {
          state.retryBridgeTimer = null;
          requestMetrics(force);
        }, 180);
      }
      return;
    }
    var footer = findComposerFooter();
    var convId = detectConversationId(footer);
    var prevConv = state.lastConversationId;
    if (!force && state.metrics && convId === prevConv) {
      return;
    }
    state.lastConversationId = convId;
    if (convId !== prevConv) {
      resetHUDToEmpty(convId);
    }
    var reqGen = ++state.metricsGen;
    var appearanceGen = ++state.appearanceGen;
    var trigger = findModelTrigger(footer);
    var domCtxWin = readModelContextWindow(trigger);
    var domModelLabel = readModelTriggerLabel(trigger);
    callBridge("get_metrics", {
      conversationId: convId,
      domContextWindow: domCtxWin,
      domModelLabel: domModelLabel,
      petHash: state.petHash || ""
    }, 12000)
      .then(function (res) {
        if (state.unmounted || !res) return;
        // 会话推送可能先于这次查询到达；仅窗口级回复能决定此宿主的主题。
        if (appearanceGen === state.appearanceGen) {
          syncOctopusPreference(res);
          syncFileActionsPreference(res);
          syncPredictionPreference(res);
        }
        if (reqGen !== state.metricsGen) return;
        setHudLanguage(pick(res, "language"));
        var resConv = sanitizeConvId(pick(res, "conversation_id", "conversationId") || "");
        var liveConv = detectConversationId();
        if (resConv !== liveConv) {
          return;
        }
        var resTs = numVal(pick(res, "updated_at", "updatedAt"), 0);
        if (resTs > 0 && state.lastAppliedAt > resTs) {
          return;
        }
        if (resTs > 0) {
          state.lastAppliedAt = resTs;
        }
        state.metrics = res;
        scheduleRenderMetrics(res);
      })
      .catch(function (err) {
        if (state.unmounted) return;
        if (appearanceGen === state.appearanceGen) {
          syncOctopusPreference(null);
          syncPredictionPreference(null);
        }
        if (reqGen !== state.metricsGen) return;
        var msg = err && err.message ? String(err.message) : "";
        if ((err && err.code === "BRIDGE_DISCONNECTED") || msg === "请求 Studio 后端超时" || msg === tHud("errBridgeTimeout") || msg === tHud("errBridgeNotReady")) {
          sanitizeMetricsOnBridgeDisconnect(domModelLabel);
        }
      });
  }

  function applyAlertStyle(node, status) {
    if (!node || !node.classList) {
      return;
    }
    node.classList.remove("is-live", "is-warn", "is-danger");
    if (status === "streaming") {
      node.classList.add("is-live");
    } else if (
      status === "context_overflow" ||
      status === "quota_exhausted" ||
      status === "rate_limited" ||
      status === "auth_error" ||
      status === "error"
    ) {
      node.classList.add("is-danger");
    } else if (
      status === "retrying" ||
      status === "service_unavailable" ||
      status === "network_error" ||
      status === "canceled"
    ) {
      node.classList.add("is-warn");
    }
  }

  function isOriginLabel(label) {
    return ["sourceGatewayLive", "sourceLiveSync", "sourceLocalEstimate", "sourceStreaming"]
      .some(function (key) { return matchesHudMessage(label, key); });
  }

  function isHiddenOriginLabel(label) {
    return matchesHudMessage(String(label || "").trim(), "sourceLocalHistory");
  }

  var TOP_ALERT_KEYS = {
    context_overflow: "alertContextOverflow",
    quota_exhausted: "alertQuotaExhausted",
    rate_limited: "alertRateLimited",
    auth_error: "alertAuthError",
    service_unavailable: "alertServiceUnavailable",
    network_error: "alertNetworkError",
    canceled: "alertCanceled",
    retrying: "alertRetrying",
    error: "alertError"
  };

  function resolveTopAlertLabel(status) {
    var key = TOP_ALERT_KEYS[status];
    return key ? tHud(key) : "";
  }

  var RECOVERABLE_ALERT_STATUSES = {
    rate_limited: true,
    service_unavailable: true,
    network_error: true,
    canceled: true,
    retrying: true
  };

  function isVisibleHostNode(node) {
    if (!node || !node.isConnected) {
      return false;
    }
    try {
      if (typeof node.getBoundingClientRect === "function") {
        var rect = node.getBoundingClientRect();
        if (!rect || rect.width <= 0 || rect.height <= 0) {
          return false;
        }
      }
      if (typeof window.getComputedStyle === "function") {
        var st = window.getComputedStyle(node);
        if (st && (st.display === "none" || st.visibility === "hidden" || (st.opacity !== "" && st.opacity !== undefined && Number(st.opacity) === 0))) {
          return false;
        }
      }
    } catch (_) {
      return false;
    }
    return true;
  }

  function isVividRedColor(cssColor) {
    if (!cssColor || typeof cssColor !== "string") {
      return false;
    }
    var m = cssColor.match(/rgba?\(\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)\s*[,\s]\s*(\d+(?:\.\d+)?)/i);
    if (m) {
      var r = Number(m[1]);
      var g = Number(m[2]);
      var b = Number(m[3]);
      return r >= 170 && g <= 105 && b <= 105 && (r - g) >= 70 && (r - b) >= 70;
    }
    var srgb = cssColor.match(/color\(\s*srgb\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (srgb) {
      var sr = Number(srgb[1]);
      var sg = Number(srgb[2]);
      var sb = Number(srgb[3]);
      return sr >= 0.65 && sg <= 0.42 && sb <= 0.42 && (sr - sg) >= 0.25 && (sr - sb) >= 0.25;
    }
    var oklch = cssColor.match(/oklch\(\s*([0-9.]+%?)\s+([0-9.]+)\s+([0-9.]+)/i);
    if (oklch) {
      var chroma = Number(oklch[2]);
      var hue = Number(oklch[3]);
      return chroma >= 0.14 && ((hue >= 10 && hue <= 42) || hue >= 345);
    }
    return false;
  }

  var NON_STOP_HOST_BTN_RE = /(?:^|[\s_-])(?:selector|model|permission|permissions|context|attach|attachment|upload|record|voice|mic|microphone|send|submit|quota|plan|credit|credits|menu|dropdown|copy|delete|remove|trash|close|dismiss|clear|warning|error|alert)(?:$|[\s_-])/i;

  function isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) {
    if (!btn) {
      return false;
    }
    var hasPopup = (btn.getAttribute("aria-haspopup") || "").trim().toLowerCase();
    if (hasPopup && hasPopup !== "false") {
      return false;
    }
    if (btn.getAttribute("aria-expanded") !== null) {
      return false;
    }
    if (
      NON_STOP_HOST_BTN_RE.test(testId) ||
      NON_STOP_HOST_BTN_RE.test(tooltipId) ||
      NON_STOP_HOST_BTN_RE.test(aria) ||
      NON_STOP_HOST_BTN_RE.test(title)
    ) {
      return false;
    }
    if (String(btn.textContent || "").trim() !== "") {
      return false;
    }
    if (typeof btn.getBoundingClientRect === "function") {
      var br = btn.getBoundingClientRect();
      if (br && (br.width > 48 || br.height > 48)) {
        return false;
      }
    }
    return true;
  }

  function detectHostComposerRunning(footer) {
    try {
      var scope = footer || findComposerFooter();
      if (!scope) {
        return false;
      }
      var card = findComposerCard(scope) || scope;
      if (!card || typeof card.querySelectorAll !== "function") {
        return false;
      }
      var buttons = card.querySelectorAll('button, [role="button"]');
      for (var i = 0; i < buttons.length; i++) {
        var btn = buttons[i];
        if (!btn || (state.hudEl && state.hudEl.contains(btn)) || (state.topEl && state.topEl.contains(btn))) {
          continue;
        }
        if (btn.disabled) {
          continue;
        }
        var testId = (btn.getAttribute("data-testid") || "").toLowerCase();
        var tooltipId = (btn.getAttribute("data-tooltip-id") || "").toLowerCase();
        var aria = (btn.getAttribute("aria-label") || "").trim();
        var title = (btn.getAttribute("title") || "").trim();
        if (
          testId.indexOf("cancel") >= 0 ||
          testId.indexOf("stop") >= 0 ||
          testId.indexOf("terminate") >= 0 ||
          tooltipId.indexOf("cancel") >= 0 ||
          tooltipId.indexOf("stop") >= 0 ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(aria) ||
          /(?:^|\b)(?:stop|cancel|abort|terminate|interrupt)(?:\b|$)|停止|取消|终止/i.test(title)
        ) {
          if (isVisibleHostNode(btn)) {
            return true;
          }
        }
        if (
          typeof window.getComputedStyle === "function" &&
          isRedStopFallbackCandidate(btn, testId, tooltipId, aria, title) &&
          isVisibleHostNode(btn)
        ) {
          var icons = btn.querySelectorAll("div, span, svg, rect, path");
          for (var j = 0; j < icons.length && j < 16; j++) {
            var ic = icons[j];
            if (!ic || typeof ic.getBoundingClientRect !== "function") {
              continue;
            }
            var r = ic.getBoundingClientRect();
            if (!r || r.width <= 0 || r.height <= 0 || r.width > 24 || r.height > 24) {
              continue;
            }
            var cs = window.getComputedStyle(ic);
            if (
              cs &&
              (isVividRedColor(cs.backgroundColor) ||
                isVividRedColor(cs.color) ||
                isVividRedColor(cs.fill) ||
                isVividRedColor(cs.stroke))
            ) {
              return true;
            }
          }
        }
      }
    } catch (_) {
      // 忽略宿主停止按钮探测异常
    }
    return false;
  }

  function resolveTopStatusDisplay(opts) {
    var status = opts.status || "";
    var srcLabel = isHiddenOriginLabel(opts.srcLabel) ? "" : (opts.srcLabel || "");
    var activeSub = Math.max(0, numVal(opts.activeSubagentCount, 0));
    var hostRunning = Boolean(opts.hostRunning);
    var subLiveText = activeSub === 1 ? tHud("subagentRunning") : tHud("subagentParallel", { count: activeSub });
    if (opts.hasPerf && status === "streaming") {
      var liveLabel = opts.actionLabel || (srcLabel && !isOriginLabel(srcLabel) ? srcLabel : tHud("replying"));
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: liveLabel,
        popBadge: liveLabel,
        title: opts.errHint || (opts.actionTarget ? liveLabel + " · " + opts.actionTarget : tHud("inProgressTitle", { label: liveLabel })),
        routeFallback: liveLabel
      };
    }
    srcLabel = hudSourceLabel(srcLabel);
    var alertLabel = opts.hasPerf && resolveTopAlertLabel(status);
    if (alertLabel) {
      var baseTitle = opts.errHint || alertLabel;
      if (RECOVERABLE_ALERT_STATUSES[status] && opts.hasCtx) {
        baseTitle += tHud("contextSafeSuffix");
      }
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: false,
        topText: alertLabel,
        popBadge: alertLabel,
        title: baseTitle,
        routeFallback: alertLabel
      };
    }
    if (activeSub > 0) {
      return {
        showChip: true,
        idle: false,
        isSubagentLive: true,
        isHostLive: false,
        topText: subLiveText,
        popBadge: subLiveText,
        title: tHud("subagentLiveTitle", { label: subLiveText }),
        routeFallback: srcLabel || subLiveText
      };
    }
    if (hostRunning) {
      var runLabel = tHud("running");
      return {
        showChip: true,
        idle: false,
        isSubagentLive: false,
        isHostLive: true,
        topText: runLabel,
        popBadge: runLabel,
        title: srcLabel ? tHud("runningFrom", { src: srcLabel }) : tHud("runningFallback"),
        routeFallback: srcLabel || runLabel
      };
    }
    if (!opts.hasPerf && (!opts.hasCtx || opts.rootSrcKind === "empty")) {
      var emptyLabel = srcLabel || tHud("newChat");
      return { showChip: true, idle: false, isSubagentLive: false, isHostLive: false, topText: emptyLabel, popBadge: emptyLabel, title: "", routeFallback: emptyLabel };
    }
    var idleFallback = tHud("idle");
    return {
      showChip: true,
      idle: true,
      isSubagentLive: false,
      isHostLive: false,
      topText: idleFallback,
      popBadge: srcLabel || idleFallback,
      title: (opts.hasPerf && opts.errHint) || (srcLabel ? tHud("idleFrom", { src: srcLabel }) : idleFallback),
      routeFallback: srcLabel || idleFallback
    };
  }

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
      return formatLiveDurationCompact(v);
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
      stratLabel = hudStrategyLabel(stratLabel);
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
    if (subTps > 0) liveParts.push((subTpsEst ? "≈" : "") + formatCompactTps(subTps));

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
        setHudPopoverOpen(e.subagentPop, false);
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
    var pillText = tHud("subagentPill", { count: liveCount });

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
      if (sumTokens > 0) footParts.push(tHud("subagentTokenCount", { count: formatTokens(sumTokens) }));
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

  function syncTopContextControl(e, visible, pct, pctDisplay, color) {
    if (!e || !e.topCtxBtn) {
      return;
    }
    setClassFlag(e.topCtxBtn, "is-hidden", !visible);
    if (!visible) {
      if (e.topCtxRingFill && e.topCtxCircumference) {
        e.topCtxRingFill.style.strokeDashoffset = e.topCtxCircumference.toFixed(2);
        e.topCtxRingFill.style.stroke = "var(--hud-ring-ok)";
      }
      setTextIfChanged(e.topCtxPct, "--%");
      e.topCtxBtn.style.color = "";
      return;
    }
    if (e.topCtxRingFill && e.topCtxCircumference) {
      e.topCtxRingFill.style.strokeDashoffset = (e.topCtxCircumference * (1 - pct / 100)).toFixed(2);
      e.topCtxRingFill.style.stroke = color;
    }
    setTextIfChanged(e.topCtxPct, pctDisplay);
    e.topCtxBtn.style.color = color === "var(--hud-ring-ok)" ? "" : color;
  }

  function renderStackedContextBar(e, segments, totalBase, fallbackPct, fallbackColor) {
    if (!e || !e.ctxBarSegsWrap || !e.ctxBarSegs) {
      return;
    }
    var useSegments = Array.isArray(segments) && segments.length > 0 && totalBase > 0;
    setClassFlag(e.ctxBarSegsWrap, "is-hidden", !useSegments);
    setClassFlag(e.ctxBarFill, "is-hidden", useSegments);
    if (!useSegments) {
      e.ctxBarFill.style.width = fallbackPct.toFixed(1) + "%";
      e.ctxBarFill.style.backgroundColor = fallbackColor;
      for (var k = 0; k < e.ctxBarSegs.length; k++) {
        setClassFlag(e.ctxBarSegs[k], "is-hidden", true);
        e.ctxBarSegs[k].style.width = "0%";
      }
      return;
    }
    var remainingPct = 100;
    for (var i = 0; i < e.ctxBarSegs.length; i++) {
      var segNode = e.ctxBarSegs[i];
      var seg = segments[i];
      if (!seg || seg.tokens <= 0 || remainingPct <= 0) {
        setClassFlag(segNode, "is-hidden", true);
        segNode.style.width = "0%";
        continue;
      }
      var share = Math.min(remainingPct, Math.max(0.6, (seg.tokens / totalBase) * 100));
      remainingPct = Math.max(0, remainingPct - share);
      setClassFlag(segNode, "is-hidden", false);
      segNode.style.width = share.toFixed(2) + "%";
      segNode.style.backgroundColor = seg.color;
    }
  }

  function renderContextRing(e, ctxData, perfData, hasCtx, rootSrcLabel) {
    setClassFlag(e.ctxSeg, "is-hidden", !hasCtx);
    syncHudSepVisibility(e);
    if (!hasCtx) {
      setClassFlag(e.ctxSeg, "is-open", false);
      restoreContextPopoverHome();
      syncTopContextControl(e, false, 0, "--%", "var(--hud-ok)");
      e.ringFill.style.strokeDashoffset = e.circumference.toFixed(2);
      e.ringFill.style.stroke = "var(--hud-ok)";
      setTextIfChanged(e.pctLabel, "--%");
      setTextIfChanged(e.capLabel, "");
      setClassFlag(e.capSep, "is-hidden", true);
      setClassFlag(e.capLabel, "is-hidden", true);
      renderStackedContextBar(e, null, 0, 0, "var(--hud-ok)");
      e.ctxBarThreshold.style.display = "none";
      setTextIfChanged(e.ctxPopPct, "--%");
      e.ctxPopPct.style.color = "";
      setTextIfChanged(e.ctxPopRatio, "");
      setClassFlag(e.ctxPopRatio, "is-hidden", true);
      setTextIfChanged(e.ctxModelBadge, "");
      setClassFlag(e.ctxModelBadge, "is-hidden", true);
      setTextIfChanged(e.ctxSourceBadge, "");
      setClassFlag(e.ctxSourceBadge, "is-hidden", true);
      applyAlertStyle(e.ctxSourceBadge, "");
      for (var h = 0; h < e.ctxRowItems.length; h++) {
        setRowItem(e.ctxRowItems[h], false);
      }
      if (e.ctxFreeRow) {
        setClassFlag(e.ctxFreeRow.row, "is-hidden", true);
      }
    } else {
      var used = numVal(pick(ctxData, "used_tokens", "usedTokens", "total_tokens", "totalTokens", "estimated_tokens", "estimatedTokens"), 0);
      var limit = numVal(pick(ctxData, "limit_tokens", "limitTokens", "max_tokens", "maxTokens", "budget_tokens", "budgetTokens"), 0);
      var compThreshold = numVal(pick(ctxData, "compression_threshold", "compressionThreshold"), 0);
      var remaining = pick(ctxData, "remaining_tokens", "remainingTokens");
      if (remaining === undefined && limit > 0) {
        remaining = Math.max(0, limit - used);
      }
      var pct = pick(ctxData, "used_percent", "usedPercent", "percent");
      if (pct === undefined) {
        pct = limit > 0 ? (used / limit) * 100 : 0;
      }
      pct = limit > 0 ? Math.max(0, Math.min(100, numVal(pct, 0))) : 0;

      var earlyPerfStatus = perfData ? (pick(perfData, "status") || "") : "";
      var color = "var(--hud-ring-ok)";
      if (earlyPerfStatus === "context_overflow" || pct >= 95) {
        color = "var(--hud-ring-danger)";
      } else if ((compThreshold > 0 && used >= compThreshold) || pct >= 80) {
        color = "var(--hud-ring-warn)";
      }

      var offset = e.circumference * (1 - pct / 100);
      e.ringFill.style.strokeDashoffset = offset.toFixed(2);
      e.ringFill.style.stroke = color;
      var pctDisplay = limit > 0 ? (pct >= 10 || pct === 0 ? Math.round(pct) : pct.toFixed(1)) + "%" : "--%";
      setTextIfChanged(e.pctLabel, pctDisplay);
      syncTopContextControl(e, true, pct, pctDisplay, color);

      var ctxModel = pick(ctxData, "model_display_name", "modelDisplayName") || pick(ctxData, "model_id", "modelId", "model") || "";
      var ctxSummary = limit > 0 ? formatTokens(used) + "/" + formatTokens(limit) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.capLabel, ctxSummary);
      setClassFlag(e.capSep, "is-hidden", !ctxSummary);
      setClassFlag(e.capLabel, "is-hidden", !ctxSummary);

      setTextIfChanged(e.ctxPopPct, limit > 0 ? tHud("ctxUsedPct", { pct: pctDisplay }) : pctDisplay);
      e.ctxPopPct.style.color = color === "var(--hud-ring-ok)" ? "" : color;
      var ratioText = limit > 0 ? tHud("ctxRatioTokens", { used: formatTokens(used), limit: formatTokens(limit) }) : (used > 0 ? formatTokens(used) : "");
      setTextIfChanged(e.ctxPopRatio, ratioText);
      setClassFlag(e.ctxPopRatio, "is-hidden", !ratioText);

      if (limit > 0 && compThreshold > 0 && compThreshold < limit && used < compThreshold) {
        e.ctxBarThreshold.style.left = Math.min(99, Math.max(1, (compThreshold / limit) * 100)).toFixed(1) + "%";
        e.ctxBarThreshold.style.display = "block";
        e.ctxBarThreshold.title = tHud("ctxCompactTip", { val: formatTokens(compThreshold) });
      } else {
        e.ctxBarThreshold.style.display = "none";
      }

      var isStreamingCtx = Boolean(perfData && pick(perfData, "status") === "streaming");
      var rawCtxSrc = isStreamingCtx ? (pick(ctxData, "source_label", "sourceLabel") || rootSrcLabel || "") : "";
      var ctxSrcLabel = isStreamingCtx && !isHiddenOriginLabel(rawCtxSrc) ? hudSourceLabel(rawCtxSrc) : "";
      setTextIfChanged(e.ctxModelBadge, ctxModel);
      setClassFlag(e.ctxModelBadge, "is-hidden", !ctxModel);
      e.ctxModelBadge.title = ctxModel;
      setTextIfChanged(e.ctxSourceBadge, ctxSrcLabel);
      setClassFlag(e.ctxSourceBadge, "is-hidden", !ctxSrcLabel);
      applyAlertStyle(e.ctxSourceBadge, isStreamingCtx ? "streaming" : "");

      var segments = renderContextRows(e, ctxData, perfData, used, compThreshold, limit, remaining);
      renderStackedContextBar(e, segments, limit, pct, color);
    }
  }

  function renderContextRows(e, ctxData, perfData, used, compThreshold, limit, remaining) {
    var breakdownKind = pick(ctxData, "breakdown_kind", "breakdownKind") || "";
    var items = e.ctxRowItems;
    var isExact = breakdownKind === "gateway_5" || breakdownKind === "conversation_6";
    setClassFlag(e.ctxRows, "is-generic", !isExact);
    for (var m = 0; m < items.length; m++) {
      if (items[m] && items[m].row) {
        setClassFlag(items[m].row, "is-meta", !isExact && m >= 3);
      }
    }
    var segments = null;
    if (breakdownKind === "gateway_5") {
      var sysTok = numVal(pick(ctxData, "system_prompt_tokens", "systemPromptTokens"), 0);
      var toolTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens"), 0);
      var mcpTok = numVal(pick(ctxData, "mcp_tokens", "mcpTokens"), 0);
      var skillTok = numVal(pick(ctxData, "skills_tokens", "skillsTokens"), 0);
      var msgTok = numVal(pick(ctxData, "messages_tokens", "messagesTokens"), 0);
      setRowItem(items[0], true, tHud("ctxDimSystem"), "#4F86F7", formatTokens(sysTok));
      setRowItem(items[1], true, tHud("ctxDimTools"), "#6366F1", formatTokens(toolTok));
      setRowItem(items[2], true, tHud("ctxDimMcp"), "#8B5CF6", formatTokens(mcpTok));
      setRowItem(items[3], true, tHud("ctxDimSkills"), "#0EA5E9", formatTokens(skillTok));
      setRowItem(items[4], true, tHud("ctxDimMessages"), "var(--hud-ctx-msg)", formatTokens(msgTok));
      setRowItem(items[5], false);
      segments = [
        { tokens: sysTok, color: "#4F86F7" },
        { tokens: toolTok, color: "#6366F1" },
        { tokens: mcpTok, color: "#8B5CF6" },
        { tokens: skillTok, color: "#0EA5E9" },
        { tokens: msgTok, color: "var(--hud-ctx-msg)" }
      ];
    } else if (breakdownKind === "conversation_6") {
      var uTok = numVal(pick(ctxData, "user_tokens", "userTokens"), 0);
      var aTok = numVal(pick(ctxData, "assistant_tokens", "assistantTokens"), 0);
      var thTok = numVal(pick(ctxData, "thinking_tokens", "thinkingTokens"), 0);
      var tlTok = numVal(pick(ctxData, "tools_tokens", "toolsTokens", "tool_tokens", "toolTokens"), 0);
      var sTok = numVal(pick(ctxData, "summaries_tokens", "summariesTokens"), 0);
      var attTok = numVal(pick(ctxData, "attachments_tokens", "attachmentsTokens", "attachment_tokens", "attachmentTokens"), 0);
      var attCnt = numVal(pick(ctxData, "attachment_count", "attachmentCount", "attachments_count", "attachmentsCount"), 0);
      setRowItem(items[0], true, tHud("ctxDimUser"), "#4F86F7", formatTokens(uTok));
      setRowItem(items[1], true, tHud("ctxDimAssistant"), "var(--hud-ctx-msg)", formatTokens(aTok));
      setRowItem(items[2], true, tHud("ctxDimThinking"), "#8B5CF6", formatTokens(thTok));
      setRowItem(items[3], true, tHud("ctxDimTools"), "#0EA5E9", formatTokens(tlTok));
      setRowItem(items[4], true, tHud("ctxDimSummaries"), "#6366F1", formatTokens(sTok));
      setRowItem(items[5], true, tHud("ctxDimAttachments"), "#E07A9A", attCnt > 0 ? tHud("ctxAttachments", { count: attCnt, tok: formatTokens(attTok) }) : formatTokens(attTok));
      segments = [
        { tokens: uTok, color: "#4F86F7" },
        { tokens: aTok, color: "var(--hud-ctx-msg)" },
        { tokens: thTok, color: "#8B5CF6" },
        { tokens: tlTok, color: "#0EA5E9" },
        { tokens: sTok, color: "#6366F1" },
        { tokens: attTok, color: "#E07A9A" }
      ];
    } else {
      var stepsCount = numVal(pick(ctxData, "steps_count", "stepsCount"), 0);
      var pUncached = perfData ? numVal(pick(perfData, "input_tokens", "inputTokens"), 0) : 0;
      var pCacheRead = perfData ? numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0) : 0;
      var pCacheWrite = perfData ? numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0) : 0;
      var pInTotal = perfData ? (pUncached + pCacheRead + pCacheWrite) : used;
      var pOutTok = perfData ? numVal(pick(perfData, "output_tokens", "outputTokens"), 0) : 0;
      var pHitPctText = pInTotal > 0 && pCacheRead > 0 ? formatTokens(pCacheRead) + " · " + Math.round((pCacheRead / pInTotal) * 100) + "%" : formatTokens(pCacheRead);
      var hasDetailRows = pCacheRead > 0 || pOutTok > 0 || stepsCount > 0 || compThreshold > 0;
      setRowItem(items[0], pCacheRead > 0, tHud("ctxCacheHit"), "", pHitPctText);
      setRowItem(items[1], pUncached > 0 && pCacheRead > 0, tHud("ctxUncachedInput"), "", formatTokens(pUncached));
      if (!hasDetailRows && used > 0) {
        setRowItem(items[0], true, tHud("ctxInputLevel"), "", formatTokens(used));
      }
      setRowItem(items[2], pOutTok > 0, tHud("ctxTurnOutput"), "", formatTokens(pOutTok));
      setRowItem(items[3], stepsCount > 0, tHud("ctxTurns"), "", formatTurnShortLabel(stepsCount));
      setRowItem(items[4], compThreshold > 0, tHud("ctxCompactLimit"), "", formatTokens(compThreshold));
      setRowItem(items[5], false);
    }
    if (e.ctxFreeRow) {
      var showFree = limit > 0 && remaining !== undefined;
      setClassFlag(e.ctxFreeRow.row, "is-hidden", !showFree);
      if (showFree) {
        setTextIfChanged(e.ctxFreeRow.val, formatTokens(remaining));
      }
    }
    return segments;
  }

  function formatUsageResetDuration(resetAtSeconds) {
    var sec = numVal(resetAtSeconds, 0);
    if (sec <= 0) {
      return "";
    }
    var diffSec = Math.floor(sec - Date.now() / 1000);
    if (diffSec <= 0) {
      return "";
    }
    if (diffSec < 60) {
      return tHud("usageResetsSoon");
    }
    var totalMins = Math.floor(diffSec / 60);
    var days = Math.floor(totalMins / 1440);
    var hours = Math.floor((totalMins % 1440) / 60);
    var mins = totalMins % 60;
    var dur = "";
    if (days > 0) {
      dur = hours > 0 ? tHud("usageDurDayHour", { d: days, h: hours }) : tHud("usageDurDay", { d: days });
    } else if (hours > 0) {
      dur = mins > 0 ? tHud("usageDurHourMin", { h: hours, m: mins }) : tHud("usageDurHour", { h: hours });
    } else {
      dur = tHud("usageDurMin", { m: Math.max(1, mins) });
    }
    return tHud("usageResetsIn", { time: dur });
  }

  function formatUsageResetExactTip(resetAtSeconds) {
    var sec = numVal(resetAtSeconds, 0);
    if (sec <= 0) {
      return "";
    }
    try {
      var target = new Date(sec * 1000);
      if (isNaN(target.getTime())) {
        return "";
      }
      var hh = String(target.getHours()).padStart(2, "0");
      var mm = String(target.getMinutes()).padStart(2, "0");
      var now = new Date();
      var sameDay = target.getFullYear() === now.getFullYear() &&
        target.getMonth() === now.getMonth() &&
        target.getDate() === now.getDate();
      if (sameDay) {
        return tHud("usageResetTodayAt", { time: hh + ":" + mm });
      }
      var md = (target.getMonth() + 1) + "/" + target.getDate();
      return md + " " + hh + ":" + mm;
    } catch (_) {
      return "";
    }
  }

  function formatHudQuotaPercent(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct <= 0) {
      return "0%";
    }
    if (pct >= 100) {
      return "100%";
    }
    var clamped = Math.min(Math.max(Math.round(pct * 100) / 100, 0.01), 99.99);
    return clamped.toFixed(2) + "%";
  }

  function formatCompactHudQuotaPercent(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct <= 0) {
      return "0%";
    }
    if (pct >= 100) {
      return "100%";
    }
    if (pct < 10) {
      return Math.max(0.1, Math.round(pct * 10) / 10).toFixed(1) + "%";
    }
    return Math.round(pct) + "%";
  }

  // 对齐 Studio App quotaColorVar 规则：>=70 健康绿 / 30..69 警告橙 / <30 或耗尽告警红
  function resolveQuotaNumericTone(pct, exhausted) {
    if (exhausted || !Number.isFinite(pct) || pct < 30) {
      return "danger";
    }
    if (pct < 70) {
      return "warn";
    }
    return "ok";
  }

  function parseQuotaWindowData(winData) {
    if (!winData || typeof winData !== "object") {
      return null;
    }
    var exhausted = Boolean(pick(winData, "is_exhausted", "isExhausted"));
    var rawPct = exhausted ? 0 : numVal(pick(winData, "remaining_percent", "remainingPercent"), -1);
    if (rawPct < 0) {
      return null;
    }
    var pct = Math.max(0, Math.min(100, rawPct));
    var resetAt = numVal(pick(winData, "reset_at_seconds", "resetAtSeconds"), 0);
    return {
      pct: pct,
      exhausted: exhausted || pct <= 0,
      resetAt: resetAt,
      tone: resolveQuotaNumericTone(pct, exhausted || pct <= 0),
      compactText: formatCompactHudQuotaPercent(pct, exhausted || pct <= 0),
      exactText: formatHudQuotaPercent(pct, exhausted || pct <= 0)
    };
  }

  function inferQuotaActiveFamily(data, routing, perfData, ctxData, byKey) {
    var quotaData = data ? pick(data, "quota") : null;
    var explicit = String(pick(quotaData, "active_family", "activeFamily") || "").trim().toLowerCase();
    if (explicit && byKey[explicit]) {
      return explicit;
    }
    var modelRaw = String(
      (routing && pick(routing, "runtime_model_id", "runtimeModelId", "upstream_model_id", "upstreamModelId", "requested_model_id", "requestedModelId", "display_model", "displayModel")) ||
      (perfData && pick(perfData, "model_id", "modelId")) ||
      (ctxData && pick(ctxData, "model_id", "modelId", "model_display_name", "modelDisplayName")) ||
      ""
    ).toLowerCase();
    if (modelRaw.indexOf("claude") >= 0 && byKey.claude) {
      return "claude";
    }
    if ((modelRaw.indexOf("gemini") >= 0 || modelRaw.indexOf("gemma") >= 0) && byKey.gemini) {
      return "gemini";
    }
    return byKey.gemini ? "gemini" : (byKey.claude ? "claude" : "");
  }

  function buildQuotaStateFromSummary(quotaData, preferredFamily) {
    var families = quotaData && Array.isArray(quotaData.families) ? quotaData.families : [];
    var byKey = {};
    for (var i = 0; i < families.length; i++) {
      var item = families[i];
      if (!item || !item.family) continue;
      var key = String(item.family).toLowerCase();
      var fiveHour = parseQuotaWindowData(pick(item, "five_hour", "fiveHour"));
      var weekly = parseQuotaWindowData(pick(item, "weekly"));
      if (fiveHour || weekly) {
        byKey[key] = { family: key, fiveHour: fiveHour, weekly: weekly };
      }
    }
    var explicit = String(pick(quotaData, "active_family", "activeFamily") || preferredFamily || "").trim().toLowerCase();
    var activeFamily = (explicit && byKey[explicit]) ? explicit : (byKey.gemini ? "gemini" : (byKey.claude ? "claude" : ""));
    return {
      hasAny: Boolean(byKey.gemini || byKey.claude),
      isByok: false,
      quotaData: quotaData,
      byKey: byKey,
      activeFamily: activeFamily,
      activePool: activeFamily ? byKey[activeFamily] : null
    };
  }

  function resolveQuotaModelState(data, routing, perfData, ctxData) {
    var quotaData = data ? pick(data, "quota") : null;
    var parsed = buildQuotaStateFromSummary(quotaData, "");
    var isByok = pick(routing, "is_official", "isOfficial") === false;
    var activeFamily = isByok ? "" : inferQuotaActiveFamily(data, routing, perfData, ctxData, parsed.byKey);
    var activePool = activeFamily ? parsed.byKey[activeFamily] : null;
    return {
      hasAny: !isByok && parsed.hasAny,
      isByok: isByok,
      quotaData: quotaData,
      byKey: parsed.byKey,
      activeFamily: activeFamily,
      activePool: activePool
    };
  }

  function populateInlineDualQuota(container, poolData, fallbackText, fallbackTone) {
    if (!container) {
      return false;
    }
    while (container.firstChild) {
      container.removeChild(container.firstChild);
    }
    if (!poolData || (!poolData.fiveHour && !poolData.weekly)) {
      if (!fallbackText) {
        return false;
      }
      var single = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(single, fallbackTone);
      single.appendChild(el("span", "agy-studio-hud-qwin-v", fallbackText));
      container.appendChild(single);
      return true;
    }
    var w5 = poolData.fiveHour;
    var ww = poolData.weekly;
    if (w5) {
      var s5 = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(s5, w5.tone);
      s5.appendChild(el("span", "agy-studio-hud-qwin-k", tHud("usageFiveHourShort") + " "));
      s5.appendChild(el("span", "agy-studio-hud-qwin-v", w5.compactText));
      container.appendChild(s5);
    }
    if (w5 && ww) {
      container.appendChild(el("span", "agy-studio-hud-qwin-dot", " · "));
    }
    if (ww) {
      var sw = el("span", "agy-studio-hud-qwin");
      applyQuotaTone(sw, ww.tone);
      sw.appendChild(el("span", "agy-studio-hud-qwin-k", tHud("usageWeeklyShort") + " "));
      sw.appendChild(el("span", "agy-studio-hud-qwin-v", ww.compactText));
      container.appendChild(sw);
    }
    return true;
  }

  function renderQuotaPopoverWindow(slot, winData) {
    if (!slot || !slot.row) {
      return false;
    }
    if (!winData) {
      setClassFlag(slot.row, "is-hidden", true);
      return false;
    }
    setClassFlag(slot.row, "is-hidden", false);
    setTextIfChanged(slot.pct, winData.exactText);
    applyQuotaTone(slot.pct, winData.tone);
    if (slot.barFill) {
      slot.barFill.style.width = Math.max(0, Math.min(100, winData.exhausted ? 0 : winData.pct)).toFixed(2) + "%";
      applyQuotaTone(slot.barFill, winData.tone);
    }
    var resetText = formatUsageResetDuration(winData.resetAt);
    if (winData.exhausted && resetText) {
      resetText = tHud("usageExhaustedPrefix") + resetText;
    } else if (!resetText && winData.pct >= 100) {
      resetText = tHud("usageFullWindow");
    }
    setTextIfChanged(slot.reset, resetText);
    setClassFlag(slot.reset, "is-hidden", !resetText);
    slot.reset.title = formatUsageResetExactTip(winData.resetAt);
    return true;
  }

  function stopQuotaRefreshTimer() {
    if (state.quotaRefreshTimer) {
      clearInterval(state.quotaRefreshTimer);
      state.quotaRefreshTimer = null;
    }
  }

  function ensureQuotaRefreshTimer() {
    if (state.quotaRefreshTimer || state.unmounted) {
      return;
    }
    state.quotaRefreshTimer = setInterval(function () {
      if (state.unmounted || !state.els || !state.els.quotaPop || !state.els.quotaPop.classList.contains("is-open")) {
        stopQuotaRefreshTimer();
        return;
      }
      if (state.metrics) {
        var activeState = state.els.quotaPop.getAttribute("data-sb-anchor") === "1" ? state.lastHostQuotaState : state.lastQuotaState;
        renderQuotaPopoverContent(state.els, state.metrics, activeState);
      }
    }, 30000);
  }

  function alignQuotaPopover() {
    var els = state.els;
    if (!els || !els.quotaPop || !els.topInner || !els.quotaTrigger) {
      return;
    }
    if (els.quotaPop.getAttribute("data-sb-anchor") === "1") {
      return;
    }
    if (els.quotaPop.classList.contains("is-top-portal")) {
      repositionTopPopover(els.quotaPop);
      return;
    }
    try {
      var innerRect = els.topInner.getBoundingClientRect();
      var trigRect = els.quotaTrigger.getBoundingClientRect();
      if (innerRect && trigRect && innerRect.width > 0 && trigRect.width > 0) {
        var popW = Math.min(innerRect.width, 344);
        var trigRight = typeof trigRect.right === "number" ? trigRect.right : (trigRect.left + trigRect.width);
        var clampedLeft = Math.max(0, Math.min(trigRight - innerRect.left - popW, Math.max(0, innerRect.width - popW)));
        els.quotaPop.style.left = Math.round(clampedLeft) + "px";
        els.quotaPop.style.right = "auto";
        return;
      }
    } catch (_) {
      // 忽略布局测量异常
    }
    els.quotaPop.style.left = "0px";
    els.quotaPop.style.right = "auto";
  }

  function renderQuotaPopoverContent(e, rootData, qState) {
    if (!e || !e.quotaPop || !e.quotaPools) {
      return;
    }
    if (!qState || !qState.hasAny) {
      setHudPopoverOpen(e.quotaPop, false);
      setClassFlag(e.quotaTrigger, "is-open", false);
      stopQuotaRefreshTimer();
      return;
    }
    var rawEmail = String(pick(qState.quotaData, "account_email", "accountEmail") || "").trim();
    var isRelayed = Boolean(pick(qState.quotaData, "is_relayed", "isRelayed"));
    var displayEmail = detectHostPrivacyMode(rootData) ? maskHudEmail(rawEmail) : rawEmail;
    var accText = displayEmail ? (isRelayed ? "⇄ " + displayEmail : displayEmail) : "";
    setTextIfChanged(e.quotaPopAcc, accText);
    setClassFlag(e.quotaPopAcc, "is-hidden", !accText);
    e.quotaPopAcc.title = displayEmail && isRelayed ? tHud("usageRelayedTip", { acc: displayEmail }) : displayEmail;

    var order = qState.activeFamily === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
    for (var i = 0; i < order.length; i++) {
      var key = order[i];
      var poolSlot = e.quotaPools[key];
      if (!poolSlot) {
        continue;
      }
      var poolData = qState.byKey[key];
      var has5h = renderQuotaPopoverWindow(poolSlot.fiveHour, poolData ? poolData.fiveHour : null);
      var hasWk = renderQuotaPopoverWindow(poolSlot.weekly, poolData ? poolData.weekly : null);
      var visible = has5h || hasWk;
      setClassFlag(poolSlot.block, "is-hidden", !visible);
      if (visible) {
        var isActive = qState.activeFamily === key;
        setClassFlag(poolSlot.block, "is-secondary", Boolean(qState.activeFamily && !isActive));
        setClassFlag(poolSlot.activeTag, "is-hidden", !isActive);
      }
    }
    var leadSlot = e.quotaPools[order[0]];
    if (e.quotaPoolsWrap && leadSlot && leadSlot.block && leadSlot.block.parentNode === e.quotaPoolsWrap && e.quotaPoolsWrap.firstChild !== leadSlot.block) {
      e.quotaPoolsWrap.removeChild(leadSlot.block);
      e.quotaPoolsWrap.insertBefore(leadSlot.block, e.quotaPoolsWrap.firstChild);
    }
    var hasPerf = Boolean(rootData && pick(rootData, "source_kind", "sourceKind") !== "empty" && hasSnapshotFields(pick(rootData, "performance", "metrics")));
    setClassFlag(e.quotaJumpBtn, "is-hidden", !hasPerf);
    if (typeof renderQuotaPoolEmbedSection === "function") {
      renderQuotaPoolEmbedSection(e);
    }
  }

  function renderQuotaTelemetry(e, data, routing, perfData, ctxData, fallbackQuotaText) {
    if (!e || !e.quotaTrigger) {
      return null;
    }
    var qState = resolveQuotaModelState(data, routing, perfData, ctxData);
    state.lastQuotaState = qState;
    var activePool = qState.activePool;
    var fallbackText = qState.isByok ? "" : String(fallbackQuotaText || "").trim();
    var fallbackTone = resolveQuotaTone(fallbackText);

    var showTrigger = Boolean((activePool && (activePool.fiveHour || activePool.weekly)) || fallbackText);
    setClassFlag(e.quotaTrigger, "is-hidden", !showTrigger);
    setClassFlag(e.quotaTrigger, "is-readonly", !qState.hasAny);

    populateInlineDualQuota(e.quotaPill, activePool, fallbackText, fallbackTone);
    setClassFlag(e.quotaPill, "is-hidden", !showTrigger);
    if (activePool) {
      var tipParts = [];
      if (activePool.fiveHour) {
        tipParts.push(tHud("usageFiveHourShort") + " " + activePool.fiveHour.exactText);
      }
      if (activePool.weekly) {
        tipParts.push(tHud("usageWeeklyLimit") + " " + activePool.weekly.exactText);
      }
      e.quotaTrigger.title = tipParts.join(" · ") + (qState.hasAny ? " · " + tHud("quotaClickTip") : "");
      e.quotaTrigger.setAttribute("aria-label", e.quotaTrigger.title);
    } else {
      e.quotaTrigger.title = fallbackText ? tHud("availableQuotaTip", { val: fallbackText }) : "";
      e.quotaTrigger.setAttribute("aria-label", e.quotaTrigger.title);
    }

    var hasHopQuota = populateInlineDualQuota(e.hopQuotaNode, activePool, fallbackText, fallbackTone);
    setClassFlag(e.hopQuotaNode, "is-hidden", !hasHopQuota);
    setClassFlag(e.hopQuotaNode, "is-clickable", Boolean(hasHopQuota && qState.hasAny));
    var hasFoldQuota = populateInlineDualQuota(e.foldRouteQuota, activePool, fallbackText, fallbackTone);
    setClassFlag(e.foldRouteQuota, "is-hidden", !hasFoldQuota);
    renderQuotaPopoverContent(e, data, qState);
    return qState;
  }

  function clearQuotaTelemetry(e) {
    state.lastQuotaState = null;
    stopQuotaRefreshTimer();
    if (!e || !e.quotaTrigger) {
      return;
    }
    setClassFlag(e.quotaTrigger, "is-hidden", true);
    setClassFlag(e.quotaTrigger, "is-open", false);
    if (e.quotaPill) {
      while (e.quotaPill.firstChild) {
        e.quotaPill.removeChild(e.quotaPill.firstChild);
      }
      setClassFlag(e.quotaPill, "is-hidden", true);
    }
    if (e.hopQuotaNode) {
      while (e.hopQuotaNode.firstChild) {
        e.hopQuotaNode.removeChild(e.hopQuotaNode.firstChild);
      }
      setClassFlag(e.hopQuotaNode, "is-hidden", true);
      setClassFlag(e.hopQuotaNode, "is-clickable", false);
    }
    if (e.foldRouteQuota) {
      while (e.foldRouteQuota.firstChild) {
        e.foldRouteQuota.removeChild(e.foldRouteQuota.firstChild);
      }
      setClassFlag(e.foldRouteQuota, "is-hidden", true);
    }
    if (e.quotaPop) {
      setHudPopoverOpen(e.quotaPop, false);
    }
  }

  function openPoolDetailsFrom(anchor, focusFamily) {
    var e = state.els;
    if (!e || !e.poolData) return;
    var wasOpen = e.poolAnchor === anchor;
    closeAllHudPopovers();
    if (wasOpen) return;
    if (!e.poolDetails) e.poolDetails = buildPoolDetails();
    e.poolAnchor = anchor;
    e.poolFocusFamily = focusFamily || "";
    anchor.setAttribute("aria-expanded", "true");
    var pop = e.poolDetails.pop;
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    syncPortalTheme(pop);
    renderPoolDetails(e);
    alignPoolDetails(e);
    setHudPopoverOpen(pop, true);
  }

  // 账号池按 Pro 累加，可超过 100%。色阶与进度条只看池内剩余比例。
  function poolWindow(raw) {
    if (!raw || !(raw.capacity > 0) || !Number.isFinite(raw.remaining)) return null;
    var total = Math.round(raw.capacity * 100) / 100;
    var left = Math.min(total, Math.max(0, raw.remaining));
    var pct = left / total * 100;
    var exactNum = left === 0 ? 0 : Math.max(0.01, Math.round(left * 100) / 100);
    var compact = exactNum >= total || exactNum < 1 ? exactNum : Math.min(Math.round(exactNum), Math.max(1, Math.ceil(total) - 1));
    var ratio = left === 0 ? 0 : (pct >= 100 ? 100 : Math.max(1, Math.round(pct)));
    return {
      pct: pct, ratioText: ratio + "%", compactText: compact + "%",
      mainText: exactNum + "%", capText: "/ " + total + "%",
      exactText: exactNum + "% / " + total + "%",
      tone: pct >= 70 ? "ok" : (pct >= 30 ? "warn" : "danger")
    };
  }

  function resolveSlotFamilies(slot, families, active) {
    if (slot.family === "both") {
      var ordered = active === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
      return ordered.map(function (k) {
        return families.find(function (f) { return f.family === k; });
      }).filter(Boolean);
    }
    var target = slot.family || active;
    var match = families.find(function (f) { return f.family === target; });
    if (match) return [match];
    if (slot.family) return [{ family: slot.family, members: 0, available: 0, fiveHour: null, weekly: null }];
    return families.length ? [families[0]] : [];
  }

  function appendPoolSegment(container, item, slot, isBoth, off, idx) {
    var seg = el("span", "agy-studio-hud-pool-seg" + (idx > 0 ? " is-secondary-seg" : ""));
    seg.setAttribute("data-family", item.family);
    var dot = el("span", "agy-studio-hud-pool-dot" + (off ? " is-off" : ""));
    dot.setAttribute("aria-hidden", "true");
    seg.appendChild(dot);
    var full = tHud(item.family === "claude" ? "usageFamilyClaude" : "usageFamilyGemini");
    var label = el("span", "agy-studio-hud-pool-label", isBoth ? full[0] : tHud("poolLabel", { name: full }));
    var short = el("span", "agy-studio-hud-pool-short", isBoth ? full[0] : tHud("poolShortLabel", { name: full[0] }));
    seg.appendChild(label);
    seg.appendChild(short);
    var fiveHour = slot.window !== "weekly" ? item.fiveHour : null;
    var weekly = slot.window !== "5h" ? item.weekly : null;
    var pair = el("span", "agy-studio-hud-quota-pair");
    populateInlineDualQuota(pair, { fiveHour: fiveHour, weekly: weekly }, "—", "");
    seg.appendChild(pair);
    var hasCount = item.members > 0;
    if (hasCount && pick(slot, "show_members", "showMembers")) {
      seg.appendChild(el("span", "agy-studio-hud-pool-members", item.available + "/" + item.members));
    }
    if (!off && hasCount && item.available < item.members) {
      var alertDot = el("span", "agy-studio-hud-pool-alert " + (item.available === 0 ? "is-danger" : "is-warn"));
      alertDot.setAttribute("aria-hidden", "true");
      seg.appendChild(alertDot);
    }
    container.appendChild(seg);
  }

  function buildPoolTooltip(items, slot, off) {
    var parts = items.map(function (item) {
      var name = tHud(item.family === "claude" ? "usageFamilyClaude" : "usageFamilyGemini");
      var segTip = [tHud("poolFullName", { name: name })];
      var w5 = slot.window !== "weekly" ? item.fiveHour : null;
      var ww = slot.window !== "5h" ? item.weekly : null;
      if (w5) segTip.push(tHud("usageFiveHourShort") + " " + w5.exactText);
      if (ww) segTip.push(tHud("usageWeeklyShort") + " " + ww.exactText);
      if (!w5 && !ww) segTip.push(tHud("poolMissing"));
      if (item.members > 0) segTip.push(tHud("poolMembers", { count: item.available + "/" + item.members }));
      return segTip.join(" · ");
    });
    if (off) parts.push(tHud("poolOff"));
    parts.push(tHud("poolDetail"));
    return parts.join(" | ");
  }

  function parsePoolQuotaInput(data) {
    var input = pick(data, "pool_quota", "poolQuota");
    var hidden = Boolean(input && pick(input, "hidden"));
    var families = [];
    if (input && Array.isArray(input.families)) {
      input.families.forEach(function (raw) {
        if (!raw || (raw.family !== "gemini" && raw.family !== "claude")) return;
        var fiveHour = poolWindow(pick(raw, "five_hour", "fiveHour"));
        var weekly = poolWindow(raw.weekly);
        if (fiveHour || weekly) {
          families.push({ family: raw.family, fiveHour: fiveHour, weekly: weekly, available: raw.available, members: raw.members });
        }
      });
    }
    return {
      hidden: hidden,
      families: families,
      sidebar: input ? pick(input, "sidebar") : null,
      hostAccount: input ? String(pick(input, "host_account", "hostAccount") || "").trim() : "",
      hostDisabled: Boolean(input && pick(input, "host_disabled", "hostDisabled")),
      hostExcluded: Boolean(input && pick(input, "host_excluded", "hostExcluded")),
      hostQuota: input ? pick(input, "host_quota", "hostQuota") : null,
      active: input ? (pick(input, "active_family", "activeFamily") || "") : "",
      threshold: input ? numVal(pick(input, "threshold"), 0) : 0
    };
  }

  function renderPoolQuota(e, data) {
    var parsed = parsePoolQuotaInput(data);
    if (parsed.sidebar) state.lastPoolPrefs = {
      hidden: parsed.hidden,
      sidebar: parsed.sidebar
    };
    var families = parsed.families;
    renderSidebarPanel(e, data, parsed);
    e.poolData = families.length ? { families: families, threshold: parsed.threshold, active: parsed.active } : null;
    if (e.poolAnchor) {
      if (!e.poolData) closePoolDetails(e);
      else renderPoolDetails(e);
    }
    renderQuotaPoolEmbedSection(e);
    if (typeof refreshDisplaySettingsPopoverIfOpen === "function") {
      refreshDisplaySettingsPopoverIfOpen();
    }
  }

  function createPoolDetailWindow(labelKey) {
    var row = createQuotaPopoverWindowRow(labelKey);
    var main = el("span", "agy-studio-hud-pool-win-main");
    var cap = el("span", "agy-studio-hud-pool-win-cap");
    row.pct.appendChild(main);
    row.pct.appendChild(cap);
    return { row: row.row, reset: row.reset, main: main, cap: cap, barFill: row.barFill };
  }

  function createPoolDetailBlock(familyKey, titleKey) {
    var block = el("div", "agy-studio-hud-quota-pool is-hidden");
    block.setAttribute("data-family", familyKey);
    var head = el("div", "agy-studio-hud-quota-pool-head");
    var titleWrap = el("span", "agy-studio-hud-pool-pop-name");
    var dot = el("span", "agy-studio-hud-pool-dot");
    dot.setAttribute("aria-hidden", "true");
    titleWrap.appendChild(dot);
    titleWrap.appendChild(bindI18n(el("span", "agy-studio-hud-quota-pool-name"), titleKey));
    var countBadge = el("span", "agy-studio-hud-pool-pop-count");
    head.appendChild(titleWrap);
    head.appendChild(countBadge);
    var wins = el("div", "agy-studio-hud-quota-wins");
    var fiveHour = createPoolDetailWindow("usageFiveHourShort");
    var weekly = createPoolDetailWindow("usageWeeklyShort");
    wins.appendChild(fiveHour.row);
    wins.appendChild(weekly.row);
    block.appendChild(head);
    block.appendChild(wins);
    return { block: block, dot: dot, countBadge: countBadge, fiveHour: fiveHour, weekly: weekly };
  }

  function renderPoolFamilyBlocks(blocks, wrap, poolData, focusFamily, showRatio) {
    var off = poolData.threshold === 0;
    var lead = focusFamily === "claude" || (focusFamily !== "gemini" && poolData.active === "claude") ? "claude" : "gemini";
    var order = lead === "claude" ? ["claude", "gemini"] : ["gemini", "claude"];
    order.forEach(function (key) {
      var block = blocks[key];
      var family = poolData.families.find(function (item) { return item.family === key; });
      setClassFlag(block.block, "is-hidden", !family);
      if (!family) return;
      setClassFlag(block.dot, "is-off", off);
      setTextIfChanged(block.countBadge, tHud("poolMembers", { count: family.available + "/" + family.members }));
      var tone = !off && family.members > 0 ? (family.available === 0 ? "danger" : (family.available < family.members ? "warn" : "ok")) : "";
      applyQuotaTone(block.countBadge, tone);
      ["fiveHour", "weekly"].forEach(function (windowKey) {
        var slot = block[windowKey];
        var win = family[windowKey];
        setClassFlag(slot.row, "is-hidden", !win);
        if (!win) return;
        setTextIfChanged(slot.reset, showRatio ? win.ratioText : "");
        setClassFlag(slot.reset, "is-hidden", !showRatio);
        setTextIfChanged(slot.main, win.mainText);
        setTextIfChanged(slot.cap, " " + win.capText);
        applyQuotaTone(slot.main, win.tone);
        applyQuotaTone(slot.barFill, win.tone);
        slot.barFill.style.width = win.pct.toFixed(2) + "%";
      });
    });
    var first = blocks[order[0]];
    if (first && first.block.parentNode === wrap && wrap.firstChild !== first.block) {
      wrap.insertBefore(first.block, wrap.firstChild);
    }
  }

  function buildQuotaPoolEmbedSection() {
    var sec = el("div", "agy-studio-hud-quota-poolsec is-hidden");
    var head = el("div", "agy-studio-hud-qp-head");
    var left = el("span", "agy-studio-hud-qp-title-wrap");
    left.appendChild(bindI18n(el("span", "agy-studio-hud-qp-title"), "cfgItemPool"));
    var statusDot = el("span", "agy-studio-hud-sb-live-dot");
    var statusText = el("span", "agy-studio-hud-qp-status");
    left.appendChild(statusDot);
    left.appendChild(statusText);
    var reserve = el("span", "agy-studio-hud-qp-reserve");
    head.appendChild(left);
    head.appendChild(reserve);
    var wrap = el("div", "agy-studio-hud-quota-pools agy-studio-hud-qp-pools");
    var gemini = createPoolDetailBlock("gemini", "usageFamilyGemini");
    var claude = createPoolDetailBlock("claude", "usageFamilyClaude");
    wrap.appendChild(gemini.block);
    wrap.appendChild(claude.block);
    sec.appendChild(head);
    sec.appendChild(wrap);
    return { sec: sec, wrap: wrap, statusDot: statusDot, statusText: statusText, reserve: reserve, gemini: gemini, claude: claude };
  }

  function renderQuotaPoolEmbedSection(e) {
    if (!e || !e.quotaPoolSec) return;
    var embed = e.quotaPoolSec;
    var isSbAnchored = Boolean(e.quotaPop && e.quotaPop.getAttribute("data-sb-anchor") === "1");
    var hasPool = Boolean(!isSbAnchored && e.poolData && e.poolData.families && e.poolData.families.length);
    setClassFlag(embed.sec, "is-hidden", !hasPool);
    if (e.quotaFootText) {
      setTextIfChanged(e.quotaFootText, tHud(hasPool ? "poolFootCombined" : "quotaPopFoot"));
    }
    if (!hasPool) return;
    var off = e.poolData.threshold === 0;
    setClassFlag(embed.statusDot, "is-off", off);
    setTextIfChanged(embed.statusText, tHud(off ? "poolOffBadge" : "poolActiveBadge"));
    setTextIfChanged(embed.reserve, off ? tHud("poolOffFoot") : tHud("poolReserve", { n: e.poolData.threshold }));
    renderPoolFamilyBlocks(embed, embed.wrap, e.poolData, "", false);
  }

  function buildPoolDetails() {
    var pop = el("div", "agy-studio-hud-popover agy-studio-hud-quota-pop agy-studio-hud-pool-pop");
    pop.setAttribute("role", "dialog");
    pop.setAttribute("data-studio-hud-portal", "1");
    bindI18n(pop, "poolTitle", "aria-label");
    var head = el("div", "agy-studio-hud-pop-head agy-studio-hud-quota-head");
    head.appendChild(bindI18n(el("span", "agy-studio-hud-quota-title"), "poolTitle"));
    var statusBadge = el("span", "agy-studio-hud-pool-status");
    head.appendChild(statusBadge);
    var wrap = el("div", "agy-studio-hud-quota-pools");
    var gemini = createPoolDetailBlock("gemini", "usageFamilyGemini");
    var claude = createPoolDetailBlock("claude", "usageFamilyClaude");
    wrap.appendChild(gemini.block);
    wrap.appendChild(claude.block);
    var foot = el("div", "agy-studio-hud-quota-foot");
    foot.appendChild(bindI18n(el("span", "agy-studio-hud-pool-unit"), "poolUnit"));
    var footReserve = el("span", "");
    foot.appendChild(footReserve);
    pop.appendChild(head);
    pop.appendChild(wrap);
    pop.appendChild(foot);
    return { pop: pop, wrap: wrap, statusBadge: statusBadge, gemini: gemini, claude: claude, footReserve: footReserve };
  }

  function renderPoolDetails(e) {
    var details = e.poolDetails;
    var threshold = e.poolData.threshold;
    var off = threshold === 0;
    setTextIfChanged(details.statusBadge, tHud(off ? "poolOffBadge" : "poolActiveBadge"));
    setClassFlag(details.statusBadge, "is-off", off);
    setTextIfChanged(details.footReserve, off ? tHud("poolOffFoot") : tHud("poolReserve", { n: threshold }));
    renderPoolFamilyBlocks(details, details.wrap, e.poolData, e.poolFocusFamily, true);
  }

  function alignPoolDetails(e) {
    if (!e || !e.poolAnchor) return;
    var rect = e.poolAnchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var width = Math.min(324, vw - 16);
    var pop = e.poolDetails.pop;
    pop.style.width = width + "px";
    var preferLeft = rect.left < 64 ? rect.left : (rect.left + rect.width / 2 - width / 2);
    pop.style.left = Math.round(Math.max(8, Math.min(preferLeft, vw - width - 8))) + "px";
    var above = rect.top > vh - rect.bottom;
    pop.style.top = above ? "auto" : (rect.bottom + 7) + "px";
    pop.style.bottom = above ? (vh - rect.top + 7) + "px" : "auto";
    pop.style.maxHeight = Math.max(0, (above ? rect.top : vh - rect.bottom) - 15) + "px";
  }

  function closePoolDetails(e) {
    if (!e || !e.poolAnchor) return;
    e.poolAnchor.setAttribute("aria-expanded", "false");
    e.poolAnchor = null;
    e.poolFocusFamily = "";
    setHudPopoverOpen(e.poolDetails.pop, false);
  }

  var HUD_SIDEBAR_ATTR = "data-studio-hud-sidebar";

  function isSidebarNodeHidden(node) {
    if (!node || (node.nodeType !== undefined && node.nodeType !== 1)) return true;
    if (node.classList && (node.classList.contains("is-hidden") || node.classList.contains("hidden"))) return true;
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(node) : null;
      if (cs && (cs.display === "none" || cs.visibility === "hidden")) return true;
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  function isLikelySidebarBox(node, footer) {
    if (!node || !node.tagName || node === document.body || node === document.documentElement) return false;
    if (footer && node.contains(footer)) return false;
    if (isSidebarNodeHidden(node)) return false;
    if (typeof node.getBoundingClientRect !== "function") return false;
    var rect = node.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return false;
    var vw = window.innerWidth || 1200;
    var vh = window.innerHeight || 600;
    var right = typeof rect.right === "number" ? rect.right : (rect.left + rect.width);
    var maxW = Math.min(Math.max(240, vw - 140), Math.max(760, vw * 0.6));
    return rect.left >= -24 && rect.left <= 48 && right >= 120 && rect.width >= 140 && rect.width <= maxW && rect.height >= Math.min(280, vh * 0.55);
  }

  function isFlexColumnOrNav(node) {
    var tag = node.tagName;
    if (tag === "ASIDE" || tag === "NAV") return true;
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(node) : null;
      return Boolean(cs && String(cs.display || "").indexOf("flex") >= 0 && cs.flexDirection === "column");
    } catch (_) {
      return false;
    }
  }

  function findSidebarRoot(footer) {
    var explicit = document.querySelector('[data-testid="app-sidebar"], [data-studio-sidebar-anchor="1"]');
    if (explicit && (!footer || !explicit.contains(footer)) && !isSidebarNodeHidden(explicit)) {
      return explicit;
    }
    var row = pickVisibleMatch(document.querySelectorAll('[data-testid="conversation-row-sidebar"]'));
    var best = null;
    var bestWithAnchor = null;
    var cur = row ? row.parentElement : null;
    for (var depth = 0; cur && depth < 14; depth++, cur = cur.parentElement) {
      if (!isLikelySidebarBox(cur, footer)) continue;
      if (!bestWithAnchor) {
        var match = findSidebarSettingsMatch(cur);
        if (match && match.anchor) bestWithAnchor = cur;
      }
      if (!best || (isFlexColumnOrNav(cur) && !isFlexColumnOrNav(best))) best = cur;
    }
    if (bestWithAnchor) return bestWithAnchor;
    if (best) return best;
    var fallbacks = document.querySelectorAll('aside, nav, [data-testid*="sidebar"]');
    for (var i = 0; i < fallbacks.length; i++) {
      if (isLikelySidebarBox(fallbacks[i], footer)) return fallbacks[i];
    }
    return null;
  }

  function findSidebarSettingsMatch(sidebar) {
    var sRect = typeof sidebar.getBoundingClientRect === "function" ? sidebar.getBoundingClientRect() : null;
    var buttons = sidebar.querySelectorAll('button, [role="button"], a');
    var matched = null;
    for (var i = buttons.length - 1; i >= 0; i--) {
      var btn = buttons[i];
      if (!btn || isSidebarNodeHidden(btn)) continue;
      if (btn.closest && btn.closest("[" + HUD_SIDEBAR_ATTR + '="1"]')) continue;
      var tid = String(btn.getAttribute("data-testid") || "").toLowerCase();
      var aria = String(btn.getAttribute("aria-label") || "").trim().toLowerCase();
      var text = String(btn.textContent || "").trim().toLowerCase();
      var cleanText = text.replace(/^[^a-z\u4e00-\u9fff]+/, "").trim();
      var isSettings = tid.indexOf("setting") >= 0
        || aria === "settings" || aria === "设置"
        || cleanText === "settings" || cleanText === "设置";
      if (!isSettings) continue;
      if (sRect && sRect.height > 0 && typeof btn.getBoundingClientRect === "function") {
        var bRect = btn.getBoundingClientRect();
        var sBottom = typeof sRect.bottom === "number" ? sRect.bottom : (sRect.top + sRect.height);
        var bBottom = typeof bRect.bottom === "number" ? bRect.bottom : (bRect.top + bRect.height);
        if (bRect && bBottom > 0 && bBottom < sBottom - 140) continue;
      }
      matched = btn;
      break;
    }
    if (!matched) return null;
    var direct = directChildOf(sidebar, matched);
    var anchor = direct && direct !== sidebar && !(typeof direct.querySelector === "function" && direct.querySelector('[data-testid="conversation-row-sidebar"]'))
      ? direct : null;
    return { btn: matched, anchor: anchor };
  }

  function findSidebarSettingsAnchor(sidebar) {
    var m = findSidebarSettingsMatch(sidebar);
    return m ? m.anchor : null;
  }

  function createSidebarLayersIcon() {
    var icon = svgEl("svg", { width: 13, height: 13, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": 1.85, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    icon.appendChild(svgEl("path", { d: "M12 2 2 7l10 5 10-5-10-5Z" }));
    icon.appendChild(svgEl("path", { d: "M2 17l10 5 10-5" }));
    icon.appendChild(svgEl("path", { d: "M2 12l10 5 10-5" }));
    return icon;
  }

  function ensureSidebarLauncher() {
    if (state.sidebarLauncher) return state.sidebarLauncher;
    var btn = el("button", "agy-studio-hud-sb-launcher is-hidden");
    btn.type = "button";
    btn.setAttribute("data-studio-hud-sb-launcher", "1");
    btn.appendChild(createSidebarLayersIcon());
    var label = bindI18n(el("span", "agy-studio-hud-sb-launcher-label"), "sbLauncherText");
    btn.appendChild(label);
    btn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      var prefs = readCurrentDisplayPrefs();
      var sb = prefs.sidebar;
      var hasAny = Boolean(sb && (sb.show_pool_quota || sb.show_host_account || sb.show_account_quota));
      var currentlyHidden = Boolean(prefs.hidden || !sb || !sb.enabled || !hasAny);
      if (currentlyHidden) {
        var nextSb = hasAny ? Object.assign({}, sb, { enabled: true }) : defaultSidebarPrefs();
        commitDisplayPrefs({ hidden: false, sidebar: nextSb });
      } else {
        commitDisplayPrefs({ hidden: true, sidebar: sb });
      }
    });
    state.sidebarLauncher = { btn: btn, label: label, ro: null, watched: null, watchedBtn: null };
    return state.sidebarLauncher;
  }

  function alignSidebarLauncher() {
    var launcher = state.sidebarLauncher;
    if (!launcher || state.unmounted) return;
    var sidebar = findSidebarRoot(state.observedFooter);
    var match = sidebar ? findSidebarSettingsMatch(sidebar) : null;
    if (!sidebar || !match || !document.body) {
      setClassFlag(launcher.btn, "is-hidden", true);
      return;
    }
    var sRect = typeof sidebar.getBoundingClientRect === "function" ? sidebar.getBoundingClientRect() : null;
    var bRect = typeof match.btn.getBoundingClientRect === "function" ? match.btn.getBoundingClientRect() : null;
    if (!sRect || !bRect || !(sRect.width > 0) || !(bRect.height > 0)) {
      setClassFlag(launcher.btn, "is-hidden", true);
      return;
    }
    if (launcher.btn.parentNode !== document.body) {
      document.body.appendChild(launcher.btn);
    }
    var sRight = typeof sRect.right === "number" ? sRect.right : (sRect.left + sRect.width);
    var left = Math.round(Math.max(40, sRight - 10)) + "px";
    var top = Math.round(bRect.top + (bRect.height - 24) / 2) + "px";
    if (launcher.btn.style.left !== left) launcher.btn.style.left = left;
    if (launcher.btn.style.top !== top) launcher.btn.style.top = top;
    setClassFlag(launcher.btn, "is-hidden", false);
    syncPortalTheme(launcher.btn);
    if (typeof ResizeObserver === "function" && (launcher.watched !== sidebar || launcher.watchedBtn !== match.btn)) {
      if (launcher.ro) launcher.ro.disconnect();
      launcher.ro = new ResizeObserver(alignSidebarLauncher);
      launcher.ro.observe(sidebar);
      launcher.ro.observe(match.btn);
      launcher.watched = sidebar;
      launcher.watchedBtn = match.btn;
    }
  }

  function syncSidebarOnDomChange() {
    if (state.unmounted || !state.els) return;
    if (state.sidebarLauncher) alignSidebarLauncher();
    var wantCard = Boolean(state.lastPoolPrefs && !state.lastPoolPrefs.hidden && state.lastPoolPrefs.sidebar && state.lastPoolPrefs.sidebar.enabled);
    if (wantCard && state.metrics && (!state.sidebarPanel || !state.sidebarPanel.root.isConnected)) {
      renderPoolQuota(state.els, state.metrics);
    }
  }

  function syncSidebarLauncher(userHidden) {
    if (state.unmounted) return;
    var launcher = ensureSidebarLauncher();
    var active = !userHidden;
    setClassFlag(launcher.btn, "is-active", active);
    launcher.btn.setAttribute("aria-pressed", String(active));
    var tip = tHud(active ? "sbLauncherHideTip" : "sbLauncherShowTip");
    launcher.btn.title = tip;
    launcher.btn.setAttribute("aria-label", tip);
    alignSidebarLauncher();
  }

  function createSidebarSettingsIcon() {
    var icon = svgEl("svg", { width: 11.5, height: 11.5, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": 2, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    icon.appendChild(svgEl("path", { d: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M2 14h4M10 8h4M18 16h4" }));
    return icon;
  }

  function buildSidebarHeader() {
    var head = el("div", "agy-studio-hud-sb-topbar");
    var headLeft = el("button", "agy-studio-hud-sb-toggle");
    headLeft.type = "button";
    headLeft.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      closeAllHudPopovers();
      var prefs = readCurrentDisplayPrefs();
      prefs.sidebar.expanded = !prefs.sidebar.expanded;
      commitDisplayPrefs(prefs);
    });
    var titleEl = bindI18n(el("span", "agy-studio-hud-sb-title"), "sbPoolTitle");
    var statusDot = el("span", "agy-studio-hud-sb-live-dot");
    var statusText = el("span", "agy-studio-hud-sb-status-text");
    headLeft.appendChild(titleEl);
    headLeft.appendChild(statusDot);
    headLeft.appendChild(statusText);
    var summary = el("span", "agy-studio-hud-sb-summary");
    headLeft.appendChild(summary);

    var settingsBtn = el("button", "agy-studio-hud-sb-gear");
    settingsBtn.type = "button";
    settingsBtn.setAttribute("aria-haspopup", "dialog");
    settingsBtn.setAttribute("aria-expanded", "false");
    bindI18n(settingsBtn, "sbSettingsTitle", "title");
    bindI18n(settingsBtn, "sbSettingsTitle", "aria-label");
    settingsBtn.appendChild(createSidebarSettingsIcon());
    settingsBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof openDisplaySettingsPopover === "function") {
        openDisplaySettingsPopover(settingsBtn);
      }
    });
    head.appendChild(headLeft);
    head.appendChild(settingsBtn);
    return { head, titleEl, statusDot, statusText, settingsBtn, summary, toggle: headLeft };
  }

  function buildSidebarPanel() {
    var root = el("div", "agy-studio-hud-sidebar is-hidden");
    root.setAttribute(HUD_SIDEBAR_ATTR, "1");
    root.setAttribute("data-theme", detectTheme());

    var header = buildSidebarHeader();
    var poolBtn = el("button", "agy-studio-hud-sb-pool-sec is-hidden");
    poolBtn.type = "button";
    poolBtn.setAttribute("aria-haspopup", "dialog");
    poolBtn.setAttribute("aria-expanded", "false");
    var poolRows = el("div", "agy-studio-hud-sb-pool-rows");
    poolBtn.appendChild(poolRows);
    bindPopoverActivation(poolBtn, function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      openPoolDetailsFrom(poolBtn, "");
    });

    var divider = el("div", "agy-studio-hud-sb-divider is-hidden");
    var accSec = el("div", "agy-studio-hud-sb-acc-sec is-hidden");

    var hostRow = el("div", "agy-studio-hud-sb-row agy-studio-hud-sb-row-host is-hidden");
    var hostKey = bindI18n(el("span", "agy-studio-hud-sb-k"), "sbHostLabel");
    var hostVal = el("span", "agy-studio-hud-sb-v");
    hostRow.appendChild(hostKey);
    hostRow.appendChild(hostVal);

    var quotaBtn = el("button", "agy-studio-hud-sb-row agy-studio-hud-sb-quota-btn is-hidden");
    quotaBtn.type = "button";
    quotaBtn.appendChild(bindI18n(el("span", "agy-studio-hud-sb-k"), "sbHostQuotaLabel"));
    var quotaRight = el("span", "agy-studio-hud-sb-qright");
    var quotaPair = el("span", "agy-studio-hud-quota-pair");
    quotaRight.appendChild(quotaPair);
    quotaBtn.appendChild(quotaRight);
    bindPopoverActivation(quotaBtn, function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      openSidebarAccountQuotaPopover(quotaBtn);
    });

    accSec.appendChild(hostRow);
    accSec.appendChild(quotaBtn);
    var bodyWrap = el("div", "agy-studio-hud-sb-collapse");
    var bodyInner = el("div", "agy-studio-hud-sb-collapse-inner");
    bodyInner.appendChild(poolBtn);
    bodyInner.appendChild(divider);
    bodyInner.appendChild(accSec);
    bodyWrap.appendChild(bodyInner);
    root.appendChild(header.head);
    root.appendChild(bodyWrap);
    return {
      ...header, root, bodyWrap, poolBtn, poolRows,
      divider: divider, accSec: accSec,
      hostRow: { row: hostRow, key: hostKey, val: hostVal },
      quotaBtn: quotaBtn, quotaPair: quotaPair
    };
  }

  function openSidebarAccountQuotaPopover(anchor) {
    var els = state.els;
    var hostQ = state.lastHostQuotaState;
    if (!els || !els.quotaPop || !hostQ || !hostQ.hasAny) return;
    var wasOpen = els.quotaPop.classList.contains("is-open") && els.quotaPop.getAttribute("data-sb-anchor") === "1";
    closeAllHudPopovers();
    if (wasOpen) return;
    var pop = els.quotaPop;
    if (pop.parentNode !== document.body) document.body.appendChild(pop);
    syncPortalTheme(pop);
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.setAttribute("data-sb-anchor", "1");
    pop.classList.add("is-sb-fixed");
    if (state.metrics && typeof renderQuotaPopoverContent === "function") {
      renderQuotaPopoverContent(els, state.metrics, hostQ);
    }
    var rect = anchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var w = Math.min(324, vw - 16);
    pop.style.width = w + "px";
    pop.style.left = Math.round(Math.max(8, Math.min(rect.left, vw - w - 8))) + "px";
    pop.style.right = "auto";
    pop.style.bottom = Math.max(8, Math.round(vh - rect.top + 8)) + "px";
    setHudPopoverOpen(pop, true);
    if (typeof ensureQuotaRefreshTimer === "function") ensureQuotaRefreshTimer();
  }

  function restoreQuotaPopoverIfPortaled() {
    var els = state.els;
    if (!els || !els.quotaPop || els.quotaPop.getAttribute("data-sb-anchor") !== "1") return;
    var pop = els.quotaPop;
    pop.removeAttribute("data-sb-anchor");
    pop.removeAttribute("data-studio-hud-portal");
    pop.classList.remove("is-sb-fixed");
    pop.style.width = "";
    pop.style.bottom = "";
    if (els.topInner && pop.parentNode !== els.topInner) {
      els.topInner.appendChild(pop);
    }
  }

  function mountSidebarPanelIfNeeded() {
    if (state.unmounted) return false;
    var sidebar = findSidebarRoot(state.observedFooter);
    if (!sidebar) {
      if (state.sidebarPanel && state.sidebarPanel.root.parentNode) {
        state.sidebarPanel.root.parentNode.removeChild(state.sidebarPanel.root);
      }
      return false;
    }
    if (!state.sidebarPanel) {
      state.sidebarPanel = buildSidebarPanel();
    }
    var panel = state.sidebarPanel.root;
    var before = findSidebarSettingsAnchor(sidebar);
    if (panel.parentNode !== sidebar || (before && panel.nextSibling !== before)) {
      if (before && before.parentNode === sidebar) sidebar.insertBefore(panel, before);
      else sidebar.appendChild(panel);
      syncPortalTheme(panel);
    }
    return true;
  }

  function buildSidebarPoolFamilyRow(item, slot, off) {
    var row = el("div", "agy-studio-hud-sb-fam-row");
    row.setAttribute("data-family", item.family);
    var left = el("span", "agy-studio-hud-sb-pool-fam");
    left.appendChild(el("span", "agy-studio-hud-pool-dot" + (off ? " is-off" : "")));
    var full = tHud(item.family === "claude" ? "usageFamilyClaude" : "usageFamilyGemini");
    left.appendChild(el("span", "agy-studio-hud-sb-fam-name", full));
    left.appendChild(el("span", "agy-studio-hud-sb-fam-short", full[0]));
    row.appendChild(left);

    var right = el("span", "agy-studio-hud-sb-fam-right");
    var fiveHour = slot.window !== "weekly" ? item.fiveHour : null;
    var weekly = slot.window !== "5h" ? item.weekly : null;
    var pair = el("span", "agy-studio-hud-quota-pair");
    populateInlineDualQuota(pair, { fiveHour: fiveHour, weekly: weekly }, "—", "");
    right.appendChild(pair);
    if (item.members > 0 && slot.show_members) {
      var mEl = el("span", "agy-studio-hud-sb-fam-meta", item.available + "/" + item.members);
      if (!off && item.available < item.members) {
        mEl.classList.add(item.available === 0 ? "is-danger" : "is-warn");
      }
      right.appendChild(mEl);
    }
    row.appendChild(right);
    return row;
  }

  function renderSidebarPoolSection(panel, cfg, families, active, threshold) {
    var showPool = Boolean(pick(cfg, "show_pool_quota", "showPoolQuota")) && families.length > 0;
    setClassFlag(panel.poolBtn, "is-hidden", !showPool);
    var off = threshold === 0;
    setClassFlag(panel.statusDot, "is-off", off);
    setClassFlag(panel.statusDot, "is-hidden", !showPool);
    setTextIfChanged(panel.statusText, showPool ? tHud(off ? "poolOffBadge" : "poolActiveBadge") : "");
    setClassFlag(panel.statusText, "is-off", off);
    setClassFlag(panel.root, "has-pool", showPool);
    if (!showPool) {
      panel.poolSig = "";
      panel.poolBtn.title = "";
      panel.poolBtn.removeAttribute("aria-label");
      while (panel.summary.firstChild) panel.summary.removeChild(panel.summary.firstChild);
      while (panel.poolRows.firstChild) panel.poolRows.removeChild(panel.poolRows.firstChild);
      return false;
    }
    var slot = {
      family: pick(cfg, "pool_family", "poolFamily") || "",
      window: pick(cfg, "pool_window", "poolWindow") || "",
      show_members: Boolean(pick(cfg, "show_pool_members", "showPoolMembers"))
    };
    var items = resolveSlotFamilies(slot, families, active);
    var tip = buildPoolTooltip(items, slot, off);
    var sig = tip + "|" + slot.show_members + "|" + slot.window + "|" + off;
    if (panel.poolSig === sig) return true;
    panel.poolSig = sig;
    while (panel.summary.firstChild) panel.summary.removeChild(panel.summary.firstChild);
    if (items.length) appendPoolSegment(panel.summary, items[0], slot, false, off, 0);
    panel.poolBtn.title = tip;
    panel.poolBtn.setAttribute("aria-label", tip);
    while (panel.poolRows.firstChild) panel.poolRows.removeChild(panel.poolRows.firstChild);
    items.forEach(function (item) {
      panel.poolRows.appendChild(buildSidebarPoolFamilyRow(item, slot, off));
    });
    return true;
  }

  function resolveSidebarHostQuotaState(data, parsed) {
    if (parsed && parsed.hostQuota) {
      return buildQuotaStateFromSummary(parsed.hostQuota, parsed.active || "");
    }
    // 兼容旧版快照未单独下发 host_quota 时：仅在非接力、非 BYOK 场景复用会话单号额度，避免误显示接力号额度。
    var routing = data ? pick(data, "routing") : null;
    var isByok = Boolean(routing && pick(routing, "is_official", "isOfficial") === false);
    var isRelayed = Boolean(routing && pick(routing, "is_relayed", "isRelayed"));
    if (isByok || isRelayed) return null;
    var qData = data ? pick(data, "quota") : null;
    return qData ? buildQuotaStateFromSummary(qData, parsed ? parsed.active : "") : null;
  }

  function renderSidebarAccountSection(panel, cfg, data, parsed) {
    var showHost = Boolean(pick(cfg, "show_host_account", "showHostAccount"));
    var showQuota = Boolean(pick(cfg, "show_account_quota", "showAccountQuota"));
    var routing = data ? pick(data, "routing") : null;
    var privacy = detectHostPrivacyMode(data);
    var hostEmail = String(
      (parsed && parsed.hostAccount) ||
      (routing && pick(routing, "host_account_email", "hostAccountEmail")) ||
      (parsed && parsed.hostQuota && pick(parsed.hostQuota, "account_email", "accountEmail")) ||
      ""
    ).trim();
    var maskedHost = hostEmail ? (privacy && hostEmail.indexOf("@") > 0 ? maskHudEmail(hostEmail) : hostEmail) : "";

    if (maskedHost && parsed && (parsed.hostDisabled || parsed.hostExcluded)) {
      maskedHost = tHud(parsed.hostDisabled ? "hostDisabled" : "hostExcluded") + " · " + maskedHost;
    }
    var hostVis = Boolean(showHost && maskedHost);
    if (hostVis) {
      setTextIfChanged(panel.hostRow.val, maskedHost);
      panel.hostRow.row.title = maskedHost;
    } else {
      setTextIfChanged(panel.hostRow.val, "");
      panel.hostRow.row.title = "";
    }
    setClassFlag(panel.hostRow.row, "is-hidden", !hostVis);

    var hostQ = showQuota ? resolveSidebarHostQuotaState(data, parsed) : null;
    state.lastHostQuotaState = hostQ;
    var activePool = hostQ && hostQ.activePool;
    var quotaVis = Boolean(showQuota && activePool && (activePool.fiveHour || activePool.weekly));
    setClassFlag(panel.quotaBtn, "is-hidden", !quotaVis);
    if (quotaVis) {
      populateInlineDualQuota(panel.quotaPair, activePool, "", "");
      panel.quotaBtn.title = tHud("quotaClickTip");
    }
    var anyAcc = hostVis || quotaVis;
    setClassFlag(panel.accSec, "is-hidden", !anyAcc);
    return { any: anyAcc, hasQuota: quotaVis, maskedHost: maskedHost };
  }

  function hideSidebarPanel() {
    state.lastHostQuotaState = null;
    if (state.sidebarPanel) setClassFlag(state.sidebarPanel.root, "is-hidden", true);
  }

  function renderSidebarPanel(e, data, parsed) {
    var cfg = parsed && parsed.sidebar;
    var hasCfgItems = Boolean(cfg && (
      pick(cfg, "show_pool_quota", "showPoolQuota") ||
      pick(cfg, "show_host_account", "showHostAccount") ||
      pick(cfg, "show_account_quota", "showAccountQuota")
    ));
    var userHidden = Boolean(parsed.hidden || !cfg || !cfg.enabled || !hasCfgItems);
    syncSidebarLauncher(userHidden);
    if (userHidden) {
      hideSidebarPanel();
      return false;
    }
    if (!mountSidebarPanelIfNeeded() || !state.sidebarPanel) {
      state.lastHostQuotaState = null;
      return false;
    }
    var panel = state.sidebarPanel;
    var hasPool = renderSidebarPoolSection(panel, cfg, parsed.families, parsed.active, parsed.threshold);
    var accState = renderSidebarAccountSection(panel, cfg, data, parsed);
    setTextIfChanged(panel.titleEl, tHud(hasPool ? "sbPoolTitle" : "sbHostTitle"));
    if (!hasPool) {
      setTextIfChanged(panel.statusText, accState.maskedHost || "");
    }
    var visible = hasPool || accState.any;
    var expanded = Boolean(cfg.expanded);
    setClassFlag(panel.root, "is-collapsed", !expanded);
    if (panel.bodyWrap) panel.bodyWrap.setAttribute("aria-hidden", String(!expanded));
    panel.toggle.setAttribute("aria-expanded", String(expanded));
    panel.toggle.title = tHud(expanded ? "sbCollapse" : "sbExpand");
    panel.toggle.setAttribute("aria-label", panel.toggle.title);
    if ((!expanded || !hasPool) && e.poolAnchor === panel.poolBtn) closePoolDetails(e);
    if ((!expanded || !accState.hasQuota) && e.quotaPop && e.quotaPop.getAttribute("data-sb-anchor") === "1") closeAllHudPopovers();
    setClassFlag(panel.divider, "is-hidden", !(hasPool && accState.any));
    setClassFlag(panel.root, "is-hidden", !visible);
    if (visible) syncPortalTheme(panel.root);
    alignSidebarLauncher();
    return visible && hasPool;
  }

  function destroySidebarPanel() {
    state.lastHostQuotaState = null;
    if (state.sidebarLauncher) {
      if (state.sidebarLauncher.ro) state.sidebarLauncher.ro.disconnect();
      if (state.sidebarLauncher.btn.parentNode) state.sidebarLauncher.btn.parentNode.removeChild(state.sidebarLauncher.btn);
      state.sidebarLauncher = null;
    }
    if (state.sidebarPanel && state.sidebarPanel.root.parentNode) {
      state.sidebarPanel.root.parentNode.removeChild(state.sidebarPanel.root);
    }
    state.sidebarPanel = null;
    removeAllByAttr(HUD_SIDEBAR_ATTR);
    removeAllByAttr("data-studio-hud-sb-launcher");
  }

  function defaultSidebarPrefs() {
    return {
      enabled: true, show_pool_quota: true, pool_family: "both", pool_window: "",
      show_pool_members: true, show_host_account: true, show_account_quota: true
    };
  }

  function readCurrentDisplayPrefs() {
    var cur = state.lastPoolPrefs || {};
    // 自定义布局中省略的布尔字段代表关闭，缺省模型族代表跟随当前模型。
    var sb = cur.sidebar ? Object.assign({}, cur.sidebar) : defaultSidebarPrefs();
    return { hidden: Boolean(cur.hidden), sidebar: sb };
  }

  function commitDisplayPrefs(next) {
    var sb = next.sidebar;
    var hasAny = Boolean(sb && (sb.show_pool_quota || sb.show_host_account || sb.show_account_quota));
    var hidden = Boolean(next.hidden) || !sb.enabled || !hasAny;
    var payload = {
      hide_pool_quota: hidden,
      pool_sidebar: hidden ? readCurrentDisplayPrefs().sidebar : sb
    };
    // 乐观更新本地快照，让左侧卡片零延迟反馈，再经 Bridge 持久化并由 Studio 广播同步。
    if (state.metrics && typeof state.metrics === "object") {
      var prevPool = pick(state.metrics, "pool_quota", "poolQuota") || {};
      state.metrics = Object.assign({}, state.metrics, {
        pool_quota: Object.assign({}, prevPool, {
          hidden: payload.hide_pool_quota,
          sidebar: payload.pool_sidebar
        })
      });
      cancelPendingRenderRaf();
      renderMetrics(state.metrics);
    }
    if (typeof callBridge !== "function") return;
    callBridge("save_display_prefs", payload, 8000).catch(function () {
      if (!state.unmounted) showToast(tHud("cfgSaveFailed"));
    }).then(function () {
      if (!state.unmounted) requestMetrics(true);
    });
  }

  function createCfgCheckIcon() {
    var svg = svgEl("svg", {
      width: 10,
      height: 10,
      viewBox: "0 0 12 12",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    svg.appendChild(svgEl("path", { d: "M2.5 6.3 5 8.8 9.6 3.4" }));
    return svg;
  }

  function createCfgSegment(options, value, onSelect) {
    var seg = el("div", "agy-studio-hud-cfg-seg");
    options.forEach(function (opt) {
      var active = opt.value === value;
      var btn = el("button", "agy-studio-hud-cfg-seg-btn" + (active ? " is-active" : ""), opt.label);
      btn.type = "button";
      btn.setAttribute("aria-pressed", active ? "true" : "false");
      btn.addEventListener("click", function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        if (!active) onSelect(opt.value);
      });
      seg.appendChild(btn);
    });
    return seg;
  }

  function createCfgCheckOption(label, active, onToggle) {
    var btn = el("button", "agy-studio-hud-cfg-option" + (active ? " is-active" : ""));
    btn.type = "button";
    btn.setAttribute("aria-pressed", active ? "true" : "false");
    var box = el("span", "agy-studio-hud-cfg-check");
    box.appendChild(createCfgCheckIcon());
    btn.appendChild(box);
    btn.appendChild(el("span", "agy-studio-hud-cfg-opt-text", label));
    btn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      onToggle(!active);
    });
    return btn;
  }

  function createCfgSettingRow(label, controlEl) {
    var row = el("div", "agy-studio-hud-cfg-kv");
    row.appendChild(el("span", "agy-studio-hud-cfg-kv-label", label));
    row.appendChild(controlEl);
    return row;
  }

  function renderSidebarSettingsBody(body, prefs) {
    var sb = prefs.sidebar;
    var patchSb = function (p) {
      var nextSb = Object.assign({}, sb, p, { enabled: true });
      commitDisplayPrefs({ hidden: false, sidebar: nextSb });
    };

    var contentSec = el("div", "agy-studio-hud-cfg-section");
    contentSec.appendChild(el("div", "agy-studio-hud-cfg-section-title", tHud("cfgContentLabel")));
    var grid = el("div", "agy-studio-hud-cfg-options");
    grid.appendChild(createCfgCheckOption(tHud("cfgItemPool"), Boolean(sb.show_pool_quota), function (v) { patchSb({ show_pool_quota: v }); }));
    grid.appendChild(createCfgCheckOption(tHud("cfgItemHost"), Boolean(sb.show_host_account), function (v) { patchSb({ show_host_account: v }); }));
    grid.appendChild(createCfgCheckOption(tHud("cfgItemHostQuota"), Boolean(sb.show_account_quota), function (v) { patchSb({ show_account_quota: v }); }));
    contentSec.appendChild(grid);
    body.appendChild(contentSec);

    if (sb.show_pool_quota) {
      var poolSec = el("div", "agy-studio-hud-cfg-section agy-studio-hud-cfg-pool-rows");
      poolSec.appendChild(createCfgSettingRow(tHud("cfgFamilyLabel"), createCfgSegment([
        { value: "both", label: tHud("cfgBoth") },
        { value: "", label: tHud("cfgFollow") },
        { value: "gemini", label: tHud("usageFamilyGemini") },
        { value: "claude", label: tHud("usageFamilyClaude") }
      ], sb.pool_family || "", function (v) { patchSb({ pool_family: v }); })));
      poolSec.appendChild(createCfgSettingRow(tHud("cfgWindowLabel"), createCfgSegment([
        { value: "", label: tHud("cfgWinBoth") },
        { value: "5h", label: tHud("usageFiveHourShort") },
        { value: "weekly", label: tHud("usageWeeklyShort") }
      ], sb.pool_window || "", function (v) { patchSb({ pool_window: v }); })));
      poolSec.appendChild(createCfgSettingRow(tHud("cfgMembers"), createCfgSegment([
        { value: "on", label: tHud("cfgVisibleOn") },
        { value: "off", label: tHud("cfgVisibleOff") }
      ], sb.show_pool_members ? "on" : "off", function (v) { patchSb({ show_pool_members: v === "on" }); })));
      body.appendChild(poolSec);
    }
  }

  function renderDisplaySettingsContent() {
    var pop = state.displaySettingsPop;
    if (!pop) return;
    var prefs = readCurrentDisplayPrefs();
    var signature = JSON.stringify([prefs, state.language]);
    if (pop.prefsSignature === signature) return;
    pop.prefsSignature = signature;
    pop.setAttribute("aria-label", tHud("cfgTitleSidebar"));
    while (pop.firstChild) pop.removeChild(pop.firstChild);

    var head = el("div", "agy-studio-hud-cfg-head");
    head.appendChild(el("span", "agy-studio-hud-cfg-title", tHud("cfgTitleSidebar")));
    head.appendChild(createCfgSegment([
      { value: "compact", label: tHud("cfgStateCollapse") },
      { value: "expanded", label: tHud("cfgStateExpand") }
    ], prefs.sidebar.expanded ? "expanded" : "compact", function (mode) {
      commitDisplayPrefs({
        hidden: false,
        sidebar: Object.assign({}, prefs.sidebar, { enabled: true, expanded: mode === "expanded" })
      });
    }));
    pop.appendChild(head);

    var body = el("div", "agy-studio-hud-cfg-body");
    renderSidebarSettingsBody(body, prefs);
    pop.appendChild(body);

    var foot = el("div", "agy-studio-hud-cfg-foot");
    var hintWrap = el("span", "agy-studio-hud-cfg-hint");
    var dot = el("span", "agy-studio-hud-cfg-sync-dot");
    dot.setAttribute("aria-hidden", "true");
    hintWrap.appendChild(dot);
    hintWrap.appendChild(el("span", "", tHud("cfgSyncHint")));
    var hideBtn = el("button", "agy-studio-hud-cfg-hide", tHud("cfgHideSidebar"));
    hideBtn.type = "button";
    hideBtn.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      commitDisplayPrefs({ hidden: true, sidebar: prefs.sidebar });
      closeDisplaySettingsPopover();
    });
    foot.appendChild(hintWrap);
    foot.appendChild(hideBtn);
    pop.appendChild(foot);
  }

  function alignDisplaySettingsPopover() {
    var pop = state.displaySettingsPop;
    var anchor = state.displaySettingsAnchor;
    if (!pop || !anchor) return;
    var card = state.sidebarPanel && state.sidebarPanel.root;
    var rect = (card && typeof card.getBoundingClientRect === "function") ? card.getBoundingClientRect() : anchor.getBoundingClientRect();
    var vw = window.innerWidth || 800;
    var vh = window.innerHeight || 700;
    var width = Math.min(300, vw - 16);
    pop.style.width = width + "px";
    pop.style.left = Math.round(Math.max(8, Math.min(rect.left, vw - width - 8))) + "px";
    var above = rect.top > vh - rect.bottom;
    pop.style.top = above ? "auto" : Math.round(rect.bottom + 8) + "px";
    pop.style.bottom = above ? Math.round(vh - rect.top + 8) + "px" : "auto";
    pop.style.maxHeight = Math.max(0, (above ? rect.top : vh - rect.bottom) - 16) + "px";
  }

  function openDisplaySettingsPopover(anchor) {
    var wasSame = Boolean(state.displaySettingsPop && state.displaySettingsPop.classList.contains("is-open") && state.displaySettingsAnchor === anchor);
    closeAllHudPopovers();
    if (wasSame) return;
    if (!state.displaySettingsPop) {
      var pop = el("div", "agy-studio-hud-popover agy-studio-hud-cfg-pop");
      pop.setAttribute("role", "dialog");
      pop.setAttribute("data-studio-hud-portal", "1");
      state.displaySettingsPop = pop;
    }
    state.displaySettingsAnchor = anchor;
    anchor.setAttribute("aria-expanded", "true");
    if (state.displaySettingsPop.parentNode !== document.body) {
      document.body.appendChild(state.displaySettingsPop);
    }
    syncPortalTheme(state.displaySettingsPop);
    renderDisplaySettingsContent();
    alignDisplaySettingsPopover();
    setHudPopoverOpen(state.displaySettingsPop, true);
  }

  function closeDisplaySettingsPopover() {
    if (state.displaySettingsAnchor) {
      state.displaySettingsAnchor.setAttribute("aria-expanded", "false");
      state.displaySettingsAnchor = null;
    }
    if (state.displaySettingsPop) {
      setHudPopoverOpen(state.displaySettingsPop, false);
    }
  }

  function refreshDisplaySettingsPopoverIfOpen() {
    if (state.displaySettingsPop && state.displaySettingsPop.classList.contains("is-open")) {
      if (!state.sidebarPanel || !state.sidebarPanel.root.isConnected || state.sidebarPanel.root.classList.contains("is-hidden")) {
        closeDisplaySettingsPopover();
        return;
      }
      renderDisplaySettingsContent();
      alignDisplaySettingsPopover();
    }
  }

  function destroyDisplaySettingsPopover() {
    closeDisplaySettingsPopover();
    if (state.displaySettingsPop && state.displaySettingsPop.parentNode) {
      state.displaySettingsPop.parentNode.removeChild(state.displaySettingsPop);
    }
    state.displaySettingsPop = null;
  }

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
        return tHud("routeRetried", { reason: shortReason, count: count }).trim();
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
    return tHud("routeRetried", { reason: out, count: retry[1] }).trim();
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

  function renderTurnTokens(e, perfData, isStreaming) {
    var inTok = numVal(pick(perfData, "input_tokens", "inputTokens"), 0);
    var outTok = numVal(pick(perfData, "output_tokens", "outputTokens"), 0);
    var cacheRead = numVal(pick(perfData, "cache_read_tokens", "cacheReadTokens"), 0);
    var cacheWrite = numVal(pick(perfData, "cache_write_tokens", "cacheWriteTokens"), 0);
    var reasTok = numVal(pick(perfData, "reasoning_tokens", "reasoningTokens"), 0);

    var promptTotal = inTok + cacheRead + cacheWrite;
    var inTitle = promptTotal > 0 ? tHud("inTitleFmt", { uncached: formatTokens(inTok), cr: formatTokens(cacheRead), cw: formatTokens(cacheWrite) }) : "";
    setKVItem(e.inKV, promptTotal > 0 ? formatTokens(promptTotal) : "-", inTitle, promptTotal <= 0);

    var outTitle = reasTok > 0 ? tHud("outThinking", { val: formatTokens(reasTok) }) : "";
    setKVItem(e.outKV, outTok > 0 ? formatTokens(outTok) : "-", outTitle, outTok <= 0);
    setClassFlag(e.outKV.val, "is-live", isStreaming && outTok > 0);

    var cacheSumText = "-";
    var cacheTip = "";
    var cacheTone = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var hitRate = Math.round((cacheRead / promptTotal) * 100);
      cacheTip = tHud("cacheHitShort", { cr: formatTokens(cacheRead) }) + (cacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(cacheWrite) }) : "");
      cacheSumText = hitRate + "%·" + formatTokens(cacheRead);
      cacheTone = hitRate >= 70 ? "ok" : (hitRate < 30 ? "warn" : "");
      setKVItem(e.cacheKV, cacheSumText, cacheTip, false);
    } else if (cacheWrite > 0) {
      var writeText = tHud("cacheWriteLabel", { val: formatTokens(cacheWrite) });
      cacheTip = tHud("turnCacheWriteTip", { val: formatTokens(cacheWrite) });
      cacheSumText = writeText;
      setKVItem(e.cacheKV, writeText, cacheTip, false);
    } else {
      setKVItem(e.cacheKV, "-", "", true);
    }
    applyQuotaTone(e.cacheKV.val, cacheTone);
    return { inTok, outTok, cacheRead, cacheWrite, reasTok, promptTotal, inTitle, outTitle, cacheSumText, cacheTip };
  }

  function syncMetricsTotals(e, usageDisplay, usageTip, costDisplay, costTip) {
    var hasUsage = Boolean(usageDisplay && usageDisplay !== "-");
    var hasCost = Boolean(costDisplay && costDisplay !== "-");
    setKVItem(e.usageKV, usageDisplay || "-", usageTip || "", !hasUsage);
    setClassFlag(e.usageKV.wrap, "is-hidden", !hasUsage);
    setKVItem(e.costKV, costDisplay || "-", costTip || "", !hasCost);
    setClassFlag(e.costKV.wrap, "is-hidden", !hasCost);
    setClassFlag(e.metricsTotals, "is-hidden", !hasUsage && !hasCost);
  }

  function renderUsageTotals(e, perfData, turn) {
    var { promptTotal, outTok } = turn;
    var estCost = pick(perfData, "estimated_cost_usd", "estimatedCostUsd", "cost_usd", "costUsd");
    var sessCost = pick(perfData, "session_cost_usd", "sessionCostUsd");
    var sessTokens = numVal(pick(perfData, "session_total_tokens", "sessionTotalTokens"), 0);
    var displayUsage = sessTokens > 0 ? sessTokens : (promptTotal + outTok);
    var usageTip = sessTokens > 0 ? tHud("usageSessTip", { val: formatTokens(sessTokens) }) : (displayUsage > 0 ? tHud("usageTurnTip") : "");
    var usageDisplay = displayUsage > 0 ? formatTokens(displayUsage) : "-";

    var estCostNum = estCost !== undefined ? numVal(estCost, 0) : 0;
    var sessCostNum = sessCost !== undefined ? numVal(sessCost, 0) : 0;
    var costDisplay = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    var costTip = (estCostNum > 0 ? tHud("turnCost", { val: formatCost(estCostNum) }) : "") + (estCostNum > 0 && sessCostNum > 0 ? " · " : "") + (sessCostNum > 0 ? tHud("sessionCost", { val: formatCost(sessCostNum) }) : "");
    syncMetricsTotals(e, usageDisplay, usageTip, costDisplay, costTip);
    return { sessTokens, usageDisplay, costDisplay, estCostNum, sessCostNum };
  }

  function renderTokenTrace(e, perfData, turn, sessTokens, isStreaming) {
    var { inTok, outTok, cacheRead, cacheWrite, reasTok, promptTotal, inTitle, outTitle, cacheTip } = turn;
    var sessIn = numVal(pick(perfData, "session_input_tokens", "sessionInputTokens"), 0);
    var sessOut = numVal(pick(perfData, "session_output_tokens", "sessionOutputTokens"), 0);
    var sessCacheRead = numVal(pick(perfData, "session_cache_read_tokens", "sessionCacheReadTokens"), 0);
    var sessCacheWrite = numVal(pick(perfData, "session_cache_write_tokens", "sessionCacheWriteTokens"), 0);
    var sessReas = numVal(pick(perfData, "session_reasoning_tokens", "sessionReasoningTokens"), 0);
    if (sessTokens <= 0 && sessIn === 0 && sessOut === 0 && sessCacheRead === 0 && sessCacheWrite === 0 && (promptTotal > 0 || outTok > 0)) {
      sessIn = inTok;
      sessOut = outTok;
      sessCacheRead = cacheRead;
      sessCacheWrite = cacheWrite;
      sessReas = reasTok;
    }
    var sessPromptTotal = sessIn + sessCacheRead + sessCacheWrite;

    var turnInNote = (promptTotal > 0 && inTok > 0 && (cacheRead > 0 || cacheWrite > 0)) ? tHud("uncachedNote", { val: formatTokens(inTok) }) : "";
    var sessInNote = (sessPromptTotal > 0 && sessIn > 0 && (sessCacheRead > 0 || sessCacheWrite > 0)) ? tHud("uncachedNote", { val: formatTokens(sessIn) }) : "";
    var sessInTitle = sessPromptTotal > 0 ? tHud("inTitleFmt", { uncached: formatTokens(sessIn), cr: formatTokens(sessCacheRead), cw: formatTokens(sessCacheWrite) }) : "";
    setTraceCell(e.mxInput.turn, promptTotal > 0 ? formatTokens(promptTotal) : "-", turnInNote, "", inTitle);
    setTraceCell(e.mxInput.sess, sessPromptTotal > 0 ? formatTokens(sessPromptTotal) : "-", sessInNote, "", sessInTitle);

    var turnCacheVal = "-";
    var turnCacheNote = "";
    var turnCacheTone = "";
    if (cacheRead > 0 && promptTotal > 0) {
      var turnHitPct = Math.round((cacheRead / promptTotal) * 100);
      turnCacheVal = formatTokens(cacheRead);
      turnCacheNote = cacheWrite > 0 ? tHud("cacheHitPctWriteNote", { pct: turnHitPct, cw: formatTokens(cacheWrite) }) : tHud("cacheHitPctNote", { pct: turnHitPct });
      turnCacheTone = "cache";
    } else if (cacheWrite > 0) {
      turnCacheVal = formatTokens(cacheWrite);
      turnCacheNote = tHud("cacheWriteOnlyNote");
    }
    var sessCacheVal = "-";
    var sessCacheNote = "";
    var sessCacheTip = "";
    var sessCacheTone = "";
    if (sessCacheRead > 0) {
      var sessHitRate = sessPromptTotal > 0 ? Math.round((sessCacheRead / sessPromptTotal) * 100) : 0;
      sessCacheVal = formatTokens(sessCacheRead);
      if (sessPromptTotal > 0) {
        sessCacheNote = sessCacheWrite > 0 ? tHud("cacheHitPctWriteNote", { pct: sessHitRate, cw: formatTokens(sessCacheWrite) }) : tHud("cacheHitPctNote", { pct: sessHitRate });
      } else if (sessCacheWrite > 0) {
        sessCacheNote = tHud("cacheWriteNote", { val: formatTokens(sessCacheWrite) });
      }
      sessCacheTip = tHud("cacheHitShort", { cr: formatTokens(sessCacheRead) }) +
        (sessCacheWrite > 0 ? tHud("cacheWriteSuffix", { cw: formatTokens(sessCacheWrite) }) : "") +
        (sessPromptTotal > 0 ? tHud("cacheHitRateSuffix", { pct: sessHitRate }) : "");
      sessCacheTone = "cache";
    } else if (sessCacheWrite > 0) {
      sessCacheVal = formatTokens(sessCacheWrite);
      sessCacheNote = tHud("cacheWriteOnlyNote");
      sessCacheTip = tHud("sessCacheWriteTip", { val: formatTokens(sessCacheWrite) });
    }
    setTraceCell(e.mxCache.turn, turnCacheVal, turnCacheNote, turnCacheTone, cacheTip);
    setTraceCell(e.mxCache.sess, sessCacheVal, sessCacheNote, sessCacheTone, sessCacheTip);

    var turnOutNote = reasTok > 0 ? tHud("thinkNote", { val: formatTokens(reasTok) }) : "";
    var sessOutNote = sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "";
    setTraceCell(e.mxOutput.turn, outTok > 0 ? formatTokens(outTok) : "-", turnOutNote, isStreaming && outTok > 0 ? "live" : "", outTitle);
    setTraceCell(e.mxOutput.sess, sessOut > 0 ? formatTokens(sessOut) : "-", sessOutNote, "", sessReas > 0 ? tHud("thinkNote", { val: formatTokens(sessReas) }) : "");
  }

  function setFoldMetricCell(node, text, muted, live) {
    if (!node) return;
    setTextIfChanged(node, text);
    setClassFlag(node, "is-muted", Boolean(muted));
    setClassFlag(node, "is-live", Boolean(live));
  }

  function renderFoldSummary(e, turn, latency, usage, isLiveDur) {
    var { promptTotal, outTok, cacheSumText } = turn;
    var { ttftValid, ttftText, durValid, durText, tpsValid, tpsText } = latency;
    var { usageDisplay, costDisplay } = usage;
    var hasIO = promptTotal > 0 || outTok > 0;
    setFoldMetricCell(e.foldSumIO, hasIO ? (promptTotal > 0 ? formatTokens(promptTotal) : "-") + " / " + (outTok > 0 ? formatTokens(outTok) : "-") : "-", !hasIO, false);
    setFoldMetricCell(e.foldSumCache, cacheSumText || "-", !cacheSumText || cacheSumText === "-", false);
    var ucParts = [];
    if (usageDisplay !== "-") ucParts.push(usageDisplay);
    if (costDisplay !== "-") ucParts.push(costDisplay);
    setFoldMetricCell(e.foldSumUsage, ucParts.length > 0 ? ucParts.join(" · ") : "-", ucParts.length === 0, false);
    setFoldMetricCell(e.foldSumTtft, ttftValid ? ttftText : "-", !ttftValid, false);
    setFoldMetricCell(e.foldSumDur, durValid ? durText : "-", !durValid, Boolean(isLiveDur));
    setFoldMetricCell(e.foldSumTps, tpsValid ? tpsText : "-", !tpsValid, false);
  }

  function renderSessionSummary(e, perfData, ctxData, turn, usage) {
    var { promptTotal, outTok } = turn;
    var { usageDisplay, estCostNum, sessCostNum } = usage;
    var sessSteps = numVal(pick(perfData, "session_steps_count", "sessionStepsCount"), 0);
    var sessReqs = numVal(pick(perfData, "session_request_count", "sessionRequestCount"), 0);
    var ctxSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var stepsText = "";
    var stepsTitle = "";
    var heroStepsSub = "";
    if (sessSteps > 0 && sessReqs > 0 && sessReqs !== sessSteps) {
      var stText = formatStepsLabel(sessSteps);
      var rqText = formatReqsLabel(sessReqs);
      stepsText = tHud("stepsBoth", { stepsText: formatTurnShortLabel(sessSteps), reqsText: formatReqsShortLabel(sessReqs) });
      stepsTitle = tHud("stepsBothTitle", { stepsText: stText, reqsText: rqText });
      heroStepsSub = stepsText;
    } else if (sessSteps > 0) {
      stepsText = formatTurnShortLabel(sessSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: sessSteps });
      heroStepsSub = formatStepsLabel(sessSteps);
    } else if (sessReqs > 0) {
      stepsText = formatReqsShortLabel(sessReqs);
      stepsTitle = tHud("reqsOnlyTitle", { count: sessReqs });
      heroStepsSub = stepsText;
    } else if (ctxSteps > 0) {
      stepsText = formatTurnShortLabel(ctxSteps);
      stepsTitle = tHud("stepsOnlyTitle", { count: ctxSteps });
      heroStepsSub = formatStepsLabel(ctxSteps);
    }
    setTextIfChanged(e.stepsTail, stepsText);
    setClassFlag(e.stepsTail, "is-hidden", !stepsText);
    e.stepsTail.title = stepsTitle;
    setTextIfChanged(e.popTotalUsage, usageDisplay);
    setClassFlag(e.popTotalUsage, "is-muted", usageDisplay === "-");
    var heroUsageSubText = heroStepsSub || (promptTotal > 0 ? tHud("turnUsage", { val: formatTokens(promptTotal + outTok) }) : "");
    setTextIfChanged(e.heroUsageSub, heroUsageSubText);
    setClassFlag(e.heroUsageSub, "is-hidden", !heroUsageSubText);
    var heroSessCostVal = sessCostNum > 0 ? formatCost(sessCostNum) : (estCostNum > 0 ? formatCost(estCostNum) : "-");
    setTextIfChanged(e.heroSessCost, heroSessCostVal);
    setClassFlag(e.heroSessCost, "is-muted", heroSessCostVal === "-");
    var hasTurnCost = estCostNum > 0;
    setTextIfChanged(e.heroTurnCostSub, hasTurnCost ? tHud("turnCost", { val: formatCost(estCostNum) }) : "");
    setClassFlag(e.heroTurnCostSub, "is-hidden", !hasTurnCost);
  }

  function buildHudTurnTpsTip(tpsNum, tpsFallback, tpsEstimated, genDurMs, e2eTpsNum) {
    if (tpsFallback) {
      return tHud("tpsAvgTip", { val: (tpsEstimated ? "≈" : "") + tpsNum.toFixed(1) });
    }
    var tip = tHud(tpsEstimated ? "tpsEstTip" : "tpsTip", { val: tpsNum.toFixed(1) });
    if (genDurMs > 0) {
      tip += tHud("tpsWindowSuffix", { win: (genDurMs / 1000).toFixed(3) + "s" });
    }
    if (e2eTpsNum > 0) {
      tip += tHud("tpsE2eSuffix", { e2e: e2eTpsNum.toFixed(1) });
    }
    return tip;
  }

  function buildHudSessionTpsTip(avgTpsNum, sessEst, exactP50, exactN, estP50, estN) {
    if (avgTpsNum <= 0) return "";
    if (exactN > 0 && estN > 0 && exactP50 > 0 && estP50 > 0) {
      return tHud("sessP50BothTip", {
        exact: exactP50.toFixed(1),
        en: exactN,
        est: estP50.toFixed(1),
        esn: estN
      });
    }
    if (exactN > 0 && exactP50 > 0) {
      return tHud("sessP50ExactTip", { val: exactP50.toFixed(1), n: exactN });
    }
    if (estN > 0 && estP50 > 0) {
      return tHud("sessP50EstTip", { val: estP50.toFixed(1), n: estN });
    }
    return tHud("sessAvgTpsTip", { val: (sessEst ? "≈" : "") + avgTpsNum.toFixed(1) });
  }

  function renderTurnLatency(e, perfData, isStreaming, liveStatus) {
    var ttft = pick(perfData, "first_token_ms", "firstTokenMs", "ttft_ms", "ttftMs");
    var ttftFallback = Boolean(pick(perfData, "first_token_fallback_used", "firstTokenFallbackUsed"));
    var tps = pick(perfData, "tokens_per_second", "tokensPerSecond", "tps");
    var tpsFallback = Boolean(pick(perfData, "tps_fallback_used", "tpsFallbackUsed"));
    var tpsEstimated = Boolean(pick(perfData, "tps_estimated", "tpsEstimated"));
    var genDurMs = numVal(pick(perfData, "generation_duration_ms", "generationDurationMs"), 0);
    var e2eTpsNum = numVal(pick(perfData, "end_to_end_tokens_per_second", "endToEndTokensPerSecond"), 0);
    var dur = pick(perfData, "duration_ms", "durationMs", "latency_ms", "latencyMs");
    var durFallback = Boolean(pick(perfData, "duration_fallback_used", "durationFallbackUsed"));
    var tpsValid = tps !== undefined && numVal(tps, 0) > 0;
    var ttftValid = ttft !== undefined && numVal(ttft, 0) > 0;
    var durValid = dur !== undefined && numVal(dur, 0) > 0;
    var tpsNum = numVal(tps, 0);
    var ttftNum = numVal(ttft, 0);
    var durNum = numVal(dur, 0);

    if (isStreaming && ttftFallback) {
      ttftValid = false;
      ttftFallback = false;
    }
    var ttftText = ttftValid ? (ttftFallback ? "~" : "") + formatCompactLatency(ttftNum) : "-";
    var tpsPrefix = tpsFallback ? "~" : (tpsEstimated ? "≈" : "");
    var tpsText = tpsValid ? tpsPrefix + formatCompactTps(tpsNum) : "-";
    var tpsTipText = tpsValid ? buildHudTurnTpsTip(tpsNum, tpsFallback, tpsEstimated, genDurMs, e2eTpsNum) : "";
    setKVItem(e.ttftKV, ttftText, ttftValid ? tHud(ttftFallback ? "ttftAvgTip" : "ttftTip", { val: formatDurationMs(ttftNum) }) : "", !ttftValid);
    setKVItem(e.tpsKV, tpsText, tpsTipText, !tpsValid);
    setClassFlag(e.tpsKV.val, "is-live", isStreaming && tpsValid && !tpsFallback);

    var durText = "-";
    var durRowText = "-";
    if (isStreaming || liveStatus.isHostLive) {
      syncLiveDurationAnchor(isStreaming ? perfData : null, isStreaming ? Math.max(0, durNum) : 0);
      var liveDurMs = readCurrentLiveDurationMs();
      durValid = true;
      durFallback = false;
      durText = formatLiveDurationCompact(liveDurMs);
      durRowText = formatLiveDurationPopover(liveDurMs);
      setKVItem(e.durKV, durText, tHud("liveElapsed", { val: durRowText }), false);
      setClassFlag(e.durKV.val, "is-live", true);
      state.liveLatencyBase = {
        hasTtft: ttftValid,
        ttftText: ttftText,
        hasTps: tpsValid,
        tpsText: tpsText
      };
      ensureLiveDurationTimer();
    } else {
      stopLiveDurationTimer();
      state.liveTimerAnchor = null;
      state.liveLatencyBase = null;
      durText = durValid ? (durFallback ? "~" : "") + formatCompactLatency(durNum) : "-";
      durRowText = durValid ? formatDurationMs(durNum) + (durFallback ? tHud("durAvgSuffix") : "") : "-";
      setKVItem(e.durKV, durText, durValid ? tHud(durFallback ? "durAvgTip" : "durTip", { val: formatDurationMs(durNum) }) : "", !durValid);
      setClassFlag(e.durKV.val, "is-live", false);
    }
    return {
      ttftValid, ttftFallback, ttftNum, ttftText, durValid, durFallback, durNum, durText,
      durRowText, tpsValid, tpsFallback, tpsEstimated, tpsNum, tpsText, tpsTipText
    };
  }

  function renderLatencyTrace(e, perfData, latency, isStreaming, liveStatus) {
    var { ttftValid, ttftFallback, ttftNum, durFallback, durValid, durNum, durRowText, tpsFallback, tpsEstimated, tpsValid, tpsNum, tpsTipText } = latency;
    var avgTtftNum = numVal(pick(perfData, "session_avg_first_token_ms", "sessionAvgFirstTokenMs"), 0);
    var avgDurNum = numVal(pick(perfData, "session_avg_duration_ms", "sessionAvgDurationMs"), 0);
    var avgTpsNum = numVal(pick(perfData, "session_avg_tokens_per_second", "sessionAvgTokensPerSecond"), 0);
    var sessTpsEst = Boolean(pick(perfData, "session_tps_estimated", "sessionTpsEstimated"));
    var exactP50 = numVal(pick(perfData, "session_exact_p50_tps", "sessionExactP50Tps"), 0);
    var exactN = numVal(pick(perfData, "session_exact_tps_samples", "sessionExactTpsSamples"), 0);
    var estP50 = numVal(pick(perfData, "session_estimated_p50_tps", "sessionEstimatedP50Tps"), 0);
    var estN = numVal(pick(perfData, "session_estimated_tps_samples", "sessionEstimatedTpsSamples"), 0);
    var sessTpsTip = buildHudSessionTpsTip(avgTpsNum, sessTpsEst, exactP50, exactN, estP50, estN);
    // 底栏只展示显式的会话汇总值，不使用下方详情里的旧版回退值。
    renderSessionAverages(e, avgTtftNum, avgDurNum, avgTpsNum, sessTpsEst, sessTpsTip);

    if (avgTtftNum <= 0 && ttftFallback && ttftValid) avgTtftNum = ttftNum;
    setTraceCell(e.mxTtft.turn, (ttftValid && !ttftFallback) ? formatDurationMs(ttftNum) : "-", "", "", (ttftValid && !ttftFallback) ? tHud("ttftTip", { val: formatDurationMs(ttftNum) }) : "");
    setTraceCell(e.mxTtft.sess, avgTtftNum > 0 ? formatDurationMs(avgTtftNum) : "-", "", "", avgTtftNum > 0 ? tHud("sessAvgTtftTip", { val: formatDurationMs(avgTtftNum) }) : "");

    if (avgDurNum <= 0 && !isStreaming && durFallback && durValid) avgDurNum = durNum;
    var isLiveDur = isStreaming || liveStatus.isHostLive;
    var durTurnDisplay = (durValid && !durFallback) ? formatDurationMs(durNum) : "-";
    if (isLiveDur && durRowText !== "-") durTurnDisplay = durRowText;
    var durTurnTip = isLiveDur
      ? (durTurnDisplay !== "-" ? tHud("liveElapsed", { val: durTurnDisplay }) : "")
      : ((durValid && !durFallback) ? tHud("durTip", { val: formatDurationMs(durNum) }) : "");
    setTraceCell(e.mxDur.turn, durTurnDisplay, "", isLiveDur ? "live" : "", durTurnTip);
    setTraceCell(e.mxDur.sess, avgDurNum > 0 ? formatDurationMs(avgDurNum) : "-", "", "", avgDurNum > 0 ? tHud("sessAvgDurTip", { val: formatDurationMs(avgDurNum) }) : "");

    if (avgTpsNum <= 0 && tpsFallback && tpsValid) {
      avgTpsNum = tpsNum;
      sessTpsEst = tpsEstimated;
      sessTpsTip = buildHudSessionTpsTip(avgTpsNum, sessTpsEst, exactP50, exactN, estP50, estN);
    }
    var turnTpsCell = (tpsValid && !tpsFallback) ? (tpsEstimated ? "≈" : "") + tpsNum.toFixed(1) + " t/s" : "-";
    var sessTpsCell = avgTpsNum > 0 ? (sessTpsEst ? "≈" : "") + avgTpsNum.toFixed(1) + " t/s" : "-";
    setTraceCell(e.mxTps.turn, turnTpsCell, "", isStreaming && tpsValid && !tpsFallback ? "live" : "", (tpsValid && !tpsFallback) ? tpsTipText : "");
    setTraceCell(e.mxTps.sess, sessTpsCell, "", "", avgTpsNum > 0 ? sessTpsTip : "");

    // 空闲态当底栏已显示显式会话均值时，顶眉第 2 行不再重复呈现降级兜底的 ~TTFT/~耗时/~速率。
    var hideIdleTtft = !isStreaming && !liveStatus.isHostLive && ttftFallback && avgTtftNum > 0;
    var hideIdleDur = !isStreaming && !liveStatus.isHostLive && durFallback && avgDurNum > 0;
    var hideIdleTps = !isStreaming && !liveStatus.isHostLive && tpsFallback && avgTpsNum > 0;
    setClassFlag(e.ttftKV.wrap, "is-hidden", hideIdleTtft);
    setClassFlag(e.durKV.wrap, "is-hidden", hideIdleDur);
    setClassFlag(e.tpsKV.wrap, "is-hidden", hideIdleTps);
    setClassFlag(e.mHair, "is-hidden", hideIdleTtft && hideIdleDur && hideIdleTps);
  }

  function syncPrivacyButtonState(active) {
    var e = state.els;
    if (!e || !e.privacyBtn || !e.privacySvg) {
      return;
    }
    var on = Boolean(active);
    setClassFlag(e.privacyBtn, "is-active", on);
    e.privacyBtn.setAttribute("aria-pressed", on ? "true" : "false");
    var tip = tHud(on ? "privacyDisableTitle" : "privacyEnableTitle");
    if (e.privacyBtn.title !== tip) {
      e.privacyBtn.title = tip;
      e.privacyBtn.setAttribute("aria-label", tip);
    }
    if (e.privacySvg.__hudPrivacyOn === on) {
      return;
    }
    e.privacySvg.__hudPrivacyOn = on;
    while (e.privacySvg.firstChild) {
      e.privacySvg.removeChild(e.privacySvg.firstChild);
    }
    if (on) {
      e.privacySvg.appendChild(svgEl("path", { d: "M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49" }));
      e.privacySvg.appendChild(svgEl("path", { d: "M14.084 14.158a3 3 0 0 1-4.242-4.242" }));
      e.privacySvg.appendChild(svgEl("path", { d: "M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143" }));
      e.privacySvg.appendChild(svgEl("path", { d: "m2 2 20 20" }));
      return;
    }
    e.privacySvg.appendChild(svgEl("path", { d: "M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" }));
    e.privacySvg.appendChild(svgEl("circle", { cx: 12, cy: 12, r: 3 }));
  }

  function toggleHudPrivacy() {
    var next = !detectHostPrivacyMode(state.metrics);
    state.manualPrivacy = next;
    state.lastHostPrivacy = next;
    writePrivacyPref(next);
    syncPrivacyButtonState(next);
    if (state.metrics) {
      renderMetrics(state.metrics);
    }
  }

  var hudSourceLabel = hudLabelLookup([
    "newChat", "syncing", "sourceGatewayLive", "sourceLiveSync", "sourceLocalEstimate", "sourceStreaming"
  ]);

  function renderMetrics(data) {
    if (!state.els || !data) {
      return;
    }
    var e = state.els;
    syncPrivacyButtonState(detectHostPrivacyMode(data));
    var ctxData = pick(data, "context", "breakdown");
    var perfData = pick(data, "performance", "metrics");
    var rootSrcKind = pick(data, "source_kind", "sourceKind") || "";
    var rawRootSrcLabel = pick(data, "source_label", "sourceLabel") || "";
    var rootSrcLabel = isHiddenOriginLabel(rawRootSrcLabel) ? "" : hudSourceLabel(rawRootSrcLabel);

    var curOptEntry = state.optimizeByConv.size > 0
      ? state.optimizeByConv.get(getOptimizeScopeKey(state.observedFooter))
      : null;
    if (!(curOptEntry && curOptEntry.optimizing) && e.optBtn && !e.optBtn.classList.contains("is-success") && !e.optBtn.classList.contains("is-error")) {
      syncOptimizeTooltip("idle");
    }
    if (typeof syncOptimizePresetTriggerState === "function") {
      syncOptimizePresetTriggerState();
    }
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open") && typeof renderOptimizePresetPopover === "function") {
      renderOptimizePresetPopover();
    }

    // 1. 渲染底部上下文窗口环与比例摘要（已用/上限合并于底部圆环旁）
    var hasCtx = rootSrcKind !== "empty" && hasSnapshotFields(ctxData);
    renderContextRing(e, ctxData, perfData, hasCtx, rootSrcLabel, data);

    // 2. 渲染顶部外槽顶眉（全链路调度身份链 + 所属子代理 + 纯数字遥测轨）与折叠摘要
    var subagentsData = pick(data, "subagents");
    var activeSubCount = subagentsData ? Math.max(0, numVal(pick(subagentsData, "active_count", "activeCount"), 0)) : 0;
    var hostRunning = detectHostComposerRunning(state.observedFooter || findComposerFooter());
    state.lastHostRunning = hostRunning;
    var view = { data, ctxData, perfData, rootSrcKind, rootSrcLabel, hasCtx, subagentsData, activeSubCount, hostRunning };
    var hasPerf = rootSrcKind !== "empty" && hasSnapshotFields(perfData);
    if (!hasPerf) {
      renderWithoutPerformance(e, view);
    } else {
      renderPerformanceMetrics(e, view);
    }
    syncOctopus();
    syncPromptPrediction(view);
  }

  function applyEmptyQuotaAccount(e, data, quotaData, ctxData) {
    var rawQuotaEmail = String(pick(quotaData, "account_email", "accountEmail") || "").trim();
    var quotaEmail = detectHostPrivacyMode(data) ? maskHudEmail(rawQuotaEmail) : rawQuotaEmail;
    var quotaRelayed = Boolean(pick(quotaData, "is_relayed", "isRelayed"));
    setClassFlag(e.relayMark, "is-hidden", !(quotaRelayed && quotaEmail));
    setTextIfChanged(e.accountName, quotaEmail);
    setClassFlag(e.accountName, "is-hidden", !quotaEmail);
    setClassFlag(e.accountPill, "is-hidden", !quotaEmail);
    e.accountPill.title = quotaEmail;
    renderQuotaTelemetry(e, data, null, null, ctxData, "");
  }

  function renderWithoutPerformance(e, view) {
    var { data, ctxData, rootSrcKind, rootSrcLabel, hasCtx, subagentsData, activeSubCount, hostRunning } = view;
    stopLiveDurationTimer();
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    var dataConvId = sanitizeConvId(pick(data, "conversation_id", "conversationId") || "");
    var isUnboundNewChat = rootSrcKind === "empty" && !dataConvId && !state.lastConversationId;
    var emptyHasSubLive = !isUnboundNewChat && (activeSubCount > 0 || hostRunning);
    var subOnlyTokens = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "total_tokens", "totalTokens"), 0) : 0);
    var subOnlyCost = isUnboundNewChat ? 0 : (subagentsData ? numVal(pick(subagentsData, "estimated_cost_usd", "estimatedCostUsd"), 0) : 0);
    var hasRouting = rootSrcKind !== "empty" && hasSnapshotFields(data.routing);
    var quotaData = data ? pick(data, "quota") : null;
    var hasQuota = Boolean(quotaData && Array.isArray(quotaData.families) && quotaData.families.length > 0);
    var empty = isUnboundNewChat || (!hasCtx && !emptyHasSubLive && !hasRouting && subOnlyTokens <= 0 && subOnlyCost <= 0);
    var emptyStatus = resolveTopStatusDisplay({
      hasPerf: false,
      hasCtx: hasCtx,
      rootSrcKind: rootSrcKind,
      srcLabel: rootSrcLabel,
      activeSubagentCount: isUnboundNewChat ? 0 : activeSubCount,
      hostRunning: isUnboundNewChat ? false : hostRunning
    });
    applyTopStatusDisplay(e, emptyStatus, (emptyStatus.isSubagentLive || emptyStatus.isHostLive) ? "streaming" : "", emptyStatus.title, rootSrcLabel || emptyStatus.popBadge);
    renderRoutingTelemetry(e, data, null, ctxData, rootSrcKind, "");
    if (empty && hasQuota) {
      applyEmptyQuotaAccount(e, data, quotaData, ctxData);
    }
    renderPoolQuota(e, data);
    var isQuotaOnly = empty && hasQuota;
    setClassFlag(e.hud, "is-streaming", emptyHasSubLive);
    setClassFlag(e.hud, "is-empty", empty);
    setClassFlag(e.top, "is-streaming", emptyHasSubLive);
    setClassFlag(e.top, "is-empty", empty && !isQuotaOnly);
    setClassFlag(e.top, "is-quota-only", isQuotaOnly);
    renderSubagents(e, subagentsData, data);

    setKVItem(e.inKV, "-", "", true);
    setKVItem(e.outKV, "-", "", true);
    setClassFlag(e.outKV.val, "is-live", false);
    setKVItem(e.cacheKV, "-", "", true);
    applyQuotaTone(e.cacheKV.val, "");
    setKVItem(e.ttftKV, "-", "", true);
    setClassFlag(e.ttftKV.wrap, "is-hidden", false);
    setKVItem(e.durKV, "-", "", true);
    setClassFlag(e.durKV.wrap, "is-hidden", false);
    setClassFlag(e.durKV.val, "is-live", false);
    setKVItem(e.tpsKV, "-", "", true);
    setClassFlag(e.tpsKV.wrap, "is-hidden", false);
    setClassFlag(e.tpsKV.val, "is-live", false);
    setClassFlag(e.mHair, "is-hidden", false);
    syncMetricsTotals(
      e,
      subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-",
      subOnlyTokens > 0 ? tHud("subagentUsageTip", { val: formatTokens(subOnlyTokens) }) : "",
      subOnlyCost > 0 ? formatCost(subOnlyCost) : "-",
      subOnlyCost > 0 ? tHud("subagentCostTip", { val: formatCost(subOnlyCost) }) : ""
    );

    [e.foldSumIO, e.foldSumCache, e.foldSumTtft, e.foldSumDur, e.foldSumTps].forEach(function (cell) {
      setFoldMetricCell(cell, "-", true, false);
    });
    renderSessionAverages(e, 0, 0, 0);
    var subFoldParts = [];
    if (subOnlyTokens > 0) subFoldParts.push(formatTokens(subOnlyTokens));
    if (subOnlyCost > 0) subFoldParts.push(formatCost(subOnlyCost));
    setFoldMetricCell(e.foldSumUsage, subFoldParts.length > 0 ? subFoldParts.join(" · ") : "-", subFoldParts.length === 0, false);

    [e.mxInput, e.mxCache, e.mxOutput, e.mxTtft, e.mxDur, e.mxTps].forEach(function (row) {
      setTraceCell(row.turn, "-", "", "", "");
      setTraceCell(row.sess, "-", "", "", "");
    });
    var noPerfSteps = ctxData ? numVal(pick(ctxData, "steps_count", "stepsCount"), 0) : 0;
    var noPerfText = noPerfSteps > 0 ? formatTurnShortLabel(noPerfSteps) : "";
    setTextIfChanged(e.stepsTail, noPerfText);
    setClassFlag(e.stepsTail, "is-hidden", !noPerfText);
    e.stepsTail.title = noPerfSteps > 0 ? tHud("stepsOnlyTitle", { count: noPerfSteps }) : "";
    var subHeroUsage = subOnlyTokens > 0 ? formatTokens(subOnlyTokens) : "-";
    setTextIfChanged(e.popTotalUsage, subHeroUsage);
    setClassFlag(e.popTotalUsage, "is-muted", subHeroUsage === "-");
    var noPerfHeroSub = noPerfSteps > 0 ? formatStepsLabel(noPerfSteps) : "";
    setTextIfChanged(e.heroUsageSub, noPerfHeroSub);
    setClassFlag(e.heroUsageSub, "is-hidden", !noPerfHeroSub);
    var subHeroCost = subOnlyCost > 0 ? formatCost(subOnlyCost) : "-";
    setTextIfChanged(e.heroSessCost, subHeroCost);
    setClassFlag(e.heroSessCost, "is-muted", subHeroCost === "-");
    setTextIfChanged(e.heroTurnCostSub, "");
    setClassFlag(e.heroTurnCostSub, "is-hidden", true);
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }

  function renderPerformanceMetrics(e, view) {
    var { data, perfData, ctxData, rootSrcKind, rootSrcLabel, subagentsData } = view;
    var quotaBadge = String(pick(perfData, "quota_badge", "quotaBadge") || "").trim();
    var perfStatus = pick(perfData, "status") || "ok";
    var rawPerfSrcLabel = pick(perfData, "source_label", "sourceLabel") || pick(data, "source_label", "sourceLabel") || "";
    var perfSrcLabel = isHiddenOriginLabel(rawPerfSrcLabel) ? "" : (rawPerfSrcLabel || rootSrcLabel || tHud("currentSession"));
    var isStreaming = perfStatus === "streaming";
    var liveStatus = renderPerformanceStatus(e, view, perfStatus, perfSrcLabel, isStreaming);
    var turn = renderTurnTokens(e, perfData, isStreaming);
    var latency = renderTurnLatency(e, perfData, isStreaming, liveStatus);
    var usage = renderUsageTotals(e, perfData, turn);

    renderRoutingTelemetry(e, data, perfData, ctxData, rootSrcKind, quotaBadge);
    renderPoolQuota(e, data);
    renderSubagents(e, subagentsData, data);

    renderFoldSummary(e, turn, latency, usage, Boolean(e.durKV && e.durKV.val && e.durKV.val.classList.contains("is-live")));
    renderTokenTrace(e, perfData, turn, usage.sessTokens, isStreaming);
    renderLatencyTrace(e, perfData, latency, isStreaming, liveStatus);
    renderSessionSummary(e, perfData, ctxData, turn, usage);
    if (state.observedFooter) {
      updateCompactMode(state.observedFooter);
    }
  }

  function renderPerformanceStatus(e, view, perfStatus, perfSrcLabel, isStreaming) {
    var { hasCtx, rootSrcKind, rootSrcLabel, activeSubCount, hostRunning, perfData } = view;
    var errHint = pick(perfData, "error_hint", "errorHint") || "";
    var perfActionKind = String(pick(perfData, "action_kind", "actionKind") || "").trim().toLowerCase();
    var perfActionLabel = String(pick(perfData, "action_label", "actionLabel") || "").trim();
    var perfActionTarget = String(pick(perfData, "action_target", "actionTarget") || "").trim();
    var hasAnyLive = isStreaming || activeSubCount > 0 || (hostRunning && !TOP_ALERT_KEYS[perfStatus]);
    setClassFlag(e.hud, "is-streaming", hasAnyLive);
    setClassFlag(e.hud, "is-empty", false);
    setClassFlag(e.top, "is-streaming", hasAnyLive);
    setClassFlag(e.top, "is-empty", false);
    setClassFlag(e.top, "is-quota-only", false);

    var liveStatus = resolveTopStatusDisplay({
      hasPerf: true,
      hasCtx: hasCtx,
      rootSrcKind: rootSrcKind,
      status: perfStatus,
      srcLabel: perfSrcLabel,
      actionLabel: perfActionLabel,
      actionTarget: perfActionTarget,
      errHint: errHint,
      activeSubagentCount: activeSubCount,
      hostRunning: hostRunning
    });
    var chipAlertStatus = isStreaming
      ? (perfActionKind === "retrying" ? "retrying" : perfStatus)
      : ((liveStatus.isSubagentLive || liveStatus.isHostLive) ? "streaming" : perfStatus);
    applyTopStatusDisplay(
      e,
      liveStatus,
      chipAlertStatus,
      errHint || (isStreaming && perfActionTarget ? liveStatus.topText + " · " + perfActionTarget : liveStatus.title),
      hudSourceLabel(perfSrcLabel || rootSrcLabel)
    );
    return liveStatus;
  }

  function findComposerCard(footer) {
    if (footer && typeof footer.closest === "function") {
      var card = footer.closest(COMPOSER_CARD_SELECTOR);
      if (card) {
        return card;
      }
    }
    return document.querySelector(".surface-composer-card") || document.querySelector('[data-testid="agent-input-box"]');
  }

  function findComposerInput(footer) {
    var activeFooter = footer || findComposerFooter();
    var card = findComposerCard(activeFooter);
    var scopes = card ? [card, document] : [document];
    for (var s = 0; s < scopes.length; s++) {
      var list = scopes[s].querySelectorAll('[contenteditable="true"], textarea');
      var candidates = [];
      for (var i = 0; i < list.length; i++) {
        var candidate = list[i];
        if (!state.hudEl || !state.hudEl.contains(candidate)) {
          candidates.push(candidate);
        }
      }
      if (candidates.length > 0) {
        var active = document.activeElement;
        if (active && candidates.indexOf(active) !== -1) {
          return active;
        }
        return pickVisibleMatch(candidates);
      }
    }
    return null;
  }

  function readInputText(inputEl) {
    if (!inputEl) {
      return "";
    }
    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      return String(inputEl.value || "").trim();
    }
    var raw = typeof inputEl.innerText === "string" && inputEl.innerText !== "" ? inputEl.innerText : inputEl.textContent || "";
    return String(raw).replace(/[\u200B\uFEFF]/g, "").trim();
  }

  function hasComposerInputText(inputEl) {
    if (!inputEl) {
      return false;
    }
    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      return String(inputEl.value || "").trim().length > 0;
    }
    // 使用 textContent 快速判定，避免 MutationObserver 在含大量图片重绘的会话中触发 innerText 同步回流
    var raw = String(inputEl.textContent || "").replace(/[\u200B\uFEFF]/g, "").trim();
    return raw.length > 0;
  }

  function normalizeComparableInput(text) {
    return String(text || "")
      .replace(/[\u200B\uFEFF]/g, "")
      .replace(/\u00A0/g, " ")
      .replace(/\r\n?/g, "\n")
      .replace(/[ \t]+/g, " ")
      .replace(/\n{2,}/g, "\n")
      .trim();
  }

  function stripListMarkersForCompare(text) {
    return normalizeComparableInput(text)
      .split("\n")
      .map(function (line) {
        return line.replace(/^\s*(?:\d+[.)]|[-*•])\s+/, "").trim();
      })
      .filter(Boolean)
      .join("\n");
  }

  function isInputTextMatched(inputEl, targetText) {
    var actual = readInputText(inputEl);
    if (normalizeComparableInput(actual) === normalizeComparableInput(targetText)) {
      return true;
    }
    var actualStripped = stripListMarkersForCompare(actual);
    var targetStripped = stripListMarkersForCompare(targetText);
    return Boolean(targetStripped && actualStripped === targetStripped);
  }

  function hasSkillOrMentionAttr(node) {
    if (!node || typeof node.getAttribute !== "function") {
      return false;
    }
    return node.getAttribute("data-skill") !== null ||
      node.getAttribute("data-mention") !== null ||
      node.getAttribute("data-lexical-mention") !== null;
  }

  function hasMediaDescendant(rootNode) {
    if (!rootNode) {
      return false;
    }
    var list = rootNode.children && rootNode.children.length ? rootNode.children : rootNode.childNodes;
    if (!list) {
      return false;
    }
    for (var i = 0; i < list.length; i++) {
      var child = list[i];
      if (!child || (child.nodeType !== undefined && child.nodeType !== 1)) {
        continue;
      }
      var cTag = String(child.tagName || "").toUpperCase();
      if (cTag === "IMG" || cTag === "PICTURE" || cTag === "VIDEO" || cTag === "AUDIO" || cTag === "CANVAS") {
        return true;
      }
      if (typeof child.getAttribute === "function") {
        var cSrc = String(child.getAttribute("src") || "");
        if (/^(?:data:(?:image|video|audio)\/|blob:)/i.test(cSrc)) {
          return true;
        }
      }
      if (hasMediaDescendant(child)) {
        return true;
      }
    }
    return false;
  }

  function isImageOrMediaElement(node) {
    if (!node || (node.nodeType !== undefined && node.nodeType !== 1)) {
      return false;
    }
    if (typeof node.getAttribute === "function" && node.getAttribute("contenteditable") === "true") {
      return false;
    }
    var tag = String(node.tagName || "").toUpperCase();
    if (tag === "IMG" || tag === "PICTURE" || tag === "VIDEO" || tag === "AUDIO" || tag === "CANVAS") {
      return true;
    }
    if (typeof node.getAttribute === "function") {
      var srcAttr = String(node.getAttribute("src") || "");
      if (/^(?:data:(?:image|video|audio)\/|blob:)/i.test(srcAttr)) {
        return true;
      }
      var mediaType = String(node.getAttribute("data-attachment-type") || node.getAttribute("data-media-type") || "").toLowerCase();
      if (mediaType === "image" || mediaType === "video" || mediaType === "audio") {
        return true;
      }
      if (!hasSkillOrMentionAttr(node) && hasMediaDescendant(node)) {
        return true;
      }
    }
    return false;
  }

  function isChipElement(node) {
    if (!node || typeof node.getAttribute !== "function") {
      return false;
    }
    if (isImageOrMediaElement(node)) {
      return false;
    }
    if (node.getAttribute("data-lexical-decorator") === "true" ||
        node.getAttribute("contenteditable") === "false" ||
        hasSkillOrMentionAttr(node)) {
      if (typeof node.querySelector === "function" && node.querySelector('[contenteditable="true"]')) {
        return false;
      }
      var clean = String(node.textContent || "").replace(/[\u200B\uFEFF]/g, "").trim();
      return clean !== "";
    }
    return false;
  }

  function findInlineChipNodes(inputEl) {
    var chips = [];
    if (!inputEl || !inputEl.children) {
      return chips;
    }
    function walk(parent) {
      var list = parent.childNodes && parent.childNodes.length ? parent.childNodes : parent.children;
      if (!list) {
        return;
      }
      for (var i = 0; i < list.length; i++) {
        var child = list[i];
        if (!child || (child.nodeType !== undefined && child.nodeType !== 1)) {
          continue;
        }
        if (isChipElement(child)) {
          chips.push(child);
          continue;
        }
        walk(child);
      }
    }
    walk(inputEl);
    return chips;
  }

  var LEXICAL_STANDARD_TYPES = {
    root: true,
    paragraph: true,
    heading: true,
    quote: true,
    list: true,
    listitem: true,
    code: true,
    link: true,
    autolink: true,
    text: true,
    linebreak: true,
    tab: true
  };

  var LEXICAL_IGNORED_AUX_TYPES = {
    "ghost-text": true,
    artificial: true
  };

  function isLexicalMediaNode(nodeType, nodeJSON, domNode) {
    if (domNode && isImageOrMediaElement(domNode)) {
      return true;
    }
    var lower = String(nodeType || "").trim().toLowerCase();
    if (lower && !/(?:skill|mention|scope)/.test(lower)) {
      if (/^(?:inline[-_]?)?(?:image|img|media|photo|picture|screenshot|video|audio|canvas)(?:node)?$/.test(lower) ||
          /(?:image|screenshot|picture)/.test(lower)) {
        return true;
      }
    }
    if (nodeJSON && typeof nodeJSON === "object") {
      var containers = [nodeJSON, nodeJSON.data, nodeJSON.payload];
      var mediaKeys = ["src", "imageUrl", "imageSrc", "dataUrl", "base64", "imageData", "inlineData"];
      for (var c = 0; c < containers.length; c++) {
        var obj = containers[c];
        if (!obj || typeof obj !== "object") {
          continue;
        }
        var mime = typeof obj.mimeType === "string" ? obj.mimeType.trim().toLowerCase() : "";
        if (mime.indexOf("image/") === 0 || mime.indexOf("video/") === 0 || mime.indexOf("audio/") === 0) {
          return true;
        }
        for (var i = 0; i < mediaKeys.length; i++) {
          var v = obj[mediaKeys[i]];
          if (typeof v === "string" && v.trim() !== "") {
            return true;
          }
        }
      }
    }
    return false;
  }

  function cloneJSONValue(val) {
    try {
      return JSON.parse(JSON.stringify(val));
    } catch (_) {
      return val;
    }
  }

  function isValidLexicalEditor(ed) {
    if (!ed || typeof ed.getEditorState !== "function") {
      return false;
    }
    var hasUpdatePipeline = typeof ed.update === "function" && ed._nodes && typeof ed._nodes.get === "function";
    var hasSnapshotPipeline = typeof ed.parseEditorState === "function" && typeof ed.setEditorState === "function";
    return Boolean(hasUpdatePipeline || hasSnapshotPipeline);
  }

  function findLexicalEditor(inputEl) {
    if (!inputEl) {
      return null;
    }
    if (isValidLexicalEditor(inputEl.__lexicalEditor)) {
      return inputEl.__lexicalEditor;
    }
    try {
      var keys = Object.keys(inputEl);
      for (var i = 0; i < keys.length; i++) {
        if (keys[i].indexOf("__reactFiber$") === 0 || keys[i].indexOf("__reactInternalInstance$") === 0) {
          var fiber = inputEl[keys[i]];
          var depth = 0;
          while (fiber && depth < 24) {
            var sources = [fiber.memoizedProps, fiber.pendingProps, fiber.stateNode];
            for (var j = 0; j < sources.length; j++) {
              var src = sources[j];
              var ed = src && (src.editor || src.__lexicalEditor || (typeof src.getEditorState === "function" ? src : null));
              if (isValidLexicalEditor(ed)) {
                return ed;
              }
            }
            fiber = fiber.return;
            depth += 1;
          }
        }
      }
    } catch (_) {
      // 忽略 React Fiber 访问异常
    }
    return null;
  }

  function getLexicalChildrenList(elem) {
    var out = [];
    if (!elem || typeof elem.getFirstChild !== "function") {
      return out;
    }
    var cur = elem.getFirstChild();
    while (cur) {
      out.push(cur);
      cur = typeof cur.getNextSibling === "function" ? cur.getNextSibling() : null;
    }
    return out;
  }

  function cleanChipLabel(text) {
    return text.replace(/[\u200B\uFEFF\]\r\n]/g, " ").replace(/\s+/g, " ").trim();
  }

  function chipToken(idx, label) {
    return label ? ("[[CHIP_" + idx + ":" + label + "]]") : ("[[CHIP_" + idx + "]]");
  }

  function extractLexicalChipLabel(nodeJSON, fallbackLabel, liveTextContent) {
    var nodeType = nodeJSON && nodeJSON.type ? String(nodeJSON.type) : "";
    if (fallbackLabel) {
      return fallbackLabel;
    }
    var keys = ["skillName", "skill", "name", "label", "displayName", "title", "value", "slug", "id", "text"];
    var containers = [
      nodeJSON,
      nodeJSON && nodeJSON.data,
      nodeJSON && nodeJSON.payload,
      nodeJSON && Array.isArray(nodeJSON.children) ? nodeJSON.children[0] : null
    ];
    for (var c = 0; c < containers.length; c++) {
      var obj = containers[c];
      if (!obj || typeof obj !== "object") {
        continue;
      }
      for (var i = 0; i < keys.length; i++) {
        var v = obj[keys[i]];
        if (typeof v === "string" && v.trim() !== "" && v.trim() !== nodeType) {
          return cleanChipLabel(v);
        }
      }
    }
    if (typeof liveTextContent === "string") {
      var cleanLive = cleanChipLabel(liveTextContent);
      if (cleanLive && cleanLive !== nodeType && cleanLive !== "@contextScopeItemMention") {
        return cleanLive;
      }
    }
    return nodeType || "skill";
  }

  function appendLexicalChipToken(lineParts, chips, key, nodeJSON, domChips, liveTextContent) {
    var idx = chips.length;
    var fallback = domChips && domChips[idx]
      ? cleanChipLabel(String(domChips[idx].textContent || ""))
      : "";
    var label = extractLexicalChipLabel(nodeJSON, fallback, liveTextContent);
    var token = chipToken(idx, label);
    var prev = lineParts.length > 0 ? lineParts[lineParts.length - 1] : "";
    if (prev && !/[\s\n]$/.test(prev)) {
      lineParts.push(" ");
    }
    lineParts.push(token);
    chips.push({ index: idx, key: key || "", label: label, token: token, nodeJSON: cloneJSONValue(nodeJSON) });
  }

  function appendLexicalText(lineParts, text) {
    var cleanText = String(text).replace(/[\u200B\uFEFF]/g, "");
    if (cleanText && lineParts.length > 0 && /\[\[CHIP_\d+(?::[^\]\r\n]*)?\]\]$/.test(lineParts[lineParts.length - 1]) && !/^[\s\n,.!?;:，。！？；：、)]/.test(cleanText)) {
      lineParts.push(" ");
    }
    lineParts.push(cleanText);
  }

  function normalizeSerializedPrompt(text) {
    return text
      .replace(/[ \t]+\n/g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();
  }

  function readLiveLexicalBlocks(editor, liveRoot, domChips, parts) {
    function walkLiveInline(node, lineParts) {
      if (!node || typeof node.getType !== "function") {
        return;
      }
      var t = String(node.getType() || "");
      if (LEXICAL_IGNORED_AUX_TYPES[t]) {
        return;
      }
      if (t === "text") {
        if (!parts.textTemplate && typeof node.exportJSON === "function") {
          parts.textTemplate = cloneJSONValue(node.exportJSON());
          parts.textTemplate.text = "";
        }
        appendLexicalText(lineParts, typeof node.getTextContent === "function" ? node.getTextContent() : "");
        return;
      }
      if (t === "linebreak") {
        lineParts.push("\n");
        return;
      }
      if (t === "tab") {
        lineParts.push("\t");
        return;
      }
      if (!LEXICAL_STANDARD_TYPES[t]) {
        var nKey = typeof node.getKey === "function" ? node.getKey() : "";
        var liveDom = nKey && typeof editor.getElementByKey === "function" ? editor.getElementByKey(nKey) : null;
        if (isLexicalMediaNode(t, null, liveDom)) {
          if (nKey) {
            parts.preservedMediaKeys.push(nKey);
          }
          return;
        }
        var nJSON = typeof node.exportJSON === "function" ? node.exportJSON() : { type: t, version: 1 };
        if (isLexicalMediaNode(t, nJSON, liveDom)) {
          if (nKey) {
            parts.preservedMediaKeys.push(nKey);
          }
          return;
        }
        var nText = "";
        try {
          nText = typeof node.getTextContent === "function" ? node.getTextContent() : "";
        } catch (_) {
          nText = "";
        }
        appendLexicalChipToken(lineParts, parts.chips, nKey, nJSON, domChips, nText);
        return;
      }
      var kids = getLexicalChildrenList(node);
      for (var c = 0; c < kids.length; c++) {
        walkLiveInline(kids[c], lineParts);
      }
    }

    function walkLiveBlock(node) {
      if (!node || typeof node.getType !== "function") {
        return;
      }
      var t = String(node.getType() || "");
      if (t === "paragraph" && !parts.paraTemplate && typeof node.exportJSON === "function") {
        parts.paraTemplate = cloneJSONValue(node.exportJSON());
        parts.paraTemplate.children = [];
      }
      if (t === "list") {
        var listKids = getLexicalChildrenList(node);
        for (var l = 0; l < listKids.length; l++) {
          walkLiveBlock(listKids[l]);
        }
        return;
      }
      if (t === "paragraph" || t === "heading" || t === "quote" || t === "listitem" || t === "code") {
        var lp = [];
        var kids = getLexicalChildrenList(node);
        for (var k = 0; k < kids.length; k++) {
          walkLiveInline(kids[k], lp);
        }
        parts.blockLines.push(lp.join(""));
        return;
      }
      var fallbackParts = [];
      walkLiveInline(node, fallbackParts);
      if (fallbackParts.length > 0) {
        parts.blockLines.push(fallbackParts.join(""));
      }
    }

    var topNodes = getLexicalChildrenList(liveRoot);
    for (var r = 0; r < topNodes.length; r++) {
      walkLiveBlock(topNodes[r]);
    }
  }

  function readJSONLexicalBlocks(stateJSON, domChips, parts) {
    function walkInline(node, lineParts) {
      if (!node || typeof node !== "object") {
        return;
      }
      var t = String(node.type || "");
      if (t === "text") {
        if (!parts.textTemplate) {
          parts.textTemplate = cloneJSONValue(node);
          parts.textTemplate.text = "";
        }
        appendLexicalText(lineParts, node.text || "");
        return;
      }
      if (t === "linebreak") {
        lineParts.push("\n");
        return;
      }
      if (t === "tab") {
        lineParts.push("\t");
        return;
      }
      if (LEXICAL_IGNORED_AUX_TYPES[t]) {
        return;
      }
      if (!LEXICAL_STANDARD_TYPES[t]) {
        if (isLexicalMediaNode(t, node, null)) {
          return;
        }
        appendLexicalChipToken(lineParts, parts.chips, "", node, domChips, "");
        return;
      }
      if (Array.isArray(node.children)) {
        for (var c = 0; c < node.children.length; c++) {
          walkInline(node.children[c], lineParts);
        }
      }
    }

    function walkBlock(node) {
      if (!node || typeof node !== "object") {
        return;
      }
      var t = String(node.type || "");
      if (t === "paragraph" && !parts.paraTemplate) {
        parts.paraTemplate = cloneJSONValue(node);
        parts.paraTemplate.children = [];
      }
      if (t === "list" && Array.isArray(node.children)) {
        for (var l = 0; l < node.children.length; l++) {
          walkBlock(node.children[l]);
        }
        return;
      }
      if (LEXICAL_STANDARD_TYPES[t] && Array.isArray(node.children) && (t === "paragraph" || t === "heading" || t === "quote" || t === "listitem" || t === "code")) {
        var lp = [];
        for (var k = 0; k < node.children.length; k++) {
          walkInline(node.children[k], lp);
        }
        parts.blockLines.push(lp.join(""));
        return;
      }
      var fallbackParts = [];
      walkInline(node, fallbackParts);
      if (fallbackParts.length > 0) {
        parts.blockLines.push(fallbackParts.join(""));
      }
    }

    for (var r = 0; r < stateJSON.root.children.length; r++) {
      walkBlock(stateJSON.root.children[r]);
    }
  }

  function serializeLexicalWithChips(editor, domChips) {
    try {
      var editorState = editor.getEditorState();
      if (!editorState) {
        return null;
      }
      var parts = { chips: [], preservedMediaKeys: [], textTemplate: null, paraTemplate: null, blockLines: [] };

      var liveRoot = editorState._nodeMap && typeof editorState._nodeMap.get === "function"
        ? editorState._nodeMap.get("root")
        : null;
      var stateJSON = null;
      if (!liveRoot && typeof editorState.toJSON === "function") {
        stateJSON = editorState.toJSON();
      }

      if (liveRoot && typeof liveRoot.getFirstChild === "function" && typeof editorState.read === "function") {
        editorState.read(function () {
          readLiveLexicalBlocks(editor, liveRoot, domChips, parts);
        });
      } else if (stateJSON && stateJSON.root && Array.isArray(stateJSON.root.children)) {
        readJSONLexicalBlocks(stateJSON, domChips, parts);
      } else {
        return null;
      }

      return {
        text: normalizeSerializedPrompt(parts.blockLines.join("\n")),
        chips: parts.chips,
        lexicalSnapshot: {
          stateJSON: stateJSON,
          preservedMediaKeys: parts.preservedMediaKeys,
          textTemplate: parts.textTemplate || { detail: 0, format: 0, mode: "normal", style: "", type: "text", version: 1, text: "" },
          paraTemplate: parts.paraTemplate || { children: [], direction: "ltr", format: "", indent: 0, type: "paragraph", version: 1, textFormat: 0, textStyle: "" }
        }
      };
    } catch (_) {
      return null;
    }
  }

  function serializeInputWithChips(inputEl) {
    var domChips = findInlineChipNodes(inputEl);
    var lexicalEditor = findLexicalEditor(inputEl);
    if (lexicalEditor) {
      var lexResult = serializeLexicalWithChips(lexicalEditor, domChips);
      if (lexResult) {
        return lexResult;
      }
    }
    var hasMediaInInput = hasMediaDescendant(inputEl);
    if (!inputEl || (domChips.length === 0 && !hasMediaInInput)) {
      return { text: readInputText(inputEl), chips: [] };
    }
    var chipIndexMap = new Map();
    var records = [];
    for (var i = 0; i < domChips.length; i++) {
      var label = cleanChipLabel(String(domChips[i].textContent || ""));
      var token = chipToken(i, label);
      chipIndexMap.set(domChips[i], { index: i, label: label, token: token });
      records.push({ index: i, label: label, token: token });
    }

    var parts = [];
    var BLOCK_TAGS = { P: true, DIV: true, LI: true, BLOCKQUOTE: true, H1: true, H2: true, H3: true, H4: true, H5: true, H6: true };
    function walkSerialize(node) {
      if (!node) {
        return;
      }
      if (node.nodeType === 3) {
        parts.push(String(node.nodeValue || "").replace(/[\u200B\uFEFF]/g, ""));
        return;
      }
      if (node !== inputEl && isImageOrMediaElement(node)) {
        return;
      }
      if (chipIndexMap.has(node)) {
        var rec = chipIndexMap.get(node);
        var prev = parts.length > 0 ? parts[parts.length - 1] : "";
        if (prev && !/[\s\n]$/.test(prev)) {
          parts.push(" ");
        }
        parts.push(rec.token);
        parts.push(" ");
        return;
      }
      var tag = String(node.tagName || "").toUpperCase();
      if (tag === "BR") {
        parts.push("\n");
        return;
      }
      var isBlock = node !== inputEl && Boolean(BLOCK_TAGS[tag]);
      if (isBlock && parts.length > 0 && !/\n$/.test(parts[parts.length - 1])) {
        parts.push("\n");
      }
      var list = node.childNodes && node.childNodes.length ? node.childNodes : node.children;
      if (list && list.length > 0) {
        for (var j = 0; j < list.length; j++) {
          walkSerialize(list[j]);
        }
      } else if (typeof node.textContent === "string" && (!node.children || node.children.length === 0)) {
        parts.push(node.textContent.replace(/[\u200B\uFEFF]/g, ""));
      }
      if (isBlock && parts.length > 0 && !/\n$/.test(parts[parts.length - 1])) {
        parts.push("\n");
      }
    }
    walkSerialize(inputEl);
    return { text: normalizeSerializedPrompt(parts.join("")), chips: records };
  }

  function normalizeReturnedChipTokens(optimizedText, chips) {
    var out = String(optimizedText || "")
      .replace(/`(\[\[\s*CHIP_\d+(?:\s*[:：][^\]`\r\n]*)?\s*\]\])`/g, "$1")
      .trim();
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var looseRe = new RegExp("`?\\[\\[\\s*CHIP_" + i + "(?:\\s*[:：][^\\]`\\r\\n]*)?\\s*\\]\\]`?", "g");
      var foundCount = 0;
      out = out.replace(looseRe, function () {
        foundCount += 1;
        return foundCount === 1 ? chips[i].token : "";
      });
      if (foundCount > 1) {
        out = out.replace(/([^\s\n])[ \t]{2,}/g, "$1 ").trim();
      }
      if (foundCount === 0) {
        // 若模型意外删掉了原占位符（单 chip 场景下尤为常见），清理末尾可能出现的纯文本残留并补回占位符
        if (chips[i].label) {
          var escaped = chips[i].label.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
          out = out.replace(new RegExp("(?:\\s*(?:skill\\s*[:：]\\s*)?`?" + escaped + "`?\\s*)$", "i"), "").trim();
        }
        out = out ? (out + "\n" + chips[i].token) : chips[i].token;
      }
    }
    return out;
  }

  function extractSegmentsByChips(optimizedText, chips) {
    var text = normalizeReturnedChipTokens(optimizedText, chips);
    var cursor = 0;
    var segments = [];
    for (var i = 0; i < chips.length; i++) {
      var re = new RegExp("\\[\\[CHIP_" + i + "(?::[^\\]\\r\\n]*)?\\]\\]");
      var slice = text.slice(cursor);
      var m = re.exec(slice);
      if (!m) {
        return null;
      }
      segments.push(slice.slice(0, m.index));
      cursor += m.index + m[0].length;
    }
    segments.push(text.slice(cursor));
    if (segments.length > 0) {
      segments[0] = segments[0].replace(/^\s+/, "");
      segments[segments.length - 1] = segments[segments.length - 1].replace(/\s+$/, "");
    }
    return segments;
  }

  function focusInputSafely(inputEl) {
    if (!inputEl || typeof inputEl.focus !== "function") {
      return;
    }
    try {
      inputEl.focus({ preventScroll: true });
    } catch (_) {
      inputEl.focus();
    }
  }

  function collectEditableTextNodes(inputEl) {
    var nodes = [];
    if (!inputEl || typeof document.createTreeWalker !== "function" || typeof NodeFilter === "undefined") {
      return nodes;
    }
    try {
      var walker = document.createTreeWalker(inputEl, NodeFilter.SHOW_TEXT, null);
      var cur = walker.nextNode();
      while (cur) {
        var insideChip = false;
        var p = cur.parentNode;
        while (p && p !== inputEl) {
          if (isChipElement(p)) {
            insideChip = true;
            break;
          }
          p = p.parentNode;
        }
        if (!insideChip) {
          nodes.push(cur);
        }
        cur = walker.nextNode();
      }
    } catch (_) {
      // 忽略 TreeWalker 异常
    }
    return nodes;
  }

  function placeCaretAtEnd(inputEl) {
    try {
      var selAfter = typeof window.getSelection === "function" ? window.getSelection() : null;
      if (!selAfter || typeof document.createRange !== "function") {
        return;
      }
      var endRange = document.createRange();
      var textNodes = collectEditableTextNodes(inputEl);
      var lastText = textNodes.length > 0 ? textNodes[textNodes.length - 1] : null;
      var chips = findInlineChipNodes(inputEl);
      var lastChip = chips.length > 0 ? chips[chips.length - 1] : null;
      if (lastChip && (!lastText || (typeof lastChip.compareDocumentPosition === "function" && (lastChip.compareDocumentPosition(lastText) & 2)))) {
        endRange.setStartAfter(lastChip);
        endRange.collapse(true);
      } else if (lastText) {
        endRange.setStart(lastText, lastText.nodeValue ? lastText.nodeValue.length : 0);
        endRange.collapse(true);
      } else {
        endRange.selectNodeContents(inputEl);
        endRange.collapse(false);
      }
      selAfter.removeAllRanges();
      selAfter.addRange(endRange);
    } catch (_) {
      // 忽略选区调整失败
    }
  }

  function dispatchSyntheticInput(inputEl, text, usedEditorCommand) {
    if (!inputEl || typeof inputEl.dispatchEvent !== "function") {
      return;
    }
    try {
      inputEl.dispatchEvent(
        usedEditorCommand
          ? new InputEvent("input", { bubbles: true })
          : new InputEvent("input", {
              bubbles: true,
              cancelable: false,
              inputType: "insertText",
              data: text
            })
      );
    } catch (_) {
      if (typeof Event === "function") {
        inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      } else {
        inputEl.dispatchEvent({ type: "input", bubbles: true });
      }
    }
  }

  function dispatchSelectionChangeSync() {
    try {
      if (typeof Event === "function" && typeof document.dispatchEvent === "function") {
        document.dispatchEvent(new Event("selectionchange"));
      }
    } catch (_) {
      // 忽略 selectionchange 派发异常
    }
  }

  function selectAllInEditable(inputEl) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);
    var selection = typeof window.getSelection === "function" ? window.getSelection() : null;
    if (selection && typeof document.createRange === "function") {
      var range = document.createRange();
      range.selectNodeContents(inputEl);
      var textNodes = collectEditableTextNodes(inputEl);
      var chips = findInlineChipNodes(inputEl);
      if (chips.length === 0 && textNodes.length > 0) {
        var firstText = textNodes[0];
        var lastText = textNodes[textNodes.length - 1];
        range.setStart(firstText, 0);
        range.setEnd(lastText, lastText.nodeValue ? lastText.nodeValue.length : 0);
      }
      selection.removeAllRanges();
      selection.addRange(range);
    }

    var active = document.activeElement;
    var focusedInside = Boolean(active && (active === inputEl || (typeof inputEl.contains === "function" && inputEl.contains(active))));
    if (focusedInside && typeof document.execCommand === "function") {
      try {
        document.execCommand("selectAll", false, null);
        if (selection && selection.rangeCount > 0 && typeof inputEl.contains === "function") {
          var anchor = selection.anchorNode;
          var focus = selection.focusNode;
          if (!anchor || !focus || !inputEl.contains(anchor) || !inputEl.contains(focus)) {
            var safeRange = document.createRange();
            safeRange.selectNodeContents(inputEl);
            selection.removeAllRanges();
            selection.addRange(safeRange);
          }
        }
      } catch (_) {
        // 忽略 selectAll 执行异常
      }
    }

    dispatchSelectionChangeSync();
    return true;
  }

  function isFullEditableSelection(inputEl) {
    try {
      var selection = typeof window.getSelection === "function" ? window.getSelection() : null;
      if (!selection || selection.rangeCount === 0 || selection.isCollapsed) {
        return false;
      }
      if (typeof inputEl.contains === "function") {
        if (!selection.anchorNode || !selection.focusNode || !inputEl.contains(selection.anchorNode) || !inputEl.contains(selection.focusNode)) {
          return false;
        }
      }
      var expected = normalizeComparableInput(readInputText(inputEl));
      if (!expected) {
        return true;
      }
      return normalizeComparableInput(selection.toString()) === expected;
    } catch (_) {
      return false;
    }
  }

  function insertLinesViaExecCommand(text) {
    if (typeof document.execCommand !== "function") {
      return false;
    }
    var normalized = String(text || "").replace(/\r\n?/g, "\n");
    if (normalized === "") {
      return Boolean(document.execCommand("delete", false, null));
    }
    var lines = normalized.split("\n");
    var ok = true;
    if (lines[0] !== "") {
      ok = Boolean(document.execCommand("insertText", false, lines[0]));
    } else if (lines.length > 1) {
      document.execCommand("delete", false, null);
    }
    for (var i = 1; i < lines.length; i++) {
      var broke = document.execCommand("insertLineBreak", false, null);
      if (!broke) {
        document.execCommand("insertParagraph", false, null);
      }
      if (lines[i] !== "") {
        if (!document.execCommand("insertText", false, lines[i])) {
          ok = false;
        }
      }
    }
    return ok;
  }

  function tryPasteFallbackOnce(inputEl, text, lexicalData) {
    if (typeof ClipboardEvent !== "function" || typeof DataTransfer !== "function") {
      return false;
    }
    try {
      var payload = lexicalData ? JSON.stringify(lexicalData) : null;
      function dispatchPaste(bubbles) {
        var dt = new DataTransfer();
        if (lexicalData) {
          dt.setData("application/x-lexical-editor", payload);
        }
        dt.setData("text/plain", text);
        var evt = new ClipboardEvent("paste", {
          bubbles: bubbles,
          cancelable: true,
          clipboardData: dt
        });
        inputEl.dispatchEvent(evt);
        return Boolean(evt.defaultPrevented);
      }
      // 先仅向目标编辑器派发非冒泡 paste，避免同时命中外层 React/宿主的第二个 paste 监听器造成重复粘贴
      return dispatchPaste(false) || dispatchPaste(true);
    } catch (_) {
      return false;
    }
  }

  function buildRangeBetweenChips(inputEl, prevChip, nextChip) {
    if (typeof document.createRange !== "function") {
      return null;
    }
    var range = document.createRange();
    var textNodes = collectEditableTextNodes(inputEl);
    if (prevChip) {
      var firstAfter = null;
      for (var k = 0; k < textNodes.length; k++) {
        var afterPrev = typeof prevChip.compareDocumentPosition === "function" && (prevChip.compareDocumentPosition(textNodes[k]) & 4);
        var beforeNext = !nextChip || (typeof textNodes[k].compareDocumentPosition === "function" && (textNodes[k].compareDocumentPosition(nextChip) & 4));
        if (afterPrev && beforeNext) {
          firstAfter = textNodes[k];
          break;
        }
      }
      if (firstAfter) {
        range.setStart(firstAfter, 0);
      } else {
        range.setStartAfter(prevChip);
      }
    } else {
      var firstBefore = null;
      for (var i = 0; i < textNodes.length; i++) {
        if (!nextChip || (typeof textNodes[i].compareDocumentPosition === "function" && (textNodes[i].compareDocumentPosition(nextChip) & 4))) {
          firstBefore = textNodes[i];
          break;
        }
      }
      if (firstBefore) {
        range.setStart(firstBefore, 0);
      } else if (inputEl.firstChild && inputEl.firstChild !== nextChip && !isChipElement(inputEl.firstChild)) {
        range.setStart(inputEl.firstChild, 0);
      } else {
        range.setStart(inputEl, 0);
      }
    }

    if (nextChip) {
      var lastBefore = null;
      for (var m = textNodes.length - 1; m >= 0; m--) {
        var afterP = !prevChip || (typeof prevChip.compareDocumentPosition === "function" && (prevChip.compareDocumentPosition(textNodes[m]) & 4));
        var beforeN = typeof textNodes[m].compareDocumentPosition === "function" && (textNodes[m].compareDocumentPosition(nextChip) & 4);
        if (afterP && beforeN) {
          lastBefore = textNodes[m];
          break;
        }
      }
      if (lastBefore) {
        range.setEnd(lastBefore, lastBefore.nodeValue ? lastBefore.nodeValue.length : 0);
      } else {
        range.setEndBefore(nextChip);
      }
    } else {
      var lastAfter = null;
      for (var j = textNodes.length - 1; j >= 0; j--) {
        if (!prevChip || (typeof prevChip.compareDocumentPosition === "function" && (prevChip.compareDocumentPosition(textNodes[j]) & 4))) {
          lastAfter = textNodes[j];
          break;
        }
      }
      if (lastAfter) {
        range.setEnd(lastAfter, lastAfter.nodeValue ? lastAfter.nodeValue.length : 0);
      } else if (prevChip) {
        range.setEndAfter(prevChip);
      } else {
        range.setEnd(inputEl, inputEl.childNodes ? inputEl.childNodes.length : 0);
      }
    }
    return range;
  }

  function replaceCurrentSelectionAtomically(inputEl, text) {
    if (String(text || "").indexOf("\n") !== -1 && tryPasteFallbackOnce(inputEl, text)) {
      return "paste";
    }
    if (insertLinesViaExecCommand(text)) {
      return "exec";
    }
    if (tryPasteFallbackOnce(inputEl, text)) {
      return "paste";
    }
    return "none";
  }

  function writeBackAroundChips(inputEl, optimizedText, expectedChips, canCommitFn) {
    var normalizedTarget = normalizeReturnedChipTokens(optimizedText, expectedChips);
    var segments = extractSegmentsByChips(normalizedTarget, expectedChips);
    if (!segments) {
      return Promise.resolve(false);
    }
    var idx = 0;
    function step() {
      if (!isWriteStillAllowed(inputEl, canCommitFn)) {
        return Promise.resolve(false);
      }
      if (idx >= segments.length) {
        placeCaretAtEnd(inputEl);
        var finalChips = findInlineChipNodes(inputEl);
        if (finalChips.length !== expectedChips.length) {
          return Promise.resolve(false);
        }
        var finalSerialized = serializeInputWithChips(inputEl);
        return Promise.resolve(
          normalizeComparableInput(finalSerialized.text) === normalizeComparableInput(normalizedTarget) ||
          stripListMarkersForCompare(finalSerialized.text) === stripListMarkersForCompare(normalizedTarget)
        );
      }
      var liveChips = findInlineChipNodes(inputEl);
      if (liveChips.length !== expectedChips.length) {
        return Promise.resolve(false);
      }
      var prevChip = idx > 0 ? liveChips[idx - 1] : null;
      var nextChip = idx < liveChips.length ? liveChips[idx] : null;
      var range = buildRangeBetweenChips(inputEl, prevChip, nextChip);
      var segText = segments[idx];
      idx += 1;

      if (!range) {
        return Promise.resolve(false);
      }
      var curSeg = String(range.toString() || "");
      if (range.collapsed && segText === "") {
        return step();
      }
      if (curSeg === segText) {
        return step();
      }

      focusInputSafely(inputEl);
      var selection = typeof window.getSelection === "function" ? window.getSelection() : null;
      if (!selection) {
        return Promise.resolve(false);
      }
      selection.removeAllRanges();
      selection.addRange(range);
      dispatchSelectionChangeSync();

      return new Promise(function (resolve) {
        setTimeout(function () {
          if (!isWriteStillAllowed(inputEl, canCommitFn)) {
            resolve(false);
            return;
          }
          // 确认选区文本与目标片段一致，防止选区意外落到或跨过 skill 胶囊导致吞掉芯片
          var liveSel = null;
          var liveSelText = "";
          try {
            liveSel = window.getSelection();
            liveSelText = liveSel ? String(liveSel.toString() || "") : "";
          } catch (_) {
            liveSel = null;
            liveSelText = "";
          }
          if (!range.collapsed && curSeg && normalizeComparableInput(liveSelText) !== normalizeComparableInput(curSeg)) {
            resolve(false);
            return;
          }
          if (segText === "") {
            if (!liveSel || liveSel.isCollapsed || !liveSelText) {
              resolve(false);
              return;
            }
            document.execCommand("delete", false, null);
          } else {
            replaceCurrentSelectionAtomically(inputEl, segText);
          }
          setTimeout(function () {
            resolve(true);
          }, 20);
        }, EDIT_SELECTION_SETTLE_MS);
      }).then(function (ok) {
        if (!ok) {
          return false;
        }
        return step();
      });
    }
    return step();
  }

  function copyTextToClipboard(text) {
    try {
      if (typeof navigator !== "undefined" && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        return navigator.clipboard.writeText(text).then(function () { return true; }).catch(function () { return false; });
      }
    } catch (_) {
      // 忽略剪贴板权限异常
    }
    return Promise.resolve(false);
  }

  function buildLexicalParagraphNodes(optimizedText, chips, lexicalSnapshot) {
    var normalizedTarget = normalizeReturnedChipTokens(optimizedText, chips);
    var lines = normalizedTarget.replace(/\r\n?/g, "\n").split("\n");
    var paraTemplate = (lexicalSnapshot && lexicalSnapshot.paraTemplate) || {
      children: [],
      direction: "ltr",
      format: "",
      indent: 0,
      type: "paragraph",
      version: 1,
      textFormat: 0,
      textStyle: ""
    };
    var textTemplate = (lexicalSnapshot && lexicalSnapshot.textTemplate) || {
      detail: 0,
      format: 0,
      mode: "normal",
      style: "",
      type: "text",
      version: 1,
      text: ""
    };

    var paragraphs = [];
    var specs = [];
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i];
      var children = [];
      var lineSpecs = [];
      var re = /\[\[CHIP_(\d+)(?::[^\]\r\n]*)?\]\]/g;
      var lastIndex = 0;
      var match;
      while ((match = re.exec(line)) !== null) {
        if (match.index > lastIndex) {
          var segNode = cloneJSONValue(textTemplate);
          segNode.text = line.slice(lastIndex, match.index);
          children.push(segNode);
          lineSpecs.push({ kind: "text", nodeJSON: segNode });
        }
        var chipIdx = parseInt(match[1], 10);
        if (chips && chips[chipIdx] && chips[chipIdx].nodeJSON) {
          var clonedChip = cloneJSONValue(chips[chipIdx].nodeJSON);
          children.push(clonedChip);
          lineSpecs.push({ kind: "chip", chipIdx: chipIdx, nodeJSON: clonedChip });
        }
        lastIndex = match.index + match[0].length;
      }
      if (lastIndex < line.length) {
        var tailNode = cloneJSONValue(textTemplate);
        tailNode.text = line.slice(lastIndex);
        children.push(tailNode);
        lineSpecs.push({ kind: "text", nodeJSON: tailNode });
      }
      var pNode = cloneJSONValue(paraTemplate);
      pNode.children = children;
      paragraphs.push(pNode);
      specs.push({ paraJSON: pNode, children: lineSpecs });
    }
    return { normalizedTarget: normalizedTarget, paragraphs: paragraphs, specs: specs, paraTemplate: paraTemplate };
  }

  function verifyLexicalEditorContent(lexicalEditor, inputEl, normalizedTarget, expectedChips) {
    var check = serializeLexicalWithChips(lexicalEditor, findInlineChipNodes(inputEl));
    if (!check) {
      return false;
    }
    var expectedChipCount = expectedChips ? expectedChips.length : 0;
    if (check.chips.length !== expectedChipCount) {
      return false;
    }
    return normalizeComparableInput(check.text) === normalizeComparableInput(normalizedTarget) ||
      stripListMarkersForCompare(check.text) === stripListMarkersForCompare(normalizedTarget);
  }

  function tryPasteLexicalNodesOnce(inputEl, lexicalEditor, paragraphNodes, plainText) {
    var ns = lexicalEditor && lexicalEditor._config && lexicalEditor._config.namespace;
    if (!ns) {
      return false;
    }
    return tryPasteFallbackOnce(inputEl, plainText, { namespace: ns, nodes: paragraphNodes });
  }

  function indexLiveLexicalNodes(lexicalEditor, activeState, oldTopNodes, mediaKeySet, chips) {
    var fallbackChipList = [];
    var preservedMediaNodes = [];
    function isDirectRootChild(target) {
      for (var rt = 0; rt < oldTopNodes.length; rt++) {
        if (oldTopNodes[rt] === target) {
          return true;
        }
      }
      return false;
    }
    function collectOldChips(node) {
      if (!node || typeof node.getType !== "function") {
        return;
      }
      var t = String(node.getType() || "");
      if (LEXICAL_IGNORED_AUX_TYPES[t]) {
        return;
      }
      var nKey = typeof node.getKey === "function" ? node.getKey() : "";
      var liveDom = nKey && typeof lexicalEditor.getElementByKey === "function" ? lexicalEditor.getElementByKey(nKey) : null;
      if ((nKey && mediaKeySet[nKey]) || (!LEXICAL_STANDARD_TYPES[t] && isLexicalMediaNode(t, null, liveDom))) {
        preservedMediaNodes.push({
          node: node,
          topLevel: isDirectRootChild(node)
        });
        return;
      }
      if (!LEXICAL_STANDARD_TYPES[t]) {
        fallbackChipList.push(node);
        return;
      }
      var kids = getLexicalChildrenList(node);
      for (var k = 0; k < kids.length; k++) {
        collectOldChips(kids[k]);
      }
    }
    for (var o = 0; o < oldTopNodes.length; o++) {
      collectOldChips(oldTopNodes[o]);
    }

    var liveChipsByIdx = {};
    if (chips) {
      for (var c = 0; c < chips.length; c++) {
        var foundNode = null;
        if (chips[c].key && activeState._nodeMap.has(chips[c].key)) {
          foundNode = activeState._nodeMap.get(chips[c].key);
        } else if (fallbackChipList[c]) {
          foundNode = fallbackChipList[c];
        }
        if (foundNode) {
          liveChipsByIdx[c] = foundNode;
        }
      }
    }
    return { liveChipsByIdx, preservedMediaNodes };
  }

  function rebuildLexicalParagraphs(lexicalEditor, specs, ParagraphKlass, TextKlass, liveChipsByIdx) {
    var builtParaInstances = [];
    for (var i = 0; i < specs.length; i++) {
      var spec = specs[i];
      var pShell = cloneJSONValue(spec.paraJSON);
      pShell.children = [];
      var pNode = ParagraphKlass.importJSON(pShell);
      var childNodes = [];
      for (var j = 0; j < spec.children.length; j++) {
        var ch = spec.children[j];
        if (ch.kind === "text") {
          childNodes.push(TextKlass.importJSON(cloneJSONValue(ch.nodeJSON)));
        } else if (ch.kind === "chip") {
          if (liveChipsByIdx[ch.chipIdx]) {
            // 直接将原活体 Skill / Mention 节点迁移至新段落，完整保留内部 schema 与 React 装饰组件
            childNodes.push(liveChipsByIdx[ch.chipIdx]);
          } else {
            var chipEntry = lexicalEditor._nodes.get(ch.nodeJSON.type);
            if (chipEntry && chipEntry.klass && typeof chipEntry.klass.importJSON === "function") {
              childNodes.push(chipEntry.klass.importJSON(cloneJSONValue(ch.nodeJSON)));
            }
          }
        }
      }
      if (childNodes.length > 0 && typeof pNode.append === "function") {
        pNode.append.apply(pNode, childNodes);
      }
      builtParaInstances.push(pNode);
    }
    return builtParaInstances;
  }

  function applyLexicalUpdateTree(inputEl, lexicalEditor, built, chips, lexicalSnapshot) {
    if (typeof lexicalEditor.update !== "function" || !lexicalEditor._nodes || typeof lexicalEditor._nodes.get !== "function") {
      return false;
    }
    var paraEntry = lexicalEditor._nodes.get("paragraph");
    var textEntry = lexicalEditor._nodes.get("text");
    var ParagraphKlass = paraEntry && paraEntry.klass;
    var TextKlass = textEntry && textEntry.klass;
    if (!ParagraphKlass || typeof ParagraphKlass.importJSON !== "function" ||
        !TextKlass || typeof TextKlass.importJSON !== "function") {
      return false;
    }

    var mediaKeySet = {};
    var preservedKeys = (lexicalSnapshot && lexicalSnapshot.preservedMediaKeys) || [];
    for (var m = 0; m < preservedKeys.length; m++) {
      if (preservedKeys[m]) {
        mediaKeySet[preservedKeys[m]] = true;
      }
    }

    var applied = false;
    try {
      lexicalEditor.update(function () {
        var activeState = lexicalEditor._pendingEditorState || lexicalEditor.getEditorState();
        var root = activeState && activeState._nodeMap && typeof activeState._nodeMap.get === "function"
          ? activeState._nodeMap.get("root")
          : null;
        if (!root || typeof root.append !== "function") {
          return;
        }

        var oldTopNodes = getLexicalChildrenList(root);
        var { liveChipsByIdx, preservedMediaNodes } = indexLiveLexicalNodes(lexicalEditor, activeState, oldTopNodes, mediaKeySet, chips);

        var builtParaInstances = rebuildLexicalParagraphs(lexicalEditor, built.specs, ParagraphKlass, TextKlass, liveChipsByIdx);

        var inlineMediaNodes = [];
        var topMediaNodes = [];
        for (var pm = 0; pm < preservedMediaNodes.length; pm++) {
          if (preservedMediaNodes[pm].topLevel) {
            topMediaNodes.push(preservedMediaNodes[pm].node);
          } else {
            inlineMediaNodes.push(preservedMediaNodes[pm].node);
          }
        }
        if (inlineMediaNodes.length > 0 && builtParaInstances.length > 0) {
          var tailPara = builtParaInstances[builtParaInstances.length - 1];
          if (typeof tailPara.append === "function") {
            tailPara.append.apply(tailPara, inlineMediaNodes);
          }
        }

        var preservedTop = typeof Set === "function" ? new Set(topMediaNodes) : null;
        if (preservedTop) {
          Object.keys(liveChipsByIdx).forEach(function (ck) { preservedTop.add(liveChipsByIdx[ck]); });
          for (var im = 0; im < inlineMediaNodes.length; im++) preservedTop.add(inlineMediaNodes[im]);
        }
        for (var oldIdx = 0; oldIdx < oldTopNodes.length; oldIdx++) {
          var oldNode = oldTopNodes[oldIdx];
          if ((preservedTop && preservedTop.has(oldNode)) || topMediaNodes.indexOf(oldNode) >= 0) {
            continue;
          }
          if (typeof oldNode.remove === "function") {
            oldNode.remove();
          }
        }
        if (builtParaInstances.length > 0) {
          root.append.apply(root, builtParaInstances);
        }
        if (topMediaNodes.length > 0) {
          root.append.apply(root, topMediaNodes);
        }
        if (typeof root.selectEnd === "function") {
          root.selectEnd();
        }
        applied = true;
      }, { discrete: true });
    } catch (_) {
      applied = false;
    }
    if (!applied) {
      return false;
    }
    if (typeof lexicalEditor.focus === "function") {
      try {
        lexicalEditor.focus();
      } catch (_) {
        focusInputSafely(inputEl);
      }
    }
    return verifyLexicalEditorContent(lexicalEditor, inputEl, built.normalizedTarget, chips);
  }

  function isWriteStillAllowed(inputEl, canCommitFn) {
    return !state.unmounted && Boolean(inputEl && inputEl.isConnected) && (typeof canCommitFn !== "function" || Boolean(canCommitFn()));
  }

  function writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot, canCommitFn) {
    var built = buildLexicalParagraphNodes(text, chips, lexicalSnapshot);

    // 优先使用原生 Lexical update() 原子重建段落并迁移活体 Skill/Mention 节点（兼容无 parseEditorState 的宿主精简包并保留 Undo）
    if (applyLexicalUpdateTree(inputEl, lexicalEditor, built, chips, lexicalSnapshot)) {
      return true;
    }
    if (lexicalSnapshot && Array.isArray(lexicalSnapshot.preservedMediaKeys) && lexicalSnapshot.preservedMediaKeys.length > 0) {
      // 含图片/附件节点时禁止回退到整树替换或粘贴，避免静默清空媒体附件。
      return false;
    }

    var applySetEditorState = function () {
      if (typeof lexicalEditor.parseEditorState !== "function" || typeof lexicalEditor.setEditorState !== "function") {
        return false;
      }
      try {
        var rawBaseState = (lexicalSnapshot && lexicalSnapshot.stateJSON) ||
          (typeof lexicalEditor.getEditorState === "function" &&
            lexicalEditor.getEditorState() &&
            typeof lexicalEditor.getEditorState().toJSON === "function"
            ? lexicalEditor.getEditorState().toJSON()
            : null);
        if (!rawBaseState || !rawBaseState.root) {
          return false;
        }
        var nextStateJSON = cloneJSONValue(rawBaseState);
        nextStateJSON.root.children = built.paragraphs;
        var parsedState = lexicalEditor.parseEditorState(nextStateJSON);
        lexicalEditor.setEditorState(parsedState);
        if (typeof lexicalEditor.focus === "function") {
          try {
            lexicalEditor.focus();
          } catch (_) {
            focusInputSafely(inputEl);
          }
        } else {
          focusInputSafely(inputEl);
        }
        placeCaretAtEnd(inputEl);
        return verifyLexicalEditorContent(lexicalEditor, inputEl, built.normalizedTarget, chips);
      } catch (_) {
        return false;
      }
    };

    if (typeof window.getSelection === "function" && typeof document.createRange === "function" &&
        typeof ClipboardEvent === "function" && typeof DataTransfer === "function" &&
        lexicalEditor._config && lexicalEditor._config.namespace) {
      selectAllInEditable(inputEl);
      return new Promise(function (resolve) {
        setTimeout(function () {
          if (!isWriteStillAllowed(inputEl, canCommitFn)) {
            resolve(false);
            return;
          }
          var plain = formatChipsForClipboard(built.normalizedTarget, chips);
          if (tryPasteLexicalNodesOnce(inputEl, lexicalEditor, built.paragraphs, plain)) {
            setTimeout(function () {
              if (!isWriteStillAllowed(inputEl, canCommitFn)) {
                resolve(false);
                return;
              }
              if (verifyLexicalEditorContent(lexicalEditor, inputEl, built.normalizedTarget, chips)) {
                placeCaretAtEnd(inputEl);
                resolve(true);
                return;
              }
              resolve(applySetEditorState());
            }, EDIT_COMMIT_SETTLE_MS);
            return;
          }
          resolve(applySetEditorState());
        }, EDIT_SELECTION_SETTLE_MS);
      });
    }

    return applySetEditorState();
  }

  function writeNativeInputValue(inputEl, text) {
    var proto = inputEl.tagName === "TEXTAREA" ? window.HTMLTextAreaElement.prototype : window.HTMLInputElement.prototype;
    var desc = proto && Object.getOwnPropertyDescriptor(proto, "value");
    if (desc && typeof desc.set === "function") {
      desc.set.call(inputEl, text);
    } else {
      inputEl.value = text;
    }
    if (typeof inputEl.setSelectionRange === "function") {
      try {
        inputEl.setSelectionRange(text.length, text.length);
      } catch (_) {
        // 忽略非文本输入类型的光标设置异常
      }
    }
    if (typeof inputEl.dispatchEvent === "function") {
      inputEl.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertReplacementText", data: text }));
      inputEl.dispatchEvent(new Event("change", { bubbles: true }));
    }
    return isInputTextMatched(inputEl, text);
  }

  function writeBackInputText(inputEl, text, chips, lexicalSnapshot, canCommitFn) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);

    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      return writeNativeInputValue(inputEl, text);
    }

    var lexicalEditor = findLexicalEditor(inputEl);
    if (lexicalEditor && lexicalSnapshot) {
      return writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot, canCommitFn);
    }

    var hasNativeEditing = typeof document.execCommand === "function" && typeof window.getSelection === "function";
    if (hasNativeEditing && chips && chips.length > 0 && typeof document.createRange === "function") {
      return writeBackAroundChips(inputEl, text, chips, canCommitFn);
    }

    // 真实浏览器下：先全选并等待选区同步，多行内容优先原子 paste（单次事务无换行丢失/列表错乱），严格校验全文完整性
    if (hasNativeEditing) {
      var beforeComparable = normalizeComparableInput(readInputText(inputEl));
      selectAllInEditable(inputEl);
      var settleAndReplace = function (retriedSelection) {
        return new Promise(function (resolve) {
          setTimeout(function () {
            if (!isWriteStillAllowed(inputEl, canCommitFn)) {
              resolve(false);
              return;
            }
            if (!isFullEditableSelection(inputEl) && !retriedSelection) {
              selectAllInEditable(inputEl);
              settleAndReplace(true).then(resolve);
              return;
            }
            var mode = "none";
            try {
              mode = replaceCurrentSelectionAtomically(inputEl, text);
            } catch (_) {
              mode = "none";
            }
            setTimeout(function () {
              if (!isWriteStillAllowed(inputEl, canCommitFn)) {
                resolve(false);
                return;
              }
              if (isInputTextMatched(inputEl, text)) {
                placeCaretAtEnd(inputEl);
                resolve(true);
                return;
              }
              var afterFirst = normalizeComparableInput(readInputText(inputEl));
              // 仅在尚未触发过任何变更时才尝试备用通道，绝不叠加造成文本重复
              if (afterFirst === beforeComparable) {
                var backupWorked = mode === "paste" ? insertLinesViaExecCommand(text) : tryPasteFallbackOnce(inputEl, text);
                if (backupWorked) {
                  setTimeout(function () {
                    if (!isWriteStillAllowed(inputEl, canCommitFn)) {
                      resolve(false);
                      return;
                    }
                    if (isInputTextMatched(inputEl, text)) {
                      placeCaretAtEnd(inputEl);
                      resolve(true);
                      return;
                    }
                    resolve(false);
                  }, EDIT_COMMIT_SETTLE_MS);
                  return;
                }
              }
              // 仅在纯文本简单节点下允许回退直接赋 textContent
              if (afterFirst === beforeComparable && (!inputEl.children || inputEl.children.length === 0)) {
                inputEl.textContent = text;
                placeCaretAtEnd(inputEl);
                dispatchSyntheticInput(inputEl, text, false);
                resolve(isInputTextMatched(inputEl, text));
                return;
              }
              // 若写入不完整或校验不通过，返回 false 让上层复制到剪贴板并提示，绝不把截断内容误报为成功
              resolve(false);
            }, EDIT_COMMIT_SETTLE_MS);
          }, EDIT_SELECTION_SETTLE_MS);
        });
      };
      return settleAndReplace(false);
    }

    inputEl.textContent = text;
    placeCaretAtEnd(inputEl);
    dispatchSyntheticInput(inputEl, text, false);
    return isInputTextMatched(inputEl, text);
  }

  var OPT_DEFAULT_SHORTCUT = "Alt+KeyP";
  var OPT_SHORTCUT_CODE_LABELS = {
    Minus: "-",
    Equal: "=",
    BracketLeft: "[",
    BracketRight: "]",
    Backslash: "\\",
    Semicolon: ";",
    Quote: "'",
    Comma: ",",
    Period: ".",
    Slash: "/",
    Backquote: "`"
  };

  function isHudMacPlatform() {
    try {
      var nav = typeof navigator !== "undefined" ? navigator : null;
      var plat = (nav && nav.userAgentData && nav.userAgentData.platform) || (nav && nav.platform) || (nav && nav.userAgent) || "";
      return /mac/i.test(String(plat));
    } catch (_) {
      return false;
    }
  }

  function formatShortcutCodeLabel(code) {
    if (!code) {
      return "";
    }
    if (code.indexOf("Key") === 0 && code.length === 4) {
      return code.slice(3);
    }
    if (code.indexOf("Digit") === 0 && code.length === 6) {
      return code.slice(5);
    }
    if (/^F(?:[1-9]|1[0-2])$/.test(code)) {
      return code;
    }
    return OPT_SHORTCUT_CODE_LABELS[code] || "";
  }

  function parseOptimizeShortcutSpec(rawValue) {
    var trimmed = String(rawValue || "").trim();
    if (!trimmed) {
      trimmed = OPT_DEFAULT_SHORTCUT;
    }
    var lower = trimmed.toLowerCase();
    if (lower === "none" || lower === "off" || lower === "disabled") {
      return null;
    }
    var parts = trimmed.split("+");
    if (parts.length === 0 || parts.length > 5) {
      return trimmed === OPT_DEFAULT_SHORTCUT ? null : parseOptimizeShortcutSpec(OPT_DEFAULT_SHORTCUT);
    }
    var hasMod = false;
    var hasCtrl = false;
    var hasAlt = false;
    var hasShift = false;
    var hasMeta = false;
    var code = "";
    for (var i = 0; i < parts.length; i += 1) {
      var tok = String(parts[i] || "").trim();
      var low = tok.toLowerCase();
      if (!tok) {
        return trimmed === OPT_DEFAULT_SHORTCUT ? null : parseOptimizeShortcutSpec(OPT_DEFAULT_SHORTCUT);
      }
      if (low === "mod" || low === "cmdorctrl") hasMod = true;
      else if (low === "ctrl" || low === "control") hasCtrl = true;
      else if (low === "alt" || low === "option" || low === "opt") hasAlt = true;
      else if (low === "shift") hasShift = true;
      else if (low === "meta" || low === "cmd" || low === "command" || low === "super" || low === "win") hasMeta = true;
      else if (!code && formatShortcutCodeLabel(tok)) code = tok;
      else return trimmed === OPT_DEFAULT_SHORTCUT ? null : parseOptimizeShortcutSpec(OPT_DEFAULT_SHORTCUT);
    }
    if (!code) {
      return trimmed === OPT_DEFAULT_SHORTCUT ? null : parseOptimizeShortcutSpec(OPT_DEFAULT_SHORTCUT);
    }
    var isFunc = /^F(?:[1-9]|1[0-2])$/.test(code);
    if (!isFunc && !hasMod && !hasCtrl && !hasAlt && !hasMeta) {
      return trimmed === OPT_DEFAULT_SHORTCUT ? null : parseOptimizeShortcutSpec(OPT_DEFAULT_SHORTCUT);
    }
    var isMac = isHudMacPlatform();
    return {
      code: code,
      keyLabel: formatShortcutCodeLabel(code),
      isMac: isMac,
      meta: Boolean(hasMeta || (hasMod && isMac)),
      ctrl: Boolean(hasCtrl || (hasMod && !isMac)),
      alt: Boolean(hasAlt),
      shift: Boolean(hasShift)
    };
  }

  function resolveOptimizeShortcutSpec() {
    var raw = pick(state.metrics, "optimize_shortcut", "optimizeShortcut");
    return parseOptimizeShortcutSpec(raw);
  }

  function currentOptimizeShortcutBadge() {
    var spec = resolveOptimizeShortcutSpec();
    if (!spec) {
      return "";
    }
    if (spec.isMac) {
      var macParts = [];
      if (spec.ctrl) macParts.push("⌃");
      if (spec.alt) macParts.push("⌥");
      if (spec.shift) macParts.push("⇧");
      if (spec.meta) macParts.push("⌘");
      macParts.push(spec.keyLabel);
      return macParts.join("");
    }
    var winParts = [];
    if (spec.ctrl) winParts.push("Ctrl");
    if (spec.alt) winParts.push("Alt");
    if (spec.shift) winParts.push("Shift");
    if (spec.meta) winParts.push("Win");
    winParts.push(spec.keyLabel);
    return winParts.join("+");
  }

  function matchesOptimizeShortcutKey(ev, spec) {
    if (!ev || !spec || ev.isComposing || ev.keyCode === 229 || ev.repeat) {
      return false;
    }
    if (
      Boolean(ev.metaKey) !== spec.meta ||
      Boolean(ev.ctrlKey) !== spec.ctrl ||
      Boolean(ev.altKey) !== spec.alt ||
      Boolean(ev.shiftKey) !== spec.shift
    ) {
      return false;
    }
    if (ev.code) {
      return ev.code === spec.code;
    }
    var key = String(ev.key || "");
    if (spec.code.indexOf("Key") === 0 && key.length === 1) {
      return key.toUpperCase() === spec.keyLabel;
    }
    if (spec.code.indexOf("Digit") === 0 && key.length === 1) {
      return key === spec.keyLabel;
    }
    return key.toUpperCase() === spec.keyLabel.toUpperCase();
  }

  function isOptimizeShortcutScopeFocused(ev, inputEl) {
    var nodes = [ev && ev.target, typeof document !== "undefined" ? document.activeElement : null];
    var scopes = [inputEl, state.hudEl, state.optPresetPop];
    for (var i = 0; i < nodes.length; i += 1) {
      var n = nodes[i];
      if (!n) {
        continue;
      }
      for (var j = 0; j < scopes.length; j += 1) {
        var scope = scopes[j];
        if (scope && (n === scope || (typeof scope.contains === "function" && scope.contains(n)))) {
          return true;
        }
      }
    }
    return false;
  }

  function handleOptimizeShortcutKeyDown(ev) {
    var spec = resolveOptimizeShortcutSpec();
    if (!spec || !matchesOptimizeShortcutKey(ev, spec)) {
      return false;
    }
    var inputEl = findComposerInput();
    if (!isOptimizeShortcutScopeFocused(ev, inputEl)) {
      return false;
    }
    var isOptimizing = state.optimizeByConv.size > 0
      ? isOptimizeSessionActive(getOptimizeScopeKey(state.observedFooter))
      : false;
    if (!isOptimizing && !hasComposerInputText(inputEl)) {
      return false;
    }
    if (typeof ev.preventDefault === "function") ev.preventDefault();
    if (typeof ev.stopPropagation === "function") ev.stopPropagation();
    if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
    if (typeof closeOptimizePresetPopover === "function") {
      closeOptimizePresetPopover();
    }
    handleOptimizeClick();
    return true;
  }

  var OPT_PRESETS_STORAGE_KEY = "agy_studio_hud_opt_presets_v1";
  var OPT_SCENE_PRESETS = [
    { id: "minimal", nameKey: "optPresetMinimal", descKey: "optPresetMinimalDesc" },
    { id: "engineering", nameKey: "optPresetEngineering", descKey: "optPresetEngineeringDesc" },
    { id: "bugfix", nameKey: "optPresetBugfix", descKey: "optPresetBugfixDesc" },
    { id: "review", nameKey: "optPresetReview", descKey: "optPresetReviewDesc" },
    { id: "ui", nameKey: "optPresetUi", descKey: "optPresetUiDesc" },
    { id: "writing", nameKey: "optPresetWriting", descKey: "optPresetWritingDesc" }
  ];

  var OPT_PRESET_ID_SET = Object.create(null);
  for (var _pi = 0; _pi < OPT_SCENE_PRESETS.length; _pi += 1) {
    OPT_PRESET_ID_SET[OPT_SCENE_PRESETS[_pi].id] = true;
  }

  function hasCustomStudioOptimizePrompt() {
    return Boolean(pick(state.metrics, "optimize_custom", "optimizeCustom"));
  }

  function sanitizeOptPresetIds(list) {
    if (!Array.isArray(list) || list.length === 0) {
      return [];
    }
    var seen = Object.create(null);
    var out = [];
    for (var i = 0; i < list.length; i += 1) {
      var id = String(list[i] || "").trim().toLowerCase();
      if (!id || seen[id] || !OPT_PRESET_ID_SET[id]) {
        continue;
      }
      seen[id] = true;
      out.push(id);
    }
    return out;
  }

  function readStoredOptPresetIds() {
    try {
      var raw = window.localStorage && window.localStorage.getItem(OPT_PRESETS_STORAGE_KEY);
      if (!raw) {
        return [];
      }
      return sanitizeOptPresetIds(JSON.parse(raw));
    } catch (_) {
      return [];
    }
  }

  function writeStoredOptPresetIds(ids) {
    try {
      if (!window.localStorage) {
        return;
      }
      if (!ids || ids.length === 0) {
        window.localStorage.removeItem(OPT_PRESETS_STORAGE_KEY);
      } else {
        window.localStorage.setItem(OPT_PRESETS_STORAGE_KEY, JSON.stringify(ids));
      }
    } catch (_) {
      // 忽略受限宿主存储异常
    }
  }

  function getActiveOptimizePresetIds() {
    if (!Array.isArray(state.optPresetIds)) {
      state.optPresetIds = readStoredOptPresetIds();
    }
    return state.optPresetIds.slice();
  }

  function setActiveOptimizePresetIds(nextIds) {
    var clean = sanitizeOptPresetIds(nextIds);
    state.optPresetIds = clean;
    writeStoredOptPresetIds(clean);
    syncOptimizePresetTriggerState();
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open")) {
      renderOptimizePresetPopover();
    }
  }

  function toggleOptimizePresetId(id) {
    var cur = getActiveOptimizePresetIds();
    var idx = cur.indexOf(id);
    if (idx >= 0) {
      cur.splice(idx, 1);
    } else {
      cur.push(id);
    }
    setActiveOptimizePresetIds(cur);
  }

  function buildOptimizeMenuTrigger() {
    var btn = el("button", "agy-studio-hud-opt-menu-btn is-hidden");
    btn.type = "button";
    btn.setAttribute("aria-haspopup", "true");
    btn.setAttribute("aria-expanded", "false");
    btn.setAttribute("aria-label", tHud("optPresetAria"));
    btn.title = tHud("optPresetTip");
    var chev = svgEl("svg", {
      class: "agy-studio-hud-opt-chev",
      width: 9,
      height: 9,
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    chev.appendChild(svgEl("path", { d: "M4 6l4 4 4-4" }));
    btn.appendChild(chev);
    var dot = el("span", "agy-studio-hud-opt-preset-dot is-hidden");
    btn.appendChild(dot);
    btn.addEventListener("mousedown", function (ev) {
      if (ev && typeof ev.preventDefault === "function") {
        ev.preventDefault();
      }
    });
    btn.addEventListener("click", function (ev) {
      if (ev) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      }
      toggleOptimizePresetPopover(btn);
    });
    return { optMenuBtn: btn, optPresetDot: dot };
  }

  function syncOptimizePresetTriggerState() {
    var els = state.els;
    if (!els || !els.optMenuBtn) {
      return;
    }
    var ids = getActiveOptimizePresetIds();
    var hasActive = ids.length > 0;
    var hud = state.hudEl;
    var tightHud = Boolean(hud && hud.classList && (hud.classList.contains("is-compact") || hud.classList.contains("is-minimal")));
    var optHidden = !els.optBtn || els.optBtn.classList.contains("is-hidden");
    var optLoading = Boolean(els.optBtn && els.optBtn.classList.contains("is-loading"));
    setClassFlag(els.optMenuBtn, "is-hidden", tightHud || optHidden || optLoading);
    setClassFlag(els.optMenuBtn, "has-presets", hasActive);
    if (els.optPresetDot) {
      setClassFlag(els.optPresetDot, "is-hidden", !hasActive);
    }
    var hasStudioCustom = hasCustomStudioOptimizePrompt();
    var label = hasActive
      ? tHud("optPresetActiveTip", { count: ids.length })
      : tHud(hasStudioCustom ? "optPresetCustomTip" : "optPresetDefaultTip");
    els.optMenuBtn.setAttribute("aria-label", label);
    els.optMenuBtn.title = label;
    if (els.optBtn) {
      setClassFlag(els.optBtn, "has-presets", hasActive);
    }
  }

  function ensureOptimizePresetPopover() {
    if (state.optPresetPop && state.optPresetPop.isConnected) {
      return state.optPresetPop;
    }
    var pop = el("div", "agy-studio-hud-opt-pop");
    pop.setAttribute("data-studio-hud-portal", "1");
    pop.setAttribute("role", "dialog");
    pop.addEventListener("mousedown", function (ev) {
      if (ev && typeof ev.preventDefault === "function") {
        ev.preventDefault();
      }
    });
    pop.addEventListener("click", function (ev) {
      if (ev && typeof ev.stopPropagation === "function") {
        ev.stopPropagation();
      }
    });
    (document.body || document.documentElement).appendChild(pop);
    state.optPresetPop = pop;
    return pop;
  }

  function createOptSparkSvg(className) {
    var ico = svgEl("svg", {
      class: className || "",
      viewBox: "0 0 16 16",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 1.6,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    ico.appendChild(svgEl("path", { d: "M8 1.75L9.45 6.05L13.75 7.5L9.45 8.95L8 13.25L6.55 8.95L2.25 7.5L6.55 6.05L8 1.75Z" }));
    return ico;
  }

  function createOptCheckSvg() {
    var ico = svgEl("svg", {
      viewBox: "0 0 12 12",
      fill: "none",
      stroke: "currentColor",
      "stroke-width": 2,
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "aria-hidden": "true"
    });
    ico.appendChild(svgEl("path", { d: "M2.5 6.3L4.9 8.7L9.5 3.6" }));
    return ico;
  }

  function positionOptimizePresetPopover(anchorEl, pop) {
    if (!pop) {
      return;
    }
    var rect = anchorEl && typeof anchorEl.getBoundingClientRect === "function"
      ? anchorEl.getBoundingClientRect()
      : null;
    if (!rect || (rect.width === 0 && rect.height === 0)) {
      return;
    }
    var vw = window.innerWidth || 1200;
    var vh = window.innerHeight || 800;
    var pad = 10;
    var gap = 10;
    var popW = pop.offsetWidth || Math.min(332, Math.max(220, vw - pad * 2));
    var popH = pop.offsetHeight || 248;
    var left = Math.min(vw - popW - pad, Math.max(pad, rect.right - popW));
    var spaceAbove = rect.top - gap - pad;
    var spaceBelow = vh - rect.bottom - gap - pad;
    var placeBelow = spaceAbove < popH && spaceBelow > spaceAbove;
    setClassFlag(pop, "is-below", placeBelow);
    pop.style.left = Math.round(left) + "px";
    pop.style.right = "auto";
    if (placeBelow) {
      pop.style.top = Math.round(Math.min(vh - pad - 48, rect.bottom + gap)) + "px";
      pop.style.bottom = "auto";
    } else {
      pop.style.bottom = Math.round(Math.max(pad, vh - rect.top + gap)) + "px";
      pop.style.top = "auto";
    }
  }

  function repositionOptimizePresetPopover() {
    if (!state.optPresetPop || !state.optPresetPop.classList.contains("is-open")) {
      return;
    }
    var anchor = state.optPresetAnchor || (state.els && (state.els.optMenuBtn || state.els.optBtn));
    positionOptimizePresetPopover(anchor, state.optPresetPop);
  }

  function buildOptimizePresetHeader(activeCount) {
    var head = el("div", "agy-studio-hud-opt-pop-head");
    var left = el("div", "agy-studio-hud-opt-pop-head-l");
    var hasStudioCustom = hasCustomStudioOptimizePrompt();
    left.appendChild(createOptSparkSvg("agy-studio-hud-opt-pop-ico"));
    left.appendChild(el("span", "agy-studio-hud-opt-pop-title", tHud("optPresetTitle")));
    if (activeCount > 0) {
      left.appendChild(el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetCount", { count: activeCount })));
    } else if (hasStudioCustom) {
      var customBadge = el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetCustom"));
      customBadge.title = tHud("optPresetCustomHint");
      left.appendChild(customBadge);
    } else {
      var defBadge = el("span", "agy-studio-hud-opt-pop-count", tHud("optPresetDefault"));
      defBadge.title = tHud("optPresetDefaultHint");
      left.appendChild(defBadge);
    }
    head.appendChild(left);
    if (activeCount > 0) {
      var clearLabel = tHud(hasStudioCustom ? "optPresetClear" : "optPresetReset");
      var clearBtn = el("button", "agy-studio-hud-opt-pop-clear", clearLabel);
      clearBtn.type = "button";
      clearBtn.addEventListener("click", function () {
        setActiveOptimizePresetIds([]);
      });
      head.appendChild(clearBtn);
    } else {
      head.appendChild(el("span", "agy-studio-hud-opt-pop-hint", tHud(hasStudioCustom ? "optPresetCustomCombine" : "optPresetCombine")));
    }
    return head;
  }

  function buildOptimizePresetChip(preset, isOn) {
    var item = el("button", "agy-studio-hud-opt-pop-chip" + (isOn ? " is-active" : ""));
    item.type = "button";
    item.setAttribute("data-opt-preset", preset.id);
    item.setAttribute("aria-pressed", isOn ? "true" : "false");
    item.title = tHud(preset.descKey);
    var top = el("span", "agy-studio-hud-opt-pop-chip-top");
    top.appendChild(el("span", "agy-studio-hud-opt-pop-chip-name", tHud(preset.nameKey)));
    var check = el("span", "agy-studio-hud-opt-pop-chip-check");
    check.appendChild(createOptCheckSvg());
    top.appendChild(check);
    item.appendChild(top);
    item.appendChild(el("span", "agy-studio-hud-opt-pop-chip-desc", item.title));
    item.addEventListener("click", function () {
      toggleOptimizePresetId(preset.id);
    });
    return item;
  }

  function buildOptimizePresetFooter() {
    var foot = el("div", "agy-studio-hud-opt-pop-foot");
    var modelMeta = el("span", "agy-studio-hud-opt-pop-model", currentOptimizeModelLabel());
    modelMeta.title = tHud("optPresetModelTip");
    foot.appendChild(modelMeta);
    var runBtn = el("button", "agy-studio-hud-opt-pop-run");
    runBtn.type = "button";
    runBtn.appendChild(createOptSparkSvg());
    runBtn.appendChild(el("span", "", tHud("optPresetRun")));
    var shortcutBadge = typeof currentOptimizeShortcutBadge === "function" ? currentOptimizeShortcutBadge() : "";
    if (shortcutBadge) {
      runBtn.appendChild(el("kbd", "agy-studio-hud-opt-pop-run-kbd", shortcutBadge));
    }
    runBtn.addEventListener("click", function () {
      closeOptimizePresetPopover();
      handleOptimizeClick();
    });
    foot.appendChild(runBtn);
    return foot;
  }

  function renderOptimizePresetPopover() {
    var pop = ensureOptimizePresetPopover();
    syncPortalTheme(pop);
    while (pop.firstChild) {
      pop.removeChild(pop.firstChild);
    }
    var activeIds = getActiveOptimizePresetIds();
    var activeSet = Object.create(null);
    for (var i = 0; i < activeIds.length; i += 1) {
      activeSet[activeIds[i]] = true;
    }
    pop.appendChild(buildOptimizePresetHeader(activeIds.length));
    var grid = el("div", "agy-studio-hud-opt-pop-grid");
    for (var j = 0; j < OPT_SCENE_PRESETS.length; j += 1) {
      var preset = OPT_SCENE_PRESETS[j];
      grid.appendChild(buildOptimizePresetChip(preset, Boolean(activeSet[preset.id])));
    }
    pop.appendChild(grid);
    pop.appendChild(buildOptimizePresetFooter());
  }

  function closeOptimizePresetPopover() {
    state.optPresetAnchor = null;
    if (state.optPresetPop) {
      setHudPopoverOpen(state.optPresetPop, false);
      state.optPresetPop.classList.remove("is-below");
    }
    if (state.els && state.els.optMenuBtn) {
      state.els.optMenuBtn.classList.remove("is-open");
      state.els.optMenuBtn.setAttribute("aria-expanded", "false");
    }
  }

  function openOptimizePresetPopover(anchorEl) {
    if (state.unmounted) {
      return;
    }
    closeAllHudPopovers(state.optPresetPop || "optPresetPop");
    var resolvedAnchor = anchorEl || (state.els && (state.els.optMenuBtn || state.els.optBtn));
    state.optPresetAnchor = resolvedAnchor;
    var pop = ensureOptimizePresetPopover();
    renderOptimizePresetPopover();
    positionOptimizePresetPopover(resolvedAnchor, pop);
    setHudPopoverOpen(pop, true);
    if (state.els && state.els.optMenuBtn) {
      state.els.optMenuBtn.classList.add("is-open");
      state.els.optMenuBtn.setAttribute("aria-expanded", "true");
    }
  }

  function toggleOptimizePresetPopover(anchorEl) {
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open")) {
      closeOptimizePresetPopover();
      return;
    }
    openOptimizePresetPopover(anchorEl);
  }

  function destroyOptimizePresetPopover() {
    closeOptimizePresetPopover();
    if (state.optPresetPop && state.optPresetPop.parentNode) {
      state.optPresetPop.parentNode.removeChild(state.optPresetPop);
    }
    state.optPresetPop = null;
  }

  function currentOptimizeModelLabel() {
    return String(pick(state.metrics, "optimize_model", "optimizeModel") || "").trim() || tHud("optDefaultMode");
  }

  function syncOptimizeTooltip(mode) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    var labels = {
      loading: { title: tHud("optLoading"), model: "" },
      success: { title: tHud("optSuccess"), model: "" },
      error: { title: tHud("optError"), model: "" },
      idle: { title: tHud("optIdle"), model: currentOptimizeModelLabel() }
    };
    var cfg = labels[mode] || labels.idle;
    btn.setAttribute("aria-label", cfg.model ? tHud("optAriaWithModel", { title: cfg.title, model: cfg.model }) : cfg.title);
    if (state.els.optTipTitle) {
      setTextIfChanged(state.els.optTipTitle, cfg.title);
    }
    if (state.els.optTipKbd) {
      var shortcutBadge = (mode === "idle" || mode === "loading") && typeof currentOptimizeShortcutBadge === "function"
        ? currentOptimizeShortcutBadge()
        : "";
      setTextIfChanged(state.els.optTipKbd, shortcutBadge);
      setClassFlag(state.els.optTipKbd, "is-hidden", !shortcutBadge);
    }
    var hasModel = Boolean(cfg.model);
    if (state.els.optTipSep) {
      setClassFlag(state.els.optTipSep, "is-hidden", !hasModel);
    }
    if (state.els.optTipModel) {
      setTextIfChanged(state.els.optTipModel, cfg.model);
      setClassFlag(state.els.optTipModel, "is-hidden", !hasModel);
    }
  }

  function getOptimizeScopeKey(convIdOrFooter) {
    var rawConv = typeof convIdOrFooter === "string"
      ? convIdOrFooter
      : detectConversationId(convIdOrFooter);
    var clean = sanitizeConvId(rawConv || "");
    if (clean) {
      return "conv:" + clean;
    }
    var href = (typeof window !== "undefined" && window.location && window.location.href) ? window.location.href : "";
    return "draft:" + String(href);
  }

  function getOptimizeSession(scopeKey, createIfMissing) {
    if (!scopeKey) {
      return null;
    }
    var entry = state.optimizeByConv.get(scopeKey) || null;
    if (!entry && createIfMissing) {
      entry = {
        key: scopeKey,
        optimizing: false,
        gen: 0,
        activeReqId: "",
        mode: "idle",
        resetTimer: null
      };
      state.optimizeByConv.set(scopeKey, entry);
    }
    return entry;
  }

  function isOptimizeSessionActive(scopeKey) {
    var entry = scopeKey ? state.optimizeByConv.get(scopeKey) : null;
    return Boolean(entry && entry.optimizing);
  }

  function syncOptimizeButtonVisibility(footer, knownInput) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var inputEl = knownInput === undefined ? findComposerInput(targetFooter) : knownInput;
    var isCurrentOptimizing = state.optimizeByConv.size > 0
      ? isOptimizeSessionActive(getOptimizeScopeKey(targetFooter))
      : false;
    var hasValue = Boolean(isCurrentOptimizing || hasComposerInputText(inputEl));
    var wasHidden = state.els.optBtn.classList.contains("is-hidden");
    setClassFlag(state.els.optBtn, "is-hidden", !hasValue);
    if (typeof syncOptimizePresetTriggerState === "function") {
      syncOptimizePresetTriggerState();
    }
    syncHudSepVisibility(state.els);
    if (wasHidden !== !hasValue && targetFooter) {
      updateCompactMode(targetFooter);
    }
  }

  function onComposerInputEvent(ev) {
    if (state.unmounted) {
      return;
    }
    state.lastUserActiveAt = Date.now();
    if (ev) onPredictionEdit(ev);
    if (state.octopus && ev && ev.target && (ev.type === "input" || ev.type === "compositionend")) {
      octopusInput(ev.target);
    }
    if (ev && (ev.type === "paste" || ev.type === "cut")) {
      setTimeout(function () {
        syncOptimizeButtonVisibility(state.observedFooter);
      }, 0);
      return;
    }
    syncOptimizeButtonVisibility(state.observedFooter);
  }

  function applyOptimizeBtnDOMState(mode, footer) {
    if (!state.els || !state.els.optBtn) {
      return;
    }
    var btn = state.els.optBtn;
    btn.classList.remove("is-loading", "is-success", "is-error");
    btn.removeAttribute("aria-disabled");
    if (mode === "loading") {
      btn.setAttribute("aria-busy", "true");
      btn.classList.add("is-loading");
      setOptimizeIconMode(state.els.sparkSvg, "loading");
      syncOptimizeTooltip("loading");
    } else if (mode === "success") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-success");
      setOptimizeIconMode(state.els.sparkSvg, "success");
      syncOptimizeTooltip("success");
    } else if (mode === "error") {
      btn.removeAttribute("aria-busy");
      btn.classList.add("is-error");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("error");
    } else {
      btn.removeAttribute("aria-busy");
      setOptimizeIconMode(state.els.sparkSvg, "idle");
      syncOptimizeTooltip("idle");
    }
    syncOptimizeButtonVisibility(footer || state.observedFooter);
  }

  function syncOptimizeBtnForCurrentConv(footer) {
    if (state.unmounted || !state.els || !state.els.optBtn) {
      return;
    }
    var targetFooter = footer || state.observedFooter;
    var entry = state.optimizeByConv.size > 0
      ? state.optimizeByConv.get(getOptimizeScopeKey(targetFooter))
      : null;
    var mode = entry ? (entry.optimizing ? "loading" : (entry.mode || "idle")) : "idle";
    applyOptimizeBtnDOMState(mode, targetFooter);
  }

  function pruneOptimizeSessionIfIdle(scopeKey) {
    if (!scopeKey) {
      return;
    }
    var entry = state.optimizeByConv.get(scopeKey);
    if (entry && !entry.optimizing && !entry.resetTimer && entry.mode === "idle") {
      state.optimizeByConv.delete(scopeKey);
    }
  }

  function setOptimizeSessionState(scopeKey, mode) {
    var entry = getOptimizeSession(scopeKey, mode !== "idle");
    if (entry) {
      if (entry.resetTimer) {
        clearTimeout(entry.resetTimer);
        entry.resetTimer = null;
      }
      entry.mode = mode;
      pruneOptimizeSessionIfIdle(scopeKey);
    }
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      applyOptimizeBtnDOMState(mode, state.observedFooter);
    }
  }

  function scheduleOptimizeBtnReset(scopeKey, expectedGen, delayMs) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry) {
      return;
    }
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
    }
    entry.resetTimer = setTimeout(function () {
      entry.resetTimer = null;
      if (!state.unmounted && !entry.optimizing && entry.gen === expectedGen) {
        setOptimizeSessionState(scopeKey, "idle");
      }
    }, delayMs);
  }

  function formatChipsForClipboard(text, chips) {
    var out = String(text || "");
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var re = new RegExp("\\[\\[CHIP_" + i + "(?::[^\\]\\r\\n]*)?\\]\\]", "g");
      out = out.replace(re, chips[i].label || "");
    }
    return out;
  }

  function cancelOptimizeRequest(scopeKey, convId) {
    var entry = getOptimizeSession(scopeKey, false);
    if (!entry || !entry.optimizing) {
      return;
    }
    entry.gen += 1;
    var reqId = entry.activeReqId;
    entry.activeReqId = "";
    entry.optimizing = false;

    if (reqId && state.pending.has(reqId)) {
      var pendingEntry = state.pending.get(reqId);
      state.pending.delete(reqId);
      if (pendingEntry && pendingEntry.timer) {
        clearTimeout(pendingEntry.timer);
      }
      if (pendingEntry && typeof pendingEntry.reject === "function") {
        pendingEntry.reject(new Error("canceled"));
      }
    }
    if (reqId && typeof window.__studioBridge === "function") {
      try {
        window.__studioBridge(JSON.stringify({
          reqId: nextBridgeReqId(),
          action: "cancel_optimize",
          conversationId: convId || detectConversationId(),
          targetReqId: reqId
        }));
      } catch (_) {
        // 忽略停止信号发送异常
      }
    }
    setOptimizeSessionState(scopeKey, "idle");
    if (getOptimizeScopeKey(state.observedFooter) === scopeKey) {
      showToast(tHud("optStopped"), 1800);
    }
  }

  function restoreOptimizedDraft(snapshot) {
    if (state.unmounted || !snapshot) {
      return;
    }
    if (getOptimizeScopeKey(state.observedFooter) !== snapshot.originKey || isOptimizeSessionActive(snapshot.originKey)) {
      return;
    }
    var targetInput = (snapshot.inputEl && snapshot.inputEl.isConnected ? snapshot.inputEl : null) || findComposerInput();
    if (!targetInput) {
      showToast(tHud("optRestoreFailed"), 2400);
      return;
    }
    var live = serializeInputWithChips(targetInput);
    var curNorm = normalizeComparableInput(live.text);
    var matchesWritten = curNorm === snapshot.writtenNormalized ||
      (typeof stripListMarkersForCompare === "function" &&
        stripListMarkersForCompare(live.text) === stripListMarkersForCompare(snapshot.writtenText));
    if (!matchesWritten) {
      showToast(tHud("optRestoreChanged"), 2200);
      return;
    }
    var canCommitRestore = function () {
      return !state.unmounted &&
        getOptimizeScopeKey(state.observedFooter) === snapshot.originKey &&
        !isOptimizeSessionActive(snapshot.originKey) &&
        Boolean(targetInput && targetInput.isConnected);
    };
    var onDone = function (ok) {
      if (state.unmounted) {
        return;
      }
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast(ok ? tHud("optRestored") : tHud("optRestoreFailed"), ok ? 1800 : 2400);
    };
    var res = writeBackInputText(targetInput, snapshot.originText, snapshot.originChips, snapshot.originLexicalSnapshot, canCommitRestore);
    if (res && typeof res.then === "function") {
      res.then(onDone);
      return;
    }
    onDone(Boolean(res));
  }

  function showOptimizeSuccessToast(res, unchanged, undoSnapshot) {
    var usedModel = pick(res, "model_id", "modelId", "model") || "";
    var durMs = pick(res, "duration_ms", "durationMs");
    var msg = unchanged ? tHud("optAlreadyClear") : tHud("optDone");
    if (usedModel) {
      msg += " · " + usedModel;
    }
    if (durMs) {
      msg += " (" + formatDurationMs(durMs) + ")";
    }
    if (!unchanged && undoSnapshot) {
      showToast(msg, 6500, {
        label: tHud("optUndoAction"),
        onClick: function () {
          restoreOptimizedDraft(undoSnapshot);
        }
      });
      return;
    }
    showToast(msg, 2400);
  }

  function applyOptimizeReply(res, request) {
    var { originKey, entry, myGen, inputEl, originNormalized, originChips } = request;
    if (state.unmounted || myGen !== entry.gen) {
      return;
    }
    var optimized = pick(res, "optimized_text", "optimizedText", "optimized_prompt", "optimizedPrompt", "text", "result");
    if (typeof optimized !== "string" || !optimized.trim()) {
      throw new Error(tHud("optEmptyResult"));
    }
    var optimizedText = optimized.trim();

    if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
      entry.optimizing = false;
      entry.activeReqId = "";
      entry.mode = "idle";
      pruneOptimizeSessionIfIdle(originKey);
      return;
    }

    var targetInput = (inputEl && inputEl.isConnected ? inputEl : null) || findComposerInput();
    var liveSerialized = serializeInputWithChips(targetInput);
    var liveText = liveSerialized.text;
    if (!liveText) {
      setOptimizeSessionState(originKey, "idle");
      showToast(tHud("optInputCleared"), 2000);
      return;
    }
    if (normalizeComparableInput(liveText) !== originNormalized) {
      setOptimizeSessionState(originKey, "idle");
      showToast(tHud("optInputChanged"), 2200);
      return;
    }

    var unchanged = normalizeComparableInput(optimizedText) === originNormalized;
    var undoSnapshot = unchanged ? null : {
      originKey: originKey,
      inputEl: targetInput,
      originText: liveText,
      originChips: liveSerialized.chips || originChips,
      originLexicalSnapshot: liveSerialized.lexicalSnapshot,
      writtenText: optimizedText,
      writtenNormalized: normalizeComparableInput(optimizedText)
    };

    var finishSuccess = function (written) {
      if (state.unmounted || myGen !== entry.gen) {
        return;
      }
      if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
        entry.optimizing = false;
        entry.activeReqId = "";
        entry.mode = "idle";
        return;
      }
      if (!written) {
        return copyTextToClipboard(formatChipsForClipboard(optimizedText, liveSerialized.chips || originChips)).then(function (copied) {
          if (state.unmounted || myGen !== entry.gen) {
            return;
          }
          if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
            entry.optimizing = false;
            entry.activeReqId = "";
            entry.mode = "idle";
            return;
          }
          setOptimizeSessionState(originKey, "error");
          showToast(copied ? tHud("optCopiedFallback") : tHud("optWriteFailed"), 3200);
          scheduleOptimizeBtnReset(originKey, myGen, 2000);
        });
      }
      syncOptimizeButtonVisibility(state.observedFooter);
      setOptimizeSessionState(originKey, "success");
      showOptimizeSuccessToast(res, unchanged, undoSnapshot);
      scheduleOptimizeBtnReset(originKey, myGen, 1600);
    };

    if (unchanged) {
      placeCaretAtEnd(targetInput);
      return finishSuccess(true);
    }

    var canCommitFn = function () {
      if (state.unmounted || myGen !== entry.gen) {
        return false;
      }
      if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
        return false;
      }
      return Boolean(targetInput && targetInput.isConnected);
    };
    var writeResult = writeBackInputText(targetInput, optimizedText, liveSerialized.chips, liveSerialized.lexicalSnapshot, canCommitFn);
    if (writeResult && typeof writeResult.then === "function") {
      return writeResult.then(finishSuccess);
    }
    return finishSuccess(Boolean(writeResult));
  }

  var OPT_MAX_CHARS = 24000;
  var OPT_MAX_BYTES = 32768;

  function utf8ByteLength(text) {
    var str = String(text || "");
    if (typeof TextEncoder === "function") {
      try {
        return new TextEncoder().encode(str).length;
      } catch (_) {
        // 忽略沙箱环境 TextEncoder 异常，回退按 UTF-8 码点估算
      }
    }
    var bytes = 0;
    for (var i = 0; i < str.length; i++) {
      var code = str.charCodeAt(i);
      if (code < 0x80) {
        bytes += 1;
      } else if (code < 0x800) {
        bytes += 2;
      } else if (code >= 0xd800 && code <= 0xdbff && i + 1 < str.length) {
        bytes += 4;
        i += 1;
      } else {
        bytes += 3;
      }
    }
    return bytes;
  }

  function isTrivialPromptInput(rawText) {
    var stripped = String(rawText || "")
      .replace(/\[\[CHIP_\d+(?::[^\]\r\n]*)?\]\]/g, " ")
      .trim();
    if (!stripped) {
      return true;
    }
    return /^\/[A-Za-z0-9_.:-]+$/.test(stripped);
  }

  function handleOptimizeClick() {
    if (state.unmounted) {
      return;
    }
    var originConvId = detectConversationId();
    var originKey = getOptimizeScopeKey(originConvId);
    var currentEntry = getOptimizeSession(originKey, false);
    if (currentEntry && currentEntry.optimizing) {
      cancelOptimizeRequest(originKey, originConvId);
      return;
    }
    var inputEl = findComposerInput();
    var serialized = serializeInputWithChips(inputEl);
    var rawText = serialized.text;
    var originChips = serialized.chips;
    if (!rawText) {
      syncOptimizeButtonVisibility(state.observedFooter);
      showToast(tHud("optEmptyInput"), 2200);
      return;
    }
    if (isTrivialPromptInput(rawText)) {
      showToast(tHud("optAlreadyClear"), 1800);
      return;
    }
    if (rawText.length > OPT_MAX_CHARS || utf8ByteLength(rawText) > OPT_MAX_BYTES) {
      showToast(tHud("optInputTooLong"), 2800);
      return;
    }

    var originNormalized = normalizeComparableInput(rawText);
    var entry = getOptimizeSession(originKey, true);
    if (entry.resetTimer) {
      clearTimeout(entry.resetTimer);
      entry.resetTimer = null;
    }
    var myGen = ++entry.gen;
    var reqId = nextBridgeReqId();
    entry.activeReqId = reqId;
    entry.optimizing = true;
    setOptimizeSessionState(originKey, "loading");

    var request = { originKey, entry, myGen, inputEl, originNormalized, originChips };
    var bridgePayload = { text: rawText, conversationId: originConvId };
    var presetIds = typeof getActiveOptimizePresetIds === "function" ? getActiveOptimizePresetIds() : [];
    if (presetIds.length > 0) {
      bridgePayload.presetIds = presetIds;
    }
    // The backend has 60 s including retries. Allow the final CDP reply time to arrive.
    callBridge("optimize_prompt", bridgePayload, 70000, reqId)
      .then(function (res) {
        return applyOptimizeReply(res, request);
      })
      .catch(function (err) {
        if (state.unmounted || myGen !== entry.gen) {
          return;
        }
        if (getOptimizeScopeKey(state.observedFooter) !== originKey) {
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          return;
        }
        setOptimizeSessionState(originKey, "error");
        var errMsg = (err && err.message) || tHud("optFailed");
        if (errMsg === "请求 Studio 后端超时" || matchesHudMessage(errMsg, "errBridgeTimeout")) {
          errMsg = tHud("optTimeout");
        }
        showToast(errMsg, 3200);
        scheduleOptimizeBtnReset(originKey, myGen, 2000);
      })
      .finally(function () {
        if (myGen === entry.gen) {
          entry.optimizing = false;
          entry.activeReqId = "";
          if (entry.mode === "loading") {
            entry.mode = "idle";
          }
          pruneOptimizeSessionIfIdle(originKey);
        }
        syncOptimizeButtonVisibility(state.observedFooter);
      });
  }

  var PREDICTION_SEND_COOLDOWN_MS = 600;
  var PREDICTION_PENDING_TTL_MS = 300000;
  var PREDICTION_NEW_CHAT_TTL_MS = 15000;
  var PREDICTION_INITIAL_DEBOUNCE_MS = 320;
  var PREDICTION_RETRY_DELAYS_MS = [450, 700, 1000, 1300, 1600];
  var PREDICTION_MAP_LIMIT = 32;

  // enabled: null=未收到开关, true=开启, false=关闭；
  // pendingByConv 跨切会话保留待预测轮次；turnSigByConv 记录各会话基线轮次签名以捕获漏掉 streaming 帧的快答；
  // inflight 记录防抖/请求中；cached 保存本轮已生成的候选以便清空后复显；view 为当前灰字浮层。
  var prediction = {
    enabled: null,
    pendingByConv: new Map(),
    turnSigByConv: new Map(),
    inflight: null,
    cached: null,
    view: null,
    composing: false,
    lastSendAt: 0,
    pendingNewChatAt: 0,
    cooldownTimer: null
  };

  function setBoundedPredictionEntry(map, key, value) {
    if (!map || !key) return;
    if (map.has(key)) map.delete(key);
    map.set(key, value);
    while (map.size > PREDICTION_MAP_LIMIT) {
      var oldest = map.keys().next().value;
      if (oldest === undefined) break;
      map.delete(oldest);
    }
  }

  function clearPredictionCooldownTimer() {
    if (prediction.cooldownTimer) {
      clearTimeout(prediction.cooldownTimer);
      prediction.cooldownTimer = null;
    }
  }

  function armPendingPrediction(conv, sinceMs) {
    if (!conv || prediction.enabled === false) return;
    var now = Date.now();
    var existing = prediction.pendingByConv.get(conv);
    if (existing) {
      existing.armedAt = now;
      if (existing.since <= 0 && sinceMs > 0) existing.since = sinceMs;
      return;
    }
    setBoundedPredictionEntry(prediction.pendingByConv, conv, { since: sinceMs > 0 ? sinceMs : 0, armedAt: now });
  }

  function getActivePendingPrediction(conv) {
    if (!conv) return null;
    var entry = prediction.pendingByConv.get(conv);
    if (!entry) return null;
    if (Date.now() - entry.armedAt > PREDICTION_PENDING_TTL_MS) {
      prediction.pendingByConv.delete(conv);
      return null;
    }
    return entry;
  }

  function notePredictionHostRunning(conv) {
    if (!conv || prediction.enabled === false) return;
    cancelPredictionInflight();
    clearPredictionCache();
    armPendingPrediction(conv, Date.now());
  }

  function syncPredictionPreference(data) {
    if (!data) {
      prediction.enabled = null;
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    prediction.enabled = Boolean(pick(data, "prediction_enabled", "predictionEnabled"));
    if (!prediction.enabled) {
      resetPrediction(true);
      return;
    }
    syncCachedPredictionDisplay();
    tryTriggerPendingPrediction(state.lastConversationId);
  }

  function cancelPredictionInflight() {
    var p = prediction.inflight;
    if (!p) return;
    prediction.inflight = null;
    clearTimeout(p.timer);
    if (!p.reqId) return;
    var pending = state.pending.get(p.reqId);
    if (pending) {
      state.pending.delete(p.reqId);
      clearTimeout(pending.timer);
      pending.reject(new Error("canceled"));
    }
    try {
      window.__studioBridge(JSON.stringify({ reqId: nextBridgeReqId(), action: "cancel_prediction", targetReqId: p.reqId }));
    } catch (_) { /* 宿主已断开。 */ }
  }

  function clearPredictionCache() {
    prediction.cached = null;
    hidePredictionGhost();
  }

  function resetPrediction(clearAll) {
    prediction.composing = false;
    clearPredictionCooldownTimer();
    cancelPredictionInflight();
    clearPredictionCache();
    if (clearAll) {
      prediction.pendingByConv.clear();
      prediction.turnSigByConv.clear();
      prediction.pendingNewChatAt = 0;
    }
  }

  function onPredictionConversationSwitch(nextConv) {
    resetPrediction(false);
    var conv = sanitizeConvId(nextConv || "");
    if (!conv) return;
    if (prediction.pendingNewChatAt > 0 && Date.now() - prediction.pendingNewChatAt <= PREDICTION_NEW_CHAT_TTL_MS) {
      armPendingPrediction(conv, prediction.pendingNewChatAt);
      prediction.pendingNewChatAt = 0;
    }
  }

  function dismissPredictionByUser() {
    clearPredictionCooldownTimer();
    if (state.lastConversationId) {
      prediction.pendingByConv.delete(state.lastConversationId);
    }
    cancelPredictionInflight();
    clearPredictionCache();
  }

  function notePredictionSend() {
    var now = Date.now();
    prediction.lastSendAt = now;
    clearPredictionCooldownTimer();
    cancelPredictionInflight();
    clearPredictionCache();
    var conv = sanitizeConvId(detectConversationId(state.observedFooter) || state.lastConversationId || "");
    if (!conv) {
      prediction.pendingNewChatAt = now;
    } else {
      prediction.pendingByConv.delete(conv);
    }
  }

  function isPredictionSendButton(btn) {
    if (!btn || btn.disabled) return false;
    if (btn.type === "submit") return true;
    var hint = [btn.getAttribute("data-testid"), btn.getAttribute("aria-label"), btn.getAttribute("title")].join(" ");
    return /(?:send|submit|发送|傳送)/i.test(hint);
  }

  function isWithinPredictionSendCooldown() {
    if (!(prediction.lastSendAt > 0)) return false;
    var elapsed = Date.now() - prediction.lastSendAt;
    return elapsed >= 0 && elapsed < PREDICTION_SEND_COOLDOWN_MS;
  }

  function hasQueuedComposerMessages(card) {
    return isWithinPredictionSendCooldown() || hasHostQueuedMessages(card);
  }

  function resolvePredictionStatus(perfData) {
    var status = pick(perfData, "status");
    if (status) return status;
    return hasSnapshotFields(perfData) ? "ok" : "";
  }

  function canDisplayPredictionForConv(conv, input) {
    if (state.unmounted || prediction.enabled !== true || !conv || conv !== state.lastConversationId ||
        conv !== detectConversationId() || !state.metrics || pick(state.metrics, "conversation_id", "conversationId") !== conv ||
        resolvePredictionStatus(pick(state.metrics, "performance", "metrics")) !== "ok" ||
        numVal(pick(pick(state.metrics, "subagents"), "active_count", "activeCount"), 0) > 0 ||
        detectHostComposerRunning(state.observedFooter) || !input || input !== findComposerInput(state.observedFooter)) return false;
    if (typeof input.closest === "function" &&
        input.closest('[data-testid="subagent-tab-conversation"], [data-testid="side-question-tab-conversation"]')) return false;
    var card = findComposerCard(state.observedFooter);
    if (hasQueuedComposerMessages(card)) return false;
    try {
      return predictionInputEmpty(input, card);
    } catch (_) { return false; }
  }

  function syncCachedPredictionDisplay() {
    var cached = prediction.cached;
    if (!cached) {
      hidePredictionGhost();
      return;
    }
    var input = findComposerInput(state.observedFooter);
    if (!canDisplayPredictionForConv(cached.conv, input)) {
      hidePredictionGhost();
      return;
    }
    if (prediction.view && prediction.view.input === input && prediction.view.text === cached.text &&
        prediction.view.ghost && prediction.view.ghost.isConnected) {
      syncPredictionPlaceholders(prediction.view);
      positionPrediction();
      return;
    }
    showPredictionGhost(cached.conv, input, cached.text);
  }

  function syncPredictionOnDomMutation() {
    if (state.unmounted) return;
    if (prediction.inflight && (!prediction.inflight.input.isConnected || hasComposerInputText(prediction.inflight.input))) {
      cancelPredictionInflight();
    }
    if (prediction.view && (!prediction.view.input.isConnected || !prediction.view.ghost.isConnected || hasComposerInputText(prediction.view.input))) {
      hidePredictionGhost();
    }
    if (prediction.cached) {
      syncCachedPredictionDisplay();
    } else if (state.lastConversationId && prediction.pendingByConv.has(state.lastConversationId)) {
      tryTriggerPendingPrediction(state.lastConversationId);
    }
  }

  function extractPredictionTurnSig(view) {
    if (!view) return "";
    var perf = view.perfData;
    var ctx = view.ctxData;
    var parts = [];
    if (perf) {
      var logId = String(pick(perf, "log_id", "logId") || "").trim();
      var ts = numVal(pick(perf, "timestamp"), 0);
      var steps = numVal(pick(perf, "session_steps_count", "sessionStepsCount"), 0);
      var reqs = numVal(pick(perf, "session_request_count", "sessionRequestCount"), 0);
      if (logId) parts.push("l:" + logId);
      if (ts > 0) parts.push("t:" + ts);
      if (steps > 0) parts.push("s:" + steps);
      if (reqs > 0) parts.push("r:" + reqs);
    }
    if (ctx) {
      var ctxSteps = numVal(pick(ctx, "steps_count", "stepsCount"), 0);
      if (ctxSteps > 0) parts.push("c:" + ctxSteps);
    }
    return parts.join("|");
  }

  function schedulePredictionCooldownRecheck(conv) {
    if (prediction.cooldownTimer || state.unmounted || !conv) return;
    var remain = Math.max(40, PREDICTION_SEND_COOLDOWN_MS - (Date.now() - prediction.lastSendAt) + 20);
    prediction.cooldownTimer = setTimeout(function () {
      prediction.cooldownTimer = null;
      if (!state.unmounted) tryTriggerPendingPrediction(conv);
    }, remain);
  }

  function tryTriggerPendingPrediction(conv) {
    if (state.unmounted || prediction.enabled !== true || !conv) return false;
    var pending = getActivePendingPrediction(conv);
    if (!pending) return false;
    if (prediction.inflight && prediction.inflight.conv === conv) return true;
    var card = findComposerCard(state.observedFooter);
    if (hasHostQueuedMessages(card)) {
      prediction.pendingByConv.delete(conv);
      cancelPredictionInflight();
      clearPredictionCache();
      return false;
    }
    if (isWithinPredictionSendCooldown()) {
      schedulePredictionCooldownRecheck(conv);
      return false;
    }
    var input = findComposerInput(state.observedFooter);
    if (!canDisplayPredictionForConv(conv, input)) return false;
    startPredictionInflight(conv, pending.since, Date.now(), input);
    return true;
  }

  function syncPromptPrediction(view) {
    if (prediction.enabled === false) return resetPrediction(true);
    var conv = sanitizeConvId(pick(view.data, "conversation_id", "conversationId") || "");
    if (!conv || conv !== state.lastConversationId) return resetPrediction(false);
    var status = resolvePredictionStatus(view.perfData);
    var isRunning = status === "streaming" || view.hostRunning || view.activeSubCount > 0;
    if (isRunning) {
      cancelPredictionInflight();
      clearPredictionCache();
      armPendingPrediction(conv, Date.now());
      return;
    }
    var turnSig = extractPredictionTurnSig(view);
    if (status === "error" || status === "canceled") {
      prediction.pendingByConv.delete(conv);
      if (turnSig) setBoundedPredictionEntry(prediction.turnSigByConv, conv, turnSig);
      resetPrediction(false);
      return;
    }
    if (status !== "ok") {
      // 尚未收到有效 perf 快照（如切会话后的 syncing 帧）时仅暂停展示，不销毁待预测状态。
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (turnSig) {
      var prevSig = prediction.turnSigByConv.get(conv);
      setBoundedPredictionEntry(prediction.turnSigByConv, conv, turnSig);
      // 轮询间隙漏掉极短 streaming 帧时，依据轮次步数/请求签名推进补挂一次预测。
      if (prevSig && prevSig !== turnSig && !prediction.pendingByConv.has(conv)) {
        clearPredictionCache();
        armPendingPrediction(conv, 0);
      }
    }
    var card = findComposerCard(state.observedFooter);
    if (hasHostQueuedMessages(card)) {
      prediction.pendingByConv.delete(conv);
      cancelPredictionInflight();
      clearPredictionCache();
      return;
    }
    if (getActivePendingPrediction(conv)) {
      if (prediction.enabled !== true) return;
      tryTriggerPendingPrediction(conv);
      return;
    }
    if (prediction.inflight && !canDisplayPredictionForConv(prediction.inflight.conv, prediction.inflight.input)) {
      cancelPredictionInflight();
    }
    syncCachedPredictionDisplay();
  }

  function startPredictionInflight(conv, since, ended, input) {
    cancelPredictionInflight();
    var p = { conv: conv, since: since, ended: ended, input: input, timer: null, reqId: "", retries: 0 };
    prediction.inflight = p;
    // 跨过网关退场期及宿主启动本地工具的短暂空档。
    p.timer = setTimeout(function () { requestPrediction(p); }, PREDICTION_INITIAL_DEBOUNCE_MS);
  }

  function requestPrediction(p) {
    if (p !== prediction.inflight) return;
    if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
    p.reqId = nextBridgeReqId();
    callBridge("predict_prompt", { conversationId: p.conv, sinceMs: p.since, endedMs: p.ended }, 14000, p.reqId)
      .then(function (res) {
        p.reqId = "";
        if (p !== prediction.inflight) return;
        if (res && res.pending === true) {
          if (p.retries < PREDICTION_RETRY_DELAYS_MS.length) {
            var delay = PREDICTION_RETRY_DELAYS_MS[p.retries];
            p.retries += 1;
            if (!canDisplayPredictionForConv(p.conv, p.input)) return cancelPredictionInflight();
            p.timer = setTimeout(function () { requestPrediction(p); }, delay);
            return;
          }
          prediction.pendingByConv.delete(p.conv);
          prediction.inflight = null;
          return;
        }
        prediction.inflight = null;
        prediction.pendingByConv.delete(p.conv);
        var text = res && typeof res.text === "string" ? res.text.trim() : "";
        if (!text || state.unmounted || prediction.enabled !== true || p.conv !== state.lastConversationId || p.conv !== detectConversationId()) return;
        prediction.cached = { conv: p.conv, text: text };
        syncCachedPredictionDisplay();
      })
      .catch(function () {
        if (p === prediction.inflight) prediction.inflight = null;
      });
  }

  function onPredictionEdit(ev) {
    if (state.unmounted || !ev) return;
    var input = (prediction.view && prediction.view.input) || (prediction.inflight && prediction.inflight.input) || findComposerInput(state.observedFooter);
    if (!input || !ev.target || !input.contains(ev.target)) return;
    if (ev.type === "compositionstart") {
      prediction.composing = true;
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (ev.type === "compositionend") {
      prediction.composing = false;
      if (prediction.cached) syncCachedPredictionDisplay();
      else tryTriggerPendingPrediction(state.lastConversationId);
      return;
    }
    if (ev.type === "beforeinput") {
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (ev.type === "paste" || ev.type === "cut") {
      cancelPredictionInflight();
      hidePredictionGhost();
      setTimeout(function () {
        if (state.unmounted) return;
        if (prediction.cached) syncCachedPredictionDisplay();
        else tryTriggerPendingPrediction(state.lastConversationId);
      }, 0);
      return;
    }
    if (hasComposerInputText(input)) {
      cancelPredictionInflight();
      hidePredictionGhost();
      return;
    }
    if (prediction.cached) {
      syncCachedPredictionDisplay();
    } else {
      tryTriggerPendingPrediction(state.lastConversationId);
    }
  }

  function handlePredictionKey(ev) {
    var input = (prediction.view && prediction.view.input) || (prediction.inflight && prediction.inflight.input) || findComposerInput(state.observedFooter);
    if (!input || !ev.target || !input.contains(ev.target)) return false;
    if (ev.key === "Escape") {
      if (prediction.view || prediction.inflight || (state.lastConversationId && prediction.pendingByConv.has(state.lastConversationId))) {
        dismissPredictionByUser();
      }
      return false;
    }
    if (ev.key === "Enter" && !ev.shiftKey && !ev.altKey && !ev.ctrlKey && !ev.metaKey && !ev.isComposing && ev.keyCode !== 229) {
      if (hasComposerInputText(input)) notePredictionSend();
      return false;
    }
    if (ev.isComposing || ev.keyCode === 229) {
      cancelPredictionInflight();
      hidePredictionGhost();
      return false;
    }
    if (ev.key === "Backspace" || ev.key === "Delete") {
      cancelPredictionInflight();
      hidePredictionGhost();
      setTimeout(function () {
        if (state.unmounted) return;
        if (prediction.cached) syncCachedPredictionDisplay();
        else tryTriggerPendingPrediction(state.lastConversationId);
      }, 0);
      return false;
    }
    var isAcceptKey = ev.key === "Tab" || ev.key === "ArrowRight";
    if (!isAcceptKey || ev.repeat || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.defaultPrevented) return false;
    var v = prediction.view;
    if (!v || !v.ghost || !v.ghost.isConnected || !canDisplayPredictionForConv(v.conv, v.input) || state.openHudPopover ||
        document.querySelector('[role="listbox"] [aria-selected="true"], [role="menu"] [data-highlighted]')) {
      hidePredictionGhost();
      return false;
    }
    var live = serializeInputWithChips(v.input);
    hidePredictionGhost();
    if (live.text || live.chips.length) return false;
    ev.preventDefault();
    ev.stopPropagation();
    if (ev.stopImmediatePropagation) ev.stopImmediatePropagation();
    var targetConv = v.conv;
    var targetInput = v.input;
    var targetText = v.text;
    var canCommit = function () {
      return !state.unmounted && prediction.enabled === true && !prediction.composing && targetInput.isConnected &&
        detectConversationId() === targetConv && findComposerInput() === targetInput &&
        (readInputText(targetInput) === targetText || predictionInputEmpty(targetInput, findComposerCard(state.observedFooter)));
    };
    writeBackInputText(targetInput, targetText, [], live.lexicalSnapshot, canCommit);
    return true;
  }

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

  var FILE_ACTIONS_MAX_SIBLINGS = 32;
  var FILE_ACTIONS_CODE_PATH_RE = /^(?:file:\/\/\/?|~[\\/]|\/(?:Users|home|tmp|var|opt|etc|Volumes|Applications|Library|private|mnt|srv|media)\/|[A-Za-z]:[\\/])/;

  function isEditableOrHudNode(node) {
    if (!node) {
      return false;
    }
    var cur = node;
    for (var depth = 0; cur && depth < 16; depth += 1) {
      if (cur === state.hudEl || cur === state.topEl) {
        return true;
      }
      if (state.fileMenu && (cur === state.fileMenu.root || cur === state.fileMenu.toast)) {
        return true;
      }
      if (typeof cur.getAttribute === "function") {
        if (cur.getAttribute(HUD_ATTR) || cur.getAttribute(HUD_TOP_ATTR) || cur.getAttribute("data-studio-hud-portal") || cur.getAttribute(HUD_SIDEBAR_ATTR) || cur.getAttribute("data-studio-hud-sb-launcher")) {
          return true;
        }
        if (cur.getAttribute("data-testid") === "agent-input-box" || cur.getAttribute("contenteditable") === "true") {
          return true;
        }
      }
      var tag = String(cur.tagName || "").toUpperCase();
      if (tag === "INPUT" || tag === "TEXTAREA" || cur.isContentEditable) {
        return true;
      }
      cur = cur.parentElement || cur.parentNode;
    }
    return false;
  }

  function looksLikeLocalFileRef(raw) {
    var s = String(raw || "").trim();
    if (!s || s.length > 1024 || /[\r\n\x00]/.test(s)) {
      return false;
    }
    if (/^file:\/\//i.test(s)) {
      return !/^file:\/\/[^/]/i.test(s) || /^file:\/\/localhost\//i.test(s);
    }
    return FILE_ACTIONS_CODE_PATH_RE.test(s);
  }

  function looksLikeCodeFilePath(raw) {
    var s = String(raw || "").trim();
    if (!s || s.length > 512 || /[\r\n\t\x00]/.test(s)) {
      return false;
    }
    if (!FILE_ACTIONS_CODE_PATH_RE.test(s)) {
      return false;
    }
    // 排除含明显句子空格的普通文本；路径允许少量空格但不超过 4 段
    var spaces = s.match(/ /g);
    if (spaces && spaces.length > 4) {
      return false;
    }
    if (/^file:\/\//i.test(s)) {
      return !/^file:\/\/[^/]/i.test(s) || /^file:\/\/localhost\//i.test(s);
    }
    var slashCount = (s.match(/[\\/]/g) || []).length;
    return slashCount >= 2 || /\.[A-Za-z0-9]{1,10}(?:#L\d+(?:-L?\d+)?|:\d+(?::\d+)?)?$/.test(s);
  }

  function readElementFileRef(node) {
    if (!node || typeof node.getAttribute !== "function") {
      return "";
    }
    var tag = String(node.tagName || "").toUpperCase();
    if (tag === "A") {
      var href = String(node.getAttribute("href") || node.href || "").trim();
      if (/^file:\/\//i.test(href) && looksLikeLocalFileRef(href)) {
        return href;
      }
    }
    if (tag === "IMG") {
      var src = String(node.getAttribute("src") || node.src || "").trim();
      if (/^file:\/\//i.test(src) && looksLikeLocalFileRef(src)) {
        return src;
      }
    }
    var attrs = ["data-file-path", "data-filepath", "data-uri", "data-href", "data-path"];
    for (var i = 0; i < attrs.length; i += 1) {
      var val = String(node.getAttribute(attrs[i]) || "").trim();
      if (val && looksLikeLocalFileRef(val)) {
        return val;
      }
    }
    if (tag === "CODE") {
      var text = String(node.textContent || "").trim();
      if (looksLikeCodeFilePath(text)) {
        return text;
      }
    }
    return "";
  }

  function resolveFileTargetFromNode(startNode) {
    if (!startNode || isEditableOrHudNode(startNode)) {
      return null;
    }
    var cur = startNode;
    if (cur.nodeType === 3) {
      cur = cur.parentElement || cur.parentNode;
    }
    for (var depth = 0; cur && depth < 8; depth += 1) {
      var ref = readElementFileRef(cur);
      if (ref) {
        return { node: cur, rawPath: ref };
      }
      cur = cur.parentElement || cur.parentNode;
    }
    return null;
  }

  function stripFileAnchorForDisplay(raw) {
    var s = String(raw || "").trim();
    if (/^file:\/\//i.test(s)) {
      s = s.replace(/[?#].*$/, "");
      s = s.replace(/^file:\/\/localhost/i, "").replace(/^file:\/\//i, "");
      if (/^\/[A-Za-z]:\//.test(s)) {
        s = s.slice(1);
      }
      try {
        s = decodeURIComponent(s);
      } catch (_) {
        // 保留原始编码文本
      }
      return s;
    }
    return s.replace(/#L\d+(?:-L?\d+)?$/i, "").replace(/:\d+(?::\d+)?$/, "");
  }

  function extractDisplayPathMeta(rawPath) {
    var clean = stripFileAnchorForDisplay(rawPath);
    var normalized = clean.replace(/\\/g, "/");
    var trimmed = normalized.length > 1 ? normalized.replace(/\/+$/, "") : normalized;
    var slash = trimmed.lastIndexOf("/");
    var name = slash >= 0 ? trimmed.slice(slash + 1) : trimmed;
    var dir = slash > 0 ? trimmed.slice(0, slash) : (slash === 0 ? "/" : "");
    var dot = name.lastIndexOf(".");
    var ext = dot > 0 ? name.slice(dot).toLowerCase() : "";
    return {
      rawPath: String(rawPath || ""),
      displayPath: clean,
      name: name || clean,
      dir: dir,
      ext: ext
    };
  }

  function shortenDirPath(dir) {
    var s = String(dir || "").replace(/\\/g, "/");
    s = s.replace(/^\/Users\/[^/]+(?=\/|$)/, "~").replace(/^\/home\/[^/]+(?=\/|$)/, "~");
    if (s.length <= 44) {
      return s;
    }
    var parts = s.split("/").filter(Boolean);
    if (parts.length <= 2) {
      return "…" + s.slice(-42);
    }
    var prefix = s.charAt(0) === "/" ? "/" : "";
    return prefix + parts[0] + "/…/" + parts.slice(-2).join("/");
  }

  function findMessageScopeForFiles(anchorNode) {
    if (!anchorNode) {
      return null;
    }
    var semanticSelectors = [
      "[data-message-id]",
      "[data-turn-id]",
      "[data-testid*='message']",
      "[data-testid*='turn']",
      "article",
      "[role='article']",
      ".markdown-body",
      ".prose"
    ];
    if (typeof anchorNode.closest === "function") {
      for (var i = 0; i < semanticSelectors.length; i += 1) {
        try {
          var matched = anchorNode.closest(semanticSelectors[i]);
          if (matched && matched !== document.body && matched !== document.documentElement) {
            return matched;
          }
        } catch (_) {
          // 忽略不支持的选择器
        }
      }
    }
    var cur = anchorNode.parentElement || anchorNode.parentNode;
    var best = null;
    for (var depth = 0; cur && cur !== document.body && cur !== document.documentElement && depth < 6; depth += 1) {
      if (typeof cur.querySelector === "function" && cur.querySelector("[data-testid='agent-input-box']")) {
        break;
      }
      best = cur;
      if (typeof cur.querySelectorAll === "function" && cur.querySelectorAll("a[href^='file://'], img[src^='file://']").length >= 2) {
        return cur;
      }
      cur = cur.parentElement || cur.parentNode;
    }
    return best;
  }

  function collectSiblingFilePaths(anchorNode, primaryRaw) {
    var result = [];
    var seen = Object.create(null);
    function addRaw(raw) {
      if (!raw || result.length >= FILE_ACTIONS_MAX_SIBLINGS) {
        return;
      }
      var key = stripFileAnchorForDisplay(raw);
      if (!key || seen[key]) {
        return;
      }
      seen[key] = true;
      result.push(raw);
    }
    addRaw(primaryRaw);
    var scope = findMessageScopeForFiles(anchorNode);
    if (!scope || typeof scope.querySelectorAll !== "function") {
      return result;
    }
    var nodes = scope.querySelectorAll("a[href^='file://'], img[src^='file://'], [data-file-path], [data-filepath], [data-uri^='file://']");
    for (var i = 0; i < nodes.length && result.length < FILE_ACTIONS_MAX_SIBLINGS; i += 1) {
      var ref = readElementFileRef(nodes[i]);
      if (ref) {
        addRaw(ref);
      }
    }
    return result;
  }

  function detectFallbackFilePlatform() {
    try {
      var nav = typeof navigator !== "undefined" ? navigator : null;
      var raw = String((nav && (nav.platform || nav.userAgent)) || "").toLowerCase();
      if (raw.indexOf("mac") >= 0) return "darwin";
      if (raw.indexOf("win") >= 0) return "windows";
    } catch (_) {
      // 忽略平台嗅探异常
    }
    return "linux";
  }

  function fileActionPlatform() {
    return state.fileActionsPlatform || detectFallbackFilePlatform();
  }

  function fileManagerRevealLabel() {
    var plat = fileActionPlatform();
    if (plat === "darwin") return tHud("fileRevealFinder");
    if (plat === "windows") return tHud("fileRevealExplorer");
    return tHud("fileRevealManager");
  }

  function fileManagerShortName() {
    var plat = fileActionPlatform();
    if (plat === "darwin") return tHud("fileFinderName");
    return tHud(plat === "windows" ? "fileExplorerName" : "fileManagerName");
  }

  function createFileMenuIconSvg(kind) {
    var svg = svgEl("svg", { class: "agy-studio-hud-fm-ico", viewBox: "0 0 16 16", width: "14", height: "14", fill: "none", stroke: "currentColor", "stroke-width": "1.5", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" });
    var paths = {
      finder: ["M2 4.2A1.2 1.2 0 0 1 3.2 3h3l1.3 1.4h5.3A1.2 1.2 0 0 1 14 5.6v6.2a1.2 1.2 0 0 1-1.2 1.2H3.2A1.2 1.2 0 0 1 2 11.8z", "M9.5 8.5l2 2", "M10.4 8.5a2 2 0 1 1-4 0 2 2 0 0 1 4 0z"],
      open: ["M9.5 2.5h4v4", "M13.5 2.5L7.5 8.5", "M12 8.8v3.5a1.2 1.2 0 0 1-1.2 1.2H3.7a1.2 1.2 0 0 1-1.2-1.2V5.2A1.2 1.2 0 0 1 3.7 4h3.5"],
      apps: ["M2.5 2.5h4.2v4.2H2.5z", "M9.3 2.5h4.2v4.2H9.3z", "M2.5 9.3h4.2v4.2H2.5z", "M9.3 9.3h4.2v4.2H9.3z"],
      copy: ["M5.5 5.5h7.2v7.8H5.5z", "M3.3 10.5V3.3h7.2"],
      files: ["M4.5 2.5h5.2l2.8 2.8v6.2a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1v-8a1 1 0 0 1 1-1z", "M2.5 5.5v7.2a1 1 0 0 0 1 1h6.5"],
      link: ["M6.5 9.5l3-3", "M8.3 5.2l1.2-1.2a2.2 2.2 0 0 1 3.1 3.1l-1.2 1.2", "M7.7 10.8l-1.2 1.2a2.2 2.2 0 0 1-3.1-3.1l1.2-1.2"],
      text: ["M3.5 3.5h9", "M3.5 7h9", "M3.5 10.5h6"],
      save: ["M3 2.5h8.2L13.5 4.8v8.7H3z", "M5.5 2.5v3.5h5V2.5", "M5.5 13.5V9.5h5v4"],
      shield: ["M8 2.2l4.8 1.8v3.6c0 3.1-2.1 5.3-4.8 6.2-2.7-.9-4.8-3.1-4.8-6.2V4z"],
      file: ["M4 2.2h5.2L12.5 5.5v8.3H4z", "M9 2.2v3.5h3.5"],
      folder: ["M2 4.2A1.2 1.2 0 0 1 3.2 3h3l1.3 1.4h5.3A1.2 1.2 0 0 1 14 5.6v6.2a1.2 1.2 0 0 1-1.2 1.2H3.2A1.2 1.2 0 0 1 2 11.8z"]
    }[kind] || ["M4 2.2h5.2L12.5 5.5v8.3H4z"];
    for (var i = 0; i < paths.length; i += 1) {
      svg.appendChild(svgEl("path", { d: paths[i] }));
    }
    return svg;
  }

  function syncFileActionsPreference(reply) {
    if (reply && typeof reply === "object") {
      if (typeof reply.file_actions_enabled === "boolean") {
        state.fileActionsEnabled = reply.file_actions_enabled;
      }
      if (typeof reply.file_actions_platform === "string" && reply.file_actions_platform) {
        state.fileActionsPlatform = reply.file_actions_platform;
      }
    }
    if (state.fileActionsEnabled === false) {
      closeFileActionMenu();
    }
  }

  function ensureFileMenuState() {
    if (!state.fileMenu) {
      state.fileMenu = {
        root: null,
        toast: null,
        toastTimer: null,
        open: false,
        gen: 0,
        x: 0,
        y: 0,
        target: null,
        siblingPaths: [],
        inspect: null,
        inspectLoading: false,
        appsOpen: false,
        appsLoading: false,
        bound: false
      };
    }
    return state.fileMenu;
  }

  function ensureFileMenuToast() {
    var fm = ensureFileMenuState();
    if (!fm.toast) {
      var node = el("div", "agy-studio-hud-file-toast");
      node.setAttribute("data-studio-hud-portal", "1");
      node.setAttribute("role", "status");
      fm.toast = node;
    }
    if (document.body && fm.toast.parentNode !== document.body) {
      document.body.appendChild(fm.toast);
    }
    syncTheme();
    return fm.toast;
  }

  function showFileActionToast(message, tone) {
    if (state.unmounted || !message) {
      return;
    }
    var fm = ensureFileMenuState();
    var toast = ensureFileMenuToast();
    toast.textContent = String(message);
    setClassFlag(toast, "is-error", tone === "error");
    setClassFlag(toast, "is-warn", tone === "warn");
    toast.classList.add("is-visible");
    if (fm.toastTimer) {
      clearTimeout(fm.toastTimer);
    }
    fm.toastTimer = setTimeout(function () {
      fm.toastTimer = null;
      if (fm.toast) {
        fm.toast.classList.remove("is-visible");
      }
    }, tone === "error" ? 3200 : 2200);
  }

  function clearChildren(node) {
    while (node && node.firstChild) {
      node.removeChild(node.firstChild);
    }
  }

  function createMenuItemRow(opts) {
    var btn = el("button", "agy-studio-hud-fm-item" + (opts.primary ? " is-primary" : "") + (opts.sub ? " is-sub" : ""));
    btn.type = "button";
    btn.setAttribute("role", "menuitem");
    if (opts.disabled) {
      btn.disabled = true;
      btn.classList.add("is-disabled");
    }
    if (opts.title) {
      btn.title = opts.title;
    }
    var left = el("span", "agy-studio-hud-fm-item-l");
    if (opts.icon) {
      left.appendChild(createFileMenuIconSvg(opts.icon));
    }
    left.appendChild(el("span", "agy-studio-hud-fm-item-label", opts.label));
    btn.appendChild(left);
    if (opts.hint) {
      btn.appendChild(el("span", "agy-studio-hud-fm-item-hint", opts.hint));
    }
    if (typeof opts.onClick === "function" && !opts.disabled) {
      btn.addEventListener("click", function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        opts.onClick();
      });
    }
    return btn;
  }

  function positionFileActionMenu() {
    var fm = state.fileMenu;
    if (!fm || !fm.root || !fm.open) {
      return;
    }
    var menu = fm.root;
    var vw = window.innerWidth || (document.documentElement && document.documentElement.clientWidth) || 900;
    var vh = window.innerHeight || (document.documentElement && document.documentElement.clientHeight) || 700;
    var pad = 10;
    var rect = typeof menu.getBoundingClientRect === "function" ? menu.getBoundingClientRect() : null;
    var w = (rect && rect.width > 0) ? rect.width : 252;
    var h = (rect && rect.height > 0) ? rect.height : 260;
    var left = fm.x;
    var top = fm.y;
    if (left + w + pad > vw) {
      left = Math.max(pad, fm.x - w);
    }
    if (top + h + pad > vh) {
      top = Math.max(pad, vh - h - pad);
    }
    left = Math.max(pad, Math.min(left, Math.max(pad, vw - w - pad)));
    top = Math.max(pad, Math.min(top, Math.max(pad, vh - h - pad)));
    menu.style.left = Math.round(left) + "px";
    menu.style.top = Math.round(top) + "px";
  }

  function closeFileActionMenu() {
    var fm = state.fileMenu;
    if (!fm) {
      return;
    }
    fm.open = false;
    fm.appsOpen = false;
    fm.appsLoading = false;
    fm.gen += 1;
    if (fm.root) {
      fm.root.classList.remove("is-open");
      if (fm.root.parentNode) {
        fm.root.parentNode.removeChild(fm.root);
      }
    }
  }

  function appendOpenWithSection(menu, fm, targetPath, inspect) {
    var plat = (inspect && inspect.platform) || fileActionPlatform();
    if (plat !== "darwin" || (inspect && (inspect.is_directory || inspect.open_blocked))) {
      return;
    }
    var apps = (inspect && Array.isArray(inspect.apps)) ? inspect.apps : null;
    menu.appendChild(createMenuItemRow({
      icon: "apps",
      label: tHud("fileOpenWith"),
      hint: fm.appsOpen ? "▾" : "›",
      onClick: function () {
        fm.appsOpen = !fm.appsOpen;
        renderFileActionMenu();
        if (fm.appsOpen && !apps && !fm.appsLoading) {
          loadFileInspect(targetPath, true, fm.gen);
        }
      }
    }));
    if (!fm.appsOpen) {
      return;
    }
    var sub = el("div", "agy-studio-hud-fm-sublist");
    if (fm.appsLoading && !apps) {
      sub.appendChild(el("div", "agy-studio-hud-fm-note", tHud("fileOpenWithLoading")));
    } else if (!apps || apps.length === 0) {
      sub.appendChild(el("div", "agy-studio-hud-fm-note", tHud("fileOpenWithEmpty")));
    } else {
      for (var i = 0; i < apps.length; i += 1) {
        (function (appItem) {
          sub.appendChild(createMenuItemRow({
            sub: true,
            label: appItem.name,
            hint: appItem.is_default ? tHud("fileDefaultTag") : "",
            onClick: function () {
              runFileAction("open_with", targetPath, null, appItem.path);
            }
          }));
        })(apps[i]);
      }
    }
    menu.appendChild(sub);
  }

  function renderFileActionMenu() {
    var fm = state.fileMenu;
    if (!fm || !fm.root || !fm.open || !fm.target) {
      return;
    }
    var menu = fm.root;
    clearChildren(menu);
    var meta = fm.target;
    var inspect = fm.inspect;
    var exists = inspect ? Boolean(inspect.exists) : true;
    var targetPath = (inspect && inspect.path) || meta.rawPath;
    var displayName = (inspect && inspect.name) || meta.name;
    var displayDir = shortenDirPath((inspect && inspect.dir) || meta.dir);

    var head = el("div", "agy-studio-hud-fm-head");
    var headTop = el("div", "agy-studio-hud-fm-head-top");
    headTop.appendChild(createFileMenuIconSvg(inspect && inspect.is_directory ? "folder" : "file"));
    headTop.appendChild(el("span", "agy-studio-hud-fm-name", displayName));
    var badgeText = fm.inspectLoading && !inspect
      ? tHud("fileLoadingMeta")
      : (!exists ? tHud("fileNotFoundBadge") : (inspect && inspect.size_formatted) || "");
    if (badgeText) {
      headTop.appendChild(el("span", "agy-studio-hud-fm-badge" + (!exists ? " is-missing" : ""), badgeText));
    }
    head.appendChild(headTop);
    if (displayDir) {
      head.appendChild(el("div", "agy-studio-hud-fm-dir", displayDir));
    }
    menu.appendChild(head);

    if (!exists) {
      menu.appendChild(el("div", "agy-studio-hud-fm-note is-warn", tHud("fileNotFoundHint")));
      menu.appendChild(createMenuItemRow({
        icon: "link",
        label: tHud("fileCopyPath"),
        onClick: function () { runFileAction("copy_path", targetPath); }
      }));
      positionFileActionMenu();
      return;
    }

    menu.appendChild(createMenuItemRow({
      primary: true,
      icon: "finder",
      label: fileManagerRevealLabel(),
      onClick: function () { runFileAction("reveal", targetPath); }
    }));

    var blocked = Boolean(inspect && inspect.open_blocked);
    var defaultAppName = inspect && inspect.default_app && inspect.default_app.name ? inspect.default_app.name : "";
    menu.appendChild(createMenuItemRow({
      icon: blocked ? "shield" : "open",
      label: blocked ? tHud("fileOpenProtected", { manager: fileManagerShortName() }) : tHud("fileOpen"),
      hint: blocked ? "" : defaultAppName,
      disabled: blocked,
      title: (inspect && inspect.open_blocked_reason) || "",
      onClick: function () { runFileAction("open", targetPath); }
    }));

    appendOpenWithSection(menu, fm, targetPath, inspect);

    menu.appendChild(el("div", "agy-studio-hud-fm-sep"));
    menu.appendChild(createMenuItemRow({
      icon: "copy",
      label: tHud("fileCopy"),
      onClick: function () { runFileAction("copy_file", targetPath); }
    }));
    if (fm.siblingPaths && fm.siblingPaths.length >= 2) {
      menu.appendChild(createMenuItemRow({
        icon: "files",
        label: tHud("fileCopyAll", { count: fm.siblingPaths.length }),
        onClick: function () { runFileAction("copy_files", targetPath, fm.siblingPaths); }
      }));
    }
    menu.appendChild(createMenuItemRow({
      icon: "link",
      label: tHud("fileCopyPath"),
      onClick: function () { runFileAction("copy_path", targetPath); }
    }));
    if (inspect && inspect.is_text && !inspect.is_directory) {
      menu.appendChild(createMenuItemRow({
        icon: "text",
        label: tHud("fileCopyContent"),
        onClick: function () { runFileAction("copy_content", targetPath); }
      }));
    }
    menu.appendChild(el("div", "agy-studio-hud-fm-sep"));
    menu.appendChild(createMenuItemRow({
      icon: "save",
      label: tHud("fileSaveAs"),
      onClick: function () { runFileAction("save_as", targetPath); }
    }));

    var foot = el("div", "agy-studio-hud-fm-foot", tHud("fileShiftHint"));
    menu.appendChild(foot);
    positionFileActionMenu();
  }

  function loadFileInspect(rawPath, includeApps, gen) {
    var fm = ensureFileMenuState();
    if (includeApps) {
      fm.appsLoading = true;
    } else {
      fm.inspectLoading = true;
    }
    renderFileActionMenu();
    callBridge("file_action_inspect", { path: rawPath, includeApps: Boolean(includeApps) }, 10000)
      .then(function (res) {
        if (state.unmounted || !fm.open || fm.gen !== gen || !res) {
          return;
        }
        fm.inspectLoading = false;
        fm.appsLoading = false;
        if (res.platform) {
          state.fileActionsPlatform = res.platform;
        }
        if (fm.inspect && !includeApps && Array.isArray(fm.inspect.apps) && !Array.isArray(res.apps)) {
          res.apps = fm.inspect.apps;
        }
        fm.inspect = res;
        renderFileActionMenu();
      })
      .catch(function () {
        if (state.unmounted || !fm.open || fm.gen !== gen) {
          return;
        }
        fm.inspectLoading = false;
        fm.appsLoading = false;
        renderFileActionMenu();
      });
  }

  function runFileAction(op, targetPath, batchPaths, appPath) {
    closeFileActionMenu();
    var payload = { fileAction: op, path: targetPath };
    if (Array.isArray(batchPaths) && batchPaths.length > 0) {
      payload.paths = batchPaths;
    }
    if (appPath) {
      payload.appPath = appPath;
    }
    var timeoutMs = op === "save_as" ? 305000 : 20000;
    callBridge("file_action_run", payload, timeoutMs)
      .then(function (res) {
        if (state.unmounted || !res) {
          return;
        }
        if (res.cancelled) {
          return;
        }
        var tone = res.fallback_reveal ? "warn" : (res.ok === false ? "error" : "ok");
        if (res.message) {
          showFileActionToast(res.message, tone);
        }
      })
      .catch(function (err) {
        if (state.unmounted) {
          return;
        }
        showFileActionToast((err && err.message) || tHud("fileActionFailed"), "error");
      });
  }

  function openFileActionMenu(ev, hit) {
    var fm = ensureFileMenuState();
    if (!fm.root) {
      var node = el("div", "agy-studio-hud-file-menu");
      node.setAttribute("data-studio-hud-portal", "1");
      node.setAttribute("role", "menu");
      node.addEventListener("contextmenu", function (menuEv) {
        menuEv.preventDefault();
        menuEv.stopPropagation();
      });
      fm.root = node;
    }
    if (document.body && fm.root.parentNode !== document.body) {
      document.body.appendChild(fm.root);
    }
    fm.gen += 1;
    fm.open = true;
    fm.x = typeof ev.clientX === "number" ? ev.clientX : 24;
    fm.y = typeof ev.clientY === "number" ? ev.clientY : 24;
    fm.target = extractDisplayPathMeta(hit.rawPath);
    fm.siblingPaths = collectSiblingFilePaths(hit.node, hit.rawPath);
    fm.inspect = null;
    fm.inspectLoading = true;
    fm.appsOpen = false;
    fm.appsLoading = false;
    syncTheme();
    fm.root.classList.add("is-open");
    renderFileActionMenu();
    loadFileInspect(hit.rawPath, false, fm.gen);
  }

  function onDocumentFileContextMenu(ev) {
    if (state.unmounted || !ev || state.fileActionsEnabled === false) {
      return;
    }
    if (ev.isTrusted === false || ev.shiftKey) {
      return;
    }
    if (typeof window.__studioBridge !== "function") {
      return;
    }
    var hit = resolveFileTargetFromNode(ev.target);
    if (!hit) {
      closeFileActionMenu();
      return;
    }
    ev.preventDefault();
    ev.stopPropagation();
    openFileActionMenu(ev, hit);
  }

  function onFileMenuOutsidePointer(ev) {
    var fm = state.fileMenu;
    if (!fm || !fm.open) {
      return;
    }
    if (fm.root && ev && ev.target && typeof fm.root.contains === "function" && fm.root.contains(ev.target)) {
      return;
    }
    closeFileActionMenu();
  }

  function onFileMenuKeyDown(ev) {
    if (ev && ev.key === "Escape" && state.fileMenu && state.fileMenu.open) {
      closeFileActionMenu();
    }
  }

  function onFileMenuScroll(ev) {
    var fm = state.fileMenu;
    if (!fm || !fm.open) {
      return;
    }
    if (fm.root && ev && ev.target && typeof fm.root.contains === "function" && fm.root.contains(ev.target)) {
      return;
    }
    closeFileActionMenu();
  }

  function initFileActions() {
    var fm = ensureFileMenuState();
    if (fm.bound) {
      return;
    }
    fm.bound = true;
    document.addEventListener("contextmenu", onDocumentFileContextMenu, true);
    document.addEventListener("pointerdown", onFileMenuOutsidePointer, true);
    document.addEventListener("keydown", onFileMenuKeyDown, true);
    document.addEventListener("scroll", onFileMenuScroll, true);
    window.addEventListener("blur", closeFileActionMenu);
    window.addEventListener("resize", closeFileActionMenu);
  }

  function destroyFileActions() {
    var fm = state.fileMenu;
    if (!fm) {
      return;
    }
    closeFileActionMenu();
    if (fm.toastTimer) {
      clearTimeout(fm.toastTimer);
      fm.toastTimer = null;
    }
    if (fm.toast && fm.toast.parentNode) {
      fm.toast.parentNode.removeChild(fm.toast);
    }
    if (fm.bound) {
      fm.bound = false;
      document.removeEventListener("contextmenu", onDocumentFileContextMenu, true);
      document.removeEventListener("pointerdown", onFileMenuOutsidePointer, true);
      document.removeEventListener("keydown", onFileMenuKeyDown, true);
      document.removeEventListener("scroll", onFileMenuScroll, true);
      window.removeEventListener("blur", closeFileActionMenu);
      window.removeEventListener("resize", closeFileActionMenu);
    }
    state.fileMenu = null;
  }

  function pickVisibleMatch(nodeList) {
    if (!nodeList || nodeList.length === 0) {
      return null;
    }
    for (var i = 0; i < nodeList.length; i++) {
      var node = nodeList[i];
      try {
        var rect = node.getBoundingClientRect();
        if (rect && rect.width > 0 && rect.height > 0) {
          return node;
        }
      } catch (_) {
        // 忽略测量异常
      }
    }
    return nodeList[0];
  }

  function findComposerFooter() {
    var selectors = [
      ".surface-composer-card .agy-composer-footer",
      ".agy-composer-footer",
      '[data-testid="agent-input-box"] [class~="@container/input-footer"]',
      '[class~="@container/input-footer"]'
    ];
    for (var i = 0; i < selectors.length; i++) {
      try {
        var matched = pickVisibleMatch(document.querySelectorAll(selectors[i]));
        if (matched) {
          return matched;
        }
      } catch (_) {
        // 忽略个别宿主不支持的 CSS 选择器语法
      }
    }
    return null;
  }

  function directChildOf(parent, descendant) {
    var cur = descendant;
    while (cur && cur.parentElement && cur.parentElement !== parent) {
      cur = cur.parentElement;
    }
    return cur && cur.parentElement === parent ? cur : null;
  }

  var HUD_FIT_CLASSES = [
    "is-trim-avg-1",
    "is-trim-avg-2",
    "is-hide-avg",
    "is-narrow",
    "is-compact",
    "is-minimal",
    "is-hud-clipped"
  ];
  var HUD_HOST_SAFE_MARGIN = 4;
  var HUD_FIT_HYSTERESIS = 16;

  function parsePx(val) {
    var n = parseFloat(val);
    return Number.isFinite(n) ? n : 0;
  }

  function readBoxWidth(el) {
    if (!el) {
      return 0;
    }
    try {
      var rect = el.getBoundingClientRect();
      if (rect && Number.isFinite(rect.width) && rect.width > 0) {
        return rect.width;
      }
    } catch (_) {
      // 忽略测量异常
    }
    return Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
  }

  function isElementOutOfFlowOrHidden(el) {
    if (!el || (el.nodeType !== undefined && el.nodeType !== 1)) {
      return true;
    }
    if (el.classList && (el.classList.contains("is-hidden") || el.classList.contains("hidden"))) {
      return true;
    }
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        if (cs && (cs.display === "none" || cs.position === "absolute" || cs.position === "fixed")) {
          return true;
        }
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  // 计算宿主元素未被压缩时的自然宽度，避免 min-w-0 + overflow:hidden 截断后误判所需宽度
  function measureIntrinsicNodeWidth(el, depth) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    var w = readBoxWidth(el);
    var extraOverflow = 0;
    if (depth < 12) {
      try {
        var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(el) : null;
        var cw = Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
        var sw = Number.isFinite(el.scrollWidth) ? el.scrollWidth : 0;
        var isClipped = Boolean(cs && (cs.overflowX === "hidden" || cs.overflow === "hidden" || cs.overflowX === "clip" || cs.overflow === "clip"));
        if (isClipped && sw > cw + 1) {
          extraOverflow = sw - cw;
        } else if (el.children && el.children.length > 0) {
          for (var i = 0; i < el.children.length; i++) {
            var ch = el.children[i];
            if (isElementOutOfFlowOrHidden(ch)) {
              continue;
            }
            var childIntrinsic = measureIntrinsicNodeWidth(ch, depth + 1);
            var childActual = readBoxWidth(ch);
            if (childIntrinsic > childActual + 0.5) {
              extraOverflow += (childIntrinsic - childActual);
            }
          }
        }
      } catch (_) {
        // 忽略测量异常
      }
    }
    return Math.ceil(w + extraOverflow);
  }

  function isGrowingFlexNode(el) {
    if (!el) {
      return false;
    }
    if (el.classList && el.classList.contains("flex-1")) {
      return true;
    }
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        if (cs && parsePx(cs.flexGrow) > 0) {
          return true;
        }
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return false;
  }

  function hasTrimmedTextContent(el) {
    return Boolean(el && typeof el.textContent === "string" && el.textContent.trim().length > 0);
  }

  function readNodeCssMinWidth(el) {
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(el);
        return cs ? Math.ceil(parsePx(cs.minWidth)) : 0;
      }
    } catch (_) {
      // 忽略样式读取异常
    }
    return 0;
  }

  function measureFlexChildContentWidth(el, depth) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    if (!isGrowingFlexNode(el) || depth >= 6) {
      return measureIntrinsicNodeWidth(el, 0);
    }
    if (!el.children || el.children.length === 0) {
      return hasTrimmedTextContent(el) ? measureIntrinsicNodeWidth(el, 0) : readNodeCssMinWidth(el);
    }
    var subPadX = 0;
    var subGap = 0;
    try {
      if (typeof window.getComputedStyle === "function") {
        var scs = window.getComputedStyle(el);
        if (scs) {
          subPadX = parsePx(scs.paddingLeft) + parsePx(scs.paddingRight);
          subGap = parsePx(scs.columnGap || scs.gap);
        }
      }
    } catch (_) {
      // 忽略子容器样式读取异常
    }
    var childSum = 0;
    var visCount = 0;
    for (var j = 0; j < el.children.length; j++) {
      var sub = el.children[j];
      if (isElementOutOfFlowOrHidden(sub)) {
        continue;
      }
      var sw = isGrowingFlexNode(sub) ? measureFlexChildContentWidth(sub, depth + 1) : measureIntrinsicNodeWidth(sub, 0);
      if (sw > 0) {
        childSum += sw;
        visCount += 1;
      }
    }
    if (childSum > 0) {
      return Math.ceil(childSum + subPadX + (visCount > 1 ? subGap * (visCount - 1) : 0));
    }
    return hasTrimmedTextContent(el) ? measureIntrinsicNodeWidth(el, 0) : readNodeCssMinWidth(el);
  }

  function measureHostReservedWidth(container, hud) {
    if (!container || !container.children || container.children.length === 0) {
      return 0;
    }
    var padX = 0;
    var gap = 0;
    try {
      if (typeof window.getComputedStyle !== "function") {
        return 0;
      }
      var ccs = window.getComputedStyle(container);
      if (!ccs || typeof ccs.display !== "string" || ccs.display.indexOf("flex") === -1) {
        return 0;
      }
      padX = parsePx(ccs.paddingLeft) + parsePx(ccs.paddingRight);
      gap = parsePx(ccs.columnGap || ccs.gap);
    } catch (_) {
      return 0;
    }

    var siblingsWidth = 0;
    var visibleSiblingCount = 0;
    for (var i = 0; i < container.children.length; i++) {
      var sib = container.children[i];
      if (!sib || sib === hud || isElementOutOfFlowOrHidden(sib)) {
        continue;
      }
      var sibW = measureFlexChildContentWidth(sib, 0);
      if (sibW > 0) {
        siblingsWidth += sibW;
        visibleSiblingCount += 1;
      }
    }
    if (siblingsWidth <= 0) {
      return 0;
    }
    return Math.ceil(siblingsWidth + padX + gap * visibleSiblingCount + HUD_HOST_SAFE_MARGIN);
  }

  function readUnclippedSessionAvgWidth(sessionAvg) {
    if (!sessionAvg || isElementOutOfFlowOrHidden(sessionAvg)) {
      return 0;
    }
    var boxW = readBoxWidth(sessionAvg);
    var scrollW = Number.isFinite(sessionAvg.scrollWidth) ? Math.ceil(sessionAvg.scrollWidth) : 0;
    var gap = 5;
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(sessionAvg);
        if (cs) {
          var g = parsePx(cs.columnGap || cs.gap);
          if (g > 0) {
            gap = g;
          }
        }
      }
    } catch (_) {
      // 使用默认间距
    }
    var items = (state.els && state.els.sessionAvgItems) || [];
    var itemSum = 0;
    var visItems = 0;
    for (var i = 0; i < items.length; i++) {
      var wrap = items[i] && items[i].wrap;
      if (!wrap || isElementOutOfFlowOrHidden(wrap)) {
        continue;
      }
      var iw = readBoxWidth(wrap);
      if (iw > 0) {
        itemSum += iw;
        visItems += 1;
      }
    }
    var unclippedByItems = visItems > 0 ? Math.ceil(itemSum + gap * visItems + 1) : 0;
    return Math.max(boxW, scrollW, unclippedByItems);
  }

  function measureHudInlineWidth(hud) {
    if (!hud || isElementOutOfFlowOrHidden(hud)) {
      return 0;
    }
    var padX = 2;
    var gap = 2;
    try {
      if (typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(hud);
        if (cs) {
          padX = parsePx(cs.paddingLeft) + parsePx(cs.paddingRight);
          gap = parsePx(cs.columnGap || cs.gap);
        }
      }
    } catch (_) {
      // 使用默认内边距与间距
    }
    var sessionAvgEl = state.els && state.els.sessionAvg;
    var total = 0;
    var visibleCount = 0;
    var children = hud.children || [];
    for (var i = 0; i < children.length; i++) {
      var ch = children[i];
      if (!ch || (ch.classList && ch.classList.contains("agy-studio-hud-toast")) || isElementOutOfFlowOrHidden(ch)) {
        continue;
      }
      var cw = (sessionAvgEl && ch === sessionAvgEl) ? readUnclippedSessionAvgWidth(ch) : readBoxWidth(ch);
      if (cw <= 0) {
        continue;
      }
      var ml = 0;
      var mr = 0;
      try {
        if (typeof window.getComputedStyle === "function") {
          var ccs = window.getComputedStyle(ch);
          if (ccs) {
            ml = parsePx(ccs.marginLeft);
            mr = parsePx(ccs.marginRight);
          }
        }
      } catch (_) {
        // 忽略边距读取异常
      }
      total += cw + ml + mr;
      visibleCount += 1;
    }
    if (visibleCount > 1) {
      total += gap * (visibleCount - 1);
    }
    return visibleCount > 0 ? Math.ceil(total + padX) : 0;
  }

  function hasVisibleNativeContextIndicator(footer) {
    if (!footer || typeof footer.querySelector !== "function") {
      return false;
    }
    try {
      var indicator = footer.querySelector('[data-testid="context-usage-indicator"]');
      if (!indicator || isElementOutOfFlowOrHidden(indicator)) {
        return false;
      }
      if (typeof indicator.getBoundingClientRect === "function") {
        var rect = indicator.getBoundingClientRect();
        if (rect && (rect.width <= 0 || rect.height <= 0)) {
          return false;
        }
      }
      return true;
    } catch (_) {
      return false;
    }
  }

  function applyHudFitClasses(hud, activeClasses) {
    if (!hud || !hud.classList) {
      return;
    }
    for (var i = 0; i < HUD_FIT_CLASSES.length; i++) {
      var cls = HUD_FIT_CLASSES[i];
      setClassFlag(hud, cls, activeClasses.indexOf(cls) !== -1);
    }
    if (state.topEl) {
      var footerCtxHidden = Boolean(
        hud.classList.contains("is-native-ctx") ||
        activeClasses.indexOf("is-minimal") !== -1 ||
        activeClasses.indexOf("is-hud-clipped") !== -1
      );
      setClassFlag(state.topEl, "is-footer-ctx-hidden", footerCtxHidden);
    }
  }

  function buildHudFitTiers(hud) {
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var items = els.sessionAvgItems || [];
    var avg0 = Boolean(hasAvg && items[0] && items[0].wrap && !items[0].wrap.classList.contains("is-hidden"));
    var avg1 = Boolean(hasAvg && items[1] && items[1].wrap && !items[1].wrap.classList.contains("is-hidden"));
    var avg2 = Boolean(hasAvg && items[2] && items[2].wrap && !items[2].wrap.classList.contains("is-hidden"));
    var nativeCtx = Boolean(hud && hud.classList && hud.classList.contains("is-native-ctx"));
    var hasCtx = Boolean(!nativeCtx && els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasCap = Boolean(hasCtx && els.capLabel && !els.capLabel.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));

    var tiers = [{ idx: 0, classes: [] }];
    if (hasAvg && avg2 && (avg0 || avg1)) {
      tiers.push({ idx: 1, classes: ["is-trim-avg-1"] });
    }
    if (hasAvg && avg0 && (avg1 || avg2)) {
      tiers.push({ idx: 2, classes: ["is-trim-avg-2"] });
    }
    if (hasAvg) {
      tiers.push({ idx: 3, classes: ["is-hide-avg"] });
    }
    if (hasCap) {
      tiers.push({ idx: 4, classes: ["is-hide-avg", "is-narrow"] });
    }
    if (hasCtx) {
      tiers.push({ idx: 5, classes: ["is-hide-avg", "is-narrow", "is-compact"] });
      if (hasOpt) {
        tiers.push({ idx: 6, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal"] });
      }
    }
    tiers.push({ idx: 8, classes: ["is-hide-avg", "is-narrow", "is-compact", "is-minimal", "is-hud-clipped"] });
    return tiers;
  }

  function countVisibleHostControls(node) {
    if (!node || typeof node.querySelectorAll !== "function") {
      return 0;
    }
    var count = 0;
    try {
      var nodes = node.querySelectorAll('button, [role="button"], svg');
      for (var i = 0; i < nodes.length; i++) {
        var n = nodes[i];
        if (!n || isElementOutOfFlowOrHidden(n)) {
          continue;
        }
        if (typeof n.getBoundingClientRect === "function") {
          var r = n.getBoundingClientRect();
          if (r && (r.width <= 0 || r.height <= 0)) {
            continue;
          }
        }
        count += 1;
      }
    } catch (_) {
      // 忽略控件计数异常
    }
    return count;
  }

  function buildHostLayoutSignature(container, hud) {
    var modelLabel = readModelTriggerLabel(findModelTrigger(container));
    var permLabel = "";
    try {
      var permBtn = container && typeof container.querySelector === "function"
        ? container.querySelector(PERMISSION_TRIGGER_SELECTOR)
        : null;
      if (permBtn && typeof permBtn.textContent === "string") {
        permLabel = permBtn.textContent.trim().slice(0, 40);
      }
    } catch (_) {
      // 忽略权限按钮文本读取异常
    }
    var sibCount = 0;
    var ctrlCount = 0;
    if (container && container.children) {
      for (var i = 0; i < container.children.length; i++) {
        var sib = container.children[i];
        if (sib && sib !== hud && !isElementOutOfFlowOrHidden(sib)) {
          sibCount += 1;
          ctrlCount += countVisibleHostControls(sib);
        }
      }
    }
    var nativeCtxFlag = hasVisibleNativeContextIndicator(container) ? "1" : "0";
    return modelLabel + "|" + permLabel + "|" + sibCount + "|" + ctrlCount + "|" + nativeCtxFlag;
  }

  function hasClippedDescendant(el, depth) {
    if (!el || depth > 10 || isElementOutOfFlowOrHidden(el)) {
      return false;
    }
    try {
      var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(el) : null;
      var cw = Number.isFinite(el.clientWidth) ? el.clientWidth : 0;
      var sw = Number.isFinite(el.scrollWidth) ? el.scrollWidth : 0;
      if (cs && (cs.overflowX === "hidden" || cs.overflow === "hidden" || cs.overflowX === "clip" || cs.overflow === "clip") && sw > cw + 1) {
        return true;
      }
      if (el.children) {
        for (var i = 0; i < el.children.length; i++) {
          if (hasClippedDescendant(el.children[i], depth + 1)) {
            return true;
          }
        }
      }
    } catch (_) {
      // 忽略探测异常
    }
    return false;
  }

  function isAnyHostSiblingSqueezed(container, hud) {
    if (!container || !container.children) {
      return false;
    }
    for (var i = 0; i < container.children.length; i++) {
      var sib = container.children[i];
      if (!sib || sib === hud || isElementOutOfFlowOrHidden(sib)) {
        continue;
      }
      if (hasClippedDescendant(sib, 0)) {
        return true;
      }
    }
    return false;
  }

  function resolveHostReservedWidth(container, hud, forceRemeasure) {
    var sig = buildHostLayoutSignature(container, hud);
    if (!forceRemeasure && state.hostReservedWidth > 0 && state.hostReservedSig === sig) {
      return state.hostReservedWidth;
    }
    var measured = measureHostReservedWidth(container, hud);
    if (measured > 0 && isAnyHostSiblingSqueezed(container, hud)) {
      // 仅在首次发现宿主已被挤窄时同步测量一次未挤压自然宽度并缓存，拖拽期间绝不反复切换 display:none
      var prevInlineDisplay = (hud.style && hud.style.display) ? hud.style.display : "";
      if (hud.style) {
        hud.style.display = "none";
      }
      var relaxed = measureHostReservedWidth(container, hud);
      if (hud.style) {
        hud.style.display = prevInlineDisplay;
      }
      if (relaxed > measured) {
        measured = relaxed;
      }
    }
    if (measured > 0) {
      state.hostReservedWidth = measured;
      state.hostReservedSig = sig;
    }
    return measured;
  }

  function ensureHudPieceWidths() {
    if (!state.hudPieceWidths) {
      state.hudPieceWidths = {
        avgFull: 0,
        avgTrim1: 0,
        avgTrim2: 0,
        avgItem2: 0,
        ctxFull: 0,
        ctxNarrow: 0,
        ctxCompact: 0,
        sep: 9,
        opt: 24
      };
    }
    return state.hudPieceWidths;
  }

  function readReasonableChildWidth(el, maxW) {
    if (!el || isElementOutOfFlowOrHidden(el)) {
      return 0;
    }
    var w = readBoxWidth(el);
    return (w > 0 && w < maxW) ? Math.ceil(w) : 0;
  }

  function recordVisibleHudPieceWidths(hud, containerW) {
    var pw = ensureHudPieceWidths();
    var els = state.els || {};
    var bound = containerW > 0 ? containerW : 2000;

    if (els.sessionAvg && !hud.classList.contains("is-hide-avg") && !hud.classList.contains("is-narrow") && !hud.classList.contains("is-hud-clipped")) {
      var avgW = readUnclippedSessionAvgWidth(els.sessionAvg);
      if (avgW > 0 && avgW < bound * 1.5) {
        var items = els.sessionAvgItems || [];
        var w0 = items[0] ? readReasonableChildWidth(items[0].wrap, bound) : 0;
        var w1 = items[1] ? readReasonableChildWidth(items[1].wrap, bound) : 0;
        var w2 = items[2] ? readReasonableChildWidth(items[2].wrap, bound) : 0;
        if (w2 > 0) {
          pw.avgItem2 = w2;
        }
        if (hud.classList.contains("is-trim-avg-2")) {
          pw.avgTrim2 = avgW;
          var baseW2 = Math.max(40, w0 || (avgW - 6));
          if (!pw.avgTrim1) {
            pw.avgTrim1 = Math.ceil(baseW2 * 2.02 + 6);
          }
          pw.avgFull = (pw.avgTrim1 && pw.avgItem2 > 0)
            ? Math.ceil(pw.avgTrim1 + 5 + pw.avgItem2)
            : (pw.avgFull || Math.ceil(baseW2 * 3.02 + 11));
        } else if (hud.classList.contains("is-trim-avg-1")) {
          pw.avgTrim1 = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 6;
          }
          pw.avgFull = pw.avgItem2 > 0
            ? Math.ceil(avgW + 5 + pw.avgItem2)
            : Math.ceil(avgW + 5 + Math.min(62, Math.max(48, Math.round(avgW * 0.45))));
        } else {
          pw.avgFull = avgW;
          if (w0 > 0) {
            pw.avgTrim2 = w0 + 6;
            if (w1 > 0) {
              pw.avgTrim1 = w0 + w1 + 11;
            }
          }
        }
      }
    }

    if (els.ctxSeg && !hud.classList.contains("is-minimal") && !hud.classList.contains("is-hud-clipped") && !hud.classList.contains("is-native-ctx")) {
      var ctxW = readReasonableChildWidth(els.ctxSeg, bound);
      if (ctxW > 0) {
        if (hud.classList.contains("is-compact")) {
          pw.ctxCompact = ctxW;
        } else if (hud.classList.contains("is-narrow")) {
          pw.ctxNarrow = ctxW;
        } else {
          pw.ctxFull = ctxW;
          var capW = els.capLabel ? readReasonableChildWidth(els.capLabel, ctxW) : 0;
          var capSepW = els.capSep ? readReasonableChildWidth(els.capSep, ctxW) : 0;
          if (capW > 0 && ctxW - capW - capSepW - 6 >= 36) {
            pw.ctxNarrow = Math.ceil(ctxW - capW - capSepW - 6);
          }
          var pctW = els.pctLabel ? readReasonableChildWidth(els.pctLabel, ctxW) : 0;
          if (pctW > 0 && pw.ctxNarrow > 0 && pw.ctxNarrow - pctW - 4 >= 20) {
            pw.ctxCompact = Math.ceil(pw.ctxNarrow - pctW - 4);
          }
        }
      }
    }

    if (els.optBtn && !hud.classList.contains("is-hud-clipped")) {
      var optW = readReasonableChildWidth(els.optBtn, bound);
      if (optW > 0) {
        pw.opt = optW;
      }
    }
    return pw;
  }

  function readHudInlinePadAndGap(hud, isCompact) {
    var padX = isCompact ? 0 : 2;
    var gap = isCompact ? 1 : 2;
    try {
      if (hud && typeof window.getComputedStyle === "function") {
        var cs = window.getComputedStyle(hud);
        if (cs) {
          if (cs.paddingLeft !== undefined || cs.paddingRight !== undefined) {
            padX = parsePx(cs.paddingLeft) + parsePx(cs.paddingRight);
          }
          var g = parsePx(cs.columnGap || cs.gap);
          if (g > 0 && !isCompact) {
            gap = g;
          }
        }
      }
    } catch (_) {
      // 使用默认内边距与间距
    }
    return { padX: padX, gap: gap };
  }

  function estimateHudWidthForTier(tierIdx, hud, pw) {
    if (tierIdx === 8) {
      return 0;
    }
    var els = state.els || {};
    var hasAvg = Boolean(els.sessionAvg && !els.sessionAvg.classList.contains("is-hidden"));
    var nativeCtx = Boolean(hud && hud.classList && hud.classList.contains("is-native-ctx"));
    var hasCtx = Boolean(!nativeCtx && els.ctxSeg && !els.ctxSeg.classList.contains("is-hidden"));
    var hasOpt = Boolean(els.optBtn && !els.optBtn.classList.contains("is-hidden"));
    var isCompact = tierIdx >= 5;
    var boxSpacing = readHudInlinePadAndGap(hud, isCompact);
    var padX = boxSpacing.padX;
    var gap = boxSpacing.gap;
    var parts = 0;
    var total = 0;

    if (hasAvg && tierIdx < 3) {
      var avgFull = pw.avgFull || 184;
      var avgW = avgFull;
      if (tierIdx === 1) {
        avgW = pw.avgTrim1 || Math.round(avgFull * 0.68);
      } else if (tierIdx === 2) {
        avgW = pw.avgTrim2 || Math.round(avgFull * 0.34);
      }
      total += avgW;
      parts += 1;
    }

    if (hasCtx && tierIdx < 6) {
      var ctxFull = pw.ctxFull || 116;
      var ctxW = ctxFull;
      if (tierIdx === 4) {
        ctxW = pw.ctxNarrow || Math.min(ctxFull, 54);
      } else if (tierIdx === 5) {
        ctxW = pw.ctxCompact || 21;
      }
      total += ctxW;
      parts += 1;
    }

    if (hasOpt) {
      if (hasCtx && tierIdx < 6) {
        total += isCompact ? 5 : (pw.sep || 9);
        parts += 1;
      }
      total += isCompact ? Math.min(pw.opt || 24, 22) : ((pw.opt || 24) + 12);
      parts += 1;
    }

    if (parts === 0) {
      return 0;
    }
    return Math.ceil(total + padX + gap * (parts - 1));
  }

  function syncTopBarResponsiveBreakpoints(w) {
    if (!state.topEl) {
      return;
    }
    var cl = state.topEl.classList;
    var curMedium = Boolean(cl && cl.contains("is-medium"));
    var curNarrow = Boolean(cl && cl.contains("is-narrow"));
    var curCompact = Boolean(cl && cl.contains("is-compact"));
    setClassFlag(state.topEl, "is-medium", w > 0 && (curMedium ? w < MEDIUM_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < MEDIUM_BREAKPOINT));
    setClassFlag(state.topEl, "is-narrow", w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT));
    setClassFlag(state.topEl, "is-compact", w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT));
  }

  function applyFallbackFit(hud, w) {
    // 无真实子元素盒模型宽度（如无头单测环境）时沿用底栏宽度断点
    var curNarrow = hud.classList.contains("is-narrow");
    var curCompact = hud.classList.contains("is-compact");
    var isNarrow = w > 0 && (curNarrow ? w < NARROW_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < NARROW_BREAKPOINT);
    var isCompact = w > 0 && (curCompact ? w < COMPACT_BREAKPOINT + BREAKPOINT_HYSTERESIS : w < COMPACT_BREAKPOINT);
    var fallbackClasses = [];
    if (isNarrow) fallbackClasses.push("is-narrow");
    if (isCompact) fallbackClasses.push("is-compact");
    applyHudFitClasses(hud, fallbackClasses);
    if (hud.style && hud.style.maxWidth) {
      hud.style.maxWidth = "";
    }
    state.hudFitTier = isCompact ? 5 : (isNarrow ? 4 : 0);
    state.hudFitInitialized = true;
  }

  function updateCompactMode(footer, forceRemeasure) {
    if (!footer) {
      return;
    }
    var w = readBoxWidth(footer);
    var prevFooterW = state.lastCompactFooterW || 0;
    state.lastCompactFooterW = w;
    syncTopBarResponsiveBreakpoints(w);

    var hud = state.hudEl;
    if (!hud || !hud.classList) {
      return;
    }
    var hasNativeCtx = hasVisibleNativeContextIndicator(footer);
    var nativeCtxChanged = Boolean(hud.classList.contains("is-native-ctx") !== hasNativeCtx);
    setClassFlag(hud, "is-native-ctx", hasNativeCtx);
    state.lastNativeCtxVisible = hasNativeCtx;
    if (nativeCtxChanged && hasNativeCtx && state.els && state.els.ctxSeg) {
      setClassFlag(state.els.ctxSeg, "is-open", false);
      restoreContextPopoverHome();
    }
    var container = (hud.parentElement && readBoxWidth(hud.parentElement) > 0) ? hud.parentElement : footer;
    var containerW = readBoxWidth(container);
    var prevHostSig = state.hostReservedSig || "";
    var hostReserved = containerW > 0 ? resolveHostReservedWidth(container, hud, Boolean(forceRemeasure || nativeCtxChanged)) : 0;
    var hostSigChanged = prevHostSig !== (state.hostReservedSig || "");

    if (hostReserved <= 0) {
      applyFallbackFit(hud, w);
      return;
    }

    var pw = recordVisibleHudPieceWidths(hud, containerW);
    var hudBudget = Math.max(0, Math.floor(containerW - hostReserved));
    var prevTier = state.hudFitInitialized ? (state.hudFitTier || 0) : 0;
    var footerWidthChanged = Boolean(state.hudFitInitialized && prevFooterW > 0 && Math.abs(w - prevFooterW) > 0.5);
    var tiers = buildHudFitTiers(hud);

    // 1. 纯数学预算选档（拖拽调整宽度期间零 classList 试探、零 display:none 切换、零布局抖动）
    var chosenPos = tiers.length - 1;
    for (var i = 0; i < tiers.length; i++) {
      var tier = tiers[i];
      if (tier.idx === 8) {
        chosenPos = i;
        break;
      }
      var estW = estimateHudWidthForTier(tier.idx, hud, pw);
      if (estW <= 0) {
        chosenPos = i;
        break;
      }
      var applyHysteresis = !forceRemeasure && !hostSigChanged && footerWidthChanged && state.hudFitInitialized && tier.idx < prevTier;
      var limit = applyHysteresis ? Math.max(0, hudBudget - HUD_FIT_HYSTERESIS) : hudBudget;
      if (estW <= limit) {
        chosenPos = i;
        break;
      }
    }

    var chosen = tiers[chosenPos];
    var tierChanged = !state.hudFitInitialized || chosen.idx !== prevTier;
    if (tierChanged) {
      applyHudFitClasses(hud, chosen.classes);
      if (typeof syncOptimizePresetTriggerState === "function") {
        syncOptimizePresetTriggerState();
      }
    }
    // 若档位切换或文本变宽导致实测未裁剪宽度超预算，则顺延一档，避免文本被 overflow:hidden 截断
    while (chosen.idx < 8 && chosenPos + 1 < tiers.length) {
      if (tierChanged) {
        recordVisibleHudPieceWidths(hud, containerW);
      }
      var actualW = measureHudInlineWidth(hud);
      if (actualW <= 0 || actualW <= hudBudget) {
        break;
      }
      chosenPos += 1;
      chosen = tiers[chosenPos];
      tierChanged = true;
      applyHudFitClasses(hud, chosen.classes);
      if (typeof syncOptimizePresetTriggerState === "function") {
        syncOptimizePresetTriggerState();
      }
    }

    state.hudFitTier = chosen.idx;
    state.hudFitInitialized = true;
    if (hud.style) {
      var nextMaxW = chosen.idx < 8 ? (hudBudget + "px") : "";
      if (hud.style.maxWidth !== nextMaxW) {
        hud.style.maxWidth = nextMaxW;
      }
    }
  }

  function observeFooterResize(footer) {
    if (state.observedFooter !== footer || !state.themeInput || !state.themeInput.isConnected) {
      observeComposerTheme(footer);
    }
    if (state.observedFooter === footer) {
      updateCompactMode(footer);
      return;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    state.observedFooter = footer;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudFitInitialized = false;
    state.hudPieceWidths = null;
    updateCompactMode(footer);
    if (typeof ResizeObserver === "function" && footer) {
      state.resizeObserver = new ResizeObserver(function () {
        if (state.unmounted) {
          return;
        }
        var curW = readBoxWidth(footer);
        if (curW > 0 && curW === state.lastCompactFooterW && state.hudFitInitialized) {
          return;
        }
        updateCompactMode(footer);
        alignPoolDetails(state.els);
        if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
        repositionTopPopover(state.openHudPopover);
        if (state.octopus) {
          positionOctopus();
        }
        if (state.els && state.els.ctxSeg && state.els.ctxSeg.classList.contains("is-open")) {
          alignContextPopover();
        }
        if (state.els && state.els.quotaPop && state.els.quotaPop.classList.contains("is-open")) {
          alignQuotaPopover();
        }
      });
      state.resizeObserver.observe(footer);
    }
  }

  function insertHUDIntoFooter(footer, hud) {
    var modelBtn = footer.querySelector(MODEL_TRIGGER_SELECTOR);
    var permBtn = footer.querySelector(PERMISSION_TRIGGER_SELECTOR);
    var leftGroup = modelBtn ? directChildOf(footer, modelBtn) : null;
    var rightGroup = permBtn ? directChildOf(footer, permBtn) : null;

    if (leftGroup && rightGroup && leftGroup !== rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    if (leftGroup && rightGroup && leftGroup === rightGroup) {
      var permItem = directChildOf(leftGroup, permBtn);
      if (permItem) {
        leftGroup.insertBefore(hud, permItem);
        return;
      }
    }
    if (leftGroup) {
      footer.insertBefore(hud, leftGroup.nextSibling);
      return;
    }
    if (rightGroup) {
      footer.insertBefore(hud, rightGroup);
      return;
    }
    footer.appendChild(hud);
  }

  function removeAllByAttr(attr, keepNode) {
    var staleList = document.querySelectorAll("[" + attr + '="1"]');
    for (var i = 0; i < staleList.length; i++) {
      if (keepNode && staleList[i] === keepNode) {
        continue;
      }
      if (staleList[i].parentNode) {
        staleList[i].parentNode.removeChild(staleList[i]);
      }
    }
  }

  function findTopAnchor(footer) {
    var card = findComposerCard(footer);
    if (card && card.parentNode) {
      return card;
    }
    return footer && footer.parentNode ? footer : null;
  }

  function insertTopBarAboveComposer(anchor, topBar) {
    if (!anchor || !anchor.parentNode) {
      return false;
    }
    anchor.parentNode.insertBefore(topBar, anchor);
    return true;
  }

  function mountIfNeeded() {
    if (state.unmounted) {
      return;
    }
    ensureStyles();

    var footer = findComposerFooter();
    if (!footer) {
      removeOctopus();
      return;
    }

    var existingHud = footer.querySelector("[" + HUD_ATTR + '="1"]');
    var topAnchor = findTopAnchor(footer);
    var topParent = topAnchor && topAnchor.parentNode ? topAnchor.parentNode : null;

    var hasValidHud = Boolean(existingHud && state.hudEl === existingHud);
    var hasValidTop = Boolean(
      !topParent ||
      (state.topEl && state.topEl.isConnected && state.topEl.parentNode === topParent)
    );

    if (hasValidHud && hasValidTop) {
      applyCollapseState(state.topCollapsed);
      observeFooterResize(footer);
      syncTheme(footer);
      if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
      syncOptimizeButtonVisibility(footer);
      checkConversationSwitch();
      return;
    }

    closePoolDetails(state.els);
    if (!hasValidHud) {
      if (state.els) state.els.poolDetails = null;
      removeAllByAttr(HUD_ATTR);
      removeAllByAttr("data-studio-hud-portal", state.octopus && state.octopus.lane);
      pruneDetachedI18nBindings();
      var hud = buildHUD();
      insertHUDIntoFooter(footer, hud);
    }

    if (!hasValidTop) {
      removeAllByAttr(HUD_TOP_ATTR);
      pruneDetachedI18nBindings();
      var topBar = buildTopBar();
      insertTopBarAboveComposer(topAnchor, topBar);
    }

    applyCollapseState(state.topCollapsed);
    observeFooterResize(footer);
    syncTheme(footer);
    var activeConv = detectConversationId(footer);
    state.lastHref = window.location.href;
    state.lastConversationId = activeConv;
    var trigger = findModelTrigger(footer);
    state.lastDomCtxWin = readModelContextWindow(trigger);
    state.lastModelText = readModelTriggerLabel(trigger);
    syncOptimizeBtnForCurrentConv(footer);
    var cachedConv = state.metrics ? sanitizeConvId(pick(state.metrics, "conversation_id", "conversationId") || "") : "";
    if (state.metrics && activeConv && cachedConv === activeConv) {
      renderMetrics(state.metrics);
    } else {
      resetHUDToEmpty(activeConv);
    }
    requestMetrics(true);
  }

  function isActivelyStreamingGateway() {
    return Boolean(
      state.metrics &&
      state.metrics.performance &&
      state.metrics.performance.status === "streaming"
    );
  }

  function scheduleLivePulse(delayMs) {
    if (state.unmounted || state.livePulseTimer) {
      return;
    }
    state.livePulseTimer = setTimeout(function () {
      state.livePulseTimer = null;
      if (!state.unmounted && !document.hidden && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, delayMs || LIVE_PULSE_MS);
  }

  function hasExternalMutation(mutations, inputEl) {
    if (!mutations || mutations.length === 0) {
      return false;
    }
    for (var i = 0; i < mutations.length; i++) {
      var target = mutations[i] && mutations[i].target;
      if (!target) {
        continue;
      }
      if (state.hudEl && state.hudEl.contains(target)) {
        continue;
      }
      if (state.topEl && state.topEl.contains(target)) {
        continue;
      }
      if (state.octopus && state.octopus.lane.contains(target)) {
        continue;
      }
      if (state.els && state.els.ctxPop && state.els.ctxPop.contains(target)) {
        continue;
      }
      if (state.els && state.els.poolDetails && state.els.poolDetails.pop.contains(target)) continue;
      if (state.sidebarPanel && state.sidebarPanel.root && state.sidebarPanel.root.contains(target)) continue;
      if (state.sidebarLauncher && state.sidebarLauncher.btn && state.sidebarLauncher.btn.contains(target)) continue;
      if (state.displaySettingsPop && state.displaySettingsPop.contains(target)) continue;
      if (state.els && state.els.quotaPop && state.els.quotaPop.contains(target)) {
        continue;
      }
      if (state.optPresetPop && state.optPresetPop.contains(target)) {
        continue;
      }
      if (state.fileMenu && ((state.fileMenu.root && state.fileMenu.root.contains(target)) || (state.fileMenu.toast && state.fileMenu.toast.contains(target)))) {
        continue;
      }
      if (typeof isPredictionGhostNode === "function" && isPredictionGhostNode(target)) {
        continue;
      }
      if (inputEl && (target === inputEl || inputEl.contains(target))) {
        continue;
      }
      return true;
    }
    return false;
  }

  // 面板切换不一定触发 resize。单纯拖动分栏时仍由 ResizeObserver 对齐位置。
  function checkOctopusVisibility() {
    var pet = state.octopus;
    if (!pet || !pet.card.isConnected) return;
    if (pet.lane.hidden) positionOctopus();
    else if (!isOctopusCardVisible(pet.card)) suspendOctopus();
  }

  function checkConversationSwitch() {
    checkOctopusVisibility();
    var footer = findComposerFooter();
    if (footer && state.observedFooter && footer !== state.observedFooter) {
      scheduleMount();
      return;
    }
    var href = window.location.href;
    var conv = detectConversationId(footer);
    var trigger = findModelTrigger(footer);
    var domWin = readModelContextWindow(trigger);
    var modelLabel = readModelTriggerLabel(trigger);
    var convChanged = conv !== state.lastConversationId;
    var routeChangedWithoutConv = !conv && !state.lastConversationId && href !== state.lastHref;
    if (convChanged || routeChangedWithoutConv) {
      state.lastHref = href;
      state.lastConversationId = conv;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      state.metricsGen += 1;
      resetHUDToEmpty(conv);
      requestMetrics(true);
      return;
    }
    if (href !== state.lastHref) {
      state.lastHref = href;
    }
    if (domWin !== state.lastDomCtxWin || modelLabel !== state.lastModelText) {
      var modelChanged = modelLabel !== state.lastModelText;
      state.lastDomCtxWin = domWin;
      state.lastModelText = modelLabel;
      if (modelChanged) {
        updateCompactMode(footer, true);
      }
      if (conv || (modelChanged && state.metrics && pick(state.metrics, "quota", "pool_quota", "poolQuota"))) {
        requestMetrics(true);
      }
    }
    var curNativeCtx = hasVisibleNativeContextIndicator(footer);
    if (curNativeCtx !== state.lastNativeCtxVisible) {
      state.lastNativeCtxVisible = curNativeCtx;
      if (footer) {
        updateCompactMode(footer, true);
      }
    }
    var curHostPrivacy = detectHostPrivacyMode(state.metrics);
    if (curHostPrivacy !== state.lastHostPrivacy) {
      state.lastHostPrivacy = curHostPrivacy;
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
    }
    checkHostRunning(footer, conv);
    if (typeof syncSidebarOnDomChange === "function") syncSidebarOnDomChange();
  }

  function checkHostRunning(footer, conv) {
    var curHostRunning = detectHostComposerRunning(footer);
    if (curHostRunning !== state.lastHostRunning) {
      state.lastHostRunning = curHostRunning;
      if (curHostRunning && conv && typeof notePredictionHostRunning === "function") {
        notePredictionHostRunning(conv);
      }
      if (state.metrics) {
        scheduleRenderMetrics(state.metrics);
      }
      if (conv && !curHostRunning && (state.octopus || prediction.enabled !== false)) {
        // 停止按钮消失意味着宿主本轮刚结束，立即核对末帧并触发预测，避免等待轮询或流式快照过期。
        requestMetrics(true);
      } else if (conv && !isActivelyStreamingGateway()) {
        scheduleLivePulse(curHostRunning ? 160 : 240);
      }
    }
  }

  function scheduleMount() {
    if (state.unmounted || state.remountTimer) {
      return;
    }
    state.remountTimer = setTimeout(function () {
      state.remountTimer = null;
      mountIfNeeded();
    }, REMOUNT_DEBOUNCE_MS);
  }

  function onLocationChanged() {
    checkConversationSwitch();
    scheduleMount();
  }

  function onWindowResize() {
    if (!state.observedFooter) {
      return;
    }
    var winH = typeof window.innerHeight === "number" ? window.innerHeight : 0;
    var heightChanged = winH > 0 && winH !== state.lastWindowHeight;
    state.lastWindowHeight = winH;
    var widthSame = state.resizeObserver && readBoxWidth(state.observedFooter) === state.lastCompactFooterW && state.hudFitInitialized;
    if (widthSame && !heightChanged) {
      return;
    }
    if (!widthSame) {
      updateCompactMode(state.observedFooter);
      if (state.octopus) {
        positionOctopus();
      }
    }
    if (state.els && state.els.ctxSeg && state.els.ctxSeg.classList.contains("is-open")) {
      alignContextPopover();
    }
    if (state.els && state.els.quotaPop && state.els.quotaPop.classList.contains("is-open")) {
      alignQuotaPopover();
    }
    if (state.metrics && typeof renderPoolQuota === "function") {
      renderPoolQuota(state.els, state.metrics);
    }
    repositionTopPopover(state.openHudPopover);
    alignPoolDetails(state.els);
    if (typeof alignSidebarLauncher === "function") alignSidebarLauncher();
    if (typeof alignDisplaySettingsPopover === "function") alignDisplaySettingsPopover();
    if (state.optPresetPop && state.optPresetPop.classList.contains("is-open") && typeof repositionOptimizePresetPopover === "function") {
      repositionOptimizePresetPopover();
    }
  }

  function onHostWakeRefresh() {
    if (state.unmounted || document.hidden) {
      removeOctopus();
      return;
    }
    state.lastUserActiveAt = Date.now();
    syncTheme();
    checkConversationSwitch();
    if (typeof syncCachedPredictionDisplay === "function") {
      syncCachedPredictionDisplay();
    }
    if (state.octopusMode || detectConversationId() !== "") {
      requestMetrics(true);
    }
  }

  function findClickableButton(node) {
    var cur = node;
    while (cur && cur.tagName) {
      if (cur.tagName === "BUTTON" || (typeof cur.getAttribute === "function" && cur.getAttribute("role") === "button")) {
        return cur;
      }
      cur = cur.parentElement;
    }
    return null;
  }

  function scheduleSendRefresh() {
    state.lastUserActiveAt = Date.now();
    if (state.sendTimer) {
      clearTimeout(state.sendTimer);
    }
    state.sendTimer = setTimeout(function () {
      state.sendTimer = null;
      syncOptimizeButtonVisibility(state.observedFooter);
      if (!state.unmounted && !document.hidden && !isActivelyStreamingGateway() && detectConversationId() !== "") {
        requestMetrics(true);
      }
    }, 180);
  }

  function isTargetInsideHudPopover(target) {
    var els = state.els;
    if (!els || !target) {
      return false;
    }
    if (els.poolDetails && els.poolDetails.pop.contains(target)) return true;
    if (state.sidebarPanel && state.sidebarPanel.root && state.sidebarPanel.root.contains(target)) return true;
    if (state.displaySettingsPop && state.displaySettingsPop.contains(target)) return true;
    var containers = [els.perfPop, els.subagentPop, els.quotaPop, els.foldPop, els.topTrigger, els.quotaTrigger, els.modelChip, els.metricsRow, els.ctxSeg, els.ctxPop, els.topCtxBtn, els.subagentTrigger, els.foldBtn, els.privacyBtn, els.optMenuBtn, state.optPresetPop];
    for (var i = 0; i < containers.length; i += 1) {
      var node = containers[i];
      if (node && typeof node.contains === "function" && node.contains(target)) {
        return true;
      }
    }
    return false;
  }

  function onComposerKeyDown(ev) {
    if (state.unmounted || !ev) {
      return;
    }
    if (handlePredictionKey(ev)) return;
    if (ev.key === "Escape") {
      closeAllHudPopovers();
      if (state.octopus && state.octopus.lane.hidden) scheduleComposerFrame();
      return;
    }
    if (typeof handleOptimizeShortcutKeyDown === "function" && handleOptimizeShortcutKeyDown(ev)) {
      return;
    }
    if (ev.key !== "Enter" || ev.shiftKey || ev.altKey || ev.ctrlKey || ev.metaKey || ev.isComposing) {
      return;
    }
    var inputEl = findComposerInput();
    if (!inputEl || !ev.target || (ev.target !== inputEl && !inputEl.contains(ev.target))) {
      return;
    }
    scheduleSendRefresh();
  }

  function onComposerPointerClick(ev) {
    if (state.unmounted || !ev || !ev.target) {
      return;
    }
    if (!isTargetInsideHudPopover(ev.target)) {
      closeAllHudPopovers();
    }
    if ((state.hudEl && state.hudEl.contains(ev.target)) || (state.topEl && state.topEl.contains(ev.target)) || (state.els && state.els.ctxPop && state.els.ctxPop.contains(ev.target)) || (state.els && state.els.quotaPop && state.els.quotaPop.contains(ev.target))) {
      return;
    }
    var card = findComposerCard(state.observedFooter);
    if (!card || !card.contains(ev.target)) {
      // 全屏按钮可能只改变相邻面板的样式，等宿主处理完点击再检查遮挡。
      if (state.octopus) scheduleComposerFrame();
      return;
    }
    var clickedBtn = findClickableButton(ev.target);
    if (clickedBtn) {
      if (typeof isPredictionSendButton === "function" && isPredictionSendButton(clickedBtn) && hasComposerInputText(findComposerInput(state.observedFooter))) {
        notePredictionSend();
      }
      scheduleSendRefresh();
    }
  }

  function isOwnHudStyleMutation(mutations) {
    if (!mutations || mutations.length === 0) {
      return false;
    }
    for (var i = 0; i < mutations.length; i++) {
      var m = mutations[i];
      var t = m && m.target;
      if (t && t.id === STYLE_ID) {
        continue;
      }
      if (t === document.head && m.type === "childList") {
        var added = m.addedNodes || [];
        var removed = m.removedNodes || [];
        var touchedOther = false;
        for (var a = 0; a < added.length; a++) {
          if (added[a] && added[a].id !== STYLE_ID) touchedOther = true;
        }
        for (var r = 0; r < removed.length; r++) {
          if (removed[r] && removed[r].id !== STYLE_ID) touchedOther = true;
        }
        if (!touchedOther) {
          continue;
        }
      }
      return false;
    }
    return true;
  }

  function observeComposerTheme(footer) {
    if (!state.themeObserver) {
      return;
    }
    if (state.themeRafId) {
      if (typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.themeRafId);
      } else {
        clearTimeout(state.themeRafId);
      }
      state.themeRafId = 0;
      state.themeSyncDirty = false;
    }
    state.themeObserver.disconnect();
    var opts = { attributes: true, attributeFilter: ["class", "style", "hidden", "inert", "aria-hidden", "data-theme", "data-color-scheme", "data-vscode-theme-id", "data-vscode-theme-kind"] };
    // 仅监听输入区祖先与 head 外部样式表变更，不监听 HUD 自己，避免样式写入触发反馈循环。
    var node = footer && (findComposerInput(footer) || findComposerCard(footer) || footer);
    state.themeInput = node;
    for (var depth = 0; node && depth < 32; depth++, node = node.parentElement) {
      state.themeObserver.observe(node, opts);
    }
    if (document.documentElement) {
      state.themeObserver.observe(document.documentElement, opts);
    }
    if (document.body) {
      state.themeObserver.observe(document.body, opts);
    }
    if (document.head) {
      state.themeObserver.observe(document.head, { childList: true, subtree: true, characterData: true });
    }
  }

  function scheduleThemeSync(mutations) {
    if (state.unmounted || isOwnHudStyleMutation(mutations)) {
      return;
    }
    if (state.themeRafId) {
      state.themeSyncDirty = true;
      return;
    }
    syncTheme();
    state.themeSyncDirty = false;
    scheduleComposerFrame();
  }

  function scheduleComposerFrame() {
    if (state.themeRafId) return;
    var finishFrame = function () {
      state.themeRafId = 0;
      if (state.unmounted) return;
      checkOctopusVisibility();
      if (state.themeSyncDirty) {
        state.themeSyncDirty = false;
        syncTheme();
      }
    };
    state.themeRafId = typeof window.requestAnimationFrame === "function"
      ? window.requestAnimationFrame(finishFrame)
      : setTimeout(finishFrame, 16);
  }

  function wrapHistoryMethod(original) {
    // 宿主可能在 HUD 之后再包装 history。卸载后旧包装仍需能透传原方法。
    return function () {
      var result = original.apply(window.history, arguments);
      if (!state.unmounted) onLocationChanged();
      return result;
    };
  }

  function patchHistoryNavigation() {
    if (state.historyPatched || !window.history) return;
    state.historyPatched = true;
    try {
      if (typeof window.history.pushState === "function") {
        state.origPushState = window.history.pushState;
        state.patchedPushState = wrapHistoryMethod(state.origPushState);
        window.history.pushState = state.patchedPushState;
      }
      if (typeof window.history.replaceState === "function") {
        state.origReplaceState = window.history.replaceState;
        state.patchedReplaceState = wrapHistoryMethod(state.origReplaceState);
        window.history.replaceState = state.patchedReplaceState;
      }
    } catch (_) {
      // 受限宿主可能禁止替换 history。
    }
  }

  function startObserver() {
    if (state.unmounted || state.observer) {
      return;
    }
    var target = document.body || document.documentElement;
    if (!target || typeof MutationObserver !== "function") {
      return;
    }
    state.observer = new MutationObserver(function (mutations) {
      if (state.unmounted) {
        return;
      }
      if (typeof syncPredictionOnDomMutation === "function") syncPredictionOnDomMutation();
      // 热路径防抖检查：保留 O(1) 节点存活判定，同时捕获无 URL 变化的切换与直连输出变化
      if (state.hudEl && state.hudEl.isConnected && (!state.topEl || state.topEl.isConnected) && state.observedFooter && state.observedFooter.isConnected) {
        if (state.themeInput && !state.themeInput.isConnected) {
          scheduleMount();
          return;
        }
        if (state.optimizeByConv.size > 0 && (window.location.href !== state.lastHref || detectConversationId(state.observedFooter) !== state.lastConversationId)) {
          checkConversationSwitch();
          return;
        }
        // 自身文本更新不触发布局读取。混合批次与地址变化仍要检查宿主。
        if (window.location.href === state.lastHref && !hasExternalMutation(mutations, null)) return;
        var input = findComposerInput(state.observedFooter);
        syncOptimizeButtonVisibility(state.observedFooter, input);
        if (window.location.href !== state.lastHref) {
          onLocationChanged();
        } else if (!state.switchTimer) {
          state.switchTimer = setTimeout(function () {
            state.switchTimer = null;
            if (!state.unmounted) {
              checkConversationSwitch();
            }
          }, 50);
        }
        if (state.lastConversationId && !isActivelyStreamingGateway() && hasExternalMutation(mutations, input)) {
          scheduleLivePulse();
        }
        return;
      }
      suspendOctopus();
      scheduleMount();
    });
    state.observer.observe(target, { childList: true, subtree: true });

    if (!state.themeObserver && typeof MutationObserver === "function") {
      try {
        state.themeObserver = new MutationObserver(scheduleThemeSync);
        observeComposerTheme(state.observedFooter);
      } catch (_) {
        state.themeObserver = null;
      }
    }

    if (!state.eventsBound) {
      state.eventsBound = true;
      window.addEventListener("popstate", onLocationChanged);
      window.addEventListener("hashchange", onLocationChanged);
      window.addEventListener("resize", onWindowResize);
      window.addEventListener("focus", onHostWakeRefresh);
      document.addEventListener("beforeinput", onPredictionEdit, true);
      document.addEventListener("compositionstart", onPredictionEdit, true);
      document.addEventListener("visibilitychange", onHostWakeRefresh);
      document.addEventListener("keydown", onComposerKeyDown, true);
      document.addEventListener("click", onComposerPointerClick, true);
      document.addEventListener("input", onComposerInputEvent, true);
      document.addEventListener("compositionend", onComposerInputEvent, true);
      document.addEventListener("change", onComposerInputEvent, true);
      document.addEventListener("paste", onComposerInputEvent, true);
      document.addEventListener("cut", onComposerInputEvent, true);
    }

    if (!state.pollTimer) {
      state.pollTimer = setInterval(function () {
        if (state.unmounted || (typeof document !== "undefined" && document.hidden)) {
          return;
        }
        syncTheme();
        checkConversationSwitch();
        state.pollTickCount = (state.pollTickCount + 1) % IDLE_POLL_STRIDE;
        var idleLong = Date.now() - state.lastUserActiveAt > USER_IDLE_MS;
        var unfocused = typeof document.hasFocus === "function" && !document.hasFocus();
        if ((idleLong || unfocused) && state.pollTickCount !== 0 && !state.lastHostRunning) {
          return;
        }
        var staleStreaming = isActivelyStreamingGateway() && (Date.now() - (state.lastAppliedAt || 0) > STREAM_STALE_MS);
        if (detectConversationId() !== "" && (!isActivelyStreamingGateway() || staleStreaming)) {
          requestMetrics(true);
        }
      }, METRICS_POLL_MS);
    }

    patchHistoryNavigation();
  }

  function cancelHudTimers() {
    var timers = ["remountTimer", "switchTimer", "livePulseTimer", "sendTimer", "statusTimer", "retryBridgeTimer", "perfPopTimer"];
    timers.forEach(function (key) {
      if (state[key]) {
        clearTimeout(state[key]);
        state[key] = null;
      }
    });
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
    stopLiveDurationTimer();
    stopQuotaRefreshTimer();
    if (typeof clearFoldPopoverTimers === "function") {
      clearFoldPopoverTimers();
    }
    state.suppressFoldHover = false;
    if (state.themeRafId) {
      if (typeof window.cancelAnimationFrame === "function") {
        window.cancelAnimationFrame(state.themeRafId);
      } else {
        clearTimeout(state.themeRafId);
      }
      state.themeRafId = 0;
    }
    state.themeSyncDirty = false;
    state.liveTimerAnchor = null;
    state.liveLatencyBase = null;
    cancelPendingRenderRaf();
  }

  function detachHudObserversAndEvents() {
    if (state.observer) {
      state.observer.disconnect();
      state.observer = null;
    }
    if (state.themeObserver) {
      state.themeObserver.disconnect();
      state.themeObserver = null;
    }
    if (state.resizeObserver) {
      state.resizeObserver.disconnect();
      state.resizeObserver = null;
    }
    if (state.eventsBound) {
      state.eventsBound = false;
      window.removeEventListener("popstate", onLocationChanged);
      window.removeEventListener("hashchange", onLocationChanged);
      window.removeEventListener("resize", onWindowResize);
      window.removeEventListener("focus", onHostWakeRefresh);
      document.removeEventListener("beforeinput", onPredictionEdit, true);
      document.removeEventListener("compositionstart", onPredictionEdit, true);
      document.removeEventListener("visibilitychange", onHostWakeRefresh);
      document.removeEventListener("keydown", onComposerKeyDown, true);
      document.removeEventListener("click", onComposerPointerClick, true);
      document.removeEventListener("input", onComposerInputEvent, true);
      document.removeEventListener("compositionend", onComposerInputEvent, true);
      document.removeEventListener("change", onComposerInputEvent, true);
      document.removeEventListener("paste", onComposerInputEvent, true);
      document.removeEventListener("cut", onComposerInputEvent, true);
    }
    if (state.historyPatched && window.history) {
      state.historyPatched = false;
      try {
        if (typeof state.origPushState === "function" && window.history.pushState === state.patchedPushState) {
          window.history.pushState = state.origPushState;
        }
        if (typeof state.origReplaceState === "function" && window.history.replaceState === state.patchedReplaceState) {
          window.history.replaceState = state.origReplaceState;
        }
      } catch (_) {
        // 忽略受限宿主 history 还原异常
      }
      state.origPushState = null;
      state.origReplaceState = null;
      state.patchedPushState = null;
      state.patchedReplaceState = null;
    }
  }

  function studioHudUnmountHandler() {
    state.unmounted = true;
    resetPrediction(true);
    state.metricsGen += 1;
    if (state.optimizeByConv && typeof state.optimizeByConv.forEach === "function") {
      state.optimizeByConv.forEach(function (entry) {
        if (entry) {
          entry.gen += 1;
          entry.optimizing = false;
          entry.activeReqId = "";
          entry.mode = "idle";
          if (entry.resetTimer) {
            clearTimeout(entry.resetTimer);
            entry.resetTimer = null;
          }
        }
      });
      state.optimizeByConv.clear();
    }
    removeOctopus(true);
    if (typeof destroyFileActions === "function") {
      destroyFileActions();
    }
    if (typeof destroyOptimizePresetPopover === "function") {
      destroyOptimizePresetPopover();
    }
    if (typeof destroySidebarPanel === "function") {
      destroySidebarPanel();
    }
    if (typeof destroyDisplaySettingsPopover === "function") {
      destroyDisplaySettingsPopover();
    }
    cancelHudTimers();
    detachHudObserversAndEvents();
    state.pending.forEach(function (entry) {
      clearTimeout(entry.timer);
      entry.reject(new Error(tHud("errHudUnmounted")));
    });
    state.pending.clear();

    removeAllByAttr(HUD_ATTR);
    removeAllByAttr(HUD_TOP_ATTR);
    removeAllByAttr("data-studio-hud-portal");
    cleanupLegacyMarquee();
    removeStyles();
    state.metrics = null;
    state.i18nBindings = [];
    state.lastSubagentRenderKey = "";
    state.lastSubagentStructKey = "";
    state.pendingSubagentRender = null;
    state.lastQuotaState = null;
    state.lastHostRunning = false;
    state.hudFitTier = 0;
    state.hudFitInitialized = false;
    state.hostReservedWidth = 0;
    state.hostReservedSig = "";
    state.hudPieceWidths = null;
    state.lastCompactFooterW = 0;
    state.lastWindowHeight = 0;

    state.lastConversationId = "";
    state.hudEl = null;
    state.topEl = null;
    state.observedFooter = null;
    state.themeInput = null;
    state.els = null;
    if (window.__studioOnBridgeReply === studioOnBridgeReplyHandler) {
      delete window.__studioOnBridgeReply;
    }
    if (window.__studioOnMetricsUpdate === studioOnMetricsUpdateHandler) {
      delete window.__studioOnMetricsUpdate;
    }
    if (window.__studioHudUnmount === studioHudUnmountHandler) {
      delete window.__studioHudUnmount;
    }
  }
  window.__studioHudUnmount = studioHudUnmountHandler;

  function cleanupLegacyMarquee() {
    removeAllByAttr("data-studio-hud-marquee");
    var stale = document.querySelectorAll('[data-studio-hud-rel="1"], [data-studio-hud-marquee-active="1"]');
    for (var i = 0; i < stale.length; i++) {
      if (typeof stale[i].removeAttribute === "function") {
        stale[i].removeAttribute("data-studio-hud-rel");
        stale[i].removeAttribute("data-studio-hud-marquee-active");
      }
    }
  }

  cleanupLegacyMarquee();
  mountIfNeeded();
  startObserver();
  if (typeof initFileActions === "function") {
    initFileActions();
  }

})();
