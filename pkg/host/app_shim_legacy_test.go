package host

import (
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A structurally valid PE fixture, never executable code and never launched.
func shimOriginalPEFixture(t *testing.T) []byte {
	t.Helper()
	dos := make([]byte, 64)
	copy(dos, "MZ")
	binary.LittleEndian.PutUint32(dos[60:], 64)
	var data bytes.Buffer
	data.Write(dos)
	data.WriteString("PE\x00\x00")
	optional := pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}
	header := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, SizeOfOptionalHeader: uint16(binary.Size(optional)), Characteristics: pe.IMAGE_FILE_EXECUTABLE_IMAGE}
	if err := binary.Write(&data, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&data, binary.LittleEndian, optional); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestHostShimLegacySafety(t *testing.T) {
	original := shimOriginalPEFixture(t)
	for _, scenario := range []string{"restore", "utf16 marker", "missing backup", "invalid backup", "backup is shim", "unknown binary", "running", "scan failure", "unknown cmd", "recovery path occupied", "cancelled", "cancelled by exit check"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			bin, backup := appLanguageServerPaths(root, "windows")
			wrapper := []byte("MZ fixture " + legacyWindowsShimMarker)
			if scenario == "utf16 marker" {
				wrapper = []byte("MZ fixture ")
				for _, c := range legacyWindowsShimMarker {
					wrapper = append(wrapper, byte(c), 0)
				}
			}
			if scenario == "unknown binary" {
				wrapper = []byte("unknown user binary")
			}
			pathFixture(t, bin, wrapper, 0600)
			backupData := original
			if scenario == "invalid backup" {
				backupData = []byte("not a PE")
			}
			if scenario == "backup is shim" {
				backupData = wrapper
			}
			if scenario != "missing backup" {
				pathFixture(t, backup, backupData, 0600)
			}
			if scenario == "unknown cmd" {
				pathFixture(t, filepath.Join(filepath.Dir(bin), "language_server.cmd"), []byte("user cmd"), 0600)
			}
			if scenario == "recovery path occupied" {
				pathFixture(t, bin+".studio-shim-recovery", []byte("user data"), 0600)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "cancelled" {
				cancel()
			}
			called := false
			err := restoreLegacyShim(ctx, root, "windows", func(context.Context) error {
				called = true
				if scenario == "cancelled by exit check" {
					cancel()
				}
				if scenario == "running" || scenario == "scan failure" {
					return errors.New("fixture must not restore")
				}
				return nil
			})
			if strings.HasPrefix(scenario, "cancelled") && !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			restored := scenario == "restore" || scenario == "utf16 marker"
			data, readErr := os.ReadFile(bin)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if restored {
				if err != nil || !called || !bytes.Equal(data, original) {
					t.Fatalf("restore failed: %v called=%v", err, called)
				}
				if _, err := os.Stat(backup); !os.IsNotExist(err) {
					t.Fatalf("backup not moved: %v", err)
				}
			} else {
				if err == nil || !bytes.Equal(data, wrapper) {
					t.Fatalf("unsafe restore: %v", err)
				}
				if scenario != "missing backup" {
					data, readErr := os.ReadFile(backup)
					if readErr != nil || !bytes.Equal(data, backupData) {
						t.Fatalf("backup damaged: %v", readErr)
					}
				}
			}
		})
	}
}
