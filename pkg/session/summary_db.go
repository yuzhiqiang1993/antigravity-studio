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

const summaryDBName = "conversation_summaries.db"

// SummaryRow 表示宿主 conversation_summaries.db 的目录行投影。
type SummaryRow struct {
	Title       string
	Preview     string
	Source      string
	AppDataDir  string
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

// OpenReadOnlySQLite 以只读且 query_only 打开 SQLite，busy_timeout 为 2 秒。
// 先规范为绝对路径再转成正斜杠并补前导斜杠，避免 Windows 盘符被当成 URI authority。
func OpenReadOnlySQLite(dbPath string) (*sql.DB, error) {
	return openSessionSQLite(dbPath, "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)")
}

func openSessionSQLite(dbPath, options string) (*sql.DB, error) {
	absPath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, err
	}
	uri := url.URL{
		Scheme:   "file",
		Path:     "/" + strings.TrimPrefix(filepath.ToSlash(absPath), "/"),
		RawQuery: options,
	}
	return sql.Open("sqlite", uri.String())
}

func openSessionSummaryWrite(rootDir string) (*sql.DB, error) {
	dbPath := filepath.Join(rootDir, summaryDBName)
	if err := CheckSessionWritePath(rootDir, dbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return openSessionSQLite(dbPath, "_pragma=busy_timeout(5000)")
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
	dbPath := filepath.Join(rootDir, summaryDBName)
	if !FileExists(dbPath) {
		return false
	}
	db, err := OpenReadOnlySQLite(dbPath)
	if err != nil {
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
	db, err := OpenReadOnlySQLite(dbPath)
	if err != nil {
		return rows, err
	}
	defer db.Close()

	appDataDirExpr := "NULL"
	if cols, colErr := querySummaryDBColumnsWithErr(db); colErr == nil && cols["app_data_dir"] {
		appDataDirExpr = "app_data_dir"
	}
	result, err := db.Query(`SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris, source, ` + appDataDirExpr + `
	                         FROM conversation_summaries`)
	if err != nil {
		return rows, err
	}
	defer result.Close()

	invalid := false
	for result.Next() {
		var id string
		var title, preview, lastMod, urisJSON, source, appDataDir sql.NullString
		var stepCount sql.NullInt64
		if err := result.Scan(&id, &title, &preview, &stepCount, &lastMod, &urisJSON, &source, &appDataDir); err != nil {
			invalid = true
			continue
		}
		row := SummaryRow{
			Title:       title.String,
			Preview:     preview.String,
			Source:      source.String,
			AppDataDir:  appDataDir.String,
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

// QuerySummaryTitlesBatch 批量定向查询指定会话 ID 的摘要标题、工作区与修改时间。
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
	db, err := OpenReadOnlySQLite(dbPath)
	if err != nil {
		return rowsMap, modMs
	}
	defer db.Close()

	cols, _ := querySummaryDBColumnsWithErr(db)
	hasWorkspaces := cols["workspace_uris"]

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	projection := "conversation_id, title, preview, last_modified_time, NULL"
	if hasWorkspaces {
		projection = "conversation_id, title, preview, last_modified_time, workspace_uris"
	}
	query := "SELECT " + projection + " FROM conversation_summaries WHERE conversation_id IN (" + strings.Join(placeholders, ",") + ")"
	res, err := db.Query(query, args...)
	if err != nil {
		return rowsMap, modMs
	}
	defer res.Close()

	for res.Next() {
		var id string
		var title, preview, lastMod, urisJSON sql.NullString
		if err := res.Scan(&id, &title, &preview, &lastMod, &urisJSON); err != nil {
			continue
		}
		row := SummaryRow{
			Title:       title.String,
			Preview:     preview.String,
			LastModTime: lastMod.String,
		}
		if hasWorkspaces && urisJSON.Valid && strings.TrimSpace(urisJSON.String) != "" {
			var uris []string
			if json.Unmarshal([]byte(urisJSON.String), &uris) == nil {
				for _, uri := range uris {
					if cleaned := SanitizeWorkspacePath(uri); cleaned != "" {
						row.Workspaces = append(row.Workspaces, cleaned)
					}
				}
			}
		}
		rowsMap[id] = row
	}
	return rowsMap, modMs
}

// QuerySummaryTitle 查询单个会话在汇总库中的当前标题与文件最新修改时间。
func QuerySummaryTitle(dbPath, sessionID string) (string, int64) {
	if !FileExists(dbPath) {
		return "", 0
	}
	modMs := LatestFileModTimeMillis(dbPath, dbPath+"-wal")
	db, err := OpenReadOnlySQLite(dbPath)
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
	dbPath := filepath.Join(rootDir, summaryDBName)
	if !FileExists(dbPath) {
		return ""
	}
	db, err := OpenReadOnlySQLite(dbPath)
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
		var proj WorkspaceProject
		if json.Unmarshal(raw, &proj) != nil || strings.TrimSpace(proj.ID) == "" {
			continue
		}
		matched, exclusive := WorkspaceProjectMatch(proj, workspace, normalizeDir)
		if !matched {
			continue
		}
		if exclusive {
			singleMatches = append(singleMatches, proj.ID)
		} else {
			multiMatches = append(multiMatches, proj.ID)
		}
	}
	return singleMatches, multiMatches
}
