//go:build !darwin && !windows

package host

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type NoOpCredentialStore struct{}

var DefaultSystemCredentialStore SystemCredentialStore = &NoOpCredentialStore{}

func (s *NoOpCredentialStore) Capture(ctx context.Context) (*SystemCredentialSnapshot, error) {
	return &SystemCredentialSnapshot{Backend: "none", Existed: false}, nil
}

func (s *NoOpCredentialStore) Inject(ctx context.Context, account model.AccountInfo) error {
	return nil
}

func (s *NoOpCredentialStore) Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error {
	return nil
}
