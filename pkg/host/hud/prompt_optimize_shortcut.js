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
