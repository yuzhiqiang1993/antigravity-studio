package accounts

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type vaultProxyCandidates struct {
	*vaultView
	id               string
	rows             *ui.Signal[[]model.BrowserCustomProxy]
	selected         *ui.Signal[string]
	loaded           *ui.Signal[bool]
	mode, host, port *ui.Signal[string]
	protocol         *ui.Signal[model.OutboundProxyProtocol]
	choose           func(model.LocalProxyHint)
}

func (b *vaultView) proxyCandidates(id string, mode, host, port *ui.Signal[string], protocol *ui.Signal[model.OutboundProxyProtocol], choose func(model.LocalProxyHint)) {
	if id == "" {
		return
	}
	c := &vaultProxyCandidates{b, id, ui.NewSignalFunc([]model.BrowserCustomProxy(nil), slices.Equal[[]model.BrowserCustomProxy]), ui.NewSignal(""), ui.NewSignal(false), mode, host, port, protocol, choose}
	scope := b.Child()
	var rows []model.BrowserCustomProxy
	scope.Load("vault-candidates", func() error {
		var err error
		rows, err = b.book.ProxyCandidates(id)
		return err
	}, func(err error) {
		if err == nil {
			c.rows.Set(rows)
			c.loaded.Set(true)
		} else {
			b.issue.Set(b.T("vaultStorageError"))
		}
	})
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(b.T("vaultProxyCandidates")).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(line, s.Gap(6)).Children(func() {
			c.picker()
			btnStyle := s.Of(s.Width(32), s.Height(32), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)),
				s.Background(s.Palette.Surface), s.TextColor(s.Palette.TextMuted),
				s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.38)), s.TextColor(s.Palette.Accent)))
			kit.IconButton("plus", b.T("vaultProxyCandidateAdd"), c.add).Style(btnStyle).Disabled(func() bool {
				return b.busy.Get() || !c.loaded.Get() || mode.Get() != model.BrowserProxyModeCustom || len(c.rows.Get()) >= 64
			})
			kit.IconButton("minus", b.T("vaultProxyCandidateRemove"), c.remove).Style(btnStyle).Disabled(func() bool { return b.busy.Get() || !c.loaded.Get() || c.index() < 0 })
		})
		ui.Text(b.T("vaultProxyCandidateHint")).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
	})
}

func (c *vaultProxyCandidates) picker() {
	ui.Dynamic(func() {
		rows := c.rows.Get()
		private := c.mask.Get()
		keys := []string{""}
		labels := map[string]string{"": c.T("vaultProxyCandidates")}
		for i, p := range rows {
			key := strconv.Itoa(i)
			keys = append(keys, key)
			labels[key] = proxyCandidateLabel(p, i, private)
		}
		kit.DialogSelect(c.selected, keys, func(key string) string { return labels[key] }).Label(c.T("vaultProxyCandidates")).Style(stretch).Disabled(func() bool { return c.busy.Get() || !c.loaded.Get() }).OnChange(func() {
			if i := ui.Untrack(c.index); i >= 0 {
				p := c.rows.Peek()[i]
				c.choose(model.LocalProxyHint{Protocol: p.Protocol, Host: p.Host, Port: p.Port})
			}
		})
	})
}

func proxyCandidateLabel(p model.BrowserCustomProxy, index int, private bool) string {
	protocol := strings.ToUpper(p.Protocol)
	if private {
		return fmt.Sprintf("%s #%d", protocol, index+1)
	}
	return protocol + " · " + net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

func (c *vaultProxyCandidates) index() int {
	index, err := strconv.Atoi(c.selected.Get())
	if err != nil || index < 0 || index >= len(c.rows.Get()) {
		return -1
	}
	return index
}

func (c *vaultProxyCandidates) add() {
	port, err := strconv.Atoi(strings.TrimSpace(c.port.Peek()))
	if err != nil || !model.ValidTCPPort(port) {
		c.issue.Set(c.T("accountsProxyPortInvalid"))
		return
	}
	proxy, err := model.NormalizeBrowserCustomProxy(&model.BrowserCustomProxy{Protocol: c.protocol.Peek(), Host: c.host.Peek(), Port: port})
	if err != nil {
		c.issue.Set(c.T("accountsProxyHostInvalid"))
		return
	}
	rows := slices.Clone(c.rows.Peek())
	if slices.Contains(rows, *proxy) {
		return
	}
	c.save(append(rows, *proxy))
}

func (c *vaultProxyCandidates) remove() {
	if index := ui.Untrack(c.index); index >= 0 {
		c.save(slices.Delete(slices.Clone(c.rows.Peek()), index, index+1))
	}
}

func (c *vaultProxyCandidates) save(rows []model.BrowserCustomProxy) {
	var entries []service.PasswordEntry
	var saved []model.BrowserCustomProxy
	c.run(func() error {
		if err := c.book.SetProxyCandidates(c.id, rows); err != nil {
			return err
		}
		var err error
		saved, err = c.book.ProxyCandidates(c.id)
		if err != nil {
			return err
		}
		entries, err = c.book.List()
		return err
	}, func() {
		c.rows.Set(saved)
		c.entries.Set(entries)
		c.selected.Set("")
		c.eraseCopy()
		c.Toast(c.T("settingsConfigSaved"))
	})
}
