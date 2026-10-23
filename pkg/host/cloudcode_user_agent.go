package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// Keep process scans off the per-HTTP-request path. readCliVersion separately
// caches both successful and failed CLI invocations for ten minutes.
const cloudCodeUserAgentTTL = time.Minute

type cloudCodeUserAgentCache struct {
	value string
	at    time.Time
	paths map[string]string
}

// CloudCodeUserAgent returns a UA based on the local official host, without
// checking remote releases, probing accounts, or changing/launching any host.
// Running App/IDE versions take precedence over installed App/IDE/CLI versions.
// Results (including failures) are cached for a minute; custom path changes are
// observed on the next call. It is safe to pass this method as a request provider.
func (m *HostManager) CloudCodeUserAgent() string {
	m.cloudCodeUAMu.Lock()
	defer m.cloudCodeUAMu.Unlock()

	m.customPathsMu.RLock()
	paths := make(map[string]string, len(m.customPaths))
	for key, value := range m.customPaths {
		paths[key] = value
	}
	m.customPathsMu.RUnlock()

	cached := m.cloudCodeUACache
	if cached.value != "" && time.Since(cached.at) < cloudCodeUserAgentTTL && customPathsEqual(cached.paths, paths) {
		return cached.value
	}

	// Do not call DetectAll: it also probes account state and remote versions.
	var processes []ProcessSnapshot
	if scan, err := m.scanHosts(); err == nil {
		processes = scan.processes
	}
	ua := cloudCodeUserAgentForHosts(processes, cloudCodeInstalledHostPaths(paths))
	m.cloudCodeUACache = cloudCodeUserAgentCache{value: ua, at: time.Now(), paths: paths}
	return ua
}

type cloudCodeHostPath struct {
	hostType model.HostType
	path     string
}

func cloudCodeUserAgentForHosts(processes []ProcessSnapshot, installed []cloudCodeHostPath) string {
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE} {
		for _, process := range processes {
			if process.PID <= 0 {
				continue
			}
			// Resolve the running binary's installation, not a different copy at
			// the default/custom location. macOS command lines can contain spaces.
			for _, raw := range []string{process.Executable, process.CommandLine} {
				root := cloudCodeAppRoot(raw)
				name := filepath.Base(process.Executable)
				if strings.HasSuffix(strings.ToLower(root), ".app") {
					name = filepath.Base(root)
				}
				// Classify the product name, not arbitrary parent directories
				// (e.g. a path containing "Code" would otherwise look like VS Code).
				if detected, ok := ClassifyHost(ProcessSnapshot{Executable: name, CommandLine: name}); !ok || detected != hostType {
					continue
				}
				if version := readInstalledAppVersion(root); version != "" {
					return cloudCodeHostUserAgent(version, hostType)
				}
			}
		}
	}

	for _, candidate := range installed {
		var version string
		if candidate.hostType == model.HostTypeCLI {
			if info, err := os.Stat(candidate.path); err == nil && !info.IsDir() {
				version = readCliVersion(candidate.path)
			}
		} else {
			version = cloudCodeInstalledAppVersion(candidate.path)
		}
		if version != "" {
			return cloudCodeHostUserAgent(version, candidate.hostType)
		}
	}
	return network.CloudCodeUserAgent("", "")
}

func cloudCodeHostUserAgent(version string, hostType model.HostType) string {
	subclient := ""
	if hostType == model.HostTypeApp {
		subclient = "hub"
	}
	return network.CloudCodeUserAgent(version, subclient)
}

func cloudCodeInstalledAppVersion(path string) string {
	if version := readInstalledAppVersion(path); version != "" {
		return version
	}
	// Custom paths may point to the executable instead of its install root.
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return readInstalledAppVersion(cloudCodeAppRoot(path))
	}
	return ""
}

func cloudCodeAppRoot(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, `"`)
	if i := strings.Index(strings.ToLower(raw), ".app/"); i >= 0 {
		root := raw[:i+4]
		if filepath.IsAbs(root) {
			return root
		}
	}
	if info, err := os.Stat(raw); err == nil && !info.IsDir() && filepath.IsAbs(raw) {
		return filepath.Dir(raw)
	}
	// Non-bundle installs store resources beside the executable. Only take
	// the first command argument, preserving a quoted Windows executable path.
	if i := strings.IndexByte(raw, '"'); i >= 0 {
		raw = raw[:i]
	} else if fields := strings.Fields(raw); len(fields) > 0 {
		raw = fields[0]
	}
	if !filepath.IsAbs(raw) {
		return ""
	}
	return filepath.Dir(raw)
}

// These are the same local installation locations used by detector.go. Keep
// this lookup read-only rather than invoking the full integration-state probe.
func cloudCodeInstalledHostPaths(custom map[string]string) []cloudCodeHostPath {
	home, _ := os.UserHomeDir()
	var paths []cloudCodeHostPath
	add := func(hostType model.HostType, candidates ...string) {
		if path := strings.TrimSpace(custom[string(hostType)]); path != "" {
			candidates = append([]string{path}, candidates...)
		}
		for _, path := range candidates {
			paths = append(paths, cloudCodeHostPath{hostType: hostType, path: path})
		}
	}
	add(model.HostTypeApp,
		"/Applications/Antigravity.app",
		filepath.Join(home, "Applications/Antigravity.app"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Antigravity/Antigravity.exe"),
	)
	add(model.HostTypeIDE,
		"/Applications/Antigravity IDE.app",
		filepath.Join(home, "Applications/Antigravity IDE.app"),
		"/Applications/Antigravity-IDE.app",
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs/Antigravity IDE/Antigravity IDE.exe"),
	)
	add(model.HostTypeCLI,
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
		filepath.Join(home, ".local/bin/agy"),
		filepath.Join(home, ".cargo/bin/agy"),
		filepath.Join(home, "bin/agy"),
		filepath.Join(home, "go/bin/agy"),
		filepath.Join(os.Getenv("USERPROFILE"), "bin/agy.exe"),
	)
	if path, err := exec.LookPath("agy"); err == nil {
		paths = append(paths, cloudCodeHostPath{hostType: model.HostTypeCLI, path: path})
	}
	return paths
}
