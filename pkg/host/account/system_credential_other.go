//go:build !darwin && !windows

package account

var DefaultSystemCredentialStore SystemCredentialStore = &NoOpCredentialStore{}
