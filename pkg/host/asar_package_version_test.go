package host

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// asarHeaderJSON 构造头部 JSON。pad 是顶层忽略字段的填充长度，
// 用来精确控制头部长度模 4 的余数，从而分别覆盖“有/无对齐填充”两种真实布局。
func asarHeaderJSON(pkgSize, pad int) string {
	return fmt.Sprintf(`{"files":{"package.json":{"size":%d,"offset":"0"}},"pad":"%s"}`,
		pkgSize, strings.Repeat(" ", pad))
}

// writeASARFixture 按真实 ASAR 布局写归档，返回头部 JSON 的 4 字节对齐填充长度。
//
// 头部是 Chromium Pickle 嵌套结构：JSON 之后按 4 字节对齐补 NUL，
// [4:8] 记录头部 pickle 总长度，数据段从 8+pickleSize 开始。
// 旧实现用 16+JSON长度 推算，只要头部 JSON 长度不是 4 的倍数就会整体错位。
func writeASARFixture(t *testing.T, path, headerJSON, pkgJSON string) int {
	t.Helper()
	headerLen := uint32(len(headerJSON))
	padding := (4 - headerLen%4) % 4
	pickleSize := headerLen + 8 + padding
	dataStart := 8 + pickleSize

	buf := make([]byte, dataStart+uint32(len(pkgJSON)))
	binary.LittleEndian.PutUint32(buf[0:4], 4)
	binary.LittleEndian.PutUint32(buf[4:8], pickleSize)
	binary.LittleEndian.PutUint32(buf[8:12], headerLen+4+padding)
	binary.LittleEndian.PutUint32(buf[12:16], headerLen)

	copy(buf[16:], headerJSON)
	copy(buf[dataStart:], pkgJSON)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	return int(padding)
}

// TestReadASARPackageVersionAlignment 覆盖头部 JSON 长度对齐与不对齐两种布局。
// 只要其中一种没覆盖，16+JSON长度 这类错位实现就可能重新混进来。
func TestReadASARPackageVersionAlignment(t *testing.T) {
	const version = "2.25.0"
	pkgJSON := fmt.Sprintf(`{"name":"antigravity","version":"%s"}`, version)
	size := len(pkgJSON)

	seen := map[bool]bool{} // padding>0 => true
	for _, pad := range []int{0, 1} {
		path := filepath.Join(t.TempDir(), "resources", "app.asar")
		padding := writeASARFixture(t, path, asarHeaderJSON(size, pad), pkgJSON)
		seen[padding > 0] = true

		if got := readASARPackageVersion(path); got != version {
			t.Fatalf("pad=%d padding=%d: readASARPackageVersion = %q, want %q", pad, padding, got, version)
		}
		// readInstalledAppVersion 从安装根目录经 resources/app.asar 也要取到版本。
		appRoot := filepath.Dir(filepath.Dir(path))
		if got := readInstalledAppVersion(appRoot); got != version {
			t.Fatalf("pad=%d: readInstalledAppVersion(root) = %q, want %q", pad, got, version)
		}
	}
	if !seen[true] || !seen[false] {
		t.Fatalf("夹具未同时覆盖有/无对齐填充: padding>0 覆盖=%v", seen)
	}
}

// TestReadASARPackageVersionRejectsBrokenArchives 保证畸形输入只返回空串、不 panic。
func TestReadASARPackageVersionRejectsBrokenArchives(t *testing.T) {
	dir := t.TempDir()

	header := `{"files":{"index.js":{"size":4,"offset":"0"}}}`
	bad := make([]byte, 16+len(header)+4)
	binary.LittleEndian.PutUint32(bad[0:4], 4)
	binary.LittleEndian.PutUint32(bad[12:16], uint32(len(header)))
	copy(bad[16:], header)
	noPkg := filepath.Join(dir, "no-package", "app.asar")
	if err := os.MkdirAll(filepath.Dir(noPkg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noPkg, bad, 0o644); err != nil {
		t.Fatal(err)
	}

	truncated := filepath.Join(dir, "truncated", "app.asar")
	if err := os.MkdirAll(filepath.Dir(truncated), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(truncated, []byte("asar"), 0o644); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{
		"missing file":    filepath.Join(dir, "absent.asar"),
		"truncated":       truncated,
		"no package.json": noPkg,
	} {
		t.Run(name, func(t *testing.T) {
			if got := readASARPackageVersion(path); got != "" {
				t.Fatalf("readASARPackageVersion = %q, want empty", got)
			}
		})
	}
}
