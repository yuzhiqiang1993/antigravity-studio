package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// encodeTimestampMsg 按照 google.protobuf.Timestamp 编码 (field 1: seconds, field 2: nanos)
func encodeTimestampMsg(seconds int64, nanos int64) []byte {
	var buf []byte
	// field 1 (varint): tag = 1<<3 | 0 = 8
	buf = append(buf, 0x08)
	buf = appendVarint(buf, uint64(seconds))
	if nanos > 0 {
		// field 2 (varint): tag = 2<<3 | 0 = 16
		buf = append(buf, 0x10)
		buf = appendVarint(buf, uint64(nanos))
	}
	return buf
}

// encodeUsageMsg 按照 ModelUsageStats 编码
func encodeUsageMsg(input, output, cacheRead, cacheWrite, reasoning int64, respID string) []byte {
	var buf []byte
	// field 2 (input): tag = 2<<3 | 0 = 16
	buf = append(buf, 0x10)
	buf = appendVarint(buf, uint64(input))

	// field 10 (response output): tag = 10<<3 | 0 = 80
	buf = append(buf, 0x50)
	buf = appendVarint(buf, uint64(output))

	// field 5 (cacheRead): tag = 5<<3 | 0 = 40
	buf = append(buf, 0x28)
	buf = appendVarint(buf, uint64(cacheRead))

	// field 4 (cacheWrite): tag = 4<<3 | 0 = 32
	buf = append(buf, 0x20)
	buf = appendVarint(buf, uint64(cacheWrite))

	// field 9 (reasoning): tag = 9<<3 | 0 = 72
	buf = append(buf, 0x48)
	buf = appendVarint(buf, uint64(reasoning))

	// field 11 (responseId): tag = 11<<3 | 2 = 90
	if respID != "" {
		buf = append(buf, 0x5a)
		buf = appendVarint(buf, uint64(len(respID)))
		buf = append(buf, []byte(respID)...)
	}
	return buf
}

func appendVarint(buf []byte, v uint64) []byte {
	for v >= 0x80 {
		buf = append(buf, byte(v|0x80))
		v >>= 7
	}
	buf = append(buf, byte(v))
	return buf
}

func appendLengthDelim(buf []byte, fieldNum int, data []byte) []byte {
	tag := (fieldNum << 3) | 2
	buf = appendVarint(buf, uint64(tag))
	buf = appendVarint(buf, uint64(len(data)))
	buf = append(buf, data...)
	return buf
}

// TestCanonicalModelIdentityRegression 确保没有任何模型显示为 MODEL_PLACEHOLDER 内部代号或包含未处理的内部后缀
func TestCanonicalModelIdentityRegression(t *testing.T) {
	paths := NewAppDataPaths()
	pricing := NewPricingCatalog(paths)
	repo := NewUsageRepository(paths, pricing)
	stats, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats failed: %v", err)
	}

	for _, m := range stats.ModelBuckets {
		if strings.Contains(strings.ToUpper(m.ID), "MODEL_PLACEHOLDER") {
			t.Errorf("Model.ID contains placeholder code: %s", m.ID)
		}
		if strings.Contains(strings.ToUpper(m.DisplayName), "MODEL_PLACEHOLDER") {
			t.Errorf("Model.DisplayName contains placeholder code: %s", m.DisplayName)
		}
		if strings.HasSuffix(m.DisplayName, "-n") || strings.HasSuffix(m.DisplayName, "-thinking") {
			t.Errorf("Model.DisplayName has raw internal suffix: %s", m.DisplayName)
		}
		if strings.HasPrefix(m.DisplayName, "workbuddy-ai/") {
			t.Errorf("Model.DisplayName has raw provider prefix: %s", m.DisplayName)
		}
	}
}

func TestConversationReader_ExtractsAccurateTimestamps(t *testing.T) {
	tempDir := t.TempDir()
	convoID := "test-convo-uuid-1234"
	convDir := filepath.Join(tempDir, "conversations")
	brainDir := filepath.Join(tempDir, "brain", convoID)
	if err := os.MkdirAll(convDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(brainDir, 0755); err != nil {
		t.Fatal(err)
	}

	// 写入 custom-meta.json 验证标题与 vscode 识别
	customMeta := `{"customTitle":"测试智能会话","hostClient":"vscode"}`
	if err := os.WriteFile(filepath.Join(brainDir, "custom-meta.json"), []byte(customMeta), 0644); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(convDir, convoID+".db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE steps (idx integer primary key, metadata blob);
		CREATE TABLE gen_metadata (idx integer primary key, data blob);
	`)
	if err != nil {
		t.Fatal(err)
	}

	// 1. 在 steps 表中插入一条带真实时间戳与 usage 的记录
	stepTs := time.Date(2026, 9, 15, 14, 30, 0, 0, time.UTC).Unix()
	stepTsBytes := encodeTimestampMsg(stepTs, 0)
	stepUsageBytes := encodeUsageMsg(100, 50, 20, 10, 5, "resp-step-1")
	var stepMeta []byte
	stepMeta = appendLengthDelim(stepMeta, 1, stepTsBytes)       // field 1 = timestamp
	stepMeta = appendLengthDelim(stepMeta, 12, []byte("step-uuid-1")) // field 12 = stepId
	stepMeta = appendLengthDelim(stepMeta, 9, stepUsageBytes)   // field 9 = usage

	_, err = db.Exec("INSERT INTO steps (idx, metadata) VALUES (1, ?)", stepMeta)
	if err != nil {
		t.Fatal(err)
	}

	// 2. 在 gen_metadata 表中插入一条记录：
	// chatModel 包含 field 9 timeBytes -> field 4 timestampBytes
	genTs := time.Date(2026, 9, 15, 14, 35, 0, 0, time.UTC).Unix()
	genTsBytes := encodeTimestampMsg(genTs, 0)
	var timeMsg []byte
	timeMsg = appendLengthDelim(timeMsg, 4, genTsBytes) // timeMsg.field 4 = timestamp

	genUsageBytes := encodeUsageMsg(200, 80, 0, 0, 0, "resp-gen-1")
	var chatModel []byte
	chatModel = appendLengthDelim(chatModel, 4, genUsageBytes)                      // field 4 = usage
	chatModel = appendLengthDelim(chatModel, 9, timeMsg)                           // field 9 = timeMsg
	chatModel = appendLengthDelim(chatModel, 19, []byte("gemini-2.5-pro"))         // field 19 = model
	chatModel = appendLengthDelim(chatModel, 21, []byte("Gemini 2.5 Pro"))         // field 21 = displayName

	var topBlob []byte
	topBlob = appendLengthDelim(topBlob, 1, chatModel) // field 1 = chatModel
	topBlob = appendLengthDelim(topBlob, 4, []byte("step-uuid-1")) // field 4 = topStepId

	_, err = db.Exec("INSERT INTO gen_metadata (idx, data) VALUES (1, ?)", topBlob)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	entries, title, err := ReadConversationEntries(dbPath, convoID, "standalone")
	if err != nil {
		t.Fatalf("ReadConversationEntries failed: %v", err)
	}

	if title != "测试智能会话" {
		t.Errorf("title = %q, want '测试智能会话'", title)
	}

	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}

	// 验证 gen_metadata 提取出的时间戳是否为 2026-09-15 14:35:00
	var genEntry *ParsedEntry
	var stepEntry *ParsedEntry
	for i := range entries {
		if entries[i].ResponseID == "resp-gen-1" {
			genEntry = &entries[i]
		}
		if entries[i].ResponseID == "resp-step-1" {
			stepEntry = &entries[i]
		}
	}

	if genEntry == nil {
		t.Fatal("missing genEntry resp-gen-1")
	}
	expectedGenMillis := genTs * 1000
	if genEntry.EpochMillis != expectedGenMillis {
		t.Errorf("genEntry EpochMillis = %d, want %d", genEntry.EpochMillis, expectedGenMillis)
	}
	if genEntry.AppSource != "vscode" {
		t.Errorf("genEntry AppSource = %q, want 'vscode'", genEntry.AppSource)
	}
	if genEntry.ModelID != "gemini-2.5-pro" {
		t.Errorf("genEntry ModelID = %q, want 'gemini-2.5-pro'", genEntry.ModelID)
	}

	if stepEntry == nil {
		t.Fatal("missing stepEntry resp-step-1")
	}
	expectedStepMillis := stepTs * 1000
	if stepEntry.EpochMillis != expectedStepMillis {
		t.Errorf("stepEntry EpochMillis = %d, want %d", stepEntry.EpochMillis, expectedStepMillis)
	}
}
