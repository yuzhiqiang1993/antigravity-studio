package codec

import (
	"crypto/sha256"
	"strconv"
	"strings"
)

type stagedReasoningState struct {
	keys []string
	item map[string]any
}

func (d *ResponsesStreamDecoder) decodeReasoningEvent(chunks []NeutralChunk, root map[string]any, eventType string) []NeutralChunk {
	outIdx, ok := intValue(root, "output_index")
	if !ok {
		outIdx = -1
	}
	itemID, outIdx := d.resolveItemIndex(stringValue(root, "item_id"), outIdx)
	kind, indexField := "reasoning_text", "content_index"
	if strings.Contains(eventType, "reasoning_summary_text") {
		kind, indexField = "summary_text", "summary_index"
	}
	partIdx, _ := intValue(root, indexField)
	switch eventType {
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if text := stringValue(root, "delta"); text != "" {
			chunks = d.appendReasoningText(chunks, itemID, outIdx, kind, partIdx, text, true, false)
		}
	case "response.reasoning_text.done", "response.reasoning_summary_text.done":
		if text := stringValue(root, "text"); text != "" {
			chunks = d.appendReasoningText(chunks, itemID, outIdx, kind, partIdx, text, false, false)
		}
	}
	return chunks
}

func responsesReasoningKeys(itemID string, outIdx int, kind string, partIdx int) []string {
	suffix := ":" + kind + ":" + strconv.Itoa(partIdx)
	keys := make([]string, 0, 2)
	if itemID != "" {
		keys = append(keys, "id:"+itemID+suffix)
	}
	if outIdx >= 0 {
		keys = append(keys, "index:"+strconv.Itoa(outIdx)+suffix)
	}
	if len(keys) == 0 {
		keys = append(keys, "anon"+suffix)
	}
	return keys
}

type responsesKeySet map[string]bool

func (seen responsesKeySet) containsAny(keys []string) bool {
	for _, key := range keys {
		if seen[key] {
			return true
		}
	}
	return false
}

func (seen responsesKeySet) mark(keys []string) {
	for _, key := range keys {
		seen[key] = true
	}
}

type responsesReasoningPart struct {
	kind  string
	index int
	text  string
}

func responsesReasoningParts(item map[string]any) []responsesReasoningPart {
	for _, field := range []string{"content", "summary"} {
		var parts []responsesReasoningPart
		for index, value := range arrayValue(item, field) {
			part, ok := value.(map[string]any)
			if !ok {
				continue
			}
			kind := stringValue(part, "type")
			if kind == "summary_text" || kind == "reasoning_text" {
				if text := stringValue(part, "text"); text != "" {
					parts = append(parts, responsesReasoningPart{kind: kind, index: index, text: text})
				}
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return nil
}

func (d *ResponsesStreamDecoder) appendReasoningItem(chunks []NeutralChunk, item map[string]any, itemID string, outIdx int, terminal bool) []NeutralChunk {
	if stringValue(item, "type") != "reasoning" {
		return chunks
	}
	if id := stringValue(item, "id"); id != "" {
		itemID = id
	}
	if !terminal {
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	} else {
		outIdx = d.terminalStateIndex(itemID, outIdx)
	}
	if stringValue(item, "encrypted_content") != "" {
		stateKeys := responsesStateKeys(itemID, outIdx)
		if !terminal {
			d.stageReasoningState(item, stateKeys)
		} else if d.claimReplayState(stateKeys) {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: cloneJSONObject(item)})
		}
	}
	for _, part := range responsesReasoningParts(item) {
		chunks = d.appendReasoningText(chunks, itemID, outIdx, part.kind, part.index, part.text, false, terminal)
	}
	return chunks
}

// 终帧可能省略前置项。优先沿用已绑定的下标，避免借用其他项的回放状态。
func (d *ResponsesStreamDecoder) terminalStateIndex(itemID string, outIdx int) int {
	if itemID == "" {
		return outIdx
	}
	if idx, ok := d.itemToIndex[itemID]; ok {
		return idx
	}
	if owner := d.indexToItem[outIdx]; owner != "" && owner != itemID {
		return -1
	}
	return outIdx
}

func responsesStateKeys(itemID string, outIdx int) []string {
	keys := make([]string, 0, 2)
	if itemID != "" {
		keys = append(keys, "id:"+itemID)
	}
	if outIdx >= 0 {
		keys = append(keys, "idx:"+strconv.Itoa(outIdx))
	}
	if len(keys) == 0 {
		keys = append(keys, "anon")
	}
	return keys
}

func (d *ResponsesStreamDecoder) stageReasoningState(item map[string]any, keys []string) {
	if d.stateSeen.containsAny(keys) {
		return
	}
	d.stateSeen.mark(keys)
	encrypted := stringValue(item, "encrypted_content")
	if len(encrypted) > maxResponsesEncryptedBytes || len(d.pendingStates) >= maxResponsesPendingPrefix {
		return
	}
	cloned, size := cloneJSONObjectWithSize(item)
	if size <= 0 || size > maxResponsesEncryptedBytes || size > maxResponsesObservationBytes-d.stagedStateBytes {
		return
	}
	d.stagedStateBytes += size
	d.pendingStates = append(d.pendingStates, stagedReasoningState{keys: keys, item: cloned})
}

// responsesCommentaryReplayItem 为工具调用前的 assistant commentary 消息构造可安全回放的 Responses message 项。
// 仅保留显式 phase="commentary" 且含非空 output_text 的消息，排除 final_answer 与拒答。
func responsesCommentaryReplayItem(item map[string]any) map[string]any {
	if stringValue(item, "type") != "message" || stringValue(item, "phase") != "commentary" {
		return nil
	}
	rawContent := arrayValue(item, "content")
	if len(rawContent) == 0 {
		return nil
	}
	parts := make([]any, 0, len(rawContent))
	totalTextBytes := 0
	for _, contentVal := range rawContent {
		part, ok := contentVal.(map[string]any)
		if !ok {
			continue
		}
		kind := stringValue(part, "type")
		if kind == "refusal" {
			return nil
		}
		if kind != "" && kind != "output_text" {
			continue
		}
		text := stringValue(part, "text")
		if text == "" {
			continue
		}
		totalTextBytes += len(text)
		if totalTextBytes > maxResponsesEncryptedBytes {
			return nil
		}
		parts = append(parts, map[string]any{"type": "output_text", "text": text})
	}
	if len(parts) == 0 {
		return nil
	}
	replay := map[string]any{
		"type":    "message",
		"role":    "assistant",
		"phase":   "commentary",
		"content": parts,
	}
	if id := stringValue(item, "id"); id != "" {
		replay["id"] = id
	}
	if status := stringValue(item, "status"); status != "" {
		replay["status"] = status
	}
	return replay
}

func (d *ResponsesStreamDecoder) stageCommentaryItem(item, root map[string]any) {
	replay := responsesCommentaryReplayItem(item)
	if replay == nil {
		return
	}
	outIdx := intValueOr(root, -1, "output_index")
	itemID := stringValue(item, "id")
	if itemID == "" {
		itemID = stringValue(root, "item_id")
	}
	itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	d.stageReasoningState(replay, responsesStateKeys(itemID, outIdx))
}

func (d *ResponsesStreamDecoder) appendCommentaryItem(chunks []NeutralChunk, item map[string]any, outIdx int) []NeutralChunk {
	replay := responsesCommentaryReplayItem(item)
	if replay == nil {
		return chunks
	}
	itemID := stringValue(item, "id")
	outIdx = d.terminalStateIndex(itemID, outIdx)
	stateKeys := responsesStateKeys(itemID, outIdx)
	if d.claimReplayState(stateKeys) {
		chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: replay})
	}
	return chunks
}

// 同一前缀可能同时出现在工具暂存区和终帧快照，只下发一次。
func (d *ResponsesStreamDecoder) claimReplayState(keys []string) bool {
	if d.emittedStates.containsAny(keys) {
		return false
	}
	if d.emittedStates == nil {
		d.emittedStates = make(responsesKeySet)
	}
	d.emittedStates.mark(keys)
	return true
}

func (d *ResponsesStreamDecoder) appendReasoningText(chunks []NeutralChunk, itemID string, outIdx int, kind string, partIdx int, text string, delta, terminal bool) []NeutralChunk {
	if text == "" {
		return chunks
	}
	keys := responsesReasoningKeys(itemID, outIdx, kind, partIdx)
	partKey := kind + ":" + strconv.Itoa(partIdx)
	if !delta && d.reasoningSeen.containsAny(keys) {
		d.reasoningSeen.mark(keys)
		return chunks
	}
	var part *responsesTextPart
	for _, cand := range d.reasoningParts {
		if cand.partKey != partKey {
			continue
		}
		if (itemID != "" && cand.itemID == itemID) || (outIdx >= 0 && cand.outIdx == outIdx && (!terminal || itemID == "")) {
			part = cand
			break
		}
	}
	if part == nil && !delta {
		part = matchUnboundPart(d.reasoningParts, partKey, itemID, outIdx, text, terminal)
	}
	if part == nil {
		part = &responsesTextPart{partKey: partKey, outIdx: -1, hash: sha256.New()}
		d.reasoningParts = append(d.reasoningParts, part)
	} else if !delta {
		if part.matchesPrefix(text) {
			text = text[part.bytes:]
		} else {
			text = ""
		}
	}
	if itemID != "" {
		part.itemID = itemID
	}
	if outIdx >= 0 && (!terminal || part.outIdx < 0) {
		part.outIdx = outIdx
	}
	if !terminal && part.itemID != "" && part.outIdx >= 0 {
		d.linkItemIndex(part.itemID, part.outIdx)
	}
	d.reasoningSeen.mark(keys)
	d.reasoningSeen.mark(responsesReasoningKeys(part.itemID, part.outIdx, kind, partIdx))
	if text == "" {
		return chunks
	}
	_, _ = part.hash.Write([]byte(text))
	part.bytes += len(text)
	return append(chunks, NeutralChunk{Kind: NeutralChunkReasoning, Text: text})
}
