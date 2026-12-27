package kit

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type ClipboardWriter interface {
	Write(transfer.Data, ...mygo.ClipboardOptions) error
	Flush() error
}

// macOS 默认延迟提供内容。切换应用前把文本和附加格式一起交给系统，
// 避免粘贴依赖 Studio 继续处理事件。其他平台保留原生的所有权机制。
func WriteClipboardData(w ClipboardWriter, data transfer.Data, opts ...mygo.ClipboardOptions) error {
	if err := w.Write(data, opts...); err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		return w.Flush()
	}
	return nil
}

func WriteClipboardThen(c *ui.Context, text string, done func(error)) {
	if runtime.GOOS != "darwin" || !mygo.App.IsReady() {
		c.WriteClipboardThen(text, done)
		return
	}
	err := WriteClipboardData(mygo.Clipboard, transfer.TextData(text))
	c.Post(func() { done(err) })
}
