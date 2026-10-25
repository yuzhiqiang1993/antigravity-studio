package host

import (
	"bytes"
	"context"
	"debug/macho"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// Structural Mach-O fixtures only: no executable code, never launched.
func shimOriginalMachOFixture(t *testing.T, cpu macho.Cpu, typ macho.Type) []byte {
	t.Helper()
	var data bytes.Buffer
	header := macho.FileHeader{Magic: macho.Magic64, Cpu: cpu, Type: typ}
	if err := binary.Write(&data, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	data.Write(make([]byte, 4)) // Reserved word in a 64-bit header.
	return data.Bytes()
}

func shimOriginalFatMachOFixture(t *testing.T) []byte {
	t.Helper()
	arm := shimOriginalMachOFixture(t, macho.CpuArm64, macho.TypeExec)
	x86 := shimOriginalMachOFixture(t, macho.CpuAmd64, macho.TypeExec)
	var data bytes.Buffer
	for _, record := range []any{
		[2]uint32{macho.MagicFat, 2},
		[5]uint32{uint32(macho.CpuArm64), 0, 48, uint32(len(arm)), 0},
		[5]uint32{uint32(macho.CpuAmd64), 0, uint32(48 + len(arm)), uint32(len(x86)), 0},
	} {
		if err := binary.Write(&data, binary.BigEndian, record); err != nil {
			t.Fatal(err)
		}
	}
	data.Write(arm)
	data.Write(x86)
	return data.Bytes()
}

func TestHostShimLegacyMacFailureKeepsReceipts(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS migration entry point")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, "Antigravity.app")
	gui := filepath.Join(root, "Contents", "MacOS", "Antigravity")
	pathFixture(t, gui, shimOriginalMachOFixture(t, macho.CpuArm64, macho.TypeExec), 0700)
	bin, _ := appLanguageServerPaths(root, "darwin")
	wrapper := []byte("#!/bin/bash\n" + ShimMarkerTag + "\nexec language_server.original\n")
	pathFixture(t, bin, wrapper, 0700)
	ownership := NewHostOwnershipStore(filepath.Join(home, "receipts"))
	previous := GetDefaultOwnershipStore()
	SetDefaultOwnershipStoreForTest(ownership)
	t.Cleanup(func() { SetDefaultOwnershipStoreForTest(previous) })
	fakeOwnershipEnvironment(t, "", false)
	if err := ownership.EnableLaunchIntegration(model.HostTypeApp, 8321); err != nil {
		t.Fatal(err)
	}
	before := readOwnershipTestFile(t, ownership.launchFile)
	manager := NewHostManager()
	manager.SetCustomPaths(map[string]string{model.HostTypeApp: root})
	manager.scanProcessesHook = func(context.Context) ([]ProcessSnapshot, error) { return []ProcessSnapshot{}, nil }
	for _, operation := range []func(context.Context, model.HostType, int) error{
		manager.InjectProxyContext,
		func(ctx context.Context, host model.HostType, _ int) error {
			return manager.RestoreProxyContext(ctx, host)
		},
	} {
		// 缺少备份须在真实退出扫描和收据变更之前拒绝。
		if err := operation(context.Background(), model.HostTypeApp, 8322); err == nil {
			t.Fatal("missing backup allowed migration to proceed")
		}
		if readOwnershipTestFile(t, ownership.launchFile) != before {
			t.Fatal("failed migration changed ownership receipt")
		}
		if data, err := os.ReadFile(bin); err != nil || !bytes.Equal(data, wrapper) {
			t.Fatalf("failed migration removed wrapper evidence: %v", err)
		}
	}
}

func TestHostShimLegacyMacSafety(t *testing.T) {
	thin := shimOriginalMachOFixture(t, macho.CpuArm64, macho.TypeExec)
	for _, scenario := range []string{
		"restore", "universal", "missing backup", "invalid backup", "PE backup", "dylib backup",
		"backup is shim", "unknown binary", "marker substring", "not script", "nonexecutable backup",
		"running", "scan failure", "cancelled", "cancelled by exit check", "recovery path occupied",
		"missing shim", "changed shim", "changed backup",
	} {
		t.Run(scenario, func(t *testing.T) {
			if scenario == "nonexecutable backup" && runtime.GOOS == "windows" {
				t.Skip("Windows fixtures do not carry POSIX executable permissions")
			}
			root := t.TempDir()
			bin, backup := appLanguageServerPaths(root, "darwin")
			wrapper := []byte("#!/bin/bash\n" + ShimMarkerTag + "\nexec language_server.original\n")
			if scenario == "unknown binary" {
				wrapper = []byte("unknown user binary")
			} else if scenario == "marker substring" {
				wrapper = []byte("#!/bin/bash\necho '" + ShimMarkerTag + "'\n")
			} else if scenario == "not script" {
				wrapper = []byte(ShimMarkerTag + "\n")
			}
			if scenario != "missing shim" {
				pathFixture(t, bin, wrapper, 0700)
			}
			original := thin
			mode := os.FileMode(0700)
			switch scenario {
			case "universal":
				original = shimOriginalFatMachOFixture(t)
			case "invalid backup":
				original = []byte("invalid Mach-O")
			case "PE backup":
				original = shimOriginalPEFixture(t)
			case "dylib backup":
				original = shimOriginalMachOFixture(t, macho.CpuArm64, macho.TypeDylib)
			case "backup is shim":
				original = wrapper
			case "nonexecutable backup":
				mode = 0600
			}
			if scenario != "missing backup" {
				pathFixture(t, backup, original, mode)
			}
			if scenario == "recovery path occupied" {
				pathFixture(t, bin+".studio-shim-recovery", []byte("prior evidence"), 0600)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "cancelled" {
				cancel()
			}
			called := false
			stopErr := errors.New("fake App must be stopped")
			err := restoreLegacyShim(ctx, root, "darwin", func(context.Context) error {
				called = true
				switch scenario {
				case "running", "scan failure":
					return stopErr
				case "cancelled by exit check":
					cancel()
				case "changed shim":
					wrapper = []byte("updater replaced executable")
					pathFixture(t, bin, wrapper, 0700)
				case "changed backup":
					original = []byte("updater replaced backup")
					pathFixture(t, backup, original, 0700)
				}
				return nil
			})
			if scenario == "restore" || scenario == "universal" {
				data, readErr := os.ReadFile(bin)
				if err != nil || readErr != nil || !called || !bytes.Equal(data, original) {
					t.Fatalf("restore failed: %v read=%v called=%v", err, readErr, called)
				}
				for _, path := range []string{backup, bin + ".studio-shim-recovery"} {
					if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("residue not removed: %s: %v", path, err)
					}
				}
				if err := restoreLegacyShim(ctx, root, "darwin", func(context.Context) error {
					t.Fatal("already restored executable must not trigger process discovery")
					return nil
				}); err != nil {
					t.Fatalf("not idempotent: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("unsafe migration succeeded")
			}
			if (scenario == "running" || scenario == "scan failure") && !errors.Is(err, stopErr) {
				t.Fatalf("exit-check error lost: %v", err)
			}
			if (scenario == "cancelled" || scenario == "cancelled by exit check") && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
			data, readErr := os.ReadFile(bin)
			if scenario == "missing shim" {
				if !errors.Is(readErr, os.ErrNotExist) {
					t.Fatalf("missing shim was changed: %v", readErr)
				}
			} else if readErr != nil || !bytes.Equal(data, wrapper) {
				t.Fatalf("wrapper evidence lost: %v", readErr)
			}
			data, readErr = os.ReadFile(backup)
			if scenario == "missing backup" {
				if !errors.Is(readErr, os.ErrNotExist) {
					t.Fatalf("unexpected backup: %v", readErr)
				}
			} else if readErr != nil || !bytes.Equal(data, original) {
				t.Fatalf("backup evidence lost: %v", readErr)
			}
		})
	}
}

func TestHostShimLegacyExitCheck(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			root := t.TempDir()
			bin, original := appLanguageServerPaths(root, goos)
			installation := hostInstallation{Root: root, Executable: filepath.Join(root, "Antigravity.exe")}
			for _, target := range []string{bin, original, installation.Executable} {
				err := ensureLegacyAppStopped(context.Background(), installation, root, goos, func(context.Context) ([]ProcessSnapshot, error) {
					return []ProcessSnapshot{{PID: 123, CommandLine: "\"" + target + "\" --fixture"}}, nil
				})
				if err == nil {
					t.Fatalf("running migration target accepted: %s", target)
				}
			}
			if err := ensureLegacyAppStopped(context.Background(), installation, root, goos, func(context.Context) ([]ProcessSnapshot, error) {
				return []ProcessSnapshot{{PID: 456, CommandLine: "fixture-tool --workspace \"" + original + "\""}}, nil
			}); err != nil {
				t.Fatalf("argument was mistaken for a process entry: %v", err)
			}
			scanErr := errors.New("fake process discovery error")
			if err := ensureLegacyAppStopped(context.Background(), installation, root, goos, func(context.Context) ([]ProcessSnapshot, error) {
				return nil, scanErr
			}); !errors.Is(err, scanErr) {
				t.Fatalf("discovery error lost: %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			if err := ensureLegacyAppStopped(ctx, installation, root, goos, func(context.Context) ([]ProcessSnapshot, error) {
				cancel()
				return nil, nil
			}); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelled discovery accepted: %v", err)
			}
		})
	}
}

func TestHostShimLegacyRejectsNonRegularFiles(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		for _, target := range []string{"shim", "backup"} {
			for _, kind := range []string{"directory", "symlink"} {
				t.Run(goos+"/"+target+"/"+kind, func(t *testing.T) {
					root := t.TempDir()
					bin, backup := appLanguageServerPaths(root, goos)
					wrapper := []byte("#!/bin/bash\n" + ShimMarkerTag + "\n")
					original := shimOriginalMachOFixture(t, macho.CpuArm64, macho.TypeExec)
					if goos == "windows" {
						wrapper = []byte(legacyWindowsShimMarker)
						original = shimOriginalPEFixture(t)
					}
					pathFixture(t, bin, wrapper, 0700)
					pathFixture(t, backup, original, 0700)
					path := bin
					if target == "backup" {
						path = backup
					}
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
					if kind == "directory" {
						if err := os.Mkdir(path, 0700); err != nil {
							t.Fatal(err)
						}
					} else {
						linkTarget := filepath.Join(root, "user-file")
						pathFixture(t, linkTarget, original, 0700)
						if err := os.Symlink(linkTarget, path); err != nil {
							if runtime.GOOS == "windows" {
								t.Skipf("fixture symlinks unavailable: %v", err)
							}
							t.Fatal(err)
						}
					}
					if err := restoreLegacyShim(context.Background(), root, goos, func(context.Context) error {
						t.Fatal("non-regular file must be rejected before process discovery")
						return nil
					}); err == nil {
						t.Fatal("non-regular file accepted")
					}
					fi, err := os.Lstat(path)
					if err != nil || (kind == "directory" && !fi.IsDir()) || (kind == "symlink" && fi.Mode()&os.ModeSymlink == 0) {
						t.Fatalf("non-regular file evidence lost: %v", err)
					}
				})
			}
		}
	}
}

func TestHostShimLegacyExplicitOnly(t *testing.T) {
	manager := &AppHostShimManager{}
	if err := manager.InstallLanguageServerShim(8321); err == nil {
		t.Fatal("retired shim installation must fail without probing or migrating")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := manager.RestoreLegacyShimContext(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled API must return before discovery: %v", err)
	}
}
