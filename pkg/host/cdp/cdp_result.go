package cdp

import "encoding/json"

type installResult struct {
	ExceptionDetails *struct {
		Text string `json:"text"`
	} `json:"exceptionDetails"`
}

type documentResult struct {
	Result struct {
		Value struct {
			HUDURL    string `json:"hudURL"`
			HasFooter bool   `json:"hasFooter"`
		} `json:"value"`
	} `json:"result"`
}

type frameTreeResult struct {
	FrameTree struct {
		Frame cdpRootFrame `json:"frame"`
	} `json:"frameTree"`
}

type targetsResult struct {
	TargetInfos []cdpTargetInfo `json:"targetInfos"`
}

type attachResult struct {
	SessionID string `json:"sessionId"`
}

type cdpDecoder func(json.RawMessage) error

// 仅解码当前调用期待的返回结构，空结果和无需回包的命令不构造响应对象。
func decodeCDP[T installResult | documentResult | frameTreeResult | targetsResult | attachResult](out *T) cdpDecoder {
	return func(raw json.RawMessage) error { return json.Unmarshal(raw, out) }
}
