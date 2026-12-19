package nodecheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

const nativeUUID = "00112233-4455-6677-8899-aabbccddeeff"

func testTLSNode(protocol, transport string) Node {
	return Node{Protocol: protocol, Proxy: profileFields{"password": newTextField("local-secret"), "uuid": newTextField(nativeUUID), "tls": boolFieldForTest(true), "network": newTextField(transport)}}
}

func expectedNativeHeader(protocol string) []byte {
	if protocol == "vless" {
		b, _ := hex.DecodeString("0000112233445566778899aabbccddeeff000101bb020a")
		return append(b, []byte("go.example")...)
	}
	// SHA224 of the isolated fixture password, not a copy of the production encoder.
	b, _ := hex.DecodeString("01030a")
	header := []byte("a7f9b25e3e615f622ad3f23b94ea299a5f432afa3fe06f28905d5520\r\n")
	header = append(header, b...)
	header = append(header, []byte("go.example")...)
	return append(header, 1, 187, '\r', '\n')
}

func testNodeExchange(t *testing.T, conn net.Conn, protocol string) {
	t.Helper()
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	expected := expectedNativeHeader(protocol)
	got := make([]byte, len(expected))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Error(err)
		return
	}
	if string(got) != string(expected) {
		t.Errorf("unexpected protocol header %x", got)
		return
	}
	payload := make([]byte, 4)
	if _, err := io.ReadFull(conn, payload); err != nil || string(payload) != "ping" {
		t.Error("inner payload missing")
		return
	}
	if protocol == "vless" {
		conn.Write([]byte{0, 3, 1, 2, 3})
	}
	conn.Write([]byte("pong"))
}

func TestNativeTLSNodeTCPAndWebSocket(t *testing.T) {
	for _, protocol := range []string{"trojan", "vless"} {
		for _, transport := range []string{"tcp", "ws"} {
			t.Run(protocol+"/"+transport, func(t *testing.T) {
				node := testTLSNode(protocol, transport)
				node.Proxy["client-fingerprint"] = newTextField("chrome")
				node.Proxy["skip-cert-verify"] = boolFieldForTest(true)
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
						t.Error("credential headers sent to server")
					}
					websocket.Handler(func(ws *websocket.Conn) { testNodeExchange(t, ws, protocol) }).ServeHTTP(w, r)
				})
				server := httptest.NewTLSServer(handler)
				cert := server.Certificate()
				roots := x509.NewCertPool()
				roots.AddCert(cert)
				address := strings.TrimPrefix(server.URL, "https://")
				done := make(chan struct{})
				if transport == "tcp" {
					config := server.TLS.Clone()
					server.Close()
					listener, err := tls.Listen("tcp", "127.0.0.1:0", config)
					if err != nil {
						t.Fatal(err)
					}
					defer listener.Close()
					address = listener.Addr().String()
					go func() {
						defer close(done)
						conn, err := listener.Accept()
						if err == nil {
							testNodeExchange(t, conn, protocol)
						}
					}()
				} else {
					defer server.Close()
				}
				dial := tlsNodeDialerWithRoots(node, address, roots)
				if dial == nil {
					t.Fatal("supported route rejected")
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				conn, err := dial(ctx, "tcp", "go.example:443")
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(3 * time.Second))
				if _, err = conn.Write([]byte("ping")); err != nil {
					t.Fatal(err)
				}
				got := make([]byte, 4)
				if _, err = io.ReadFull(conn, got); err != nil || string(got) != "pong" {
					t.Fatalf("response %q err %v", got, err)
				}
				if transport == "tcp" {
					<-done
				}
			})
		}
	}
}

func TestNativeTLSRejectsUntrustedAndUnsupported(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	address := strings.TrimPrefix(server.URL, "https://")
	node := testTLSNode("vless", "tcp")
	node.Proxy["skip-cert-verify"] = boolFieldForTest(true)
	if _, err := tlsNodeDialer(node, address)(context.Background(), "tcp", "go.example:443"); !errors.Is(err, errNodeCertificate) {
		t.Fatal("untrusted certificate was not reported as certificate failure")
	}
	for _, hint := range []string{"chrome", "safari", "ios"} {
		compatible := testTLSNode("vless", "ws")
		compatible.Proxy["client-fingerprint"] = newTextField(hint)
		compatible.Proxy["flow"] = nil
		compatible.Proxy["skip-cert-verify"] = boolFieldForTest(true)
		if tlsNodeDialer(compatible, address) == nil {
			t.Errorf("strict TLS compatibility rejected %s", hint)
		}
	}
	for _, field := range []string{"flow", "reality-opts", "client-fingerprint", "ip-version"} {
		bad := testTLSNode("vless", "tcp")
		bad.Proxy[field] = boolFieldForTest(true)
		if tlsNodeDialer(bad, address) != nil {
			t.Errorf("unsupported %s accepted", field)
		}
	}
	for _, network := range []string{"grpc", "http", "h2"} {
		bad := testTLSNode("vless", network)
		if tlsNodeDialer(bad, address) != nil {
			t.Errorf("unsupported network %s accepted", network)
		}
	}
	node.Proxy["tls"] = boolFieldForTest(false)
	if tlsNodeDialer(node, address) != nil {
		t.Fatal("plaintext VLESS accepted")
	}
}

func TestNativeTLSCancelsHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		io.Copy(io.Discard, conn)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	dial := tlsNodeDialer(testTLSNode("trojan", "tcp"), listener.Addr().String())
	if _, err = dial(ctx, "tcp", "go.example:443"); err == nil {
		t.Fatal("unfinished handshake passed")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("cancel did not close connection")
	}
}

func TestVLESSResponseRejectsWrongVersionAndTruncation(t *testing.T) {
	for _, data := range [][]byte{{1, 0}, {0, 5, 1, 2}} {
		client, server := net.Pipe()
		go func() { server.Write(data); server.Close() }()
		c := &vlessResponseConn{Conn: client}
		if _, err := c.Read(make([]byte, 4)); err == nil {
			t.Error("bad response passed")
		}
		client.Close()
	}
}
