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
