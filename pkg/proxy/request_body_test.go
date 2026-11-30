package proxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/iotest"
)

func TestLargeRequestReadErrorReleasesSlot(t *testing.T) {
	s := &Server{largeBodySem: make(chan struct{}, maxConcurrentLargeBodies)}
	req := httptest.NewRequest(http.MethodPost, "/", iotest.ErrReader(io.ErrUnexpectedEOF))
	req.ContentLength = largeBodyThresholdBytes + 1

	_, _, err := s.readBoundedRequestBody(req)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
	if held := len(s.largeBodySem); held != 0 {
		t.Fatalf("large body slots held after read error = %d, want 0", held)
	}
}
