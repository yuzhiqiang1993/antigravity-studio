package host

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func createProcSocketFD(t *testing.T, procRoot, pid, fd, inode string) {
	t.Helper()
	dir := filepath.Join(procRoot, pid, "fd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("socket:["+inode+"]", filepath.Join(dir, fd)); err != nil {
		t.Fatal(err)
	}
}

func TestParseProcHexAddr(t *testing.T) {
	ip4, port4, ok := parseProcHexAddr("0100007F:2081", false)
	if !ok || ip4 != netip.MustParseAddr("127.0.0.1") || port4 != 8321 {
		t.Fatalf("unexpected ipv4 parse: ip=%v port=%d ok=%v", ip4, port4, ok)
	}
	ip6Loop, port6, ok := parseProcHexAddr("00000000000000000000000001000000:C418", true)
	if !ok || ip6Loop != netip.MustParseAddr("::1") || port6 != 50200 {
		t.Fatalf("unexpected ipv6 loopback parse: ip=%v port=%d ok=%v", ip6Loop, port6, ok)
	}
	ip6Mapped, portMapped, ok := parseProcHexAddr("0000000000000000FFFF00000100007F:2081", true)
	if !ok || ip6Mapped.Unmap() != netip.MustParseAddr("127.0.0.1") || portMapped != 8321 {
		t.Fatalf("unexpected ipv4-mapped ipv6 parse: ip=%v port=%d ok=%v", ip6Mapped, portMapped, ok)
	}
}

func TestDiscoverListeningPortsProc(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture requires POSIX")
	}
	procRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(procRoot, "net"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 50200 (0xC418): exclusive IPv4 loopback on pid 42 (inode 1001)
	// 50201 (0xC419): IPv4 on pid 42 (inode 1002) conflicted by another IPv6 wildcard inode 2002
	// 50202 (0xC41A): IPv4 on pid 42 (inode 1003) shared with pid 99 (same inode)
	// 50203 (0xC41B): non-loopback LAN address 192.168.1.2 (0201A8C0) on pid 42 (ignored)
	// 50204 (0xC41C): ESTABLISHED state 01 (ignored)
	tcpContent := "" +
		"  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 0100007F:C418 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1001 1 0 100 0 0 10 0\n" +
		"   1: 00000000:C419 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1002 1 0 100 0 0 10 0\n" +
		"   2: 0100007F:C41A 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1003 1 0 100 0 0 10 0\n" +
		"   3: 0201A8C0:C41B 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1004 1 0 100 0 0 10 0\n" +
		"   4: 0100007F:C41C 0100007F:2081 01 00000000:00000000 00:00000000 00000000  1000        0 1005 1 0 100 0 0 10 0\n"
	tcp6Content := "" +
		"  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 00000000000000000000000000000000:C419 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 2002 1 0 100 0 0 10 0\n"
	if err := os.WriteFile(filepath.Join(procRoot, "net", "tcp"), []byte(tcpContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, "net", "tcp6"), []byte(tcp6Content), 0o600); err != nil {
		t.Fatal(err)
	}
	createProcSocketFD(t, procRoot, "42", "3", "1001")
	createProcSocketFD(t, procRoot, "42", "4", "1002")
	createProcSocketFD(t, procRoot, "42", "5", "1003")
	createProcSocketFD(t, procRoot, "42", "6", "1004")
	createProcSocketFD(t, procRoot, "42", "7", "1005")
	createProcSocketFD(t, procRoot, "99", "3", "1003")

	ports, err := discoverListeningPortsProc(context.Background(), procRoot, 42)
	if err != nil {
		t.Fatalf("discoverListeningPortsProc error: %v", err)
	}
	if !reflect.DeepEqual(ports, []int{50200}) {
		t.Fatalf("want [50200], got %v", ports)
	}
}

func TestScanPortOwnerProc(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture requires POSIX")
	}
	procRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(procRoot, "net"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 127.0.0.1:50204 (0xC41C) -> 127.0.0.1:8321 (0x2081), inode 3001
	// 127.0.0.1:50205 (0xC41D) -> 127.0.0.1:8321 (0x2081), inode 3002 (ambiguous: two non-self PIDs)
	tcpContent := "" +
		"  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 0100007F:C41C 0100007F:2081 01 00000000:00000000 00:00000000 00000000  1000        0 3001 1 0 100 0 0 10 0\n" +
		"   1: 0100007F:C41D 0100007F:2081 01 00000000:00000000 00:00000000 00000000  1000        0 3002 1 0 100 0 0 10 0\n"
	if err := os.WriteFile(filepath.Join(procRoot, "net", "tcp"), []byte(tcpContent), 0o600); err != nil {
		t.Fatal(err)
	}
	createProcSocketFD(t, procRoot, "10", "3", "3001") // selfPID, ignored
	createProcSocketFD(t, procRoot, "42", "3", "3001")
	createProcSocketFD(t, procRoot, "50", "3", "3002")
	createProcSocketFD(t, procRoot, "51", "3", "3002")

	classify := func(pid string) string {
		if pid == "42" {
			return "Antigravity CLI"
		}
		return "Other"
	}
	loop4 := netip.MustParseAddr("127.0.0.1")
	client, pid, err := scanPortOwnerProc(context.Background(), procRoot, loop4, 50204, loop4, 8321, "10", classify)
	if err != nil || client != "Antigravity CLI" || pid != "42" {
		t.Fatalf("unexpected match: client=%q pid=%q err=%v", client, pid, err)
	}
	client, pid, err = scanPortOwnerProc(context.Background(), procRoot, loop4, 50205, loop4, 8321, "10", classify)
	if err != nil || client != "" || pid != "" {
		t.Fatalf("ambiguous owner must return empty: client=%q pid=%q err=%v", client, pid, err)
	}
}
