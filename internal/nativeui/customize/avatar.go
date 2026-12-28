package customize

import (
	"bytes"
	"image"
	_ "image/gif"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const maxCachedAvatars = 128

func validGitHubHandle(raw string) bool {
	if len(raw) == 0 || len(raw) > 39 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || (c == '-' && i > 0 && i < len(raw)-1)
		if !ok {
			return false
		}
	}
	return true
}

func authorGitHubHandle(handle, authorURL, avatarURL string) string {
	if clean := strings.TrimPrefix(strings.TrimSpace(handle), "@"); validGitHubHandle(clean) {
		return strings.ToLower(clean)
	}
	for _, raw := range []string{authorURL, avatarURL} {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if host != "github.com" && host != "www.github.com" && host != "avatars.githubusercontent.com" {
			continue
		}
		seg := strings.Split(strings.Trim(u.Path, "/"), "/")[0]
		if host == "avatars.githubusercontent.com" && strings.EqualFold(seg, "u") {
			continue
		}
		if validGitHubHandle(seg) {
			return strings.ToLower(seg)
		}
	}
	return ""
}

func cardGitHubHandle(c card) string {
	if c.remote != nil {
		if h := authorGitHubHandle(c.remote.AuthorGitHub, c.remote.AuthorURL, c.remote.AuthorAvatar); h != "" {
			return h
		}
	}
	return authorGitHubHandle("", c.AuthorURL, "")
}

func decodeAuthorAvatar(data string) *ui.Bitmap {
	mime, raw := imageData(data)
	if len(raw) == 0 || len(raw) > 256<<10 {
		return nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil
	}
	switch format {
	case "png", "jpeg", "webp", "gif":
		if mime != "" && mime != "image/"+format {
			return nil
		}
	default:
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(raw, 96)
	if err != nil {
		return nil
	}
	return bm
}

func (g *gallery) authorAvatar(handle string) *ui.Signal[ui.ImageSource] {
	if handle == "" || g.Svc == nil || g.Private {
		return nil
	}
	if pic := g.avatars[handle]; pic != nil {
		return pic
	}
	if len(g.avatars) >= maxCachedAvatars {
		return nil
	}
	pic := ui.NewSignal[ui.ImageSource](nil)
	g.avatars[handle] = pic
	svc, ctx := g.Svc, g.Ctx
	var bm *ui.Bitmap
	g.Load("theme-avatar/"+handle, func() error {
		data, err := svc.CommunityAuthorAvatar(ctx, handle)
		if err != nil {
			return err
		}
		bm = decodeAuthorAvatar(data)
		return nil
	}, func(err error) {
		if err == nil && bm != nil {
			pic.Set(bm)
		}
	})
	return pic
}

func (g *gallery) authorBadge(name, handle string, size float32) {
	letter := "?"
	for _, r := range name {
		letter = strings.ToUpper(string(r))
		break
	}
	pic := g.authorAvatar(handle)
	ui.Box().Style(
		s.Width(size), s.Height(size), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(size/2), s.Overflow(s.Clip),
		s.Background(s.Palette.Accent.Alpha(.13)), s.TextColor(s.Palette.Accent),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)),
	).Children(func() {
		ui.Text(letter).Style(s.FontSize(max(9, size*.5)), s.FontWeight(s.Bold))
		if pic != nil {
			ui.Show(func() bool { return pic.Get() != nil }, func() {
				ui.Image(pic).Fit(ui.Cover).Style(layer, s.Radius(size/2), s.Enter(s.Opacity(0)),
					ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}}))
			})
		}
	})
}
