package cdp

import (
	"context"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/cdpws"
)

type cdpWSConn = cdpws.Conn

var hostCDPLimits = cdpws.Limits{
	Connect: 5 * time.Second, Upgrade: 10 * time.Second, Close: 150 * time.Millisecond,
	BufferSize: 64 << 10, MessageBytes: 32 << 20,
}

func dialCDPWebSocket(ctx context.Context, rawURL string) (*cdpWSConn, error) {
	return cdpws.Dial(ctx, rawURL, hostCDPLimits)
}
