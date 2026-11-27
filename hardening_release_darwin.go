//go:build darwin && studio_release

package main

import (
	"strings"

	"github.com/ebitengine/purego"
)

const isStudioReleaseBuild = true

const darwinPTDenyAttach = 31

func init() {
	// 通过动态符号解析启用 XNU 内核级 PT_DENY_ATTACH，拒绝 lldb/dtrace/task_for_pid 动态附加转储内存，
	// 同时避免在 Mach-O 导入符号表中留下显式的 _ptrace 静态指纹。
	libPath := "/usr/lib/libSystem.B.dylib"
	symName := strings.TrimPrefix("darwin_sym_ptrace", "darwin_sym_")
	lib, err := purego.Dlopen(libPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	if _, err := purego.Dlsym(lib, symName); err != nil {
		return
	}
	var denyAttach func(request int32, pid int32, addr uintptr, data int32) int32
	purego.RegisterLibFunc(&denyAttach, lib, symName)
	denyAttach(darwinPTDenyAttach, 0, 0, 0)
}
