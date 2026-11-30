package host

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// credentialInstallBases returns product layout bases, not general discovery hints
// (in particular, a PATH lookup is not evidence for releasing credentials).
func credentialInstallBases(host model.HostType) []string {
	if runtime.GOOS == "linux" {
		switch host {
		case model.HostTypeApp:
			return []string{"/opt/antigravity", "/usr/share/antigravity"}
		case model.HostTypeIDE:
			return []string{"/opt/antigravity-ide", "/usr/share/antigravity-ide"}
		case model.HostTypeExtension:
			return []string{
				"/usr/share/code",
				"/usr/share/code-insiders",
				"/opt/Visual Studio Code",
				"/opt/visual studio code",
				"/snap/code/current/usr/share/code",
				"/snap/code-insiders/current/usr/share/code-insiders",
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || (runtime.GOOS != "darwin" && runtime.GOOS != "windows") {
		return nil
	}
	roots := hostInstallationCandidates(runtime.GOOS, home, host, os.Getenv, nil)
	var bases []string
	for _, root := range roots {
		if host == model.HostTypeExtension {
			if runtime.GOOS == "darwin" {
				bases = append(bases, filepath.Join(filepath.Dir(root), "Visual Studio Code - Insiders.app", "Contents"))
			} else {
				insiders := root + " Insiders"
				bases = append(bases, insiders, filepath.Join(insiders, "_"))
			}
		}
		if runtime.GOOS == "darwin" {
			bases = append(bases, filepath.Join(root, "Contents"))
		} else {
			bases = append(bases, root, filepath.Join(root, "_"))
		}
	}
	return bases
}

func credentialMainHost(s ProcessSnapshot, configured map[model.HostType]string) (model.HostType, uint8) {
	if !filepath.IsAbs(s.executablePath) || s.executableUnverified || isStudioProcess(processExecutable(s)) || hasCommandFlag(s.CommandLine, "--type") || isLanguageServerProcess(s) {
		return "", 0
	}
	owner, _ := installedMainHost(s)
	if owner != "" && owner != model.HostTypeCLI {
		matched := false
		for _, base := range credentialInstallBases(owner) {
			if runtime.GOOS == "darwin" {
				base = filepath.Join(base, "MacOS")
			}
			if sameControlPath(filepath.Dir(s.executablePath), base) {
				matched = true
				break
			}
		}
		if !matched {
			owner = ""
		}
	}
	return configuredHostOwner(s.executablePath, owner, configured)
}

func credentialServerDir(dir string, host model.HostType, configured string) bool {
	bases := credentialInstallBases(host)
	if configured != "" {
		base := filepath.Dir(configured)
		switch runtime.GOOS {
		case "darwin":
			if filepath.Base(base) == "MacOS" && filepath.Base(filepath.Dir(base)) == "Contents" {
				bases = append(bases, filepath.Dir(base))
			}
		case "windows":
			base = executableInstallRoot(configured)
			bases = append(bases, base, filepath.Join(base, "_"))
		default:
			bases = append(bases, base)
		}
	}
	resources := "resources"
	if runtime.GOOS == "darwin" {
		resources = "Resources"
	}
	for _, base := range bases {
		if sameControlPath(dir, filepath.Join(base, resources, "bin")) || (host == model.HostTypeIDE &&
			(sameControlPath(dir, filepath.Join(base, resources, "app", "extensions", "antigravity", "bin")) || sameControlPath(dir, filepath.Join(base, "extensions", "antigravity", "bin")))) {
			return true
		}
	}
	return false
}

func credentialExtensionDir(dir string) bool {
	home, err := os.UserHomeDir()
	ext := filepath.Dir(dir)
	if err != nil || !filepath.IsAbs(home) || !sameControlPath(dir, filepath.Join(ext, "bin")) || !antigravityExtensionDirPattern.MatchString(strings.ToLower(filepath.Base(ext))) {
		return false
	}
	parent := filepath.Dir(ext)
	return sameControlPath(parent, filepath.Join(home, ".vscode", "extensions")) || sameControlPath(parent, filepath.Join(home, ".vscode-insiders", "extensions"))
}

func credentialProcessOwner(s ProcessSnapshot, configured map[model.HostType]string) model.HostType {
	if !isLanguageServerProcess(s) {
		owner, possible := credentialMainHost(s, configured)
		if possible == ancestryHostBit(owner) {
			return owner
		}
		return ""
	}
	if !filepath.IsAbs(s.executablePath) || s.executableUnverified || isStudioProcess(processExecutable(s)) || hasCommandFlag(s.CommandLine, "--type") {
		return ""
	}
	dir := filepath.Dir(s.executablePath)
	ide := credentialServerDir(dir, model.HostTypeIDE, configured[model.HostTypeIDE])
	app := credentialServerDir(dir, model.HostTypeApp, configured[model.HostTypeApp])
	extension := credentialExtensionDir(dir)
	cli := trustedDefaultControlPath(s, model.HostTypeCLI)
	configuredOwner, possible := configuredHostOwner(s.executablePath, "", configured)
	if possible != ancestryHostBit(configuredOwner) {
		return ""
	}
	ide = ide || configuredOwner == model.HostTypeIDE
	app = app || configuredOwner == model.HostTypeApp
	extension = extension || configuredOwner == model.HostTypeExtension
	cli = cli || configuredOwner == model.HostTypeCLI
	if (!cli && !ide && !app && !extension) || (cli && (ide || app || extension)) {
		return ""
	}
	name := filepath.Base(s.executablePath)
	isAgy := sameControlPath(name, "agy") || sameControlPath(name, "agy.exe")
	owner, known := languageServerOwner(s, isAgy, ide, app, extension)
	if !known {
		return ""
	}
	return owner
}

func (t *PortHostTracker) credentialPortClient(pid int, snapshots []ProcessSnapshot, configured map[model.HostType]string) string {
	byPID, duplicates := portProcessIndex(snapshots)
	sender := byPID[pid]
	// Never use an ownership hint from another classification of this snapshot.
	sender.ancestryOwner, sender.ancestryConflict = "", false
	var owner model.HostType
	var observed uint8
	var proof []ProcessSnapshot
	var prev ProcessSnapshot
	hasPrev := false
	seen := make(map[int]bool)
	for pid > 1 {
		s, ok := byPID[pid]
		if !ok {
			break
		}
		if duplicates[pid] || seen[pid] {
			return ""
		}
		if owner != "" && hasPrev && !prev.startTimeUnverified && !s.startTimeUnverified && invalidParentStart(prev, s) {
			// 上层已退出父进程的 PID 被较新进程复用，说明已越过真实祖先边界，不再继续向上追溯。
			break
		}
		seen[pid] = true
		if owner == "" {
			if s.startTime == 0 || s.startTimeUnverified || s.executablePath == "" || s.executableUnverified || strings.TrimSpace(s.CommandLine) == "" || s.PPID < 0 {
				return ""
			}
			if len(proof) >= 64 || (hasPrev && invalidParentStart(prev, s)) {
				return ""
			}
			proof = append(proof, s)
		}
		if pid == sender.PID {
			owner = credentialProcessOwner(sender, configured)
		} else {
			// Above the proof boundary ancestors can veto, but need not be readable
			// or alive for the sender's independently established identity to hold.
			main, possible := credentialMainHost(s, configured)
			observed |= possible
			if possible != ancestryHostBit(main) {
				return ""
			}
			if owner == "" && main != "" && main != model.HostTypeCLI {
				sender.ancestryOwner = main
				owner = credentialProcessOwner(sender, configured)
			}
		}
		prev, hasPrev = s, true
		pid = s.PPID
	}
	if owner == "" || observed&^ancestryHostBit(owner) != 0 || !t.validateProcessChain(proof) {
		return ""
	}
	return hostTypeLabel(owner)
}
