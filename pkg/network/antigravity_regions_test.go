package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAntigravityRegionsRefresh(t *testing.T) {
	var page strings.Builder
	page.WriteString(`<h2 id="what-is-google-antigravitys-geographical-availability">Location</h2>`)
	for group := range 5 {
		fmt.Fprintf(&page, `<details><summary>Group %d (31 countries and territories)</summary><ul>`, group)
		for country := range 30 {
			fmt.Fprintf(&page, `<li>Country %d-%d</li>`, group, country)
		}
		page.WriteString(`</ul></details>`)
	}
	complete := page.String() + `<h2>Google One plans</h2><details><li>Unrelated territory</li></details>`
	body := complete
	calls := 0
	client := &http.Client{Transport: regionTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != antigravityRegionsURL || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Error("unexpected official list request")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	var cache AntigravityRegionCache
	get := func(force bool) model.AntigravityRegions { return cache.Get(context.Background(), client, force) }
	first := get(false)
	if len(first.Countries) != 150 || first.CheckedAt == 0 || first.Error != "" {
		t.Fatalf("unexpected first result: count=%d, error=%s", len(first.Countries), first.Error)
	}
	cache.lastAttempt = time.Now().Add(-time.Hour)
	get(false)
	if calls != 1 {
		t.Fatalf("fresh list was downloaded again: %d calls", calls)
	}
	body = page.String()
	failed := get(true)
	get(false)
	get(true)
	if failed.Error == "" || len(failed.Countries) != 150 || failed.CheckedAt != first.CheckedAt || calls != 2 {
		t.Fatalf("refresh discarded cached list or retried early: count=%d, calls=%d, error=%s", len(failed.Countries), calls, failed.Error)
	}
}

type regionTestTransport func(*http.Request) (*http.Response, error)

func (fn regionTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }
