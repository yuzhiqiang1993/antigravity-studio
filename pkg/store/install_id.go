package store

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"sync"
)

var installIDMu sync.Mutex

// LoadOrCreateInstallID 读取或生成纯随机匿名安装实例标识（与账号、邮箱、硬件信息完全无关）。
func LoadOrCreateInstallID(paths *AppDataPaths) string {
	if paths == nil {
		return ""
	}
	filePath := paths.TelemetryIDFile()
	installIDMu.Lock()
	defer installIDMu.Unlock()

	if raw, err := os.ReadFile(filePath); err == nil {
		if cleaned := strings.TrimSpace(string(raw)); len(cleaned) >= 12 && len(cleaned) <= 64 {
			return cleaned
		}
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	id := "st-" + hex.EncodeToString(buf)
	if err := WriteFileAtomically(filePath, []byte(id+"\n"), true); err != nil {
		return ""
	}
	return id
}
