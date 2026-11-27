//go:build linux && studio_release

package main

import "golang.org/x/sys/unix"

const isStudioReleaseBuild = true

func init() {
	// 禁止非特权进程通过 ptrace / /proc/<pid>/mem 读取进程内存及生成 core dump。
	_ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
}
