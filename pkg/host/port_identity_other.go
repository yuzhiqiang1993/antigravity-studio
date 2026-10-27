//go:build !darwin && !linux && !windows

package host

import "errors"

func trackerProcessIdentity(int) (processIdentity, error) {
	return processIdentity{}, errors.New("process identity unavailable")
}
