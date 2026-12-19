package cdp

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
	wsConnectTimeout   = 5 * time.Second
	wsUpgradeTimeout   = 10 * time.Second
	wsBufferSize       = 64 << 10
	wsGUID             = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsOpcodeCont       = 0x0
	wsOpcodeText       = 0x1
	wsOpcodeBinary     = 0x2
	wsOpcodeClose      = 0x8
	wsOpcodePing       = 0x9
	wsOpcodePong       = 0xA
	maxCDPMessageBytes = 32 * 1024 * 1024 // 单条 CDP 消息上限 32MB，防止异常帧导致内存溢出
)

// cdpWSConn 是基于 Go 标准库实现的轻量级 RFC 6455 WebSocket 客户端连接。
type cdpWSConn struct {
	conn      net.Conn
	br        *bufio.Reader
	writeMu   sync.Mutex
	closeOnce sync.Once
	closedCh  chan struct{}
}

// dialCDPWebSocket 建立到指定 ws:// 端点的 RFC 6455 WebSocket 连接。
func dialCDPWebSocket(ctx context.Context, rawURL string) (*cdpWSConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("解析 WebSocket 地址失败: %w", err)
	}
	if parsed.Scheme != "ws" {
		return nil, fmt.Errorf("不支持的 WebSocket 协议 %q（仅支持本地 ws://）", parsed.Scheme)
	}
	host := parsed.Host
	if !strings.Contains(host, ":") {
		host += ":80"
	}

	dialer := net.Dialer{Timeout: wsConnectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("连接 CDP WebSocket 失败: %w", err)
	}

	// 若建连后握手阶段上下文被取消，立即关闭底层连接解除阻塞；
	// 使用 context.AfterFunc 并在返回前同步摘除，避免与正常返回并发误关连接。
	stopCancelWatch := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopCancelWatch()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(wsUpgradeTimeout))
	}

	br, err := upgradeWebSocket(conn, parsed)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if !stopCancelWatch() {
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("WebSocket 握手连接已取消")
	}

	// 清除握手阶段设置的读写截止时间，交由上层生命周期控制
	_ = conn.SetDeadline(time.Time{})

	return &cdpWSConn{
		conn:     conn,
		br:       br,
		closedCh: make(chan struct{}),
	}, nil
}

func upgradeWebSocket(conn net.Conn, parsed *url.URL) (*bufio.Reader, error) {
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, fmt.Errorf("生成 WebSocket 握手密钥失败: %w", err)
	}
	secKey := base64.StdEncoding.EncodeToString(keyBytes)

	reqURI := parsed.RequestURI()
	if reqURI == "" {
		reqURI = "/"
	}
	handshake := fmt.Sprintf(
		"GET %s HTTP/1.1\r\n"+
			"Host: %s\r\n"+
			"Upgrade: websocket\r\n"+
			"Connection: Upgrade\r\n"+
			"Sec-WebSocket-Key: %s\r\n"+
			"Sec-WebSocket-Version: 13\r\n\r\n",
		reqURI, parsed.Host, secKey,
	)
	if _, err := io.WriteString(conn, handshake); err != nil {
		return nil, fmt.Errorf("发送 WebSocket 握手请求失败: %w", err)
	}

	br := bufio.NewReaderSize(conn, wsBufferSize)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet, URL: parsed})
	if err != nil {
		return nil, fmt.Errorf("读取 WebSocket 握手响应失败: %w", err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		return nil, fmt.Errorf("WebSocket 握手被拒绝: HTTP %d", resp.StatusCode)
	}
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
		return nil, fmt.Errorf("WebSocket 握手响应缺少 Upgrade: websocket")
	}

	expectedAccept := computeWSAccept(secKey)
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != expectedAccept {
		return nil, fmt.Errorf("WebSocket Sec-WebSocket-Accept 校验失败")
	}

	return br, nil
}

func computeWSAccept(secKey string) string {
	h := sha1.New()
	_, _ = io.WriteString(h, secKey+wsGUID)
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// ReadText 读取下一条完整的文本/二进制消息（自动处理分片、Ping/Pong 与 Close 控制帧）。
func (c *cdpWSConn) ReadText() ([]byte, error) {
	var msgBuf []byte
	var msgOpcode byte

	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}

		// 控制帧可以穿插在分片数据帧之间，独立处理且不污染分片缓冲
		switch opcode {
		case wsOpcodePing:
			_ = c.writeFrame(wsOpcodePong, payload)
			continue
		case wsOpcodePong:
			continue
		case wsOpcodeClose:
			_ = c.Close()
			return nil, io.EOF
		}

		switch opcode {
		case wsOpcodeText, wsOpcodeBinary:
			if msgOpcode != 0 {
				return nil, errors.New("收到未完成分片前的新数据帧")
			}
			msgOpcode = opcode
			if len(payload) > maxCDPMessageBytes {
				return nil, fmt.Errorf("CDP 消息体积超出上限: %d", len(payload))
			}
			msgBuf = append(msgBuf, payload...)
		case wsOpcodeCont:
			if msgOpcode == 0 {
				return nil, errors.New("收到无起始帧的 WebSocket 延续帧")
			}
			if len(msgBuf)+len(payload) > maxCDPMessageBytes {
				return nil, fmt.Errorf("CDP 分片消息总体积超出上限")
			}
			msgBuf = append(msgBuf, payload...)
		default:
			return nil, fmt.Errorf("不支持的 WebSocket 操作码: 0x%x", opcode)
		}

		if fin {
			return msgBuf, nil
		}
	}
}

func (c *cdpWSConn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var header [2]byte
	if _, err = io.ReadFull(c.br, header[:]); err != nil {
		return false, 0, nil, err
	}

	fin = (header[0] & 0x80) != 0
	opcode = header[0] & 0x0F
	masked := (header[1] & 0x80) != 0
	length := uint64(header[1] & 0x7F)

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

	if length > maxCDPMessageBytes {
		return false, 0, nil, fmt.Errorf("WebSocket 帧长度过大: %d", length)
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

// WriteText 发送一条完整文本帧（带客户端掩码，线程安全）。
func (c *cdpWSConn) WriteText(data []byte) error {
	return c.writeFrame(wsOpcodeText, data)
}

func (c *cdpWSConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	select {
	case <-c.closedCh:
		return net.ErrClosed
	default:
	}

	if len(payload) > maxCDPMessageBytes {
		return fmt.Errorf("发送的 CDP 消息过大: %d", len(payload))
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
	maskedStart := len(frame)
	frame = append(frame, payload...)
	for i := 0; i < n; i++ {
		frame[maskedStart+i] ^= maskKey[i%4]
	}

	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(frame)
	_ = c.conn.SetWriteDeadline(time.Time{})
	return err
}

// Close 幂等关闭 WebSocket 连接并唤醒阻塞读协程。
func (c *cdpWSConn) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		// 先尝试在极短超时内发送 Close 帧，再封闭底层连接
		c.writeMu.Lock()
		close(c.closedCh)
		var maskKey [4]byte
		_, _ = rand.Read(maskKey[:])
		closeFrame := []byte{0x80 | wsOpcodeClose, 0x80, maskKey[0], maskKey[1], maskKey[2], maskKey[3]}
		_ = c.conn.SetWriteDeadline(time.Now().Add(150 * time.Millisecond))
		_, _ = c.conn.Write(closeFrame)
		_ = c.conn.SetWriteDeadline(time.Time{})
		c.writeMu.Unlock()

		closeErr = c.conn.Close()
	})
	return closeErr
}
