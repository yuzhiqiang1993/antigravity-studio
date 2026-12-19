package sessionrpc

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func scopedCLIFile(path, id, op, value string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("invalid CLI history file: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return false, fmt.Errorf("CLI history changed while opening: %s", path)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".history.*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	writer := bufio.NewWriter(tmp)
	changed, err := rewriteCLIHistory(file, writer, id, op, value)
	if err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}
	if err := writer.Flush(); err != nil {
		return false, err
	}
	if err := tmp.Sync(); err != nil {
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	opened, err = file.Stat()
	if err != nil {
		return false, err
	}
	if err := file.Close(); err != nil {
		return false, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if !current.Mode().IsRegular() || !os.SameFile(info, current) || info.Size() != opened.Size() || !info.ModTime().Equal(opened.ModTime()) || info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) {
		return false, fmt.Errorf("CLI history changed during update: %s", path)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, err
	}
	return true, nil
}

func rewriteCLIHistory(file *os.File, writer *bufio.Writer, id, op, value string) (bool, error) {
	scanner := bufio.NewScanner(file)
	// Bound each JSON entry, not the total size of a potentially long history.
	scanner.Buffer(make([]byte, 64*1024), scopedSessionMaxFile)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			return i + 1, data[:i+1], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	changed := false
	for scanner.Scan() {
		line := scanner.Text()
		output := line
		if text := strings.TrimSpace(line); text != "" {
			object, valid := session.DecodeCLIHistoryLine([]byte(text))
			if !valid {
				return false, fmt.Errorf("invalid CLI history entry")
			}
			if object != nil {
				var lineID, fallbackID string
				if idValue, exists := object["conversationId"]; exists {
					if err := json.Unmarshal(idValue, &lineID); err != nil {
						return false, fmt.Errorf("invalid CLI history conversationId: %w", err)
					}
				}
				if idValue, exists := object["sessionId"]; exists {
					if err := json.Unmarshal(idValue, &fallbackID); err != nil {
						return false, fmt.Errorf("invalid CLI history sessionId: %w", err)
					}
				}
				if lineID == "" {
					lineID = fallbackID
				}
				if lineID == id {
					if op == "delete" {
						output = ""
					} else {
						object["workspace"], _ = json.Marshal(sanitizeSessionWorkspacePath(value))
						updated, err := json.Marshal(object)
						if err != nil {
							return false, err
						}
						output = string(updated)
						if strings.HasPrefix(line, "\ufeff") {
							output = "\ufeff" + output
						}
						if strings.HasSuffix(line, "\r\n") {
							output += "\r\n"
						} else if strings.HasSuffix(line, "\n") {
							output += "\n"
						}
					}
					changed = changed || output != line
				}
			}
		}
		if _, err := writer.WriteString(output); err != nil {
			return false, err
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read CLI history entry: %w", err)
	}
	return changed, nil
}

func validateScopedBroadcastHost(id string, target model.HostType, action string) (model.HostType, error) {
	if !session.IsValidSessionID(id) {
		return "", fmt.Errorf("invalid session ID")
	}
	if target == model.HostTypeVSCode {
		target = model.HostTypeExtension
	}
	switch target {
	case model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI:
		return target, nil
	default:
		return "", fmt.Errorf("unsupported %s notification host %q", action, target)
	}
}

// BroadcastConversationAnnotationsForHost sends a title refresh only to the confirmed host.
func (c *Client) BroadcastConversationAnnotationsForHost(ctx context.Context, id, title string, target model.HostType) (int, error) {
	if c == nil || c.rpc == nil {
		return 0, errors.New("connect rpc handler unavailable")
	}
	var err error
	target, err = validateScopedBroadcastHost(id, target, "title")
	if err != nil {
		return 0, err
	}
	candidates, err := c.rpc.DiscoverLanguageServersForHost(ctx, target)
	if err != nil {
		return 0, err
	}
	selected := candidates[:0]
	for _, candidate := range candidates {
		if candidate.HostType == target {
			selected = append(selected, candidate)
		}
	}
	return c.rpc.BroadcastSessionRPC(ctx, selected, "UpdateConversationAnnotations", host.ConversationTitle(id, title, true))
}

// BroadcastDeleteCascadeForHost sends the existing delete RPC only to confirmed
// language servers of the selected host. Individual failures are reported even
// when another endpoint or the annotation fallback succeeds.
func (c *Client) BroadcastDeleteCascadeForHost(ctx context.Context, id string, target model.HostType) (int, error) {
	return c.BroadcastDeleteCascadesForHost(ctx, []string{id}, target)
}

// BroadcastDeleteCascadesForHost 复用一次进程发现与端点解析，向目标宿主的语言服务批量发送删除通知。
func (c *Client) BroadcastDeleteCascadesForHost(ctx context.Context, ids []string, target model.HostType) (int, error) {
	if c == nil || c.rpc == nil {
		return 0, errors.New("connect rpc handler unavailable")
	}
	if len(ids) == 0 {
		return 0, nil
	}
	var err error
	for _, id := range ids {
		target, err = validateScopedBroadcastHost(id, target, "delete")
		if err != nil {
			return 0, err
		}
	}
	candidates, err := c.rpc.DiscoverLanguageServersForHost(ctx, target)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var delivered int
	var failures []error
	for _, candidate := range candidates {
		if candidate.HostType != target {
			continue
		}
		wg.Add(1)
		go func(cand host.LSCandidate) {
			defer wg.Done()
			endpoint, resolveErr := c.rpc.ResolveOrCachedEndpoint(ctx, cand)
			if resolveErr != nil {
				mu.Lock()
				failures = append(failures, fmt.Errorf("PID %d: %w", cand.PID, resolveErr))
				mu.Unlock()
				return
			}
			for _, id := range ids {
				sendErr := c.rpc.SendConnectRPC(ctx, endpoint, "DeleteCascadeTrajectory", host.CascadeRequest{CascadeID: id})
				if sendErr != nil {
					fallbackErr := c.rpc.SendConnectRPC(ctx, endpoint, "UpdateConversationAnnotations", host.ConversationTitle(id, "", false))
					if fallbackErr == nil {
						sendErr = fmt.Errorf("DeleteCascadeTrajectory failed; annotation fallback sent: %w", sendErr)
					} else {
						sendErr = errors.Join(sendErr, fmt.Errorf("annotation fallback failed: %w", fallbackErr))
					}
				}
				mu.Lock()
				if sendErr != nil {
					failures = append(failures, fmt.Errorf("PID %d: %w", cand.PID, sendErr))
				} else {
					delivered++
				}
				mu.Unlock()
			}
		}(candidate)
	}
	wg.Wait()
	return delivered, errors.Join(append(failures, ctx.Err())...)
}

// UpdateSessionDatabaseWorkspace 更新指定根目录下 conversations/<id>.db 中已有的 trajectory_metadata_blob。
// 显式传入 projectID 时替换 project_id（空串表示清除）并清除 environment_id；省略时沿用原有行为。
func UpdateSessionDatabaseWorkspace(reader *session.Reader, rootDir, sessionID, workspacePath string, projectID ...string) (bool, error) {
	reader.HostIndexes.Lock()
	defer reader.HostIndexes.Unlock()
	reader.Files.RLock()
	defer reader.Files.RUnlock()

	if !session.IsValidSessionID(sessionID) || !filepath.IsAbs(rootDir) || filepath.Clean(rootDir) != rootDir {
		return false, fmt.Errorf("invalid session ID or root")
	}
	for _, dir := range []string{rootDir, filepath.Join(rootDir, "conversations")} {
		if err := scopedCheckDir(dir); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
	}
	dbPath := filepath.Join(rootDir, "conversations", sessionID+".db")
	if err := scopedCheckDBFile(dbPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}

	sanitizedDir := existingDirectory(sanitizeSessionWorkspacePath(workspacePath))
	uri := toWorkspaceFileURI(workspacePath)

	db, err := openScopedRWDatabase(dbPath)
	if err != nil {
		return false, err
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var tableExists bool
	if err := tx.QueryRow("SELECT COUNT(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = 'trajectory_metadata_blob'").Scan(&tableExists); err != nil {
		return false, err
	}
	if !tableExists {
		return false, nil
	}

	var existingBlob []byte
	var size sql.NullInt64
	row := tx.QueryRow("SELECT length(data), CASE WHEN length(data) <= ? THEN data END FROM trajectory_metadata_blob WHERE id = 'main' LIMIT 1", scopedSessionMaxFile)
	if err := row.Scan(&size, &existingBlob); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("query trajectory_metadata_blob: %w", err)
	}
	if !size.Valid || size.Int64 == 0 || size.Int64 > scopedSessionMaxFile {
		return false, fmt.Errorf("invalid trajectory_metadata_blob size")
	}
	fields, err := statedb.ReadSessionProtoFields(existingBlob)
	if err != nil {
		return false, fmt.Errorf("parse trajectory_metadata_blob: %w", err)
	}
	updated, err := scopedWorkspaceFields(fields, uri, sanitizedDir, true, projectID...)
	if err != nil {
		return false, fmt.Errorf("rewrite trajectory_metadata_blob: %w", err)
	}
	changed := !bytes.Equal(existingBlob, updated)
	if _, err := tx.Exec("UPDATE trajectory_metadata_blob SET data = ? WHERE id = 'main'", updated); err != nil {
		return false, fmt.Errorf("update trajectory_metadata_blob: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	_ = db.Close()
	now := time.Now()
	_ = os.Chtimes(dbPath, now, now)
	return changed, nil
}

// walkAppSummaries 仅在调用期间借用原始字段，读取单条记录时可提前停止。
func walkAppSummaries(reader *session.Reader, rootDir string, visit func(id, summary []byte) bool) {
	if !filepath.IsAbs(rootDir) {
		return
	}
	reader.HostIndexes.RLock()
	defer reader.HostIndexes.RUnlock()
	raw, err := scopedReadFile(filepath.Join(rootDir, session.AppSummaryName))
	if err != nil || len(raw) == 0 {
		return
	}
	top, err := statedb.ReadSessionProtoFields(raw)
	if err != nil {
		return
	}
	for _, field := range top {
		if field.Number != 1 || field.WireType != 2 {
			continue
		}
		entry, err := statedb.ReadSessionProtoFields(field.Bytes)
		if err != nil {
			continue
		}
		key := statedb.FindSessionField(entry, 1, 2)
		val := statedb.FindSessionField(entry, 2, 2)
		if key != nil && val != nil && len(val.Bytes) > 0 && !visit(key.Bytes, val.Bytes) {
			return
		}
	}
}

// ReadScopedAppSessionSummary 返回匹配会话的独立副本，避免单条记录长期持有整个摘要文件。
func ReadScopedAppSessionSummary(reader *session.Reader, rootDir, sessionID string) []byte {
	if !session.IsValidSessionID(sessionID) {
		return nil
	}
	var result []byte
	walkAppSummaries(reader, rootDir, func(id, summary []byte) bool {
		if string(id) != sessionID {
			return true
		}
		result = bytes.Clone(summary)
		return false
	})
	return result
}

// AppSummaryIDs 供一次批量删除确定通知目标。只提取存在非空摘要的精确会话 ID。
func AppSummaryIDs(reader *session.Reader, rootDir string, wanted map[string]struct{}) map[string]bool {
	ids := make(map[string]bool)
	walkAppSummaries(reader, rootDir, func(id, _ []byte) bool {
		if _, ok := wanted[string(id)]; ok {
			ids[string(id)] = true
		}
		return len(ids) < len(wanted)
	})
	return ids
}

// SyncHostStateDBTitle 只更新已存在的宿主会话索引，不创建其他宿主的标题副本。
func SyncHostStateDBTitle(reader *session.Reader, path, id, title string) (bool, error) {
	reader.HostIndexes.Lock()
	defer reader.HostIndexes.Unlock()
	if !session.IsValidSessionID(id) || !filepath.IsAbs(path) {
		return false, fmt.Errorf("invalid session ID or state database path")
	}
	return scopedStateDB(path, id, "title", title)
}

// SyncHostStateDBWorkspace 更新指定 state.vscdb 路径下的会话工作区记录。
// 显式传入 projectID 时替换 project_id（空串表示清除）并清除 environment_id。
func SyncHostStateDBWorkspace(reader *session.Reader, path, id, workspace string, projectID ...string) (bool, error) {
	reader.HostIndexes.Lock()
	defer reader.HostIndexes.Unlock()
	return scopedStateDB(path, id, "workspace", workspace, projectID...)
}

// RewriteSessionRawSummary 改写 conversation_summaries.db 中 raw_summary 二进制 protobuf blob 的工作区字段。
// 显式传入 projectID 时同样更新嵌套 metadata 的 project_id 并清除 environment_id。
func RewriteSessionRawSummary(rawSummary []byte, workspacePath string, projectID ...string) ([]byte, error) {
	if len(rawSummary) == 0 {
		return nil, nil
	}
	fields, err := statedb.ReadSessionProtoFields(rawSummary)
	if err != nil {
		return nil, err
	}
	sanitizedDir := existingDirectory(sanitizeSessionWorkspacePath(workspacePath))
	uri := toWorkspaceFileURI(workspacePath)
	return scopedWorkspaceFields(fields, uri, sanitizedDir, false, projectID...)
}
