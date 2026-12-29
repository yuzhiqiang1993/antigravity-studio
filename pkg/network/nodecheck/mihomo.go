package nodecheck

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	supervisorFlag       = "ANTIGRAVITY_NODECHECK_SUPERVISOR"
	maxKernelConfig      = 8 << 20
	maxKernelNodes       = 256
	maxReadyLineBytes    = 4096
	kernelProxyUser      = "nodecheck"
	kernelStartupTimeout = 12 * time.Second
	kernelStopTimeout    = 5 * time.Second
	maxKernelLifetime    = 30 * time.Minute
)

var (
	ErrKernelStartup = errors.New("nodecheck_kernel_startup")
	ErrKernelCleanup = errors.New("nodecheck_kernel_cleanup")
)

type kernelEnvelope struct {
	Kernel string          `json:"kernel"`
	Config json.RawMessage `json:"config"`
	Names  []string        `json:"names"`
}

// StartMihomo uses an independent supervisor and stdin-only configuration.
// Endpoint contains temporary proxy credentials and must stay on the Go side.
func StartMihomo(ctx context.Context, kernel string, nodes []Node) (func() error, error) {
	if ctx.Err() != nil || len(nodes) == 0 || len(nodes) > maxKernelNodes || !ValidKernel(kernel) {
		return nil, ErrKernelStartup
	}
	envelope, credentials, err := buildKernelConfig(kernel, nodes)
	if err != nil {
		return nil, ErrKernelStartup
	}
	self, err := os.Executable()
	if err != nil {
		return nil, ErrKernelStartup
	}
	cmd := exec.Command(self)
	cmd.Env = append(kernelEnvironment(""), supervisorFlag+"=1")
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, ErrKernelStartup
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, ErrKernelStartup
	}
	cmd.Stderr = io.Discard
	configureSupervisor(cmd)
	if err = cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, ErrKernelStartup
	}
	closeRun := monitorSupervisor(ctx, cmd, input)
	startupFailed := func(cause error) (func() error, error) {
		if closeRun() != nil {
			return nil, ErrKernelCleanup
		}
		return nil, cause
	}
	data, _ := json.Marshal(envelope)
	if len(data) > maxKernelConfig {
		return startupFailed(ErrKernelStartup)
	}
	writeDone := make(chan error, 1)
	go func() {
		err := binary.Write(input, binary.BigEndian, uint32(len(data)))
		if err == nil {
			_, err = input.Write(data)
		}
		writeDone <- err
	}()
	timer := time.NewTimer(kernelStartupTimeout)
	defer timer.Stop()
	select {
	case err = <-writeDone:
	case <-ctx.Done():
		err = ctx.Err()
	case <-timer.C:
		err = context.DeadlineExceeded
	}
	if err != nil {
		return startupFailed(err)
	}
	ready := make(chan map[int]int, 1)
	go func() { ready <- readReadyPorts(output, len(nodes)) }()
	select {
	case ports := <-ready:
		if len(ports) != len(nodes) || ctx.Err() != nil {
			return startupFailed(ErrKernelStartup)
		}
		for i := range nodes {
			u := &url.URL{Scheme: "http", Host: net.JoinHostPort(model.LoopbackIPv4, strconv.Itoa(ports[i])), User: url.UserPassword(kernelProxyUser, credentials)}
			nodes[i].Endpoint = u.String()
		}
		return closeRun, nil
	case <-ctx.Done():
		return startupFailed(ctx.Err())
	case <-timer.C:
		return startupFailed(context.DeadlineExceeded)
	}
}

// monitorSupervisor 同步正常退出和取消后的清理，必须等监督进程回收子进程。
func monitorSupervisor(ctx context.Context, cmd *exec.Cmd, input io.Closer) func() error {
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	var once sync.Once
	var closeErr error
	closeRun := func() error {
		once.Do(func() {
			_ = input.Close()
			select {
			case <-done:
				if waitErr != nil {
					closeErr = errors.New("nodecheck_cleanup_failed")
				}
			case <-time.After(kernelStopTimeout):
				// The supervisor owns kernel cleanup. Do not kill it before it can reap the kernel.
				closeErr = errors.New("nodecheck_cleanup_pending")
			}
		})
		return closeErr
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = closeRun()
		case <-done:
		}
	}()
	return closeRun
}

type kernelListener struct {
	Name   string              `json:"name"`
	Type   string              `json:"type"`
	Listen string              `json:"listen"`
	Port   string              `json:"port"`
	Proxy  string              `json:"proxy"`
	Users  []map[string]string `json:"users"`
}

// 即使为零值也要显式关闭所有全局入口、控制端口和持久化能力。
type kernelConfig struct {
	Mode           string           `json:"mode"`
	LogLevel       string           `json:"log-level"`
	AllowLAN       bool             `json:"allow-lan"`
	IPv6           bool             `json:"ipv6"`
	Port           int              `json:"port"`
	Socks          int              `json:"socks-port"`
	Mixed          int              `json:"mixed-port"`
	Redir          int              `json:"redir-port"`
	TProxy         int              `json:"tproxy-port"`
	Controller     string           `json:"external-controller"`
	ControllerTLS  string           `json:"external-controller-tls"`
	ControllerUnix string           `json:"external-controller-unix"`
	ControllerPipe string           `json:"external-controller-pipe"`
	UI             string           `json:"external-ui"`
	GeoAutoUpdate  bool             `json:"geo-auto-update"`
	TUN            map[string]bool  `json:"tun"`
	DNS            map[string]bool  `json:"dns"`
	Profile        map[string]bool  `json:"profile"`
	Proxies        []profileFields  `json:"proxies"`
	Listeners      []kernelListener `json:"listeners"`
	Rules          []string         `json:"rules"`
}

func buildKernelConfig(kernel string, nodes []Node) (kernelEnvelope, string, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return kernelEnvelope{}, "", err
	}
	secret := hex.EncodeToString(random)
	config := kernelConfig{
		Mode: "rule", LogLevel: "info", IPv6: true,
		TUN: map[string]bool{"enable": false}, DNS: map[string]bool{"enable": false},
		Profile: map[string]bool{"store-selected": false, "store-fake-ip": false},
		Proxies: make([]profileFields, len(nodes)), Listeners: make([]kernelListener, len(nodes)), Rules: []string{"MATCH,REJECT"},
	}
	names := make([]string, len(nodes))
	for i, node := range nodes {
		name := fmt.Sprintf("check-%s-%d", secret[:12], i)
		names[i] = name
		proxy := make(profileFields, len(node.Proxy)+1)
		maps.Copy(proxy, node.Proxy)
		proxy["name"] = newTextField(name)
		config.Proxies[i] = proxy
		config.Listeners[i] = kernelListener{
			Name: name, Type: "http", Listen: model.LoopbackIPv4, Port: "0", Proxy: name,
			Users: []map[string]string{{"username": kernelProxyUser, "password": secret}},
		}
	}
	data, err := json.Marshal(config)
	return kernelEnvelope{Kernel: kernel, Config: data, Names: names}, secret, err
}

func readReadyPorts(reader io.Reader, count int) map[int]int {
	ports := make(map[int]int)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1024), maxReadyLineBytes)
	for scanner.Scan() {
		var index, port int
		if _, err := fmt.Sscanf(scanner.Text(), "READY %d %d", &index, &port); err != nil {
			continue
		}
		if index >= 0 && index < count && model.ValidTCPPort(port) {
			ports[index] = port
		}
		if len(ports) == count {
			return ports
		}
	}
	return ports
}

func setEnvEntry(env []string, key, value string) []string {
	prefix := key + "="
	for i, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func kernelEnvironment(dir string) []string {
	var env []string
	for _, key := range []string{"PATH", "SystemRoot", "WINDIR", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "TMPDIR", "TEMP", "TMP"} {
		if value := os.Getenv(key); value != "" {
			env = setEnvEntry(env, key, value)
		}
	}
	if dir != "" {
		for _, key := range []string{"HOME", "USERPROFILE", "TMPDIR", "TMP", "TEMP", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
			env = setEnvEntry(env, key, dir)
		}
	}
	return env
}

// RunSupervisor is called before desktop initialization in the self-exec helper.
// Its stdin stays open for the whole run. Parent death closes the pipe.
func RunSupervisor() bool {
	if os.Getenv(supervisorFlag) != "1" {
		return false
	}
	var size uint32
	if binary.Read(os.Stdin, binary.BigEndian, &size) != nil || size == 0 || size > maxKernelConfig {
		return true
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(os.Stdin, payload); err != nil {
		return true
	}
	var envelope kernelEnvelope
	if json.Unmarshal(payload, &envelope) != nil || len(envelope.Names) == 0 || len(envelope.Names) > maxKernelNodes || !ValidKernel(envelope.Kernel) {
		return true
	}
	if superviseKernel(envelope) != nil {
		os.Exit(3)
	}
	return true
}

func superviseKernel(envelope kernelEnvelope) (runErr error) {
	dir, err := os.MkdirTemp("", "studio-nodecheck-")
	if err != nil {
		return nil
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			runErr = errors.New("nodecheck_cleanup_failed")
		}
	}()
	if os.Chmod(dir, 0700) != nil {
		return nil
	}
	cmd := exec.Command(envelope.Kernel, "-d", dir, "-f", "-")
	cmd.Dir = dir
	cmd.Env = kernelEnvironment(dir)
	cmd.Stdin = strings.NewReader(string(envelope.Config))
	output := &kernelReadyWriter{names: envelope.Names, out: os.Stdout}
	cmd.Stdout, cmd.Stderr = output, output
	release, err := prepareKernelProcess(cmd)
	if err != nil {
		return nil
	}
	defer release()
	if cmd.Start() != nil {
		return nil
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	parentClosed := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(parentClosed) }()
	select {
	case <-exited:
		return nil
	case <-parentClosed:
	case <-time.After(maxKernelLifetime):
	}
	stopKernelProcess(cmd)
	<-exited
	return nil
}

// Only expected listener readiness is emitted. All other core output is discarded.
type kernelReadyWriter struct {
	mu       sync.Mutex
	names    []string
	out      io.Writer
	line     []byte
	overflow bool
}

func (w *kernelReadyWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, b := range data {
		if b == '\n' {
			if !w.overflow {
				w.readyLine(string(w.line))
			}
			w.line = w.line[:0]
			w.overflow = false
		} else if len(w.line) < maxReadyLineBytes && !w.overflow {
			w.line = append(w.line, b)
		} else {
			w.overflow = true
		}
	}
	return len(data), nil
}

func (w *kernelReadyWriter) readyLine(line string) {
	for i, name := range w.names {
		marker := "HTTP[" + name + "] proxy listening at: "
		start := strings.Index(line, marker)
		if start < 0 {
			continue
		}
		value := strings.Trim(strings.TrimSpace(line[start+len(marker):]), "\"'")
		host, rawPort, err := net.SplitHostPort(value)
		port, numberErr := strconv.Atoi(rawPort)
		if err == nil && numberErr == nil && host == model.LoopbackIPv4 && model.ValidTCPPort(port) {
			_, _ = fmt.Fprintf(w.out, "READY %d %d\n", i, port)
		}
	}
}
