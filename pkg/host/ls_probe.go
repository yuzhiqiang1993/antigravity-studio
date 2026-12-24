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

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

type languageServerPorts struct {
	mu      sync.Mutex
	entries map[lsPortIdentity]lsCachedPort
}

func (m *HostManager) ClearLanguageServerPortCache() {
	if m == nil {
		return
	}
	m.lsPorts.mu.Lock()
	clear(m.lsPorts.entries)
	m.lsPorts.mu.Unlock()
}

func (p *languageServerPorts) remember(identity lsPortIdentity, port int) {
	if identity.cacheUnsafe {
		return
	}
	p.mu.Lock()
	if p.entries == nil {
		p.entries = make(map[lsPortIdentity]lsCachedPort)
	}
	p.entries[identity] = lsCachedPort{Port: port, Timestamp: time.Now()}
	p.mu.Unlock()
}

func (p *languageServerPorts) forget(identity lsPortIdentity) {
	p.mu.Lock()
	delete(p.entries, identity)
	p.mu.Unlock()
}

// 已缓存端口只能决定尝试顺序，当前进程必须仍在监听。
func (p *languageServerPorts) preferred(identity lsPortIdentity, discovered []int) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	cached, ok := p.entries[identity]
	if !ok || identity.cacheUnsafe {
		return 0
	}
	if !ContainsPort(discovered, cached.Port) {
		delete(p.entries, identity)
		return 0
	}
	return cached.Port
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

func (m *HostManager) probeLanguageServerEmailFromSnapshotContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) (*string, error) {
	info, err := m.probeLanguageServerUserStatusFromSnapshotContext(ctx, hostType, snapshots)
	if err != nil || info == nil || info.Email == "" {
		return nil, err
	}
	email := info.Email
	return &email, nil
}

func (m *HostManager) probeLanguageServerUserStatusFromSnapshotContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) (*lsUserStatusInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, lsProbeTimeout)
	defer cancel()
	candidates, discoveryErr := m.lsPorts.discoverLanguageServerCandidatesContext(ctx, hostType, snapshots)
	return m.lsPorts.probeLanguageServerCandidateUserStatus(ctx, candidates, discoveryErr, m.requestLanguageServerUserStatusInfoContext)
}

func (p *languageServerPorts) probeLanguageServerCandidateUserStatus(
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
				p.remember(c.identity, port)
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
			p.forget(c.identity)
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

func (m *HostManager) clearLanguageServerLocalGeminiAPIKeyContext(ctx context.Context, hostType model.HostType, snapshots []ProcessSnapshot) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, lsProbeTimeout)
	defer cancel()
	candidates, discoveryErr := m.lsPorts.discoverLanguageServerCandidatesContext(ctx, string(hostType), snapshots)
	if len(candidates) == 0 {
		return false, errors.Join(discoveryErr, ctx.Err())
	}
	var clearedAny bool
	var failures []error
	for _, c := range candidates {
		ok, err := clearCandidateLocalGeminiAPIKeyWithClient(ctx, c, m.lsClient)
		if ok {
			clearedAny = true
			continue
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return clearedAny, errors.Join(append(failures, discoveryErr, ctx.Err())...)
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

func (p *languageServerPorts) discoverLanguageServerCandidatesContext(ctx context.Context, hostType string, snapshots []ProcessSnapshot) ([]lsCandidate, error) {
	if snapshots == nil {
		var err error
		snapshots, err = NewProcessProbe().ScanProcesses(ctx)
		if err != nil {
			return nil, err
		}
	}
	return p.languageServerCandidates(ctx, hostType, snapshots, (&ConnectRPCHandler{}).FindListeningPortsContext)
}

func (p *languageServerPorts) languageServerCandidates(ctx context.Context, hostType string, snapshots []ProcessSnapshot, findPorts func(context.Context, int) ([]int, error)) ([]lsCandidate, error) {
	now := time.Now()
	p.mu.Lock()
	for identity, cached := range p.entries {
		if now.Sub(cached.Timestamp) >= EndpointCacheTTL {
			delete(p.entries, identity)
		}
	}
	p.mu.Unlock()
	var result []lsCandidate
	var failures []error
	for _, snapshot := range ResolveProcessAncestry(snapshots) {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(append(failures, err)...)
		}
		if snapshot.PID <= 0 || !matchesLanguageServerHost(model.HostType(hostType), snapshot) {
			continue
		}
		owner, _ := languageServerHost(snapshot)
		identity := lsPortIdentity{PID: snapshot.PID, HostType: owner, CommandLine: snapshot.CommandLine, executablePath: snapshot.executablePath, ancestryOwner: snapshot.ancestryOwner, ancestryKey: snapshot.ancestryKey, startTime: snapshot.startTime, cacheUnsafe: snapshot.startTimeUnverified || (snapshot.ancestryOwner != "" && snapshot.ancestryKey == "")}
		// Both cached and command-line ports are hints only. A port can be
		// reassigned while the original process is still alive.
		discovered, err := findPorts(ctx, snapshot.PID)
		if err != nil {
			p.forget(identity)
			failures = append(failures, err)
			continue
		}
		token := csrfFlag.extract(snapshot.CommandLine)
		daemonPort := 0
		if token == "" {
			daemonDir := defaultDaemonMetadataDir(owner, dataDirFlag.extract(snapshot.CommandLine))
			if tok, prefPort, ok := lookupDaemonMetadata(daemonDir, snapshot.PID, discovered); ok {
				token = tok
				daemonPort = prefPort
			}
		}
		if token == "" {
			failures = append(failures, fmt.Errorf("LS user status token unavailable for PID %d", snapshot.PID))
			continue
		}
		var ports []int
		if port := p.preferred(identity, discovered); port > 0 {
			ports = append(ports, port)
		}
		if daemonPort > 0 && ContainsPort(discovered, daemonPort) {
			ports = appendUniquePort(ports, daemonPort)
		}
		if port, err := strconv.Atoi(httpsPortFlag.extract(snapshot.CommandLine)); err == nil && ContainsPort(discovered, port) {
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

func ContainsPort(ports []int, port int) bool {
	if !model.ValidTCPPort(port) {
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
func (m *HostManager) requestLanguageServerUserStatusInfoContext(parent context.Context, c lsCandidate, port int) (lsUserStatusInfo, error) {
	ctx, cancel := context.WithTimeout(parent, lsProbeTimeout)
	defer cancel()
	return requestLanguageServerUserStatusInfoWithClient(ctx, c, port, m.lsClient)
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

func parseLanguageServerUserStatusInfo(body []byte) (lsUserStatusInfo, error) {
	var root jsonwire.Object
	if err := json.Unmarshal(body, &root); err != nil {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status JSON: %w", err)
	}
	status := root.Object("userStatus")
	if status == nil {
		status = root.Object("user_status")
	}
	if status == nil {
		return lsUserStatusInfo{}, fmt.Errorf("LS response has no user status object")
	}
	usingLocalKey, known := status.Bool("isUsingLocalGeminiApiKey")
	if !known {
		usingLocalKey, _ = status.Bool("is_using_local_gemini_api_key")
	}
	_, exists := status["email"]
	if !exists {
		return lsUserStatusInfo{IsUsingLocalGeminiAPIKey: usingLocalKey}, nil
	}
	email, ok := status.String("email")
	if !ok {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status email type")
	}
	email = strings.TrimSpace(email)
	if email != "" && !emailPattern.MatchString(email) {
		return lsUserStatusInfo{}, fmt.Errorf("invalid LS user status email")
	}
	return lsUserStatusInfo{Email: email, IsUsingLocalGeminiAPIKey: usingLocalKey}, nil
}
