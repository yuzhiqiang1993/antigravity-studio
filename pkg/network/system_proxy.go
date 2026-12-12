package network

import (
	"bytes"
	"context"
	"net"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func detectNativeSystemProxies() []model.NetworkProxyEndpoint {
	switch runtime.GOOS {
	case "darwin":
		return parseMacSystemProxies(runProxyCommand("/usr/sbin/scutil", "--proxy"))
	case "windows":
		return parseWindowsSystemProxies(runProxyCommand("reg", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`))
	case "linux":
		return parseLinuxGSettingsProxies(runProxyCommand("gsettings", "list-recursively", "org.gnome.system.proxy"))
	default:
		return nil
	}
}

func runProxyCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes.TrimSpace(out)))
}

// parseMacSystemProxies 解析 `scutil --proxy`，启用项才作为系统代理候选。
func parseMacSystemProxies(output string) []model.NetworkProxyEndpoint {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	var out []model.NetworkProxyEndpoint
	appendEndpoint := func(enableKey, hostKey, portKey string, protocol model.OutboundProxyProtocol) {
		if values[enableKey] != "1" {
			return
		}
		port, err := strconv.Atoi(values[portKey])
		if err != nil || port < 1 || port > 65535 {
			return
		}
		host := values[hostKey]
		if host != "" {
			out = append(out, model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port})
		}
	}
	appendEndpoint("HTTPEnable", "HTTPProxy", "HTTPPort", model.OutboundProxyProtocolHTTP)
	appendEndpoint("HTTPSEnable", "HTTPSProxy", "HTTPSPort", model.OutboundProxyProtocolHTTP)
	appendEndpoint("SOCKSEnable", "SOCKSProxy", "SOCKSPort", model.OutboundProxyProtocolSOCKS5)
	return dedupeEndpoints(out)
}

// parseWindowsSystemProxies 解析 reg query；支持统一代理、带协议前缀与分协议格式。
func parseWindowsSystemProxies(output string) []model.NetworkProxyEndpoint {
	values := parseWindowsRegValues(output)
	if values["ProxyEnable"] != "0x1" && values["ProxyEnable"] != "1" {
		return nil
	}
	raw := strings.TrimSpace(values["ProxyServer"])
	if raw == "" {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	if !strings.Contains(raw, "=") {
		if endpoint := parseWindowsProxyValue(raw, model.OutboundProxyProtocolHTTP); endpoint != nil {
			out = append(out, *endpoint)
		}
		return out
	}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(key))
		var protocol model.OutboundProxyProtocol
		switch {
		case scheme == "http" || scheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(scheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			// 忽略 ftp 等非 HTTP/SOCKS 代理条目，防止把无关端口当成 HTTP 代理。
			continue
		}
		if endpoint := parseWindowsProxyValue(value, protocol); endpoint != nil {
			out = append(out, *endpoint)
		}
	}
	return dedupeEndpoints(out)
}

func parseWindowsRegValues(output string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 3 {
			values[fields[0]] = strings.Join(fields[2:], " ")
		}
	}
	return values
}

func parseWindowsProxyValue(raw string, defaultProtocol model.OutboundProxyProtocol) *model.NetworkProxyEndpoint {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	protocol := defaultProtocol
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.User != nil {
			return nil
		}
		lowerScheme := strings.ToLower(parsed.Scheme)
		switch {
		case lowerScheme == "http" || lowerScheme == "https":
			protocol = model.OutboundProxyProtocolHTTP
		case strings.HasPrefix(lowerScheme, "socks"):
			protocol = model.OutboundProxyProtocolSOCKS5
		default:
			return nil
		}
		host := strings.TrimSpace(parsed.Hostname())
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || host == "" || port < 1 || port > 65535 {
			return nil
		}
		return &model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port}
	}
	host, portText, err := net.SplitHostPort(trimmed)
	if err != nil {
		return nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || strings.TrimSpace(host) == "" || port < 1 || port > 65535 {
		return nil
	}
	return &model.NetworkProxyEndpoint{Protocol: protocol, Host: strings.TrimSpace(host), Port: port}
}

// parseLinuxGSettingsProxies 解析 `gsettings list-recursively org.gnome.system.proxy`。
// 仅在 mode 为 manual 时提取已配置的 HTTP / HTTPS / SOCKS 代理。
func parseLinuxGSettingsProxies(output string) []model.NetworkProxyEndpoint {
	if strings.TrimSpace(output) == "" {
		return nil
	}
	values := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 3 {
			continue
		}
		key := fields[0] + " " + fields[1]
		val := strings.Trim(strings.Join(fields[2:], " "), "'\"")
		values[key] = strings.TrimSpace(val)
	}
	if values["org.gnome.system.proxy mode"] != "manual" {
		return nil
	}
	var out []model.NetworkProxyEndpoint
	appendEndpoint := func(schema string, protocol model.OutboundProxyProtocol) {
		host := values[schema+" host"]
		port, err := strconv.Atoi(values[schema+" port"])
		if err != nil || host == "" || port < 1 || port > 65535 {
			return
		}
		out = append(out, model.NetworkProxyEndpoint{Protocol: protocol, Host: host, Port: port})
	}
	appendEndpoint("org.gnome.system.proxy.http", model.OutboundProxyProtocolHTTP)
	appendEndpoint("org.gnome.system.proxy.https", model.OutboundProxyProtocolHTTP)
	appendEndpoint("org.gnome.system.proxy.socks", model.OutboundProxyProtocolSOCKS5)
	return dedupeEndpoints(out)
}

// systemProxyCacheTTL 系统代理探测结果的缓存时长。
//
// 全局出站代理在每次请求时选路，若每次都执行 scutil / reg 子进程会显著拖慢请求。
// 系统代理设置变动对长连接影响很小，30s 足够及时。
const systemProxyCacheTTL = 30 * time.Second

type systemProxyDetectCall struct {
	done   chan struct{}
	result []model.NetworkProxyEndpoint
}

var (
	systemProxyCacheMu       sync.Mutex
	systemProxyCache         []model.NetworkProxyEndpoint
	systemProxyCacheTime     time.Time
	systemProxyDetectPending *systemProxyDetectCall
)

// InvalidateSystemProxyCache 立即清空系统代理探测缓存，用于用户切换代理或重试同步前强制重新读取。
func InvalidateSystemProxyCache() {
	systemProxyCacheMu.Lock()
	systemProxyCacheTime = time.Time{}
	systemProxyCacheMu.Unlock()
}

// detectNativeSystemProxiesCached 带 TTL 缓存与在途合并的系统代理探测，不在持锁期间执行外部子进程。
func detectNativeSystemProxiesCached() []model.NetworkProxyEndpoint {
	systemProxyCacheMu.Lock()
	if time.Since(systemProxyCacheTime) < systemProxyCacheTTL {
		cached := systemProxyCache
		systemProxyCacheMu.Unlock()
		return cached
	}
	if call := systemProxyDetectPending; call != nil {
		systemProxyCacheMu.Unlock()
		<-call.done
		return call.result
	}
	call := &systemProxyDetectCall{done: make(chan struct{})}
	systemProxyDetectPending = call
	systemProxyCacheMu.Unlock()

	detected := detectNativeSystemProxies()

	systemProxyCacheMu.Lock()
	systemProxyCache = detected
	systemProxyCacheTime = time.Now()
	call.result = detected
	systemProxyDetectPending = nil
	close(call.done)
	systemProxyCacheMu.Unlock()
	return detected
}
