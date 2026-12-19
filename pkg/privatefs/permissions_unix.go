//go:build !windows

// Package privatefs 将应用日志和更新临时文件限制为仅当前用户可访问。
package privatefs

import "os"

func RestrictDir(path string) error  { return os.Chmod(path, 0o700) }
func RestrictFile(path string) error { return os.Chmod(path, 0o600) }
