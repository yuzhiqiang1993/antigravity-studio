package statedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	_ "modernc.org/sqlite"
)

const (
	MaxSessionStateBytes = 16 << 20
	MaxSessionStateTotal = 64 << 20
	MaxSessionWorkspaces = 1024
	LayoutKeyPrefix      = "antigravity-multi-conversation-layout-v3-"
)

// StateRefCacheEntry 缓存单个 state.vscdb（含 WAL）解析出的会话引用摘要。
type StateRefCacheEntry struct {
	MtimeNano    int64
	Size         int64
	WalMtimeNano int64
	WalSize      int64
	StateBytes   int64
	SessionIDs   []string
	Invalid      bool
}

// StateRefCache 为 state.vscdb 会话引用扫描提供零值可用的线程安全缓存。
type StateRefCache struct {
	mu      sync.RWMutex
	entries map[string]StateRefCacheEntry
}

func (c *StateRefCache) Get(key string) (StateRefCacheEntry, bool) {
	if c == nil {
		return StateRefCacheEntry{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.entries == nil {
		return StateRefCacheEntry{}, false
	}
	entry, ok := c.entries[key]
	return entry, ok
}

func (c *StateRefCache) Put(key string, entry StateRefCacheEntry) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]StateRefCacheEntry)
	}
	if len(c.entries) > 4096 {
		clear(c.entries)
	}
	c.entries[key] = entry
	c.mu.Unlock()
}

func (c *StateRefCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.entries != nil {
		clear(c.entries)
	}
	c.mu.Unlock()
}

// HostSessionReferencesResult 汇总 IDE 与 VS Code（含 Stable 与 Insiders）状态库引用结果。
type HostSessionReferencesResult struct {
	ByID       map[string]map[string]bool
	Incomplete bool
}

// CollectHostStateReferences 扫描 IDE 与 VS Code（Stable + Insiders）全局及工作区 state.vscdb 中的会话引用。
func CollectHostStateReferences(ctx context.Context, cache *StateRefCache) HostSessionReferencesResult {
	c := hostStateCollector{
		byID:  make(map[string]map[string]bool),
		cache: cache,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for _, spec := range []struct {
		hostType model.HostType
		source   string
	}{
		{model.HostTypeIDE, model.SessionSourceIDE},
		{model.HostTypeVSCode, model.SessionSourceVSCode},
	} {
		paths, err := resolveHostStateDBPaths(spec.hostType)
		if err != nil {
			c.incomplete = true
			continue
		}
		for _, statePath := range paths {
			c.scanHostStateRoot(ctx, statePath, spec.source)
		}
	}
	return HostSessionReferencesResult{
		ByID:       c.byID,
		Incomplete: c.incomplete,
	}
}

func resolveHostStateDBPaths(hostType model.HostType) ([]string, error) {
	path, err := ResolveStateDbPath(hostType)
	if err != nil {
		return nil, err
	}
	paths := []string{path}
	if hostType == model.HostTypeVSCode {
		codeDir := filepath.Dir(filepath.Dir(filepath.Dir(path)))
		paths = append(paths, filepath.Join(filepath.Dir(codeDir), "Code - Insiders", "User", "globalStorage", "state.vscdb"))
	}
	return paths, nil
}

func (c *hostStateCollector) scanHostStateRoot(ctx context.Context, statePath, source string) {
	if err := c.readHostStateDB(ctx, statePath, source, false); err != nil {
		c.incomplete = true
	}
	workspaceDir := filepath.Join(filepath.Dir(filepath.Dir(statePath)), "workspaceStorage")
	entries, err := os.ReadDir(workspaceDir)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		c.incomplete = true
		return
	}
	if len(entries) > MaxSessionWorkspaces {
		c.incomplete = true
		entries = entries[:MaxSessionWorkspaces]
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			c.incomplete = true
			break
		}
		if !entry.IsDir() {
			continue
		}
		if err := c.readHostStateDB(ctx, filepath.Join(workspaceDir, entry.Name(), "state.vscdb"), source, true); err != nil {
			c.incomplete = true
		}
	}
}

type hostStateCollector struct {
	byID       map[string]map[string]bool
	stateBytes int64
	incomplete bool
	captureIDs *[]string
	cache      *StateRefCache
}

func (c *hostStateCollector) add(id, source string) {
	id = strings.TrimSpace(id)
	if !session.IsValidSessionID(id) {
		return
	}
	if c.byID[id] == nil {
		c.byID[id] = make(map[string]bool)
	}
	c.byID[id][source] = true
	if c.captureIDs != nil {
		*c.captureIDs = append(*c.captureIDs, id)
	}
}

func statOptionalFileStamp(path string) (int64, int64) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return 0, 0
	}
	return fi.ModTime().UnixNano(), fi.Size()
}

func openStateDBReadOnly(dbPath string) (*sql.DB, error) {
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)",
	}
	return sql.Open("sqlite", uri.String())
}

// SQLite must see the live WAL; immutable=1 would silently ignore uncheckpointed writes.
func (c *hostStateCollector) readHostStateDB(ctx context.Context, path, source string, workspace bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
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

	walMtimeNano, walSize := statOptionalFileStamp(path + "-wal")
	cacheKey := fmt.Sprintf("%s|src=%s|ws=%t", path, source, workspace)
	if c.cache != nil {
		if cached, ok := c.cache.Get(cacheKey); ok &&
			cached.MtimeNano == info.ModTime().UnixNano() &&
			cached.Size == info.Size() &&
			cached.WalMtimeNano == walMtimeNano &&
			cached.WalSize == walSize {
			if err := ctx.Err(); err != nil {
				return err
			}
			if c.stateBytes+cached.StateBytes > MaxSessionStateTotal {
				return fmt.Errorf("session state size budget exceeded")
			}
			c.stateBytes += cached.StateBytes
			for _, id := range cached.SessionIDs {
				c.add(id, source)
			}
			if cached.Invalid {
				return fmt.Errorf("invalid session state")
			}
			return nil
		}
	}

	var captured []string
	prevCapture := c.captureIDs
	c.captureIDs = &captured
	restoreCapture := func() {
		c.captureIDs = prevCapture
		if prevCapture != nil && len(captured) > 0 {
			*prevCapture = append(*prevCapture, captured...)
		}
	}
	startBytes := c.stateBytes

	db, err := openStateDBReadOnly(path)
	if err != nil {
		restoreCapture()
		return err
	}
	defer db.Close()

	invalid, err := c.scanHostStateDBRows(ctx, db, source, workspace)
	restoreCapture()
	if err != nil {
		return err
	}

	bytesRead := c.stateBytes - startBytes
	postWalMtime, postWalSize := statOptionalFileStamp(path + "-wal")
	if c.cache != nil && postWalMtime == walMtimeNano && postWalSize == walSize {
		c.cache.Put(cacheKey, StateRefCacheEntry{
			MtimeNano:    info.ModTime().UnixNano(),
			Size:         info.Size(),
			WalMtimeNano: walMtimeNano,
			WalSize:      walSize,
			StateBytes:   bytesRead,
			SessionIDs:   captured,
			Invalid:      invalid,
		})
	}
	if invalid {
		return fmt.Errorf("invalid session state")
	}
	return nil
}

func (c *hostStateCollector) scanHostStateDBRows(ctx context.Context, db *sql.DB, source string, workspace bool) (bool, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(queryCtx, `SELECT key, length(CAST(value AS BLOB)),
		CASE WHEN length(CAST(value AS BLOB)) <= ? THEN value END FROM ItemTable
		WHERE key = ? OR (? AND (key LIKE '%trajectorySummaries%' OR key LIKE '%prioritizedTrajectories%'))`,
		MaxSessionStateBytes, "google.google-antigravity", source == model.SessionSourceIDE)
	if err != nil {
		return false, err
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
		if !size.Valid || !raw.Valid || size.Int64 < 0 || size.Int64 > MaxSessionStateBytes || c.stateBytes+size.Int64 > MaxSessionStateTotal {
			invalid = true
			continue
		}
		c.stateBytes += size.Int64
		if key == "google.google-antigravity" {
			if err := c.readExtensionState(raw.String, source, workspace); err != nil {
				invalid = true
			}
		} else if strings.TrimSpace(raw.String) != "" {
			ids, err := session.DecodeTrajectorySummaryIDs(raw.String)
			for _, id := range ids {
				c.add(id, source)
			}
			if err != nil {
				invalid = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return invalid, err
	}
	return invalid, nil
}

func (c *hostStateCollector) readExtensionState(raw, source string, workspace bool) error {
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
				c.add(id, source)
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
		if !strings.HasPrefix(key, LayoutKeyPrefix) || key == LayoutKeyPrefix+"index" {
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
		if err := c.readLayoutNode(layout.Root, source, 0); err != nil {
			invalid = true
		}
	}
	if invalid {
		return fmt.Errorf("invalid session layout")
	}
	return nil
}

func (c *hostStateCollector) readLayoutNode(raw json.RawMessage, source string, depth int) error {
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
			c.add(node.CascadeID, source)
		}
	case "split":
		if len(node.Children) == 0 {
			return fmt.Errorf("missing layout children")
		}
		invalid := false
		for _, child := range node.Children {
			if err := c.readLayoutNode(child, source, depth+1); err != nil {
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
