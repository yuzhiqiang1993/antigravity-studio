package cli

import (
	"encoding/json"
	"fmt"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) emit(env wire.Envelope) int {
	if c.jsonOutput {
		enc := json.NewEncoder(c.stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env); err != nil {
			fmt.Fprintln(c.stderr, "写入标准输出失败:", err)
			return 1
		}
		if env.OK {
			return 0
		}
		return 1
	}
	if !env.OK {
		if env.ErrorCode != "" {
			fmt.Fprintf(c.stderr, "错误 [%s]: %s\n", env.ErrorCode, env.Error)
		} else {
			fmt.Fprintf(c.stderr, "错误: %s\n", env.Error)
		}
		for _, a := range env.NextActions {
			fmt.Fprintf(c.stderr, "建议: %s\n", a)
		}
		return 1
	}
	if env.Data != nil {
		enc := json.NewEncoder(c.stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env.Data); err != nil {
			fmt.Fprintln(c.stderr, "写入标准输出失败:", err)
			return 1
		}
	}
	for _, w := range env.Warnings {
		fmt.Fprintf(c.stderr, "警告: %s\n", w)
	}
	for _, a := range env.NextActions {
		fmt.Fprintf(c.stderr, "下一步: %s\n", a)
	}
	return 0
}

func (c *cliContext) emitArgError(msg string) int {
	return c.emit(wire.Envelope{
		OK:        false,
		Error:     msg,
		ErrorCode: "INVALID_ARGUMENTS",
	})
}

func (c *cliContext) emitFlagError(err error) int {
	return c.emitArgError("参数解析失败: " + err.Error())
}
