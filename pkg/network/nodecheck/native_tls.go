package nodecheck

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var errNativeTLS = errors.New("node_tls_connection_failed")

// tlsNodeDialer supports the stateless TCP form of VLESS and Trojan over verified TLS.
func tlsNodeDialer(node Node, address string) dialFunc {
	return tlsNodeDialerWithRoots(node, address, nil)
}

func tlsNodeDialerWithRoots(node Node, address string, roots *x509.CertPool) dialFunc {
	if !supportedTLSNode(node) {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil
	}
	serverName := host
	key := "servername"
	if node.Protocol == "trojan" {
		key = "sni"
	}
	if value := fieldText(node.Proxy[key]); value != "" {
		serverName = value
	}
	config := &tls.Config{ServerName: serverName, RootCAs: roots, MinVersion: tls.VersionTLS12}
	for _, value := range sequenceOf(node.Proxy["alpn"]) {
		if value.Tag == yamlStringTag {
			config.NextProtos = append(config.NextProtos, value.Value)
		}
	}
	if fieldText(node.Proxy["network"]) == "ws" {
		config.NextProtos = []string{"http/1.1"}
	}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "tcp" && network != "tcp4" && network != "tcp6" {
			return nil, errNativeTLS
		}
		header, err := tlsNodeHeader(node, target)
		if err != nil {
			return nil, errNativeTLS
		}
		conn, err := openTLSNode(ctx, serverNetwork(node.Proxy, "tcp"), address, config)
		if err != nil {
			return nil, nativeCertificateError(err, errNativeTLS)
		}
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		deadline := time.Now().Add(probeHandshakeTimeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		conn.SetDeadline(deadline)
		var stream net.Conn = conn
		if fieldText(node.Proxy["network"]) == "ws" {
			stream, err = openTLSWebSocket(conn, node, address)
		}
		if err == nil {
			n, writeErr := stream.Write(header)
			if writeErr != nil || n != len(header) {
				err = errNativeTLS
			}
		}
		if !stop() || ctx.Err() != nil {
			err = errNativeTLS
		}
		if err != nil {
			conn.Close()
			return nil, errNativeTLS
		}
		stream.SetDeadline(time.Time{})
		if node.Protocol == "vless" {
			stream = &vlessResponseConn{Conn: stream}
		}
		return stream, nil
	}
}

func supportedTLSNode(node Node) bool {
	p := node.Proxy
	if node.Protocol != "trojan" && node.Protocol != "vless" {
		return false
	}
	if !compatibleTLSHints(p) || serverNetwork(p, "tcp") == "" {
		return false
	}
	if node.Protocol == "vless" && !enabled(p["tls"]) {
		return false
	}
	for _, key := range []string{"flow", "reality-opts", "grpc-opts", "packet-encoding", "dialer-proxy", "interface-name", "routing-mark"} {
		if value, exists := p[key]; exists {
			if present(value) && (value.Tag != yamlStringTag || value.Value != "") {
				return false
			}
		}
	}
	network := fieldText(p["network"])
	if network != "" && network != "tcp" && network != "ws" {
		return false
	}
	if network == "ws" && !supportedWebSocket(p) {
		return false
	}
	if network != "ws" && present(p["ws-opts"]) {
		return false
	}
	if node.Protocol == "trojan" {
		password := fieldText(p["password"])
		return password != ""
	}
	raw := fieldText(p["uuid"])
	_, err := uuid.Parse(raw)
	return err == nil
}

// Browser hints describe the client's outer TLS handshake. A standard verified
// handshake can still establish this protocol, with the caller labeling compatibility mode.
// skip-cert-verify never disables verification here.
func compatibleTLSHints(p profileFields) bool {
	if value := p["skip-cert-verify"]; present(value) && value.Tag != yamlBoolTag {
		return false
	}
	if value := p["client-fingerprint"]; present(value) && value.Tag != yamlStringTag {
		return false
	}
	switch fieldText(p["client-fingerprint"]) {
	case "", "chrome", "firefox", "safari", "ios", "android", "edge", "random", "randomized":
		return true
	default:
		return false
	}
}

func nativeCertificateError(err, fallback error) error {
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &verify) || errors.As(err, &authority) || errors.As(err, &hostname) || errors.As(err, &invalid) {
		return errNodeCertificate
	}
	return fallback
}

func openTLSNode(ctx context.Context, network, address string, config *tls.Config) (*tls.Conn, error) {
	raw, err := (&net.Dialer{Timeout: probeDialTimeout}).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	conn := tls.Client(raw, config.Clone())
	handshake, cancel := context.WithTimeout(ctx, probeHandshakeTimeout)
	defer cancel()
	if err = conn.HandshakeContext(handshake); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func tlsNodeHeader(node Node, target string) ([]byte, error) {
	host, portRaw, err := net.SplitHostPort(target)
	port, portErr := strconv.ParseUint(portRaw, 10, 16)
	if err != nil || portErr != nil || port == 0 || host == "" || len(host) > 255 || strings.ContainsAny(host, "\r\n\x00") {
		return nil, errNativeTLS
	}
	var addr []byte
	ip := net.ParseIP(host)
	if node.Protocol == "trojan" {
		sum := sha256.Sum224([]byte(fieldText(node.Proxy["password"])))
		addr = append(addr, hex.EncodeToString(sum[:])...)
		addr = append(addr, '\r', '\n', 1)
	} else {
		id, err := uuid.Parse(fieldText(node.Proxy["uuid"]))
		if err != nil {
			return nil, err
		}
		addr = append(addr, 0)
		addr = append(addr, id[:]...)
		addr = append(addr, 0, 1, byte(port>>8), byte(port))
	}
	var atyp byte
	switch {
	case ip.To4() != nil:
		atyp = 1
		host = string(ip.To4())
	case ip.To16() != nil:
		atyp = 4
		if node.Protocol == "vless" {
			atyp = 3
		}
		host = string(ip.To16())
	default:
		atyp = 3
		if node.Protocol == "vless" {
			atyp = 2
		}
	}
	addr = append(addr, atyp)
	if ip == nil {
		addr = append(addr, byte(len(host)))
	}
	addr = append(addr, host...)
	if node.Protocol == "trojan" {
		addr = binary.BigEndian.AppendUint16(addr, uint16(port))
		addr = append(addr, '\r', '\n')
	}
	return addr, nil
}

// VLESS response headers arrive only after the client sends application data.
type vlessResponseConn struct {
	net.Conn
	once sync.Once
	err  error
}

func (c *vlessResponseConn) Read(p []byte) (int, error) {
	c.once.Do(func() {
		var header [2]byte
		if _, c.err = io.ReadFull(c.Conn, header[:]); c.err != nil {
			return
		}
		if header[0] != 0 {
			c.err = errNativeTLS
			return
		}
		_, c.err = io.CopyN(io.Discard, c.Conn, int64(header[1]))
	})
	if c.err != nil {
		return 0, c.err
	}
	return c.Conn.Read(p)
}
