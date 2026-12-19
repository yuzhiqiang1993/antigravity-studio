package session

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

// HandoffSummarySource 记录源会话摘要库的只读元数据，供克隆接力复用。
type HandoffSummarySource struct {
	Title         string
	Preview       string
	StepCount     int
	ProjectID     string
	WorkspaceURIs []string
	RawSummary    []byte
}

// HandoffSummaryWrite 描述向目标宿主摘要库写入的新分支记录。
type HandoffSummaryWrite struct {
	SessionID     string
	Title         string
	Preview       string
	StepCount     int
	WorkspaceURIs []string
	Source        string
	ProjectID     string
	AppDataDir    string
	RawSummary    []byte
}

// ListAppHandoffProjects 列出所有用户原生 App 项目（按会话数和名称排序），供接力弹窗选择。
func ListAppHandoffProjects(sharedRuntimeDir string) []model.SessionHandoffProjectOption {
	counts := loadProjectSessionCounts(sharedRuntimeDir)
	projects := loadExistingAppProjects(AppProjectsDir(sharedRuntimeDir), counts)
	out := make([]model.SessionHandoffProjectOption, 0, len(projects))
	for _, p := range projects {
		folders := append([]string(nil), p.Folders...)
		out = append(out, model.SessionHandoffProjectOption{
			ProjectID:    p.ID,
			ProjectName:  p.Name,
			Folders:      folders,
			SessionCount: p.SessionCount,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SessionCount != out[j].SessionCount {
			return out[i].SessionCount > out[j].SessionCount
		}
		if len(out[i].Folders) != len(out[j].Folders) {
			return len(out[i].Folders) > len(out[j].Folders)
		}
		return strings.ToLower(out[i].ProjectName) < strings.ToLower(out[j].ProjectName)
	})
	return out
}

// ResolveAppProjectByID 根据项目 ID 读取该项目的名称与完整本地目录列表。
func ResolveAppProjectByID(sharedRuntimeDir, projectID string) (model.SessionHandoffProjectOption, bool) {
	if !isSafeProjectID(projectID) {
		return model.SessionHandoffProjectOption{}, false
	}
	raw, err := os.ReadFile(filepath.Join(AppProjectsDir(sharedRuntimeDir), projectID+".json"))
	if err != nil {
		return model.SessionHandoffProjectOption{}, false
	}
	proj, ok := parseAppProjectSummary(raw, nil)
	if !ok {
		return model.SessionHandoffProjectOption{}, false
	}
	return model.SessionHandoffProjectOption{
		ProjectID:   proj.ID,
		ProjectName: proj.Name,
		Folders:     proj.Folders,
	}, true
}

// ReadSourceSummaryForHandoff 只读加载源会话在汇总库中的摘要与 raw_summary。
func ReadSourceSummaryForHandoff(rootDir, sessionID string) (HandoffSummarySource, bool) {
	dbPath := filepath.Join(rootDir, SummaryDBName)
	if !FileExists(dbPath) {
		return HandoffSummarySource{}, false
	}
	db, err := OpenReadOnlySQLite(dbPath)
	if err != nil {
		return HandoffSummarySource{}, false
	}
	defer db.Close()

	cols, err := querySummaryDBColumnsWithErr(db)
	if err != nil || !cols["conversation_id"] {
		return HandoffSummarySource{}, false
	}
	rawExpr := "NULL"
	if cols["raw_summary"] {
		rawExpr = "raw_summary"
	}
	projExpr := "''"
	if cols["project_id"] {
		projExpr = "COALESCE(project_id, '')"
	}
	query := fmt.Sprintf(
		"SELECT COALESCE(title,''), COALESCE(preview,''), COALESCE(step_count,0), %s, COALESCE(workspace_uris,''), %s FROM conversation_summaries WHERE conversation_id = ? LIMIT 1",
		projExpr, rawExpr,
	)
	var out HandoffSummarySource
	var urisJSON string
	var rawBlob []byte
	if err := db.QueryRow(query, sessionID).Scan(&out.Title, &out.Preview, &out.StepCount, &out.ProjectID, &urisJSON, &rawBlob); err != nil {
		return HandoffSummarySource{}, false
	}
	if strings.TrimSpace(urisJSON) != "" {
		_ = json.Unmarshal([]byte(urisJSON), &out.WorkspaceURIs)
	}
	if len(rawBlob) > 0 {
		out.RawSummary = append([]byte(nil), rawBlob...)
	}
	return out, true
}

// CloneConversationDBForHandoff 只读快照源会话 SQLite（自动合并 WAL），写入新文件并等长替换双 UUID。
// 原文件不会被修改；仅支持 36 字节标准 UUID，确保 protobuf 长度前缀完全保真。
func CloneConversationDBForHandoff(srcDBPath, dstDBPath, oldCID, newCID, newTID string, targetSource int) (string, int, error) {
	if len(oldCID) != 36 || len(newCID) != 36 || len(newTID) != 36 {
		return "", 0, fmt.Errorf("跨端接力仅支持标准 36 字节 UUID 会话")
	}
	if !FileExists(srcDBPath) {
		return "", 0, fmt.Errorf("未找到源会话数据库文件")
	}
	if err := os.MkdirAll(filepath.Dir(dstDBPath), 0755); err != nil {
		return "", 0, fmt.Errorf("创建目标会话目录失败: %w", err)
	}
	if err := snapshotSQLiteReadOnly(srcDBPath, dstDBPath); err != nil {
		return "", 0, err
	}

	oldTID, stepCount, err := rewriteClonedConversationDB(dstDBPath, oldCID, newCID, newTID, targetSource)
	if err != nil {
		_ = os.Remove(dstDBPath)
		return "", 0, err
	}
	return oldTID, stepCount, nil
}

func snapshotSQLiteReadOnly(srcDBPath, dstDBPath string) error {
	srcDB, err := sqliteutil.Open(srcDBPath, "mode=ro&"+sqliteutil.WriteTimeout)
	if err != nil {
		return fmt.Errorf("只读打开源会话库失败: %w", err)
	}
	defer srcDB.Close()

	_ = os.Remove(dstDBPath)
	if _, err := srcDB.Exec("VACUUM INTO ?", dstDBPath); err != nil {
		return fmt.Errorf("导出源会话只读快照失败: %w", err)
	}
	return nil
}

func rewriteClonedConversationDB(dstDBPath, oldCID, newCID, newTID string, targetSource int) (string, int, error) {
	db, err := sqliteutil.Open(dstDBPath, sqliteutil.WriteTimeout)
	if err != nil {
		return "", 0, fmt.Errorf("打开克隆会话库失败: %w", err)
	}
	defer db.Close()

	var oldTID string
	if err := db.QueryRow("SELECT trajectory_id FROM trajectory_meta LIMIT 1").Scan(&oldTID); err != nil {
		return "", 0, fmt.Errorf("读取源会话 trajectory_id 失败: %w", err)
	}
	if len(oldTID) != 36 {
		return "", 0, fmt.Errorf("源会话 trajectory_id 非标准 36 字节 UUID")
	}

	var stepCount int
	_ = db.QueryRow("SELECT COUNT(1) FROM steps").Scan(&stepCount)

	oldCBytes, newCBytes := []byte(oldCID), []byte(newCID)
	oldTBytes, newTBytes := []byte(oldTID), []byte(newTID)
	replaceBytes := func(b []byte) []byte {
		if len(b) == 0 {
			return b
		}
		out := replaceExactBytes(b, oldCBytes, newCBytes)
		return replaceExactBytes(out, oldTBytes, newTBytes)
	}

	tx, err := db.Begin()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE trajectory_meta SET trajectory_id = ?, cascade_id = ?, source = ?", newTID, newCID, targetSource); err != nil {
		return "", 0, fmt.Errorf("更新 trajectory_meta 失败: %w", err)
	}
	if err := rewriteBlobColumnTx[string](tx, "trajectory_metadata_blob", "id", "data", replaceBytes); err != nil {
		return "", 0, err
	}
	if err := rewriteStepsBlobsTx(tx, replaceBytes); err != nil {
		return "", 0, err
	}
	if err := rewriteBlobColumnTx[int64](tx, "gen_metadata", "idx", "data", replaceBytes); err != nil {
		return "", 0, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	return oldTID, stepCount, nil
}

func replaceExactBytes(src, oldVal, newVal []byte) []byte {
	if !bytes.Contains(src, oldVal) {
		return src
	}
	return bytes.ReplaceAll(src, oldVal, newVal)
}

func rewriteBlobColumnTx[K string | int64](tx *sql.Tx, table, keyCol, valCol string, fn func([]byte) []byte) error {
	rows, err := tx.Query(fmt.Sprintf("SELECT %s, %s FROM %s", keyCol, valCol, table))
	if err != nil {
		return nil
	}
	type pair struct {
		key K
		val []byte
	}
	var updates []pair
	for rows.Next() {
		var k K
		var v []byte
		if rows.Scan(&k, &v) == nil && len(v) > 0 {
			if next := fn(v); !bytes.Equal(next, v) {
				updates = append(updates, pair{key: k, val: next})
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = ?", table, valCol, keyCol))
	if err != nil {
		return fmt.Errorf("更新 %s 失败: %w", table, err)
	}
	defer stmt.Close()
	for _, u := range updates {
		if _, err := stmt.Exec(u.val, u.key); err != nil {
			return fmt.Errorf("更新 %s 失败: %w", table, err)
		}
	}
	return nil
}

func rewriteStepsBlobsTx(tx *sql.Tx, fn func([]byte) []byte) error {
	rows, err := tx.Query("SELECT idx, metadata, error_details, permissions, task_details, render_info, step_payload FROM steps")
	if err != nil {
		return fmt.Errorf("读取 steps 失败: %w", err)
	}
	type stepRow struct {
		idx                     int64
		m, ed, perm, td, ri, sp []byte
	}
	var updates []stepRow
	for rows.Next() {
		var r stepRow
		if rows.Scan(&r.idx, &r.m, &r.ed, &r.perm, &r.td, &r.ri, &r.sp) != nil {
			continue
		}
		nm, ned, nperm, ntd, nri, nsp := fn(r.m), fn(r.ed), fn(r.perm), fn(r.td), fn(r.ri), fn(r.sp)
		if !bytes.Equal(nm, r.m) || !bytes.Equal(ned, r.ed) || !bytes.Equal(nperm, r.perm) ||
			!bytes.Equal(ntd, r.td) || !bytes.Equal(nri, r.ri) || !bytes.Equal(nsp, r.sp) {
			updates = append(updates, stepRow{idx: r.idx, m: nm, ed: ned, perm: nperm, td: ntd, ri: nri, sp: nsp})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}
	stmt, err := tx.Prepare("UPDATE steps SET metadata=?, error_details=?, permissions=?, task_details=?, render_info=?, step_payload=? WHERE idx=?")
	if err != nil {
		return fmt.Errorf("更新 steps[%d] 失败: %w", updates[0].idx, err)
	}
	defer stmt.Close()
	for _, u := range updates {
		if _, err := stmt.Exec(u.m, u.ed, u.perm, u.td, u.ri, u.sp, u.idx); err != nil {
			return fmt.Errorf("更新 steps[%d] 失败: %w", u.idx, err)
		}
	}
	return nil
}

// CopySessionBrainDir 安全递归拷贝 brain 目录（跳过符号链接与临时锁文件）。
func CopySessionBrainDir(srcDir, dstDir string) error {
	info, err := os.Lstat(srcDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyRegularFile(path, target)
	})
}

func copyRegularFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// UpsertHandoffSummaryRow 向目标根目录的 conversation_summaries.db 写入接力后的新会话摘要行。
func UpsertHandoffSummaryRow(rootDir string, entry HandoffSummaryWrite) error {
	db, err := openSessionSummaryWrite(rootDir)
	if err != nil {
		return err
	}
	if db == nil {
		return nil
	}
	defer db.Close()

	cols, err := querySummaryDBColumnsWithErr(db)
	if err != nil || !cols["conversation_id"] {
		return err
	}
	urisJSON, _ := json.Marshal(entry.WorkspaceURIs)
	nowStr := time.Now().UTC().Format("2006-01-02 15:04:05.999999+00:00")

	// 用固定参数行适配不同版本的宿主表。投影只允许本地列名，值始终经 SQLite 参数绑定。
	names := []string{
		"conversation_id", "title", "preview", "step_count",
		"last_modified_time", "workspace_uris", "status", "source",
		"project_id", "agent_name", "parent_conversation_id", "nesting_depth",
		"battle_id", "winning_conversation_id", "not_fully_idle", "killed",
		"last_user_input_time", "last_user_input_step_index", "app_data_dir", "raw_summary",
		"group_id",
	}
	available := make([]string, 0, len(names))
	for _, name := range names {
		if cols[name] {
			available = append(available, name)
		}
	}
	fields := strings.Join(available, ",")
	marks := strings.Repeat("?,", len(names)-1) + "?"
	query := "WITH handoff(" + strings.Join(names, ",") + ") AS (VALUES(" + marks + ")) " +
		"INSERT OR REPLACE INTO conversation_summaries (" + fields + ") SELECT " + fields + " FROM handoff"
	_, err = db.Exec(query,
		entry.SessionID, entry.Title, entry.Preview, entry.StepCount,
		nowStr, string(urisJSON), "CASCADE_RUN_STATUS_IDLE", entry.Source,
		entry.ProjectID, "", "", 0,
		"", "", 0, 0,
		nowStr, 0, entry.AppDataDir, entry.RawSummary,
		"",
	)
	return err
}

// WriteAnnotationTitleFile 原子写入 annotations/<id>.pbtxt 的标题，使新分支在各端直接显示清晰标题。
func WriteAnnotationTitleFile(rootDir, sessionID, title string, writeAtomic AtomicWriteFunc) error {
	title = strings.TrimSpace(title)
	if rootDir == "" || !IsValidSessionID(sessionID) || title == "" || writeAtomic == nil {
		return nil
	}
	target := filepath.Join(rootDir, "annotations", sessionID+".pbtxt")
	if err := CheckSessionWritePath(rootDir, target); err != nil {
		return err
	}
	escaped := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(title)
	return writeAtomic(target, []byte(fmt.Sprintf("title: \"%s\"\n", escaped)), true)
}

// LocalPathsToFileURIs 将本地目录路径切片转换为标准 file:// URI 切片。
func LocalPathsToFileURIs(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(p)), "file:") {
			out = append(out, strings.TrimSpace(p))
		} else {
			out = append(out, localPathToFileURI(p))
		}
	}
	return out
}
