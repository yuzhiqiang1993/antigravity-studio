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
		want ProcessState
	}{
		{nil, ProcessStateAlive},
		{syscall.EPERM, ProcessStateAlive},
		{fmt.Errorf("wrapped: %w", syscall.ESRCH), ProcessStateExited},
		{syscall.EINVAL, ProcessStateUnknown},
	} {
		if got := inspectSignalStatus(tc.err); got != tc.want {
			t.Errorf("error=%v: state=%v want=%v", tc.err, got, tc.want)
		}
	}
}
