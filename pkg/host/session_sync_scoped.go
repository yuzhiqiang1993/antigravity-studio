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
func MoveScopedSessionIndexWorkspace(scope ScopedSessionIndex, id, workspace string) (bool, error) {
	return mutateScopedSessionIndex(scope, id, "workspace", workspace)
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

func mutateScopedSessionIndex(scope ScopedSessionIndex, id, op, value string) (bool, error) {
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
		changed, err = scopedPBFile(filepath.Join(scope.RootDir, "agyhub_summaries_proto.pb"), id, op, value)
	case model.SessionSourceCLI:
		return scopedCLIFile(filepath.Join(scope.RootDir, "history.jsonl"), id, op, value)
	case model.SessionSourceIDE:
		changed, err = scopedStateDB(scope.IDEStateDB, id, op, value)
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

func scopedPBFile(path, id, op, value string) (bool, error) {
	raw, err := scopedReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	updated, changed, err := scopedRewritePB(raw, id, op, value, false)
	if err != nil || !changed || bytes.Equal(raw, updated) {
		return false, err
	}
	if err := store.WriteFileAtomically(path, updated, true); err != nil {
		return false, err
	}
	return true, nil
}

func scopedRewritePB(raw []byte, id, op, value string, ide bool) ([]byte, bool, error) {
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
			summary = replaceTitleInFields(inner, value)
		} else {
			summary, transformErr = scopedWorkspaceFields(inner, toWorkspaceFileURI(value), existingDirectory(sanitizeSessionWorkspacePath(value)), false)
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
func scopedWorkspaceFields(fields []sessionProtoField, uri, dir string, metadata bool) ([]byte, error) {
	codec := &ProtobufCodec{}
	var result []byte
	seen := false
	for _, f := range fields {
		if f.wireType == 2 && ((!metadata && (f.number == 9 || f.number == 17)) || (metadata && f.number == 1)) {
			if f.number == 17 {
				nested, err := readSessionProtoFields(f.bytes)
				if err != nil {
					return nil, err
				}
				data, err := scopedWorkspaceFields(nested, uri, dir, true)
				if err != nil {
					return nil, err
				}
				result = append(result, codec.EncodeLengthDelimited(17, data)...)
			} else {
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
			}
			if metadata {
				seen = true
			}
		} else if metadata && f.number == 7 && f.wireType == 2 {
			result = append(result, codec.EncodeStringField(7, uri)...)
		} else {
			result = append(result, f.raw...)
		}
	}
	if metadata {
		if !seen {
			result = append(result, codec.EncodeLengthDelimited(1, buildWorkspaceInfoBytes(uri, dir))...)
		}
		if findSessionField(fields, 7, 2) == nil {
			result = append(result, codec.EncodeStringField(7, uri)...)
		}
	} else {
		if findSessionField(fields, 9, 2) == nil {
			result = append(result, codec.EncodeLengthDelimited(9, buildWorkspaceInfoBytes(uri, dir))...)
		}
		if findSessionField(fields, 17, 2) == nil {
			result = append(result, codec.EncodeLengthDelimited(17, updateTrajectoryMetadataBlob(nil, uri, dir))...)
		}
	}
	return result, nil
}

func scopedStateDB(path, id, op, value string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("invalid IDE database: %s", path)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("invalid IDE database sidecar: %s", path+suffix)
		}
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
		updated, modified, err := scopedRewritePB(raw, id, op, value, true)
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
