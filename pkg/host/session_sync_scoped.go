package host

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ScopedSessionIndex identifies a physical source and its absolute data root.
// IDEStateDB must be an explicit absolute path for IDE; paths are never inferred.
type ScopedSessionIndex struct {
	Source     model.SessionSourceType
	RootDir    string
	IDEStateDB string
}

// RenameScopedSessionIndex updates the selected index and creates a missing title annotation.
// CLI rename is a no-op: history display fields contain user input, not titles.
// A true result with an error means an earlier independent write succeeded.
func RenameScopedSessionIndex(scope ScopedSessionIndex, id, title string) (bool, error) {
	return mutateScopedSessionIndex(scope, id, "title", title)
}

// MoveScopedSessionIndexWorkspace updates the selected index's workspace.
// An explicit projectID replaces project_id (empty clears it) and clears environment_id.
func MoveScopedSessionIndexWorkspace(scope ScopedSessionIndex, id, workspace string, projectID ...string) (bool, error) {
	return mutateScopedSessionIndex(scope, id, "workspace", workspace, projectID...)
}

// DeleteScopedSessionIndex deletes only from the specified physical source.
func DeleteScopedSessionIndex(scope ScopedSessionIndex, id string) (bool, error) {
	return mutateScopedSessionIndex(scope, id, "delete", "")
}

// This only serializes scoped calls in this process, not external host writes.
var scopedSessionIndexMu sync.Mutex

// HasScopedAppSessionSummary checks whether the scoped App writer can match and
// parse an entry. An App summary is a reference, not proof of exclusive ownership.
func HasScopedAppSessionSummary(scope ScopedSessionIndex, id string) (bool, error) {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()
	if scope.Source != model.SessionSourceStandaloneApp || scope.IDEStateDB != "" ||
		!session.IsValidSessionID(id) || !filepath.IsAbs(scope.RootDir) || filepath.Clean(scope.RootDir) != scope.RootDir {
		return false, fmt.Errorf("invalid App session index scope or ID")
	}
	if err := scopedCheckDir(scope.RootDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	raw, err := scopedReadFile(filepath.Join(scope.RootDir, "agyhub_summaries_proto.pb"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, matched, err := scopedRewritePB(raw, id, "title", "", false)
	return matched, err
}

func mutateScopedSessionIndex(scope ScopedSessionIndex, id, op, value string, projectID ...string) (bool, error) {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()
	if !session.IsValidSessionID(id) || !filepath.IsAbs(scope.RootDir) || filepath.Clean(scope.RootDir) != scope.RootDir {
		return false, fmt.Errorf("invalid session ID or root")
	}
	switch scope.Source {
	case model.SessionSourceStandaloneApp, model.SessionSourceCLI:
		if scope.IDEStateDB != "" {
			return false, fmt.Errorf("unexpected IDE state database")
		}
	case model.SessionSourceIDE:
		if !filepath.IsAbs(scope.IDEStateDB) || filepath.Clean(scope.IDEStateDB) != scope.IDEStateDB {
			return false, fmt.Errorf("invalid IDE state database path")
		}
	default:
		return false, fmt.Errorf("unsupported physical session source %q", scope.Source)
	}
	if scope.Source == model.SessionSourceCLI && op == "title" {
		return false, nil
	}
	if err := scopedCheckDir(scope.RootDir); err != nil && (!errors.Is(err, os.ErrNotExist) || scope.Source != model.SessionSourceIDE) {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	var changed bool
	var err error
	switch scope.Source {
	case model.SessionSourceStandaloneApp:
		changed, err = scopedPBFile(filepath.Join(scope.RootDir, "agyhub_summaries_proto.pb"), id, op, value, projectID...)
	case model.SessionSourceCLI:
		return scopedCLIFile(filepath.Join(scope.RootDir, "history.jsonl"), id, op, value)
	case model.SessionSourceIDE:
		changed, err = scopedStateDB(scope.IDEStateDB, id, op, value, projectID...)
	}
	if err != nil || op == "workspace" {
		return changed, err
	}
	annotationChanged, err := scopedAnnotation(scope.RootDir, id, op, value)
	return changed || annotationChanged, err
}

func scopedCheckDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a real directory: %s", path)
	}
	return nil
}

const scopedSessionMaxFile = 32 << 20

// Reject symlinks and non-regular files before reading or replacing an index.
func scopedReadFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > scopedSessionMaxFile {
		return nil, fmt.Errorf("invalid session index file: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("session index changed while opening: %s", path)
	}
	data, err := io.ReadAll(io.LimitReader(file, scopedSessionMaxFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > scopedSessionMaxFile {
		return nil, fmt.Errorf("session index too large: %s", path)
	}
	return data, nil
}

func scopedPBFile(path, id, op, value string, projectID ...string) (bool, error) {
	raw, err := scopedReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	updated, changed, err := scopedRewritePB(raw, id, op, value, false, projectID...)
	if err != nil || !changed || bytes.Equal(raw, updated) {
		return false, err
	}
	if err := store.WriteFileAtomically(path, updated, true); err != nil {
		return false, err
	}
	return true, nil
}

func scopedRewritePB(raw []byte, id, op, value string, ide bool, projectID ...string) ([]byte, bool, error) {
	top, err := readSessionProtoFields(raw)
	if err != nil {
		return nil, false, err
	}
	for _, field := range top {
		if field.number == 1 && field.wireType == 2 {
			if _, err := readSessionProtoFields(field.bytes); err != nil {
				return nil, false, err
			}
		}
	}
	var transformErr error
	updated, changed, err := rewriteTopEntries(raw, id, func(entry []sessionProtoField) entryRewrite {
		if op == "delete" {
			return entryRewrite{action: entryActionDelete}
		}
		row := findSessionField(entry, 2, 2)
		if row == nil {
			transformErr = fmt.Errorf("missing session summary")
			return entryRewrite{}
		}
		fields, err := readSessionProtoFields(row.bytes)
		if err != nil {
			transformErr = err
			return entryRewrite{}
		}
		var inner []sessionProtoField
		if ide {
			encoded := findSessionField(fields, 1, 2)
			if encoded == nil {
				transformErr = fmt.Errorf("missing IDE summary")
				return entryRewrite{}
			}
			data, err := decodeSessionBase64Lenient(string(encoded.bytes))
			if err != nil {
				transformErr = err
				return entryRewrite{}
			}
			inner, err = readSessionProtoFields(data)
			if err != nil {
				transformErr = err
				return entryRewrite{}
			}
		} else {
			inner = fields
		}
		var summary []byte
		if op == "title" {
			summary, transformErr = replaceTitleInFieldsStrict(inner, value)
			if transformErr != nil {
				return entryRewrite{}
			}
		} else {
			summary, transformErr = scopedWorkspaceFields(inner, toWorkspaceFileURI(value), existingDirectory(sanitizeSessionWorkspacePath(value)), false, projectID...)
			if transformErr != nil {
				return entryRewrite{}
			}
		}
		if ide {
			codec := &ProtobufCodec{}
			var newRow []byte
			for _, field := range fields {
				if field.number == 1 && field.wireType == 2 {
					newRow = append(newRow, codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary))...)
				} else {
					newRow = append(newRow, field.raw...)
				}
			}
			summary = newRow
		}
		return entryRewrite{action: entryActionReplace, bytes: replaceField2(entry, summary)}
	})
	if err != nil {
		return nil, false, err
	}
	if transformErr != nil {
		return nil, false, transformErr
	}
	return updated, changed, nil
}

// Reuse the existing workspace encoder while carrying forward unknown nested fields.
func scopedWorkspaceFields(fields []sessionProtoField, uri, dir string, metadata bool, projectID ...string) ([]byte, error) {
	codec := &ProtobufCodec{}
	var result []byte
	seen := false
	seenSummaryWorkspace := false
	seenWorkspaceURI := false
	for _, f := range fields {
		if f.wireType == 2 && ((!metadata && (f.number == 9 || f.number == 17)) || (metadata && f.number == 1)) {
			if f.number == 17 {
				nested, err := readSessionProtoFields(f.bytes)
				if err != nil {
					return nil, err
				}
				data, err := scopedWorkspaceFields(nested, uri, dir, true, projectID...)
				if err != nil {
					return nil, err
				}
				result = append(result, codec.EncodeLengthDelimited(17, data)...)
			} else {
				if metadata && seen {
					continue
				}
				if !metadata && f.number == 9 && seenSummaryWorkspace {
					continue
				}
				old, err := readSessionProtoFields(f.bytes)
				if err != nil {
					return nil, err
				}
				data := buildWorkspaceInfoBytes(uri, dir)
				for _, field := range old {
					if field.number == 3 && field.wireType == 2 {
						git, err := readSessionProtoFields(field.bytes)
						if err != nil {
							return nil, err
						}
						var unknown []byte
						for _, g := range git {
							if (g.number != 1 && g.number != 2) || g.wireType != 2 {
								unknown = append(unknown, g.raw...)
							}
						}
						if len(unknown) > 0 {
							data = append(data, codec.EncodeLengthDelimited(3, unknown)...)
						}
					} else if field.wireType != 2 || field.number < 1 || field.number > 4 {
						data = append(data, field.raw...)
					}
				}
				result = append(result, codec.EncodeLengthDelimited(f.number, data)...)
				if metadata {
					seen = true
				} else if f.number == 9 {
					seenSummaryWorkspace = true
				}
			}
		} else if metadata && f.number == 7 && f.wireType == 2 {
			if seenWorkspaceURI {
				continue
			}
			result = append(result, codec.EncodeStringField(7, uri)...)
			seenWorkspaceURI = true
		} else if metadata && f.wireType == 2 && len(projectID) > 0 && (f.number == 18 || f.number == 19) {
			// Explicit migration replaces every old project ID and discards the old environment.
			continue
		} else if metadata && f.number == 18 && f.wireType == 2 && string(f.bytes) == "outside-of-project" {
			// 未指定 projectID 时保留原有的游离会话标记清理行为。
			continue
		} else {
			result = append(result, f.raw...)
		}
	}
	if metadata {
		if !seen {
			result = append(result, codec.EncodeLengthDelimited(1, buildWorkspaceInfoBytes(uri, dir))...)
		}
		if !seenWorkspaceURI {
			result = append(result, codec.EncodeStringField(7, uri)...)
		}
		if len(projectID) > 0 && projectID[0] != "" {
			result = append(result, codec.EncodeStringField(18, projectID[0])...)
		}
	} else {
		if !seenSummaryWorkspace {
			result = append(result, codec.EncodeLengthDelimited(9, buildWorkspaceInfoBytes(uri, dir))...)
		}
		if findSessionField(fields, 17, 2) == nil {
			data, err := scopedWorkspaceFields(nil, uri, dir, true, projectID...)
			if err != nil {
				return nil, err
			}
			result = append(result, codec.EncodeLengthDelimited(17, data)...)
		}
	}
	return result, nil
}

func scopedCheckDBFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid session database: %s", path)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid session database sidecar: %s", path+suffix)
		}
	}
	return nil
}

func scopedStateDB(path, id, op, value string, projectID ...string) (bool, error) {
	if op == "workspace" {
		if !session.IsValidSessionID(id) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return false, fmt.Errorf("invalid session ID or state database path")
		}
		if err := scopedCheckDir(filepath.Dir(path)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
	}
	if err := scopedCheckDBFile(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/"), RawQuery: "mode=rw&_pragma=busy_timeout(3000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return false, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT key, length(CAST(value AS BLOB)), CASE WHEN length(CAST(value AS BLOB)) <= ? THEN value END FROM ItemTable WHERE key LIKE '%trajectorySummaries%' OR key LIKE '%prioritizedTrajectories%'", scopedSessionMaxFile)
	if err != nil {
		return false, err
	}
	type item struct{ key, value string }
	var items []item
	for rows.Next() {
		var v item
		var size sql.NullInt64
		var value sql.NullString
		if err := rows.Scan(&v.key, &size, &value); err != nil {
			rows.Close()
			return false, err
		}
		if !size.Valid || size.Int64 > scopedSessionMaxFile || !value.Valid {
			rows.Close()
			return false, fmt.Errorf("invalid IDE summary: %s", v.key)
		}
		v.value = value.String
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, err
	}
	changed := false
	for _, v := range items {
		if strings.TrimSpace(v.value) == "" {
			continue
		}
		raw, err := decodeSessionBase64Lenient(v.value)
		if err != nil {
			return false, fmt.Errorf("decode %s: %w", v.key, err)
		}
		updated, modified, err := scopedRewritePB(raw, id, op, value, true, projectID...)
		if err != nil {
			return false, fmt.Errorf("rewrite %s: %w", v.key, err)
		}
		if !modified || bytes.Equal(raw, updated) {
			continue
		}
		if _, err := tx.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", base64.StdEncoding.EncodeToString(updated), v.key); err != nil {
			return false, err
		}
		changed = true
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return changed, nil
}

func scopedAnnotation(root, id, op, value string) (bool, error) {
	dir := filepath.Join(root, "annotations")
	if err := scopedCheckDir(dir); err != nil {
		if !errors.Is(err, os.ErrNotExist) || op != "title" {
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return false, err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return false, err
		}
		if err := scopedCheckDir(dir); err != nil {
			return false, err
		}
	}
	path := filepath.Join(dir, id+".pbtxt")
	raw, err := scopedReadFile(path)
	if errors.Is(err, os.ErrNotExist) && op == "title" {
		raw, err = nil, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if op == "delete" {
		if err := os.Remove(path); err != nil {
			return false, err
		}
		return true, nil
	}
	escaped := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(value)
	token := "title: \"" + escaped + "\""
	updated := string(raw)
	if pbtxtTitleRegex.Match(raw) {
		updated = pbtxtTitleRegex.ReplaceAllStringFunc(updated, func(string) string { return token })
	} else {
		updated = token + "\n" + updated
	}
	if updated == string(raw) {
		return false, nil
	}
	if err := store.WriteFileAtomically(path, []byte(updated), true); err != nil {
		return false, err
	}
	return true, nil
}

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
			var entry json.RawMessage
			if !session.DecodeCLIHistoryLine(text, &entry) {
				return false, fmt.Errorf("invalid CLI history entry")
			}
			var object map[string]json.RawMessage
			if err := json.Unmarshal(entry, &object); err == nil && object != nil {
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

// BroadcastConversationAnnotationsForHost sends a title refresh only to the confirmed host.
func (c *ConnectRPCHandler) BroadcastConversationAnnotationsForHost(ctx context.Context, id, title string, target model.HostType) (int, error) {
	if !session.IsValidSessionID(id) {
		return 0, fmt.Errorf("invalid session ID")
	}
	if target == model.HostTypeVSCode {
		target = model.HostTypeExtension
	}
	switch target {
	case model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI:
	default:
		return 0, fmt.Errorf("unsupported title notification host %q", target)
	}
	candidates, err := c.discoverLanguageServers(ctx, target)
	if err != nil {
		return 0, err
	}
	selected := candidates[:0]
	for _, candidate := range candidates {
		if candidate.HostType == target {
			selected = append(selected, candidate)
		}
	}
	return c.broadcastSessionRPC(ctx, selected, "UpdateConversationAnnotations", map[string]any{
		"cascade_id": id, "annotations": map[string]string{"title": title}, "merge_annotations": true,
	})
}

// BroadcastDeleteCascadeForHost sends the existing delete RPC only to confirmed
// language servers of the selected host. Individual failures are reported even
// when another endpoint or the annotation fallback succeeds.
func (c *ConnectRPCHandler) BroadcastDeleteCascadeForHost(ctx context.Context, id string, target model.HostType) (int, error) {
	if !session.IsValidSessionID(id) {
		return 0, fmt.Errorf("invalid session ID")
	}
	if target == model.HostTypeVSCode {
		target = model.HostTypeExtension
	}
	switch target {
	case model.HostTypeApp, model.HostTypeIDE, model.HostTypeExtension, model.HostTypeCLI:
	default:
		return 0, fmt.Errorf("unsupported delete notification host %q", target)
	}
	candidates, err := c.discoverLanguageServers(ctx, target)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	c.pruneEndpointCache(now)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var delivered int
	var failures []error
	for _, candidate := range candidates {
		if candidate.HostType != target {
			continue
		}
		wg.Add(1)
		go func(cand LSCandidate) {
			defer wg.Done()
			endpoint, err := c.verifiedCachedEndpoint(ctx, cand, now)
			if err == nil && endpoint == nil {
				endpoint, err = c.ResolveActiveEndpoint(ctx, cand)
				if err == nil {
					c.mu.Lock()
					c.endpointCache[cand.PID] = *endpoint
					c.mu.Unlock()
				}
			}
			if err == nil {
				err = c.sendConnectRPC(ctx, endpoint.Protocol, endpoint.Port, endpoint.CSRFToken, "DeleteCascadeTrajectory", map[string]any{"cascade_id": id})
				if err != nil {
					fallbackErr := c.sendConnectRPC(ctx, endpoint.Protocol, endpoint.Port, endpoint.CSRFToken, "UpdateConversationAnnotations", map[string]any{
						"cascade_id": id, "annotations": map[string]string{"title": ""}, "merge_annotations": false,
					})
					if fallbackErr == nil {
						err = fmt.Errorf("DeleteCascadeTrajectory failed; annotation fallback sent: %w", err)
					} else {
						err = errors.Join(err, fmt.Errorf("annotation fallback failed: %w", fallbackErr))
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, fmt.Errorf("PID %d: %w", cand.PID, err))
			} else {
				delivered++
			}
		}(candidate)
	}
	wg.Wait()
	return delivered, errors.Join(append(failures, ctx.Err())...)
}

// UpdateSessionDatabaseWorkspace 更新指定根目录下 conversations/<id>.db 中已有的 trajectory_metadata_blob。
// 显式传入 projectID 时替换 project_id（空串表示清除）并清除 environment_id；省略时沿用原有行为。
func UpdateSessionDatabaseWorkspace(rootDir, sessionID, workspacePath string, projectID ...string) (bool, error) {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()
	session.ConversationFilesMu.RLock()
	defer session.ConversationFilesMu.RUnlock()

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

	u := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=rw&_pragma=busy_timeout(3000)",
	}
	db, err := sql.Open("sqlite", u.String())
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
	fields, err := readSessionProtoFields(existingBlob)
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

// ReadScopedAppSessionSummary 从 agyhub_summaries_proto.pb 中读取指定会话的 CascadeTrajectorySummary 二进制记录。
func ReadScopedAppSessionSummary(rootDir, sessionID string) []byte {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()

	if !session.IsValidSessionID(sessionID) || !filepath.IsAbs(rootDir) {
		return nil
	}
	raw, err := scopedReadFile(filepath.Join(rootDir, "agyhub_summaries_proto.pb"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	top, err := readSessionProtoFields(raw)
	if err != nil {
		return nil
	}
	for _, field := range top {
		if field.number != 1 || field.wireType != 2 {
			continue
		}
		entry, err := readSessionProtoFields(field.bytes)
		if err != nil {
			continue
		}
		key := findSessionField(entry, 1, 2)
		val := findSessionField(entry, 2, 2)
		if key != nil && val != nil && string(key.bytes) == sessionID && len(val.bytes) > 0 {
			return append([]byte(nil), val.bytes...)
		}
	}
	return nil
}

// SyncHostStateDBTitle 只更新已存在的宿主会话索引，不创建其他宿主的标题副本。
func SyncHostStateDBTitle(path, id, title string) (bool, error) {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()
	if !session.IsValidSessionID(id) || !filepath.IsAbs(path) {
		return false, fmt.Errorf("invalid session ID or state database path")
	}
	return scopedStateDB(path, id, "title", title)
}

// SyncHostStateDBWorkspace 更新指定 state.vscdb 路径下的会话工作区记录。
// 显式传入 projectID 时替换 project_id（空串表示清除）并清除 environment_id。
func SyncHostStateDBWorkspace(path, id, workspace string, projectID ...string) (bool, error) {
	scopedSessionIndexMu.Lock()
	defer scopedSessionIndexMu.Unlock()
	return scopedStateDB(path, id, "workspace", workspace, projectID...)
}

// RewriteSessionRawSummary 改写 conversation_summaries.db 中 raw_summary 二进制 protobuf blob 的工作区字段。
// 显式传入 projectID 时同样更新嵌套 metadata 的 project_id 并清除 environment_id。
func RewriteSessionRawSummary(rawSummary []byte, workspacePath string, projectID ...string) ([]byte, error) {
	if len(rawSummary) == 0 {
		return nil, nil
	}
	fields, err := readSessionProtoFields(rawSummary)
	if err != nil {
		return nil, err
	}
	sanitizedDir := existingDirectory(sanitizeSessionWorkspacePath(workspacePath))
	uri := toWorkspaceFileURI(workspacePath)
	return scopedWorkspaceFields(fields, uri, sanitizedDir, false, projectID...)
}
