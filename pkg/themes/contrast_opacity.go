package themes

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	contrastWallpaperSlots = []string{"home", "chat", "chatColumn", "background"}
	hostColHalfMarker      = []byte("--ag-col-half:")
	reHostColHalf          = regexp.MustCompile(`--ag-col-half:\s*\d+(?:\.\d+)?px`)
)

const (
	hostColHalfDefaultCSS = "--ag-col-half:384px"
	hostColHalfWideCSS    = "--ag-col-half:512px"
)

// SyncInstalledHostContrastOpacity 扫描 Antigravity 插件目录下的纯主题插件，
// 按宿主当前对比度设置（默认 / 增强）同步声明了 opacityStrong 的壁纸槽位 opacity。
func SyncInstalledHostContrastOpacity(pluginsRoot string, contrastStrong bool) (int, error) {
	return syncInstalledHostPacks(pluginsRoot, func(packDir string) (bool, error) {
		return SyncPackHostContrastOpacity(packDir, contrastStrong)
	})
}

// SyncInstalledHostDisplayAdapt 扫描 Antigravity 插件目录下的纯主题插件，
// 同步宿主对比度（opacityDefault / opacityStrong）与对话宽度（--ag-col-half CSS 变量）声明。
func SyncInstalledHostDisplayAdapt(pluginsRoot string, contrastStrong, conversationWide bool) (int, error) {
	return syncInstalledHostPacks(pluginsRoot, func(packDir string) (bool, error) {
		return SyncPackHostDisplayAdapt(packDir, contrastStrong, conversationWide)
	})
}

func syncInstalledHostPacks(pluginsRoot string, fn func(packDir string) (bool, error)) (int, error) {
	if strings.TrimSpace(pluginsRoot) == "" {
		return 0, nil
	}
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	updated := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		packDir := filepath.Join(pluginsRoot, entry.Name())
		if !IsPureThemePluginDir(packDir) {
			continue
		}
		changed, syncErr := fn(packDir)
		if syncErr == nil && changed {
			updated++
		}
	}
	return updated, nil
}

// SyncPackHostDisplayAdapt 按宿主当前对比度与对话宽度同步单个主题包的声明式适配项。
func SyncPackHostDisplayAdapt(packDir string, contrastStrong, conversationWide bool) (bool, error) {
	opChanged, err := SyncPackHostContrastOpacity(packDir, contrastStrong)
	if err != nil {
		return opChanged, err
	}
	svgChanged, svgErr := syncPackHostColumnHalf(packDir, conversationWide)
	if svgErr != nil {
		return opChanged || svgChanged, svgErr
	}
	if svgChanged && !opChanged {
		touchPackThemeFiles(packDir)
	}
	return opChanged || svgChanged, nil
}

// SyncPackHostContrastOpacity 按宿主对比度设置同步单个主题包内声明了 opacityStrong 的壁纸透明度。
// 未声明 opacityStrong 的槽位与主题完全不修改，且仅在目标值变化时才写盘，避免无效文件事件抖动。
func SyncPackHostContrastOpacity(packDir string, contrastStrong bool) (bool, error) {
	themesDir := filepath.Join(packDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	updated := false
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".jsonc") {
			continue
		}
		changed, fileErr := syncThemeFileContrastOpacity(filepath.Join(themesDir, entry.Name()), contrastStrong)
		if fileErr != nil {
			return updated, fileErr
		}
		if changed {
			updated = true
		}
	}
	return updated, nil
}

func syncPackHostColumnHalf(packDir string, conversationWide bool) (bool, error) {
	assetsDir := filepath.Join(packDir, "assets")
	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	target := []byte(hostColHalfDefaultCSS)
	if conversationWide {
		target = []byte(hostColHalfWideCSS)
	}
	updated := false
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".svg") {
			continue
		}
		filePath := filepath.Join(assetsDir, entry.Name())
		info, statErr := os.Lstat(filePath)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > MaxSVGWallpaperBytes {
			continue
		}
		raw, readErr := os.ReadFile(filePath)
		if readErr != nil || !bytes.Contains(raw, hostColHalfMarker) {
			continue
		}
		next := reHostColHalf.ReplaceAll(raw, target)
		if bytes.Equal(raw, next) {
			continue
		}
		if writeErr := writeThemeFileAtomically(filePath, next); writeErr != nil {
			return updated, writeErr
		}
		updated = true
	}
	return updated, nil
}

func touchPackThemeFiles(packDir string) {
	themesDir := filepath.Join(packDir, "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return
	}
	now := time.Now()
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".jsonc") {
			continue
		}
		_ = os.Chtimes(filepath.Join(themesDir, entry.Name()), now, now)
	}
}

func syncThemeFileContrastOpacity(filePath string, contrastStrong bool) (bool, error) {
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxThemeJSONBytes {
		return false, nil
	}
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return false, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(StripJSONC(rawBytes), &doc); err != nil || doc == nil {
		return false, nil
	}
	if !applyWallpapersContrastOpacity(doc, contrastStrong) {
		return false, nil
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := writeThemeFileAtomically(filePath, append(encoded, '\n')); err != nil {
		return false, err
	}
	return true, nil
}

func writeThemeFileAtomically(filePath string, data []byte) error {
	dir := filepath.Dir(filePath)
	tmp, err := os.CreateTemp(dir, ".theme-sync-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		return err
	}
	success = true
	return nil
}

func applyWallpapersContrastOpacity(doc map[string]json.RawMessage, contrastStrong bool) bool {
	rawWP, ok := doc["wallpapers"]
	if !ok || len(rawWP) == 0 {
		return false
	}
	var wpMap map[string]map[string]json.RawMessage
	if err := json.Unmarshal(rawWP, &wpMap); err != nil || len(wpMap) == 0 {
		return false
	}
	changed := false
	for _, slot := range contrastWallpaperSlots {
		slotObj, exists := wpMap[slot]
		if !exists || len(slotObj) == 0 {
			continue
		}
		if syncWallpaperSlotContrastOpacity(slotObj, contrastStrong) {
			wpMap[slot] = slotObj
			changed = true
		}
	}
	if !changed {
		return false
	}
	encWP, err := json.Marshal(wpMap)
	if err != nil {
		return false
	}
	doc["wallpapers"] = encWP
	return true
}

func syncWallpaperSlotContrastOpacity(slotObj map[string]json.RawMessage, contrastStrong bool) bool {
	strongOp, hasStrong := parseValidOpacity(slotObj["opacityStrong"])
	if !hasStrong {
		return false
	}
	curOp, hasCur := parseValidOpacity(slotObj["opacity"])
	defaultOp, hasDefault := parseValidOpacity(slotObj["opacityDefault"])
	needSaveDefault := false
	if !hasDefault {
		if hasCur {
			defaultOp = curOp
		} else {
			defaultOp = 1.0
		}
		needSaveDefault = true
	}
	targetOp := defaultOp
	if contrastStrong {
		targetOp = strongOp
	}
	changed := false
	if needSaveDefault {
		if enc, err := json.Marshal(defaultOp); err == nil {
			slotObj["opacityDefault"] = enc
			changed = true
		}
	}
	if !hasCur || math.Abs(curOp-targetOp) > 1e-6 {
		if enc, err := json.Marshal(targetOp); err == nil {
			slotObj["opacity"] = enc
			changed = true
		}
	}
	return changed
}

func parseValidOpacity(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v <= 0 || v > 1 {
		return 0, false
	}
	return v, true
}
