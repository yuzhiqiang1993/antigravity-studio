package host

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const (
	lockHelperEnv = "ANTIGRAVITY_LOCK_TEST_HELPER"
	lockDirEnv    = "ANTIGRAVITY_LOCK_TEST_DIR"
)

func TestCrossProcessAccountSwitchLock(t *testing.T) {
	if os.Getenv(lockHelperEnv) == "1" {
		dir := os.Getenv(lockDirEnv)
		lock := NewCrossProcessAccountSwitchLock(dir)
		if err := lock.WithLock("helper", func() error {
			if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600); err != nil {
				return err
			}
			deadline := time.Now().Add(5 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
					return nil
				}
				if time.Now().After(deadline) {
					return errors.New("timed out waiting for parent")
				}
				time.Sleep(10 * time.Millisecond)
			}
		}); err != nil {
			t.Fatalf("helper lock: %v", err)
		}
		return
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessAccountSwitchLock$")
	cmd.Env = append(os.Environ(), lockHelperEnv+"=1", lockDirEnv+"="+dir)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatalf("start lock holder: %v", err)
	}
	finished := false
	t.Cleanup(func() {
		if finished {
			return
		}
		_ = os.WriteFile(filepath.Join(dir, "release"), nil, 0o600)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	waitForTestFile(t, filepath.Join(dir, "ready"))
	lock := NewCrossProcessAccountSwitchLock(dir)
	ran := false
	err := lock.WithLock("parent", func() error {
		ran = true
		return nil
	})
	var lockErr *AccountSwitchLockException
	if !errors.As(err, &lockErr) || ran {
		t.Fatalf("foreign process must block account switch: ran=%v err=%v", ran, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitErr := cmd.Wait()
	finished = true
	if waitErr != nil {
		t.Fatalf("lock holder failed: %v\n%s", waitErr, output.String())
	}

	if err := lock.WithLock("parent", func() error {
		ran = true
		return nil
	}); err != nil || !ran {
		t.Fatalf("account switch did not resume after release: ran=%v err=%v", ran, err)
	}
	if _, err := os.Stat(lock.LockFile()); !os.IsNotExist(err) {
		t.Fatalf("released lock file still exists: %v", err)
	}
}

func waitForTestFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
