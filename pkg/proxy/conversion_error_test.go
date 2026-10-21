package proxy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestConvertNonStreamClassifiesMalformedUpstreamResponse(t *testing.T) {
	_, _, err := ConvertNonStream(
		[]byte("{"),
		model.ProtocolOpenAIChatCompletions,
		DownstreamGemini,
		false,
		"model",
	)
	if err == nil {
		t.Fatal("expected malformed upstream response to fail conversion")
	}
	if got := conversionFailureSource(err); got != "UPSTREAM_PROTOCOL" {
		t.Fatalf("conversion failure source = %q, want UPSTREAM_PROTOCOL", got)
	}
}

func TestConvertStreamClassifiesMalformedUpstreamFrame(t *testing.T) {
	_, err := ConvertStream(
		httptest.NewRecorder(),
		strings.NewReader(`data: {not-json}

		`),
		model.ProtocolOpenAIChatCompletions,
		DownstreamGemini,
		false,
		"model",
		nil,
	)
	if err == nil {
		t.Fatal("expected malformed upstream frame to fail conversion")
	}
	if got := conversionFailureSource(err); got != "UPSTREAM_PROTOCOL" {
		t.Fatalf("conversion failure source = %q, want UPSTREAM_PROTOCOL", got)
	}
}

func TestConvertStreamClassifiesDownstreamWriteFailure(t *testing.T) {
	writer := failingResponseWriter{err: errors.New("client disconnected")}
	_, err := ConvertStream(
		writer,
		strings.NewReader(`data: {"choices":[{"index":0,"delta":{"content":"hi"}}]}

		`),
		model.ProtocolOpenAIChatCompletions,
		DownstreamGemini,
		false,
		"model",
		nil,
	)
	if err == nil {
		t.Fatal("expected downstream write to fail")
	}
	if got := conversionFailureSource(err); got != "DOWNSTREAM_TRANSPORT" {
		t.Fatalf("conversion failure source = %q, want DOWNSTREAM_TRANSPORT", got)
	}
}

type failingResponseWriter struct {
	err error
}

func (w failingResponseWriter) Header() http.Header       { return make(http.Header) }
func (w failingResponseWriter) WriteHeader(int)           {}
func (w failingResponseWriter) Write([]byte) (int, error) { return 0, w.err }
func (w failingResponseWriter) Flush()                    {}

func TestConvertStreamClassifiesInterruptedUpstreamRead(t *testing.T) {
	readErr := errors.New("connection reset")
	_, err := ConvertStream(
		httptest.NewRecorder(),
		failingReader{err: readErr},
		model.ProtocolOpenAIChatCompletions,
		DownstreamGemini,
		false,
		"model",
		nil,
	)
	if err == nil {
		t.Fatal("expected interrupted upstream stream to fail")
	}
	if got := conversionFailureSource(err); got != "UPSTREAM_TRANSPORT" {
		t.Fatalf("conversion failure source = %q, want UPSTREAM_TRANSPORT", got)
	}
}

func TestUnclassifiedConversionFailureDefaultsToStudioAdapter(t *testing.T) {
	if got := conversionFailureSource(errors.New("encode failed")); got != "STUDIO_ADAPTER" {
		t.Fatalf("conversion failure source = %q, want STUDIO_ADAPTER", got)
	}
}
