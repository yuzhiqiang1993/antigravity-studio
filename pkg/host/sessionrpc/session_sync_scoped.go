package sessionrpc

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var pbtxtTitleRegex = regexp.MustCompile(`title:\s*"(?:\\.|[^"\\])*"`)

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
	top, err := statedb.ReadSessionProtoFields(raw)
	if err != nil {
		return nil, false, err
	}
	for _, field := range top {
		if field.Number == 1 && field.WireType == 2 {
			if _, err := statedb.ReadSessionProtoFields(field.Bytes); err != nil {
				return nil, false, err
			}
		}
	}
	var transformErr error
	updated, changed, err := statedb.RewriteTopEntries(raw, id, func(entry []statedb.SessionProtoField) statedb.EntryRewrite {
		if op == "delete" {
			return statedb.EntryRewrite{Action: statedb.EntryActionDelete}
		}
		row := statedb.FindSessionField(entry, 2, 2)
		if row == nil {
			transformErr = fmt.Errorf("missing session summary")
			return statedb.EntryRewrite{}
		}
		fields, err := statedb.ReadSessionProtoFields(row.Bytes)
		if err != nil {
			transformErr = err
			return statedb.EntryRewrite{}
		}
		var inner []statedb.SessionProtoField
		if ide {
			encoded := statedb.FindSessionField(fields, 1, 2)
			if encoded == nil {
				transformErr = fmt.Errorf("missing IDE summary")
				return statedb.EntryRewrite{}
			}
			data, err := statedb.DecodeSessionBase64Lenient(string(encoded.Bytes))
			if err != nil {
				transformErr = err
				return statedb.EntryRewrite{}
			}
			inner, err = statedb.ReadSessionProtoFields(data)
			if err != nil {
				transformErr = err
				return statedb.EntryRewrite{}
			}
		} else {
			inner = fields
		}
		var summary []byte
		if op == "title" {
			summary, transformErr = statedb.ReplaceTitleInFieldsStrict(inner, value)
			if transformErr != nil {
				return statedb.EntryRewrite{}
			}
		} else {
			summary, transformErr = scopedWorkspaceFields(inner, toWorkspaceFileURI(value), existingDirectory(sanitizeSessionWorkspacePath(value)), false, projectID...)
			if transformErr != nil {
				return statedb.EntryRewrite{}
			}
		}
		if ide {
			codec := &statedb.ProtobufCodec{}
			var newRow []byte
			for _, field := range fields {
				if field.Number == 1 && field.WireType == 2 {
					newRow = append(newRow, codec.EncodeStringField(1, base64.StdEncoding.EncodeToString(summary))...)
				} else {
					newRow = append(newRow, field.Raw...)
				}
			}
			summary = newRow
		}
		return statedb.EntryRewrite{Action: statedb.EntryActionReplace, Bytes: statedb.ReplaceField2(entry, summary)}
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
func scopedWorkspaceFields(fields []statedb.SessionProtoField, uri, dir string, metadata bool, projectID ...string) ([]byte, error) {
	codec := &statedb.ProtobufCodec{}
	var result []byte
	seen := false
	seenSummaryWorkspace := false
	seenWorkspaceURI := false
	for _, f := range fields {
		if f.WireType == 2 && ((!metadata && (f.Number == 9 || f.Number == 17)) || (metadata && f.Number == 1)) {
			if f.Number == 17 {
				nested, err := statedb.ReadSessionProtoFields(f.Bytes)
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
				if !metadata && f.Number == 9 && seenSummaryWorkspace {
					continue
				}
				old, err := statedb.ReadSessionProtoFields(f.Bytes)
				if err != nil {
					return nil, err
				}
				data := buildWorkspaceInfoBytes(uri, dir)
				for _, field := range old {
					if field.Number == 3 && field.WireType == 2 {
						git, err := statedb.ReadSessionProtoFields(field.Bytes)
						if err != nil {
							return nil, err
						}
						var unknown []byte
						for _, g := range git {
							if (g.Number != 1 && g.Number != 2) || g.WireType != 2 {
								unknown = append(unknown, g.Raw...)
							}
						}
						if len(unknown) > 0 {
							data = append(data, codec.EncodeLengthDelimited(3, unknown)...)
						}
					} else if field.WireType != 2 || field.Number < 1 || field.Number > 4 {
						data = append(data, field.Raw...)
					}
				}
				result = append(result, codec.EncodeLengthDelimited(f.Number, data)...)
				if metadata {
					seen = true
				} else if f.Number == 9 {
					seenSummaryWorkspace = true
				}
			}
		} else if metadata && f.Number == 7 && f.WireType == 2 {
			if seenWorkspaceURI {
				continue
			}
			result = append(result, codec.EncodeStringField(7, uri)...)
			seenWorkspaceURI = true
		} else if metadata && f.WireType == 2 && len(projectID) > 0 && (f.Number == 18 || f.Number == 19) {
			// Explicit migration replaces every old project ID and discards the old environment.
			continue
		} else if metadata && f.Number == 18 && f.WireType == 2 && string(f.Bytes) == "outside-of-project" {
			// 未指定 projectID 时保留原有的游离会话标记清理行为。
			continue
		} else {
			result = append(result, f.Raw...)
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
		if statedb.FindSessionField(fields, 17, 2) == nil {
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

func openScopedRWDatabase(dbPath string) (*sql.DB, error) {
	u := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=rw&_pragma=busy_timeout(3000)",
	}
	return sql.Open("sqlite", u.String())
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
	db, err := openScopedRWDatabase(path)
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
		raw, err := statedb.DecodeSessionBase64Lenient(v.value)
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
