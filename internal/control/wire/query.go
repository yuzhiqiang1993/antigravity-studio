package wire

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
)

func SplitComma(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if item := strings.TrimSpace(part); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func ValidModelQuery(q url.Values) bool {
	query := strings.TrimSpace(q.Get("query"))
	return len(q) == 0 || len(q) == 1 && len(q["query"]) == 1 && query != "" && utf8.RuneCountInString(query) <= 128
}

type UsageOptions struct {
	Days  int    `json:"days"`
	Model string `json:"model,omitempty"`
	Host  string `json:"host,omitempty"`
}

// 保留服务商命名空间和 #fast 等档位，禁止回显路径、邮箱或自由文本。
var usageModelPattern = regexp.MustCompile(`^[\pL\pN_][\pL\pN_+#.:-]*(/[\pL\pN_][\pL\pN_+#.:-]*)*(@default|@[0-9]{8})?$`)

func ValidUsageModel(id string) bool {
	return len(id) <= 256 && !strings.Contains(id, ":/") && usageModelPattern.MatchString(id) && redact.ModelLabel(id) != ""
}

func ParseUsageOptions(q url.Values) (UsageOptions, error) {
	opts := UsageOptions{Days: 7}
	for key, values := range q {
		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			return opts, errors.New("筛选条件不能为空或重复")
		}
		v := strings.TrimSpace(values[0])
		switch key {
		case "days":
			if v != "1" && v != "7" && v != "30" {
				return opts, errors.New("days 仅支持 1、7 或 30")
			}
			opts.Days, _ = strconv.Atoi(v)
		case "host":
			opts.Host = strings.ToLower(v)
			switch opts.Host {
			case "app", "ide", "vscode", "cli":
			default:
				return opts, errors.New("host 仅支持 app、ide、vscode 或 cli")
			}
		case "model":
			if !ValidUsageModel(v) || strings.EqualFold(v, "all") {
				return opts, errors.New("请传入具体模型 ID，查询全部模型时省略 model")
			}
			opts.Model = v
		default:
			return opts, errors.New("仅支持 days、model 和 host 筛选")
		}
	}
	return opts, nil
}
