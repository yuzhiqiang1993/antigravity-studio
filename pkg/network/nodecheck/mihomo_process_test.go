package nodecheck

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if RunSupervisor() {
		os.Exit(0)
	}
	if len(os.Args) == 5 && os.Args[1] == "-d" && os.Args[3] == "-f" {
		fakeKernel()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeKernel() {
	var config struct {
		Listeners []struct {
			Name, Listen, Port, Proxy string
			Users                     []map[string]string
		}
	}
	if json.NewDecoder(os.Stdin).Decode(&config) != nil {
		os.Exit(2)
	}
	for _, listener := range config.Listeners {
		if listener.Listen != "127.0.0.1" || listener.Port != "0" || listener.Proxy != listener.Name || len(listener.Users) != 1 {
			os.Exit(3)
		}
		sock, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(4)
		}
		defer sock.Close()
		go func() {
			for {
				conn, err := sock.Accept()
				if err != nil {
					return
				}
				_ = conn.Close()
			}
		}()
		fmt.Fprintf(os.Stderr, "time=now level=info msg=\"HTTP[%s] proxy listening at: %s\"\n", listener.Name, sock.Addr())
	}
	select {}
}

func testFakeKernelPath(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	from, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	target := filepath.Join(t.TempDir(), "mihomo.exe")
	to, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(to, from)
	closeErr := to.Close()
	if err != nil || closeErr != nil {
		t.Fatal("cannot create test helper")
	}
	return target
}

func TestMihomoCancellationReapsListeners(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	nodes := []Node{{Proxy: profileFields{"type": newTextField("ss"), "server": newTextField("unused.invalid"), "port": numberField(443), "cipher": newTextField("aes-128-gcm"), "password": newTextField("test")}}}
	kernel := testFakeKernelPath(t)
	scratch := t.TempDir()
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, scratch)
	}
	closeRun, err := StartMihomo(ctx, kernel, nodes)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRun()
	endpoint, _ := url.Parse(nodes[0].Endpoint)
	if endpoint.Hostname() != "127.0.0.1" || endpoint.User == nil {
		t.Fatal("unprotected or non-local endpoint")
	}
	conn, err := net.DialTimeout("tcp", endpoint.Host, time.Second)
	if err != nil {
		t.Fatal("helper listener unavailable")
	}
	conn.Close()
	cancel()
	if err := closeRun(); err != nil {
		t.Fatal(err)
	}
	conn, err = net.DialTimeout("tcp", endpoint.Host, 100*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Fatal("kernel listener survived cancellation")
	}
	if err := closeRun(); err != nil {
		t.Fatal("cleanup not idempotent")
	}
	entries, err := os.ReadDir(scratch)
	if err != nil || len(entries) != 0 {
		t.Fatal("kernel work directory survived cancellation")
	}
}

func TestMihomoParentHelper(t *testing.T) {
	if os.Getenv("NODECHECK_TEST_PARENT") != "1" {
		t.Skip("subprocess helper")
	}
	nodes := []Node{{Proxy: profileFields{"type": newTextField("ss"), "server": newTextField("unused.invalid"), "port": numberField(443), "cipher": newTextField("aes-128-gcm"), "password": newTextField("test")}}}
	closeRun, err := StartMihomo(context.Background(), os.Getenv("NODECHECK_TEST_KERNEL"), nodes)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRun()
	endpoint, _ := url.Parse(nodes[0].Endpoint)
	fmt.Println("TEST_ENDPOINT", endpoint.Host)
	time.Sleep(time.Minute)
}

func TestMihomoSupervisorCleansAfterParentDeath(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	parent := exec.Command(self, "-test.run=^TestMihomoParentHelper$", "-test.timeout=20s")
	parent.Env = append(os.Environ(), "NODECHECK_TEST_PARENT=1", "NODECHECK_TEST_KERNEL="+testFakeKernelPath(t))
	stdout, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if parent.Start() != nil {
		t.Fatal("cannot start test parent")
	}
	defer func() { _ = parent.Process.Kill(); _ = parent.Wait() }()
	address := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "TEST_ENDPOINT ") {
				address <- strings.TrimPrefix(scanner.Text(), "TEST_ENDPOINT ")
				return
			}
		}
		address <- ""
	}()
	var host string
	select {
	case host = <-address:
	case <-time.After(15 * time.Second):
		t.Fatal("test parent did not start kernel")
	}
	if host == "" {
		t.Fatal("missing helper endpoint")
	}
	_ = parent.Process.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", host, 50*time.Millisecond)
		if err != nil {
			return
		}
		conn.Close()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("kernel listener survived parent process death")
}
