package browser

import (
	"context"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/cdpws"
)

type localCDPWSConn = cdpws.Conn

var browserCDPLimits = cdpws.Limits{
	Connect: 4 * time.Second, Upgrade: 6 * time.Second, Close: 120 * time.Millisecond,
	BufferSize: 32 << 10, MessageBytes: 16 << 20,
}

func dialLocalCDPWebSocket(ctx context.Context, rawURL string) (*localCDPWSConn, error) {
	return cdpws.Dial(ctx, rawURL, browserCDPLimits)
}
