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
