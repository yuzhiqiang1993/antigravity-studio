package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// VerifyDownloadedArtifact revalidates manifest metadata and the on-disk digest.
func VerifyDownloadedArtifact(artifact model.DownloadedUpdateArtifact) error {
	return verifyDownloadedArtifact(artifact, releaseSigningPublicKeyPEM)
}

func verifyDownloadedArtifact(artifact model.DownloadedUpdateArtifact, publicKey string) error {
	if artifact.FilePath == "" {
		return errors.New("更新包路径为空")
	}
	info, err := os.Stat(artifact.FilePath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	digest, err := fileSHA256(artifact.FilePath)
	if err != nil {
		return err
	}
	if artifact.DownloadSHA != "" && !equalFold(digest, artifact.DownloadSHA) {
		return errors.New("更新包内容已发生变化")
	}
	if artifact.Manifest != nil {
		if len(artifact.ManifestBytes) == 0 || len(artifact.Signature) == 0 {
			return errors.New("更新签名材料不完整")
		}
		if err := verifyManifestSignature(artifact.ManifestBytes, artifact.Signature, publicKey); err != nil {
			return err
		}
		manifest, err := model.DecodeUpdateManifest(artifact.ManifestBytes)
		if err != nil || manifest != *artifact.Manifest {
			return errors.New("更新清单与已签名内容不一致")
		}
		if err := verifyArtifact(artifact.FilePath, manifest, manifest.AssetName, false); err != nil {
			return err
		}
	}
	return nil
}

// LaunchInstaller requests opening an installer, not successful installation.
// Linux archives, debs and AppImages are never executed here.
func LaunchInstaller(path string) error {
	return launchInstaller(path, runtime.GOOS, runtime.GOARCH, func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		if runtime.GOOS == "darwin" {
			// Wait for the opener, not the application, so open failures reach the UI.
			return cmd.Run()
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		// Windows Setup must outlive this app; release its handle without waiting.
		return cmd.Process.Release()
	})
}

func launchInstaller(path, goos, goarch string, start func(string, ...string) error) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	if !canLaunchInstaller(goos, goarch, filepath.Base(path)) {
		return fmt.Errorf("更新包 %s 不支持自动安装，请手动安装", filepath.Base(path))
	}
	if goos == "darwin" {
		return start("open", path)
	}
	// Execute the Setup binary directly: cmd /c start would reinterpret path data.
	return start(path)
}

var installerNamePattern = regexp.MustCompile(`^Antigravity Studio (?:Setup )?(` + releaseVersionExpression + `)(?: (amd64|arm64))?\.(?:dmg|exe)$`)
var publishedInstallerNamePattern = regexp.MustCompile(`^Antigravity-Studio-(` + releaseVersionExpression + `)-(?:macos|windows)-(?:arm64|x64)\.(?:dmg|exe)$`)

func canLaunchInstaller(goos, goarch, name string) bool {
	if goos != "darwin" && goos != "windows" {
		return false
	}
	match := installerNamePattern.FindStringSubmatch(name)
	if match == nil {
		match = publishedInstallerNamePattern.FindStringSubmatch(name)
	}
	if match == nil {
		return false
	}
	for _, candidate := range platformAssetNames(match[1], goos, goarch) {
		if candidate == name {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'F' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'F' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
