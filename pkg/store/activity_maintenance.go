package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"time"
)

const activityPruneBatch = 128

// PruneLogs 按保留天数和抓包上限清理，返回已经提交的条数（包括取消前已提交的批次）。
func (s *ActivityStore) PruneLogs(ctx context.Context, retentionDays int) (int64, error) {
	return s.PruneLogsBatched(ctx, retentionDays, nil)
}

// PruneLogsBatched 每批独立提交，暂停期间不占写连接和写锁。整轮使用固定截止时间。
func (s *ActivityStore) PruneLogsBatched(ctx context.Context, retentionDays int, yield func(context.Context) error) (int64, error) {
	if retentionDays < 1 {
		retentionDays = 7
	}
	cutoff := time.Now().Add(-time.Duration(min(retentionDays, 30)) * 24 * time.Hour).UnixMilli()
	var total int64
	var boundary *payloadPruneBoundary
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		if boundary == nil || boundary.epoch != s.PurgeEpoch() {
			var err error
			boundary, err = s.payloadBoundary(ctx, cutoff)
			if err != nil {
				return total, err
			}
		}
		n, more, err := s.pruneActivityBatch(ctx, cutoff, boundary)
		if err != nil {
			return total, err
		}
		total += n
		if !more {
			break
		}
		if yield != nil {
			if err := yield(ctx); err != nil {
				return total, err
			}
		} else {
			runtime.Gosched()
		}
	}

	// 定期维护不等待仍在读历史快照的连接。清空日志及显式检查点仍执行 TRUNCATE。
	if ctx.Err() == nil && s.writeMu.TryLock() {
		defer s.writeMu.Unlock()
		if total > 0 {
			_, _ = s.writerHandle().ExecContext(ctx, `PRAGMA incremental_vacuum(256)`)
		}
		_, _ = s.writerHandle().ExecContext(ctx, `PRAGMA wal_checkpoint(PASSIVE)`)
	}
	return total, ctx.Err()
}

type payloadPruneBoundary struct {
	stamp, row sql.NullInt64
	epoch      uint64
}

// 在读连接上只排一次序。按时间裁剪只会移除尾部，因此不改变保留分界。
// 没有超额抓包时用 NULL 边界，此时仅移除旧库的孤儿报文。
func (s *ActivityStore) payloadBoundary(ctx context.Context, cutoff int64) (*payloadPruneBoundary, error) {
	s.mu.RLock()
	closed := s.closed || s.db == nil
	s.mu.RUnlock()
	if closed {
		return nil, fmt.Errorf("activity store is closed")
	}
	b := &payloadPruneBoundary{epoch: s.PurgeEpoch()}
	err := s.db.QueryRowContext(ctx, `SELECT l.timestamp,l.rowid FROM activity_payloads p
		CROSS JOIN activity_logs l ON l.id=p.log_id WHERE l.timestamp >= ?
		ORDER BY l.timestamp DESC,l.rowid DESC LIMIT 1 OFFSET ?`, cutoff, maxRetainedActivityPayloads).Scan(&b.stamp, &b.row)
	if err != nil && err != sql.ErrNoRows {
		return nil, fmt.Errorf("read activity payload boundary: %w", err)
	}
	return b, nil
}

func (s *ActivityStore) pruneActivityBatch(ctx context.Context, cutoff int64, boundary *payloadPruneBoundary) (int64, bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.RLock()
	closed := s.closed || s.db == nil
	s.mu.RUnlock()
	if closed {
		return 0, false, fmt.Errorf("activity store is closed")
	}
	if boundary.epoch != s.PurgeEpoch() {
		// 等待写锁期间发生了清空或另一轮清理，不能用旧边界处理新记录。
		return 0, true, nil
	}
	tx, err := s.writerHandle().BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("begin activity pruning: %w", err)
	}
	defer tx.Rollback()
	// 按时间索引选取最早的一批，关联抓包由外键级联删除。
	res, err := tx.ExecContext(ctx, `DELETE FROM activity_logs WHERE rowid IN (
		SELECT rowid FROM activity_logs WHERE timestamp < ? ORDER BY timestamp, rowid LIMIT ?
	)`, cutoff, activityPruneBatch)
	if err != nil {
		return 0, false, fmt.Errorf("prune activity logs: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	more := n == activityPruneBatch
	if !more {
		var trimmed int64
		trimmed, more, err = pruneActivityPayloads(ctx, tx, activityPruneBatch-n, boundary)
		if err != nil {
			return 0, false, fmt.Errorf("prune activity payloads: %w", err)
		}
		n += trimmed
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("commit activity pruning: %w", err)
	}
	if n > 0 {
		s.activityVersion.Add(1)
		s.bumpSessionVersionEpoch()
		boundary.epoch = s.PurgeEpoch()
	}
	return n, more, nil
}

func pruneActivityPayloads(ctx context.Context, tx *sql.Tx, remaining int64, b *payloadPruneBoundary) (int64, bool, error) {
	// 未命中删除条件的只剩要保留的最近抓包，每批无需重排整个抓包表。
	rows, err := tx.QueryContext(ctx, `DELETE FROM activity_payloads WHERE rowid IN (
		SELECT p.rowid FROM activity_payloads p LEFT JOIN activity_logs l ON l.id=p.log_id
		WHERE l.id IS NULL OR (l.timestamp,l.rowid) <= (?,?) LIMIT ?
	) RETURNING log_id`, b.stamp, b.row, remaining)
	if err != nil {
		return 0, false, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, false, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return 0, false, err
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return 0, false, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE activity_logs SET has_payload=0 WHERE id IN (SELECT value FROM json_each(?))`, string(data))
	if err != nil {
		return 0, false, err
	}
	// 仅有对应日志的抓包算作裁剪，遗留孤儿不计入返回数量。
	trimmed, err := res.RowsAffected()
	return trimmed, int64(len(ids)) == remaining, err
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
