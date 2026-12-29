// Package limitio 为限长响应和本地文件区分完整数据、超限和底层 I/O 错误。
package limitio

import (
	"fmt"
	"io"
	"os"
)

// Read 额外读取一个字节以区分正好满额与超限。返回值保留读到的所有字节，
// 方便流式调用方把前缀完整放回；解析前必须同时检查 exceeded 和 err。
func Read(r io.Reader, limit int64) (data []byte, exceeded bool, err error) {
	data, err = io.ReadAll(io.LimitReader(r, limit+1))
	return data, int64(len(data)) > limit, err
}

// ReadFile 以单句柄打开常规文件并按字节上限读取，避免 Stat -> os.ReadFile 的 TOCTOU 与大文件无限分配。
func ReadFile(path string, limit int64) (data []byte, exceeded bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() > limit {
		return nil, true, nil
	}
	return Read(f, limit)
}
