package cdp

import "encoding/json"

type mockTargetInfo struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	URL      string `json:"url"`
}

func (t mockCDPTarget) info() mockTargetInfo {
	return mockTargetInfo{TargetID: t.TargetID, Type: t.Type, URL: t.URL}
}

type mockFrame struct {
	ID             string `json:"id"`
	LoaderID       string `json:"loaderId"`
	SecurityOrigin string `json:"securityOrigin"`
	URL            string `json:"url"`
}
type mockFrameNode struct {
	Frame mockFrame `json:"frame"`
}
type mockValue struct {
	Value json.RawMessage `json:"value"`
}

func (t mockCDPTarget) documentValue() *mockValue {
	raw, _ := json.Marshal(struct {
		URL    string `json:"hudURL"`
		Footer bool   `json:"hasFooter"`
	}{t.URL, t.HasComposerFooter})
	return &mockValue{Value: raw}
}

type mockResult struct {
	ExceptionDetails map[string]string `json:"exceptionDetails,omitempty"`
	FrameTree        *mockFrameNode    `json:"frameTree,omitempty"`
	Result           *mockValue        `json:"result,omitempty"`
	SessionID        string            `json:"sessionId,omitempty"`
	TargetInfos      *[]mockTargetInfo `json:"targetInfos,omitempty"`
}
type mockResponse struct {
	Error  *cdpRPCError `json:"error,omitempty"`
	ID     int64        `json:"id"`
	Result *mockResult  `json:"result,omitempty"`
}

func mockFailure(id int64, code int, message string) mockResponse {
	return mockResponse{ID: id, Error: &cdpRPCError{Code: code, Message: message}}
}

type mockBinding struct {
	ExecutionContextID int64  `json:"executionContextId,omitempty"`
	Name               string `json:"name"`
	Payload            string `json:"payload"`
}

type mockTargetParams struct {
	SessionID string          `json:"sessionId,omitempty"`
	TargetID  string          `json:"targetId,omitempty"`
	Target    *mockTargetInfo `json:"targetInfo,omitempty"`
}

func mockEvent(method, sessionID string, params json.RawMessage) []byte {
	data, _ := json.Marshal(cdpWireMessage{Method: method, SessionID: sessionID, Params: params})
	return data
}

func mockFrameTree(frameID, rawURL string) mockResult {
	return mockResult{FrameTree: &mockFrameNode{Frame: mockFrame{ID: frameID, URL: rawURL, LoaderID: "loader-" + frameID, SecurityOrigin: mockDocumentOrigin(rawURL)}}}
}
