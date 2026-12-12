  function findComposerCard(footer) {
    if (footer && typeof footer.closest === "function") {
      var card = footer.closest('.surface-composer-card, [data-testid="agent-input-box"]');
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
