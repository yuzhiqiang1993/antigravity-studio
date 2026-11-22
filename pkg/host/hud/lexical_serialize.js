  function readLiveLexicalBlocks(editor, liveRoot, domChips, parts) {
    function walkLiveInline(node, lineParts) {
      if (!node || typeof node.getType !== "function") {
        return;
      }
      var t = String(node.getType() || "");
      if (LEXICAL_IGNORED_AUX_TYPES[t]) {
        return;
      }
      if (t === "text") {
        if (!parts.textTemplate && typeof node.exportJSON === "function") {
          parts.textTemplate = cloneJSONValue(node.exportJSON());
          parts.textTemplate.text = "";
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
            parts.preservedMediaKeys.push(nKey);
          }
          return;
        }
        var nJSON = typeof node.exportJSON === "function" ? node.exportJSON() : { type: t, version: 1 };
        if (isLexicalMediaNode(t, nJSON, liveDom)) {
          if (nKey) {
            parts.preservedMediaKeys.push(nKey);
          }
          return;
        }
        var nText = "";
        try {
          nText = typeof node.getTextContent === "function" ? node.getTextContent() : "";
        } catch (_) {
          nText = "";
        }
        appendLexicalChipToken(lineParts, parts.chips, nKey, nJSON, domChips, nText);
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
      if (t === "paragraph" && !parts.paraTemplate && typeof node.exportJSON === "function") {
        parts.paraTemplate = cloneJSONValue(node.exportJSON());
        parts.paraTemplate.children = [];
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
        parts.blockLines.push(lp.join(""));
        return;
      }
      var fallbackParts = [];
      walkLiveInline(node, fallbackParts);
      if (fallbackParts.length > 0) {
        parts.blockLines.push(fallbackParts.join(""));
      }
    }

    var topNodes = getLexicalChildrenList(liveRoot);
    for (var r = 0; r < topNodes.length; r++) {
      walkLiveBlock(topNodes[r]);
    }
  }

  function readJSONLexicalBlocks(stateJSON, domChips, parts) {
    function walkInline(node, lineParts) {
      if (!node || typeof node !== "object") {
        return;
      }
      var t = String(node.type || "");
      if (t === "text") {
        if (!parts.textTemplate) {
          parts.textTemplate = cloneJSONValue(node);
          parts.textTemplate.text = "";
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
        appendLexicalChipToken(lineParts, parts.chips, "", node, domChips, "");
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
      if (t === "paragraph" && !parts.paraTemplate) {
        parts.paraTemplate = cloneJSONValue(node);
        parts.paraTemplate.children = [];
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
        parts.blockLines.push(lp.join(""));
        return;
      }
      var fallbackParts = [];
      walkInline(node, fallbackParts);
      if (fallbackParts.length > 0) {
        parts.blockLines.push(fallbackParts.join(""));
      }
    }

    for (var r = 0; r < stateJSON.root.children.length; r++) {
      walkBlock(stateJSON.root.children[r]);
    }
  }

  function serializeLexicalWithChips(editor, domChips) {
    try {
      var editorState = editor.getEditorState();
      if (!editorState) {
        return null;
      }
      var parts = { chips: [], preservedMediaKeys: [], textTemplate: null, paraTemplate: null, blockLines: [] };

      var liveRoot = editorState._nodeMap && typeof editorState._nodeMap.get === "function"
        ? editorState._nodeMap.get("root")
        : null;
      var stateJSON = null;
      if (!liveRoot && typeof editorState.toJSON === "function") {
        stateJSON = editorState.toJSON();
      }

      if (liveRoot && typeof liveRoot.getFirstChild === "function" && typeof editorState.read === "function") {
        editorState.read(function () {
          readLiveLexicalBlocks(editor, liveRoot, domChips, parts);
        });
      } else if (stateJSON && stateJSON.root && Array.isArray(stateJSON.root.children)) {
        readJSONLexicalBlocks(stateJSON, domChips, parts);
      } else {
        return null;
      }

      var fullText = parts.blockLines.join("\n")
        .replace(/[ \t]+\n/g, "\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();

      return {
        text: fullText,
        chips: parts.chips,
        lexicalSnapshot: {
          stateJSON: stateJSON,
          preservedMediaKeys: parts.preservedMediaKeys,
          textTemplate: parts.textTemplate || { detail: 0, format: 0, mode: "normal", style: "", type: "text", version: 1, text: "" },
          paraTemplate: parts.paraTemplate || { children: [], direction: "ltr", format: "", indent: 0, type: "paragraph", version: 1, textFormat: 0, textStyle: "" }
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
      .replace(/`(\[\[\s*CHIP_\d+(?:\s*[:：][^\]`\r\n]*)?\s*\]\])`/g, "$1")
      .trim();
    if (!chips || chips.length === 0) {
      return out;
    }
    for (var i = 0; i < chips.length; i++) {
      var looseRe = new RegExp("`?\\[\\[\\s*CHIP_" + i + "(?:\\s*[:：][^\\]`\\r\\n]*)?\\s*\\]\\]`?", "g");
      var foundCount = 0;
      out = out.replace(looseRe, function () {
        foundCount += 1;
        return foundCount === 1 ? chips[i].token : "";
      });
      if (foundCount > 1) {
        out = out.replace(/([^\s\n])[ \t]{2,}/g, "$1 ").trim();
      }
      if (foundCount === 0) {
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
