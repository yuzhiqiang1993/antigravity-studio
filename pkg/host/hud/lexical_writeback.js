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
    if (!ns) {
      return false;
    }
    return tryPasteFallbackOnce(inputEl, plainText, { namespace: ns, nodes: paragraphNodes });
  }

  function indexLiveLexicalNodes(lexicalEditor, activeState, oldTopNodes, mediaKeySet, chips) {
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
    return { liveChipsByIdx, preservedMediaNodes };
  }

  function rebuildLexicalParagraphs(lexicalEditor, specs, ParagraphKlass, TextKlass, liveChipsByIdx) {
    var builtParaInstances = [];
    for (var i = 0; i < specs.length; i++) {
      var spec = specs[i];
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
    return builtParaInstances;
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
        var { liveChipsByIdx, preservedMediaNodes } = indexLiveLexicalNodes(lexicalEditor, activeState, oldTopNodes, mediaKeySet, chips);

        var builtParaInstances = rebuildLexicalParagraphs(lexicalEditor, built.specs, ParagraphKlass, TextKlass, liveChipsByIdx);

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

        var preservedTop = typeof Set === "function" ? new Set(topMediaNodes) : null;
        if (preservedTop) {
          Object.keys(liveChipsByIdx).forEach(function (ck) { preservedTop.add(liveChipsByIdx[ck]); });
          for (var im = 0; im < inlineMediaNodes.length; im++) preservedTop.add(inlineMediaNodes[im]);
        }
        for (var oldIdx = 0; oldIdx < oldTopNodes.length; oldIdx++) {
          var oldNode = oldTopNodes[oldIdx];
          if ((preservedTop && preservedTop.has(oldNode)) || topMediaNodes.indexOf(oldNode) >= 0) {
            continue;
          }
          if (typeof oldNode.remove === "function") {
            oldNode.remove();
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

  function isWriteStillAllowed(inputEl, canCommitFn) {
    return !state.unmounted && Boolean(inputEl && inputEl.isConnected) && (typeof canCommitFn !== "function" || Boolean(canCommitFn()));
  }

  function writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot, canCommitFn) {
    var built = buildLexicalParagraphNodes(text, chips, lexicalSnapshot);

    // 优先使用原生 Lexical update() 原子重建段落并迁移活体 Skill/Mention 节点（兼容无 parseEditorState 的宿主精简包并保留 Undo）
    if (applyLexicalUpdateTree(inputEl, lexicalEditor, built, chips, lexicalSnapshot)) {
      return true;
    }
    if (lexicalSnapshot && Array.isArray(lexicalSnapshot.preservedMediaKeys) && lexicalSnapshot.preservedMediaKeys.length > 0) {
      // 含图片/附件节点时禁止回退到整树替换或粘贴，避免静默清空媒体附件。
      return false;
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
          if (!isWriteStillAllowed(inputEl, canCommitFn)) {
            resolve(false);
            return;
          }
          var plain = formatChipsForClipboard(built.normalizedTarget, chips);
          if (tryPasteLexicalNodesOnce(inputEl, lexicalEditor, built.paragraphs, plain)) {
            setTimeout(function () {
              if (!isWriteStillAllowed(inputEl, canCommitFn)) {
                resolve(false);
                return;
              }
              if (verifyLexicalEditorContent(lexicalEditor, inputEl, built.normalizedTarget, chips)) {
                placeCaretAtEnd(inputEl);
                resolve(true);
                return;
              }
              resolve(applySetEditorState());
            }, EDIT_COMMIT_SETTLE_MS);
            return;
          }
          resolve(applySetEditorState());
        }, EDIT_SELECTION_SETTLE_MS);
      });
    }

    return applySetEditorState();
  }

  function writeNativeInputValue(inputEl, text) {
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

  function writeBackInputText(inputEl, text, chips, lexicalSnapshot, canCommitFn) {
    if (!inputEl) {
      return false;
    }
    focusInputSafely(inputEl);

    if (inputEl.tagName === "TEXTAREA" || inputEl.tagName === "INPUT") {
      return writeNativeInputValue(inputEl, text);
    }

    var lexicalEditor = findLexicalEditor(inputEl);
    if (lexicalEditor && lexicalSnapshot) {
      return writeBackWithLexical(inputEl, lexicalEditor, text, chips, lexicalSnapshot, canCommitFn);
    }

    var hasNativeEditing = typeof document.execCommand === "function" && typeof window.getSelection === "function";
    if (hasNativeEditing && chips && chips.length > 0 && typeof document.createRange === "function") {
      return writeBackAroundChips(inputEl, text, chips, canCommitFn);
    }

    // 真实浏览器下：先全选并等待选区同步，多行内容优先原子 paste（单次事务无换行丢失/列表错乱），严格校验全文完整性
    if (hasNativeEditing) {
      var beforeComparable = normalizeComparableInput(readInputText(inputEl));
      selectAllInEditable(inputEl);
      var settleAndReplace = function (retriedSelection) {
        return new Promise(function (resolve) {
          setTimeout(function () {
            if (!isWriteStillAllowed(inputEl, canCommitFn)) {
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
              if (!isWriteStillAllowed(inputEl, canCommitFn)) {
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
                    if (!isWriteStillAllowed(inputEl, canCommitFn)) {
                      resolve(false);
                      return;
                    }
                    if (isInputTextMatched(inputEl, text)) {
                      placeCaretAtEnd(inputEl);
                      resolve(true);
                      return;
                    }
                    resolve(false);
                  }, EDIT_COMMIT_SETTLE_MS);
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
            }, EDIT_COMMIT_SETTLE_MS);
          }, EDIT_SELECTION_SETTLE_MS);
        });
      };
      return settleAndReplace(false);
    }

    inputEl.textContent = text;
    placeCaretAtEnd(inputEl);
    dispatchSyntheticInput(inputEl, text, false);
    return isInputTextMatched(inputEl, text);
  }
