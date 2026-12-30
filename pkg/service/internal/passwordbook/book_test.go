package passwordbook

import (
	"bytes"
	"encoding/json"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	master   = "fixture-only-master-0541"
	secret   = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	password = "  fixture-pass-#7451  "
)

func TestLocalBookLifecycle(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	b := New(paths)
	if b.Unlock(t.Context(), master, false) != ErrStorage || b.Unlock(t.Context(), "", true) != ErrMaster {
		t.Fatal("must explicitly create a book with a master password")
	}
	if err := b.Unlock(t.Context(), master, true); err != nil {
		t.Fatal(err)
	}
	e, err := b.Save(Entry{Email: "fixture@example.test"}, password, "", false)
	if err != nil || e.ID == "" || e.HasTOTP {
		t.Fatal("independent entry", err)
	}
	if _, err := b.Save(Entry{Email: "FIXTURE@example.test"}, "other", "", false); err != ErrEmail {
		t.Fatal("duplicate")
	}
	if code, _, err := b.Code(e.ID, time.Now()); code != "" || err != ErrSeed {
		t.Fatal("missing seed")
	}
	e.AccountID = "synthetic-account"
	e.Profile = model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "synthetic-profile"}
	e, err = b.Save(e, "", "otpauth://totp/Example?secret="+secret+"&algorithm=SHA1&digits=6&period=30", false)
	if err != nil || !e.HasTOTP {
		t.Fatal("failed to update", err)
	}
	if _, err := b.Save(Entry{Email: "another@example.test", Profile: e.Profile}, "new", "", false); err != ErrProfile {
		t.Fatal("conflicting profile")
	}
	raw, err := os.ReadFile(paths.PasswordBookFile())
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(paths.PasswordBookFile()); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("permissions")
	}
	for _, marker := range []string{master, e.Email, e.AccountID, e.Profile.ProfileID, password, secret} {
		if bytes.Contains(raw, []byte(marker)) {
			t.Fatal("plaintext in file")
		}
	}
	b.Lock()
	if _, err := b.List(); err != ErrLocked {
		t.Fatal("list after lock")
	}
	if p, err := b.Password(e.ID); p != "" || err != ErrLocked {
		t.Fatal("read after lock")
	}
	if c, _, err := b.Code(e.ID, time.Now()); c != "" || err != ErrLocked {
		t.Fatal("code after lock")
	}
	if _, err := b.Save(e, "new", "", false); err != ErrLocked || b.Delete(e.ID) != ErrLocked {
		t.Fatal("write after lock")
	}
	b = New(paths)
	defer b.Lock()
	if b.Unlock(t.Context(), master, true) != ErrStorage || b.Unlock(t.Context(), "wrong long master", false) != ErrUnlock {
		t.Fatal("wrong master or overwrite")
	}
	if err := b.Unlock(t.Context(), master, false); err != nil {
		t.Fatal(err)
	}
	rows, err := b.List()
	if err != nil || len(rows) != 1 || rows[0] != e {
		t.Fatal("restart")
	}
	meta, _ := json.Marshal(rows)
	if bytes.Contains(meta, []byte(password)) || bytes.Contains(meta, []byte(secret)) {
		t.Fatal("secret in list")
	}
	if p, err := b.Password(e.ID); err != nil || p != password {
		t.Fatal("password changed")
	}
	// RFC 6238 Appendix B SHA-1 向量取末六位，并验证相邻窗口与前导零。
	for _, tc := range []struct {
		sec  int64
		code string
		left int
	}{
		{29, "755224", 1}, {30, "287082", 30}, {59, "287082", 1}, {60, "359152", 30}, {1111111109, "081804", 1}, {1234567890, "005924", 30},
	} {
		c, left, err := b.Code(e.ID, time.Unix(tc.sec, 0))
		if err != nil || c != tc.code || left != tc.left {
			t.Errorf("wrong code at %d", tc.sec)
		}
	}
	e.AccountID = ""
	e.Profile = model.BrowserLaunchTarget{}
	e, err = b.Save(e, "updated", "", true)
	if err != nil || e.HasTOTP {
		t.Fatal("remove seed", err)
	}
	if _, err := b.SaveEntry(e, "", "", true, false); err != ErrPassword {
		t.Fatal("clearing the last remaining field must fail")
	}
	e.Phone = "555-0100"
	e, err = b.SaveEntry(e, "", "", true, false)
	if err != nil || e.HasPassword {
		t.Fatal("remove password", err)
	}
	if p, err := b.Password(e.ID); p != "" || err != ErrPassword {
		t.Fatal("removed password still readable")
	}
	if err := b.Delete(e.ID); err != nil {
		t.Fatal(err)
	}
	if rows, err := b.List(); err != nil || len(rows) != 0 {
		t.Fatal("delete")
	}
}

func TestRejectUnsafeInputAndChangedStorage(t *testing.T) {
	b := New(store.NewAppDataPaths(t.TempDir()))
	if err := b.Unlock(t.Context(), master, true); err != nil {
		t.Fatal(err)
	}
	defer b.Lock()
	e := Entry{Email: "only@example.test"}
	for _, seed := range []string{"  ", "bad%", "https://example.test/" + secret, "otpauth://hotp/a?secret=" + secret, "otpauth://totp/a?secret=" + secret + "&digits=8", "otpauth://totp/a?secret=" + secret + "&period=60", "otpauth://totp/a?secret=" + secret + "&algorithm=SHA256", "otpauth://totp/a?secret=" + secret + "&secret=" + secret} {
		if _, err := b.Save(e, password, seed, false); err != ErrSeed {
			t.Fatal("accepted invalid seed or leaked parse error")
		}
	}
	e, err := b.Save(e, password, "gezd gnbv gy3t qojq gezd gnbv gy3t qojq", false)
	if err != nil {
		t.Fatal(err)
	}
	p := model.BrowserCustomProxy{Protocol: "http", Host: "127.0.0.1", Port: 8888}
	if err := b.SetProxyCandidates(e.ID, []model.BrowserCustomProxy{p, p}); err != nil {
		t.Fatal(err)
	}
	if rows, err := b.ProxyCandidates(e.ID); err != nil || len(rows) != 1 || rows[0] != p {
		t.Fatal("duplicate proxy candidates")
	}
	p.Host = "name:pass@example.test"
	if err := b.SetProxyCandidates(e.ID, []model.BrowserCustomProxy{p}); err != ErrProfile {
		t.Fatal("invalid proxy accepted")
	}
	bad := bytes.Clone(b.data)
	bad[len(bad)-1] ^= 1
	if err := os.WriteFile(b.path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.Delete(e.ID); err != ErrStorage {
		t.Fatal("overwrote changed file")
	}
	if p, err := b.Password(e.ID); err != nil || p != password {
		t.Fatal("failed write changed memory")
	}
	if b.Unlock(t.Context(), master, false) != ErrUnlock {
		t.Fatal("tampering not detected")
	}
	if _, err := b.List(); err != ErrLocked {
		t.Fatal("failed unlock left open")
	}
	if err := os.Remove(b.path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(b.path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := b.Unlock(t.Context(), master, true); err != ErrStorage {
		t.Fatal("unavailable file was replaced")
	}
}
