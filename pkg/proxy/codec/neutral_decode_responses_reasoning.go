package codec

import (
	"crypto/sha256"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

type stagedReasoningState struct {
	keys []string
	item jsonwire.Object
}

func (d *ResponsesStreamDecoder) decodeReasoningEvent(chunks []NeutralChunk, root jsonwire.Object, eventType string) []NeutralChunk {
	outIdx, ok := intValue(root, "output_index")
	if !ok {
		outIdx = -1
	}
	itemID, outIdx := d.resolveItemIndex(root.Text("item_id"), outIdx)
	kind, indexField := "reasoning_text", "content_index"
	if strings.Contains(eventType, "reasoning_summary_text") {
		kind, indexField = "summary_text", "summary_index"
	}
	partIdx, _ := intValue(root, indexField)
	switch eventType {
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if text := root.Text("delta"); text != "" {
			chunks = d.appendReasoningText(chunks, itemID, outIdx, kind, partIdx, text, true, false)
		}
	case "response.reasoning_text.done", "response.reasoning_summary_text.done":
		if text := root.Text("text"); text != "" {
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

func responsesReasoningParts(item jsonwire.Object) []responsesReasoningPart {
	for _, field := range []string{"content", "summary"} {
		var parts []responsesReasoningPart
		for index, value := range item.Array(field) {
			part, ok := jsonwire.AsObject(value)
			if !ok {
				continue
			}
			kind := part.Text("type")
			if kind == "summary_text" || kind == "reasoning_text" {
				if text := part.Text("text"); text != "" {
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

func (d *ResponsesStreamDecoder) appendReasoningItem(chunks []NeutralChunk, item jsonwire.Object, itemID string, outIdx int, terminal bool) []NeutralChunk {
	if item.Text("type") != "reasoning" {
		return chunks
	}
	if id := item.Text("id"); id != "" {
		itemID = id
	}
	if !terminal {
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	} else {
		outIdx = d.terminalStateIndex(itemID, outIdx)
	}
	if item.Text("encrypted_content") != "" {
		stateKeys := responsesStateKeys(itemID, outIdx)
		if !terminal {
			d.stageReasoningState(item, stateKeys)
		} else if d.claimReplayState(stateKeys) {
			chunks = append(chunks, NeutralChunk{Kind: NeutralChunkReasoningState, RawItem: item.Snapshot()})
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

func (d *ResponsesStreamDecoder) stageReasoningState(item jsonwire.Object, keys []string) {
	if d.stateSeen.containsAny(keys) {
		return
	}
	d.stateSeen.mark(keys)
	encrypted := item.Text("encrypted_content")
	if len(encrypted) > maxResponsesEncryptedBytes || len(d.pendingStates) >= maxResponsesPendingPrefix {
		return
	}
	cloned := item.Snapshot()
	raw, err := json.Marshal(cloned)
	if err != nil || cloned == nil {
		return
	}
	size := len(raw)
	if size <= 0 || size > maxResponsesEncryptedBytes || size > maxResponsesObservationBytes-d.stagedStateBytes {
		return
	}
	d.stagedStateBytes += size
	d.pendingStates = append(d.pendingStates, stagedReasoningState{keys: keys, item: cloned})
}

// responsesCommentaryReplayItem 为工具调用前的 assistant commentary 消息构造可安全回放的 Responses message 项。
// 仅保留显式 phase="commentary" 且含非空 output_text 的消息，排除 final_answer 与拒答。
func responsesCommentaryReplayItem(item jsonwire.Object) jsonwire.Object {
	if item.Text("type") != "message" || item.Text("phase") != "commentary" {
		return nil
	}
	rawContent := item.Array("content")
	if len(rawContent) == 0 {
		return nil
	}
	parts := make([]map[string]string, 0, len(rawContent))
	totalTextBytes := 0
	for _, contentVal := range rawContent {
		part, ok := jsonwire.AsObject(contentVal)
		if !ok {
			continue
		}
		kind := part.Text("type")
		if kind == "refusal" {
			return nil
		}
		if kind != "" && kind != "output_text" {
			continue
		}
		text := part.Text("text")
		if text == "" {
			continue
		}
		totalTextBytes += len(text)
		if totalTextBytes > maxResponsesEncryptedBytes {
			return nil
		}
		parts = append(parts, map[string]string{"type": "output_text", "text": text})
	}
	if len(parts) == 0 {
		return nil
	}
	content, _ := json.Marshal(parts)
	replay := jsonwire.Object{
		"type":    jsonwire.Scalar("message"),
		"role":    jsonwire.Scalar("assistant"),
		"phase":   jsonwire.Scalar("commentary"),
		"content": content,
	}
	for _, key := range []string{"id", "status"} {
		if v := item.Text(key); v != "" {
			replay[key] = jsonwire.Scalar(v)
		}
	}
	return replay
}

func (d *ResponsesStreamDecoder) stageCommentaryItem(item, root jsonwire.Object) {
	replay := responsesCommentaryReplayItem(item)
	if replay == nil {
		return
	}
	outIdx := intValueOr(root, -1, "output_index")
	itemID := item.Text("id")
	if itemID == "" {
		itemID = root.Text("item_id")
	}
	itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	d.stageReasoningState(replay, responsesStateKeys(itemID, outIdx))
}

func (d *ResponsesStreamDecoder) appendCommentaryItem(chunks []NeutralChunk, item jsonwire.Object, outIdx int) []NeutralChunk {
	replay := responsesCommentaryReplayItem(item)
	if replay == nil {
		return chunks
	}
	itemID := item.Text("id")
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
