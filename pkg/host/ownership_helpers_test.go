package host

import (
	"os"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/ownership"
)

type ownershipTestEnvironment struct {
	value             string
	exists            bool
	readErr, writeErr error
	writes            int
}

func fakeOwnershipEnvironment(t *testing.T, value string, exists bool) *ownershipTestEnvironment {
	t.Helper()
	env := &ownershipTestEnvironment{value: value, exists: exists}
	ownership.SetSystemEnvironmentHooksForTest(func() (string, bool, error) {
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
	t.Cleanup(func() { ownership.SetSystemEnvironmentHooksForTest(nil, nil, nil) })
	return env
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

func waitForTestFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected file to appear: %s", path)
}
