package announcements

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

const maxImageBytes = 4 << 20

// 外部配图仅在用户点击后请求。校验拨号时得到的实际地址，不跟随重定向，
// 不携带应用凭据、不加载 SVG 或网页，解码前限制压缩体积与像素总数。
var (
	errMedia      = errors.New("invalid announcement image")
	sharedAddress = netip.MustParsePrefix("100.64.0.0/10")
)

func publicImageIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddress.Contains(ip)
}

func imageClient() *http.Client {
	dialer := net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		peer, err := netip.ParseAddrPort(address)
		if err != nil || !publicImageIP(peer.Addr()) {
			return errMedia
		}
		return nil
	}}
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext,
			DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func decodeImage(data []byte) (*ui.Bitmap, error) {
	if len(data) > maxImageBytes {
		return nil, errMedia
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 8<<20 {
		return nil, errMedia
	}
	switch format {
	case "png", "jpeg", "gif", "webp":
		return ui.DecodeBitmapScaled(data, 1280)
	default:
		return nil, errMedia
	}
}

func previewable(target *url.URL) bool {
	if target.Scheme != "https" || target.Port() != "" && target.Port() != "443" || target.User != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(target.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicImageIP(ip)
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local")
}

func readImage(ctx context.Context, target *url.URL) (*ui.Bitmap, error) {
	if !previewable(target) {
		return nil, errMedia
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, errMedia
	}
	res, err := imageClient().Do(req)
	if err != nil {
		return nil, errMedia
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > maxImageBytes {
		return nil, errMedia
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err != nil || ctx.Err() != nil {
		return nil, errMedia
	}
	return decodeImage(data)
}

func gallery(p *kit.Page, urls []string, title string, cover bool) {
	var links []*url.URL
	for _, raw := range urls {
		if u := externalURL(raw); u != nil {
			links = append(links, u)
			if len(links) == 4 {
				break
			}
		}
	}
	if len(links) == 0 {
		return
	}
	preview := ui.NewSignal[*ui.Bitmap](nil)
	ui.Box().Unselectable().Style(s.Columns(s.Repeat(min(2, len(links)), s.Fr(1))), s.Gap(10)).Children(func() {
		for i, target := range links {
			caption := p.T("announcementOpenAction") + " · " + target.Host
			if len(links) > 1 {
				caption += "  " + strconv.Itoa(i+1) + "/" + strconv.Itoa(len(links))
			}
			if previewable(target) {
				thumbnail(p, target, caption, i, len(links) == 1, cover, preview)
			} else {
				webLink(p, caption, target)
			}
		}
	})
	ui.DialogFor(preview, func(picture *ui.Bitmap, panel ui.Element) {
		closeDialog := func() { preview.Set(nil) }
		kit.StyleDialogPanel(panel, title, 860, .88).Style(s.Width(s.Percent(85)), s.Height(s.Percent(85)))
		kit.DialogHeader(kit.DialogSpec{Title: title, Icon: "image", CloseLabel: p.T("commonClose"), OnClose: closeDialog})
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, 24, 22, 24)).Children(func() {
			ui.Image(picture).Fit(ui.Contain).Label(title).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

func thumbnail(p *kit.Page, target *url.URL, caption string, index int, single, cover bool, preview *ui.Signal[*ui.Bitmap]) {
	ctx, cancel := context.WithCancel(p.Ctx)
	ui.OnCleanup(cancel)
	loading, failed := ui.NewSignal(false), ui.NewSignal(false)
	picture := ui.NewSignal[*ui.Bitmap](nil)
	load := func() {
		var bitmap *ui.Bitmap
		loading.Set(true)
		p.Load("announcements.image."+strconv.Itoa(index), func() error {
			var err error
			bitmap, err = readImage(ctx, target)
			return err
		}, func(err error) {
			if ctx.Err() == nil {
				loading.Set(false)
				failed.Set(err != nil)
				picture.Set(bitmap)
			}
		})
	}
	ui.Column().Style(s.MinWidth(0), s.Gap(8)).Children(func() {
		ui.Dynamic(func() {
			switch bitmap := picture.Get(); {
			case bitmap != nil:
				box := ui.ButtonBase().Label(caption).Style(s.Width(s.Fill), s.Radius(12), s.Overflow(s.Clip),
					s.Background(lowSurface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)),
					s.Cursor(s.CursorPointer), s.Hover(s.Opacity(.9)), s.Pressed(s.Opacity(.8)), fade150)
				if single {
					w, h := bitmap.Size()
					box.Style(s.AspectRatio(float32(w)/float32(h)), s.MaxHeight(256))
					if cover {
						box.Style(s.MaxHeight(208), s.BorderColor(s.Palette.Border.Alpha(.5)))
					}
				} else {
					box.Style(s.Height(160))
				}
				box.OnClick(func() { preview.Set(bitmap) }).Children(func() {
					ui.Image(bitmap).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			case loading.Get():
				kit.Spinner().Label(p.T("commonLoading")).Style(s.AlignSelf(s.Center))
			case failed.Get():
				kit.Muted(p.T("commonFetchFailed"))
				ui.Button(p.T("commonRetry")).OnClick(load)
				webLink(p, p.T("accountsAnomalyOpenUrl"), target)
			default:
				ui.ButtonBase().Label(caption).Tooltip(caption).Style(toolbarButton, s.Radius(12), s.MinWidth(0),
					s.Padding(0, 12), s.Gap(6), s.Background(lowSurface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55))).
					OnClick(load).Children(func() {
					kit.Icon("image", 15)
					ui.Text(caption).Style(s.SingleLine(true))
				})
			}
		})
	})
}
