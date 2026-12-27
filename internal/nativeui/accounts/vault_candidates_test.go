package accounts

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestVaultProxyCandidates(t *testing.T) {
	for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "ANTIGRAVITY_APP_DATA_DIR", "ANTIGRAVITY_STUDIO_CONFIG_PATH"} {
		t.Setenv(key, t.TempDir())
	}
	tt, b := vaultFixture(t)
	if err := b.book.OpenLocal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	e, err := b.book.Save(service.PasswordEntry{Email: vaultTestAccount, AccountID: "a"}, "fixture-password", "", false)
	if err != nil {
		t.Fatal(err)
	}
	first := model.BrowserCustomProxy{Protocol: "http", Host: "127.0.0.1", Port: 7890}
	second := model.BrowserCustomProxy{Protocol: "socks5", Host: "198.51.100.17", Port: 1080}
	if err := b.book.SetProxyCandidates(e.ID, []model.BrowserCustomProxy{first, second}); err != nil {
		t.Fatal(err)
	}
	cfg, accounts := b.Svc.GetConfig(), b.Svc.GetAccounts()
	var mode, host, port, protocol *ui.Signal[string]
	b.openDialog(sheetOptions{title: b.T("vaultBrowserProxy"), width: 480}, func(d *sheet) {
		mode, host, port, protocol = ui.NewSignal("custom"), ui.NewSignal(first.Host), ui.NewSignal("7890"), ui.NewSignal("http")
		b.proxyCandidates(e.ID, mode, host, port, protocol, func(p model.LocalProxyHint) {
			mode.Set("custom")
			host.Set(p.Host)
			port.Set("1080")
			protocol.Set(p.Protocol)
		})
		b.proxyFields(host, port, protocol)
	})
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		vaultWait(t, tt, b)
	}
	for end := time.Now().Add(3 * time.Second); ; {
		tt.Frame()
		if err := tt.Click(b.T("vaultProxyCandidates")); err == nil && tt.HasText(proxyCandidateLabel(second, 1, false)) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("candidate picker did not load")
		}
		time.Sleep(5 * time.Millisecond)
	}
	click(proxyCandidateLabel(second, 1, false))
	if host.Peek() != second.Host || protocol.Peek() != second.Protocol {
		t.Fatal("selection did not fill the form")
	}
	assertProxyVisible := func(want bool) {
		t.Helper()
		visible := false
		for _, node := range tt.AccessAll() {
			if raw := node.Name + node.Value + node.Description; strings.Contains(raw, first.Host) || strings.Contains(raw, second.Host) {
				visible = true
			}
		}
		if visible != want {
			t.Fatalf("proxy visibility = %t, want %t", visible, want)
		}
	}
	b.mask.Set(true)
	tt.Advance(300 * time.Millisecond)
	assertProxyVisible(false)
	b.mask.Set(false)
	tt.SetWindowActive(false)
	tt.Advance(300 * time.Millisecond)
	assertProxyVisible(true)
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	tt.SetWindowActive(true)
	tt.Advance(300 * time.Millisecond)
	assertProxyVisible(true)
	click(b.T("vaultProxyCandidateRemove"))
	rows, err := b.book.ProxyCandidates(e.ID)
	if err != nil || !slices.Equal(rows, []model.BrowserCustomProxy{first}) {
		t.Fatal("candidate removal was not persisted")
	}
	click(b.T("vaultProxyCandidateAdd"))
	rows, err = b.book.ProxyCandidates(e.ID)
	if err != nil || !slices.Equal(rows, []model.BrowserCustomProxy{first, second}) {
		t.Fatal("candidate addition was not persisted")
	}
	if !reflect.DeepEqual(cfg, b.Svc.GetConfig()) || !reflect.DeepEqual(accounts, b.Svc.GetAccounts()) {
		t.Fatal("candidate changes affected browser or gateway configuration")
	}
	if un, writes := tt.Untracked(), tt.OwnedWrites(); len(un)+len(writes) > 0 {
		t.Fatal(un, writes)
	}
}
