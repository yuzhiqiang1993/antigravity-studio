// Package sqliteutil 统一构造本地 SQLite 文件 URI。各仓储决定打开模式和路径准入规则。
package sqliteutil

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const (
	WriteTimeout  = "_pragma=busy_timeout(5000)"
	SharedTimeout = "_pragma=busy_timeout(3000)"
	ReadOnly      = "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(true)"
)

// Open 通过 file URI 编码文件名，防止 #、? 或 Windows 盘符被解释为连接参数。
func Open(path, options string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/"), RawQuery: options}
	return sql.Open("sqlite", uri.String())
}
