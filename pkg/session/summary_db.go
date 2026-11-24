package session

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var errSkipSummaryTx = errors.New("skip summary transaction")

// SummaryRow 表示宿主 conversation_summaries.db 的目录行投影。
type SummaryRow struct {
	Title       string
	Preview     string
	Source      string
	StepCount   int
	LastModTime string
	Workspaces  []string
}

// SummaryTitleWorkspace 表示汇总库中记录的会话工作区与项目 ID 状态。
type SummaryTitleWorkspace struct {
	WorkspaceURIs []string
	ProjectID     string
	HasProjectID  bool
}

func openSummaryDBReadOnly(dbPath string) (*sql.DB, error) {
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)",
	}
	return sql.Open("sqlite", uri.String())
}

func openSummaryDBReadWrite(dbPath string) (*sql.DB, error) {
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(dbPath), "/"),
		RawQuery: "_pragma=busy_timeout(5000)",
	}
	return sql.Open("sqlite", uri.String())
}

func openSessionSummaryWrite(rootDir string) (*sql.DB, error) {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if err := CheckSessionWritePath(rootDir, dbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return openSummaryDBReadWrite(dbPath)
}

func querySummaryDBColumnsWithErr(db *sql.DB) (map[string]bool, error) {
	cols := make(map[string]bool, 16)
	rows, err := db.Query("PRAGMA table_info(conversation_summaries)")
	if err != nil {
		return cols, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid, notNull, pk int
			name, colType    string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return cols, err
		}
		cols[strings.ToLower(strings.TrimSpace(name))] = true
	}
	return cols, rows.Err()
}

// HasSummaryRow 判断指定根目录下 conversation_summaries 表是否包含给定会话。
func HasSummaryRow(rootDir, sessionID string) bool {
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil || db == nil {
		return false
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(1) FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

// LoadSummaryRows 只读加载 conversation_summaries.db 全表供会话目录解析兜底。
func LoadSummaryRows(dbPath string) (map[string]SummaryRow, error) {
	rows := make(map[string]SummaryRow)
	info, err := os.Stat(dbPath)
	if errors.Is(err, os.ErrNotExist) {
		return rows, nil
	}
	if err != nil {
		return rows, err
	}
	if !info.Mode().IsRegular() {
		return rows, fmt.Errorf("invalid App summary database")
	}
	db, err := openSummaryDBReadOnly(dbPath)
	if err != nil {
		return rows, err
	}
	defer db.Close()

	result, err := db.Query(`SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris, source
	                         FROM conversation_summaries`)
	if err != nil {
		return rows, err
	}
	defer result.Close()

	invalid := false
	for result.Next() {
		var id string
		var title, preview, lastMod, urisJSON, source sql.NullString
		var stepCount sql.NullInt64
		if err := result.Scan(&id, &title, &preview, &stepCount, &lastMod, &urisJSON, &source); err != nil {
			invalid = true
			continue
		}
		row := SummaryRow{
			Title:       title.String,
			Preview:     preview.String,
			Source:      source.String,
			StepCount:   int(stepCount.Int64),
			LastModTime: lastMod.String,
		}
		var uris []string
		if json.Unmarshal([]byte(urisJSON.String), &uris) == nil {
			for _, uri := range uris {
				if cleaned := SanitizeWorkspacePath(uri); cleaned != "" {
					row.Workspaces = append(row.Workspaces, cleaned)
				}
			}
		}
		rows[id] = row
	}
	if err := result.Err(); err != nil {
		return rows, err
	}
	if invalid {
		return rows, fmt.Errorf("invalid App summary row")
	}
	return rows, nil
}

// QuerySummaryTitlesBatch 批量定向查询指定会话 ID 的摘要标题与修改时间。
func QuerySummaryTitlesBatch(dbPath string, ids []string) (map[string]SummaryRow, int64) {
	rowsMap := make(map[string]SummaryRow)
	if len(ids) == 0 || !FileExists(dbPath) {
		return rowsMap, 0
	}
	info, err := os.Stat(dbPath)
	if err != nil || !info.Mode().IsRegular() {
		return rowsMap, 0
	}
	modMs := LatestFileModTimeMillis(dbPath, dbPath+"-wal")
	db, err := openSummaryDBReadOnly(dbPath)
	if err != nil {
		return rowsMap, modMs
	}
	defer db.Close()

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	query := "SELECT conversation_id, title, preview, last_modified_time FROM conversation_summaries WHERE conversation_id IN (" + strings.Join(placeholders, ",") + ")"
	res, err := db.Query(query, args...)
	if err != nil {
		return rowsMap, modMs
	}
	defer res.Close()

	for res.Next() {
		var id string
		var title, preview, lastMod sql.NullString
		if err := res.Scan(&id, &title, &preview, &lastMod); err != nil {
			continue
		}
		rowsMap[id] = SummaryRow{
			Title:       title.String,
			Preview:     preview.String,
			LastModTime: lastMod.String,
		}
	}
	return rowsMap, modMs
}

// QuerySummaryTitle 查询单个会话在汇总库中的当前标题与文件最新修改时间。
func QuerySummaryTitle(dbPath, sessionID string) (string, int64) {
	if !FileExists(dbPath) {
		return "", 0
	}
	modMs := LatestFileModTimeMillis(dbPath, dbPath+"-wal")
	db, err := openSummaryDBReadOnly(dbPath)
	if err != nil {
		return "", modMs
	}
	defer db.Close()
	var title sql.NullString
	if err := db.QueryRow("SELECT title FROM conversation_summaries WHERE conversation_id = ? LIMIT 1", sessionID).Scan(&title); err == nil && title.Valid {
		return strings.TrimSpace(title.String), modMs
	}
	return "", modMs
}

// QuerySummaryFallbackPrompt 查询汇总库中会话的兜底预览或标题文本。
func QuerySummaryFallbackPrompt(rootDir, sessionID string) string {
	dbPath := filepath.Join(rootDir, "conversation_summaries.db")
	if !FileExists(dbPath) {
		return ""
	}
	db, err := openSummaryDBReadOnly(dbPath)
	if err != nil {
		return ""
	}
	defer db.Close()

	var preview, title sql.NullString
	if err := db.QueryRow("SELECT preview, title FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&preview, &title); err != nil {
		return ""
	}
	if strings.TrimSpace(preview.String) != "" {
		return preview.String
	}
	return title.String
}

// QuerySummaryTitleWorkspaces 读取多个物理根汇总库中记录的会话工作区与 project_id。
func QuerySummaryTitleWorkspaces(
	roots []Root,
	id string,
	normalizeDir func(string) (string, error),
	toFileURI func(string) string,
) ([]SummaryTitleWorkspace, error) {
	var result []SummaryTitleWorkspace
	for _, root := range roots {
		state, ok, err := querySingleSummaryTitleWorkspace(root.RootDir, id, normalizeDir, toFileURI)
		if err != nil {
			return nil, err
		}
		if ok {
			result = append(result, state)
		}
	}
	return result, nil
}

func querySingleSummaryTitleWorkspace(
	rootDir, id string,
	normalizeDir func(string) (string, error),
	toFileURI func(string) string,
) (SummaryTitleWorkspace, bool, error) {
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil || db == nil {
		return SummaryTitleWorkspace{}, false, err
	}
	defer db.Close()

	columns, err := querySummaryDBColumnsWithErr(db)
	if err != nil || !columns["workspace_uris"] {
		return SummaryTitleWorkspace{}, false, err
	}
	projection := "workspace_uris, NULL"
	if columns["project_id"] {
		projection = "workspace_uris, project_id"
	}
	var uris, project sql.NullString
	err = db.QueryRow("SELECT "+projection+" FROM conversation_summaries WHERE conversation_id = ?", id).Scan(&uris, &project)
	if errors.Is(err, sql.ErrNoRows) {
		return SummaryTitleWorkspace{}, false, nil
	}
	if err != nil {
		return SummaryTitleWorkspace{}, false, err
	}
	state := SummaryTitleWorkspace{ProjectID: project.String, HasProjectID: columns["project_id"]}
	if uris.Valid && strings.TrimSpace(uris.String) != "" {
		if err := json.Unmarshal([]byte(uris.String), &state.WorkspaceURIs); err != nil {
			return SummaryTitleWorkspace{}, false, fmt.Errorf("宿主工作区快照损坏: %w", err)
		}
	}
	for i, uri := range state.WorkspaceURIs {
		dir, err := normalizeDir(uri)
		if err != nil {
			return SummaryTitleWorkspace{}, false, err
		}
		state.WorkspaceURIs[i] = toFileURI(dir)
	}
	return state, true, nil
}

func withSessionSummaryTx(
	rootDir string,
	requiredCols []string,
	missingColErr string,
	fn func(tx *sql.Tx, columns map[string]bool) error,
) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := CheckSessionWritePath(rootDir, filepath.Join(rootDir, "conversation_summaries.db"+suffix)); err != nil {
			return err
		}
	}
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil || db == nil {
		return err
	}
	defer db.Close()
	columns, err := querySummaryDBColumnsWithErr(db)
	if err != nil {
		return err
	}
	for _, col := range requiredCols {
		if !columns[col] {
			return errors.New(missingColErr)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx, columns); err != nil {
		if errors.Is(err, errSkipSummaryTx) {
			return nil
		}
		return err
	}
	return tx.Commit()
}

// UpdateSummaryTitle 在同一事务中更新汇总库标题及原生 raw_summary。
func UpdateSummaryTitle(
	rootDir, id, title string,
	rewriteRaw func([]byte, string) ([]byte, error),
) error {
	return withSessionSummaryTx(rootDir, []string{"title", "conversation_id"}, "宿主会话汇总表缺少标题字段", func(tx *sql.Tx, columns map[string]bool) error {
		sets, args := []string{"title = ?"}, []any{title}
		if columns["raw_summary"] {
			var size sql.NullInt64
			var raw []byte
			err := tx.QueryRow("SELECT length(raw_summary), CASE WHEN length(raw_summary) <= ? THEN raw_summary END FROM conversation_summaries WHERE conversation_id = ?", 16<<20, id).Scan(&size, &raw)
			if errors.Is(err, sql.ErrNoRows) {
				return errSkipSummaryTx
			}
			if err != nil {
				return err
			}
			if size.Valid && size.Int64 > 16<<20 {
				return fmt.Errorf("宿主会话摘要超过大小上限")
			}
			if len(raw) > 0 && rewriteRaw != nil {
				updated, err := rewriteRaw(raw, title)
				if err != nil {
					return fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
				}
				sets = append(sets, "raw_summary = ?")
				args = append(args, updated)
			}
		}
		args = append(args, id)
		_, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...)
		return err
	})
}

// UpdateSummaryWorkspace 在同一事务中更新汇总库 workspace_uris、project_id 及 raw_summary。
func UpdateSummaryWorkspace(
	rootDir, sessionID, workspaceURIsJSON, projectID string,
	rewriteRaw func([]byte) ([]byte, error),
) ([]byte, error) {
	var updatedRaw []byte
	err := withSessionSummaryTx(rootDir, []string{"workspace_uris", "conversation_id"}, "宿主会话汇总表缺少工作区字段", func(tx *sql.Tx, columns map[string]bool) error {
		sets := []string{"workspace_uris = ?"}
		args := []any{workspaceURIsJSON}
		if columns["project_id"] {
			sets = append(sets, "project_id = ?")
			args = append(args, projectID)
		}
		if columns["raw_summary"] {
			var raw []byte
			if err := tx.QueryRow("SELECT raw_summary FROM conversation_summaries WHERE conversation_id = ?", sessionID).Scan(&raw); errors.Is(err, sql.ErrNoRows) {
				return errSkipSummaryTx
			} else if err != nil {
				return err
			}
			if len(raw) > 0 && rewriteRaw != nil {
				updated, err := rewriteRaw(raw)
				if err != nil {
					return fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
				}
				updatedRaw = updated
				sets = append(sets, "raw_summary = ?")
				args = append(args, updated)
			}
		}
		args = append(args, sessionID)
		_, err := tx.Exec("UPDATE conversation_summaries SET "+strings.Join(sets, ", ")+" WHERE conversation_id = ?", args...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updatedRaw, nil
}

func deleteSummaryRows(rootDir string, ids []string) map[string]bool {
	deleted := make(map[string]bool)
	if len(ids) == 0 {
		return deleted
	}
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil || db == nil {
		return deleted
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return deleted
	}
	for _, id := range ids {
		if result, execErr := tx.Exec("DELETE FROM conversation_summaries WHERE conversation_id = ?", id); execErr == nil {
			if rows, rowsErr := result.RowsAffected(); rowsErr == nil && rows > 0 {
				deleted[id] = true
			}
		}
	}
	_ = tx.Commit()
	return deleted
}

// ResolveProjectFromSummaryDB 从同根 conversation_summaries.db 反查工作区对应的 project_id。
func ResolveProjectFromSummaryDB(rootDir, id, workspace string, normalizeDir func(string) (string, error)) (singleMatch, multiRootFallback string) {
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil || db == nil {
		return "", ""
	}
	defer db.Close()
	columns, err := querySummaryDBColumnsWithErr(db)
	if err != nil || !columns["project_id"] || !columns["workspace_uris"] {
		return "", ""
	}
	query := "SELECT conversation_id, workspace_uris, project_id FROM conversation_summaries WHERE project_id IS NOT NULL AND project_id NOT IN ('', 'outside-of-project')"
	if columns["last_modified_time"] {
		query += " ORDER BY last_modified_time DESC"
	}
	rows, err := db.Query(query)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	for rows.Next() {
		var rowID, urisJSON, projectID string
		if err := rows.Scan(&rowID, &urisJSON, &projectID); err != nil || rowID == id {
			continue
		}
		var uris []string
		if json.Unmarshal([]byte(urisJSON), &uris) != nil {
			continue
		}
		matched := false
		uniqueDirs := make(map[string]bool, len(uris))
		for _, uri := range uris {
			if dir, err := normalizeDir(uri); err == nil {
				uniqueDirs[dir] = true
				if dir == workspace {
					matched = true
				}
			}
		}
		if matched {
			if len(uniqueDirs) == 1 {
				return projectID, ""
			}
			if multiRootFallback == "" {
				multiRootFallback = projectID
			}
		}
	}
	return "", multiRootFallback
}

// ResolveProjectFromConfigDir 扫描 config/projects/*.json 反查工作区对应的 project_id。
func ResolveProjectFromConfigDir(rootDir, workspace string, normalizeDir func(string) (string, error)) string {
	for _, dir := range []string{
		filepath.Join(filepath.Dir(rootDir), "config", "projects"),
		filepath.Join(rootDir, "config", "projects"),
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		singleMatches, multiMatches := scanProjectConfigEntries(dir, entries, workspace, normalizeDir)
		if len(singleMatches) == 1 {
			return singleMatches[0]
		}
		if len(singleMatches) == 0 && len(multiMatches) == 1 {
			return multiMatches[0]
		}
	}
	return ""
}

func scanProjectConfigEntries(dir string, entries []os.DirEntry, workspace string, normalizeDir func(string) (string, error)) ([]string, []string) {
	var singleMatches, multiMatches []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var proj struct {
			ID               string `json:"id"`
			ProjectResources struct {
				Resources []struct {
					FolderURI string `json:"folderUri"`
					GitFolder *struct {
						FolderURI string `json:"folderUri"`
					} `json:"gitFolder"`
				} `json:"resources"`
			} `json:"projectResources"`
		}
		if json.Unmarshal(raw, &proj) != nil || strings.TrimSpace(proj.ID) == "" {
			continue
		}
		uniqueDirs := make(map[string]bool)
		for _, res := range proj.ProjectResources.Resources {
			folders := []string{res.FolderURI}
			if res.GitFolder != nil {
				folders = append(folders, res.GitFolder.FolderURI)
			}
			for _, folder := range folders {
				if folder == "" {
					continue
				}
				if normalized, err := normalizeDir(folder); err == nil {
					uniqueDirs[normalized] = true
				}
			}
		}
		if uniqueDirs[workspace] {
			if len(uniqueDirs) == 1 {
				singleMatches = append(singleMatches, proj.ID)
			} else {
				multiMatches = append(multiMatches, proj.ID)
			}
		}
	}
	return singleMatches, multiMatches
}
