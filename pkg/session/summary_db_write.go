package session

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

const maxTitleSummaryBytes = 16 << 20

var errSkipSummaryTx = errors.New("skip summary transaction")

func withSessionSummaryTx(
	rootDir string,
	requiredCols []string,
	missingColErr string,
	fn func(tx *sql.Tx, columns map[string]bool) error,
) error {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := CheckSessionWritePath(rootDir, filepath.Join(rootDir, SummaryDBName+suffix)); err != nil {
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
		if columns["raw_summary"] {
			var size sql.NullInt64
			var raw []byte
			err := tx.QueryRow("SELECT length(raw_summary), CASE WHEN length(raw_summary) <= ? THEN raw_summary END FROM conversation_summaries WHERE conversation_id = ?", maxTitleSummaryBytes, id).Scan(&size, &raw)
			if errors.Is(err, sql.ErrNoRows) {
				return errSkipSummaryTx
			}
			if err != nil {
				return err
			}
			if size.Valid && size.Int64 > maxTitleSummaryBytes {
				return fmt.Errorf("宿主会话摘要超过大小上限")
			}
			if len(raw) > 0 && rewriteRaw != nil {
				updated, err := rewriteRaw(raw, title)
				if err != nil {
					return fmt.Errorf("宿主会话摘要损坏，未覆盖: %w", err)
				}
				_, err = tx.Exec("UPDATE conversation_summaries SET title=?, raw_summary=? WHERE conversation_id=?", title, updated, id)
				return err
			}
		}
		_, err := tx.Exec("UPDATE conversation_summaries SET title=? WHERE conversation_id=?", title, id)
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
		fields := []string{"workspace_uris"}
		if columns["project_id"] {
			fields = append(fields, "project_id")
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
				fields = append(fields, "raw_summary")
			}
		}
		// 只更新宿主已有且确实需要改写的列，未提供的 raw_summary 保留原值。
		selected := strings.Join(fields, ",")
		query := "WITH patch(workspace_uris,project_id,raw_summary) AS (VALUES(?,?,?)) " +
			"UPDATE conversation_summaries SET (" + selected + ")=(SELECT " + selected + " FROM patch) WHERE conversation_id=?"
		_, err := tx.Exec(query, workspaceURIsJSON, projectID, updatedRaw, sessionID)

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
