// Package itemtable 为宿主账号切换与恢复测试构造隔离的编辑器状态库。
package itemtable

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

const Schema = "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)"

func Open(t testing.TB, path string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sqliteutil.Open(path, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func Exec(t testing.TB, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

// Cell 区分 SQL NULL、空串与同字节内容的 BLOB。没有对应键表示记录不存在。
type Cell struct {
	Kind string
	Data string
}

func Text(s string) Cell { return Cell{Kind: "text", Data: s} }

func (v Cell) Value() (driver.Value, error) {
	switch v.Kind {
	case "text":
		return v.Data, nil
	case "blob":
		return []byte(v.Data), nil
	case "null":
		return nil, nil
	default:
		return nil, fmt.Errorf("unexpected ItemTable storage class %q", v.Kind)
	}
}

func Insert(t testing.TB, db *sql.DB, key string, v Cell) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO ItemTable VALUES (?,?)", key, v); err != nil {
		t.Fatal(err)
	}
}

func Rows(t testing.TB, db *sql.DB) map[string]Cell {
	t.Helper()
	rows, err := db.Query("SELECT key, typeof(value), coalesce(value, '') FROM ItemTable")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	values := make(map[string]Cell)
	for rows.Next() {
		var key string
		var value Cell
		if err := rows.Scan(&key, &value.Kind, &value.Data); err != nil {
			t.Fatal(err)
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}
