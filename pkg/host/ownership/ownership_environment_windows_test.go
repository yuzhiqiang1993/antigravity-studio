//go:build windows

package ownership

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestOwnershipWindowsEnvironmentTypes(t *testing.T) {
	for _, value := range []string{"", "http://localhost:7890", "%PROXY_ENDPOINT%"} {
		got, exists, err := readOwnershipWindowsEnvironmentValue(func(name string) (string, uint32, error) {
			if name != EnvironmentKey {
				t.Fatalf("unexpected environment key %q", name)
			}
			return value, registry.SZ, nil
		})
		if err != nil || !exists || got != value {
			t.Fatalf("REG_SZ value changed: %q %v %v", got, exists, err)
		}
	}
	if _, exists, err := readOwnershipWindowsEnvironmentValue(func(string) (string, uint32, error) {
		return "", 0, windows.ERROR_FILE_NOT_FOUND
	}); err != nil || exists {
		t.Fatalf("missing registry value misread: %v %v", exists, err)
	}

	if _, exists, err := readOwnershipWindowsEnvironmentValue(func(string) (string, uint32, error) {
		return "", 0, windows.ERROR_ACCESS_DENIED
	}); !errors.Is(err, windows.ERROR_ACCESS_DENIED) || exists {
		t.Fatalf("registry permission error treated as missing: %v %v", exists, err)
	}

	s := NewHostOwnershipStore(t.TempDir())
	env := fakeOwnershipEnvironment(t, "%PROXY_ENDPOINT%", true)
	SetSystemEnvironmentHooksForTest(func() (string, bool, error) {
		return readOwnershipWindowsEnvironmentValue(func(string) (string, uint32, error) {
			return env.value, registry.EXPAND_SZ, nil
		})
	}, func(string) error {
		t.Fatal("REG_EXPAND_SZ must not be written")
		return nil
	}, func() error {
		t.Fatal("REG_EXPAND_SZ must not be deleted")
		return nil
	})
	for _, read := range []func() (string, bool, error){
		func() (string, bool, error) { return s.ReadExternalSystemUrlCheckedContext(context.Background()) },
		s.ReadExternalSystemUrlChecked,
		readSystemEnvironmentState,
	} {
		if _, exists, err := read(); err == nil || exists || !strings.Contains(err.Error(), "REG_EXPAND_SZ") {
			t.Fatalf("expand type allowed during read: %v %v", exists, err)
		}
	}
	if err := s.EnableEnvironment(model.HostTypeIDE, 8321); err == nil || !strings.Contains(err.Error(), "REG_EXPAND_SZ") {
		t.Fatalf("expand type not explicitly rejected: %v", err)
	}
	if receipt, err := s.ReadEnvironmentReceipt(); err != nil || receipt != nil {
		t.Fatalf("rejected takeover created receipt: %+v %v", receipt, err)
	}
	fixture := `{"schema_version":1,"managedEndpoint":"http://127.0.0.1:8321","originalEndpoint":"original","ideOwner":true}`
	writeOwnershipTestFile(t, s.envFile, fixture)
	if err := s.DisableEnvironment(model.HostTypeIDE); err == nil {
		t.Fatal("expand type allowed during restore")
	}
	if err := s.MigrateLegacyEnvironment(); err == nil {
		t.Fatal("expand type allowed during migration")
	}
	if readOwnershipTestFile(t, s.envFile) != fixture || env.value != "%PROXY_ENDPOINT%" {
		t.Fatal("rejected registry type lost original value or receipt")
	}
}
