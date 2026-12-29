package requestctx

import (
	"bytes"
	"iter"
	"regexp"
)

type requestMarkers struct {
	monitoring, image, agent bool
	chat, search, checkpoint bool
}

type requestField struct {
	isID  bool
	value []byte // 从值的首字节到片段末尾，可能包含后续字段。
}

// 只定位 requestId 和 requestType 的值起点，兼容原有的单引号、大小写和截断片段。
// 以冒号为界跳过大段正文，绝不展开历史消息或内联媒体。
func requestFields(data []byte) iter.Seq[requestField] {
	const spaces = " \t\n\r\f"
	return func(yield func(requestField) bool) {
		for rest := data; len(rest) > 0; {
			before, after, ok := bytes.Cut(rest, []byte(":"))
			if !ok {
				return
			}
			rest = after
			key := bytes.TrimRight(before, spaces)
			if len(key) < len(`"requestId"`) || !isQuote(key[len(key)-1]) {
				continue
			}
			key = key[:len(key)-1]
			start := bytes.LastIndexAny(key, `"'`)
			if start < 0 {
				continue
			}
			key = key[start+1:]
			id := bytes.EqualFold(key, []byte("requestId"))
			if !id && !bytes.EqualFold(key, []byte("requestType")) {
				continue
			}

			value := bytes.TrimLeft(after, spaces)
			if len(value) == 0 || !isQuote(value[0]) {
				continue
			}
			if !yield(requestField{isID: id, value: value[1:]}) {
				return
			}
		}
	}
}

func isQuote(b byte) bool { return b == '"' || b == '\'' }

// 仅对 requestId 的值运行锚定正则，不在消息正文中反复搜索。
func matchRequestID(data []byte, pattern *regexp.Regexp) [][]byte {
	for field := range requestFields(data) {
		if !field.isID {
			continue
		}
		if match := pattern.FindSubmatch(field.value); match != nil {
			return match
		}
	}
	return nil
}

func scanRequestMarkers(data []byte) requestMarkers {
	var m requestMarkers
	for field := range requestFields(data) {
		value := field.value
		end := bytes.IndexAny(value, `/"'`)
		if end < 0 {
			continue
		}
		kind := value[:end]
		switch {
		case bytes.EqualFold(kind, []byte("agent_monitoring")):
			m.monitoring = true
		case bytes.EqualFold(kind, []byte("image_gen")):
			m.image = true
		case bytes.EqualFold(kind, []byte("checkpoint")):
			m.checkpoint = true
		case bytes.EqualFold(kind, []byte("search")):
			m.search = true
		case field.isID && value[end] == '/' && bytes.EqualFold(kind, []byte("agent")):
			m.agent = true
		case field.isID && value[end] == '/' && bytes.EqualFold(kind, []byte("chat")):
			m.chat = true
		}
	}
	return m
}
