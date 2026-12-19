package nodecheck

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.getoutline.org/sdk/transport/shadowsocks"
)

func TestNativeShadowsocksStream(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	const cipher = "aes-256-gcm"
	const password = "fixture-key"
	key, err := shadowsocks.NewEncryptionKey(cipher, password)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		// SOCKS domain target followed by traffic, inside the encrypted stream.
		expected := "\x03\x0bexample.org\x01\xbbhello"
		buf := make([]byte, len(expected))
		if _, err = io.ReadFull(shadowsocks.NewReader(conn, key), buf); err != nil || string(buf) != expected {
			done <- errors.New("wrong encrypted destination or payload")
			return
		}
		_, err = shadowsocks.NewWriter(conn, key).Write([]byte("world"))
		done <- err
	}()
	node := Node{Protocol: "ss", Proxy: profileFields{
		"server": newTextField("127.0.0.1"), "port": numberField(listener.Addr().(*net.TCPAddr).Port), "cipher": newTextField(cipher), "password": newTextField(password),
	}}
	dial := nativeDialer(node)
	if dial == nil {
		t.Fatal("missing native Shadowsocks dialer")
	}
	conn, err := dial(t.Context(), "tcp", "example.org:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err = io.WriteString(conn, "hello"); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 5)
	if _, err = io.ReadFull(conn, reply); err != nil || string(reply) != "world" {
		t.Fatal("bad reply", err)
	}
	node.Proxy["cipher"] = newTextField("dummy")
	if nativeDialer(node) != nil {
		t.Fatal("accepted plaintext")
	}
}

func TestNativeProbeDoesNotFallBack(t *testing.T) {
	if _, err := newNodeProbe(t.Context(), Node{}, 8321, nil); err == nil {
		t.Fatal("empty route accepted")
	}
	dials := make(chan string, 1)
	node := Node{Protocol: "ss", dial: func(_ context.Context, _, target string) (net.Conn, error) {
		dials <- target
		return nil, errors.New("fixture unreachable")
	}}
	p, err := newNodeProbe(t.Context(), node, 8321, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, status := p.Reach(t.Context()); status != "unreachable" || len(dials) != 1 || !strings.HasPrefix(<-dials, "daily-cloudcode-pa.") {
		t.Error("failed proxy did not stay on selected route")
	}
}

func TestDirectProbeRechecksPolicy(t *testing.T) {
	allowed := true
	var calls int
	p, err := newNodeProbe(t.Context(), Node{Protocol: "direct", dial: func(context.Context, string, string) (net.Conn, error) {
		calls++
		return nil, errors.New("forbidden")
	}}, 8321, func() bool { return allowed })
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	allowed = false
	if _, err = p.get(t.Context(), reachURLs[0]); err == nil || calls != 0 {
		t.Fatal("proxy policy changed but request was still dialed")
	}
	if p.transport.Proxy != nil {
		t.Fatal("direct check inherits proxy settings")
	}
	if target, err := http.NewRequest("GET", "https://example.invalid/", nil); err != nil || allowedProbeTarget(target.URL) {
		t.Fatal("unexpected destination allowed")
	}
}
