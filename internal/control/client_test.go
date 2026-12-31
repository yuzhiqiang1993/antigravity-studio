package control

import (
	"net/http"
	"net/http/httptest"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/cli"
)

type handlerTransport struct{ http.Handler }

func (tr handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	tr.ServeHTTP(w, req)
	return w.Result(), nil
}

func handlerClientOptions(path string, h http.Handler) []cli.ClientOption {
	return []cli.ClientOption{WithStatePath(path), WithAutoStart(false), cli.WithTransport(handlerTransport{h})}
}
