package sessionrpc

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/statedb"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/sqliteutil"
)

const summaryTrajectorySourceField = 20

// RewriteHandoffRawSummary 重写跨端克隆后的 CascadeTrajectorySummary 原始字节：
// 1. 等长替换双 UUID（cascade_id / trajectory_id）；
// 2. 目标为共享 App/IDE/VS Code 时剥离 CLI source (field 20)；
// 3. 写入完整多目录工作区、目标 project_id 与标题。
func RewriteHandoffRawSummary(
	raw []byte,
	oldCID, newCID, oldTID, newTID string,
	workspaces []string,
	projectID, title string,
	stepCount int,
	stripCLISource bool,
) ([]byte, error) {
	if len(raw) == 0 {
		return buildMinimalHandoffRawSummary(newTID, workspaces, projectID, title, stepCount, !stripCLISource), nil
	}
	out := bytes.ReplaceAll(raw, []byte(oldCID), []byte(newCID))
	if len(oldTID) == 36 && len(newTID) == 36 {
		out = bytes.ReplaceAll(out, []byte(oldTID), []byte(newTID))
	}

	fields, err := statedb.ReadSessionProtoFields(out)
	if err != nil {
		return buildMinimalHandoffRawSummary(newTID, workspaces, projectID, title, stepCount, !stripCLISource), nil
	}
	if stripCLISource {
		filtered := make([]statedb.SessionProtoField, 0, len(fields))
		for _, f := range fields {
			if f.Number == summaryTrajectorySourceField {
				continue
			}
			filtered = append(filtered, f)
		}
		fields = filtered
	}
	if len(workspaces) > 0 || strings.TrimSpace(projectID) != "" {
		out, err = rewriteMultiWorkspaceFields(fields, workspaces, false, projectID)
		if err != nil {
			return nil, err
		}
	} else {
		var buf []byte
		for _, f := range fields {
			buf = append(buf, f.Raw...)
		}
		out = buf
	}
	if strings.TrimSpace(title) != "" {
		if renamed, err := statedb.RewriteSessionRawSummaryTitle(out, strings.TrimSpace(title)); err == nil {
			out = renamed
		}
	}
	return out, nil
}

// RewriteHandoffDatabaseMetadata 将多目录工作区与目标 project_id 写入克隆会话库的 trajectory_metadata_blob。
func RewriteHandoffDatabaseMetadata(dbPath string, workspaces []string, projectID string) error {
	if len(workspaces) == 0 && strings.TrimSpace(projectID) == "" {
		return nil
	}
	db, err := sqliteutil.Open(dbPath, sqliteutil.WriteTimeout)
	if err != nil {
		return fmt.Errorf("打开克隆会话库失败: %w", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var existing []byte
	err = tx.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&existing)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("读取 trajectory_metadata_blob 失败: %w", err)
	}
	fields, err := statedb.ReadSessionProtoFields(existing)
	if err != nil {
		return fmt.Errorf("解析 trajectory_metadata_blob 失败: %w", err)
	}
	updated, err := rewriteMultiWorkspaceFields(fields, workspaces, true, projectID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT OR REPLACE INTO trajectory_metadata_blob (id, data) VALUES ('main', ?)", updated); err != nil {
		return fmt.Errorf("写入 trajectory_metadata_blob 失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = db.Close()
	now := time.Now()
	_ = os.Chtimes(dbPath, now, now)
	return nil
}

func rewriteMultiWorkspaceFields(fields []statedb.SessionProtoField, workspaces []string, metadata bool, projectID string) ([]byte, error) {
	codec := &statedb.ProtobufCodec{}
	workspaceField := summaryWorkspaceField
	if metadata {
		workspaceField = metadataWorkspaceField
	}
	cleanDirs := normalizeHandoffDirs(workspaces)
	projectID = strings.TrimSpace(projectID)

	var result []byte
	seenMetadata := false
	for _, f := range fields {
		if f.WireType != 2 {
			result = append(result, f.Raw...)
			continue
		}
		switch {
		case len(cleanDirs) > 0 && f.Number == workspaceField:
			continue
		case metadata && len(cleanDirs) > 0 && f.Number == metadataURIField:
			continue
		case metadata && f.Number == metadataProjectField && (projectID != "" || string(f.Bytes) == "outside-of-project"):
			continue
		case metadata && f.Number == metadataEnvironmentField && projectID != "":
			continue
		case !metadata && f.Number == summaryMetadataField:
			nested, err := statedb.ReadSessionProtoFields(f.Bytes)
			if err != nil {
				return nil, err
			}
			data, err := rewriteMultiWorkspaceFields(nested, cleanDirs, true, projectID)
			if err != nil {
				return nil, err
			}
			result = append(result, codec.EncodeLengthDelimited(summaryMetadataField, data)...)
			seenMetadata = true
		default:
			result = append(result, f.Raw...)
		}
	}

	for _, dir := range cleanDirs {
		uri := toWorkspaceFileURI(dir)
		result = append(result, codec.EncodeLengthDelimited(workspaceField, buildWorkspaceInfoBytes(uri, existingDirectory(dir)))...)
	}
	if metadata {
		for _, dir := range cleanDirs {
			result = append(result, codec.EncodeStringField(metadataURIField, toWorkspaceFileURI(dir))...)
		}
		if projectID != "" {
			result = append(result, codec.EncodeStringField(metadataProjectField, projectID)...)
		}
	} else if !seenMetadata {
		metaBytes, err := rewriteMultiWorkspaceFields(nil, cleanDirs, true, projectID)
		if err != nil {
			return nil, err
		}
		result = append(result, codec.EncodeLengthDelimited(summaryMetadataField, metaBytes)...)
	}
	return result, nil
}

func buildMinimalHandoffRawSummary(newTID string, workspaces []string, projectID, title string, stepCount int, isCLI bool) []byte {
	codec := &statedb.ProtobufCodec{}
	var out []byte
	if strings.TrimSpace(title) != "" {
		out = append(out, codec.EncodeStringField(1, strings.TrimSpace(title))...)
	}
	if stepCount > 0 {
		out = append(out, codec.EncodeVarintField(2, uint64(stepCount))...)
	}
	if newTID != "" {
		out = append(out, codec.EncodeStringField(4, newTID)...)
	}
	out = append(out, codec.EncodeVarintField(5, 1)...)
	if wsBytes, err := rewriteMultiWorkspaceFields(nil, workspaces, false, projectID); err == nil {
		out = append(out, wsBytes...)
	}
	if isCLI {
		out = append(out, codec.EncodeVarintField(summaryTrajectorySourceField, 17)...)
	}
	return out
}

func normalizeHandoffDirs(workspaces []string) []string {
	seen := make(map[string]bool, len(workspaces))
	out := make([]string, 0, len(workspaces))
	for _, raw := range workspaces {
		dir := sanitizeSessionWorkspacePath(raw)
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		out = append(out, dir)
	}
	return out
}
