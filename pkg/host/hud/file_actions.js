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
