//go:build !darwin && !windows

package account

func NewSystemCredentialStore() SystemCredentialStore { return &NoOpCredentialStore{} }
