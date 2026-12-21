package themes

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ExtractArchive 将 .agtheme/.zip 安全解压至空目标目录，拦截 Zip-Slip、符号链接、超量文件与超限体积。
func ExtractArchive(archivePath, destDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("打开主题归档失败: %w", err)
	}
	defer func() { _ = reader.Close() }()

	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return fmt.Errorf("创建解压目录失败: %w", err)
	}

	prefix := detectCommonArchivePrefix(reader.File)
	var totalBytes int64
	fileCount := 0

	for _, f := range reader.File {
		rel, skip, err := sanitizeArchiveEntryPath(f.Name, prefix)
		if err != nil {
			return err
		}
		if skip {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("主题归档禁止包含符号链接: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		fileCount++
		if fileCount > MaxArchiveFiles {
			return fmt.Errorf("主题归档文件数量超出 %d 上限", MaxArchiveFiles)
		}

		remaining := MaxArchiveTotalBytes - totalBytes
		if remaining <= 0 {
			return fmt.Errorf("主题归档解压总大小超出 %d 字节限制", MaxArchiveTotalBytes)
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("读取归档条目 %s 失败: %w", rel, err)
		}
		data, exceeded, readErr := limitio.Read(rc, remaining)
		_ = rc.Close()
		if readErr != nil {
			return fmt.Errorf("解压条目 %s 失败: %w", rel, readErr)
		}
		if exceeded {
			return fmt.Errorf("主题归档解压总大小超出 %d 字节限制", MaxArchiveTotalBytes)
		}
		totalBytes += int64(len(data))

		target := filepath.Join(destDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func detectCommonArchivePrefix(files []*zip.File) string {
	var root string
	hasThemesAtRoot := false
	for _, f := range files {
		cleaned := cleanZipName(f.Name)
		if cleaned == "" || strings.HasPrefix(cleaned, "__MACOSX/") || path.Base(cleaned) == ".DS_Store" {
			continue
		}
		if cleaned == "plugin.json" || strings.HasPrefix(cleaned, "themes/") {
			hasThemesAtRoot = true
			continue
		}
		parts := strings.Split(cleaned, "/")
		if len(parts) < 2 {
			return ""
		}
		if root == "" {
			root = parts[0]
		} else if root != parts[0] {
			return ""
		}
	}
	if hasThemesAtRoot || root == "" {
		return ""
	}
	return root + "/"
}

func cleanZipName(raw string) string {
	s := strings.ReplaceAll(raw, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	return strings.Trim(s, "/")
}

func sanitizeArchiveEntryPath(raw, stripPrefix string) (string, bool, error) {
	s := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(s, "/") || strings.Contains(s, ":") {
		return "", false, fmt.Errorf("归档包含非法路径: %s", raw)
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == "" {
		return "", true, nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false, fmt.Errorf("归档包含越界路径: %s", raw)
	}
	if strings.HasPrefix(cleaned, "__MACOSX/") || cleaned == "__MACOSX" || path.Base(cleaned) == ".DS_Store" {
		return "", true, nil
	}
	if stripPrefix != "" {
		cleaned = strings.TrimPrefix(cleaned, stripPrefix)
		cleaned = strings.TrimPrefix(cleaned, "/")
		if cleaned == "" || cleaned == "." {
			return "", true, nil
		}
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if seg == ".." || strings.HasPrefix(seg, ".") {
			if seg == ".." {
				return "", false, fmt.Errorf("归档包含越界路径: %s", raw)
			}
			return "", true, nil
		}
	}
	return cleaned, false, nil
}

// PackDirectory 校验并打包指定主题目录为 .agtheme 单文件归档（先写临时文件再原子替换）。
func PackDirectory(packDir, outputPath string) (model.ThemePackActionResult, error) {
	report := ValidateDirectory(packDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.ThemePackActionResult{}, err
	}
	packID := report.PackID
	if packID == "" {
		packID = SanitizePackID(filepath.Base(filepath.Clean(packDir)))
	}
	if packID == "" {
		packID = "custom-theme"
	}

	target := strings.TrimSpace(outputPath)
	if target == "" {
		target = filepath.Join(filepath.Dir(filepath.Clean(packDir)), packID+ArchiveExtension)
	}
	if !strings.HasSuffix(strings.ToLower(target), ArchiveExtension) && !strings.HasSuffix(strings.ToLower(target), ".zip") {
		target += ArchiveExtension
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return model.ThemePackActionResult{}, err
	}

	tmpPath := target + ".tmp"
	if err := writeThemeZip(packDir, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return model.ThemePackActionResult{}, err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return model.ThemePackActionResult{}, err
	}
	return model.ThemePackActionResult{
		PackID:     packID,
		Directory:  packDir,
		OutputPath: target,
		ThemeCount: report.ThemeCount,
		Warnings:   report.Warnings,
	}, nil
}

func writeThemeZip(packDir, outPath string) error {
	outFile, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(outFile)
	var totalBytes int64
	fileCount := 0

	walkErr := filepath.WalkDir(packDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(packDir, p)
		if err != nil || rel == "." {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		if !isPackableThemeEntry(slashRel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("禁止打包符号链接: %s", slashRel)
		}
		fileCount++
		if fileCount > MaxArchiveFiles {
			return fmt.Errorf("主题文件数量超出 %d 上限", MaxArchiveFiles)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxArchiveTotalBytes {
			return fmt.Errorf("主题包总大小超出 %d 字节限制", MaxArchiveTotalBytes)
		}
		w, err := zw.Create(slashRel)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	closeZipErr := zw.Close()
	closeFileErr := outFile.Close()
	if walkErr != nil {
		return walkErr
	}
	if closeZipErr != nil {
		return closeZipErr
	}
	return closeFileErr
}

// InstallFromPath 将用户选定的主题目录或 .agtheme 文件安装到 destThemesRoot 下的规范目录。
func InstallFromPath(sourcePath, destThemesRoot string) (model.ThemePackActionResult, error) {
	fi, err := os.Stat(sourcePath)
	if err != nil {
		return model.ThemePackActionResult{}, fmt.Errorf("无法读取主题源: %w", err)
	}
	if err := os.MkdirAll(destThemesRoot, 0o700); err != nil {
		return model.ThemePackActionResult{}, err
	}

	stagingDir, err := os.MkdirTemp(destThemesRoot, ".staging-*")
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if fi.IsDir() {
		if err := copyPackContents(sourcePath, stagingDir); err != nil {
			return model.ThemePackActionResult{}, err
		}
	} else {
		if err := ExtractArchive(sourcePath, stagingDir); err != nil {
			return model.ThemePackActionResult{}, err
		}
	}

	report := ValidateDirectory(stagingDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.ThemePackActionResult{}, err
	}
	packID := report.PackID
	if packID == "" {
		packID = SanitizePackID(filepath.Base(sourcePath))
	}
	if packID == "" {
		return model.ThemePackActionResult{}, errors.New("无法推导有效的主题包 ID（请在 plugin.json 中设置字母数字 name）")
	}

	targetDir := filepath.Join(destThemesRoot, packID)
	if err := replaceDirectoryAtomically(stagingDir, targetDir); err != nil {
		return model.ThemePackActionResult{}, err
	}
	return model.ThemePackActionResult{
		PackID:     packID,
		Source:     model.ThemeSourcePack,
		Directory:  targetDir,
		ThemeCount: report.ThemeCount,
		Warnings:   report.Warnings,
	}, nil
}

// ExportPackToDirectory 将已校验的主题目录安全复制到目标目录（如 Antigravity 插件目录）。
func ExportPackToDirectory(packDir, destRoot, packID string) (model.ThemeExportToAppResult, error) {
	cleanID := SanitizePackID(packID)
	if cleanID == "" {
		return model.ThemeExportToAppResult{}, errors.New("无效的主题包 ID")
	}
	report := ValidateDirectory(packDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	if err := os.MkdirAll(destRoot, 0o700); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	targetDir := filepath.Join(destRoot, cleanID)

	stagingDir, err := os.MkdirTemp(destRoot, ".theme-export-*")
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	defer func() { _ = os.RemoveAll(stagingDir) }()

	if err := copyPackContents(packDir, stagingDir); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	if err := ensurePluginManifest(stagingDir, cleanID, report.Manifest); err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	overwritten, err := writeHostThemePlugin(stagingDir, targetDir, func(existing model.ThemePackManifest) bool {
		// local/<目录名> 可由不同的个人作品独立生成，不能用它确认导出来源。
		return isCommunityPack(existing) && existing.UID == report.Manifest.UID
	})
	if err != nil {
		return model.ThemeExportToAppResult{}, err
	}
	return model.ThemeExportToAppResult{
		PackID:      cleanID,
		TargetDir:   targetDir,
		Overwritten: overwritten,
	}, nil
}

func copyPackContents(srcDir, dstDir string) error {
	var totalBytes int64
	fileCount := 0
	return filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil || rel == "." {
			return err
		}
		slashRel := filepath.ToSlash(rel)
		if !isPackableThemeEntry(slashRel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("禁止导入符号链接: %s", slashRel)
		}
		fileCount++
		if fileCount > MaxArchiveFiles {
			return fmt.Errorf("主题文件数量超出 %d 上限", MaxArchiveFiles)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxArchiveTotalBytes {
			return fmt.Errorf("主题包总大小超出 %d 字节限制", MaxArchiveTotalBytes)
		}
		target := filepath.Join(dstDir, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}

func isPackableThemeEntry(slashRel string, isDir bool) bool {
	if slashRel == "" {
		return false
	}
	for _, seg := range strings.Split(slashRel, "/") {
		if strings.HasPrefix(seg, ".") {
			return false
		}
	}
	if isDir {
		return slashRel == "themes" || slashRel == "assets" ||
			strings.HasPrefix(slashRel, "themes/") || strings.HasPrefix(slashRel, "assets/")
	}
	if slashRel == "plugin.json" || slashRel == "README.md" {
		return true
	}
	return strings.HasPrefix(slashRel, "themes/") || strings.HasPrefix(slashRel, "assets/")
}

func ensurePluginManifest(dir, packID string, manifest model.ThemePackManifest) error {
	manifestPath := filepath.Join(dir, "plugin.json")
	if _, err := os.Stat(manifestPath); err == nil {
		return nil
	}
	payload := map[string]string{
		"name":        packID,
		"displayName": manifest.DisplayName,
		"description": manifest.Description,
	}
	if payload["displayName"] == "" {
		payload["displayName"] = packID
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, append(raw, '\n'), 0o600)
}

// writeHostThemePlugin 仅在确认目标为可替换的纯主题时备份并覆盖，新建时直接重命名。
func writeHostThemePlugin(stagingDir, targetDir string, canReplace func(model.ThemePackManifest) bool) (bool, error) {
	info, err := os.Lstat(targetDir)
	if os.IsNotExist(err) {
		return false, os.Rename(stagingDir, targetDir)
	}
	if err != nil {
		return false, err
	}
	id := filepath.Base(targetDir)
	if !info.IsDir() || !IsPureThemePluginDir(targetDir) {
		return false, fmt.Errorf("插件目录 %q 不是纯主题目录，已拒绝覆盖", id)
	}
	existing, _, err := readManifest(targetDir, id)
	if err != nil {
		return false, err
	}
	if !canReplace(existing) {
		return false, fmt.Errorf("插件目录 %q 已被占用，请换个目录名", id)
	}
	return true, replaceDirectoryAtomically(stagingDir, targetDir)
}

func replaceDirectoryAtomically(stagingDir, targetDir string) error {
	backupDir := ""
	if _, err := os.Stat(targetDir); err == nil {
		backupDir = targetDir + ".bak-" + filepath.Base(stagingDir)
		if err := os.Rename(targetDir, backupDir); err != nil {
			return fmt.Errorf("替换已有主题目录失败: %w", err)
		}
	}
	if err := os.Rename(stagingDir, targetDir); err != nil {
		if backupDir != "" {
			_ = os.Rename(backupDir, targetDir)
		}
		return fmt.Errorf("写入主题目录失败: %w", err)
	}
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}
