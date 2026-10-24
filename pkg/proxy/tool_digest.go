package proxy

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ExtractToolDigest 从工具名与参数字典中提取语义特征（1:1 对齐 CMP ActivityToolDigestExtractor）
func ExtractToolDigest(toolName string, args map[string]any) model.ActivityToolCall {
	cleanName := strings.TrimSpace(strings.ToLower(toolName))
	tc := model.ActivityToolCall{Name: toolName}
	if len(args) == 0 {
		return tc
	}

	// 工具摘要会写入常规日志（不受开发者模式的原始报文采集开关约束）。
	// 只提取文件名，不记录命令、查询词或自由文本摘要等可能包含凭据的参数。
	var target string
	switch cleanName {

	case "replace_file_content", "write_to_file", "edit_file":
		filePath := firstNonEmptyString(args, "TargetFile", "target_file", "file_path", "path", "file")
		if filePath != "" {
			target = extractFileName(filePath)
		}

	case "view_file", "read_resource", "read_file":
		filePath := firstNonEmptyString(args, "AbsolutePath", "absolute_path", "path", "Uri", "uri", "file", "Path")
		base := extractFileName(filePath)
		start := firstNonEmptyString(args, "StartLine", "start_line")
		end := firstNonEmptyString(args, "EndLine", "end_line")
		if base != "" {
			target = base
			if first, err := strconv.Atoi(start); err == nil && first > 0 {
				if last, err := strconv.Atoi(end); err == nil && last >= first {
					target = fmt.Sprintf("%s (L%d-%d)", base, first, last)
				}
			}
		}
	}

	tc.Target = target
	return tc
}

// ExtractToolDigestFromJSON 从 JSON 字符串解析工具特征
func ExtractToolDigestFromJSON(toolName, jsonStr string) model.ActivityToolCall {
	tc := model.ActivityToolCall{Name: toolName}
	trimmed := strings.TrimSpace(jsonStr)
	if trimmed == "" {
		return tc
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(trimmed), &args); err == nil && len(args) > 0 {
		return ExtractToolDigest(toolName, args)
	}
	return tc
}

func extractFileName(path string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(path, "\\", "/"))
	if trimmed == "" || strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "?#") {
		return ""
	}
	return filepath.Base(trimmed)
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if val, ok := m[k]; ok && val != nil {
			switch v := val.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			case fmt.Stringer:
				s := strings.TrimSpace(v.String())
				if s != "" {
					return s
				}
			}
		}
	}
	return ""
}
