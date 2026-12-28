//go:build !darwin

package syncvault

import "os"

// ReadLocalFile 读取本地或云盘同步目录中的文件内容。
func ReadLocalFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
