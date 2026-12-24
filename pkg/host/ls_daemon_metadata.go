package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const daemonMetadataMaxBytes = 64 << 10

type daemonMetadata struct {
	PID       int    `json:"pid"`
	HTTPPort  int    `json:"httpPort"`
	HTTPSPort int    `json:"httpsPort"`
	CSRFToken string `json:"csrfToken"`
}

func defaultDaemonMetadataDir(hostType model.HostType, appDataDir string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	dirName := strings.TrimSpace(appDataDir)
	if dirName == "" || strings.ContainsAny(dirName, `/\`) || dirName == "." || dirName == ".." {
		switch hostType {
		case model.HostTypeIDE:
			dirName = model.IDEDataDirName
		case model.HostTypeCLI:
			dirName = model.CLIDataDirName
		default:
			dirName = model.AppDataDirName
		}
	}
	return filepath.Join(home, model.GeminiDirName, dirName, "daemon")
}

// lookupDaemonMetadata 从宿主私有 daemon 元数据目录（如 ~/.gemini/antigravity/daemon/hub_<port>.json）
// 按 PID 匹配并校验 listeningPorts，避免读取历史残留文件或跨进程错配令牌。
func lookupDaemonMetadata(daemonDir string, pid int, listeningPorts []int) (token string, preferredPort int, ok bool) {
	if pid <= 0 || len(listeningPorts) == 0 || strings.TrimSpace(daemonDir) == "" {
		return "", 0, false
	}
	dirInfo, err := os.Lstat(daemonDir)
	if err != nil || !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 {
		return "", 0, false
	}
	entries, err := os.ReadDir(daemonDir)
	if err != nil {
		return "", 0, false
	}
	var best daemonMetadata
	var bestMod int64
	found := false
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		fullPath := filepath.Join(daemonDir, entry.Name())
		info, err := os.Lstat(fullPath)
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > daemonMetadataMaxBytes {
			continue
		}
		meta, matchPort, valid := readMatchingDaemonMetadata(fullPath, pid, listeningPorts)
		if !valid {
			continue
		}
		mod := info.ModTime().UnixNano()
		if !found || mod > bestMod {
			best = meta
			bestMod = mod
			preferredPort = matchPort
			found = true
		}
	}
	if !found {
		return "", 0, false
	}
	return best.CSRFToken, preferredPort, true
}

func readMatchingDaemonMetadata(path string, pid int, listeningPorts []int) (daemonMetadata, int, bool) {
	file, err := os.Open(path)
	if err != nil {
		return daemonMetadata{}, 0, false
	}
	defer file.Close()
	raw, exceeded, err := limitio.Read(file, daemonMetadataMaxBytes)
	if err != nil || exceeded {
		return daemonMetadata{}, 0, false
	}
	var meta daemonMetadata
	if json.Unmarshal(raw, &meta) != nil {
		return daemonMetadata{}, 0, false
	}
	meta.CSRFToken = strings.TrimSpace(meta.CSRFToken)
	if meta.PID != pid || meta.CSRFToken == "" {
		return daemonMetadata{}, 0, false
	}
	// 优先采用与当前进程实际监听端口一致的 httpsPort/httpPort，避免误用残留文件。
	for _, port := range []int{meta.HTTPSPort, meta.HTTPPort} {
		if ContainsPort(listeningPorts, port) {
			return meta, port, true
		}
	}
	return daemonMetadata{}, 0, false
}

func prioritizePort(ports []int, preferred int) []int {
	if !ContainsPort(ports, preferred) {
		return ports
	}
	out := make([]int, 0, len(ports))
	out = append(out, preferred)
	for _, p := range ports {
		if p != preferred {
			out = append(out, p)
		}
	}
	return out
}
