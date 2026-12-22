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
    state.reduceMotion = Boolean(reply && reply.reduce_motion);
    syncOctopus();
  }

  function activePetSlot(theme) {
    var cfg = state.composerPet;
    if (!cfg) return null;
    var slot = theme === "dark" ? cfg.dark : cfg.light;
    if (!slot) return null;
    return {
      slot: slot,
      sprite: slot.sprite_data_url || cfg.shared_sprite || ""
    };
  }

  function petCaption(customKey, fallbackKey, vars) {
    var slot = state.octopus && state.octopus.slot;
    var map = slot && slot.captions;
    var lang = state.language === "en-US" ? "en" : "zh-CN";
    var tpl = (map && map[lang] && map[lang][customKey]) || (map && map.en && map.en[customKey]);
    if (!tpl) return fallbackKey ? tHud(fallbackKey, vars) : "";
    var out = String(tpl);
    if (vars && typeof vars === "object") {
      Object.keys(vars).forEach(function (k) {
        out = out.split("{" + k + "}").join(vars[k] === undefined || vars[k] === null ? "" : String(vars[k]));
      });
    }
    return out;
  }

  function applyPetSkin(pet, theme) {
    var resolved = activePetSlot(theme);
    var slot = resolved && resolved.slot;
    pet.slot = slot || null;
    var skinKey = (state.petHash || "builtin") + "|" + theme;
    if (pet.skinKey === skinKey) return;
    pet.skinKey = skinKey;
    var style = pet.lane.style;
    var setVar = function (k, v) { if (v !== "" && v !== undefined && v !== null) style.setProperty(k, String(v)); else style.removeProperty(k); };
    var useCustom = Boolean(slot && !slot.builtin && resolved.sprite);
    setVar("--octo-sheet", useCustom ? 'url("' + resolved.sprite + '")' : "");
    var dual = !slot || slot.builtin || Boolean(slot.dual_sheet);
    var rowsPerMode = slot && !slot.builtin && slot.rows_per_mode === 5 ? 5 : 4;
    var totalRows = dual ? rowsPerMode * 2 : rowsPerMode;
    setVar("--octo-rows", String(totalRows));
    setVar("--octo-offset", dual && theme === "dark" ? String(-rowsPerMode) : "0");
    setVar("--octo-wait-row", rowsPerMode >= 5 ? "4" : "2");
    setVar("--octo-size-base", slot && slot.display_size ? slot.display_size + "px" : "");
    setVar("--octo-size-narrow", slot && slot.narrow_size ? slot.narrow_size + "px" : "");
    setVar("--octo-ground-y", slot ? slot.ground_offset_y + "%" : "");
    var pal = slot && slot.palette;
    setVar("--octo-water", pal && pal.water ? pal.water : "");
    setVar("--octo-glint", pal && pal.glint ? pal.glint : "");
    setVar("--octo-paper", pal && pal.paper ? pal.paper : "");
    setVar("--octo-ink", pal && pal.ink ? pal.ink : "");
    setClassFlag(pet.lane, "is-builtin", !useCustom);
    setClassFlag(pet.lane, "has-wait-row", rowsPerMode >= 5);
    setClassFlag(pet.lane, "is-smooth", Boolean(slot && slot.rendering === "auto"));
    setClassFlag(pet.lane, "is-face-right", Boolean(slot && slot.facing === "right"));
    setClassFlag(pet.lane, "no-ripple", Boolean(slot && slot.ripple === false));
    setClassFlag(pet.lane, "no-bubbles", Boolean(slot && slot.bubbles === false));
  }

  function syncOctopusTheme(theme, accent) {
    var key = theme + "|" + accent;
    var changed = state.octopusThemeKey && state.octopusThemeKey !== key;
    state.octopusThemeKey = key;
    if (state.octopusMode) {
      syncOctopus();
      positionOctopus();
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

  function resolveOctopusAnchor(pet, top) {
    var base = top.classList.contains("is-empty") ? pet.card : top;
    var baseRect = base.getBoundingClientRect();
    var cardRect = pet.card.getBoundingClientRect();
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
      if (sr.top > topY + 2 || baseRect.top - sr.top > 150) continue;
      if (hasShellChrome(cur)) { shell = cur; left = sr.left; width = sr.width; topY = Math.min(topY, sr.top); }
    }
    return { left: left, width: width, top: topY, height: baseRect.height, shell: shell };
  }
