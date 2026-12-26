package browser

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	fpWSConnectTimeout = 4 * time.Second
	fpWSUpgradeTimeout = 6 * time.Second
	fpWSBufferSize     = 32 << 10
	fpWSGUID           = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	fpWSOpcodeCont     = 0x0
	fpWSOpcodeText     = 0x1
	fpWSOpcodeBinary   = 0x2
	fpWSOpcodeClose    = 0x8
	fpWSOpcodePing     = 0x9
	fpWSOpcodePong     = 0xA
	fpWSMaxMessageSize = 16 * 1024 * 1024
)

// localCDPWSConn 面向本机 Chrome CDP 的轻量 RFC 6455 客户端。
// 故意不附带 Origin 握手头，兼容 Chrome 111+ CDP 安全校验且无需 --remote-allow-origins=*。
type localCDPWSConn struct {
	conn      net.Conn
	br        *bufio.Reader
	writeMu   sync.Mutex
	closeOnce sync.Once
	closedCh  chan struct{}
}

func dialLocalCDPWebSocket(ctx context.Context, rawURL string) (*localCDPWSConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("parse CDP websocket URL: %w", err)
	}
	if parsed.Scheme != "ws" || !isLoopbackProxyHost(parsed.Hostname()) {
		return nil, fmt.Errorf("refusing non-loopback CDP websocket URL: %q", rawURL)
	}
	host := parsed.Host
	if !strings.Contains(host, ":") {
		host += ":80"
	}

	dialer := net.Dialer{Timeout: fpWSConnectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	stopWatch := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopWatch()

	_ = conn.SetDeadline(time.Now().Add(fpWSUpgradeTimeout))
	br, err := upgradeLocalCDPWS(conn, parsed)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if !stopWatch() {
		_ = conn.Close()
		return nil, ctx.Err()
	}
	_ = conn.SetDeadline(time.Time{})
	return &localCDPWSConn{conn: conn, br: br, closedCh: make(chan struct{})}, nil
}

func upgradeLocalCDPWS(conn net.Conn, parsed *url.URL) (*bufio.Reader, error) {
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, err
	}
	secKey := base64.StdEncoding.EncodeToString(keyBytes)
	reqURI := parsed.RequestURI()
	if reqURI == "" {
		reqURI = "/"
	}
	req := fmt.Sprintf(
		"GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		reqURI, parsed.Host, secKey,
	)
	if _, err := io.WriteString(conn, req); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(conn, fpWSBufferSize)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet, URL: parsed})
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return nil, fmt.Errorf("CDP websocket upgrade rejected: HTTP %d", resp.StatusCode)
	}
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
		return nil, errors.New("CDP websocket upgrade missing Upgrade header")
	}
	h := sha1.New()
	_, _ = io.WriteString(h, secKey+fpWSGUID)
	expectedAccept := base64.StdEncoding.EncodeToString(h.Sum(nil))
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != expectedAccept {
		return nil, errors.New("CDP websocket accept verification failed")
	}
	return br, nil
}

func (c *localCDPWSConn) ReadText() ([]byte, error) {
	var msgBuf []byte
	var msgOpcode byte
	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch opcode {
		case fpWSOpcodePing:
			_ = c.writeFrame(fpWSOpcodePong, payload)
			continue
		case fpWSOpcodePong:
			continue
		case fpWSOpcodeClose:
			_ = c.Close()
			return nil, io.EOF
		case fpWSOpcodeText, fpWSOpcodeBinary:
			if msgOpcode != 0 {
				return nil, errors.New("unexpected new frame before fragmentation end")
			}
			msgOpcode = opcode
			if len(payload) > fpWSMaxMessageSize {
				return nil, errors.New("CDP message exceeds size limit")
			}
			msgBuf = append(msgBuf, payload...)
		case fpWSOpcodeCont:
			if msgOpcode == 0 || len(msgBuf)+len(payload) > fpWSMaxMessageSize {
				return nil, errors.New("invalid continuation frame")
			}
			msgBuf = append(msgBuf, payload...)
		default:
			return nil, fmt.Errorf("unsupported websocket opcode: 0x%x", opcode)
		}
		if fin {
			return msgBuf, nil
		}
	}
}

func (c *localCDPWSConn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var hdr [2]byte
	if _, err = io.ReadFull(c.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	fin = (hdr[0] & 0x80) != 0
	opcode = hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	length := uint64(hdr[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > fpWSMaxMessageSize {
		return false, 0, nil, fmt.Errorf("websocket frame too large: %d", length)
	}
	var maskKey [4]byte
	if masked {
		if _, err = io.ReadFull(c.br, maskKey[:]); err != nil {
			return false, 0, nil, err
		}
	}
	if length > 0 {
		payload = make([]byte, int(length))
		if _, err = io.ReadFull(c.br, payload); err != nil {
			return false, 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}
	}
	return fin, opcode, payload, nil
}

func (c *localCDPWSConn) WriteText(data []byte) error {
	return c.writeFrame(fpWSOpcodeText, data)
}

func (c *localCDPWSConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	select {
	case <-c.closedCh:
		return net.ErrClosed
	default:
	}
	if len(payload) > fpWSMaxMessageSize {
		return errors.New("outbound CDP payload too large")
	}
	var maskKey [4]byte
	if _, err := rand.Read(maskKey[:]); err != nil {
		return err
	}
	frame := make([]byte, 0, 14+len(payload))
	frame = append(frame, 0x80|opcode)
	n := len(payload)
	switch {
	case n < 126:
		frame = append(frame, 0x80|byte(n))
	case n <= 65535:
		frame = append(frame, 0x80|126, byte(n>>8), byte(n))
	default:
		var lenBuf [8]byte
		binary.BigEndian.PutUint64(lenBuf[:], uint64(n))
		frame = append(frame, 0x80|127)
		frame = append(frame, lenBuf[:]...)
	}
	frame = append(frame, maskKey[:]...)
	start := len(frame)
	frame = append(frame, payload...)
	for i := 0; i < n; i++ {
		frame[start+i] ^= maskKey[i%4]
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(frame)
	_ = c.conn.SetWriteDeadline(time.Time{})
	return err
}

func (c *localCDPWSConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.writeMu.Lock()
		close(c.closedCh)
		var mask [4]byte
		_, _ = rand.Read(mask[:])
		_ = c.conn.SetWriteDeadline(time.Now().Add(120 * time.Millisecond))
		_, _ = c.conn.Write([]byte{0x80 | fpWSOpcodeClose, 0x80, mask[0], mask[1], mask[2], mask[3]})
		_ = c.conn.SetWriteDeadline(time.Time{})
		c.writeMu.Unlock()
		err = c.conn.Close()
	})
	return err
}
