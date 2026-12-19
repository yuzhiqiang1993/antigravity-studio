package host

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/ownership"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestHostManagerReadHostActiveEmailFromStateDB(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}

	idePath, err := statedb.ResolveStateDbPath(model.HostTypeIDE)
	if err != nil {
		t.Fatal(err)
	}
	if email, err := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir())).readHostActiveEmailContext(context.Background(), model.HostTypeIDE, nil); err != nil || email != nil {
		t.Fatalf("missing account database: email=%v err=%v", email, err)
	}

	codec := &statedb.ProtobufCodec{}
	valid := codec.CreateUnifiedStateEntry("userStatusSentinelKey", codec.CreateMinimalUserStatus("fixture@example.com", ""))
	if err := os.MkdirAll(filepath.Dir(idePath), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", idePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT); INSERT INTO ItemTable VALUES ('antigravityUnifiedStateSync.userStatus', ?)", valid); err != nil {
		t.Fatal(err)
	}
	email, err := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir())).readHostActiveEmailContext(context.Background(), model.HostTypeIDE, nil)
	if err != nil || email == nil || *email != "fixture@example.com" {
		t.Fatalf("readHostActiveEmailContext(ide) = (%v, %v), want fixture@example.com", email, err)
	}

	vsPath, err := statedb.ResolveStateDbPath(model.HostTypeExtension)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(vsPath), 0700); err != nil {
		t.Fatal(err)
	}
	vsDB, err := sql.Open("sqlite", vsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer vsDB.Close()
	if _, err := vsDB.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT); INSERT INTO ItemTable VALUES ('google.google-antigravity', '{"antigravity-storage":{"agy.onboarding.lastLoginUsername":"vscode.user@example.com"}}')`); err != nil {
		t.Fatal(err)
	}
	extEmail, err := NewHostManager(ownership.NewHostOwnershipStore(t.TempDir())).readHostActiveEmailContext(context.Background(), model.HostTypeExtension, &hostScan{})
	if err != nil || extEmail == nil || *extEmail != "vscode.user@example.com" {
		t.Fatalf("readHostActiveEmailContext(extension) = (%v, %v), want vscode.user@example.com", extEmail, err)
	}
}
