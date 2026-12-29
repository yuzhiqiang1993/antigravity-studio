package proxy

import (
	"bytes"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestPassthroughKeepsExplicitCacheKeys(t *testing.T) {
	for _, key := range []string{`"caller"`, `null`, `""`} {
		body := []byte(`{"prompt_cache_key":` + key + `,"input":"hi"}`)
		if got := rewritePassthroughFields(body, "", "generated"); !bytes.Equal(got, body) {
			t.Fatalf("body changed to %s", got)
		}
	}
}

func TestPromptCacheOptInKeepsAuxiliaryRequestsIsolated(t *testing.T) {
	p := byokPipeline{
		in:    byokForwardInput{isAuxTask: true, prepared: byokPrepared{sessionID: "private-session"}},
		route: &byok.BYOKRoute{Provider: model.Provider{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, SendPromptCacheKey: true}},
	}
	req := &codec.NeutralRequest{}
	p.applyStabilityAndReplay(req)
	body, err := codec.BuildOpenAIChatRequestBody(req, nil, nil)
	if err != nil || bytes.Contains(body, []byte("prompt_cache_key")) {
		t.Fatalf("auxiliary cache key leaked: %s, %v", body, err)
	}
}
