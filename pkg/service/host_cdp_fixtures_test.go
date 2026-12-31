package service

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestStudioServiceForCDP(t *testing.T) (*StudioService, *store.AppDataPaths) {
	t.Helper()

	tmp := t.TempDir()
	fakeHome := filepath.Join(tmp, "home")
	fakeAppData := filepath.Join(fakeHome, ".gemini", "antigravity")
	if err := os.MkdirAll(fakeAppData, 0o755); err != nil {
		t.Fatalf("create fake app data dir: %v", err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(key, fakeHome)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", fakeAppData)

	paths := store.NewAppDataPaths(filepath.Join(tmp, "studio-root"))
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	actStore, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("NewActivityStore: %v", err)
	}
	t.Cleanup(func() {
		_ = actStore.Close()
	})
	accountPool := pool.NewAccountPool(accStore, pool.WithConfigStore(cfgStore))

	svc := NewStudioServiceWithDependencies(
		cfgStore,
		accStore,
		actStore,
		accountPool,
		nil,
		StudioServiceDependencies{
			Paths:          paths,
			EventBus:       NewEventBus(),
			PricingCatalog: store.NewPricingCatalogFromJSON([]byte(`{}`)),
		},
	)
	isolateTestHostProcesses(svc.hostManager)
	t.Cleanup(func() { CloseStudioService(svc) })
	return svc, paths
}

func appendProtoVarintField(dst []byte, num int, val uint64) []byte {
	dst = binary.AppendUvarint(dst, uint64(num<<3))
	return binary.AppendUvarint(dst, val)
}

func appendProtoBytesField(dst []byte, num int, payload []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64((num<<3)|2))
	dst = binary.AppendUvarint(dst, uint64(len(payload)))
	return append(dst, payload...)
}

func encodeTestGenMetadataBlob(modelID string, in, cw, cr, reas, outText int64) []byte {
	var usage []byte
	usage = appendProtoVarintField(usage, 2, uint64(in))
	usage = appendProtoVarintField(usage, 4, uint64(cw))
	usage = appendProtoVarintField(usage, 5, uint64(cr))
	usage = appendProtoVarintField(usage, 9, uint64(reas))
	usage = appendProtoVarintField(usage, 10, uint64(outText))

	var chat []byte
	chat = appendProtoBytesField(chat, 19, []byte(modelID))
	chat = appendProtoBytesField(chat, 4, usage)
	return appendProtoBytesField(nil, 1, chat)
}

func createTestSessionDB(t *testing.T, dbPath string, blobs [][]byte, stepCount int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir session db dir: %v", err)
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db: %v", err)
	}
	defer db.Close()

	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	for i := 0; i < stepCount; i++ {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type) VALUES (?, 14)`, i); err != nil {
			t.Fatalf("insert step %d: %v", i, err)
		}
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, blob); err != nil {
			t.Fatalf("insert gen_metadata %d: %v", i, err)
		}
	}
}

func encodeTestProtoDuration(secs, nanos uint64) []byte {
	var out []byte
	if secs > 0 {
		out = appendProtoVarintField(out, 1, secs)
	}
	if nanos > 0 {
		out = appendProtoVarintField(out, 2, nanos)
	}
	return out
}

func encodeTestGenMetadataBlobWithTiming(modelID string, in, cw, cr, reas, outText int64, ttftMs, streamMs int64) []byte {
	var usage []byte
	usage = appendProtoVarintField(usage, 2, uint64(in))
	usage = appendProtoVarintField(usage, 4, uint64(cw))
	usage = appendProtoVarintField(usage, 5, uint64(cr))
	usage = appendProtoVarintField(usage, 9, uint64(reas))
	usage = appendProtoVarintField(usage, 10, uint64(outText))

	var chat []byte
	chat = appendProtoBytesField(chat, 19, []byte(modelID))
	chat = appendProtoBytesField(chat, 4, usage)
	if ttftMs > 0 {
		chat = appendProtoBytesField(chat, 11, encodeTestProtoDuration(uint64(ttftMs/1000), uint64((ttftMs%1000)*1_000_000)))
	}
	if streamMs > 0 {
		chat = appendProtoBytesField(chat, 12, encodeTestProtoDuration(uint64(streamMs/1000), uint64((streamMs%1000)*1_000_000)))
	}
	return appendProtoBytesField(nil, 1, chat)
}

func drainHUDPushChan(ch <-chan string) []string {
	var out []string
	for {
		select {
		case v := <-ch:
			out = append(out, v)
		default:
			return out
		}
	}
}

func waitForHUDPush(ch <-chan string, want string, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		select {
		case v := <-ch:
			if v == want {
				return true
			}
		case <-deadline.C:
			return false
		}
	}
}

func fmtID(prefix string, i int) string {
	return prefix + "-" + string(rune('a'+i))
}

func makeStepMetadataProto(createdMs int64, toolName string) []byte {
	var meta []byte
	if createdMs > 0 {
		var tsProto []byte
		tsProto = appendProtoVarintField(tsProto, 1, uint64(createdMs/1000))
		tsProto = appendProtoVarintField(tsProto, 2, uint64((createdMs%1000)*1_000_000))
		meta = appendProtoBytesField(meta, 1, tsProto)
	}
	if toolName != "" {
		var toolProto []byte
		toolProto = appendProtoBytesField(toolProto, 1, []byte("call_"+toolName))
		toolProto = appendProtoBytesField(toolProto, 2, []byte(toolName))
		toolProto = appendProtoBytesField(toolProto, 3, []byte(`{"TargetFile":"/repo/ui.tsx"}`))
		meta = appendProtoBytesField(meta, 4, toolProto)
	}
	return meta
}

type fakeSystemCredStoreForTest struct {
	payload []byte
}

func (f fakeSystemCredStoreForTest) Capture(context.Context) (*account.SystemCredentialSnapshot, error) {
	cp := make([]byte, len(f.payload))
	copy(cp, f.payload)
	return &account.SystemCredentialSnapshot{Backend: "fake", Existed: len(cp) > 0, OriginalBytes: cp}, nil
}

func (f fakeSystemCredStoreForTest) Inject(context.Context, model.AccountInfo) error { return nil }

func (f fakeSystemCredStoreForTest) Restore(context.Context, *account.SystemCredentialSnapshot) error {
	return nil
}

func encodeTestProtoTimestampField(fieldNum int, unixMs int64) []byte {
	sec := unixMs / 1000
	nanos := (unixMs % 1000) * 1_000_000
	var inner []byte
	inner = append(inner, byte(1<<3))
	inner = binary.AppendUvarint(inner, uint64(sec))
	if nanos > 0 {
		inner = append(inner, byte(2<<3))
		inner = binary.AppendUvarint(inner, uint64(nanos))
	}
	var out []byte
	out = append(out, byte((fieldNum<<3)|2))
	out = binary.AppendUvarint(out, uint64(len(inner)))
	out = append(out, inner...)
	return out
}

func createTestSessionDBWithSteps(t *testing.T, dbPath string, blobs [][]byte, steps [][3]int64, stepMeta map[int64][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir session db dir: %v", err)
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		t.Fatalf("open session db: %v", err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, metadata BLOB)`,
		`CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("create schema: %v", err)
		}
	}
	for _, st := range steps {
		if _, err := db.Exec(`INSERT INTO steps (idx, step_type, status, metadata) VALUES (?, ?, ?, ?)`, st[0], st[1], st[2], stepMeta[st[0]]); err != nil {
			t.Fatalf("insert step %v: %v", st, err)
		}
	}
	for i, blob := range blobs {
		if _, err := db.Exec(`INSERT INTO gen_metadata (idx, data) VALUES (?, ?)`, i, blob); err != nil {
			t.Fatalf("insert gen_metadata %d: %v", i, err)
		}
	}
}
