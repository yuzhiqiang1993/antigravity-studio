package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// DeleteResult 记录单个会话在某根目录下的物理删除结果。
type DeleteResult struct {
	Found bool
	Err   error
}

// LoadDeletedSessionIDs 读取根目录下的删除墓碑清单。
func LoadDeletedSessionIDs(rootDir string) map[string]bool {
	deleted := make(map[string]bool)
	raw, err := os.ReadFile(filepath.Join(rootDir, ".trash", "deleted_sessions.txt"))
	if err != nil || len(raw) == 0 {
		return deleted
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			deleted[id] = true
		}
	}
	return deleted
}

// MarkSessionsDeleted 原子写入删除墓碑，防止宿主索引或 brain 目录残留导致会话死灰复燃。
func MarkSessionsDeleted(rootDir string, sessionIDs []string, writeAtomic AtomicWriteFunc) error {
	if writeAtomic == nil {
		return fmt.Errorf("missing atomic write callback")
	}
	markerPath := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
	raw, err := os.ReadFile(markerPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	existing := make(map[string]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			existing[id] = true
		}
	}

	var builder strings.Builder
	for id := range existing {
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	for _, id := range sessionIDs {
		if existing[id] {
			continue
		}
		existing[id] = true
		builder.WriteString(id)
		builder.WriteString("\n")
	}
	return writeAtomic(markerPath, []byte(builder.String()), true)
}

// DeleteSessionAnnotationFile 删除会话对应的 annotations/<id>.pbtxt 残留文件。
func DeleteSessionAnnotationFile(rootDir, sessionID string) error {
	if rootDir == "" || !IsValidSessionID(sessionID) {
		return nil
	}
	cleanRoot := filepath.Clean(rootDir)
	if info, err := os.Lstat(cleanRoot); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("会话写入路径不能为符号链接: %s", cleanRoot)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	target := filepath.Join(cleanRoot, "annotations", sessionID+".pbtxt")
	if err := CheckSessionWritePath(cleanRoot, target); err != nil {
		return err
	}
	return os.Remove(target)
}

// DeleteSessionFiles 删除单个会话的 conversations 文件、brain 目录与 presence 锁。
func DeleteSessionFiles(rootDir, sessionID string) (bool, error) {
	if err := CheckSessionWritePath(rootDir, filepath.Join(rootDir, "brain", sessionID)); err != nil {
		return false, err
	}
	found := false
	for _, suffix := range []string{".db", ".db-wal", ".db-shm", ".pb"} {
		path := ConversationStoreFilePath(rootDir, sessionID, suffix)
		err := os.Remove(path)
		const windowsSharingViolation syscall.Errno = 32
		for attempt := 0; runtime.GOOS == "windows" && errors.Is(err, windowsSharingViolation) && attempt < 5; attempt++ {
			time.Sleep(100 * time.Millisecond)
			err = os.Remove(path)
		}
		if err == nil {
			found = true
		} else if !os.IsNotExist(err) {
			return found, fmt.Errorf("删除会话文件: %w", err)
		}
	}
	brainDir := filepath.Join(rootDir, "brain", sessionID)
	if _, err := os.Lstat(brainDir); err == nil {
		found = true
	} else if !os.IsNotExist(err) {
		return found, err
	}
	if err := os.RemoveAll(brainDir); err != nil {
		return found, fmt.Errorf("删除会话 brain: %w", err)
	}
	_ = os.Remove(filepath.Join(rootDir, "presence", sessionID+".lock"))
	return found, nil
}

// DeleteSessionsFromRoot 在指定根目录下清理会话文件、汇总库记录并原子提交删除墓碑。
func DeleteSessionsFromRoot(rootDir string, sessionIDs []string, writeAtomic AtomicWriteFunc) (map[string]DeleteResult, error) {
	ConversationFilesMu.Lock()
	defer ConversationFilesMu.Unlock()

	results := make(map[string]DeleteResult, len(sessionIDs))
	if _, err := os.Stat(rootDir); os.IsNotExist(err) {
		return results, nil
	} else if err != nil {
		return results, err
	}
	markerPath := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
	for _, path := range []string{
		filepath.Join(rootDir, "conversations"),
		markerPath,
	} {
		if err := CheckSessionWritePath(rootDir, path); err != nil {
			return results, err
		}
	}
	if info, err := os.Lstat(markerPath); err == nil && !info.Mode().IsRegular() {
		return results, fmt.Errorf("会话墓碑不是普通文件: %s", markerPath)
	}
	var completed []string
	for _, id := range sessionIDs {
		result := results[id]
		found, err := DeleteSessionFiles(rootDir, id)
		result.Found, result.Err = result.Found || found, err
		results[id] = result
		if err == nil {
			completed = append(completed, id)
		}
	}
	if len(completed) > 0 {
		for id := range deleteSummaryRows(rootDir, completed) {
			result := results[id]
			result.Found = true
			results[id] = result
		}
		if err := MarkSessionsDeleted(rootDir, completed, writeAtomic); err != nil {
			for _, id := range completed {
				result := results[id]
				result.Err = fmt.Errorf("写入删除墓碑: %w", err)
				results[id] = result
			}
		}
	}
	return results, nil
}
