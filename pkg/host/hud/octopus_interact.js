  var OCTOPUS_TAP_DURATION = 2400;
  var OCTOPUS_TAP_COOLDOWN = 320;
  var OCTOPUS_GREET_DURATION = 1800;

  function clearOctopusReactions(pet) {
    if (!pet) return;
    clearTimeout(pet.tapTimer);
    pet.tapTimer = null;
    pet.tapText = "";
    clearTimeout(pet.greetTimer);
    pet.greetTimer = null;
    if (pet.lane) pet.lane.removeAttribute("data-react");
  }

  function clearOctopusGreet(pet) {
    if (!pet) return;
    clearTimeout(pet.greetTimer);
    pet.greetTimer = null;
    if (pet.lane && pet.lane.getAttribute("data-react") === "greet") {
      pet.lane.removeAttribute("data-react");
    }
  }

  function lookupPetTapCaptions(map, chain) {
    if (!map) return null;
    for (var i = 0; i < chain.length; i++) {
      var list = map[chain[i]];
      if (Array.isArray(list) && list.length > 0) return list;
    }
    return null;
  }

  function pickNonRepeatingLine(pet, lines, poolKey) {
    var clean = [];
    for (var i = 0; i < lines.length; i++) {
      var item = String(lines[i] || "").trim();
      if (item) clean.push(item);
    }
    if (clean.length === 0) return "";
    if (clean.length === 1) {
      pet.lastTapPool = poolKey;
      pet.lastTapIdx = 0;
      return clean[0];
    }
    var prevIdx = pet.lastTapPool === poolKey && typeof pet.lastTapIdx === "number" ? pet.lastTapIdx : -1;
    var nextIdx = Math.floor(Math.random() * clean.length);
    if (nextIdx === prevIdx) {
      nextIdx = (nextIdx + 1 + Math.floor(Math.random() * (clean.length - 1))) % clean.length;
    }
    pet.lastTapPool = poolKey;
    pet.lastTapIdx = nextIdx;
    return clean[nextIdx];
  }

  function pickPetTapCaption(pet) {
    var chain = petLocaleFallbackChain();
    var stageLines = lookupPetTapCaptions(pet && pet.stage && pet.stage.tap_captions, chain);
    if (stageLines) {
      var stagePick = pickNonRepeatingLine(pet, stageLines, "stage:" + (pet.stage.id || ""));
      if (stagePick) return stagePick;
    }
    var slotLines = lookupPetTapCaptions(pet && pet.slot && pet.slot.tap_captions, chain);
    if (slotLines) {
      var slotPick = pickNonRepeatingLine(pet, slotLines, "slot:" + (state.petHash || ""));
      if (slotPick) return slotPick;
    }
    var single = petCaption("tap");
    if (single) return single;
    return pickNonRepeatingLine(pet, [
      tHud("octopusTap1"),
      tHud("octopusTap2"),
      tHud("octopusTap3")
    ], "builtin:" + (state.language || ""));
  }

  function handleOctopusTap(pet, ev) {
    if (!pet || state.octopus !== pet || state.unmounted || pet.lane.hidden) return;
    if (ev && typeof ev.button === "number" && ev.button !== 0) return;
    if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
    var now = Date.now();
    if (pet.lastTapAt && now - pet.lastTapAt < OCTOPUS_TAP_COOLDOWN) return;
    pet.lastTapAt = now;
    clearOctopusGreet(pet);
    var text = pickPetTapCaption(pet);
    pet.tapText = text;
    clearTimeout(pet.tapTimer);
    pet.tapTimer = setTimeout(function () {
      pet.tapTimer = null;
      pet.tapText = "";
      if (state.octopus === pet) {
        if (pet.lane && pet.lane.getAttribute("data-react") === "tap") {
          pet.lane.removeAttribute("data-react");
        }
        syncOctopus();
      }
    }, OCTOPUS_TAP_DURATION);
    if (!pet.activity) {
      pet.lane.setAttribute("data-react", "tap");
    } else if (pet.lane.getAttribute("data-react") === "tap") {
      pet.lane.removeAttribute("data-react");
    }
    triggerOctopusTransition(pet, "tap");
    syncOctopus();
  }

  function bindOctopusInteraction(pet) {
    if (!pet || !pet.body || typeof pet.body.addEventListener !== "function") return;
    pet.body.addEventListener("mousedown", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
    });
    pet.body.addEventListener("click", function (ev) {
      if (state.octopus === pet) handleOctopusTap(pet, ev);
    });
  }

  // 仅在真正切入新空白会话时触发简短招呼，避免窗口重载或切换历史会话误触发。
  function triggerOctopusNewChatGreet() {
    var pet = state.octopus;
    if (!pet || state.unmounted || document.hidden || pet.lane.hidden) return;
    if (pet.activity || pet.alertKeys || pet.typingTimer) return;
    clearOctopusReactions(pet);
    pet.lane.setAttribute("data-react", "greet");
    pet.greetTimer = setTimeout(function () {
      pet.greetTimer = null;
      if (state.octopus === pet) {
        if (pet.lane && pet.lane.getAttribute("data-react") === "greet") {
          pet.lane.removeAttribute("data-react");
        }
        syncOctopus();
      }
    }, OCTOPUS_GREET_DURATION);
    triggerOctopusTransition(pet, "wake");
    syncOctopus();
  }

  optHud.syncOctopus = syncOctopus;
  optHud.removeOctopus = removeOctopus;
  optHud.resetOctopusForConversation = resetOctopusForConversation;
  optHud.positionOctopus = positionOctopus;
  optHud.suspendOctopus = suspendOctopus;
  optHud.isOctopusCardVisible = isOctopusCardVisible;
  optHud.octopusInput = octopusInput;
  optHud.syncOctopusTheme = syncOctopusTheme;
  optHud.syncOctopusPreference = syncOctopusPreference;
  optHud.triggerOctopusNewChatGreet = triggerOctopusNewChatGreet;
