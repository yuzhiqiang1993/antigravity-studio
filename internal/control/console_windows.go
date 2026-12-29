//go:build windows

package control

import (
	"os"

	"golang.org/x/sys/windows"
)

// GUI 子命令可能在 Go 初始化标准流后才接入控制台。父进程已经提供的管道和文件必须保留。
func attachParentConsoleIfNeeded() {
	if validStream(os.Stdout) {
		return
	}
	const parent = ^uint32(0)
	attached, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(uintptr(parent))
	if attached == 0 {
		return
	}
	os.Stdin = attachedStream(os.Stdin, windows.STD_INPUT_HANDLE, "/dev/stdin")
	os.Stdout = attachedStream(os.Stdout, windows.STD_OUTPUT_HANDLE, "/dev/stdout")
	os.Stderr = attachedStream(os.Stderr, windows.STD_ERROR_HANDLE, "/dev/stderr")
}

func validStream(file *os.File) bool {
	_, err := windows.GetFileType(windows.Handle(file.Fd()))
	return err == nil
}

func attachedStream(current *os.File, id uint32, name string) *os.File {
	if validStream(current) {
		return current
	}
	handle, err := windows.GetStdHandle(id)
	if err != nil || handle == 0 {
		return current
	}
	return os.NewFile(uintptr(handle), name)
}
