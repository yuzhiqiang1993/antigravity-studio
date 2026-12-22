package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestClassifyHostExcludesThirdPartyAntigravityACP(t *testing.T) {
	cases := []struct {
		name string
		snap ProcessSnapshot
		want model.HostType
	}{
		{
			name: "android studio antigravity-acp main",
			snap: ProcessSnapshot{
				PID:            73003,
				PPID:           72439,
				CommandLine:    `/Users/test/.android/studio/agent/binaries/antigravity-acp/darwin-aarch64/antigravity acp --process-per-session`,
				executablePath: `/Users/test/.android/studio/agent/binaries/antigravity-acp/darwin-aarch64/antigravity`,
			},
			want: "",
		},
		{
			name: "android studio antigravity-acp worker",
			snap: ProcessSnapshot{
				PID:            73300,
				PPID:           73003,
				CommandLine:    `/Users/test/.android/studio/agent/binaries/antigravity-acp/darwin-aarch64/antigravity acp --worker --app_data_dir=antigravity-cli`,
				executablePath: `/Users/test/.android/studio/agent/binaries/antigravity-acp/darwin-aarch64/antigravity`,
			},
			want: "",
		},
		{
			name: "generic acp subcommand binary",
			snap: ProcessSnapshot{
				PID:            73301,
				CommandLine:    `/opt/tools/antigravity acp --stdio`,
				executablePath: `/opt/tools/antigravity`,
			},
			want: "",
		},
		{
			name: "real macOS Antigravity App",
			snap: ProcessSnapshot{
				PID:            95501,
				PPID:           1,
				CommandLine:    `/Applications/Antigravity.app/Contents/MacOS/Antigravity --remote-debugging-port=0`,
				executablePath: `/Applications/Antigravity.app/Contents/MacOS/Antigravity`,
			},
			want: model.HostTypeApp,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ClassifyHost(tc.snap)
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("ClassifyHost = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.want != "")
			}
		})
	}
}

type orderedOrphanController struct {
	mu        sync.Mutex
	processes *[]ProcessSnapshot
	signaled  []int
}

func (c *orderedOrphanController) GracefulTerminate(_ context.Context, pid int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.signaled = append(c.signaled, pid)
	for i, process := range *c.processes {
		if process.PID == pid {
			*c.processes = append((*c.processes)[:i], (*c.processes)[i+1:]...)
			break
		}
	}
	return nil
}

func (c *orderedOrphanController) ForceKillTree(context.Context, int) error { return nil }

func TestTerminateAppCleansOrphanLanguageServerAndHelpers(t *testing.T) {
	lsPath := `/Applications/Antigravity.app/Contents/Resources/bin/language_server`
	helperPath := `/Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper.app/Contents/MacOS/Antigravity Helper`
	processes := []ProcessSnapshot{
		{PID: 2147483610, PPID: 1, CommandLine: lsPath + " --standalone", executablePath: lsPath, startTime: 100},
		{PID: 2147483611, PPID: 1, CommandLine: helperPath + " --import=sidecar1", executablePath: helperPath, startTime: 101},
		{PID: 2147483612, PPID: 1, CommandLine: helperPath + " --import=sidecar2", executablePath: helperPath, startTime: 102},
	}
	controller := &orderedOrphanController{processes: &processes}
	manager := &ProcessManager{
		controller: controller,
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) {
			controller.mu.Lock()
			defer controller.mu.Unlock()
			return append([]ProcessSnapshot(nil), processes...), nil
		},
		verifyProcess: func(pid int) (processIdentity, error) {
			controller.mu.Lock()
			defer controller.mu.Unlock()
			for _, p := range processes {
				if p.PID == pid {
					return processIdentity{path: p.executablePath, start: p.startTime}, nil
				}
			}
			return processIdentity{}, fmt.Errorf("PID %d gone", pid)
		},
	}
	res, err := manager.ControlHostProcess(model.HostTypeApp, "terminate")
	if err != nil || !res.Success {
		t.Fatalf("ControlHostProcess(app, terminate) = %+v, %v", res, err)
	}
	if len(controller.signaled) == 0 || controller.signaled[0] != 2147483610 {
		t.Fatalf("expected orphan language_server to be signaled first, got %v", controller.signaled)
	}
	if runtime.GOOS == "darwin" {
		if len(controller.signaled) != 3 || len(processes) != 0 {
			t.Fatalf("expected all darwin orphan helpers cleaned, signaled=%v remaining=%v", controller.signaled, processes)
		}
	} else if len(controller.signaled) != 1 {
		t.Fatalf("expected orphan language_server cleaned, signaled=%v", controller.signaled)
	}
}

func TestTerminateHostFailsWhenVerifiedTargetRemainsAlive(t *testing.T) {
	// 用真实存活但不会被测试 mock controller 杀掉的子进程验证手动关闭不再谎报成功。
	if os.Getenv("ANTIGRAVITY_STUB_ALIVE_HELPER") == "1" {
		time.Sleep(30 * time.Second)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestTerminateHostFailsWhenVerifiedTargetRemainsAlive$")
	cmd.Env = append(os.Environ(), "ANTIGRAVITY_STUB_ALIVE_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	appPath := `/Applications/Antigravity.app/Contents/MacOS/Antigravity`
	snap := ProcessSnapshot{PID: cmd.Process.Pid, PPID: 1, CommandLine: appPath, executablePath: appPath, startTime: 100}
	noop := &stoppedHostFixtureController{}
	manager := &ProcessManager{
		controller:    noop,
		scanProcesses: func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{snap}, nil },
		verifyProcess: func(pid int) (processIdentity, error) {
			if pid == snap.PID {
				return processIdentity{path: appPath, start: 100}, nil
			}
			return processIdentity{}, fmt.Errorf("gone")
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	res, err := manager.ControlHostProcessContext(ctx, model.HostTypeApp, "terminate")
	if err == nil || res.Success {
		t.Fatalf("expected failure when target remains alive, got res=%+v err=%v", res, err)
	}
}

func TestGracefulTerminateCleansDetachedProcessGroupDescendant(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX process-group isolation test")
	}
	if mode := os.Getenv("ANTIGRAVITY_TREE_HELPER_MODE"); mode != "" {
		runProcessTreeTestHelper(mode)
		return
	}

	dir := t.TempDir()
	childPIDFile := filepath.Join(dir, "child.pid")
	parentCmd := exec.Command(os.Args[0], "-test.run=^TestGracefulTerminateCleansDetachedProcessGroupDescendant$")
	parentCmd.Env = append(os.Environ(),
		"ANTIGRAVITY_TREE_HELPER_MODE=parent",
		"ANTIGRAVITY_TREE_CHILD_PID_FILE="+childPIDFile,
	)
	if err := parentCmd.Start(); err != nil {
		t.Fatal(err)
	}
	doneWait := make(chan struct{})
	go func() {
		_ = parentCmd.Wait()
		close(doneWait)
	}()

	var childPID int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(childPIDFile); err == nil {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(string(raw))); convErr == nil && parsed > 0 {
				childPID = parsed
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if childPID <= 0 {
		_ = parentCmd.Process.Kill()
		t.Fatal("detached child helper did not report PID in time")
	}
	t.Cleanup(func() {
		if checkPidAlive(childPID) {
			if proc, err := os.FindProcess(childPID); err == nil {
				_ = proc.Kill()
			}
		}
		if checkPidAlive(parentCmd.Process.Pid) {
			_ = parentCmd.Process.Kill()
		}
	})

	// 等父进程就绪后再触发真实 GracefulTerminate：父进程收到 SIGTERM 立刻退出，
	// 但其子进程拥有独立 PGID 且忽略 SIGTERM，模拟 Antigravity Helper sidecar 逃逸场景。
	ctrl := NewProcessController()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := ctrl.GracefulTerminate(ctx, parentCmd.Process.Pid); err != nil {
		t.Fatalf("GracefulTerminate failed: %v", err)
	}
	<-doneWait
	if checkPidAlive(childPID) {
		t.Fatalf("detached child PID %d survived parent GracefulTerminate", childPID)
	}
}
