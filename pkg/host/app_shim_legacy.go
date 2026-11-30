package host

import (
	"bytes"
	"context"
	"debug/macho"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	ShimMarkerTag            = "# ANTIGRAVITY_STUDIO_MANAGED_SHIM"
	legacyWindowsShimMarker  = "ANTIGRAVITY_STUDIO_MANAGED_SHIM"
)

// AppHostShimManager 负责识别并单向移除 Antigravity App 的历史 language_server shim。
type AppHostShimManager struct {
	mu sync.Mutex
}

var (
	defaultShimManager *AppHostShimManager
	shimOnce           sync.Once
)

func GetDefaultShimManager() *AppHostShimManager {
	shimOnce.Do(func() {
		defaultShimManager = &AppHostShimManager{}
	})
	return defaultShimManager
}

// InstallLanguageServerShim 保留旧调用契约，但不再安装或自动迁移已退役的 shim。
func (m *AppHostShimManager) InstallLanguageServerShim(proxyPort int) error {
	return fmt.Errorf("language-server shims are retired; explicitly restore the legacy shim before proxy injection")
}

func appLanguageServerRoot(installation hostInstallation) string {
	if runtime.GOOS == "windows" && filepath.Dir(installation.Executable) != installation.Root {
		root := filepath.Dir(installation.Executable)
		bin, original := appLanguageServerPaths(root, "windows")
		for _, file := range []string{bin, original, filepath.Join(filepath.Dir(bin), "language_server.cmd"), filepath.Join(filepath.Dir(bin), "language_server_endpoint.txt")} {
			if _, err := os.Lstat(file); !os.IsNotExist(err) {
				return root
			}
		}
	}
	return installation.Root
}

func appLanguageServerPaths(root, goos string) (string, string) {
	switch goos {
	case "windows":
		binDir := filepath.Join(root, "resources", "bin")
		if _, err := os.Lstat(binDir); os.IsNotExist(err) {
			alt := filepath.Join(root, "_", "resources", "bin")
			if _, err := os.Lstat(alt); err == nil {
				binDir = alt
			}
		}
		return filepath.Join(binDir, "language_server.exe"), filepath.Join(binDir, "language_server.original.exe")
	case "darwin":
		bin := filepath.Join(root, "Contents", "Resources", "bin", "language_server")
		return bin, bin + ".original"
	default:
		bin := filepath.Join(root, "resources", "bin", "language_server")
		return bin, bin + ".original"
	}
}

func readLegacyShimPrefix(path string) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("shim path is not a regular file: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 16384))
}

func isLegacyMacShim(path string) (bool, error) {
	data, err := readLegacyShimPrefix(path)
	if err != nil {
		return false, err
	}
	if !bytes.HasPrefix(data, []byte("#!")) {
		return false, nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == ShimMarkerTag {
			return true, nil
		}
	}
	return false, nil
}

func isLegacyWindowsShim(path string) (bool, error) {
	data, err := readLegacyShimPrefix(path)
	if err != nil {
		return false, err
	}
	utf16Marker := make([]byte, 0, len(legacyWindowsShimMarker)*2)
	for _, w := range utf16.Encode([]rune(legacyWindowsShimMarker)) {
		utf16Marker = append(utf16Marker, byte(w), byte(w>>8))
	}
	return bytes.Contains(data, []byte(legacyWindowsShimMarker)) || bytes.Contains(data, utf16Marker), nil
}

func validOriginalLanguageServer(path string) error {
	marked, err := isLegacyWindowsShim(path)
	if err != nil {
		return err
	}
	if marked {
		return fmt.Errorf("original backup is itself a managed shim")
	}
	file, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("invalid original PE backup: %w", err)
	}
	defer file.Close()
	if file.OptionalHeader == nil || file.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {
		return fmt.Errorf("original backup is not a PE executable")
	}
	return nil
}

func validOriginalMacLanguageServer(path string) error {
	marked, err := isLegacyMacShim(path)
	if err != nil {
		return err
	}
	if marked {
		return fmt.Errorf("original backup is itself a managed shim")
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" && fi.Mode()&0111 == 0 {
		return fmt.Errorf("original Mach-O backup is not executable")
	}
	fat, err := macho.OpenFat(path)
	if err == nil {
		defer fat.Close()
		if len(fat.Arches) == 0 {
			return fmt.Errorf("original Mach-O backup has no architectures")
		}
		for _, arch := range fat.Arches {
			if arch.Type != macho.TypeExec {
				return fmt.Errorf("original Mach-O backup contains a non-executable image")
			}
		}
		return nil
	}
	if !errors.Is(err, macho.ErrNotFat) {
		return fmt.Errorf("invalid original universal Mach-O backup: %w", err)
	}
	file, err := macho.Open(path)
	if err != nil {
		return fmt.Errorf("invalid original Mach-O backup: %w", err)
	}
	defer file.Close()
	if file.Type != macho.TypeExec {
		return fmt.Errorf("original backup is not a Mach-O executable")
	}
	return nil
}

// RestoreLegacyShimContext explicitly migrates a retired Windows/macOS shim to
// its original executable. Call only from authorized injection/restoration, before
// changing ownership receipts. Errors (including cancellation) must keep receipts.
// Detection, installation and ordinary launch must not call this migration.
func (m *AppHostShimManager) RestoreLegacyShimContext(ctx context.Context, custom string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		return nil
	}
	installation, err := resolveHostInstallation(ctx, model.HostTypeApp, custom)
	if err != nil {
		if custom == "" && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	root := appLanguageServerRoot(installation)
	return restoreLegacyShim(ctx, root, runtime.GOOS, func(ctx context.Context) error {
		return ensureLegacyAppStopped(ctx, installation, root, runtime.GOOS, NewProcessProbe().ScanProcesses)
	})
}

func ensureLegacyAppStopped(ctx context.Context, installation hostInstallation, root, goos string, scan func(context.Context) ([]ProcessSnapshot, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	snapshots, err := scan(ctx)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	bin, original := appLanguageServerPaths(root, goos)
	for _, s := range snapshots {
		executable := processExecutable(s)
		// Only this validated migration's exact backup path is accepted here;
		// do not globally whitelist arbitrary language_server.original processes.
		for _, target := range []string{installation.Executable, bin, original} {
			if executable == strings.ToLower(strings.ReplaceAll(target, `\`, "/")) {
				return fmt.Errorf("请先退出 Antigravity App（PID %d），再迁移历史包装器", s.PID)
			}
		}
		if owner, ok := ClassifyHost(s); ok && owner == model.HostTypeApp {
			return fmt.Errorf("请先退出 Antigravity App（PID %d），再迁移历史包装器", s.PID)
		}
	}
	return nil
}

func restoreLegacyShim(ctx context.Context, root, goos string, ensureStopped func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	isShim, validateOriginal := isLegacyWindowsShim, validOriginalLanguageServer
	if goos == "darwin" {
		isShim, validateOriginal = isLegacyMacShim, validOriginalMacLanguageServer
	} else if goos != "windows" {
		return fmt.Errorf("legacy shim migration is unsupported on %s", goos)
	}
	bin, original := appLanguageServerPaths(root, goos)
	residuePaths := []string{original, bin + ".studio-shim-recovery"}
	if goos == "windows" {
		residuePaths = append(residuePaths, filepath.Join(filepath.Dir(bin), "language_server.cmd"), filepath.Join(filepath.Dir(bin), "language_server_endpoint.txt"))
	}
	marked, err := isShim(bin)
	if errors.Is(err, os.ErrNotExist) {
		for _, path := range residuePaths {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("language_server missing with legacy residue present; manual recovery required")
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !marked {
		for _, path := range residuePaths {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("unrecognized legacy residue %q; refusing to overwrite or delete", path)
			}
		}
		if err := validateOriginal(bin); err != nil {
			return err
		}
		return ctx.Err()
	}
	if err := validateOriginal(original); err != nil {
		return fmt.Errorf("历史包装器缺少有效原始备份，请手动恢复或重新安装 App: %w", err)
	}
	var residues []string
	if goos == "windows" {
		var err error
		residues, err = collectWindowsLegacyShimResidues(bin)
		if err != nil {
			return err
		}
	}
	quarantine := bin + ".studio-shim-recovery"
	if _, err := os.Lstat(quarantine); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("shim recovery path already exists or is inaccessible")
	}
	if ensureStopped == nil {
		return fmt.Errorf("legacy shim migration requires an App exit check")
	}
	if err := ensureStopped(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The exit check may take time; do not replace an updater's new executable.
	if marked, err := isShim(bin); err != nil {
		return err
	} else if !marked {
		return fmt.Errorf("shim changed during migration; refusing to replace")
	}
	if err := validateOriginal(original); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(bin, quarantine); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, os.Rename(quarantine, bin))
	}
	if err := os.Rename(original, bin); err != nil {
		return errors.Join(err, os.Rename(quarantine, bin))
	}
	// Original is restored before any known residue is removed. Failures are visible.
	// On cancellation after commit, keep the quarantined shim as recovery evidence.
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, path := range append(residues, quarantine) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func collectWindowsLegacyShimResidues(bin string) ([]string, error) {
	var residues []string
	cmdPath := filepath.Join(filepath.Dir(bin), "language_server.cmd")
	if marked, err := isLegacyWindowsShim(cmdPath); err == nil {
		if !marked {
			return nil, fmt.Errorf("unrecognized legacy CMD wrapper; manual recovery required")
		}
		residues = append(residues, cmdPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	endpointPath := filepath.Join(filepath.Dir(bin), "language_server_endpoint.txt")
	if fi, err := os.Lstat(endpointPath); err == nil {
		if !fi.Mode().IsRegular() || fi.Size() > 256 {
			return nil, fmt.Errorf("unrecognized shim endpoint file")
		}
		data, err := os.ReadFile(endpointPath)
		if err != nil {
			return nil, err
		}
		value := strings.TrimSpace(string(data))
		if !legacyCliPort.MatchString(value) || legacyCliPort.FindString(value) != value {
			return nil, fmt.Errorf("unrecognized shim endpoint; manual recovery required")
		}
		residues = append(residues, endpointPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return residues, nil
}
