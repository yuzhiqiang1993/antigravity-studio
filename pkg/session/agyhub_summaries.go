package session

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// AgyHubSummaryItem App 端 `agyhub_summaries_proto.pb` 索引中的单条会话摘要。
//
// 该索引由 Antigravity App 官方维护，是标题、步数、工作区与子代理标记的权威真源。
type AgyHubSummaryItem struct {
	ID              string
	Title           string
	StepCount       int
	WorkspacePath   string
	WorkspacePaths  []string
	TimestampMillis int64
	IsSubagent      bool
}

const (
	// agyHubMaxFileBytes 超大文件安全阈值。
	agyHubMaxFileBytes = 30 * 1024 * 1024
	// agyHubSubagentField 官方真源：只要存在 Field 23（无论 0/1）即视为子代理/子轨迹。
	agyHubSubagentField = 23
)

var (
	workspaceURIRegex    = regexp.MustCompile(`(?:file|vscode-remote|ssh)://[^\x00-\x1F\x7F]+`)
	annotationTitleRegex = regexp.MustCompile(`title:\s*"((?:\\.|[^"\\])*)"`)
	agyHubTimeFields     = []int{3, 10, 7}
)

// ReadAnnotationTitle 读取根目录 annotations/<id>.pbtxt 中的会话标题与文件修改时间。
func ReadAnnotationTitle(rootDir, sessionID string) (string, int64) {
	if strings.TrimSpace(rootDir) == "" || !IsValidSessionID(sessionID) {
		return "", 0
	}
	path := filepath.Join(rootDir, "annotations", sessionID+".pbtxt")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 1<<20 {
		return "", 0
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return "", 0
	}
	title := ParseAnnotationTitle(string(raw))
	if title == "" {
		return "", 0
	}
	return title, info.ModTime().UnixMilli()
}

// ParseAnnotationTitle 提取 pbtxt 注解中的 title 字段并还原转义。
func ParseAnnotationTitle(raw string) string {
	match := annotationTitleRegex.FindStringSubmatch(raw)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(unescapeAnnotationString(match[1]))
}

func unescapeAnnotationString(raw string) string {
	if !strings.ContainsRune(raw, '\\') {
		return SanitizeUTF8(raw)
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			i++
			switch raw[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"', '\\', '\'':
				b.WriteByte(raw[i])
			default:
				b.WriteByte('\\')
				b.WriteByte(raw[i])
			}
			continue
		}
		b.WriteByte(raw[i])
	}
	return SanitizeUTF8(b.String())
}

// DecodeAgyHubSummaries 解析 App 端会话汇总索引；无法读取时保留已解析的条目。
func DecodeAgyHubSummaries(file string) map[string]AgyHubSummaryItem {
	result, _ := DecodeAgyHubSummariesWithStatus(file)
	return result
}

type agyHubSummaryCacheEntry struct {
	mtimeNano int64
	size      int64
	items     map[string]AgyHubSummaryItem
}

var (
	agyHubCacheMu sync.Mutex
	agyHubCache   = make(map[string]agyHubSummaryCacheEntry)
)

func cloneAgyHubSummaries(src map[string]AgyHubSummaryItem) map[string]AgyHubSummaryItem {
	out := make(map[string]AgyHubSummaryItem, len(src))
	for k, v := range src {
		v.WorkspacePaths = slices.Clone(v.WorkspacePaths)
		out[k] = v
	}
	return out
}

// DecodeAgyHubSummariesWithStatus 区分不存在的索引和读取或解析失败。
func DecodeAgyHubSummariesWithStatus(file string) (map[string]AgyHubSummaryItem, error) {
	result := make(map[string]AgyHubSummaryItem)
	if strings.TrimSpace(file) == "" {
		return result, fmt.Errorf("empty summary path")
	}
	fi, err := os.Stat(file)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > agyHubMaxFileBytes {
		return result, fmt.Errorf("invalid or oversized App summary")
	}
	mtimeNano := fi.ModTime().UnixNano()
	fileSize := fi.Size()

	agyHubCacheMu.Lock()
	if cached, ok := agyHubCache[file]; ok && cached.mtimeNano == mtimeNano && cached.size == fileSize {
		cloned := cloneAgyHubSummaries(cached.items)
		agyHubCacheMu.Unlock()
		return cloned, nil
	}
	agyHubCacheMu.Unlock()

	f, err := os.Open(file)
	if err != nil {
		return result, err
	}
	defer f.Close()
	fi, err = f.Stat()
	if err != nil {
		return result, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > agyHubMaxFileBytes {
		return result, fmt.Errorf("invalid or oversized App summary")
	}
	raw, err := io.ReadAll(io.LimitReader(f, agyHubMaxFileBytes+1))
	if err != nil {
		return result, err
	}
	if len(raw) > agyHubMaxFileBytes {
		return result, fmt.Errorf("oversized App summary")
	}
	decoded, decErr := decodeAgyHubSummaries(raw, fi.ModTime().UnixMilli())
	if decErr == nil {
		agyHubCacheMu.Lock()
		if _, exists := agyHubCache[file]; !exists && len(agyHubCache) >= 16 {
			clear(agyHubCache)
		}
		agyHubCache[file] = agyHubSummaryCacheEntry{
			mtimeNano: fi.ModTime().UnixNano(),
			size:      fi.Size(),
			items:     cloneAgyHubSummaries(decoded),
		}
		agyHubCacheMu.Unlock()
	}
	return decoded, decErr
}

// DecodeTrajectorySummaryIDs uses the same top-level map entries as the host's
// trajectory summary rewriter, without treating UUIDs in other fields as IDs.
func DecodeTrajectorySummaryIDs(encoded string) ([]string, error) {
	cleaned := strings.Trim(strings.TrimSpace(encoded), "\"")
	cleaned = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, cleaned)
	if cleaned == "" {
		return nil, fmt.Errorf("empty trajectory summary")
	}
	var raw []byte
	var err error
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		raw, err = encoding.DecodeString(cleaned)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	fields, valid := readProtoFieldsWithStatus(raw)
	var ids []string
	for _, field := range fields {
		if field.number != 1 {
			continue
		}
		if field.wire != 2 {
			valid = false
			continue
		}
		entry, ok := readProtoFieldsWithStatus(field.bytes)
		valid = valid && ok
		idField := findProtoField(entry, 1, 2)
		if idField == nil {
			valid = false
			continue
		}
		if id := strings.TrimSpace(string(idField.bytes)); IsValidSessionID(id) {
			ids = append(ids, id)
		}
	}
	if !valid {
		return ids, fmt.Errorf("invalid trajectory summary protobuf")
	}
	return ids, nil
}

func decodeAgyHubSummaries(raw []byte, fallbackMtime int64) (map[string]AgyHubSummaryItem, error) {
	result := make(map[string]AgyHubSummaryItem)
	valid := true
	readFields := func(raw []byte) []protoField {
		fields, ok := readProtoFieldsWithStatus(raw)
		valid = valid && ok
		return fields
	}
	for _, field := range readFields(raw) {
		if field.wire != 2 {
			if field.number == 1 {
				valid = false
			}
			continue
		}
		entryFields, entryValid := readProtoFieldsWithStatus(field.bytes)
		idField := findProtoField(entryFields, 1, 2)
		summaryField := findProtoField(entryFields, 2, 2)
		if field.number != 1 && (idField == nil || summaryField == nil) {
			continue
		}
		valid = valid && entryValid
		if idField == nil || summaryField == nil {
			valid = false
			continue
		}
		id := strings.TrimSpace(string(idField.bytes))
		if id == "" {
			if field.number == 1 {
				valid = false
			}
			continue
		}

		sumFields := readFields(summaryField.bytes)
		var item AgyHubSummaryItem
		item.ID = id
		if annotations := findProtoField(sumFields, 15, 2); annotations != nil {
			if f := findProtoField(readFields(annotations.bytes), 1, 2); f != nil {
				item.Title = SanitizeUTF8(string(f.bytes))
			}
		}
		if item.Title == "" {
			if f := findProtoField(sumFields, 1, 2); f != nil {
				item.Title = SanitizeUTF8(string(f.bytes))
			}
		}
		if f := findProtoField(sumFields, 2, 0); f != nil {
			item.StepCount = int(f.varint)
		}
		item.IsSubagent = findProtoField(sumFields, agyHubSubagentField, 0) != nil || hasSummaryAgentName(sumFields, readFields)

		item.WorkspacePaths = decodeSummaryWorkspaces(sumFields, readFields)
		if len(item.WorkspacePaths) > 0 {
			item.WorkspacePath = item.WorkspacePaths[0]
		}

		var timestamp int64
		for _, num := range agyHubTimeFields {
			tf := findProtoField(sumFields, num, 2)
			if tf == nil || tf.bytes == nil {
				continue
			}
			tfFields := readFields(tf.bytes)
			sec := uint64(0)
			nano := uint64(0)
			if f := findProtoField(tfFields, 1, 0); f != nil {
				sec = f.varint
			}
			if f := findProtoField(tfFields, 2, 0); f != nil {
				nano = f.varint
			}
			if sec > 0 {
				timestamp = int64(sec)*1000 + int64(nano/1_000_000)
				break
			}
		}
		if timestamp <= 0 {
			timestamp = fallbackMtime
		}
		item.TimestampMillis = timestamp

		result[id] = item
	}
	if !valid {
		return result, fmt.Errorf("invalid App summary protobuf")
	}
	return result, nil
}

// hasSummaryAgentName 检查 Summary Protobuf 的 .17.4.1（对应 SQLite agent_name 列）。
// run_workflow 派发的子代理不写 Field 23（nesting_depth=0），但会写入非空 agent_name（如 research / self）。
func hasSummaryAgentName(sumFields []protoField, readFields func([]byte) []protoField) bool {
	f17 := findProtoField(sumFields, 17, 2)
	if f17 == nil || len(f17.bytes) == 0 {
		return false
	}
	f4 := findProtoField(readFields(f17.bytes), 4, 2)
	if f4 == nil || len(f4.bytes) == 0 {
		return false
	}
	f1 := findProtoField(readFields(f4.bytes), 1, 2)
	if f1 == nil || len(f1.bytes) == 0 {
		return false
	}
	name := strings.TrimSpace(SanitizeUTF8(string(f1.bytes)))
	return name != "" && !strings.EqualFold(name, "coordinator")
}

func decodeSummaryWorkspaces(sumFields []protoField, readFields func([]byte) []protoField) []string {
	var workspaces []string
	for _, sf := range sumFields {
		if sf.wire != 2 || sf.bytes == nil {
			continue
		}
		switch sf.number {
		case 9:
			for _, sub := range readFields(sf.bytes) {
				if sub.wire != 2 || (sub.number != 1 && sub.number != 2) {
					continue
				}
				if uri := strings.TrimSpace(string(sub.bytes)); isValidWorkspaceURI(uri) {
					workspaces = append(workspaces, SanitizeWorkspacePath(uri))
				}
			}
		case 17:
			for _, f17 := range readFields(sf.bytes) {
				if f17.wire != 2 || f17.bytes == nil {
					continue
				}
				switch f17.number {
				case 7:
					if uri := strings.TrimSpace(string(f17.bytes)); isValidWorkspaceURI(uri) {
						workspaces = append(workspaces, SanitizeWorkspacePath(uri))
					}
				case 1:
					for _, sub := range readFields(f17.bytes) {
						if sub.wire != 2 || (sub.number != 1 && sub.number != 2) {
							continue
						}
						if uri := strings.TrimSpace(string(sub.bytes)); isValidWorkspaceURI(uri) {
							workspaces = append(workspaces, SanitizeWorkspacePath(uri))
						}
					}
				}
			}
		}
	}

	// 兜底：规范字段未命中时，从其它字节字段里正则捞取合规 URI（跳过标题/快照/子代理标记）。
	if len(workspaces) == 0 {
		for _, sf := range sumFields {
			if sf.wire != 2 || sf.bytes == nil {
				continue
			}
			if sf.number == 1 || sf.number == 15 || sf.number == agyHubSubagentField {
				continue
			}
			text := strings.TrimSpace(string(sf.bytes))
			if match := workspaceURIRegex.FindString(text); match != "" {
				workspaces = append(workspaces, SanitizeWorkspacePath(match))
			} else if isValidWorkspaceURI(text) && (strings.HasPrefix(text, "file://") || strings.HasPrefix(text, "/")) {
				workspaces = append(workspaces, SanitizeWorkspacePath(text))
			}
		}
	}

	return dedupePaths(workspaces)
}

// SanitizeUTF8 丢弃非法 UTF-8 字节。
//
// protobuf 与本地文本快照都可能夹带二进制碎片；一旦原样进到 JSON 响应，
// 严格编码器（如 mygo 的 jsontext）会拒绝整个响应，导致前端拿到空列表。
func SanitizeUTF8(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	return strings.ToValidUTF8(value, "")
}

// isValidWorkspaceURI 判定候选字符串是否像真实工作区 URI。
func isValidWorkspaceURI(uri string) bool {
	if uri == "" {
		return false
	}
	for _, r := range uri {
		if r < ' ' || r == 127 {
			return false
		}
	}
	if strings.HasSuffix(uri, ":") {
		return false
	}
	if strings.HasPrefix(uri, "file://") ||
		strings.HasPrefix(uri, "vscode-remote://") ||
		strings.HasPrefix(uri, "ssh://") ||
		strings.HasPrefix(uri, "/") {
		return true
	}
	// Windows 盘符路径：C:/foo 或 C:\foo
	return len(uri) >= 3 && uri[1] == ':' && (uri[2] == '/' || uri[2] == '\\')
}

func dedupePaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// ──────────────────────────────────────────────
// 极简 Protobuf wire-format 读取
// ──────────────────────────────────────────────

type protoField struct {
	number int
	wire   int
	varint uint64
	bytes  []byte
}

func readProtoFields(buffer []byte) []protoField {
	fields, _ := readProtoFieldsWithStatus(buffer)
	return fields
}

func readProtoFieldsWithStatus(buffer []byte) ([]protoField, bool) {
	var fields []protoField
	offset := 0
	for offset < len(buffer) {
		tag, next, ok := readProtoVarint(buffer, offset)
		if !ok || tag>>3 == 0 || tag>>3 > (1<<29)-1 {
			return fields, false
		}
		offset = next
		field := protoField{number: int(tag >> 3), wire: int(tag & 0x7)}
		switch field.wire {
		case 0:
			value, nextOffset, ok := readProtoVarint(buffer, offset)
			if !ok {
				return fields, false
			}
			field.varint = value
			offset = nextOffset
		case 1:
			if offset+8 > len(buffer) {
				return fields, false
			}
			offset += 8
		case 2:
			length, nextOffset, ok := readProtoVarint(buffer, offset)
			if !ok || length > uint64(len(buffer)-nextOffset) {
				return fields, false
			}
			end := nextOffset + int(length)
			field.bytes = buffer[nextOffset:end]
			offset = end
		case 5:
			if offset+4 > len(buffer) {
				return fields, false
			}
			offset += 4
		default:
			return fields, false
		}
		fields = append(fields, field)
	}
	return fields, true
}

func readProtoVarint(buffer []byte, offset int) (uint64, int, bool) {
	if offset < 0 || offset >= len(buffer) {
		return 0, offset, false
	}
	v, n := binary.Uvarint(buffer[offset:])
	if n <= 0 {
		return 0, offset, false
	}
	return v, offset + n, true
}

func findProtoField(fields []protoField, number, wire int) *protoField {
	for i := range fields {
		if fields[i].number == number && fields[i].wire == wire {
			return &fields[i]
		}
	}
	return nil
}
