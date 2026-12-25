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
    var darkText = { r: 11, g: 18, b: 32, a: 1 };
    return contrastRatio(parsed, lightText) >= contrastRatio(parsed, darkText) ? "#ffffff" : "#0b1220";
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
      "--hud-host-accent-fg": pickAccentForeground(accent),
      "--hud-host-ok": readHostColorVar(["--success", "--color-success"], surface, theme, 4.0),
      "--hud-host-warn": readHostColorVar(["--warning", "--color-warning"], surface, theme, 4.0),
      "--hud-host-danger": readHostColorVar(["--error", "--color-error", "--destructive"], surface, theme, 4.0)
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
