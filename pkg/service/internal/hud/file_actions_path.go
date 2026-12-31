package hud

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func resolveLocalFilePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" || len(p) > fileActionMaxPathBytes || strings.ContainsAny(p, "\x00\r\n") {
		return "", errors.New("invalid path")
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		parsed, err := parseLocalFileURI(p)
		if err != nil {
			return "", err
		}
		p = parsed
	} else {
		p = expandHomePrefix(p)
	}
	p = stripPathLineSuffixIfNeeded(p)
	cleaned := filepath.Clean(p)
	if !filepath.IsAbs(cleaned) {
		return "", errors.New("path is not absolute")
	}
	return cleaned, nil
}

func parseLocalFileURI(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", errors.New("remote file URI is not allowed")
	}
	decoded := u.Path
	if unescaped, err := url.PathUnescape(u.RawPath); err == nil && u.RawPath != "" {
		decoded = unescaped
	}
	if decoded == "" {
		return "", errors.New("empty file URI path")
	}
	if runtime.GOOS == "windows" && len(decoded) >= 3 && decoded[0] == '/' && decoded[2] == ':' {
		decoded = decoded[1:]
	}
	return filepath.FromSlash(decoded), nil
}

func expandHomePrefix(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

func stripPathLineSuffixIfNeeded(p string) string {
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if idx := strings.LastIndexByte(p, '#'); idx > 0 {
		candidate := p[:idx]
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if candidate, ok := trimColonLineNumber(p); ok {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return p
}

func trimColonLineNumber(p string) (string, bool) {
	trimmed := p
	stripped := false
	for range 2 {
		idx := strings.LastIndexByte(trimmed, ':')
		if idx <= 1 {
			break
		}
		tail := trimmed[idx+1:]
		if tail == "" || !allDigits(tail) {
			break
		}
		trimmed = trimmed[:idx]
		stripped = true
	}
	return trimmed, stripped
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func isBlockedOpenExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".app", ".action", ".workflow", ".command", ".tool", ".terminal", ".webloc", ".inetloc", ".url",
		".sh", ".zsh", ".bash", ".csh", ".fish", ".ksh",
		".scpt", ".applescript", ".scptd", ".osa",
		".pkg", ".mpkg", ".dmg", ".iso", ".prefpane", ".plugin",
		".exe", ".msi", ".msp", ".bat", ".cmd", ".com",
		".ps1", ".psm1", ".psd1", ".vbs", ".vbe", ".js", ".jse", ".wsf", ".wsh", ".hta",
		".scr", ".pif", ".cpl", ".msc", ".lnk", ".reg",
		".jar", ".jnlp", ".run", ".appimage", ".desktop", ".deb", ".rpm":
		return true
	}
	return false
}

func isBlockedOpenTarget(target string, info os.FileInfo) bool {
	if isBlockedOpenExt(filepath.Ext(target)) {
		return true
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err == nil && resolved != "" && resolved != target {
		if isBlockedOpenExt(filepath.Ext(resolved)) {
			return true
		}
		if resolvedInfo, statErr := os.Stat(resolved); statErr == nil {
			info = resolvedInfo
			target = resolved
		}
	}
	if runtime.GOOS != "windows" && info != nil && !info.IsDir() && filepath.Ext(target) == "" && info.Mode().Perm()&0o111 != 0 {
		return true
	}
	return false
}

func isSensitiveCopyContentTarget(target string) bool {
	check := func(p string) bool {
		clean := filepath.ToSlash(filepath.Clean(p))
		lower := strings.ToLower(clean)
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			homeSlash := strings.ToLower(filepath.ToSlash(filepath.Clean(home)))
			for _, sub := range []string{"/.ssh/", "/.aws/", "/.gnupg/", "/.kube/"} {
				if strings.HasPrefix(lower, homeSlash+sub) || lower == strings.TrimSuffix(homeSlash+sub, "/") {
					return true
				}
			}
		}
		base := strings.ToLower(filepath.Base(clean))
		switch base {
		case "control.json", "accounts.v1.json", "sync-secrets.enc", "password-book.v1.enc":
			return true
		}
		return false
	}
	if check(target) {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil && resolved != "" && resolved != target {
		return check(resolved)
	}
	return false
}

func isInspectableTextFile(target string, size int64) bool {
	if size < 0 || size > fileActionMaxTextCopyBytes {
		return false
	}
	if isLikelyTextExtension(filepath.Ext(target)) {
		return true
	}
	if size == 0 {
		return true
	}
	f, err := os.Open(target)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, min(int64(4096), size))
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return false
		}
	}
	return true
}

func isLikelyTextExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".txt", ".md", ".markdown", ".json", ".jsonc", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx",
		".py", ".rb", ".go", ".rs", ".java", ".kt", ".swift", ".c", ".cpp", ".h", ".hpp", ".cs",
		".html", ".htm", ".css", ".scss", ".less", ".xml", ".svg", ".yaml", ".yml", ".toml", ".ini",
		".cfg", ".conf", ".env", ".sh", ".bash", ".zsh", ".fish", ".sql", ".csv", ".tsv", ".log",
		".gitignore", ".dockerfile", ".makefile", ".tex", ".srt", ".vtt", ".ass", ".lrc":
		return true
	default:
		return false
	}
}

func formatFileActionSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	val := float64(bytes) / 1024
	idx := 0
	for val >= 1024 && idx < len(units)-1 {
		val /= 1024
		idx++
	}
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, units[idx])
	}
	if val >= 10 {
		return fmt.Sprintf("%.1f %s", val, units[idx])
	}
	return fmt.Sprintf("%.2f %s", val, units[idx])
}

func sameLocalPath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func copyLocalTargetSafely(src, dst string, srcInfo os.FileInfo) error {
	if !srcInfo.IsDir() {
		return copySingleFile(src, dst, srcInfo.Mode().Perm())
	}
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absSrc, absDst)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("cannot copy directory into itself")
	}
	copied := 0
	return filepath.WalkDir(absSrc, func(current string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		relPath, err := filepath.Rel(absSrc, current)
		if err != nil {
			return err
		}
		if depth := strings.Count(relPath, string(filepath.Separator)); depth > fileActionMaxCopyDepth {
			return errors.New("directory depth limit exceeded")
		}
		copied++
		if copied > fileActionMaxCopyEntries {
			return errors.New("directory entry limit exceeded")
		}
		targetPath := filepath.Join(absDst, relPath)
		if d.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		return copySingleFile(current, targetPath, fi.Mode().Perm())
	})
}

func copySingleFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	mode := perm & 0o666
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

func cloneOpenApp(app *fileActionOpenApp) *fileActionOpenApp {
	if app == nil {
		return nil
	}
	cp := *app
	return &cp
}

func platformFileManagerLabel(lang string) string {
	switch runtime.GOOS {
	case "darwin":
		return "Finder"
	case "windows":
		return msgFileExplorer.Text(lang)
	default:
		return msgFileManager.Text(lang)
	}
}
