package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// language_server 运行态账号探针。
//
// App / CLI 不像 IDE 那样把账号写入 state.vscdb，而是由常驻的 language_server
// 持有会话。这里通过进程命令行拿到 csrf_token 与监听端口，再调用其
// GetUserStatus 接口读取当前登录邮箱。该路径与 Kotlin RuntimeAccountProbe 一致。

const (
	lsUserStatusPath = "/exa.language_server_pb.LanguageServerService/GetUserStatus"
	lsRequestBody    = `{"metadata":{"ideName":"antigravity","extensionName":"antigravity","locale":"en"}}`
	lsMaxResponse    = 4 * 1024 * 1024
	lsProbeTimeout   = 3 * time.Second
)

var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$`)

// lsPortCache 缓存 PID -> 成功握手的端口，避免每次心跳重复解析监听端口。
var lsPortCache sync.Map

// clearLanguageServerPortCache 在切号前丢弃旧进程/端口握手缓存。
func clearLanguageServerPortCache() {
	lsPortCache.Range(func(key, _ any) bool {
		lsPortCache.Delete(key)
		return true
	})
}

type lsCandidate struct {
	PID       int
	CSRFToken string
	Ports     []int
}

// probeLanguageServerEmail 按 App / CLI 的进程特征发现 language_server，
// 并读取其当前登录账号邮箱。找不到进程或响应无效时返回 nil。
func probeLanguageServerEmail(hostType string) *string {
	return probeLanguageServerEmailFromSnapshot(hostType, nil)
}

// probeLanguageServerEmailFromSnapshot 复用调用方已有的进程表快照，
// 避免在同一次宿主探测里重复执行 ps（单次实测约 33ms）。
func probeLanguageServerEmailFromSnapshot(hostType string, snapshots []ProcessSnapshot) *string {
	candidates := discoverLanguageServerCandidates(hostType, snapshots)
	for _, c := range candidates {
		for _, port := range c.Ports {
			if email := requestLanguageServerUserStatus(c, port); email != "" {
				lsPortCache.Store(c.PID, port)
				return &email
			}
		}
	}
	return nil
}

// discoverLanguageServerCandidates 扫描进程表，按宿主特征筛选 language_server。
// snapshots 非空时直接复用，不再单独执行 ps。
func discoverLanguageServerCandidates(hostType string, snapshots []ProcessSnapshot) []lsCandidate {
	if snapshots == nil {
		snapshots = scanProcessesForLanguageServer()
	}

	var result []lsCandidate
	for _, snapshot := range snapshots {
		pid := snapshot.PID
		command := snapshot.CommandLine
		if pid <= 0 || command == "" {
			continue
		}
		// 二进制名可能是 language_server / language_server_macos_arm / language_server_windows_x64 等
		if !strings.Contains(command, "language_server") {
			continue
		}
		if !matchesHostProcess(hostType, command) {
			continue
		}

		token := extractCommandFlag(command, "--csrf_token")
		if token == "" {
			continue
		}

		var ports []int
		if p := extractCommandFlag(command, "--https_server_port"); p != "" {
			if port, err := strconv.Atoi(p); err == nil && port > 0 && port <= 65535 {
				ports = append(ports, port)
			}
		}
		if len(ports) == 0 {
			if cached, ok := lsPortCache.Load(pid); ok {
				ports = append(ports, cached.(int))
			}
		}
		// 追加 lsof 实测的监听端口（命令行的 --https_server_port 可能是 0）
		for _, p := range listeningPortsForPID(pid) {
			dup := false
			for _, existing := range ports {
				if existing == p {
					dup = true
					break
				}
			}
			if !dup {
				ports = append(ports, p)
			}
		}
		if len(ports) == 0 {
			continue
		}

		result = append(result, lsCandidate{PID: pid, CSRFToken: token, Ports: ports})
	}
	return result
}

// scanProcessesForLanguageServer 在无可用快照时独立扫描一次进程表。
func scanProcessesForLanguageServer() []ProcessSnapshot {
	out, err := exec.Command("ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil
	}

	var snapshots []ProcessSnapshot
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			continue
		}
		snapshots = append(snapshots, ProcessSnapshot{PID: pid, CommandLine: strings.Join(fields[1:], " ")})
	}
	return snapshots
}

// matchesHostProcess 依据进程命令行判定 language_server 属于哪类宿主。
func matchesHostProcess(hostType, command string) bool {
	lower := strings.ToLower(command)
	if strings.Contains(lower, "antigravity-studio") {
		return false
	}

	appDataDir := extractCommandFlag(command, "--app_data_dir")
	isIDE := strings.Contains(lower, "antigravity ide") ||
		strings.Contains(lower, "antigravity-ide") ||
		strings.Contains(lower, "antigravity_ide") ||
		appDataDir == "antigravity-ide" ||
		extractCommandFlag(command, "--subclient_type") == "ide"

	switch hostType {
	case "app", "cli":
		// App 与 CLI 共用同一个 language_server（--app_data_dir antigravity），
		// 明确排除 IDE 与 Studio 自身，避免串号。
		return !isIDE
	case "ide":
		return isIDE
	}
	return false
}

// extractCommandFlag 从命令行中提取 --flag value 或 --flag=value 形式的值。
func extractCommandFlag(command, flag string) string {
	idx := strings.Index(command, flag)
	if idx < 0 {
		return ""
	}
	rest := command[idx+len(flag):]
	rest = strings.TrimLeft(rest, "=")
	if rest == "" {
		return ""
	}
	if rest[0] == ' ' || rest[0] == '\t' {
		rest = strings.TrimLeft(rest, " \t")
	}
	end := strings.IndexAny(rest, " \t\n")
	if end < 0 {
		return rest
	}
	return rest[:end]
}

// listeningPortsForPID 列出进程正在监听的 TCP 端口。
func listeningPortsForPID(pid int) []int {
	switch runtime.GOOS {
	case "darwin", "linux":
		out, err := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-a", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			return nil
		}
		var ports []int
		for _, line := range strings.Split(string(out), "\n") {
			// lsof 行形如：language_ 2907 ... TCP 127.0.0.1:50749 (LISTEN)
			// 端口在 "127.0.0.1:" 之后、空格之前。
			colon := strings.LastIndex(line, ":")
			if colon < 0 {
				continue
			}
			rest := line[colon+1:]
			end := strings.IndexAny(rest, " \t")
			if end >= 0 {
				rest = rest[:end]
			}
			portStr := strings.TrimSpace(rest)
			if p, err := strconv.Atoi(portStr); err == nil && p > 0 && p <= 65535 {
				ports = append(ports, p)
			}
		}
		return ports
	default:
		return nil
	}
}

// requestLanguageServerUserStatus 调用 language_server 的 GetUserStatus 读取登录邮箱。
// 先试 https（本地自签证书），失败再回退 http。
func requestLanguageServerUserStatus(c lsCandidate, port int) string {
	ctx, cancel := context.WithTimeout(context.Background(), lsProbeTimeout)
	defer cancel()

	client := &http.Client{
		Timeout: lsProbeTimeout,
		Transport: &http.Transport{
			Proxy: nil,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, // 本地回环自签证书
			},
			DialContext: (&net.Dialer{Timeout: lsProbeTimeout}).DialContext,
		},
	}
	defer client.CloseIdleConnections()

	for _, scheme := range []string{"https", "http"} {
		url := fmt.Sprintf("%s://127.0.0.1:%d%s", scheme, port, lsUserStatusPath)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader([]byte(lsRequestBody)))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-Codeium-Csrf-Token", c.CSRFToken)

		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, lsMaxResponse+1))
		resp.Body.Close()
		if readErr != nil || len(body) > lsMaxResponse || resp.StatusCode < 200 || resp.StatusCode > 299 {
			continue
		}
		if email := parseLanguageServerUserStatus(body); email != "" {
			return email
		}
	}
	return ""
}

// parseLanguageServerUserStatus 解析 GetUserStatus 响应中的用户邮箱。
func parseLanguageServerUserStatus(body []byte) string {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}
	status, _ := root["userStatus"].(map[string]any)
	if status == nil {
		status, _ = root["user_status"].(map[string]any)
	}
	if status == nil {
		return ""
	}
	email, _ := status["email"].(string)
	email = strings.TrimSpace(email)
	if email == "" || !emailPattern.MatchString(email) {
		return ""
	}
	return email
}
