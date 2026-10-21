package host

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

var cloudCodeUrlRegex = regexp.MustCompile(`(?:^|\s)CLOUD_CODE_URL=([^\s]+)`)

// EnvManager 环境变量管理器
type EnvManager struct{}

func NewEnvManager() *EnvManager {
	return &EnvManager{}
}

// GetCloudCodeURL 根据代理端口生成标准 CLOUD_CODE_URL
func (e *EnvManager) GetCloudCodeURL(port int) string {
	if port <= 0 {
		return "https://daily-cloudcode-pa.googleapis.com"
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// BuildProcessEnv 为子进程构建注入环境变量切片
func (e *EnvManager) BuildProcessEnv(baseEnv []string, proxyPort int) []string {
	cloudCodeVal := fmt.Sprintf("CLOUD_CODE_URL=http://127.0.0.1:%d", proxyPort)
	if baseEnv == nil {
		baseEnv = os.Environ()
	}

	result := make([]string, 0, len(baseEnv)+1)
	found := false
	for _, env := range baseEnv {
		if strings.HasPrefix(env, "CLOUD_CODE_URL=") {
			result = append(result, cloudCodeVal)
			found = true
		} else {
			result = append(result, env)
		}
	}
	if !found {
		result = append(result, cloudCodeVal)
	}
	return result
}

// BuildExportSnippet 生成供用户复制到终端 Shell 的环境变量导出脚本
func (e *EnvManager) BuildExportSnippet(proxyPort int) string {
	url := e.GetCloudCodeURL(proxyPort)
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("$env:CLOUD_CODE_URL=\"%s\"", url)
	}
	return fmt.Sprintf("export CLOUD_CODE_URL=\"%s\"", url)
}

// InspectRunningProcessEnv 探测运行中宿主进程中实际生效的 CLOUD_CODE_URL
func (e *EnvManager) InspectRunningProcessEnv(ctx context.Context, pid int) (string, error) {
	if pid <= 0 {
		return "", fmt.Errorf("invalid pid: %d", pid)
	}

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.CommandContext(ctx, "ps", "-ww", "-E", "-p", fmt.Sprintf("%d", pid), "-o", "command=")
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		match := cloudCodeUrlRegex.FindStringSubmatch(string(out))
		if len(match) > 1 {
			val := strings.Trim(match[1], `"'`)
			return val, nil
		}
		return "", nil

	case "linux":
		environPath := fmt.Sprintf("/proc/%d/environ", pid)
		data, err := os.ReadFile(environPath)
		if err != nil {
			return "", err
		}
		// /proc/<pid>/environ 条目以 null 字节分割
		entries := bytes.Split(data, []byte{0})
		for _, entry := range entries {
			str := string(entry)
			if strings.HasPrefix(str, "CLOUD_CODE_URL=") {
				val := strings.TrimPrefix(str, "CLOUD_CODE_URL=")
				return strings.Trim(val, `"'`), nil
			}
		}
		return "", nil

	default:
		// Windows 或其它平台暂不支持安全无侵入读取外进程环境块
		return "", nil
	}
}
