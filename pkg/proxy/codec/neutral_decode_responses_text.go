package codec

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"hash"
	"strings"
)

// ResponsesTextTracker 以输出项和内容下标跟踪正文，供转换流和原生流观测共用。零值可用。
type ResponsesTextTracker struct {
	textParts     map[string]*responsesTextPart
	textPartList  []*responsesTextPart
	anonymousText map[string]*responsesTextPart
	itemToIndex   map[string]int
	indexToItem   map[int]string
	sawRefusal    bool
}

// SawRefusal 返回当前流是否观察到非空拒答文本。
func (d *ResponsesTextTracker) SawRefusal() bool {
	return d != nil && d.sawRefusal
}

func (d *ResponsesTextTracker) full() bool {
	return len(d.textParts) > maxResponseParts || len(d.textPartList) > maxResponseParts || len(d.anonymousText) > maxResponseItems || len(d.itemToIndex) > maxResponseItems || len(d.indexToItem) > maxResponseItems
}

// ObserveText 仅返回尚未交付的正文和拒绝文本，不保留正文原文。
func (d *ResponsesTextTracker) ObserveText(root map[string]any) []NeutralChunk {
	if d.full() {
		return nil
	}
	var chunks []NeutralChunk
	eventType := stringValue(root, "type")
	switch eventType {
	case "response.output_text.delta", "response.refusal.delta", "response.output_text.done", "response.refusal.done":
		kind := strings.Split(eventType, ".")[1]
		delta := strings.HasSuffix(eventType, ".delta")
		field := "text"
		if delta {
			field = "delta"
		} else if kind == "refusal" {
			field = "refusal"
		}
		outIdx, ok := intValue(root, "output_index")
		if !ok {
			outIdx = -1
		}
		partIdx, _ := intValue(root, "content_index")
		chunks = d.appendTextPart(chunks, stringValue(root, "item_id"), outIdx, partIdx, kind, stringValue(root, field), delta, false)

	case "response.content_part.done":
		part, ok := mapValue(root, "part")
		if !ok {
			return nil
		}
		kind := stringValue(part, "type")
		if kind != "output_text" && kind != "refusal" {
			return nil
		}
		outIdx, ok := intValue(root, "output_index")
		if !ok {
			outIdx = -1
		}
		partIdx, _ := intValue(root, "content_index")
		chunks = d.appendTextPart(chunks, stringValue(root, "item_id"), outIdx, partIdx, kind, responsesMessagePartText(part), false, false)

	case "response.output_item.added", "response.output_item.done":
		item, _ := mapValue(root, "item")
		if stringValue(item, "type") != "message" {
			return nil
		}
		id := stringValue(item, "id")
		if id == "" {
			id = stringValue(root, "item_id")
		}
		id, idx := d.resolveItemIndex(id, intValueOr(root, -1, "output_index"))
		if eventType == "response.output_item.done" {
			chunks = d.appendMessageText(chunks, item, id, idx, false)
		}
	case "response.completed", "response.done", "response.incomplete":
		response, _ := mapValue(root, "response")
		for idx, value := range arrayValue(response, "output") {
			if item, ok := value.(map[string]any); ok && stringValue(item, "type") == "message" {
				chunks = d.appendMessageText(chunks, item, "", idx, true)
			}
		}
	}
	return chunks
}

func (d *ResponsesTextTracker) linkItemIndex(itemID string, outIdx int) {
	if itemID == "" || outIdx < 0 {
		return
	}
	if d.itemToIndex == nil {
		d.itemToIndex = make(map[string]int)
		d.indexToItem = make(map[int]string)
	}
	if _, exists := d.itemToIndex[itemID]; !exists {
		d.itemToIndex[itemID] = outIdx
	}
	if _, exists := d.indexToItem[outIdx]; !exists {
		d.indexToItem[outIdx] = itemID
	}
}

func (d *ResponsesTextTracker) resolveItemIndex(itemID string, outIdx int) (string, int) {
	if itemID != "" && outIdx < 0 {
		if idx, ok := d.itemToIndex[itemID]; ok {
			outIdx = idx
		}
	} else if itemID == "" && outIdx >= 0 {
		if id, ok := d.indexToItem[outIdx]; ok {
			itemID = id
		}
	}
	d.linkItemIndex(itemID, outIdx)
	return itemID, outIdx
}

func (d *ResponsesTextTracker) appendMessageText(chunks []NeutralChunk, item map[string]any, itemID string, outIdx int, terminal bool) []NeutralChunk {
	if id := stringValue(item, "id"); id != "" {
		itemID = id
	}
	for partIdx, partVal := range arrayValue(item, "content") {
		if part, ok := partVal.(map[string]any); ok {
			kind := stringValue(part, "type")
			if kind == "" {
				kind = "output_text"
			}
			chunks = d.appendTextPart(chunks, itemID, outIdx, partIdx, kind, responsesMessagePartText(part), false, terminal)
		}
	}
	return chunks
}

// 只保留已下发字节数与滚动摘要，快照前缀一致时补发缺失的后缀。
type responsesTextPart struct {
	partKey string
	itemID  string
	outIdx  int
	bytes   int
	hash    hash.Hash
}

func (p *responsesTextPart) matchesPrefix(text string) bool {
	if p.bytes > len(text) {
		return false
	}
	digest := sha256.Sum256([]byte(text[:p.bytes]))
	return bytes.Equal(p.hash.Sum(nil), digest[:])
}

func matchUnboundPart(parts []*responsesTextPart, partKey, itemID string, outIdx int, text string, terminal bool) *responsesTextPart {
	var best *responsesTextPart
	for _, cand := range parts {
		if cand.partKey != partKey || !cand.matchesPrefix(text) {
			continue
		}
		if itemID != "" && cand.itemID != "" && cand.itemID != itemID {
			continue
		}
		if !terminal && outIdx >= 0 && cand.outIdx >= 0 && cand.outIdx != outIdx {
			continue
		}
		if (itemID != "" && cand.itemID == "" && cand.outIdx >= 0) ||
			(outIdx >= 0 && cand.outIdx < 0 && cand.itemID != "") {
			if best == nil || cand.bytes > best.bytes {
				best = cand
			}
		}
	}
	return best
}

func (d *ResponsesTextTracker) appendTextPart(chunks []NeutralChunk, itemID string, outIdx, partIdx int, kind, text string, delta, terminal bool) []NeutralChunk {
	if text == "" || d.full() {
		return chunks
	}
	if kind == "refusal" {
		d.sawRefusal = true
	}
	if d.textParts == nil {
		d.textParts = make(map[string]*responsesTextPart)
		d.anonymousText = make(map[string]*responsesTextPart)
	}
	if !terminal {
		itemID, outIdx = d.resolveItemIndex(itemID, outIdx)
	}
	partKey := fmt.Sprintf("%d:%s", partIdx, kind)
	indexKey, idKey := fmt.Sprintf("idx:%d:%s", outIdx, partKey), "id:"+itemID+":"+partKey
	anonymous := itemID == "" && outIdx < 0
	var part *responsesTextPart
	if itemID != "" {
		part = d.textParts[idKey]
	}
	if part == nil && outIdx >= 0 && (!terminal || itemID == "") {
		part = d.textParts[indexKey]
	}
	if pending := d.anonymousText[partKey]; part == nil && pending != nil {
		if (anonymous && delta) || (!delta && pending.matchesPrefix(text)) {
			part = pending
			if !anonymous {
				delete(d.anonymousText, partKey)
			}
		}
	}
	if part == nil && !delta && !anonymous {
		part = matchUnboundPart(d.textPartList, partKey, itemID, outIdx, text, terminal)
	}
	if part == nil {
		part = &responsesTextPart{partKey: partKey, outIdx: -1, hash: sha256.New()}
		d.textPartList = append(d.textPartList, part)
	} else if !delta {
		if !part.matchesPrefix(text) {
			return chunks
		}
		text = text[part.bytes:]
	}
	if outIdx >= 0 && (!terminal || part.outIdx < 0) {
		part.outIdx = outIdx
		d.textParts[indexKey] = part
	}
	if itemID != "" {
		part.itemID = itemID
		d.textParts[idKey] = part
	}
	if !terminal && part.itemID != "" && part.outIdx >= 0 {
		d.linkItemIndex(part.itemID, part.outIdx)
	}
	if anonymous {
		d.anonymousText[partKey] = part
	}
	if text == "" {
		return chunks
	}
	_, _ = part.hash.Write([]byte(text))
	part.bytes += len(text)
	return append(chunks, NeutralChunk{Kind: NeutralChunkText, Text: text})
}
