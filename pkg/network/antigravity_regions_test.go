package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	client := &http.Client{Transport: networkTestTransport(func(req *http.Request) (*http.Response, error) {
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

func TestParseAntigravityRegionsResilience(t *testing.T) {
	buildGroups := func(withCount bool, lag int) string {
		var b strings.Builder
		for group := range 5 {
			if withCount {
				fmt.Fprintf(&b, `<details><summary>Group %d (%d countries and territories)</summary><p>Note</p><div><ul>`, group, 30+lag)
			} else {
				fmt.Fprintf(&b, `<details><summary>Group %d</summary><ul>`, group)
			}
			for country := range 30 {
				if group == 0 && country == 0 {
					b.WriteString(`<li>United States</li>`)
				} else {
					fmt.Fprintf(&b, `<li>Country %d-%d</li>`, group, country)
				}
			}
			b.WriteString(`</ul>`)
			if withCount {
				b.WriteString(`</div>`)
			}
			b.WriteString(`</details>`)
		}
		return b.String()
	}

	t.Run("nested h3 heading with aside and count lag", func(t *testing.T) {
		doc := `<h2 id="geographical-availability">Geographical availability</h2>` +
			`<h3 id="what-is-google-antigravitys-geographical-availability">What is Google Antigravity’s geographical availability?</h3>` +
			`<aside><ul><li>Not a country</li></ul></aside>` +
			buildGroups(true, 2) +
			`<h3 id="why-am-i-ineligible-for-a-google-one-ai-plan">Why am I ineligible?</h3><details><summary>Other</summary><li>Unrelated</li></details>`
		countries, err := parseAntigravityRegions(strings.NewReader(doc))
		if err != nil || len(countries) != 150 || MatchAntigravityRegion("US", "United States", countries) != model.RegionStatusListed {
			t.Fatalf("nested h3 parse failed: len=%d err=%v", len(countries), err)
		}
	})

	t.Run("fallback without recognizable heading ignores sidebar details", func(t *testing.T) {
		doc := `<nav><details><summary>Editors</summary><ul><li>Docs</li></ul></details></nav>` +
			`<main><div class="faq-title">Where does it work?</div>` +
			buildGroups(true, 0) +
			`</main>`
		countries, err := parseAntigravityRegions(strings.NewReader(doc))
		if err != nil || len(countries) != 150 {
			t.Fatalf("details fallback parse failed: len=%d err=%v", len(countries), err)
		}
	})

	t.Run("section without count or details stops before unsupported subheading", func(t *testing.T) {
		doc := `<main><h4>Supported countries and territories</h4>` +
			`<aside><ul><li>Ignored aside item</li></ul></aside>` +
			buildGroups(false, 0) +
			`<h5>Unsupported regions</h5><ul><li>Blockedland</li></ul></main>`
		countries, err := parseAntigravityRegions(strings.NewReader(doc))
		if err != nil || len(countries) != 150 {
			t.Fatalf("plain section parse failed: len=%d err=%v", len(countries), err)
		}
		if MatchAntigravityRegion("BL", "Blockedland", countries) != model.RegionStatusUnlisted {
			t.Fatal("excluded subheading leaked into supported countries")
		}
	})

	t.Run("rejects severely truncated counted group", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`<h2 id="geographical-availability">Geographical availability</h2>`)
		for group := range 4 {
			fmt.Fprintf(&b, `<details><summary>Group %d (40 countries and territories)</summary><ul>`, group)
			for i := range 40 {
				fmt.Fprintf(&b, `<li>Country %d-%d</li>`, group, i)
			}
			b.WriteString(`</ul></details>`)
		}
		b.WriteString(`<details><summary>Group 4 (30 countries and territories)</summary><ul>`)
		for i := range 10 {
			fmt.Fprintf(&b, `<li>Partial %d</li>`, i)
		}
		b.WriteString(`</ul></details><h2>Next</h2>`)
		if _, err := parseAntigravityRegions(strings.NewReader(b.String())); err == nil {
			t.Fatal("expected truncated counted group to be rejected")
		}
	})
}
