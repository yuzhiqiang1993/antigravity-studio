package model

import "strings"

// FirstNonEmpty 返回第一个非空字符串。只含空白的字符串仍然算作有值。
func FirstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// FirstNonEmptyTrimmed 返回第一个去掉首尾空白后仍非空的字符串。
func FirstNonEmptyTrimmed(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// StringOrEmpty 保留已提供的字符串，缺失字段按空串读取。
func StringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
