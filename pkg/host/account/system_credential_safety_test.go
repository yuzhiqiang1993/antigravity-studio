package account

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

func TestSwitchInvalidatesInFlightCredentialRead(t *testing.T) {
	credentialSandbox(t)
	var credentials *SystemCredentials
	reads := 0
	backend := &WindowsCredentialStore{read: func(target string) (*SystemCredentialSnapshot, error) {
		reads++
		email := "new@example.com"
		if reads == 1 {
			email = "old@example.com"
			credentials.invalidateEmail()
		}
		return &SystemCredentialSnapshot{Backend: "windows", Existed: true,
			OriginalBytes: []byte(`{"id_token_email":"` + email + `"}`), Windows: &windowsCredentialMetadata{TargetName: target}}, nil
	}}
	credentials = NewSystemCredentials(backend)
	for _, want := range []string{"", "new@example.com", "new@example.com"} {
		if got := credentials.readCachedSystemCredentialEmail(t.Context()); got != want {
			t.Fatalf("系统凭据读取结果 %q，期望 %q", got, want)
		}
	}
	if reads != 2 {
		t.Fatal("新的系统凭据未被缓存")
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

func TestWindowsCredentialBlobSizeLimit(t *testing.T) {
	var written []byte
	api := &WindowsCredentialStore{
		write: func(s *SystemCredentialSnapshot) error {
			written = bytes.Clone(s.OriginalBytes)
			return nil
		},
	}

	// 含超长 id_token 时自动剥离 id_token，确保不超过 Windows 2560 字节上限。
	longID := strings.Repeat("i", 2400)
	acc := model.AccountInfo{
		Tokens: model.OAuthTokens{
			AccessToken:     "ya29." + strings.Repeat("a", 240),
			RefreshToken:    "1//" + strings.Repeat("r", 100),
			IDToken:         &longID,
			ExpiryTimestamp: 1800000000,
		},
	}
	if err := api.Inject(context.Background(), acc); err != nil {
		t.Fatalf("expected trimmed payload to succeed, got %v", err)
	}
	if len(written) == 0 || len(written) > windowsCredentialMaxBlobBytes || bytes.Contains(written, []byte("id_token")) {
		t.Fatalf("unexpected written blob len=%d contains_id=%v", len(written), bytes.Contains(written, []byte("id_token")))
	}

	// 即使无 id_token 仍超过 2560 字节时，必须在调用底层 CredWriteW 之前拒绝。
	written = nil
	oversized := model.AccountInfo{
		Tokens: model.OAuthTokens{
			AccessToken:  "ya29." + strings.Repeat("x", windowsCredentialMaxBlobBytes),
			RefreshToken: "1//r",
		},
	}
	if err := api.Inject(context.Background(), oversized); err == nil || written != nil {
		t.Fatalf("expected oversized credential rejection before write, err=%v written=%d", err, len(written))
	}
}
