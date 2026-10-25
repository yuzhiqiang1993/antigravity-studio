package host

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func cloneCredential(s *SystemCredentialSnapshot) *SystemCredentialSnapshot {
	copy := *s
	copy.OriginalBytes = bytes.Clone(s.OriginalBytes)
	metadata := *s.Windows
	metadata.Attributes = append([]windowsCredentialAttribute(nil), s.Windows.Attributes...)
	for i := range metadata.Attributes {
		metadata.Attributes[i].Value = bytes.Clone(metadata.Attributes[i].Value)
	}
	copy.Windows = &metadata
	return &copy
}

func TestWindowsCredentialTargetRollback(t *testing.T) {
	for _, name := range []string{"absent", "empty blob", "populated"} {
		t.Run(name, func(t *testing.T) {
			legacy := &SystemCredentialSnapshot{Backend: "windows", Existed: true, OriginalBytes: []byte("legacy-secret"),
				Windows: &windowsCredentialMetadata{TargetName: CredentialService, UserName: "legacy-user", Persist: 3}}
			entries := map[string]*SystemCredentialSnapshot{CredentialService: cloneCredential(legacy)}
			var original *SystemCredentialSnapshot
			if name != "absent" {
				original = &SystemCredentialSnapshot{Backend: "windows", Existed: true,
					Windows: &windowsCredentialMetadata{TargetName: CredentialTarget, UserName: "original-user", Persist: 1,
						Flags: 2, Comment: "comment", TargetAlias: "alias", Attributes: []windowsCredentialAttribute{{Keyword: "key", Value: []byte("value")}}}}
				if name == "populated" {
					original.OriginalBytes = []byte("original-secret")
				}
				entries[CredentialTarget] = cloneCredential(original)
			}
			var reads, deletes []string
			api := &WindowsCredentialStore{
				read: func(target string) (*SystemCredentialSnapshot, error) {
					reads = append(reads, target)
					if value := entries[target]; value != nil {
						return cloneCredential(value), nil
					}
					return nil, errWindowsCredentialNotFound
				},
				write: func(s *SystemCredentialSnapshot) error {
					entries[s.Windows.TargetName] = cloneCredential(s)
					return nil
				},
				delete: func(target string) error { deletes = append(deletes, target); delete(entries, target); return nil },
			}
			ctx := context.Background()
			snapshot, err := api.Capture(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer snapshot.Clear()
			if !reflect.DeepEqual(reads, []string{CredentialTarget}) {
				t.Fatalf("capture read unmodified targets: %v", reads)
			}
			if err := api.Inject(ctx, model.AccountInfo{}); err != nil {
				t.Fatal(err)
			}
			if err := api.Restore(ctx, snapshot); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(entries[CredentialTarget], original) {
				t.Fatal("canonical target was not restored exactly")
			}
			if !reflect.DeepEqual(entries[CredentialService], legacy) {
				t.Fatal("unmodified legacy target changed")
			}
			if name != "absent" && len(deletes) != 0 {
				t.Fatal("existing credentials must be restored without deletion")
			}
			if name == "absent" {
				if !reflect.DeepEqual(deletes, []string{CredentialTarget}) {
					t.Fatalf("unexpected deletion: %v", deletes)
				}
				read, err := api.Read(ctx)
				if err != nil || !reflect.DeepEqual(read, legacy) {
					t.Fatal("legacy read compatibility lost")
				}
				if err := api.Restore(ctx, read); err == nil {
					t.Fatal("legacy read must not be accepted as an injection snapshot")
				}
			}
		})
	}
}

func TestWindowsCredentialReadAndRestoreErrors(t *testing.T) {
	denied := errors.New("access denied")
	api := &WindowsCredentialStore{read: func(target string) (*SystemCredentialSnapshot, error) { return nil, denied }}
	for _, read := range []func(context.Context) (*SystemCredentialSnapshot, error){api.Capture, api.Read} {
		if snapshot, err := read(context.Background()); !errors.Is(err, denied) || snapshot != nil {
			t.Fatal("read error treated as absent")
		}
	}
	api.delete = func(string) error { return denied }
	absent := &SystemCredentialSnapshot{Backend: "windows", Windows: &windowsCredentialMetadata{TargetName: CredentialTarget}}
	if err := api.Restore(context.Background(), absent); !errors.Is(err, denied) {
		t.Fatal("delete error hidden")
	}
	api.delete = func(string) error { return errWindowsCredentialNotFound }
	if err := api.Restore(context.Background(), absent); err != nil {
		t.Fatal(err)
	}
	if err := api.Restore(context.Background(), nil); err == nil {
		t.Fatal("nil snapshot accepted")
	}
}

func TestUnsupportedSystemCredentials(t *testing.T) {
	api := &NoOpCredentialStore{}
	_, captureErr := api.Capture(context.Background())
	for _, err := range []error{captureErr, api.Inject(context.Background(), model.AccountInfo{}), api.Restore(context.Background(), nil)} {
		if !errors.Is(err, ErrSystemCredentialUnsupported) {
			t.Fatalf("expected unsupported, got %v", err)
		}
	}
}
