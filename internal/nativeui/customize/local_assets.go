package customize

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 本地包的编辑 RPC 只复制原目录，旧版响应不带精灵。仅补齐预览，写入仍交给服务。
func localPet(svc *service.StudioService, pack *model.EditableThemePack) {
	if pack.Directory == "" || pack.Manifest.ComposerPet != nil {
		return
	}
	info, err := os.Lstat(pack.Directory)
	if err != nil || !info.IsDir() {
		return
	}
	root, err := os.OpenRoot(pack.Directory)
	if err != nil {
		return
	}
	defer root.Close()
	raw := readAsset(root, "plugin.json", 64<<10)
	var manifest struct {
		Pet *model.ThemeComposerPet `json:"composerPet"`
	}
	if json.Unmarshal(raw, &manifest) != nil || manifest.Pet == nil {
		return
	}
	if report := svc.ValidateThemePath(pack.Directory); !report.Valid {
		pack.Warnings = append(pack.Warnings, report.Errors...)
		return
	}
	pet := manifest.Pet
	urls := map[string]string{}
	add := func(src string) {
		src = strings.ReplaceAll(strings.TrimSpace(src), "\\", "/")
		if !strings.HasPrefix(src, "assets/") || !fs.ValidPath(src) || urls[src] != "" {
			return
		}
		ext := strings.ToLower(filepath.Ext(src))
		if ext != ".png" && ext != ".webp" {
			return
		}
		data := readAsset(root, filepath.FromSlash(src), maxPetSpriteBytes)
		if len(data) > 0 {
			urls[src] = "data:image/" + ext[1:] + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}
	add(pet.Sprite)
	add(pet.SpriteLight)
	add(pet.SpriteDark)
	for _, stage := range pet.Stages {
		add(stage.Sprite)
		add(stage.SpriteLight)
		add(stage.SpriteDark)
	}
	pack.Manifest.ComposerPet = pet
	pack.PetSpriteURLs = urls
}

func readAsset(root *os.Root, name string, limit int64) []byte {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	file, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

// 只清理会话内生成且已不再引用的图片。原包附带的多语壁纸、进阶精灵不能丢弃。
func (d *draft) trimUnusedImages() {
	if len(d.InlineWallpapers) == 0 {
		return
	}
	keep := map[string]bool{}
	for _, v := range d.Variants {
		for _, slot := range slots {
			if wp := *wallSlot(&v.Wallpapers, slot); wp != nil {
				keep[wp.Src] = true
			}
		}
	}
	for _, entry := range d.Manifest.I18n {
		for _, overrides := range entry.Wallpapers {
			for _, src := range overrides {
				keep[src] = true
			}
		}
	}
	if pet := d.Manifest.ComposerPet; pet != nil {
		keep[pet.Sprite] = true
		keep[pet.SpriteLight] = true
		keep[pet.SpriteDark] = true
		for _, stage := range pet.Stages {
			keep[stage.Sprite] = true
			keep[stage.SpriteLight] = true
			keep[stage.SpriteDark] = true
		}
	}
	clean := make(map[string]string, len(d.InlineWallpapers))
	for src, value := range d.InlineWallpapers {
		if keep[src] || !strings.HasPrefix(src, "assets/studio-") {
			clean[src] = value
		}
	}
	d.InlineWallpapers = clean
}
