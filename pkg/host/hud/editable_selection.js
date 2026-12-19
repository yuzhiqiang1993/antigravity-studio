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

  function tryPasteFallbackOnce(inputEl, text, lexicalData) {
    if (typeof ClipboardEvent !== "function" || typeof DataTransfer !== "function") {
      return false;
    }
    try {
      var payload = lexicalData ? JSON.stringify(lexicalData) : null;
      function dispatchPaste(bubbles) {
        var dt = new DataTransfer();
        if (lexicalData) {
          dt.setData("application/x-lexical-editor", payload);
        }
        dt.setData("text/plain", text);
        var evt = new ClipboardEvent("paste", {
          bubbles: bubbles,
          cancelable: true,
          clipboardData: dt
        });
        inputEl.dispatchEvent(evt);
        return Boolean(evt.defaultPrevented);
      }
      // 先仅向目标编辑器派发非冒泡 paste，避免同时命中外层 React/宿主的第二个 paste 监听器造成重复粘贴
      return dispatchPaste(false) || dispatchPaste(true);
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

  function writeBackAroundChips(inputEl, optimizedText, expectedChips, canCommitFn) {
    var normalizedTarget = normalizeReturnedChipTokens(optimizedText, expectedChips);
    var segments = extractSegmentsByChips(normalizedTarget, expectedChips);
    if (!segments) {
      return Promise.resolve(false);
    }
    var idx = 0;
    function step() {
      if (!isWriteStillAllowed(inputEl, canCommitFn)) {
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
          if (!isWriteStillAllowed(inputEl, canCommitFn)) {
            resolve(false);
            return;
          }
          // 确认选区文本与目标片段一致，防止选区意外落到或跨过 skill 胶囊导致吞掉芯片
          var liveSel = null;
          var liveSelText = "";
          try {
            liveSel = window.getSelection();
            liveSelText = liveSel ? String(liveSel.toString() || "") : "";
          } catch (_) {
            liveSel = null;
            liveSelText = "";
          }
          if (!range.collapsed && curSeg && normalizeComparableInput(liveSelText) !== normalizeComparableInput(curSeg)) {
            resolve(false);
            return;
          }
          if (segText === "") {
            if (!liveSel || liveSel.isCollapsed || !liveSelText) {
              resolve(false);
              return;
            }
            document.execCommand("delete", false, null);
          } else {
            replaceCurrentSelectionAtomically(inputEl, segText);
          }
          setTimeout(function () {
            resolve(true);
          }, 20);
        }, EDIT_SELECTION_SETTLE_MS);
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
