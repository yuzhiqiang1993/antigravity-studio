package session

import (
	"database/sql"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

// 会话级 sqlite 读取（1:1 对齐 CMP `IdeSessionStorageHelper`）。
//
// 每个会话的权威物理载体是 `conversations/<id>.db`：
//   - `trajectory_metadata_blob` 保存工作区 URI；
//   - `steps` 表按 `step_type = 14` 统计真实交互步数。

// ReadSessionDBWorkspace 从会话级 sqlite 的 trajectory_metadata_blob 提取工作区路径。
func ReadSessionDBWorkspace(dbFile string) string {
	blob, ok := readSessionDBBlob(dbFile)
	if !ok {
		return ""
	}
	fields := readProtoFields(blob)
	if field := findProtoField(fields, 7, 2); field != nil && field.bytes != nil {
		return SanitizeWorkspacePath(string(field.bytes))
	}
	if field := findProtoField(fields, 1, 2); field != nil && field.bytes != nil {
		subFields := readProtoFields(field.bytes)
		for _, number := range []int{1, 2} {
			if sub := findProtoField(subFields, number, 2); sub != nil && sub.bytes != nil {
				return SanitizeWorkspacePath(string(sub.bytes))
			}
		}
	}
	return ""
}

// ReadSessionDBStepCount 统计会话级 sqlite 中的真实步数（step_type = 14）。
func ReadSessionDBStepCount(dbFile string) int {
	if !sessionFileExists(dbFile) {
		return 0
	}
	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return 0
	}
	defer db.Close()

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM steps WHERE step_type = 14").Scan(&count); err != nil {
		return 0
	}
	return count
}

func readSessionDBBlob(dbFile string) ([]byte, bool) {
	if !sessionFileExists(dbFile) {
		return nil, false
	}
	db, err := openSessionDBReadOnly(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	var blob []byte
	if err := db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main' LIMIT 1").Scan(&blob); err != nil {
		return nil, false
	}
	if len(blob) == 0 {
		return nil, false
	}
	return blob, true
}

func openSessionDBReadOnly(dbFile string) (*sql.DB, error) {
	return sql.Open("sqlite", fmt.Sprintf("%s?_pragma=busy_timeout(2000)&_pragma=mode(ro)", dbFile))
}

func sessionFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
