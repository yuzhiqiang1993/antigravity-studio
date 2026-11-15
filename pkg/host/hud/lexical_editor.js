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
          return v.replace(/[\u200B\uFEFF\]\r\n]/g, " ").replace(/\s+/g, " ").trim();
        }
      }
    }
    if (typeof liveTextContent === "string") {
      var cleanLive = liveTextContent.replace(/[\u200B\uFEFF\]\r\n]/g, " ").replace(/\s+/g, " ").trim();
      if (cleanLive && cleanLive !== nodeType && cleanLive !== "@contextScopeItemMention") {
        return cleanLive;
      }
    }
    return nodeType || "skill";
  }

  function appendLexicalChipToken(lineParts, chips, key, nodeJSON, domChips, liveTextContent) {
    var idx = chips.length;
    var fallback = domChips && domChips[idx]
      ? String(domChips[idx].textContent || "").replace(/[\u200B\uFEFF\]\r\n]/g, " ").replace(/\s+/g, " ").trim()
      : "";
    var label = extractLexicalChipLabel(nodeJSON, fallback, liveTextContent);
    var token = label ? ("[[CHIP_" + idx + ":" + label + "]]") : ("[[CHIP_" + idx + "]]");
    var prev = lineParts.length > 0 ? lineParts[lineParts.length - 1] : "";
    if (prev && !/[\s\n]$/.test(prev)) {
      lineParts.push(" ");
    }
    lineParts.push(token);
    chips.push({ index: idx, key: key || "", label: label, token: token, nodeJSON: cloneJSONValue(nodeJSON) });
  }

  function serializeLexicalWithChips(editor, domChips) {
    try {
      var editorState = editor.getEditorState();
      if (!editorState) {
        return null;
      }
      var chips = [];
      var preservedMediaKeys = [];
      var textTemplate = null;
      var paraTemplate = null;
      var blockLines = [];

      var liveRoot = editorState._nodeMap && typeof editorState._nodeMap.get === "function"
        ? editorState._nodeMap.get("root")
        : null;
      var stateJSON = null;
      if (!liveRoot && typeof editorState.toJSON === "function") {
        stateJSON = editorState.toJSON();
      }

      if (liveRoot && typeof liveRoot.getFirstChild === "function" && typeof editorState.read === "function") {
        editorState.read(function () {
          function walkLiveInline(node, lineParts) {
            if (!node || typeof node.getType !== "function") {
              return;
            }
            var t = String(node.getType() || "");
            if (LEXICAL_IGNORED_AUX_TYPES[t]) {
              return;
            }
            if (t === "text") {
              if (!textTemplate && typeof node.exportJSON === "function") {
                textTemplate = cloneJSONValue(node.exportJSON());
                textTemplate.text = "";
              }
              var cleanText = String(typeof node.getTextContent === "function" ? node.getTextContent() : "").replace(/[\u200B\uFEFF]/g, "");
              if (cleanText && lineParts.length > 0 && /\[\[CHIP_\d+(?::[^\]\r\n]*)?\]\]$/.test(lineParts[lineParts.length - 1]) && !/^[\s\n,.!?;:，。！？；：、)]/.test(cleanText)) {
                lineParts.push(" ");
              }
              lineParts.push(cleanText);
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
                  preservedMediaKeys.push(nKey);
                }
                return;
              }
              var nJSON = typeof node.exportJSON === "function" ? node.exportJSON() : { type: t, version: 1 };
              if (isLexicalMediaNode(t, nJSON, liveDom)) {
                if (nKey) {
                  preservedMediaKeys.push(nKey);
                }
                return;
              }
              var nText = "";
              try {
                nText = typeof node.getTextContent === "function" ? node.getTextContent() : "";
              } catch (_) {
                nText = "";
              }
              appendLexicalChipToken(lineParts, chips, nKey, nJSON, domChips, nText);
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
            if (t === "paragraph" && !paraTemplate && typeof node.exportJSON === "function") {
              paraTemplate = cloneJSONValue(node.exportJSON());
              paraTemplate.children = [];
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
              blockLines.push(lp.join(""));
              return;
            }
            var fallbackParts = [];
            walkLiveInline(node, fallbackParts);
            if (fallbackParts.length > 0) {
              blockLines.push(fallbackParts.join(""));
            }
          }

          var topNodes = getLexicalChildrenList(liveRoot);
          for (var r = 0; r < topNodes.length; r++) {
            walkLiveBlock(topNodes[r]);
          }
        });
      } else if (stateJSON && stateJSON.root && Array.isArray(stateJSON.root.children)) {
        function walkInline(node, lineParts) {
          if (!node || typeof node !== "object") {
            return;
          }
          var t = String(node.type || "");
          if (t === "text") {
            if (!textTemplate) {
              textTemplate = cloneJSONValue(node);
              textTemplate.text = "";
            }
            var cleanText = String(node.text || "").replace(/[\u200B\uFEFF]/g, "");
            if (cleanText && lineParts.length > 0 && /\[\[CHIP_\d+(?::[^\]\r\n]*)?\]\]$/.test(lineParts[lineParts.length - 1]) && !/^[\s\n,.!?;:，。！？；：、)]/.test(cleanText)) {
              lineParts.push(" ");
            }
            lineParts.push(cleanText);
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
            appendLexicalChipToken(lineParts, chips, "", node, domChips, "");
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
          if (t === "paragraph" && !paraTemplate) {
            paraTemplate = cloneJSONValue(node);
            paraTemplate.children = [];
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
            blockLines.push(lp.join(""));
            return;
          }
          var fallbackParts = [];
          walkInline(node, fallbackParts);
          if (fallbackParts.length > 0) {
            blockLines.push(fallbackParts.join(""));
          }
        }

        for (var r = 0; r < stateJSON.root.children.length; r++) {
          walkBlock(stateJSON.root.children[r]);
        }
      } else {
        return null;
      }

      var fullText = blockLines.join("\n")
        .replace(/[ \t]+\n/g, "\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();

      return {
        text: fullText,
        chips: chips,
        lexicalSnapshot: {
          stateJSON: stateJSON,
          preservedMediaKeys: preservedMediaKeys,
          textTemplate: textTemplate || { detail: 0, format: 0, mode: "normal", style: "", type: "text", version: 1, text: "" },
          paraTemplate: paraTemplate || { children: [], direction: "ltr", format: "", indent: 0, type: "paragraph", version: 1, textFormat: 0, textStyle: "" }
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
      var label = String(domChips[i].textContent || "")
        .replace(/[\u200B\uFEFF\]\r\n]/g, " ")
        .replace(/\s+/g, " ")
        .trim();
      var token = label ? ("[[CHIP_" + i + ":" + label + "]]") : ("[[CHIP_" + i + "]]");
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
    var serializedText = parts.join("")
      .replace(/[ \t]+\n/g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();
    return { text: serializedText, chips: records };
  }

  function normalizeReturnedChipTokens(optimizedText, chips) {
    var out = String(optimizedText || "")
      .replace(/`(\[\[CHIP_\d+(?::[^\]`\r\n]*)?\]\])`/g, "$1")
      .trim();
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var re = new RegExp("\\[\\[CHIP_" + i + "(?::[^\\]\\r\\n]*)?\\]\\]");
      if (!re.test(out)) {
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

  function tryPasteFallbackOnce(inputEl, text) {
    if (typeof ClipboardEvent !== "function" || typeof DataTransfer !== "function") {
      return false;
    }
    try {
      var dt = new DataTransfer();
      dt.setData("text/plain", text);
      // 先仅向目标编辑器派发非冒泡 paste，避免同时命中外层 React/宿主的第二个 paste 监听器造成重复粘贴
      var localEvt = new ClipboardEvent("paste", {
        bubbles: false,
        cancelable: true,
        clipboardData: dt
      });
      inputEl.dispatchEvent(localEvt);
      if (localEvt.defaultPrevented) {
        return true;
      }
      var dtBubble = new DataTransfer();
      dtBubble.setData("text/plain", text);
      var bubbleEvt = new ClipboardEvent("paste", {
        bubbles: true,
        cancelable: true,
        clipboardData: dtBubble
      });
      inputEl.dispatchEvent(bubbleEvt);
      return Boolean(bubbleEvt.defaultPrevented);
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

  function writeBackAroundChips(inputEl, optimizedText, expectedChips) {
    var normalizedTarget = normalizeReturnedChipTokens(optimizedText, expectedChips);
    var segments = extractSegmentsByChips(normalizedTarget, expectedChips);
    if (!segments) {
      return Promise.resolve(false);
    }
    var idx = 0;
    function step() {
      if (state.unmounted || !inputEl.isConnected) {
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
          if (state.unmounted || !inputEl.isConnected) {
            resolve(false);
            return;
          }
          // 确认选区文本与目标片段一致，防止选区意外落到或跨过 skill 胶囊导致吞掉芯片
          var liveSelText = "";
          try {
            var liveSel = window.getSelection();
            liveSelText = liveSel ? String(liveSel.toString() || "") : "";
          } catch (_) {
            liveSelText = "";
          }
          if (!range.collapsed && curSeg && normalizeComparableInput(liveSelText) !== normalizeComparableInput(curSeg)) {
            resolve(false);
            return;
          }
          if (segText === "") {
            document.execCommand("delete", false, null);
          } else {
            replaceCurrentSelectionAtomically(inputEl, segText);
          }
          setTimeout(function () {
            resolve(true);
          }, 20);
        }, 16);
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
    if (!ns || typeof ClipboardEvent !== "function" || typeof DataTransfer !== "function") {
      return false;
    }
    try {
      var payload = JSON.stringify({ namespace: ns, nodes: paragraphNodes });
      var dt = new DataTransfer();
      dt.setData("application/x-lexical-editor", payload);
      dt.setData("text/plain", plainText);
      var localEvt = new ClipboardEvent("paste", {
        bubbles: false,
        cancelable: true,
        clipboardData: dt
      });
      inputEl.dispatchEvent(localEvt);
      if (localEvt.defaultPrevented) {
        return true;
      }
      var dtBubble = new DataTransfer();
      dtBubble.setData("application/x-lexical-editor", payload);
      dtBubble.setData("text/plain", plainText);
      var bubbleEvt = new ClipboardEvent("paste", {
        bubbles: true,
        cancelable: true,
        clipboardData: dtBubble
      });
      inputEl.dispatchEvent(bubbleEvt);
      return Boolean(bubbleEvt.defaultPrevented);
    } catch (_) {
      return false;
    }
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

        var builtParaInstances = [];
        for (var i = 0; i < built.specs.length; i++) {
          var spec = built.specs[i];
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

        for (var oldIdx = 0; oldIdx < oldTopNodes.length; oldIdx++) {
          if (typeof oldTopNodes[oldIdx].remove === "function") {
            oldTopNodes[oldIdx].remove();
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

  function writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot) {
    var built = buildLexicalParagraphNodes(text, chips, lexicalSnapshot);

    // 优先使用原生 Lexical update() 原子重建段落并迁移活体 Skill/Mention 节点（兼容无 parseEditorState 的宿主精简包并保留 Undo）
    if (applyLexicalUpdateTree(inputEl, lexicalEditor, built, chips, lexicalSnapshot)) {
      return true;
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
          if (state.unmounted || !inputEl.isConnected) {
            resolve(false);
            return;
          }
          var plain = formatChipsForClipboard(built.normalizedTarget, chips);
          if (tryPasteLexicalNodesOnce(inputEl, lexicalEditor, built.paragraphs, plain)) {
            setTimeout(function () {
              if (state.unmounted || !inputEl.isConnected) {
                resolve(false);
                return;
              }
              if (verifyLexicalEditorContent(lexicalEditor, inputEl, built.normalizedTarget, chips)) {
                placeCaretAtEnd(inputEl);
                resolve(true);
                return;
              }
              resolve(applySetEditorState());
            }, 24);
            return;
          }
          resolve(applySetEditorState());
        }, 16);
      });
    }

    return applySetEditorState();
  }

  function writeBackInputText(inputEl, text, chips, lexicalSnapshot) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);

    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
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

    var lexicalEditor = findLexicalEditor(inputEl);
    if (lexicalEditor && lexicalSnapshot) {
      return writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot);
    }

    var hasNativeEditing = typeof document.execCommand === "function" && typeof window.getSelection === "function";
    if (hasNativeEditing && chips && chips.length > 0 && typeof document.createRange === "function") {
      return writeBackAroundChips(inputEl, text, chips);
    }

    // 真实浏览器下：先全选并等待选区同步，多行内容优先原子 paste（单次事务无换行丢失/列表错乱），严格校验全文完整性
    if (hasNativeEditing) {
      var beforeComparable = normalizeComparableInput(readInputText(inputEl));
      selectAllInEditable(inputEl);
      var settleAndReplace = function (retriedSelection) {
        return new Promise(function (resolve) {
          setTimeout(function () {
            if (state.unmounted || !inputEl.isConnected) {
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
              if (state.unmounted || !inputEl.isConnected) {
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
                    if (state.unmounted || !inputEl.isConnected) {
                      resolve(false);
                      return;
                    }
                    if (isInputTextMatched(inputEl, text)) {
                      placeCaretAtEnd(inputEl);
                      resolve(true);
                      return;
                    }
                    resolve(false);
                  }, 24);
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
            }, 24);
          }, 16);
        });
      };
      return settleAndReplace(false);
    }

    inputEl.textContent = text;
    placeCaretAtEnd(inputEl);
    dispatchSyntheticInput(inputEl, text, false);
    return isInputTextMatched(inputEl, text);
  }

