// 从仓库根目录执行 go run ./scripts/native [-platform linux/amd64]。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func main() {
	platform := flag.String("platform", runtime.GOOS+"/"+runtime.GOARCH, "桌面目标平台，多个目标用逗号分隔")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("请用 -platform 指定目标平台")
	}
	for target := range strings.SplitSeq(*platform, ",") {
		switch target {
		case "darwin/amd64", "darwin/arm64", "darwin/universal", "linux/amd64", "linux/arm64", "linux/loong64", "windows/amd64", "windows/arm64":
		default:
			log.Fatalf("不支持的桌面平台 %q", target)
		}
	}
	if err := build(*platform); err != nil {
		log.Fatal(err)
	}
}

func build(platform string) error {
	if err := os.MkdirAll("bin", 0755); err != nil {
		return err
	}
	if info, err := os.Lstat("bin"); err != nil || !info.IsDir() {
		return fmt.Errorf("bin 必须是本地目录，不能是符号链接")
	}
	out, err := os.MkdirTemp("bin", "native-")
	if err != nil {
		return err
	}
	defer os.Remove(out) // 只清理未产出任何文件的空目录。
	src := filepath.Join(out, ".src")
	defer os.RemoveAll(src)
	if err := stage(src); err != nil {
		return err
	}

	// CLI 使用副本中的 MyGo 版本，额外的打包依赖只写入副本的 go.mod 和 go.sum。
	cmd := exec.Command("go", "run", "-mod=mod", "github.com/egoist/mygo/cmd/mygo", "build",
		"-platform", platform, "-version", model.AppVersion, "-o", "..")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=-tags=mygo_nowebview")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	fmt.Println("原生版输出目录", out)
	return nil
}

// MyGo 构建时会清理主包的 Windows 资源。只隔离主包和模块文件，
// 业务包使用相对链接，未启用符号链接的 Windows 环境回退到复制。
func stage(src string) error {
	if err := os.Mkdir(src, 0700); err != nil {
		return err
	}
	for _, dir := range []string{"internal", "pkg"} {
		target, err := filepath.Rel(src, dir)
		if err != nil {
			return err
		}
		dest := filepath.Join(src, dir)
		if err := os.Symlink(target, dest); err != nil {
			if err := os.CopyFS(dest, os.DirFS(dir)); err != nil {
				return err
			}
		}
	}
	if err := os.CopyFS(filepath.Join(src, "assets"), os.DirFS("assets")); err != nil {
		return err
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		return err
	}
	files = append(files, "go.mod", "go.sum", "scripts/native/mygo.json", "build/appicon.png", "build/AppIcon.icns", "build/installer.nsh")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(src, filepath.Base(name)), data, 0644); err != nil {
			return err
		}
	}
	return nil
}
