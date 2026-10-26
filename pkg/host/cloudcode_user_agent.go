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

// Keep process scans off the per-HTTP-request path.
const cloudCodeUserAgentTTL = time.Minute

type cloudCodeUserAgentCache struct {
	value string
	at    time.Time
	paths map[string]string
}

// CloudCodeUserAgent returns a UA based on the local official host, without
// checking remote releases, probing accounts, or changing/launching any host.
// App and CLI versions take precedence (running App/CLI first, then installed);
// if neither can be read, use the fixed 2.26.0 fallback. IDE is not used as a UA source.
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
	if version := cloudCodeRunningHostVersion(processes, model.HostTypeApp); version != "" {
		return cloudCodeHostUserAgent(version, model.HostTypeApp)
	}
	if version := cloudCodeInstalledHostVersion(installed, model.HostTypeApp); version != "" {
		return cloudCodeHostUserAgent(version, model.HostTypeApp)
	}
	if version := cloudCodeRunningHostVersion(processes, model.HostTypeCLI); version != "" {
		return cloudCodeHostUserAgent(version, model.HostTypeCLI)
	}
	if version := cloudCodeInstalledHostVersion(installed, model.HostTypeCLI); version != "" {
		return cloudCodeHostUserAgent(version, model.HostTypeCLI)
	}
	return network.FallbackCloudCodeUserAgent()
}

func cloudCodeRunningHostVersion(processes []ProcessSnapshot, hostType model.HostType) string {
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
			if hostType == model.HostTypeCLI {
				exe := commandExecutable(raw)
				if exe == "" {
					exe = process.Executable
				}
				exe = strings.Trim(strings.TrimSpace(exe), `"`)
				if !filepath.IsAbs(exe) {
					if lp, err := exec.LookPath(exe); err == nil {
						exe = lp
					}
				}
				if info, err := os.Stat(exe); err == nil && !info.IsDir() {
					if version := readCliVersion(exe); version != "" {
						return version
					}
				}
				continue
			}
			if version := readInstalledAppVersion(root); version != "" {
				return version
			}
		}
	}
	return ""
}

func cloudCodeInstalledHostVersion(installed []cloudCodeHostPath, hostType model.HostType) string {
	for _, candidate := range installed {
		if candidate.hostType != hostType {
			continue
		}
		if hostType == model.HostTypeCLI {
			if info, err := os.Stat(candidate.path); err == nil && !info.IsDir() {
				if version := readCliVersion(candidate.path); version != "" {
					return version
				}
			}
			continue
		}
		if version := cloudCodeInstalledAppVersion(candidate.path); version != "" {
			return version
		}
	}
	return ""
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

// These are the same App and CLI installation locations used by detector.go. Keep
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
		filepath.Join(os.Getenv("ProgramFiles"), "Antigravity/Antigravity.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Antigravity/Antigravity.exe"),
	)
	add(model.HostTypeCLI,
		"/opt/homebrew/bin/agy",
		"/usr/local/bin/agy",
		filepath.Join(home, ".local/bin/agy"),
		filepath.Join(home, ".gemini/antigravity/bin/agy"),
		filepath.Join(home, ".cargo/bin/agy"),
		filepath.Join(home, "bin/agy"),
		filepath.Join(home, "go/bin/agy"),
		filepath.Join(os.Getenv("USERPROFILE"), "bin/agy.exe"),
		filepath.Join(home, "bin/agy.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "agy/bin/agy.exe"),
		filepath.Join(home, ".gemini/antigravity/bin/agy.exe"),
		filepath.Join(home, ".gemini/bin/agy.exe"),
	)
	if path, err := exec.LookPath("agy"); err == nil {
		paths = append(paths, cloudCodeHostPath{hostType: model.HostTypeCLI, path: path})
	}
	if path, err := exec.LookPath("agy.exe"); err == nil {
		paths = append(paths, cloudCodeHostPath{hostType: model.HostTypeCLI, path: path})
	}
	return paths
}
