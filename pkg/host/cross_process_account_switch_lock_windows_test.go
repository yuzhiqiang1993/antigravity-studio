//go:build windows

package host

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestCrossProcessAccountSwitchLockWindowsProcessQuery(t *testing.T) {
	for _, tc := range []struct {
		name    string
		openErr error
		result  uint32
		waitErr error
		want    accountSwitchProcessState
	}{
		{"alive", nil, uint32(windows.WAIT_TIMEOUT), nil, accountSwitchProcessAlive},
		{"exited", nil, windows.WAIT_OBJECT_0, nil, accountSwitchProcessExited},
		{"missing", windows.ERROR_INVALID_PARAMETER, 0, nil, accountSwitchProcessExited},
		{"denied", windows.ERROR_ACCESS_DENIED, 0, nil, accountSwitchProcessUnknown},
		{"open-failure", windows.ERROR_NOT_ENOUGH_MEMORY, 0, nil, accountSwitchProcessUnknown},
		{"wait-failure", nil, windows.WAIT_FAILED, windows.ERROR_INVALID_HANDLE, accountSwitchProcessUnknown},
		{"unexpected-wait", nil, windows.WAIT_ABANDONED, nil, accountSwitchProcessUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opened, waited, closed := 0, 0, 0
			got := queryAccountSwitchWindowsProcess(42,
				func(access uint32, inherit bool, pid uint32) (windows.Handle, error) {
					opened++
					if access != windows.SYNCHRONIZE || inherit || pid != 42 {
						t.Fatalf("unexpected OpenProcess arguments: %d %v %d", access, inherit, pid)
					}
					if tc.openErr != nil {
						return 0, tc.openErr
					}
					return 7, nil
				},
				func(handle windows.Handle, timeout uint32) (uint32, error) {
					waited++
					if handle != 7 || timeout != 0 {
						t.Fatalf("unexpected wait arguments: %v %v", handle, timeout)
					}
					return tc.result, tc.waitErr
				},
				func(handle windows.Handle) error {
					closed++
					if handle != 7 {
						t.Fatalf("closed wrong handle: %v", handle)
					}
					return nil
				})
			wantHandles := 1
			if tc.openErr != nil {
				wantHandles = 0
			}
			if got != tc.want || opened != 1 || waited != wantHandles || closed != wantHandles {
				t.Fatalf("state=%v want=%v opened=%d waited=%d closed=%d", got, tc.want, opened, waited, closed)
			}
		})
	}
}
