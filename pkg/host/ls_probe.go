package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	lsUserStatusPath = "/exa.language_server_pb.LanguageServerService/GetUserStatus"
	lsRequestBody    = `{"metadata":{"ideName":"antigravity","extensionName":"antigravity","locale":"en"}}`
	lsMaxResponse    = 4 * 1024 * 1024
	lsProbeTimeout   = 3 * time.Second
)

var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$`)

// 成功端口与宿主及进程命令行绑定，PID 复用不能跨宿主借用旧端口。
type lsPortIdentity struct {
	PID            int
	HostType       model.HostType
	CommandLine    string
	executablePath string
	ancestryOwner  model.HostType
	ancestryKey    string
	startTime      uint64
	cacheUnsafe    bool
}

type lsCachedPort struct {
	Port      int
	Timestamp time.Time
}

var lsPortCache sync.Map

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
	identity  lsPortIdentity
	findPorts func(context.Context, int) ([]int, error)
}

// 兼容旧调用方；需要生命周期取消/错误传播的调用方应使用 Context 入口。
func probeLanguageServerEmail(hostType string) *string {
	return probeLanguageServerEmailFromSnapshot(hostType, nil)
}

func probeLanguageServerEmailFromSnapshot(hostType string, snapshots []ProcessSnapshot) *string {
	email, err := probeLanguageServerEmailFromSnapshotContext(context.Background(), hostType, snapshots)
	logProbeError("host account probe failed", err)
	return email
}

func probeLanguageServerEmailFromSnapshotContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) (*string, error) {
	ctx, cancel := context.WithTimeout(ctx, lsProbeTimeout)
	defer cancel()
	candidates, discoveryErr := discoverLanguageServerCandidatesContext(ctx, hostType, snapshots)
	return probeLanguageServerCandidateEmails(ctx, candidates, discoveryErr, requestLanguageServerUserStatusContext)
}

func probeLanguageServerCandidateEmails(ctx context.Context, candidates []lsCandidate, discoveryErr error, request func(context.Context, lsCandidate, int) (string, error)) (*string, error) {
	failures := []error{discoveryErr}
	for _, c := range candidates {
		var candidateErrors []error
		confirmed := false
		tried := make(map[int]bool, len(c.Ports))
		tryPorts := func(ports []int) (*string, error) {
			for _, port := range ports {
				if tried[port] {
					continue
				}
				tried[port] = true
				if err := ctx.Err(); err != nil {
					return nil, errors.Join(discoveryErr, err)
				}
				email, err := request(ctx, c, port)
				if err != nil {
					candidateErrors = append(candidateErrors, err)
					continue
				}
				confirmed = true
				if !c.identity.cacheUnsafe {
					lsPortCache.Store(c.identity, lsCachedPort{Port: port, Timestamp: time.Now()})
				}
				if email != "" {
					return &email, nil
				}
			}
			return nil, nil
		}
		if email, err := tryPorts(c.Ports); email != nil || err != nil {
			return email, err
		}
		if !confirmed && c.findPorts != nil {
			lsPortCache.Delete(c.identity)
			discovered, err := c.findPorts(ctx, c.PID)
			if err != nil {
				candidateErrors = append(candidateErrors, err)
			}
			if email, reqErr := tryPorts(discovered); email != nil || reqErr != nil {
				return email, reqErr
			}
		}
		if !confirmed {
			failures = append(failures, candidateErrors...)
		}
	}
	return nil, errors.Join(append(failures, ctx.Err())...)
}

func discoverLanguageServerCandidates(hostType string, snapshots []ProcessSnapshot) []lsCandidate {
	ctx, cancel := context.WithTimeout(context.Background(), lsProbeTimeout)
	defer cancel()
	candidates, err := discoverLanguageServerCandidatesContext(ctx, hostType, snapshots)
	logProbeError("host account endpoint discovery failed", err)
	return candidates
}

func discoverLanguageServerCandidatesContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) ([]lsCandidate, error) {
	if snapshots == nil {
		var err error
		snapshots, err = NewProcessProbe().ScanProcesses(ctx)
		if err != nil {
			return nil, err
		}
	}
	return languageServerCandidates(ctx, hostType, snapshots, (&ConnectRPCHandler{}).FindListeningPortsContext)
}

func languageServerCandidates(ctx context.Context, hostType string, snapshots []ProcessSnapshot, findPorts func(context.Context, int) ([]int, error)) ([]lsCandidate, error) {
	now := time.Now()
	lsPortCache.Range(func(key, value any) bool {
		if now.Sub(value.(lsCachedPort).Timestamp) >= EndpointCacheTTL {
			lsPortCache.Delete(key)
		}
		return true
	})
	var result []lsCandidate
	var failures []error
	for _, snapshot := range resolveProcessAncestry(snapshots) {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		if snapshot.PID <= 0 || !matchesLanguageServerHost(model.HostType(hostType), snapshot) {
			continue
		}
		token := extractCommandFlag(snapshot.CommandLine, "--csrf_token")
		if token == "" {
			failures = append(failures, fmt.Errorf("LS user status token unavailable for PID %d", snapshot.PID))
			continue
		}
		owner, _ := languageServerHost(snapshot)
		identity := lsPortIdentity{PID: snapshot.PID, HostType: owner, CommandLine: snapshot.CommandLine, executablePath: snapshot.executablePath, ancestryOwner: snapshot.ancestryOwner, ancestryKey: snapshot.ancestryKey, startTime: snapshot.startTime, cacheUnsafe: snapshot.startTimeUnverified || (snapshot.ancestryOwner != "" && snapshot.ancestryKey == "")}
		// Both cached and command-line ports are hints only. A port can be
		// reassigned while the original process is still alive.
		discovered, err := findPorts(ctx, snapshot.PID)
		if err != nil {
			lsPortCache.Delete(identity)
			failures = append(failures, err)
			continue
		}
		var ports []int
		if cached, ok := lsPortCache.Load(identity); ok && !identity.cacheUnsafe {
			port := cached.(lsCachedPort).Port
			if containsPort(discovered, port) {
				ports = appendUniquePort(ports, port)
			} else {
				lsPortCache.Delete(identity)
			}
		}
		if port, err := strconv.Atoi(extractCommandFlag(snapshot.CommandLine, "--https_server_port")); err == nil && containsPort(discovered, port) {
			ports = appendUniquePort(ports, port)
		}
		for _, port := range discovered {
			ports = appendUniquePort(ports, port)
		}
		if len(ports) > 0 {
			result = append(result, lsCandidate{PID: snapshot.PID, CSRFToken: token, Ports: ports, identity: identity})
		} else {
			failures = append(failures, fmt.Errorf("LS user status port unavailable for PID %d", snapshot.PID))
		}
	}
	return result, errors.Join(failures...)
}

func containsPort(ports []int, port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	for _, existing := range ports {
		if existing == port {
			return true
		}
	}
	return false
}

func appendUniquePort(ports []int, port int) []int {
	for _, existing := range ports {
		if existing == port {
			return ports
		}
	}
	return append(ports, port)
}

func matchesHostProcess(hostType, command string) bool {
	return matchesCandidateHost(model.HostType(hostType), command)
}

func requestLanguageServerUserStatus(c lsCandidate, port int) string {
	email, err := requestLanguageServerUserStatusContext(context.Background(), c, port)
	logProbeError("host account request failed", err)
	return email
}

// 先试本地自签 https，再试 http；两次尝试共享调用方的取消与期限。
func requestLanguageServerUserStatusContext(parent context.Context, c lsCandidate, port int) (string, error) {
	ctx, cancel := context.WithTimeout(parent, lsProbeTimeout)
	defer cancel()
	client := &http.Client{
		Timeout: lsProbeTimeout,
		Transport: &http.Transport{
			Proxy:           nil,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // 仅本地环回
			DialContext:     (&net.Dialer{Timeout: lsProbeTimeout}).DialContext,
		},
	}
	defer client.CloseIdleConnections()
	return requestLanguageServerUserStatusWithClient(ctx, c, port, client)
}

func requestLanguageServerUserStatusWithClient(ctx context.Context, c lsCandidate, port int, client *http.Client) (string, error) {
	var failures []error
	for _, scheme := range []string{"https", "http"} {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		url := fmt.Sprintf("%s://127.0.0.1:%d%s", scheme, port, lsUserStatusPath)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader([]byte(lsRequestBody)))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-Codeium-Csrf-Token", c.CSRFToken)
		resp, err := client.Do(req)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, lsMaxResponse+1))
		resp.Body.Close()
		switch {
		case readErr != nil:
			failures = append(failures, fmt.Errorf("read LS user status: %w", readErr))
		case len(body) > lsMaxResponse:
			failures = append(failures, fmt.Errorf("LS user status exceeds response limit"))
		case resp.StatusCode < 200 || resp.StatusCode > 299:
			failures = append(failures, fmt.Errorf("LS user status HTTP %d", resp.StatusCode))
		default:
			email, err := parseLanguageServerUserStatusChecked(body)
			if err == nil {
				return email, nil
			}
			failures = append(failures, err)
		}
	}
	return "", errors.Join(append(failures, ctx.Err())...)
}

func parseLanguageServerUserStatus(body []byte) string {
	email, _ := parseLanguageServerUserStatusChecked(body)
	return email
}

func parseLanguageServerUserStatusChecked(body []byte) (string, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return "", fmt.Errorf("invalid LS user status JSON: %w", err)
	}
	status, _ := root["userStatus"].(map[string]any)
	if status == nil {
		status, _ = root["user_status"].(map[string]any)
	}
	if status == nil {
		return "", fmt.Errorf("LS response has no user status object")
	}
	value, exists := status["email"]
	if !exists {
		return "", nil
	}
	email, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("invalid LS user status email type")
	}
	email = strings.TrimSpace(email)
	if email != "" && !emailPattern.MatchString(email) {
		return "", fmt.Errorf("invalid LS user status email")
	}
	return email, nil
}
