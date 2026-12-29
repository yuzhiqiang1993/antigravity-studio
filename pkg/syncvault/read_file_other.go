//go:build !darwin

package syncvault

import (
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

// ReadLocalFile 读取本地或云盘同步目录中的文件内容，按 maxRemoteBody 限长防异常大文件 OOM。
func ReadLocalFile(path string) ([]byte, error) {
	data, exceeded, err := limitio.ReadFile(path, maxRemoteBody)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("本地同步文件超出大小上限 (%d MiB): %s", maxRemoteBody>>20, path)
	}
	return data, nil
}
