package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// VerifyDownloadedArtifact revalidates manifest metadata and the on-disk digest.
func VerifyDownloadedArtifact(artifact model.DownloadedUpdateArtifact) error {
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
		publicKey := releaseSigningPublicKeyPEM
		if err := verifyManifestSignature(artifact.ManifestBytes, artifact.Signature, publicKey); err != nil {
			return err
		}
		if err := verifyArtifact(artifact.FilePath, *artifact.Manifest, filepath.Base(artifact.FilePath), false); err != nil {
			return err
		}
	}
	return nil
}

// LaunchInstaller opens the platform installer while the app stays alive.
func LaunchInstaller(path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		if err := os.Chmod(path, 0o755); err != nil {
			return fmt.Errorf("设置安装包执行权限失败: %w", err)
		}
		return exec.Command(path).Start()
	}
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
