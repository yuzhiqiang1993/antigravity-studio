package model

import (
	"strings"
	"testing"
)

func TestNormalizeConversationID(t *testing.T) {
	for _, id := range []string{"", " NEW-CHAT ", "conversation", "placeholder", "undefined"} {
		if got, ok := NormalizeConversationID(id); !ok || got != "" {
			t.Errorf("占位符 %q 应解析为空绑定", id)
		}
	}
	for _, id := range []string{"12345678", "abc-123_xyz", strings.Repeat("x", 128)} {
		if got, ok := NormalizeConversationID(" " + id + " "); !ok || got != id {
			t.Errorf("有效 ID %q 丢失", id)
		}
	}
	for _, id := range []string{"1234567", strings.Repeat("x", 129), "../some-session", `a\session`, "parent::child", "bad\x00value"} {
		if got, ok := NormalizeConversationID(id); ok || got != "" {
			t.Errorf("非法 ID %q 不得变成新会话", id)
		}
	}
}
