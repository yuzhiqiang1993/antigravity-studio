package sessionrpc

import "github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/statedb"

const (
	summaryWorkspaceField    = 9
	summaryMetadataField     = 17
	metadataWorkspaceField   = 1
	metadataURIField         = 7
	metadataProjectField     = 18
	metadataEnvironmentField = 19
)

// 摘要和元数据各保留一个工作区。每个已有的元数据块单独改写，保留原有顺序和未知字段。
func scopedWorkspaceFields(fields []statedb.SessionProtoField, uri, dir string, metadata bool, projectID ...string) ([]byte, error) {
	codec := &statedb.ProtobufCodec{}
	workspaceField := summaryWorkspaceField
	if metadata {
		workspaceField = metadataWorkspaceField
	}

	var result []byte
	var seenWorkspace, seenURI, seenMetadata bool
	for _, f := range fields {
		if f.WireType != 2 {
			result = append(result, f.Raw...)
			continue
		}
		switch {
		case f.Number == workspaceField:
			if seenWorkspace {
				continue
			}
			info, err := rewriteWorkspaceInfo(f.Bytes, uri, dir)
			if err != nil {
				return nil, err
			}
			result = append(result, codec.EncodeLengthDelimited(workspaceField, info)...)
			seenWorkspace = true
		case !metadata && f.Number == summaryMetadataField:
			nested, err := statedb.ReadSessionProtoFields(f.Bytes)
			if err != nil {
				return nil, err
			}
			data, err := scopedWorkspaceFields(nested, uri, dir, true, projectID...)
			if err != nil {
				return nil, err
			}
			result = append(result, codec.EncodeLengthDelimited(summaryMetadataField, data)...)
			seenMetadata = true
		case metadata && f.Number == metadataURIField:
			if !seenURI {
				result = append(result, codec.EncodeStringField(metadataURIField, uri)...)
				seenURI = true
			}
		case metadata && f.Number == metadataProjectField && (len(projectID) > 0 || string(f.Bytes) == "outside-of-project"):
			// 显式迁移替换所有旧项目；未指定项目时只清理游离标记。
			continue
		case metadata && f.Number == metadataEnvironmentField && len(projectID) > 0:
			continue
		default:
			result = append(result, f.Raw...)
		}
	}
	if !seenWorkspace {
		result = append(result, codec.EncodeLengthDelimited(workspaceField, buildWorkspaceInfoBytes(uri, dir))...)
	}
	if metadata {
		if !seenURI {
			result = append(result, codec.EncodeStringField(metadataURIField, uri)...)
		}
		if len(projectID) > 0 && projectID[0] != "" {
			result = append(result, codec.EncodeStringField(metadataProjectField, projectID[0])...)
		}
	} else if !seenMetadata {
		data, err := scopedWorkspaceFields(nil, uri, dir, true, projectID...)
		if err != nil {
			return nil, err
		}
		result = append(result, codec.EncodeLengthDelimited(summaryMetadataField, data)...)
	}
	return result, nil
}

// 用新工作区覆盖已知字段，旧 Git 消息中未识别的字段按原始字节回填。
func rewriteWorkspaceInfo(raw []byte, uri, dir string) ([]byte, error) {
	fields, err := statedb.ReadSessionProtoFields(raw)
	if err != nil {
		return nil, err
	}
	data := buildWorkspaceInfoBytes(uri, dir)
	codec := &statedb.ProtobufCodec{}
	for _, field := range fields {
		if field.WireType != 2 || field.Number < 1 || field.Number > 4 {
			data = append(data, field.Raw...)
			continue
		}
		if field.Number != 3 {
			continue
		}
		git, err := statedb.ReadSessionProtoFields(field.Bytes)
		if err != nil {
			return nil, err
		}
		var unknown []byte
		for _, g := range git {
			if (g.Number != 1 && g.Number != 2) || g.WireType != 2 {
				unknown = append(unknown, g.Raw...)
			}
		}
		if len(unknown) > 0 {
			data = append(data, codec.EncodeLengthDelimited(field.Number, unknown)...)
		}
	}
	return data, nil
}
