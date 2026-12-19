package nodecheck

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/quic-go/qpack"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/quic-go/quicvarint"
)

func hy2Fixture(t *testing.T, authStatus int, hang bool) (string, *x509.CertPool, <-chan struct{}) {
	t.Helper()
	certServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	config := &tls.Config{Certificates: certServer.TLS.Certificates, NextProtos: []string{http3.NextProtoH3}}
	roots := x509.NewCertPool()
	roots.AddCert(certServer.Certificate())
	certServer.Close()
	listener, err := quic.ListenAddr("127.0.0.1:0", config, &quic.Config{EnableDatagrams: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(func() { cancel(); listener.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept(ctx)
		if err != nil {
			return
		}
		defer conn.CloseWithError(0, "")
		control, err := conn.OpenUniStreamSync(ctx)
		if err != nil {
			return
		}
		control.Write([]byte{0, 4, 0})
		auth, err := conn.AcceptStream(ctx)
		if err != nil {
			return
		}
		r := quicvarint.NewReader(auth)
		frame, err := quicvarint.Read(r)
		if err != nil || frame != 1 {
			return
		}
		length, err := quicvarint.Read(r)
		if err != nil || length > 8192 {
			return
		}
		block := make([]byte, length)
		if _, err = io.ReadFull(auth, block); err != nil {
			return
		}
		headers := map[string]string{}
		next := qpack.NewDecoder().Decode(block)
		for {
			field, err := next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return
			}
			headers[field.Name] = field.Value
		}
		if headers[":authority"] != "hysteria" || headers[":path"] != "/auth" || headers["hysteria-auth"] != "fixture-password" {
			return
		}
		if hang {
			<-conn.Context().Done()
			return
		}
		var response bytes.Buffer
		enc := qpack.NewEncoder(&response)
		enc.WriteField(qpack.HeaderField{Name: ":status", Value: strconv.Itoa(authStatus)})
		enc.Close()
		payload := quicvarint.Append(nil, 1)
		payload = quicvarint.Append(payload, uint64(response.Len()))
		payload = append(payload, response.Bytes()...)
		auth.Write(payload)
		auth.Close()
		if authStatus != 233 {
			<-conn.Context().Done()
			return
		}
		stream, err := conn.AcceptStream(ctx)
		if err != nil {
			return
		}
		rr := quicvarint.NewReader(stream)
		kind, err := quicvarint.Read(rr)
		if err != nil || kind != 0x401 {
			return
		}
		n, err := quicvarint.Read(rr)
		if err != nil || n > 2048 {
			return
		}
		target := make([]byte, n)
		io.ReadFull(stream, target)
		if string(target) != "example.invalid:443" {
			return
		}
		padding, err := quicvarint.Read(rr)
		if err != nil || padding != 0 {
			return
		}
		stream.Write([]byte{0, 0, 0})
		input := make([]byte, 4)
		if _, err = io.ReadFull(stream, input); err == nil {
			stream.Write(input)
		}
		<-conn.Context().Done()
	}()
	return listener.Addr().String(), roots, done
}

func TestNativeHY2TLSAuthAndTCP(t *testing.T) {
	address, roots, done := hy2Fixture(t, 233, false)
	node := Node{Protocol: "hysteria2", Proxy: profileFields{"password": newTextField("fixture-password"), "skip-cert-verify": boolFieldForTest(true)}}
	dial := hy2NodeDialerWithRoots(node, address, roots)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dial(ctx, "tcp", "example.invalid:443")
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(time.Second))
	if _, err = conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 4)
	if _, err = io.ReadFull(conn, reply); err != nil || string(reply) != "ping" {
		t.Fatal("relay failed", err)
	}
	conn.Close()
	conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("QUIC connection survived Close")
	}
}

func TestNativeHY2RejectsAndCancels(t *testing.T) {
	node := Node{Protocol: "hysteria2", Proxy: profileFields{"password": newTextField("fixture-password"), "skip-cert-verify": boolFieldForTest(true)}}
	for _, test := range []struct {
		name        string
		status      int
		hang, trust bool
	}{
		{"authentication", 403, false, true}, {"untrusted", 233, false, false}, {"cancel", 233, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			address, roots, done := hy2Fixture(t, test.status, test.hang)
			if !test.trust {
				roots = nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
			defer cancel()
			c, err := hy2NodeDialerWithRoots(node, address, roots)(ctx, "tcp", "example.invalid:443")
			if err == nil {
				c.Close()
				t.Fatal("failure accepted")
			}
			if (!test.trust && !errors.Is(err, errNodeCertificate)) || (test.trust && err.Error() != errNativeHY2.Error()) {
				t.Fatal("unsanitized error")
			}
			if !test.trust {
				return
			} // A failed TLS handshake is never accepted by the server listener.
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("failed connection survived")
			}
		})
	}
	for _, key := range []string{"obfs", "fingerprint", "up", "down", "ip-version", "tfo", "mptcp"} {
		p := profileFields{"password": newTextField("fixture-password"), key: newTextField("unsupported")}
		if key == "tfo" || key == "mptcp" {
			p[key] = boolFieldForTest(true)
		}
		if hy2NodeDialer(Node{Protocol: "hysteria2", Proxy: p}, net.JoinHostPort("127.0.0.1", "443")) != nil {
			t.Fatalf("unsupported %s accepted", key)
		}
	}
}
