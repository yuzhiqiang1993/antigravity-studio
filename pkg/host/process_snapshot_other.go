//go:build !darwin

package host

import "errors"

func darwinProcessTable() (map[int]processIdentity, error) { return nil, errors.New("unavailable") }
func darwinProcessIdentity(int) (processIdentity, error) {
	return processIdentity{}, errors.New("unavailable")
}
