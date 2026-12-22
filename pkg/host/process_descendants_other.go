//go:build !darwin && !windows

package host

import "context"

func snapshotDescendantTreePlatform(context.Context, int) ([]trackedDescendant, bool) {
	return nil, false
}

func verifyDescendantIdentityPlatform(d trackedDescendant) bool {
	return d.pid > 0 && checkPidAlive(d.pid)
}
