package session

import (
	"encoding/base64"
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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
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
	fields, valid := model.ReadProtoFieldsWithStatus(raw)
	var ids []string
	for _, field := range fields {
		if field.Number != 1 {
			continue
		}
		if field.WireType != model.WireLengthDelim {
			valid = false
			continue
		}
		entry, ok := model.ReadProtoFieldsWithStatus(field.Bytes)
		valid = valid && ok
		idField := model.FindProtoField(entry, 1, model.WireLengthDelim)
		if idField == nil {
			valid = false
			continue
		}
		if id := strings.TrimSpace(string(idField.Bytes)); IsValidSessionID(id) {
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
	readFields := func(raw []byte) []model.ProtoField {
		fields, ok := model.ReadProtoFieldsWithStatus(raw)
		valid = valid && ok
		return fields
	}
	for _, field := range readFields(raw) {
		if field.WireType != model.WireLengthDelim {
			if field.Number == 1 {
				valid = false
			}
			continue
		}
		entryFields, entryValid := model.ReadProtoFieldsWithStatus(field.Bytes)
		idField := model.FindProtoField(entryFields, 1, model.WireLengthDelim)
		summaryField := model.FindProtoField(entryFields, 2, model.WireLengthDelim)
		if field.Number != 1 && (idField == nil || summaryField == nil) {
			continue
		}
		valid = valid && entryValid
		if idField == nil || summaryField == nil {
			valid = false
			continue
		}
		id := strings.TrimSpace(string(idField.Bytes))
		if id == "" {
			if field.Number == 1 {
				valid = false
			}
			continue
		}

		sumFields := readFields(summaryField.Bytes)
		var item AgyHubSummaryItem
		item.ID = id
		if annotations := model.FindProtoField(sumFields, 15, model.WireLengthDelim); annotations != nil {
			if f := model.FindProtoField(readFields(annotations.Bytes), 1, model.WireLengthDelim); f != nil {
				item.Title = SanitizeUTF8(string(f.Bytes))
			}
		}
		if item.Title == "" {
			if f := model.FindProtoField(sumFields, 1, model.WireLengthDelim); f != nil {
				item.Title = SanitizeUTF8(string(f.Bytes))
			}
		}
		if f := model.FindProtoField(sumFields, 2, model.WireVarint); f != nil {
			item.StepCount = int(f.Varint)
		}
		item.IsSubagent = model.FindProtoField(sumFields, agyHubSubagentField, model.WireVarint) != nil || hasSummaryAgentName(sumFields, readFields)

		item.WorkspacePaths = decodeSummaryWorkspaces(sumFields, readFields)
		if len(item.WorkspacePaths) > 0 {
			item.WorkspacePath = item.WorkspacePaths[0]
		}

		var timestamp int64
		for _, num := range agyHubTimeFields {
			tf := model.FindProtoField(sumFields, num, model.WireLengthDelim)
			if tf == nil || tf.Bytes == nil {
				continue
			}
			if epochMs, _ := ParseProtoTimestamp(tf.Bytes); epochMs > 0 {
				timestamp = epochMs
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
func hasSummaryAgentName(sumFields []model.ProtoField, readFields func([]byte) []model.ProtoField) bool {
	f17 := model.FindProtoField(sumFields, 17, model.WireLengthDelim)
	if f17 == nil || len(f17.Bytes) == 0 {
		return false
	}
	f4 := model.FindProtoField(readFields(f17.Bytes), 4, model.WireLengthDelim)
	if f4 == nil || len(f4.Bytes) == 0 {
		return false
	}
	f1 := model.FindProtoField(readFields(f4.Bytes), 1, model.WireLengthDelim)
	if f1 == nil || len(f1.Bytes) == 0 {
		return false
	}
	name := strings.TrimSpace(SanitizeUTF8(string(f1.Bytes)))
	return name != "" && !strings.EqualFold(name, "coordinator")
}

func decodeSummaryWorkspaces(sumFields []model.ProtoField, readFields func([]byte) []model.ProtoField) []string {
	var workspaces []string
	for _, sf := range sumFields {
		if sf.WireType != model.WireLengthDelim || sf.Bytes == nil {
			continue
		}
		switch sf.Number {
		case 9:
			for _, sub := range readFields(sf.Bytes) {
				if sub.WireType != model.WireLengthDelim || (sub.Number != 1 && sub.Number != 2) {
					continue
				}
				if uri := strings.TrimSpace(string(sub.Bytes)); isValidWorkspaceURI(uri) {
					workspaces = append(workspaces, SanitizeWorkspacePath(uri))
				}
			}
		case 17:
			for _, f17 := range readFields(sf.Bytes) {
				if f17.WireType != model.WireLengthDelim || f17.Bytes == nil {
					continue
				}
				switch f17.Number {
				case 7:
					if uri := strings.TrimSpace(string(f17.Bytes)); isValidWorkspaceURI(uri) {
						workspaces = append(workspaces, SanitizeWorkspacePath(uri))
					}
				case 1:
					for _, sub := range readFields(f17.Bytes) {
						if sub.WireType != model.WireLengthDelim || (sub.Number != 1 && sub.Number != 2) {
							continue
						}
						if uri := strings.TrimSpace(string(sub.Bytes)); isValidWorkspaceURI(uri) {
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
			if sf.WireType != model.WireLengthDelim || sf.Bytes == nil {
				continue
			}
			if sf.Number == 1 || sf.Number == 15 || sf.Number == agyHubSubagentField {
				continue
			}
			text := strings.TrimSpace(string(sf.Bytes))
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

// UniqueNonEmptyPaths 按原顺序去掉空字符串和重复路径。结果可能是空切片。
func UniqueNonEmptyPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

func dedupePaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	return UniqueNonEmptyPaths(paths)
}

func readProtoFields(buffer []byte) []model.ProtoField {
	fields, _ := model.ReadProtoFieldsWithStatus(buffer)
	return fields
}
