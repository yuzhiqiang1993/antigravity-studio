package requestctx

import (
	"strings"
	"testing"
)

func BenchmarkRequestPurpose(b *testing.B) {
	const id = "agent/11111111-1111-1111-1111-111111111111/42"
	const key = `"requestId":"` + id + `"`
	text := strings.Repeat("Please analyze the current application and the latest changes. 0123456789. ", 900)
	payload := `"request":{"contents":[{"role":"user","parts":[{"text":"` + text + `"}]}]}`
	history := strings.Repeat(`{"role":"user","parts":[{"text":"How to change a request? ' ' 请看一下这两处的区别，并说明改动的作用"}]},`, 470)
	for _, tc := range []struct {
		name, input string
		hasStep     bool
	}{
		{"small", `{` + key + `,"request":{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}}`, true},
		{"agent", `{` + key + "," + payload + `}`, true},
		{"late", `{` + payload + "," + key + `}`, true},
		{"history", `{` + key + `,"request":{"contents":[` + history + `{"role":"user","parts":[{"text":"hello"}]}]}}`, true},
		{"chat", `{"messages":[{"role":"user","content":"` + text + `"}]}`, false},
		{"image", `{"request":{"contents":[{"role":"user","parts":[{"inlineData":{"data":"` + strings.Repeat("A", 256<<10) + `"}}]}]}}`, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			body := []byte(tc.input)
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for b.Loop() {
				r := DetectRequestPurpose(body, "", "")
				if r.CompressionState != CompressionStateNone || tc.hasStep && (r.StepNumber == nil || *r.StepNumber != 42) {
					b.Fatal(r)
				}
			}
		})
	}
}
