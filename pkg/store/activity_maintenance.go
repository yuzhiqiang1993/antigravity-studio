package store

import (
	"context"
	"fmt"
	"os"
	"time"
)

// PruneLogs 按保留天数清理过期记录、裁剪超量抓包原文并触发 WAL Checkpoint
func (s *ActivityStore) PruneLogs(ctx context.Context, retentionDays int) (int64, error) {
	s.mu.RLock()
	if s.closed || s.db == nil {
		s.mu.RUnlock()
		return 0, fmt.Errorf("activity store is closed")
	}
	s.mu.RUnlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if retentionDays < 1 {
		retentionDays = 7
	}
	retentionDays = min(retentionDays, 30)

	cutoffTimestamp := time.Now().UnixMilli() - int64(retentionDays)*24*60*60*1000

	wdb := s.writerHandle()
	tx, err := wdb.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. 删除主表过期日志 (由于外键启用了 CASCADE，对应的 payload 会自动级联删除)
	res, err := tx.ExecContext(ctx, `DELETE FROM activity_logs WHERE timestamp < ?`, cutoffTimestamp)
	if err != nil {
		return 0, fmt.Errorf("failed to prune activity_logs: %w", err)
	}
	deletedCount, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	// 2. 兜底清除遗留孤儿报文并按条数上限裁剪旧抓包原文，防止长期开启开发者模式撑满磁盘
	_, _ = tx.ExecContext(ctx, `DELETE FROM activity_payloads WHERE log_id NOT IN (SELECT id FROM activity_logs)`)
	if capRes, capErr := tx.ExecContext(ctx, `
		DELETE FROM activity_payloads
		WHERE log_id IN (
			SELECT p.log_id FROM activity_payloads p
			JOIN activity_logs l ON l.id = p.log_id
			ORDER BY l.timestamp DESC, l.rowid DESC
			LIMIT -1 OFFSET ?
		)`, maxRetainedActivityPayloads); capErr == nil {
		if trimmed, _ := capRes.RowsAffected(); trimmed > 0 {
			_, _ = tx.ExecContext(ctx, `UPDATE activity_logs SET has_payload = 0 WHERE has_payload = 1 AND id NOT IN (SELECT log_id FROM activity_payloads)`)
			deletedCount += trimmed
		}
	}

	commitErr := tx.Commit()
	if deletedCount > 0 {
		s.activityVersion.Add(1)
		s.bumpSessionVersionEpoch()
	}
	if commitErr != nil {
		return 0, fmt.Errorf("failed to commit pruning: %w", commitErr)
	}

	// 3. 大批量删行后按有界页数归还空闲页并截断 WAL（已在 writeMu 内，不阻塞常规短写入）
	if deletedCount > 0 {
		_, _ = wdb.ExecContext(ctx, `PRAGMA incremental_vacuum(256);`)
	}
	_ = s.checkpointWALLocked(ctx)

	return deletedCount, nil
}

// CheckpointWAL 主动执行 WAL 检查点（持 writeMu 避免与批量写入或 VACUUM 并发冲突）。
func (s *ActivityStore) CheckpointWAL(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	closed := s.closed || s.db == nil
	s.mu.RUnlock()
	if closed {
		return fmt.Errorf("activity store is closed")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.checkpointWALLocked(ctx)
}

func (s *ActivityStore) checkpointWALLocked(ctx context.Context) error {
	_, err := s.writerHandle().ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// ClearLogs 清理全部日志并紧缩数据库物理文件
func (s *ActivityStore) ClearLogs() error {
	s.mu.RLock()
	if s.closed || s.db == nil {
		s.mu.RUnlock()
		return fmt.Errorf("activity store is closed")
	}
	readDB := s.db
	s.mu.RUnlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	wdb := s.writerHandle()
	_, err := wdb.Exec(`DELETE FROM activity_logs; DELETE FROM activity_payloads;`)
	s.activityVersion.Add(1)
	s.bumpSessionVersionEpoch()
	if err != nil {
		return err
	}
	readDB.SetMaxIdleConns(0)
	defer readDB.SetMaxIdleConns(2)
	if _, err := wdb.Exec(`VACUUM;`); err != nil {
		_, _ = wdb.Exec(`PRAGMA wal_checkpoint(PASSIVE)`)
		return nil
	}
	return s.checkpointWALLocked(context.Background())
}

// DatabaseSizeBytes 返回活动库的物理占用（db + wal + shm）。
func (s *ActivityStore) DatabaseSizeBytes() (int64, error) {
	if s.path == "" {
		return 0, fmt.Errorf("activity db path is unknown")
	}
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(s.path + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return total, err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total, nil
}
