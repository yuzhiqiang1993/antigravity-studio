package passwordbook

import (
	"bytes"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/zalando/go-keyring"
)

func TestOptionalAccessPassword(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	paths := store.NewAppDataPaths(t.TempDir())
	ctx := t.Context()
	b := New(paths)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(b.OpenLocal(ctx, true))
	if _, err := b.Save(Entry{Email: "empty@example.test"}, "", "", false); err != ErrPassword {
		t.Fatal("empty record accepted")
	}
	e, err := b.Save(Entry{Email: "tester@example.test", Phone: "+1 202-555-0157", RecoveryEmail: "backup@example.test", Note: "only in the book"}, "", "otpauth://totp/Example?secret="+secret, false)
	must(err)
	if e.HasPassword || !e.HasTOTP {
		t.Fatal("TOTP only")
	}
	other, err := b.Save(Entry{Email: "other@example.test", Phone: "123456"}, "", "", false)
	must(err)
	check := func() {
		t.Helper()
		rows, err := b.List()
		must(err)
		if len(rows) != 2 || rows[0] != e || rows[1] != other {
			t.Fatal("lost a field")
		}
		if code, _, err := b.Code(e.ID, time.Unix(59, 0)); err != nil || code != "287082" {
			t.Fatal("invalid TOTP after reopening")
		}
		raw, err := os.ReadFile(paths.PasswordBookFile())
		must(err)
		for _, value := range []string{e.Email, e.Phone, e.RecoveryEmail, e.Note, secret} {
			if bytes.Contains(raw, []byte(value)) {
				t.Fatal("unencrypted field")
			}
		}
	}
	b.Lock()
	b = New(paths)
	must(b.OpenLocal(ctx, false))
	check()
	must(b.ChangeProtection(ctx, "7"))
	b.Lock()
	if b.OpenLocal(ctx, false) != ErrMaster || b.Unlock(ctx, "8", false) != ErrUnlock || b.IsOpen() {
		t.Fatal("unguarded access")
	}
	must(b.Unlock(ctx, "7", false))
	check()
	must(b.ChangeProtection(ctx, "different"))
	b.Lock()
	if b.Unlock(ctx, "7", false) != ErrUnlock {
		t.Fatal("old password active")
	}
	must(b.Unlock(ctx, "different", false))
	keyring.MockInitWithError(errors.New("unavailable"))
	if err := b.ChangeProtection(ctx, ""); err != ErrKeyring {
		t.Fatal("plaintext fallback")
	}
	check()
	keyring.MockInit()
	must(b.ChangeProtection(ctx, ""))
	b.Lock()
	must(b.OpenLocal(ctx, false))
	check()
	b.Lock()
	keyring.MockInit()
	if b.OpenLocal(ctx, false) != ErrKeyring || b.IsOpen() {
		t.Fatal("missing key was replaced")
	}
}
