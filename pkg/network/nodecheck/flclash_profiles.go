package nodecheck

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

// ReadFlClashProfileLabels reads explicit profile labels only, never subscription URLs or credentials.
// Immutable access avoids creating journals or shared-memory files in the external application's directory.
// Uncheckpointed changes may be absent, in which case callers retain the configuration filename.
func ReadFlClashProfileLabels(ctx context.Context, dbPath string) map[string]string {
	labels := make(map[string]string)
	if !filepath.IsAbs(dbPath) || filepath.Base(dbPath) != "database.sqlite" {
		return labels
	}
	info, err := os.Lstat(dbPath)
	if err != nil || !info.Mode().IsRegular() {
		return labels
	}
	db, err := sqliteutil.Open(dbPath, "mode=ro&immutable=1")
	if err != nil {
		return labels
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT id, label FROM profiles LIMIT 1000")
	if err != nil {
		return labels
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var label string
		if rows.Scan(&id, &label) != nil || id < 0 || len(label) > 640 {
			continue
		}
		labels[strconv.FormatInt(id, 10)] = label
	}
	return labels
}
