//go:build !windows

package host

import (
	"fmt"
	"syscall"
	"testing"
)

func TestCrossProcessAccountSwitchLockSignalStatus(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want accountSwitchProcessState
	}{
		{nil, accountSwitchProcessAlive},
		{syscall.EPERM, accountSwitchProcessAlive},
		{fmt.Errorf("wrapped: %w", syscall.ESRCH), accountSwitchProcessExited},
		{syscall.EINVAL, accountSwitchProcessUnknown},
	} {
		if got := accountSwitchSignalStatus(tc.err); got != tc.want {
			t.Errorf("error=%v: state=%v want=%v", tc.err, got, tc.want)
		}
	}
}
