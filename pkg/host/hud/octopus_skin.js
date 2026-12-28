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
