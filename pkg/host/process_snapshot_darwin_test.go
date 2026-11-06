//go:build darwin

package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestDarwinCustomProcessIdentity(t *testing.T) {
	for _, hostType := range []model.HostType{model.HostTypeApp, model.HostTypeIDE} {
		t.Run(string(hostType), func(t *testing.T) {
			executable := filepath.Join(t.TempDir(), "Custom Host")
			pathFixture(t, executable, []byte("fixture, never executed"), 0700)
			actual, err := filepath.EvalSymlinks(executable)
			if err != nil {
				t.Fatal(err)
			}
			probe := &ProcessProbe{
				runCommand: func(context.Context, string, ...string) ([]byte, error) {
					return []byte("42 1 " + executable + " --fixture\n"), nil
				},
				darwinTable: func() (map[int]processIdentity, error) {
					return map[int]processIdentity{42: {ppid: 1, start: 100}}, nil
				},
				darwinIdentity: func(int) (processIdentity, error) {
					return processIdentity{ppid: 1, start: 100, path: actual}, nil
				},
			}
			manager := &ProcessManager{probe: probe}
			manager.SetCustomPaths(map[string]string{string(hostType): executable})
			pids, err := manager.findHostPidsContext(context.Background(), hostType)
			if err != nil || len(pids) != 1 || pids[0] != 42 {
				t.Fatalf("custom executable not verified: %v %v", pids, err)
			}
			probe.darwinTable = func() (map[int]processIdentity, error) { return nil, nil }
			if pids, err := manager.findHostPidsContext(context.Background(), hostType); err != nil || len(pids) != 0 {
				t.Fatalf("unverified custom executable was not skipped: %v %v", pids, err)
			}
		})
	}
}

func TestDarwinNativeProcessIdentitySelf(t *testing.T) {
	identity, err := darwinProcessIdentity(os.Getpid())
	if err != nil {
		t.Fatalf("native identity: %v", err)
	}
	if identity.start == 0 || identity.path == "" || identity.ppid <= 0 {
		t.Fatal("incomplete native identity")
	}
	table, err := darwinProcessTable()
	if err != nil {
		t.Fatalf("kernel process table: %v", err)
	}
	if table[os.Getpid()].start != identity.start {
		t.Fatal("native start time differs from process table")
	}
}
