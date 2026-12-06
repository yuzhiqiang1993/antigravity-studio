package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	lsRequestBody  = `{"metadata":{"ideName":"antigravity","extensionName":"antigravity","locale":"en"}}`
	lsMaxResponse  = 4 * 1024 * 1024
	lsProbeTimeout = 3 * time.Second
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

type lsUserStatusInfo struct {
	Email                    string
	IsUsingLocalGeminiAPIKey bool
}

func probeLanguageServerEmailFromSnapshotContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) (*string, error) {
	info, err := probeLanguageServerUserStatusFromSnapshotContext(ctx, hostType, snapshots)
	if err != nil || info == nil || info.Email == "" {
		return nil, err
	}
	email := info.Email
	return &email, nil
}

func probeLanguageServerUserStatusFromSnapshotContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) (*lsUserStatusInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, lsProbeTimeout)
	defer cancel()
	candidates, discoveryErr := discoverLanguageServerCandidatesContext(ctx, hostType, snapshots)
	return probeLanguageServerCandidateUserStatus(ctx, candidates, discoveryErr, requestLanguageServerUserStatusInfoContext)
}

func probeLanguageServerCandidateEmails(ctx context.Context, candidates []lsCandidate, discoveryErr error, request func(context.Context, lsCandidate, int) (string, error)) (*string, error) {
	info, err := probeLanguageServerCandidateUserStatus(ctx, candidates, discoveryErr, func(ctx context.Context, c lsCandidate, port int) (lsUserStatusInfo, error) {
		email, err := request(ctx, c, port)
		return lsUserStatusInfo{Email: email}, err
	})
	if err != nil || info == nil || info.Email == "" {
		return nil, err
	}
	email := info.Email
	return &email, nil
}

func probeLanguageServerCandidateUserStatus(
	ctx context.Context,
	candidates []lsCandidate,
	discoveryErr error,
	request func(context.Context, lsCandidate, int) (lsUserStatusInfo, error),
) (*lsUserStatusInfo, error) {
	failures := []error{discoveryErr}
	var fallbackInfo *lsUserStatusInfo
	for _, c := range candidates {
		var candidateErrors []error
		confirmed := false
		tried := make(map[int]bool, len(c.Ports))
		tryPorts := func(ports []int) (*lsUserStatusInfo, error) {
			for _, port := range ports {
				if tried[port] {
					continue
				}
				tried[port] = true
				if err := ctx.Err(); err != nil {
					return nil, errors.Join(discoveryErr, err)
				}
				info, err := request(ctx, c, port)
				if err != nil {
					candidateErrors = append(candidateErrors, err)
					continue
				}
				confirmed = true
				if !c.identity.cacheUnsafe {
					lsPortCache.Store(c.identity, lsCachedPort{Port: port, Timestamp: time.Now()})
				}
				if info.IsUsingLocalGeminiAPIKey && fallbackInfo == nil {
					cp := info
					fallbackInfo = &cp
				}
				if info.Email != "" {
					cp := info
					return &cp, nil
				}
			}
			return nil, nil
		}
		if info, err := tryPorts(c.Ports); info != nil || err != nil {
			return info, err
		}
		if !confirmed && c.findPorts != nil {
			lsPortCache.Delete(c.identity)
			discovered, err := c.findPorts(ctx, c.PID)
			if err != nil {
				candidateErrors = append(candidateErrors, err)
			}
			if info, reqErr := tryPorts(discovered); info != nil || reqErr != nil {
				return info, reqErr
			}
		}
		if !confirmed {
			failures = append(failures, candidateErrors...)
		}
	}
	if fallbackInfo != nil {
		return fallbackInfo, nil
	}
	return nil, errors.Join(append(failures, ctx.Err())...)
}

func clearLanguageServerLocalGeminiAPIKeyContext(ctx context.Context, hostType model.HostType, snapshots []ProcessSnapshot) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, lsProbeTimeout)
	defer cancel()
	candidates, discoveryErr := discoverLanguageServerCandidatesContext(ctx, string(hostType), snapshots)
	if len(candidates) == 0 {
		return false, discoveryErr
	}
	var clearedAny bool
	var failures []error
	for _, c := range candidates {
		ok, err := clearCandidateLocalGeminiAPIKeyWithClient(ctx, c, sharedLoopbackLSClient)
		if ok {
			clearedAny = true
			continue
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	if clearedAny {
		return true, nil
	}
	return false, errors.Join(append(failures, discoveryErr, ctx.Err())...)
}

func clearCandidateLocalGeminiAPIKeyWithClient(ctx context.Context, c lsCandidate, client *http.Client) (bool, error) {
	payload := []byte(`{"apiKey":""}`)
	var failures []error
	for _, port := range c.Ports {
		for _, scheme := range []string{"https", "http"} {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			statusCode, _, err := DoLanguageServerConnectRPC(
				ctx, client, scheme, port, "SetGeminiApiKey", c.CSRFToken, payload, lsMaxResponse,
			)
			if err == nil && statusCode >= 200 && statusCode < 300 {
				return true, nil
			}
			if err != nil {
				failures = append(failures, err)
			} else {
				failures = append(failures, fmt.Errorf("LS SetGeminiApiKey HTTP %d", statusCode))
			}
		}
	}
	return false, errors.Join(failures...)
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
	return slices.Contains(ports, port)
}

func appendUniquePort(ports []int, port int) []int {
	if slices.Contains(ports, port) {
		return ports
	}
	return append(ports, port)
}

// 先试本地自签 https，再试 http；两次尝试共享调用方的取消与期限，并复用共享环回连接池。
func requestLanguageServerUserStatusInfoContext(parent context.Context, c lsCandidate, port int) (lsUserStatusInfo, error) {
	ctx, cancel := context.WithTimeout(parent, lsProbeTimeout)
	defer cancel()
	return requestLanguageServerUserStatusInfoWithClient(ctx, c, port, sharedLoopbackLSClient)
}

func requestLanguageServerUserStatusContext(parent context.Context, c lsCandidate, port int) (string, error) {
	info, err := requestLanguageServerUserStatusInfoContext(parent, c, port)
	return info.Email, err
}

func requestLanguageServerUserStatusWithClient(ctx context.Context, c lsCandidate, port int, client *http.Client) (string, error) {
	info, err := requestLanguageServerUserStatusInfoWithClient(ctx, c, port, client)
	return info.Email, err
}

func requestLanguageServerUserStatusInfoWithClient(ctx context.Context, c lsCandidate, port int, client *http.Client) (lsUserStatusInfo, error) {
	var failures []error
	for _, scheme := range []string{"https", "http"} {
		if err := ctx.Err(); err != nil {
			return lsUserStatusInfo{}, err
		}
		statusCode, body, err := DoLanguageServerConnectRPC(
			ctx, client, scheme, port, "GetUserStatus", c.CSRFToken, []byte(lsRequestBody), lsMaxResponse,
		)
		if err != nil {
			if errors.Is(err, ErrConnectRPCResponseTooLarge) {
				failures = append(failures, fmt.Errorf("LS user status exceeds response limit"))
			} else if statusCode > 0 {
				failures = append(failures, fmt.Errorf("read LS user status: %w", err))
			} else {
				failures = append(failures, err)
			}
			continue
		}
		if statusCode < 200 || statusCode > 299 {
			failures = append(failures, fmt.Errorf("LS user status HTTP %d", statusCode))
			continue
		}
		info, parseErr := parseLanguageServerUserStatusInfo(body)
		if parseErr == nil {
			return info, nil
		}
		failures = append(failures, parseErr)
	}
	return lsUserStatusInfo{}, errors.Join(append(failures, ctx.Err())...)
}

func parseLanguageServerUserStatusChecked(body []byte) (string, error) {
	info, err := parseLanguageServerUserStatusInfo(body)
	return info.Email, err
}

func parseLanguageServerUserStatusInfo(body []byte) (lsUserStatusInfo, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status JSON: %w", err)
	}
	status, _ := root["userStatus"].(map[string]any)
	if status == nil {
		status, _ = root["user_status"].(map[string]any)
	}
	if status == nil {
		return lsUserStatusInfo{}, fmt.Errorf("LS response has no user status object")
	}
	usingLocalKey := readJSONBoolField(status, "isUsingLocalGeminiApiKey", "is_using_local_gemini_api_key")
	value, exists := status["email"]
	if !exists {
		return lsUserStatusInfo{IsUsingLocalGeminiAPIKey: usingLocalKey}, nil
	}
	email, ok := value.(string)
	if !ok {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status email type")
	}
	email = strings.TrimSpace(email)
	if email != "" && !emailPattern.MatchString(email) {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status email")
	}
	return lsUserStatusInfo{Email: email, IsUsingLocalGeminiAPIKey: usingLocalKey}, nil
}

func readJSONBoolField(obj map[string]any, keys ...string) bool {
	for _, key := range keys {
		if raw, exists := obj[key]; exists {
			if b, ok := raw.(bool); ok {
				return b
			}
		}
	}
	return false
}
