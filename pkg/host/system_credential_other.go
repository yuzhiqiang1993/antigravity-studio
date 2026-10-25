//go:build !darwin && !windows

package host

var DefaultSystemCredentialStore SystemCredentialStore = &NoOpCredentialStore{}
