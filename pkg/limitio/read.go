// Package limitio 为限长响应和本地文件区分完整数据、超限和底层 I/O 错误。
package limitio

import "io"

// Read 额外读取一个字节以区分正好满额与超限。返回值保留读到的所有字节，
// 方便流式调用方把前缀完整放回；解析前必须同时检查 exceeded 和 err。
func Read(r io.Reader, limit int64) (data []byte, exceeded bool, err error) {
	data, err = io.ReadAll(io.LimitReader(r, limit+1))
	return data, int64(len(data)) > limit, err
}
