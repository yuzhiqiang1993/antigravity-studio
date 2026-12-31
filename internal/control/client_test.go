package control

import (
	"net/http"
	"net/http/httptest"
)

type handlerTransport struct{ http.Handler }

func (tr handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	tr.ServeHTTP(w, req)
	return w.Result(), nil
}

func handlerClientOptions(path string, h http.Handler) []ClientOption {
	return []ClientOption{WithStatePath(path), WithAutoStart(false), WithTransport(handlerTransport{h})}
}
