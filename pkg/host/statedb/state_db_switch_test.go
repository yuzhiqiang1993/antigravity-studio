package statedb

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func openSwitchTestDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func execSwitchTestSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func readSwitchTestRows(t *testing.T, db *sql.DB) map[string]any {
	t.Helper()
	rows, err := db.Query("SELECT key, value FROM ItemTable")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	values := make(map[string]any)
	for rows.Next() {
		var key string
		var value any
		if err := rows.Scan(&key, &value); err != nil {
			t.Fatal(err)
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}

func TestStateDbReadProfileMissingAndInvalidRecords(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	codec := &ProtobufCodec{}
	valid := codec.CreateUnifiedStateEntry("userStatusSentinelKey", codec.CreateMinimalUserStatus("fixture@example.com", ""))
	for _, tc := range []struct {
		name      string
		rows      map[string]any
		noTable   bool
		wantEmail string
		wantError bool
	}{
		{name: "no account records"},
		{name: "primary", rows: map[string]any{"antigravityUnifiedStateSync.userStatus": valid}, wantEmail: "fixture@example.com"},
		{name: "legacy record ignored", rows: map[string]any{"antigravity.userStatus": valid}},
		{name: "scan error must not fall back", rows: map[string]any{"antigravityUnifiedStateSync.userStatus": nil, "antigravity.userStatus": valid}, wantError: true},
		{name: "invalid payload", rows: map[string]any{"antigravityUnifiedStateSync.userStatus": "!invalid"}, wantError: true},
		{name: "missing table", noTable: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, err := ResolveStateDbPath(model.HostTypeIDE)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(path) })
			db := openSwitchTestDatabase(t, path)
			// sql.Open 是惰性的，先创建实际数据库文件供 ReadProfile 检查。
			execSwitchTestSQL(t, db, "PRAGMA user_version = 1")
			if !tc.noTable {
				execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
			}
			for key, value := range tc.rows {
				execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", key, value)
			}
			profile, err := NewSQLiteStateDbInjector().ReadProfile(context.Background(), path)
			if (err != nil) != tc.wantError {
				t.Fatalf("ReadProfile error = %v, wantError = %v", err, tc.wantError)
			}
			if tc.wantEmail == "" {
				if profile != nil {
					t.Fatal("missing or invalid account returned a profile")
				}
			} else if profile == nil || profile.Email != tc.wantEmail {
				t.Fatal("account record did not return the expected profile")
			}
		})
	}
}

func TestNativeStateSyncPreservesUnrelatedEntriesAndSameAccountStatus(t *testing.T) {
	for _, tc := range []struct {
		name         string
		existingOnly bool
		missingToken bool
	}{
		{"injector", false, false},
		{"switch existing DB", true, false},
		{"append missing token entry", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.vscdb")
			db := openSwitchTestDatabase(t, path)
			execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
			codec := &ProtobufCodec{}
			otherTopic, _ := base64.StdEncoding.DecodeString(codec.CreateUnifiedStateEntry("other-entry", []byte("keep-other-account-metadata")))
			oauth, _ := base64.StdEncoding.DecodeString(codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", codec.CreateOAuthInfo("old", "old", 1, "", false)))
			if tc.missingToken {
				oauth = nil
			}
			oauth = append(oauth, otherTopic...)
			// Fixed-width unknown fields must survive byte-for-byte as well.
			unknown := append(codec.EncodeTag(33, 5), []byte{1, 2, 3, 4}...)
			oauth = append(oauth, unknown...)
			status := codec.CreateUnifiedStateEntry("userStatusSentinelKey", append(codec.CreateMinimalUserStatus("same@example.com", "Original Name"), codec.EncodeStringField(38, "retain")...))
			execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", "antigravityUnifiedStateSync.oauthToken", base64.StdEncoding.EncodeToString(oauth))
			execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", "antigravityUnifiedStateSync.userStatus", status)
			tokens := model.OAuthTokens{AccessToken: "new", RefreshToken: "new"}
			var injectErr error
			if tc.existingOnly {
				injectErr = NewSQLiteStateDbInjector().InjectExistingOAuthCredentials(context.Background(), path, tokens, "same@example.com")
			} else {
				injectErr = NewSQLiteStateDbInjector().InjectOAuthCredentials(context.Background(), path, tokens, "same@example.com")
			}
			if injectErr != nil {
				t.Fatal(injectErr)
			}
			got, err := NewSQLiteStateDbInjector().ReadOAuthTokens(t.Context(), path)
			if err != nil || got == nil || got.AccessToken != tokens.AccessToken || got.RefreshToken != tokens.RefreshToken {
				t.Fatal("native sync did not persist the expected credentials")
			}
			rows := readSwitchTestRows(t, db)
			if rows["antigravityUnifiedStateSync.userStatus"] != status {
				t.Fatal("same-account native status was rebuilt and lost metadata")
			}
			updated, err := base64.StdEncoding.DecodeString(rows["antigravityUnifiedStateSync.oauthToken"].(string))
			if err != nil || !bytes.Contains(updated, otherTopic) || !bytes.Contains(updated, unknown) {
				t.Fatal("native sync discarded unrelated entries or unknown fields")
			}
			if len(rows) != 2 {
				t.Fatal("native sync created historical alias keys")
			}
		})
	}
}

func stateDbCredentialEntries(oauthTopic, userStatusTopic string) map[string]string {
	return map[string]string{oauthTokenKey: oauthTopic, userStatusKey: userStatusTopic}
}

// 仅供回滚场景构造历史凭据快照，生产写入由 injectOAuthCredentials 的事务保证原子性。
type stateDbCredentialSnapshot struct {
	path   string
	values map[string]any // 缺失键不在 map 内；nil 是 SQL NULL，不是缺失。
}

func captureStateDbCredentials(ctx context.Context, path string) (*stateDbCredentialSnapshot, error) {
	db, err := openExistingStateDb(path, "ro")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	snapshot := &stateDbCredentialSnapshot{path: path, values: make(map[string]any)}
	var tables int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'ItemTable'").Scan(&tables); err != nil {
		return nil, err
	}
	if tables != 0 {
		for key := range stateDbCredentialEntries("", "") {
			var value any
			err := tx.QueryRowContext(ctx, "SELECT value FROM ItemTable WHERE key = ?", key).Scan(&value)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			snapshot.values[key] = value
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return snapshot, nil
}

func (s *stateDbCredentialSnapshot) restore(ctx context.Context) error {
	// 用 SQL 读取 WAL 并定向恢复；禁止替换主文件或删除 WAL/SHM。
	db, err := openExistingStateDb(s.path, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(s.values) == 0 {
		var tables int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'ItemTable'").Scan(&tables); err != nil {
			return err
		}
		// 注入在建表前失败时，没有字段需要撤销，也不能凭空创建表。
		if tables == 0 {
			return tx.Commit()
		}
	}
	for key := range stateDbCredentialEntries("", "") {
		if value, existed := s.values[key]; existed {
			_, err = tx.ExecContext(ctx, "INSERT INTO ItemTable (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM ItemTable WHERE key = ?", key)
		}
		if err != nil {
			return fmt.Errorf("restore state.vscdb key %s: %w", key, err)
		}
	}
	return tx.Commit()
}

func TestSwitchStateDbRollbackWAL(t *testing.T) {
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeApp} {
		for _, keepOpen := range []bool{false, true} {
			name := string(hostType) + "/closed"
			if keepOpen {
				name = string(hostType) + "/open"
			}
			t.Run(name, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("USERPROFILE", home)
				t.Setenv("APPDATA", home)
				t.Setenv("XDG_CONFIG_HOME", home)
				account := model.AccountInfo{
					Profile: model.AccountProfile{Email: "new@example.com"},
					Tokens:  model.OAuthTokens{AccessToken: "new-token", RefreshToken: "new-refresh"},
				}
				path, err := ResolveStateDbPath(hostType)
				if err != nil {
					t.Fatal(err)
				}
				db := openSwitchTestDatabase(t, path)
				execSwitchTestSQL(t, db, "PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0; CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT); PRAGMA wal_checkpoint(TRUNCATE)")
				mainBefore, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				codec := &ProtobufCodec{}
				originalOAuth := codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", codec.CreateOAuthInfo("old-token", "old-refresh", 1, "", false))
				originalStatus := codec.CreateUnifiedStateEntry("userStatusSentinelKey", codec.CreateMinimalUserStatus("old@example.com", ""))
				for key, value := range stateDbCredentialEntries(originalOAuth, originalStatus) {
					execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", key, value)
				}
				execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES ('antigravity.userStatus', NULL), ('antigravityIde.userStatus', ''), ('antigravityOnboarding', ?)", []byte{0, 1, 255})
				execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES ('user.setting', 'before')")
				want := readSwitchTestRows(t, db)
				mainAfter, err := os.ReadFile(path)
				if err != nil || !reflect.DeepEqual(mainBefore, mainAfter) {
					t.Fatal("fixture must keep original credentials only in WAL")
				}

				captured, err := captureStateDbCredentials(context.Background(), path)
				if err != nil || captured == nil {
					t.Fatalf("capture native credential keys: %v", err)
				}
				if !keepOpen {
					if err := db.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if err := NewSQLiteStateDbInjector().InjectExistingOAuthCredentials(context.Background(), path, account.Tokens, account.Profile.Email); err != nil {
					t.Fatal(err)
				}
				if !keepOpen {
					db = openSwitchTestDatabase(t, path)
				}
				// 回滚不得覆盖切号期间其他连接更新的非凭据状态。
				execSwitchTestSQL(t, db, "UPDATE ItemTable SET value = 'later' WHERE key = 'user.setting'")
				want["user.setting"] = "later"
				identity, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := captured.restore(context.Background()); err != nil {
					t.Fatal(err)
				}
				if got := readSwitchTestRows(t, db); !reflect.DeepEqual(got, want) {
					t.Fatal("rollback lost WAL values, null/blob/absent semantics or unrelated edits")
				}
				after, err := os.Stat(path)
				if err != nil || !os.SameFile(identity, after) {
					t.Fatal("rollback replaced database file")
				}
			})
		}
	}
}

func TestSwitchStateDbRollbackFailureIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.vscdb")
	db := openSwitchTestDatabase(t, path)
	execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	original := (&ProtobufCodec{}).CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", []byte("original"))
	execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES ('antigravityUnifiedStateSync.oauthToken', ?)", original)
	captured, err := captureStateDbCredentials(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewSQLiteStateDbInjector().InjectOAuthCredentials(context.Background(), path, model.OAuthTokens{AccessToken: "fixture"}, "fixture@example.com"); err != nil {
		t.Fatal(err)
	}
	before := readSwitchTestRows(t, db)
	execSwitchTestSQL(t, db, "CREATE TRIGGER deny_restore BEFORE UPDATE ON ItemTable WHEN NEW.key = 'antigravityUnifiedStateSync.oauthToken' BEGIN SELECT RAISE(ABORT, 'restore denied'); END")
	if err := captured.restore(context.Background()); err == nil || !strings.Contains(err.Error(), "restore denied") {
		t.Fatalf("restore failure not propagated: %v", err)
	}
	if !reflect.DeepEqual(readSwitchTestRows(t, db), before) {
		t.Fatal("failed restoration committed partial field changes")
	}
	execSwitchTestSQL(t, db, "DROP TRIGGER deny_restore")
	if err := captured.restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readSwitchTestRows(t, db); !reflect.DeepEqual(got, map[string]any{"antigravityUnifiedStateSync.oauthToken": original}) {
		t.Fatal("retry did not restore original field set")
	}
}

func TestStateDbCredentialSnapshotFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.vscdb")
	if snapshot, err := captureStateDbCredentials(context.Background(), path); err != nil || snapshot != nil {
		t.Fatalf("absent database must not be created: %v", err)
	}
	if err := NewSQLiteStateDbInjector().InjectExistingOAuthCredentials(context.Background(), path, model.OAuthTokens{AccessToken: "fixture"}, "fixture@example.com"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("existing-only injection did not reject missing DB: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("snapshot or existing-only injection created absent database")
	}
	original := []byte("not a database")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if snapshot, err := captureStateDbCredentials(context.Background(), path); err == nil || snapshot != nil {
		t.Fatal("unreadable database accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !reflect.DeepEqual(got, original) {
		t.Fatal("failed capture changed database")
	}
}

func TestVsCodeExtensionEmailReadsLastLoginUsername(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	path, err := ResolveStateDbPath(model.HostTypeExtension)
	if err != nil {
		t.Fatal(err)
	}
	db := openSwitchTestDatabase(t, path)
	execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)",
		"google.google-antigravity",
		`{"antigravity-storage":{"agy.onboarding.lastLoginUsername":"vscode.user@example.com"}}`,
	)

	got, err := NewSQLiteStateDbInjector().ReadVsCodeExtensionEmail(context.Background(), path)
	if err != nil || got != "vscode.user@example.com" {
		t.Fatalf("ReadVsCodeExtensionEmail = (%q, %v), want vscode.user@example.com", got, err)
	}
}
