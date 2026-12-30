  CSS_TEXT += ".agy-studio-hud-file-menu{position:fixed;top:0;left:0;z-index:2147483645;width:256px;max-width:calc(100vw - 20px);max-height:calc(100vh - 20px);overflow-y:auto;padding:6px;border-radius:12px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(22px) saturate(160%);-webkit-backdrop-filter:blur(22px) saturate(160%);color:var(--hud-fg);opacity:0;transform:scale(0.97);transform-origin:top left;transition:opacity 0.12s ease,transform 0.12s cubic-bezier(0.16,1,0.3,1);display:flex;flex-direction:column;gap:2px}.agy-studio-hud-file-menu.is-open{opacity:1;transform:scale(1)}.agy-studio-hud-fm-head{padding:5px 8px 6px;margin-bottom:2px;border-bottom:1px solid var(--hud-hair);display:flex;flex-direction:column;gap:2px;min-width:0}.agy-studio-hud-fm-head-top{display:flex;align-items:center;gap:6px;min-width:0}.agy-studio-hud-fm-name{font-size:12px;font-weight:600;color:var(--hud-fg-strong);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex:1;min-width:0}.agy-studio-hud-fm-badge{font-family:var(--hud-mono);font-size:10px;font-weight:500;color:var(--hud-muted);background:var(--hud-chip-bg);padding:1.5px 5px;border-radius:5px;white-space:nowrap;flex-shrink:0}.agy-studio-hud-fm-badge.is-missing{color:var(--hud-danger);background:color-mix(in srgb,var(--hud-danger) 12%,transparent)}.agy-studio-hud-fm-dir{font-family:var(--hud-mono);font-size:10px;color:var(--hud-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding-left:20px}.agy-studio-hud-fm-item{appearance:none;border:none;background:transparent;width:100%;display:flex;align-items:center;justify-content:space-between;gap:8px;padding:6px 8px;border-radius:7px;color:var(--hud-fg-body);font-family:inherit;font-size:12px;font-weight:450;line-height:1.3;text-align:left;cursor:pointer;transition:background-color 0.1s ease,color 0.1s ease}.agy-studio-hud-fm-item:hover:not(.is-disabled),.agy-studio-hud-fm-item:focus-visible:not(.is-disabled){background:var(--hud-accent-soft);color:var(--hud-fg-strong);outline:none}.agy-studio-hud-fm-item.is-primary{color:var(--hud-fg-strong);font-weight:550}.agy-studio-hud-fm-item.is-primary .agy-studio-hud-fm-ico{color:var(--hud-accent)}.agy-studio-hud-fm-item.is-sub{padding:5px 8px 5px 12px;font-size:11.5px}.agy-studio-hud-fm-item.is-disabled{opacity:0.56;cursor:not-allowed}.agy-studio-hud-fm-item-l{display:inline-flex;align-items:center;gap:7px;min-width:0;flex:1}.agy-studio-hud-fm-item-label{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.agy-studio-hud-fm-item-hint{font-family:var(--hud-mono);font-size:10.5px;color:var(--hud-muted);white-space:nowrap;flex-shrink:0;max-width:96px;overflow:hidden;text-overflow:ellipsis}.agy-studio-hud-fm-ico{width:14px;height:14px;flex-shrink:0;color:var(--hud-sec)}.agy-studio-hud-fm-sep{height:1px;margin:3px 6px;background:var(--hud-hair)}.agy-studio-hud-fm-sublist{margin:1px 0 2px 10px;padding-left:6px;border-left:1.5px solid var(--hud-hair);display:flex;flex-direction:column;gap:1px;max-height:176px;overflow-y:auto}.agy-studio-hud-fm-note{padding:5px 8px;font-size:11px;color:var(--hud-muted);line-height:1.38}.agy-studio-hud-fm-note.is-warn{color:var(--hud-warn)}.agy-studio-hud-fm-foot{margin-top:2px;padding:4px 8px 2px;border-top:1px solid var(--hud-hair);font-size:10px;color:var(--hud-muted);opacity:0.85;text-align:center}.agy-studio-hud-file-toast{position:fixed;right:18px;bottom:18px;z-index:2147483646;max-width:min(360px,calc(100vw - 36px));padding:7px 12px;border-radius:10px;background:var(--hud-pop-bg);border:1px solid var(--hud-pop-border);box-shadow:var(--hud-pop-shadow);backdrop-filter:blur(16px);-webkit-backdrop-filter:blur(16px);color:var(--hud-fg-strong);font-size:12px;font-weight:500;line-height:1.35;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;pointer-events:none;opacity:0;transform:translateY(6px);transition:opacity 0.16s ease,transform 0.16s cubic-bezier(0.16,1,0.3,1)}.agy-studio-hud-file-toast.is-visible{opacity:1;transform:translateY(0)}.agy-studio-hud-file-toast.is-warn{border-color:var(--hud-warn-border);color:var(--hud-warn)}.agy-studio-hud-file-toast.is-error{border-color:color-mix(in srgb,var(--hud-danger) 28%,transparent);color:var(--hud-danger)}";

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

  optHud.initFileActions = initFileActions;
  optHud.destroyFileActions = destroyFileActions;
  optHud.closeFileActionMenu = closeFileActionMenu;
  optHud.syncFileActionsPreference = syncFileActionsPreference;
  optHud.renderFileActionMenu = renderFileActionMenu;
