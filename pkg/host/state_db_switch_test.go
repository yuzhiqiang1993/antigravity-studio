package host

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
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
			if email, err := NewHostManager().readHostActiveEmailContext(context.Background(), model.HostTypeIDE, nil); err != nil || email != nil {
				t.Fatalf("missing account database: email=%v err=%v", email, err)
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
			email, probeErr := NewHostManager().readHostActiveEmailContext(context.Background(), model.HostTypeIDE, nil)
			if (probeErr != nil) != tc.wantError || (email == nil) != (tc.wantEmail == "") || (email != nil && *email != tc.wantEmail) {
				t.Fatalf("account probe: email=%v err=%v", email, probeErr)
			}
		})
	}
}

func TestNativeStateSyncPreservesUnrelatedEntriesAndSameAccountStatus(t *testing.T) {
	for _, existingOnly := range []bool{false, true} {
		name := "injector"
		if existingOnly {
			name = "switch existing DB"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.vscdb")
			db := openSwitchTestDatabase(t, path)
			execSwitchTestSQL(t, db, "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
			codec := &ProtobufCodec{}
			otherTopic, _ := base64.StdEncoding.DecodeString(codec.CreateUnifiedStateEntry("other-entry", []byte("keep-other-account-metadata")))
			oauth, _ := base64.StdEncoding.DecodeString(codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", codec.CreateOAuthInfo("old", "old", 1, "", false)))
			oauth = append(oauth, otherTopic...)
			// Fixed-width unknown fields must survive byte-for-byte as well.
			unknown := append(codec.EncodeTag(33, 5), []byte{1, 2, 3, 4}...)
			oauth = append(oauth, unknown...)
			status := codec.CreateUnifiedStateEntry("userStatusSentinelKey", append(codec.CreateMinimalUserStatus("same@example.com", "Original Name"), codec.EncodeStringField(38, "retain")...))
			execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", "antigravityUnifiedStateSync.oauthToken", base64.StdEncoding.EncodeToString(oauth))
			execSwitchTestSQL(t, db, "INSERT INTO ItemTable VALUES (?, ?)", "antigravityUnifiedStateSync.userStatus", status)
			tokens := model.OAuthTokens{AccessToken: "new", RefreshToken: "new"}
			var injectErr error
			if existingOnly {
				injectErr = NewSQLiteStateDbInjector().injectExistingOAuthCredentials(context.Background(), path, tokens, "same@example.com")
			} else {
				injectErr = NewSQLiteStateDbInjector().InjectOAuthCredentials(context.Background(), path, tokens, "same@example.com")
			}
			if injectErr != nil {
				t.Fatal(injectErr)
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

func TestSwitchStateDbRollbackWAL(t *testing.T) {
	for _, hostType := range []model.HostType{model.HostTypeIDE, model.HostTypeApp} {
		for _, keepOpen := range []bool{false, true} {
			name := string(hostType) + "/closed"
			if keepOpen {
				name = string(hostType) + "/open"
			}
			t.Run(name, func(t *testing.T) {
				home := credentialSandbox(t, &fakeSwitchCredentials{})
				_, account := switchSafetyCoordinator(t, home)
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
				execSwitchTestSQL(t, db, "DELETE FROM ItemTable WHERE key = ?", "antigravityIde.oauthToken")
				execSwitchTestSQL(t, db, "UPDATE ItemTable SET value = NULL WHERE key = ?", "antigravity.userStatus")
				execSwitchTestSQL(t, db, "UPDATE ItemTable SET value = '' WHERE key = ?", "antigravityIde.userStatus")
				execSwitchTestSQL(t, db, "UPDATE ItemTable SET value = ? WHERE key = ?", []byte{0, 1, 255}, "antigravityOnboarding")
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
				if err := NewSQLiteStateDbInjector().injectExistingOAuthCredentials(context.Background(), path, account.Tokens, account.Profile.Email); err != nil {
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
	if err := NewSQLiteStateDbInjector().injectExistingOAuthCredentials(context.Background(), path, model.OAuthTokens{AccessToken: "fixture"}, "fixture@example.com"); !errors.Is(err, os.ErrNotExist) {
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

	email, err := NewHostManager().readHostActiveEmailContext(context.Background(), model.HostTypeExtension, &hostScan{})
	if err != nil || email == nil || *email != "vscode.user@example.com" {
		t.Fatalf("readHostActiveEmailContext(extension) = (%v, %v), want vscode.user@example.com", email, err)
	}
}
