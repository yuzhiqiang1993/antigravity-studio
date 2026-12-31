package ownership

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Fixtures follow archive/cmp e45a6ddb HostOwnershipStore.kt's @Serializable
// declarations: schema_version is snake_case; all remaining fields are camelCase.
func TestOwnershipHistoricalReceipts(t *testing.T) {
	for _, original := range []string{"null", `""`, `"http://localhost:7890"`} {
		for _, camel := range []bool{true, false} {
			fixture := `{"schema_version":1,"managedEndpoint":"http://127.0.0.1:8321","originalEndpoint":` + original + `,"appOwner":false,"cliOwner":true,"extensionOwner":false,"ideOwner":true}`
			if !camel {
				fixture = strings.NewReplacer("managedEndpoint", "managed_endpoint", "originalEndpoint", "original_endpoint", "appOwner", "app_owner", "cliOwner", "cli_owner", "extensionOwner", "extension_owner", "ideOwner", "ide_owner").Replace(fixture)
			}
			var receipt model.EnvironmentReceipt
			if err := json.Unmarshal([]byte(fixture), &receipt); err != nil {
				t.Fatal(err)
			}
			if receipt.ManagedEndpoint != "http://127.0.0.1:8321" || !receipt.CliOwner || !receipt.IdeOwner || receipt.AppOwner || receipt.ExtensionOwner {
				t.Fatalf("wrong ownership: %+v", receipt)
			}
			if original == "null" {
				if receipt.OriginalEndpoint != nil {
					t.Fatal("null original became present")
				}
			} else {
				var want string
				_ = json.Unmarshal([]byte(original), &want)
				if receipt.OriginalEndpoint == nil || *receipt.OriginalEndpoint != want {
					t.Fatal("original value lost")
				}
			}
			encoded, err := json.Marshal(receipt)
			if err != nil || !strings.Contains(string(encoded), `"originalEndpoint":`+original) {
				t.Fatalf("round trip lost null/empty: %s, %v", encoded, err)
			}
		}
	}
	for _, fixture := range []string{
		`{"schema_version":1,"originalEndpoint":null,"original_endpoint":""}`,
		`{"schema_version":1,"cliOwner":false,"cli_owner":true}`,
	} {
		var receipt model.EnvironmentReceipt
		if err := json.Unmarshal([]byte(fixture), &receipt); err == nil {
			t.Fatal("conflicting aliases accepted")
		}
	}
	fixture := `{"schema_version":1,"settingsPath":"/isolated/settings.json","managedEndpoint":"http://127.0.0.1:8321","originalContent":"{}"}`
	var ide model.IdeReceipt
	var extension model.ExtensionReceipt
	if err := json.Unmarshal([]byte(fixture), &ide); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(fixture), &extension); err != nil {
		t.Fatal(err)
	}
	if ide.SettingsPath != "/isolated/settings.json" || extension.SettingsPath != ide.SettingsPath || extension.ManagedEndpoint != ide.ManagedEndpoint || extension.OriginalContent != "{}" || extension.RemovedFields != nil {
		t.Fatalf("historical settings receipts lost: %+v %+v", ide, extension)
	}
}

func TestOwnershipCanonicalReceipts(t *testing.T) {
	// 历史收据由 Go 继续管理；不要求已退役的 CMP 读取新版恢复元数据。
	s := NewHostOwnershipStore(t.TempDir())
	env := fakeOwnershipEnvironment(t, s, "http://127.0.0.1:8321", true)
	writeOwnershipTestFile(t, s.envFile, `{"schema_version":1,"managedEndpoint":"http://127.0.0.1:8321","originalEndpoint":"","appOwner":true,"cliOwner":true,"extensionOwner":false,"ideOwner":false}`)
	if err := s.DisableEnvironment(model.HostTypeApp); err != nil {
		t.Fatal(err)
	}
	receipt, err := s.ReadEnvironmentReceipt()
	if err != nil || receipt == nil {
		t.Fatalf("Go cannot read migrated multi-owner receipt: %v", err)
	}
	if receipt.AppOwner || !receipt.CliOwner || receipt.OriginalEndpoint == nil || *receipt.OriginalEndpoint != "" || env.writes != 0 {
		t.Fatalf("multi-owner state changed: %+v, %+v", receipt, env)
	}

	assertSettingsReceipt(t, model.IdeReceipt{SchemaVersion: 1, SettingsPath: "settings.json", ManagedEndpoint: "managed", OriginalContent: "{}"})
	assertSettingsReceipt(t, model.ExtensionReceipt{SchemaVersion: 1, SettingsPath: "settings.json", ManagedEndpoint: "managed", OriginalContent: "{}", RemovedFields: map[string]json.RawMessage{}})
	// 新版恢复元数据必须能由 Go 完整读回，不为旧 CMP 丢弃字段。
	pending := model.EnvironmentReceipt{SchemaVersion: 1, ManagedEndpoint: "B", PreviousManagedEndpoint: "A"}
	data, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	var restored model.EnvironmentReceipt
	if err := json.Unmarshal(data, &restored); err != nil || restored != pending {
		t.Fatalf("Go recovery metadata round trip failed: %+v %v", restored, err)
	}
	var migrated model.EnvironmentReceipt
	if err := json.Unmarshal([]byte(`{"schema_version":1,"managed_endpoint":"B","previous_managed_endpoint":"A"}`), &migrated); err != nil || migrated.PreviousManagedEndpoint != "A" {
		t.Fatalf("Go recovery metadata migration failed: %+v %v", migrated, err)
	}
}

func TestOwnershipRejectsInvalidOwners(t *testing.T) {
	for _, field := range []string{"appOwner", "cliOwner", "extensionOwner", "ideOwner"} {
		for _, value := range []string{"null", `"false"`, "0", "{}", "[]"} {
			t.Run(field+"="+value, func(t *testing.T) {
				s := NewHostOwnershipStore(t.TempDir())
				_ = fakeOwnershipEnvironment(t, s, "http://127.0.0.1:8321", true)
				fixture := `{"schema_version":1,"managedEndpoint":"http://127.0.0.1:8321","originalEndpoint":null,"` + field + `":` + value + `}`
				writeOwnershipTestFile(t, s.envFile, fixture)
				if _, err := s.ReadEnvironmentReceipt(); err == nil {
					t.Fatal("invalid owner decoded")
				}
				if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
					t.Fatalf("self-heal EnableEnvironment failed: %v", err)
				}
				if err := s.DisableEnvironment(model.HostTypeIDE); err != nil {
					t.Fatalf("DisableEnvironment failed: %v", err)
				}
			})
		}
	}
}

type ownershipTestEnvironment struct {
	value             string
	exists            bool
	readErr, writeErr error
	writes            int
}

func fakeOwnershipEnvironment(t *testing.T, s *HostOwnershipStore, value string, exists bool) *ownershipTestEnvironment {
	t.Helper()
	env := &ownershipTestEnvironment{value: value, exists: exists}
	s.SetEnvironment(func() (string, bool, error) {
		return env.value, env.exists, env.readErr
	}, func(value string) error {
		env.writes++
		if env.writeErr != nil {
			return env.writeErr
		}
		env.value, env.exists = value, true
		return nil
	}, func() error {
		env.writes++
		if env.writeErr != nil {
			return env.writeErr
		}
		env.value, env.exists = "", false
		return nil
	})
	return env
}

func TestOwnershipEnvironmentReadContext(t *testing.T) {
	s := NewHostOwnershipStore(t.TempDir())
	for _, tc := range []struct {
		name, value string
		exists      bool
		err         error
	}{
		{name: "missing"},
		{name: "empty", exists: true},
		{name: "value", value: "  external\n", exists: true},
		{name: "permission denied", err: os.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := fakeOwnershipEnvironment(t, s, tc.value, tc.exists)
			env.readErr = tc.err
			for _, read := range []func() (string, bool, error){
				func() (string, bool, error) { return s.ReadExternalSystemUrlCheckedContext(context.Background()) },
				s.ReadExternalSystemUrlChecked,
			} {
				value, exists, err := read()
				if value != tc.value || exists != tc.exists || !errors.Is(err, tc.err) {
					t.Fatalf("fake read changed: %q %v %v", value, exists, err)
				}
			}
			if got := s.ReadExternalSystemUrl(); got != tc.value || env.writes != 0 {
				t.Fatalf("legacy read changed value or wrote environment: %q %+v", got, env)
			}
		})
	}
	t.Run("legacy hooks", func(t *testing.T) {
		for _, want := range []string{"", "legacy"} {
			reads := 0
			s.SetEnvironment(func() (string, bool, error) { reads++; return want, want != "", nil }, nil, nil)
			value, exists, err := s.ReadExternalSystemUrlCheckedContext(context.Background())
			if value != want || exists != (want != "") || err != nil || reads != 1 {
				t.Fatalf("legacy hook bypassed: %q %v %v, reads=%d", value, exists, err, reads)
			}
			if got := s.ReadExternalSystemUrl(); got != want || reads != 2 {
				t.Fatalf("legacy API bypassed hook: %q, reads=%d", got, reads)
			}
		}
	})
	t.Run("already canceled does not read", func(t *testing.T) {
		s.SetEnvironment(func() (string, bool, error) {
			t.Fatal("canceled read called environment hook")
			return "", false, nil
		}, nil, nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		value, exists, err := s.ReadExternalSystemUrlCheckedContext(ctx)
		if value != "" || exists || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation lost: %q %v %v", value, exists, err)
		}
	})
}

func TestOwnershipEnvironmentRecovery(t *testing.T) {
	for _, original := range []struct {
		value  string
		exists bool
	}{
		{"", false}, {"", true}, {"http://localhost:7890", true}, {" ' ; $env:HOME = 'x'\r\n%PATH%! 中文 ", true},
	} {
		t.Run(original.value, func(t *testing.T) {
			s := NewHostOwnershipStore(t.TempDir())
			env := fakeOwnershipEnvironment(t, s, original.value, original.exists)
			if err := s.EnableEnvironment(model.HostTypeApp, 8321); err != nil {
				t.Fatal(err)
			}
			if err := s.EnableEnvironment(model.HostTypeCLI, 8322); err != nil {
				t.Fatal(err)
			}
			if err := s.DisableEnvironment(model.HostTypeApp); err != nil {
				t.Fatal(err)
			}
			if env.value != "http://127.0.0.1:8322" {
				t.Fatal("released another owner")
			}
			if err := s.DisableEnvironment(model.HostTypeCLI); err != nil {
				t.Fatal(err)
			}
			if env.value != original.value || env.exists != original.exists {
				t.Fatalf("original changed: %+v", env)
			}
			if receipt, err := s.ReadEnvironmentReceipt(); err != nil || receipt != nil {
				t.Fatalf("receipt not removed: %v %v", receipt, err)
			}
		})
	}
	t.Run("no receipt does not even read environment", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		env := fakeOwnershipEnvironment(t, s, "external", true)
		env.readErr = errors.New("must not read")
		if err := s.MigrateLegacyEnvironment(); err != nil {
			t.Fatal(err)
		}
		if err := s.DisableEnvironment(model.HostTypeIDE); err != nil {
			t.Fatal(err)
		}
		if env.writes != 0 {
			t.Fatal("modified external environment")
		}
	})
	t.Run("migration preserves external change", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		env := fakeOwnershipEnvironment(t, s, "original", true)
		if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
			t.Fatal(err)
		}
		env.value = "external"
		if err := s.MigrateLegacyEnvironment(); err != nil {
			t.Fatal(err)
		}
		if env.value != "external" || env.writes != 1 {
			t.Fatal("external change overwritten")
		}
	})
	t.Run("read and write errors retain exact receipt for retry", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		env := fakeOwnershipEnvironment(t, s, "original", true)
		if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
			t.Fatal(err)
		}
		before := readOwnershipTestFile(t, s.envFile)
		failure := errors.New("denied")
		env.readErr = failure
		if err := s.MigrateLegacyEnvironment(); !errors.Is(err, failure) {
			t.Fatalf("read error lost: %v", err)
		}
		if got := readOwnershipTestFile(t, s.envFile); got != before {
			t.Fatal("read failure changed receipt")
		}
		env.readErr, env.writeErr = nil, failure
		if err := s.DisableEnvironment(model.HostTypeIDE); !errors.Is(err, failure) {
			t.Fatalf("write error lost: %v", err)
		}
		if got := readOwnershipTestFile(t, s.envFile); got != before {
			t.Fatal("write failure changed receipt")
		}
		env.writeErr = nil
		if err := s.MigrateLegacyEnvironment(); err != nil {
			t.Fatal(err)
		}
		if env.value != "original" {
			t.Fatal("retry failed to restore original")
		}
	})
	t.Run("failed port change retains both possible managed values", func(t *testing.T) {
		for _, applied := range []bool{false, true} {
			s := NewHostOwnershipStore(t.TempDir())
			env := fakeOwnershipEnvironment(t, s, "original", true)
			if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
				t.Fatal(err)
			}
			env.writeErr = errors.New("write or notification failed")
			if err := s.EnableEnvironment(model.HostTypeIDE, 8322); err == nil {
				t.Fatal("write failure swallowed")
			}
			if applied {
				env.value = "http://127.0.0.1:8322"
			}
			env.writeErr = nil
			if err := s.MigrateLegacyEnvironment(); err != nil {
				t.Fatal(err)
			}
			if env.value != "original" {
				t.Fatalf("port change lost original: %+v", env)
			}
		}
	})
	t.Run("invalid receipt is self-healed on enable", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		_ = fakeOwnershipEnvironment(t, s, "external", true)
		writeOwnershipTestFile(t, s.envFile, `{"schema_version":99}`)
		if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err != nil {
			t.Fatalf("EnableEnvironment failed to self-heal invalid receipt: %v", err)
		}
	})
}

func TestOwnershipTrailingCommaEdits(t *testing.T) {
	t.Run("IDE appends to settings with a trailing comma", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		original := "{\r\n  \"user\": true, // keep , and }\r\n}\r\n"
		writeOwnershipTestFile(t, path, original)
		if err := s.EnableIde(8321, path); err != nil {
			t.Fatal(err)
		}
		managed := readOwnershipTestFile(t, path)
		if endpoint, ok := ExtractJetskiEndpoint(managed); !ok || endpoint != "http://127.0.0.1:8321" {
			t.Fatalf("missing managed endpoint: %s", managed)
		}
		if err := s.DisableIde(path); err != nil {
			t.Fatal(err)
		}
		if got := readOwnershipTestFile(t, path); got != original {
			t.Fatalf("settings changed after restore: %s", got)
		}
	})
	t.Run("extension removes the only setting and preserves comments", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		writeOwnershipTestFile(t, path, "{\"http.proxy\":\"http://127.0.0.1:8321\" /* a,b */, // keep\n}")
		if err := s.EnableExtension(8321, path); err != nil {
			t.Fatal(err)
		}
		got := readOwnershipTestFile(t, path)
		if got != "{ /* a,b */ // keep\n}" {
			t.Errorf("invalid settings after removing proxy: %s", got)
		}
		writeOwnershipTestFile(t, path, "{\"user\":1, /* keep , */}")
		if err := s.DisableExtension(path); err != nil {
			t.Fatal(err)
		}
		got = readOwnershipTestFile(t, path)
		fields, err := ParseOwnershipSettings(got)
		if err != nil || string(fields["http.proxy"].Value) != "\"http://127.0.0.1:8321\"" || string(fields["user"].Value) != "1" || !strings.Contains(got, "/* keep , */") {
			t.Fatalf("invalid settings after restore: %s", got)
		}
	})
}

func TestOwnershipSettingsRecovery(t *testing.T) {
	t.Run("extension preserves user edits and exact unrelated bytes", func(t *testing.T) {
		dir := t.TempDir()
		s := NewHostOwnershipStore(filepath.Join(dir, "receipts"))
		path := filepath.Join(dir, "settings.json")
		original := "{\r\n\t\"http.proxy\": \"http://127.0.0.1:8321\",\r\n\t\"antigravity.studioProxyUrl\": null,\r\n\t\"editor.fontSize\" : 14, \"large\": 9007199254740993, \"nested\": {\"http.proxy\":\"keep\"}\r\n}"
		writeOwnershipTestFile(t, path, original)
		if err := s.EnableExtension(8321, path); err != nil {
			t.Fatal(err)
		}
		managed := readOwnershipTestFile(t, path)
		if !strings.Contains(managed, `"large": 9007199254740993`) || !strings.Contains(managed, `"nested": {"http.proxy":"keep"}`) {
			t.Fatal("unrelated bytes changed")
		}
		if err := s.EnableExtension(8322, path); err != nil {
			t.Fatal(err)
		}
		managed = strings.Replace(managed, `"editor.fontSize" : 14`, `"editor.fontSize" : 20`, 1)
		managed, err := editOwnershipSetting(managed, "http.proxy", json.RawMessage(`"http://user:7890"`))
		if err != nil {
			t.Fatal(err)
		}
		writeOwnershipTestFile(t, path, managed)
		before := readOwnershipTestFile(t, s.extFile)
		backup := filepath.Join(dir, "settings-backup.json")
		if err := os.Rename(path, backup); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := s.DisableExtension(path); err == nil {
			t.Fatal("settings restore failure swallowed")
		}
		if readOwnershipTestFile(t, s.extFile) != before || readOwnershipTestFile(t, backup) != managed {
			t.Fatal("failed restore changed receipt or settings")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(backup, path); err != nil {
			t.Fatal(err)
		}
		if err := s.DisableExtension(path); err != nil {
			t.Fatalf("retry restore: %v", err)
		}
		if receipt, err := s.ReadExtensionReceipt(); err != nil || receipt != nil {
			t.Fatalf("receipt not cleared after successful recovery: %+v %v", receipt, err)
		}
		restored := readOwnershipTestFile(t, path)
		fields, err := ParseOwnershipSettings(restored)
		if err != nil {
			t.Fatal(err)
		}
		if string(fields["http.proxy"].Value) != `"http://user:7890"` || string(fields[ExtensionStudioKey].Value) != "null" || !strings.Contains(restored, `"editor.fontSize" : 20`) {
			t.Fatalf("user edit/original null lost: %s", restored)
		}
	})
	t.Run("external proxy with matching port is not owned", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		original := `{"http.proxy":"https://external.example:8321","http.proxySupport":"on"}`
		writeOwnershipTestFile(t, path, original)
		if err := s.EnableExtension(8321, path); err != nil {
			t.Fatal(err)
		}
		if readOwnershipTestFile(t, path) != original {
			t.Fatal("external proxy removed")
		}
		if err := s.DisableExtension(path); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("JSONC comments and duplicate keys are supported while broken JSON is rejected", func(t *testing.T) {
		for _, validJSONC := range []string{"{ // comment\n\"a\":1,\n}", `{"a":1,"a":2}`} {
			s := NewHostOwnershipStore(t.TempDir())
			path := filepath.Join(t.TempDir(), "settings.json")
			writeOwnershipTestFile(t, path, validJSONC)
			if err := s.EnableExtension(8321, path); err != nil {
				t.Fatalf("valid JSONC rejected: %v", err)
			}
			if err := s.DisableExtension(path); err != nil {
				t.Fatalf("DisableExtension on JSONC failed: %v", err)
			}
		}
		for _, original := range []string{"{broken", "null"} {
			s := NewHostOwnershipStore(t.TempDir())
			path := filepath.Join(t.TempDir(), "settings.json")
			writeOwnershipTestFile(t, path, original)
			if err := s.EnableExtension(8321, path); err == nil {
				t.Fatalf("unsafe format accepted: %s", original)
			}
			if readOwnershipTestFile(t, path) != original {
				t.Fatal("unsafe format overwritten")
			}
		}
	})
	t.Run("IDE failed port change survives store restart", func(t *testing.T) {
		for _, current := range []string{"http://127.0.0.1:8321", "http://127.0.0.1:8322", "http://external:7890"} {
			t.Run(current, func(t *testing.T) {
				dir := t.TempDir()
				s := NewHostOwnershipStore(filepath.Join(dir, "receipts"))
				path := filepath.Join(dir, "settings.json")
				writeOwnershipTestFile(t, path, `{"jetski.cloudCodeUrl":null,"user":"original"}`)
				if err := s.EnableIde(8321, path); err != nil {
					t.Fatal(err)
				}
				old := readOwnershipTestFile(t, path)
				backup := filepath.Join(dir, "settings-backup.json")
				if err := os.Rename(path, backup); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(backup, path); err != nil {
					t.Skipf("isolated symlink unavailable: %v", err)
				}
				if err := s.EnableIde(8322, path); err == nil {
					t.Fatal("settings write unexpectedly succeeded")
				}
				receipt, err := s.ReadIdeReceipt()
				if err != nil || receipt == nil || receipt.ManagedEndpoint != "http://127.0.0.1:8322" || receipt.PreviousManagedEndpoint != "http://127.0.0.1:8321" {
					t.Fatalf("failed port change lost recovery endpoints: %+v %v", receipt, err)
				}
				if readOwnershipTestFile(t, backup) != old {
					t.Fatal("failed write changed settings")
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(backup, path); err != nil {
					t.Fatal(err)
				}
				// B 模拟 settings 已提交但进程在清除 pending 元数据前中断。
				changed := `{"jetski.cloudCodeUrl":"` + current + `","user":"later"}`
				writeOwnershipTestFile(t, path, changed)
				s = NewHostOwnershipStore(filepath.Join(dir, "receipts"))
				if current != "http://external:7890" {
					before := readOwnershipTestFile(t, s.ideFile)
					if err := os.Rename(path, backup); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
					if err := s.DisableIde(path); err == nil {
						t.Fatal("settings restore failure swallowed")
					}
					if readOwnershipTestFile(t, s.ideFile) != before || readOwnershipTestFile(t, backup) != changed {
						t.Fatal("failed restore changed receipt or settings")
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(backup, path); err != nil {
						t.Fatal(err)
					}
				}
				if err := s.DisableIde(path); err != nil {
					t.Fatalf("retry restore: %v", err)
				}
				want := `{"jetski.cloudCodeUrl":null,"user":"later"}`
				if current == "http://external:7890" {
					want = changed
				}
				if got := readOwnershipTestFile(t, path); got != want {
					t.Fatalf("recovery = %s, want %s", got, want)
				}
				if receipt, err := s.ReadIdeReceipt(); err != nil || receipt != nil {
					t.Fatalf("receipt not cleared after successful recovery: %+v %v", receipt, err)
				}
			})
		}
	})
	t.Run("IDE successful port change clears recovery metadata", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		writeOwnershipTestFile(t, path, "{}")
		for _, port := range []int{8321, 8322} {
			if err := s.EnableIde(port, path); err != nil {
				t.Fatal(err)
			}
		}
		receipt, err := s.ReadIdeReceipt()
		if err != nil || receipt == nil || receipt.PreviousManagedEndpoint != "" {
			t.Fatalf("pending metadata not cleared: %+v %v", receipt, err)
		}
		if err := s.DisableIde(path); err != nil {
			t.Fatal(err)
		}
		if got := readOwnershipTestFile(t, path); got != "{}" {
			t.Fatalf("original content lost: %s", got)
		}
	})
	t.Run("IDE external endpoint survives restore", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		writeOwnershipTestFile(t, path, "{}")
		if err := s.EnableIde(8321, path); err != nil {
			t.Fatal(err)
		}
		changed := `{"jetski.cloudCodeUrl":"http://external:8321","user":true}`
		writeOwnershipTestFile(t, path, changed)
		if err := s.DisableIde(path); err != nil {
			t.Fatal(err)
		}
		if readOwnershipTestFile(t, path) != changed {
			t.Fatal("external endpoint overwritten")
		}
	})
	t.Run("IDE historical receipt preserves later edits and original null", func(t *testing.T) {
		s := NewHostOwnershipStore(t.TempDir())
		path := filepath.Join(t.TempDir(), "settings.json")
		encodedPath, _ := json.Marshal(path)
		fixture := `{"schema_version":1,"settingsPath":` + string(encodedPath) + `,"managedEndpoint":"http://127.0.0.1:8321","originalContent":"{\"jetski.cloudCodeUrl\":null,\"editor.fontSize\":14}"}`
		writeOwnershipTestFile(t, s.ideFile, fixture)
		writeOwnershipTestFile(t, path, `{"nested":{"jetski.cloudCodeUrl":"keep"},"jetski.cloudCodeUrl":"http://127.0.0.1:8321","editor.fontSize":20}`)
		if err := s.DisableIde(path); err != nil {
			t.Fatal(err)
		}
		got := readOwnershipTestFile(t, path)
		if got != `{"nested":{"jetski.cloudCodeUrl":"keep"},"jetski.cloudCodeUrl":null,"editor.fontSize":20}` {
			t.Fatalf("IDE restore changed unrelated settings: %s", got)
		}
	})

	t.Run("handles UTF-8 BOM in Windows settings.json", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "settings.json")
		original := "\xef\xbb\xbf{\n  \"editor.fontSize\": 16\n}\n"
		writeOwnershipTestFile(t, path, original)
		s := NewHostOwnershipStore(t.TempDir())
		if err := s.EnableIde(8321, path); err != nil {
			t.Fatalf("EnableIde with BOM failed: %v", err)
		}
		enabled := readOwnershipTestFile(t, path)
		if !strings.HasPrefix(enabled, "\xef\xbb\xbf") {
			t.Fatalf("UTF-8 BOM lost after EnableIde: %q", enabled)
		}
		if ep, ok := ExtractJetskiEndpoint(enabled); !ok || ep != "http://127.0.0.1:8321" {
			t.Fatalf("ExtractJetskiEndpoint with BOM = (%q, %v)", ep, ok)
		}
		if err := s.DisableIde(path); err != nil {
			t.Fatalf("DisableIde with BOM failed: %v", err)
		}
		if got := readOwnershipTestFile(t, path); got != original {
			t.Fatalf("DisableIde with BOM did not restore original: %q", got)
		}
	})
}

func writeOwnershipTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readOwnershipTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertSettingsReceipt[T model.IdeReceipt | model.ExtensionReceipt](t *testing.T, receipt T) {
	t.Helper()
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"schema_version"`, `"settingsPath"`, `"managedEndpoint"`, `"originalContent"`} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("canonical field %s missing: %s", key, data)
		}
	}
	for _, key := range []string{`"settings_path"`, `"managed_endpoint"`, `"original_content"`, `"removed_fields"`} {
		if strings.Contains(string(data), key) {
			t.Fatalf("snake-case field written: %s", data)
		}
	}
}
