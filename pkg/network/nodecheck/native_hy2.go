package nodecheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/quic-go/quicvarint"
)

var errNativeHY2 = errors.New("node_hysteria2_connection_failed")

// hy2NodeDialer implements the authenticated TCP form of the public Hysteria 2 protocol.
// https://v2.hysteria.network/docs/developers/Protocol/
func hy2NodeDialer(node Node, address string) dialFunc {
	return hy2NodeDialerWithRoots(node, address, nil)
}

func hy2NodeDialerWithRoots(node Node, address string, roots *x509.CertPool) dialFunc {
	p := node.Proxy
	password := fieldText(p["password"])
	host, _, err := net.SplitHostPort(address)
	if err != nil || node.Protocol != "hysteria2" || password == "" || strings.ContainsAny(password, "\r\n") {
		return nil
	}
	for _, key := range []string{"obfs", "obfs-password", "fingerprint", "up", "down", "ports", "hop-interval"} {
		if value, ok := p[key]; ok {
			if value != nil && value.Tag == yamlStringTag && value.Value == "" {
				continue
			}
			if n, ok := fieldNumber(value); ok && n == 0 {
				continue
			}
			return nil
		}
	}
	family := serverNetwork(p, "ip")
	if !compatibleTLSHints(p) || family == "" {
		return nil
	}
	if alpn := sequenceOf(p["alpn"]); alpn != nil && (len(alpn) != 1 || fieldText(alpn[0]) != "h3") {
		return nil
	}
	if sni := fieldText(p["sni"]); sni != "" {
		host = sni
	}
	cfg := &tls.Config{ServerName: host, RootCAs: roots, NextProtos: []string{http3.NextProtoH3}, MinVersion: tls.VersionTLS13}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "tcp" && network != "tcp4" && network != "tcp6" || len(target) > 2048 {
			return nil, errNativeHY2
		}
		if _, _, err := net.SplitHostPort(target); err != nil {
			return nil, errNativeHY2
		}
		return dialHY2(ctx, family, address, target, password, cfg)
	}
}

func dialHY2(ctx context.Context, family, address, target, password string, tlsConfig *tls.Config) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, probeDialTimeout)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errNativeHY2
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, family, host)
	if err != nil || len(ips) == 0 {
		return nil, errNativeHY2
	}
	remote, err := net.ResolveUDPAddr("udp", net.JoinHostPort(ips[0].String(), port))
	if err != nil {
		return nil, errNativeHY2
	}
	pc, err := net.ListenPacket("udp", ":0")
	if err != nil {
		return nil, errNativeHY2
	}
	tr := &quic.Transport{Conn: pc}
	qc, err := tr.Dial(ctx, remote, tlsConfig, &quic.Config{EnableDatagrams: true, HandshakeIdleTimeout: probeHandshakeTimeout, MaxIdleTimeout: probeIdleTimeout})
	if err != nil {
		tr.Close()
		pc.Close()
		return nil, nativeCertificateError(err, errNativeHY2)
	}
	h3 := &http3.Transport{Dial: func(context.Context, string, *tls.Config, *quic.Config) (*quic.Conn, error) { return qc, nil }}
	c := &hy2Conn{connection: qc, transport: tr, packet: pc, http3: h3}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://hysteria/auth", nil)
	req.Header.Set("Hysteria-Auth", password)
	req.Header.Set("Hysteria-CC-RX", "0")
	resp, err := h3.RoundTrip(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != 233 {
			err = errNativeHY2
		}
	}
	if err == nil {
		var stream *quic.Stream
		stream, err = qc.OpenStreamSync(ctx)
		if err == nil {
			c.Stream = stream
			deadline, _ := ctx.Deadline()
			stream.SetDeadline(deadline)
			frame := quicvarint.Append(nil, 0x401)
			frame = quicvarint.Append(frame, uint64(len(target)))
			frame = append(frame, target...)
			frame = quicvarint.Append(frame, 0)
			if _, err = stream.Write(frame); err == nil {
				err = readHY2Response(stream)
			}
		}
	}
	if !stop() || ctx.Err() != nil {
		err = errNativeHY2
	}
	if err != nil {
		c.Close()
		return nil, nativeCertificateError(err, errNativeHY2)
	}
	c.Stream.SetDeadline(time.Time{})
	return c, nil
}

func readHY2Response(r io.Reader) error {
	var status [1]byte
	if _, err := io.ReadFull(r, status[:]); err != nil {
		return errNativeHY2
	}
	reader := quicvarint.NewReader(r)
	for _, limit := range []uint64{2048, 4096} {
		n, err := quicvarint.Read(reader)
		if err != nil || n > limit {
			return errNativeHY2
		}
		if _, err = io.CopyN(io.Discard, r, int64(n)); err != nil {
			return errNativeHY2
		}
	}
	if status[0] != 0 {
		return errNativeHY2
	}
	return nil
}

type hy2Conn struct {
	*quic.Stream
	connection *quic.Conn
	transport  *quic.Transport
	packet     net.PacketConn
	http3      *http3.Transport
	once       sync.Once
}

func (c *hy2Conn) LocalAddr() net.Addr  { return c.connection.LocalAddr() }
func (c *hy2Conn) RemoteAddr() net.Addr { return c.connection.RemoteAddr() }
func (c *hy2Conn) Close() error {
	c.once.Do(func() {
		c.connection.CloseWithError(0x100, "")
		c.http3.Close()
		c.transport.Close()
		c.packet.Close()
	})
	return nil
}
