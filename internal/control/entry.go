package control

import (
	"io"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/cli"
)

// 保留桌面程序使用的控制入口。独立 studioctl 可直接使用轻量客户端。
func MaybeRunCLI(args []string) (bool, int) {
	return cli.MaybeRunCLI(args)
}

func RunCLI(args []string, stdout, stderr io.Writer, stdin io.Reader, opts ...cli.ClientOption) int {
	return cli.RunCLI(args, stdout, stderr, stdin, opts...)
}

func WithStatePath(path string) cli.ClientOption {
	return cli.WithStatePath(path)
}

func WithAutoStart(enabled bool) cli.ClientOption {
	return cli.WithAutoStart(enabled)
}
