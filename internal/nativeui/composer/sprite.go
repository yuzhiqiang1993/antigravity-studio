package composer

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/base64"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 兼容早期 Studio 主题的内置精灵，源图与 pkg/host/hud/assets/octopus.png 一致。
//
//go:embed octopus.png
var octopus []byte

type sprite struct {
	data                                           string
	builtin, dark, dual, right, stationary, smooth bool
	size, offset, rows                             int
	pace, stride                                   float64
}

func spriteFor(pet *model.ActiveComposerPet, slot *model.ActiveComposerPetSlot, dark bool, stage int) sprite {
	base := sprite{
		data: cmp.Or(slot.SpriteDataURL, pet.SharedSprite), builtin: slot.Builtin, dark: dark,
		dual: slot.DualSheet || slot.Builtin, right: slot.Facing == "right", smooth: slot.Rendering == "auto",
		stationary: slices.Contains(slot.StationaryPoses, "walk"), size: cmp.Or(slot.DisplaySize, 44), offset: slot.GroundOffsetY,
		rows: cmp.Or(slot.RowsPerMode, 4), pace: 1.1, stride: 1.3,
	}
	if slot.PaceMode == "steady" {
		base.pace, base.stride = .65, 1.85
	}
	if slot.NormalSpeed > 0 {
		base.pace = max(.25, min(1.5, slot.NormalSpeed))
	}
	if stage < 1 || stage > len(slot.Stages) {
		return base
	}
	v := slot.Stages[stage-1]
	if data := cmp.Or(v.SpriteDataURL, pet.SharedStageSprites[v.ID]); data != "" {
		base.data, base.builtin, base.dual, base.rows = data, false, v.DualSheet, cmp.Or(v.RowsPerMode, 4)
	}
	base.size, base.offset = cmp.Or(v.DisplaySize, base.size), v.GroundOffsetY
	if v.Facing != "" {
		base.right = v.Facing == "right"
	}
	if v.Rendering != "" {
		base.smooth = v.Rendering == "auto"
	}
	if v.StationaryPoses != nil {
		base.stationary = slices.Contains(*v.StationaryPoses, "walk")
	}
	return base
}

func (v sprite) bitmap() (*ui.Bitmap, error) {
	invalid := errors.New("composerPet")
	data := octopus
	if !v.builtin {
		const maxBytes = 512 * 1024
		prefix, payload, ok := strings.Cut(v.data, ",")
		if !ok || (prefix != "data:image/png;base64" && prefix != "data:image/webp;base64") || len(payload) > base64.StdEncoding.EncodedLen(maxBytes)+4 {
			return nil, invalid
		}
		var err error
		data, err = base64.StdEncoding.DecodeString(payload)
		if err != nil || len(data) > maxBytes {
			return nil, invalid
		}
	}
	info, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rows := v.rows
	if v.dual {
		rows *= 2
	}
	if (v.rows != 4 && v.rows != 5) || info.Width < 128 || info.Width > 1024 || info.Height > 1024 || info.Width%8 != 0 || info.Height != rows*(info.Width/8) {
		return nil, invalid
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, err
	}
	if !v.smooth {
		bitmap.Pixelated()
	}
	return bitmap, nil
}

func (c *controller) spritePreview(pet *model.ActiveComposerPet, slot *model.ActiveComposerPetSlot, dark bool, d petDraft) {
	stage := d.stage
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.DynamicOn(stage.Get, func(index int) {
			v := spriteFor(pet, slot, dark, index)
			bitmap := ui.NewSignal[*ui.Bitmap](nil)
			failed := ui.NewSignal(false)
			var picture *ui.Bitmap
			c.Load("composer.sprite", func() error {
				var err error
				picture, err = v.bitmap()
				return err
			}, func(err error) {
				failed.Set(err != nil)
				bitmap.Set(picture)
			})
			ui.Dynamic(func() {
				if pic := bitmap.Get(); pic != nil {
					v.paint(pic, d)
					return
				}
				broken := failed.Get()
				ui.Column().Style(stageSurface, s.Justify(s.Center), s.Align(s.Center)).Children(func() {
					if broken {
						message := c.T("themeImgDecodeFailed")
						if strings.HasPrefix(v.data, "data:image/webp;") {
							message = "WebP · " + message
						}
						ui.Text(message).Style(s.FontSize(12))
					} else {
						kit.Spinner().Label(c.T("commonLoading"))
					}
				})
			})
		})
		if len(slot.Stages) > 0 {
			labels := []string{c.T("composerHudPetStage1Label"), c.T("composerHudPetStage2Label"), c.T("composerHudPetStage3Label")}
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				for i, label := range labels[:min(3, len(slot.Stages)+1)] {
					ui.ButtonBase().Label(label).Checked(func() bool { return stage.Get() == i }).Style(compact, s.Background(white.Alpha(.08)), s.TextColor(s.Hex("#e0f2fecc")), s.Height(24), s.Radius(7), s.FontSize(12), s.FontWeight(s.Medium),
						s.Hover(s.Background(white.Alpha(.15)), s.TextColor(white)), s.Checked(s.Background(s.Hex("#e0f2fe")), s.TextColor(s.Hex("#0b355b")), s.FontWeight(s.Semibold), fineShadow)).OnClick(func() { stage.Set(i) }).Children(func() { ui.Text(label) })
				}
			})
		}
	})
}

var stageSurface = s.Of(s.Width(s.Fill), s.Height(86), s.Radius(12), s.BorderWidth(1),
	s.BorderColor(s.LightDark(s.Hex("#bae6fd33"), s.Hex("#7dd3fc33"))), s.Background(s.LightDark(s.Hex("#ffffff14"), s.Hex("#02061759"))))

// 位移按可行走宽度计算，帧序按独立的八步时钟推进。慢帧只限制位移，避免精灵跨越舞台。
func (v sprite) paint(pic *ui.Bitmap, d petDraft) {
	width, _ := pic.Size()
	cell, row := float32(width/8), 1
	if v.dark && v.dual {
		row += v.rows
	}
	var start, last time.Time
	var x, dir, prevPx float64
	box := ui.Box().Style(stageSurface)
	playing := kit.WatchMotion(box)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		px := max(24, min(82, math.Round(float64(v.size)*d.size.Peek()/100)))
		pos, flip, frame := max(12, math.Round((float64(r.W)-2-px)/2)), false, 0
		if p.ReduceMotion() {
			start, last = time.Time{}, time.Time{}
		} else if playing() {
			now := p.Now()
			if start.IsZero() {
				start = now
			}
			speed := d.speed.Peek() / 100
			stride := math.Round(v.stride/max(.5, speed)*100) / 100
			frame = int(now.Sub(start).Seconds()*8/stride) % 8
			if v.stationary {
				step := time.Duration(float64(time.Second) * stride / 8)
				p.RepaintAfter(step - now.Sub(start)%step)
			} else {
				p.AnimationFrame()
				if last.IsZero() || px != prevPx {
					x, dir, last, prevPx = 22, 1, now, px
				}
				limit := max(24, float64(r.W)-2-px-20)
				x += dir * (limit / 10.4) * v.pace * speed * max(0, min(.05, now.Sub(last).Seconds()))
				last = now
				if x >= limit {
					x, dir = limit, -1
				} else if x <= 14 {
					x, dir = 14, 1
				}
				pos, flip = math.Round(x*10)/10, (dir > 0) != v.right
			}
		}
		src := ui.Rect{X: float32(frame) * cell, Y: float32(row) * cell, W: cell, H: cell}
		dst := ui.Rect{X: r.X + 1 + float32(pos), Y: r.Y + r.H - 11 - float32(px) + float32(px)*float32(v.offset)/100, W: float32(px), H: float32(px)}
		p.Clip(r, 12, func() {
			p.ImageRegion(pic, src, dst, ui.ImageOptions{FlipX: flip})
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 12, W: r.W - 2, H: 11}, s.Hex("#bae6fd26"), 0)
			p.Line(r.X+1, r.Y+r.H-12, r.X+r.W-1, r.Y+r.H-12, 1, s.Hex("#bae6fd4d"))
		})
	})
	ui.Effect(func() { d.size.Get(); d.speed.Get(); box.Repaint() })
}
