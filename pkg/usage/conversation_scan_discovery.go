package usage

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func (r *UsageRepository) resolveScanRoots() ([]conversationScanRoot, bool, error) {
	if r.conversationRoots != nil {
		return r.conversationRoots, false, nil
	}
	// AppData 沙箱不会重定向宿主目录；测试必须显式注入根目录才允许扫描。
	if flag.Lookup("test.v") != nil {
		return nil, true, nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return nil, false, err
	}
	return []conversationScanRoot{
		{filepath.Join(userHome, model.GeminiDirName, model.AppDataDirName, "conversations"), "standalone"},
		{filepath.Join(userHome, model.GeminiDirName, model.IDEDataDirName, "conversations"), "ide"},
		{filepath.Join(userHome, model.GeminiDirName, model.CLIDataDirName, "conversations"), "cli"},
	}, false, nil
}

func discoverScanTargets(work usageWork, roots []conversationScanRoot) (usageScanDiscovery, error) {
	d := usageScanDiscovery{
		currentKeys:     make(map[string]bool),
		currentPaths:    make(map[string]bool),
		completeSources: make(map[string]bool),
		completeDirs:    make(map[string]bool),
	}
	for _, root := range roots {
		if err := work.ctx.Err(); err != nil {
			return d, err
		}
		source := usageScanSource(root.appSource)
		if _, exists := d.completeSources[source]; !exists {
			d.completeSources[source] = true
		}
		seenDBIDs, convDirMissing, err := discoverConversationDBTargets(work, &d, root, source)
		if err != nil {
			return d, err
		}
		if strings.EqualFold(filepath.Base(root.dir), "conversations") {
			if err := discoverBrainTranscriptTargets(work, &d, root, source, seenDBIDs, convDirMissing); err != nil {
				return d, err
			}
		} else if convDirMissing {
			d.completeSources[source] = false
		}
	}
	return d, nil
}

func discoverConversationDBTargets(work usageWork, d *usageScanDiscovery, root conversationScanRoot, source string) (map[string]bool, bool, error) {
	seenDBIDs := make(map[string]bool)
	entries, err := os.ReadDir(root.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return seenDBIDs, true, nil
		}
		d.completeSources[source] = false
		d.errors = append(d.errors, fmt.Errorf("discover conversations %q: %w", root.dir, err))
		log.Printf("[UsageScanner] 根目录发现不完整，保留旧会话: %s: %v", root.dir, err)
		return seenDBIDs, false, nil
	}

	d.completeDirs[root.dir] = true
	for i, entry := range entries {
		if err := work.checkpoint(i, 64); err != nil {
			return nil, false, err
		}
		if entry.IsDir() {
			continue
		}
		id, ok := strings.CutSuffix(entry.Name(), ".db")
		if !ok {
			continue
		}
		seenDBIDs[id] = true
		path := filepath.Join(root.dir, entry.Name())
		d.currentKeys[usageScanKey(source, id)] = true
		d.currentPaths[path] = true
		dbInfo, err := entry.Info()
		if err != nil {
			d.errors = append(d.errors, fmt.Errorf("stat conversation %q: %w", path, err))
			d.completeSources[source] = false
			d.completeDirs[root.dir] = false
			continue
		}
		// 零字节目标保留到读取阶段，再结合旧用量和 WAL 判断是否为新占位。
		d.targets = append(d.targets, usageScanTarget{
			path:      path,
			convoID:   id,
			appSource: root.appSource,
			modTime:   conversationChangeSignatureWithInfo(path, dbInfo),
		})
	}
	return seenDBIDs, false, nil
}

// discoverBrainTranscriptTargets 同步扫描同级 brain/<id>/.system_generated/logs/transcript.jsonl，
// 覆盖仅生成 .pb + transcript.jsonl 的 IDE / VS Code / App 会话。
func discoverBrainTranscriptTargets(work usageWork, d *usageScanDiscovery, root conversationScanRoot, source string, seenDBIDs map[string]bool, convDirMissing bool) error {
	parentDir := filepath.Dir(root.dir)
	brainRoot := filepath.Join(parentDir, "brain")
	brainEntries, brainErr := os.ReadDir(brainRoot)
	if brainErr != nil {
		if os.IsNotExist(brainErr) {
			if convDirMissing {
				d.completeSources[source] = false
			}
			return nil
		}
		d.completeSources[source] = false
		d.errors = append(d.errors, fmt.Errorf("discover brain conversations %q: %w", brainRoot, brainErr))
		log.Printf("[UsageScanner] brain 目录发现不完整，保留旧会话: %s: %v", brainRoot, brainErr)
		return nil
	}

	d.completeDirs[brainRoot] = true
	deletedIDs := loadUsageDeletedSessionIDs(parentDir)
	for i, entry := range brainEntries {
		if err := work.checkpoint(i, 64); err != nil {
			return err
		}
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		if !isUsageUUID(id) || seenDBIDs[id] || deletedIDs[id] {
			continue
		}
		brainConvoDir := filepath.Join(brainRoot, id)
		transcriptPath, transcriptInfo, ok := resolveBrainTranscriptPath(brainConvoDir)
		if !ok || transcriptInfo == nil {
			continue
		}
		effectiveSource := resolveEffectiveBrainAppSource(brainConvoDir, root.appSource)
		d.currentKeys[usageScanKey(effectiveSource, id)] = true
		d.currentPaths[transcriptPath] = true
		d.completeDirs[filepath.Dir(transcriptPath)] = true
		d.targets = append(d.targets, usageScanTarget{
			path:         transcriptPath,
			convoID:      id,
			appSource:    effectiveSource,
			modTime:      transcriptChangeSignature(brainConvoDir, transcriptInfo),
			isTranscript: true,
		})
	}
	return nil
}

// Only a readable, regular, empty database with no nonempty WAL is a safe
// placeholder. A nonempty WAL may hold committed data even when the DB is empty;
// leave that case to the reader's error path rather than assume it has no usage.
func (r *UsageRepository) isUninitializedUsageConversation(databasePath string) (bool, error) {
	r.sessions.Files.RLock()
	defer r.sessions.Files.RUnlock()

	for i, path := range []string{databasePath, databasePath + "-wal"} {
		info, err := os.Stat(path)
		if err != nil {
			if i == 1 && os.IsNotExist(err) {
				return true, nil
			}
			return false, err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return false, nil
		}
		// Stat alone does not establish readability. Do not hide permission
		// failures behind the placeholder exception, or checkpoint these files.
		file, err := os.Open(path)
		if err != nil {
			return false, err
		}
		info, statErr := file.Stat()
		if err := errors.Join(statErr, file.Close()); err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return false, nil
		}
	}
	return true, nil
}

func appendFileSignature(signature int64, info os.FileInfo, err error) int64 {
	modified, length := int64(0), int64(0)
	if err == nil && info != nil {
		modified = info.ModTime().UnixMilli()
		if info.Mode().IsRegular() {
			length = info.Size()
		}
	}
	return (signature*31+modified)*31 + length
}

func conversationChangeSignatureWithInfo(databasePath string, dbInfo os.FileInfo) int64 {
	id := strings.TrimSuffix(filepath.Base(databasePath), filepath.Ext(databasePath))
	brainConvoDir := filepath.Join(filepath.Dir(filepath.Dir(databasePath)), "brain", id)
	transcriptInfo, hasTranscript := os.FileInfo(nil), false
	if _, info, ok := resolveBrainTranscriptPath(brainConvoDir); ok && info != nil {
		transcriptInfo = info
		hasTranscript = true
	}

	signature := int64(17)
	if dbInfo != nil {
		signature = appendFileSignature(signature, dbInfo, nil)
	} else {
		info, err := os.Stat(databasePath)
		signature = appendFileSignature(signature, info, err)
	}
	walInfo, walErr := os.Stat(databasePath + "-wal")
	signature = appendFileSignature(signature, walInfo, walErr)
	if hasTranscript {
		signature = appendFileSignature(signature, transcriptInfo, nil)
	}
	return signature
}

func transcriptChangeSignature(brainConvoDir string, transcriptInfo os.FileInfo) int64 {
	signature := int64(17)
	signature = appendFileSignature(signature, transcriptInfo, nil)
	dirInfo, dirErr := os.Stat(brainConvoDir)
	signature = appendFileSignature(signature, dirInfo, dirErr)
	metaInfo, metaErr := os.Stat(filepath.Join(brainConvoDir, session.CustomMetaName))
	signature = appendFileSignature(signature, metaInfo, metaErr)
	return signature
}

func isScannedPathDirComplete(path string, completeDirs map[string]bool) bool {
	dir := filepath.Dir(path)
	if completeDirs[dir] {
		return true
	}
	sysDir := filepath.Dir(dir)
	if strings.EqualFold(filepath.Base(dir), "logs") && strings.EqualFold(filepath.Base(sysDir), ".system_generated") {
		brainRoot := filepath.Dir(filepath.Dir(sysDir))
		return completeDirs[brainRoot]
	}
	return false
}

func isUsageUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func loadUsageDeletedSessionIDs(parentDir string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(parentDir, ".deleted_sessions"))
	if err != nil || len(data) == 0 {
		return nil
	}
	var ids []string
	if json.Unmarshal(data, &ids) != nil || len(ids) == 0 {
		return nil
	}
	res := make(map[string]bool, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			res[trimmed] = true
		}
	}
	return res
}
