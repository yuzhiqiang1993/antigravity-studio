package service

import (
	"bufio"
	"context"
	"database/sql"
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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	maxSessionStateBytes = 16 << 20
	maxSessionStateTotal = 64 << 20
	maxSessionWorkspaces = 1024
	layoutKeyPrefix      = "antigravity-multi-conversation-layout-v3-"
)

type workspaceStateCacheEntry struct {
	mtimeNano  int64
	size       int64
	stateBytes int64
	sessionIDs []string
	invalid    bool
}

var (
	workspaceStateCacheMu sync.RWMutex
	workspaceStateCache   = make(map[string]workspaceStateCacheEntry)
)

type sessionReferences struct {
	byID       map[string]map[string]bool
	stateBytes int64
	incomplete bool
	captureIDs *[]string
}

func (r *sessionReferences) add(id, source string) {
	id = strings.TrimSpace(id)
	if !session.IsValidSessionID(id) {
		return
	}
	if r.byID[id] == nil {
		r.byID[id] = make(map[string]bool)
	}
	r.byID[id][source] = true
	if r.captureIDs != nil {
		*r.captureIDs = append(*r.captureIDs, id)
	}
}

func (s *StudioService) collectSessionReferences(parentCtx ...context.Context) sessionReferences {
	return s.collectSessionReferencesWithSummaries(nil, parentCtx...)
}

func (s *StudioService) collectSessionReferencesWithSummaries(summaries map[string]map[string]appSessionRow, parentCtx ...context.Context) sessionReferences {
	r := sessionReferences{byID: make(map[string]map[string]bool)}
	baseCtx := context.Background()
	if len(parentCtx) > 0 && parentCtx[0] != nil {
		baseCtx = parentCtx[0]
	}
	ctx, cancel := context.WithTimeout(baseCtx, 10*time.Second)
	defer cancel()
	for _, spec := range []struct {
		hostType model.HostType
		source   string
	}{
		{model.HostTypeIDE, model.SessionSourceIDE},
		{model.HostTypeVSCode, model.SessionSourceVSCode},
	} {
		path, err := host.ResolveStateDbPath(spec.hostType)
		if err != nil {
			r.incomplete = true
			continue
		}
		paths := []string{path}
		if spec.hostType == model.HostTypeVSCode {
			codeDir := filepath.Dir(filepath.Dir(filepath.Dir(path)))
			paths = append(paths, filepath.Join(filepath.Dir(codeDir), "Code - Insiders", "User", "globalStorage", "state.vscdb"))
		}
		for _, statePath := range paths {
			if err := r.readStateDB(ctx, statePath, spec.source, false); err != nil {
				r.incomplete = true
			}
			workspaceDir := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage")
			entries, err := os.ReadDir(workspaceDir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				r.incomplete = true
				continue
			}
			if len(entries) > maxSessionWorkspaces {
				r.incomplete = true
				entries = entries[:maxSessionWorkspaces]
			}
			for _, entry := range entries {
				if ctx.Err() != nil {
					r.incomplete = true
					break
				}
				if !entry.IsDir() {
					continue
				}
				if err := r.readStateDB(ctx, filepath.Join(workspaceDir, entry.Name(), "state.vscdb"), spec.source, true); err != nil {
					r.incomplete = true
				}
			}
		}
	}
	for _, root := range s.sessionRoots() {
		if ctx.Err() != nil {
			r.incomplete = true
			break
		}
		if root.sourceType == model.SessionSourceCLI {
			if err := r.readCLIHistory(ctx, filepath.Join(root.rootDir, "history.jsonl")); err != nil {
				r.incomplete = true
			}
			dbPath := filepath.Join(root.rootDir, "conversation_summaries.db")
			rows, loaded := summaries[dbPath]
			var err error
			if !loaded {
				rows, err = s.loadAppSessionRows(dbPath)
				if err == nil && summaries != nil {
					summaries[dbPath] = rows
				}
			}
			if err == nil {
				for id := range rows {
					r.add(id, model.SessionSourceCLI)
				}
			}
		}
	}
	return r
}

func (s *StudioService) collectSessionReferencesContext(ctx context.Context) sessionReferences {
	return s.collectSessionReferences(ctx)
}

// SQLite must see the live WAL; immutable=1 would silently ignore uncheckpointed writes.
func (r *sessionReferences) readStateDB(ctx context.Context, path, source string, workspace bool) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid state database")
	}

	if workspace {
		workspaceStateCacheMu.RLock()
		cached, ok := workspaceStateCache[path]
		workspaceStateCacheMu.RUnlock()
		if ok && cached.mtimeNano == info.ModTime().UnixNano() && cached.size == info.Size() {
			if r.stateBytes+cached.stateBytes > maxSessionStateTotal {
				return fmt.Errorf("session state size budget exceeded")
			}
			r.stateBytes += cached.stateBytes
			for _, id := range cached.sessionIDs {
				r.add(id, source)
			}
			if cached.invalid {
				return fmt.Errorf("invalid session state")
			}
			return nil
		}
	}

	var captured []string
	prevCapture := r.captureIDs
	if workspace {
		r.captureIDs = &captured
	}
	startBytes := r.stateBytes

	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}
	uri.RawQuery = "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)"
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		if workspace {
			r.captureIDs = prevCapture
		}
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT key, length(CAST(value AS BLOB)),
		CASE WHEN length(CAST(value AS BLOB)) <= ? THEN value END FROM ItemTable
		WHERE key = ? OR (? AND (key LIKE '%trajectorySummaries%' OR key LIKE '%prioritizedTrajectories%'))`,
		maxSessionStateBytes, "google.google-antigravity", source == model.SessionSourceIDE)
	if err != nil {
		if workspace {
			r.captureIDs = prevCapture
		}
		return err
	}
	defer rows.Close()
	invalid := false
	for rows.Next() {
		var key string
		var size sql.NullInt64
		var raw sql.NullString
		if err := rows.Scan(&key, &size, &raw); err != nil {
			invalid = true
			continue
		}
		if !size.Valid || !raw.Valid || size.Int64 < 0 || size.Int64 > maxSessionStateBytes || r.stateBytes+size.Int64 > maxSessionStateTotal {
			invalid = true
			continue
		}
		r.stateBytes += size.Int64
		if key == "google.google-antigravity" {
			if err := r.readExtensionState(raw.String, source, workspace); err != nil {
				invalid = true
			}
		} else if strings.TrimSpace(raw.String) != "" {
			ids, err := session.DecodeTrajectorySummaryIDs(raw.String)
			for _, id := range ids {
				r.add(id, source)
			}
			if err != nil {
				invalid = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		if workspace {
			r.captureIDs = prevCapture
		}
		return err
	}

	if workspace {
		r.captureIDs = prevCapture
		bytesRead := r.stateBytes - startBytes
		workspaceStateCacheMu.Lock()
		if len(workspaceStateCache) > 4096 {
			clear(workspaceStateCache)
		}
		workspaceStateCache[path] = workspaceStateCacheEntry{
			mtimeNano:  info.ModTime().UnixNano(),
			size:       info.Size(),
			stateBytes: bytesRead,
			sessionIDs: captured,
			invalid:    invalid,
		}
		workspaceStateCacheMu.Unlock()
	}

	if invalid {
		return fmt.Errorf("invalid session state")
	}
	return nil
}

func (r *sessionReferences) readExtensionState(raw, source string, workspace bool) error {
	var state map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &state); err != nil || state == nil {
		return fmt.Errorf("invalid extension state")
	}
	invalid := false
	if workspace {
		if value, ok := state["lastConversationId"]; ok && string(value) != "null" {
			var id string
			if err := json.Unmarshal(value, &id); err != nil {
				invalid = true
			} else {
				r.add(id, source)
			}
		}
	}
	storage, ok := state["antigravity-storage"]
	if !ok {
		if invalid {
			return fmt.Errorf("invalid last conversation id")
		}
		return nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(storage, &entries); err != nil || entries == nil {
		return fmt.Errorf("invalid antigravity storage")
	}
	for key, value := range entries {
		if !strings.HasPrefix(key, layoutKeyPrefix) || key == layoutKeyPrefix+"index" {
			continue
		}
		// The extension's storage API stores layout JSON as a string.
		var encoded string
		if err := json.Unmarshal(value, &encoded); err == nil {
			value = json.RawMessage(encoded)
		}
		var layout struct {
			Root json.RawMessage `json:"rootNode"`
		}
		if err := json.Unmarshal(value, &layout); err != nil || len(layout.Root) == 0 {
			invalid = true
			continue
		}
		if err := r.readLayoutNode(layout.Root, source, 0); err != nil {
			invalid = true
		}
	}
	if invalid {
		return fmt.Errorf("invalid session layout")
	}
	return nil
}

func (r *sessionReferences) readLayoutNode(raw json.RawMessage, source string, depth int) error {
	if depth > 128 {
		return fmt.Errorf("session layout too deep")
	}
	var node struct {
		Type      string            `json:"type"`
		CascadeID string            `json:"cascadeId"`
		Children  []json.RawMessage `json:"children"`
	}
	if err := json.Unmarshal(raw, &node); err != nil {
		return err
	}
	switch node.Type {
	case "pane":
		if node.CascadeID == "" {
			return fmt.Errorf("missing cascade id")
		}
		if node.CascadeID != "_new" {
			r.add(node.CascadeID, source)
		}
	case "split":
		if len(node.Children) == 0 {
			return fmt.Errorf("missing layout children")
		}
		invalid := false
		for _, child := range node.Children {
			if err := r.readLayoutNode(child, source, depth+1); err != nil {
				invalid = true
			}
		}
		if invalid {
			return fmt.Errorf("invalid layout child")
		}
	default:
		return fmt.Errorf("unknown layout node")
	}
	return nil
}

func (r *sessionReferences) readCLIHistory(ctx context.Context, path string) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid CLI history")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid CLI history")
	}
	// Scan a fixed snapshot so an actively appended history cannot keep the read open indefinitely.
	scanner := bufio.NewScanner(io.NewSectionReader(f, 0, info.Size()))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	invalid := false
	for scanner.Scan() {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		var raw json.RawMessage
		if !session.DecodeCLIHistoryLine(scanner.Text(), &raw) {
			invalid = true
			continue
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
			continue
		}
		var id string
		if value, exists := entry["conversationId"]; exists {
			if err := json.Unmarshal(value, &id); err != nil {
				invalid = true
				continue
			}
		}
		if id == "" {
			if value, exists := entry["sessionId"]; exists {
				if err := json.Unmarshal(value, &id); err != nil {
					invalid = true
					continue
				}
			}
		}
		r.add(id, model.SessionSourceCLI)
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	current, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("CLI history changed during scan")
	}
	if invalid {
		return fmt.Errorf("invalid CLI history")
	}
	return nil
}
