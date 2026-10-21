package host

import "testing"

// TestExtractSemver 覆盖 CLI 版本输出的常见形态。
//
// 该解析是「禁止硬编码宿主版本」的唯一取值路径，解析失败必须返回空串
// （前端据此隐藏版本徽章），不能回退到任何固定版本号。
func TestExtractSemver(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"agy version 1.3.3\n", "1.3.3"},
		{"1.7.0\n", "1.7.0"},
		{"v2.23", "2.23"},
		{"Antigravity CLI 2.0.1 (build 2026.10.18)", "2.0.1"},
		{"no version here", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := extractSemver(tc.input); got != tc.want {
			t.Errorf("extractSemver(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

// TestReadCliVersionEmptyPath 空路径不得触发进程探测。
func TestReadCliVersionEmptyPath(t *testing.T) {
	if got := readCliVersion("   "); got != "" {
		t.Errorf("readCliVersion(blank) = %q, want empty", got)
	}
}
