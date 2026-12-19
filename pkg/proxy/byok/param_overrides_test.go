package byok

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func BenchmarkBYOKParameterOverrides(b *testing.B) {
	body := []byte(`{"model":"model","messages":[{"role":"user","content":"` + strings.Repeat("sample ", 4096) + `"}],"extra_body":{"metadata":{"project":"sample"}},"metadata":{"session":"test"},"temperature":0.6,"max_tokens":4096,"top_p":0.9}`)
	exec := &codec.ResolvedExecution{Provider: model.Provider{Protocol: model.ProtocolOpenAIChatCompletions}, Variant: model.ModelRouteVariant{Fast: true}}
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		fields := ExtractParameterOverrides(body)
		exec.Temperature, exec.MaxTokens, exec.TopP, exec.ExtraBody = fields.Temperature, fields.MaxTokens, fields.TopP, fields.ExtraBody
		if len(ApplyParamOverrides(body, exec, nil)) <= len(body) {
			b.Fatal("missing merged parameters")
		}
	}
}

func TestExtraBodyPreservesOpaqueValuesAndProtectsProtocol(t *testing.T) {
	raw := []byte(`{"model":"original","messages":[{"role":"user","content":"keep"}],"metadata":{"sequence":9007199254740993,"nested":{"name":"keep"}},"extra_body":{"messages":[],"model":"bad","authorization":"bad","metadata":{"nested":{"flag":false}},"service_tier":"default"}}`)
	request := ExtractParameterOverrides(raw)
	exec := &codec.ResolvedExecution{Provider: model.Provider{Protocol: model.ProtocolOpenAIResponses}, Variant: model.ModelRouteVariant{Fast: true}, ExtraBody: request.ExtraBody}
	out := jsonwire.ParseObject(ApplyParamOverrides(raw, exec, nil))
	if out.FirstString("model") != "original" || len(out.Array("messages")) != 1 || out["authorization"] != nil ||
		out.FirstString("service_tier") != "priority" || out.Object("extra_body")["service_tier"] != nil {
		t.Fatal("service tier or protected fields overridden")
	}
	metadata := out.Object("metadata")
	nested := metadata.Object("nested")
	if string(metadata["sequence"]) != "9007199254740993" || nested.FirstString("name") != "keep" || string(nested["flag"]) != "false" {
		t.Fatal("nested metadata lost in merge")
	}
}
