//go:build darwin

package host

func trackerProcessIdentity(pid int) (processIdentity, error) { return darwinProcessIdentity(pid) }
