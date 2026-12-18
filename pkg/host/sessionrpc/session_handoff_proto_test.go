package sessionrpc

import (
	"bytes"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"
)

func TestRewriteHandoffRawSummaryStripsCLISourceAndWritesMultiWorkspaces(t *testing.T) {
	oldCID := "11111111-1111-4111-8111-111111111111"
	newCID := "33333333-3333-4333-8333-333333333333"
	oldTID := "22222222-2222-4222-8222-222222222222"
	newTID := "44444444-4444-4444-8444-444444444444"

	codec := &statedb.ProtobufCodec{}
	var src []byte
	src = append(src, codec.EncodeStringField(1, "Old CLI Title")...)
	src = append(src, codec.EncodeVarintField(2, 6)...)
	src = append(src, codec.EncodeStringField(4, oldTID)...)
	src = append(src, codec.EncodeVarintField(summaryTrajectorySourceField, 17)...)

	dirA := t.TempDir()
	dirB := t.TempDir()
	updated, err := RewriteHandoffRawSummary(src, oldCID, newCID, oldTID, newTID, []string{dirA, dirB}, "proj-multi-123", "Handoff Title", 6, true)
	if err != nil {
		t.Fatalf("RewriteHandoffRawSummary: %v", err)
	}

	fields, err := statedb.ReadSessionProtoFields(updated)
	if err != nil {
		t.Fatalf("parse updated summary: %v", err)
	}
	wsCount := 0
	var gotTitle, gotTID string
	for _, f := range fields {
		if f.Number == summaryTrajectorySourceField {
			t.Fatalf("expected CLI source field 20 to be stripped")
		}
		if f.Number == 1 {
			gotTitle = string(f.Bytes)
		}
		if f.Number == 4 {
			gotTID = string(f.Bytes)
		}
		if f.Number == summaryWorkspaceField {
			wsCount++
		}
	}
	if gotTitle != "Handoff Title" || gotTID != newTID || wsCount != 2 {
		t.Fatalf("unexpected rewritten fields: title=%q tid=%q wsCount=%d", gotTitle, gotTID, wsCount)
	}
	if !bytes.Contains(updated, []byte("proj-multi-123")) {
		t.Fatalf("expected target project_id embedded in summary metadata")
	}
}
