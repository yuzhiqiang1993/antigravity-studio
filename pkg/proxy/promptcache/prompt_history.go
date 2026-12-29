package promptcache

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"slices"
)

const (
	maxPromptHistoryUpdates     = 16
	maxPromptHistoryUpdateBytes = 32 << 10
	planOpeningInstructionNote  = "\n\nThe mode instructions above describe the starting step. When the host changes plan mode, " +
		"follow its updated mode instructions and tool availability from that step onward. Other instructions still apply."
)

type historyCheckpoint struct {
	length int
	hash   [32]byte
}

type promptSnapshot struct {
	paragraphs  []string
	unavailable []string
}

type promptHistoryUpdate struct {
	after      int
	text       string
	checkpoint historyCheckpoint
	snapshot   promptSnapshot
}

type promptSessionState struct {
	openingSystem  string
	initialMark    historyCheckpoint
	initialSnap    promptSnapshot
	updates        []promptHistoryUpdate
	hasInitialized bool
}

func (s *promptSessionState) latest() (promptSnapshot, historyCheckpoint) {
	if n := len(s.updates); n > 0 {
		last := &s.updates[n-1]
		return last.snapshot, last.checkpoint
	}
	return s.initialSnap, s.initialMark
}

func applyHistoryDelta(
	state *promptSessionState,
	req *codec.NeutralRequest,
	planTools bool,
	unavailable []string,
	preserveUnavailable bool,
	opts PromptStabilityOptions,
	hashAt func(int) [32]byte,
) string {
	reason := ""
	// 只有官方 Responses 能以 developer 同级更新指令。Chat 和第三方 Responses
	// 原样发送本轮系统提示，历史只记录工具可用性，避免把指令降为 user。
	var systemPrompt string
	if opts.ServerLimitsTools {
		systemPrompt = req.SystemPrompt
	} else if state.openingSystem != "" {
		// 同一缓存键不再支持 developer 时，丢弃旧指令和增量。
		*state = promptSessionState{}
		reason = "capability_changed"
	}

	msgLen := len(req.Messages)

	if state.hasInitialized {
		_, latest := state.latest()
		if !checkpointContinues(latest, msgLen, hashAt) {
			reason = "rewind"
			if !rewindUpdates(state, msgLen, hashAt) {
				state.hasInitialized = false
				state.updates = nil
				reason = "history_reset"
			}
		}
	}

	current := promptSnapshot{
		paragraphs:  SplitPromptParagraphs(systemPrompt),
		unavailable: slices.Clone(unavailable),
	}
	if state.hasInitialized && ((len(state.initialSnap.paragraphs) == 0 && len(current.paragraphs) > 0) ||
		(!planTools && exceedsStableShift(state, msgLen, current.paragraphs))) {
		state.hasInitialized = false
		state.updates = nil
		reason = "system_shift"
	}

	if !state.hasInitialized {
		initOpeningState(state, systemPrompt, planTools, msgLen, hashAt, current.paragraphs)
	}
	if preserveUnavailable {
		lastSnap, _ := state.latest()
		current.unavailable = slices.Clone(lastSnap.unavailable)
	}

	recordPromptUpdate(state, msgLen, hashAt, current)
	if exceedsUpdateBudget(state.updates) {
		reason = "update_limit"
		initOpeningState(state, systemPrompt, planTools, msgLen, hashAt, current.paragraphs)
		if !preserveUnavailable && len(current.unavailable) > 0 {
			recordPromptUpdate(state, msgLen, hashAt, current)
		}
	}

	if len(state.updates) > 0 {
		updates := make([]codec.NeutralHistoryUpdate, len(state.updates))
		for i, u := range state.updates {
			updates[i] = codec.NeutralHistoryUpdate{AfterIndex: u.after, Text: u.text}
		}
		req.HistoryUpdates = updates
	} else {
		req.HistoryUpdates = nil
	}
	if opts.ServerLimitsTools {
		req.SystemPrompt = state.openingSystem
	}
	return reason
}

func initOpeningState(
	state *promptSessionState,
	systemPrompt string,
	planTools bool,
	msgLen int,
	hashAt func(int) [32]byte,
	paragraphs []string,
) {
	opening := systemPrompt
	if planTools && opening != "" {
		opening += planOpeningInstructionNote
	}
	state.openingSystem = opening
	state.updates = nil
	state.initialMark = historyCheckpoint{length: msgLen, hash: hashAt(msgLen)}
	state.initialSnap = promptSnapshot{paragraphs: slices.Clone(paragraphs)}
	state.hasInitialized = true
}

func exceedsUpdateBudget(updates []promptHistoryUpdate) bool {
	if len(updates) > maxPromptHistoryUpdates {
		return true
	}
	totalBytes := 0
	for _, u := range updates {
		totalBytes += len(u.text)
		if totalBytes > maxPromptHistoryUpdateBytes {
			return true
		}
	}
	return false
}

func checkpointContinues(mark historyCheckpoint, msgLen int, hashAt func(int) [32]byte) bool {
	return mark.length <= msgLen && hashAt(mark.length) == mark.hash
}

func rewindUpdates(state *promptSessionState, msgLen int, hashAt func(int) [32]byte) bool {
	if !checkpointContinues(state.initialMark, msgLen, hashAt) {
		return false
	}
	lo, hi := 0, len(state.updates)
	for lo < hi {
		mid := (lo + hi) / 2
		if checkpointContinues(state.updates[mid].checkpoint, msgLen, hashAt) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	state.updates = state.updates[:lo]
	return true
}

func exceedsStableShift(state *promptSessionState, msgLen int, currentParagraphs []string) bool {
	// 同一消息位置的新指令会替换末次更新，比较时同样回到它之前的快照。
	n := len(state.updates)
	if n > 0 && state.updates[n-1].after == msgLen {
		n--
	}
	if n > 0 && paragraphsExceedShift(state.updates[n-1].snapshot.paragraphs, currentParagraphs) {
		return true
	}
	return paragraphsExceedShift(state.initialSnap.paragraphs, currentParagraphs)
}

func paragraphsExceedShift(base, current []string) bool {
	if len(base) == 0 {
		return len(current) > 0
	}
	removed, added := DiffPromptParagraphs(base, current)
	return 2*(len(removed)+len(added)) > len(base)
}

func recordPromptUpdate(state *promptSessionState, msgLen int, hashAt func(int) [32]byte, current promptSnapshot) {
	lastSnap, _ := state.latest()
	if snapshotsEqual(lastSnap, current) {
		return
	}
	if n := len(state.updates); n > 0 && state.updates[n-1].after == msgLen {
		state.updates = state.updates[:n-1]
	}
	beforeSnap, beforeMark := state.latest()

	var notes []string
	removed, added := DiffPromptParagraphs(beforeSnap.paragraphs, current.paragraphs)
	if delta := FormatInstructionDelta(removed, added); delta != "" {
		notes = append(notes, delta)
	}
	if !slices.Equal(beforeSnap.unavailable, current.unavailable) {
		notes = append(notes, FormatToolAvailabilityDelta(current.unavailable))
	}
	if len(notes) == 0 {
		return
	}
	mark := beforeMark
	if msgLen != beforeMark.length {
		mark = historyCheckpoint{length: msgLen, hash: hashAt(msgLen)}
	}
	text := notes[0]
	if len(notes) > 1 {
		text = notes[0] + "\n\n" + notes[1]
	}
	state.updates = append(state.updates, promptHistoryUpdate{
		after:      msgLen,
		text:       text,
		checkpoint: mark,
		snapshot:   current,
	})
}

func snapshotsEqual(a, b promptSnapshot) bool {
	return slices.Equal(a.paragraphs, b.paragraphs) && slices.Equal(a.unavailable, b.unavailable)
}
