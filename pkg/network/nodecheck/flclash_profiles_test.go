package nodecheck

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadFlClashProfileLabelsReadOnly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "database.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE profiles (id INTEGER, label TEXT, url TEXT); INSERT INTO profiles VALUES (123, '机场甲', 'https://private.invalid/secret')")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	before, _ := os.ReadFile(path)
	got := ReadFlClashProfileLabels(context.Background(), path)
	if !reflect.DeepEqual(got, map[string]string{"123": "机场甲"}) {
		t.Fatalf("unexpected labels: %#v", got)
	}
	after, _ := os.ReadFile(path)
	entries, _ := os.ReadDir(root)
	if !reflect.DeepEqual(before, after) || len(entries) != 1 {
		t.Fatal("label lookup modified external storage")
	}
	missing := filepath.Join(root, "missing", "database.sqlite")
	if len(ReadFlClashProfileLabels(context.Background(), missing)) != 0 {
		t.Fatal("missing database returned labels")
	}
	if _, err := os.Stat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatal("lookup created a missing directory")
	}
}
