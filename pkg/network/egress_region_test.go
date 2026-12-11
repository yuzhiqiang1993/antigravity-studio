package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseGoogleTermsCountry(t *testing.T) {
	cases := []struct {
		name     string
		html     string
		wantCode string
		wantName string
	}{
		{
			name:     "link markup Japan",
			html:     `<a jsaction="click:IPbaae">Country version:</a> Japan</p>`,
			wantCode: "JP",
			wantName: "Japan",
		},
		{
			name:     "link markup United States",
			html:     `<a role="button">Country version:</a> United States</p>`,
			wantCode: "US",
			wantName: "United States",
		},
		{
			name:     "China restricted",
			html:     `<span>Country version:</a> China</span>`,
			wantCode: "CN",
			wantName: "China",
		},
		{
			name:     "Hong Kong restricted",
			html:     `Country version: Hong Kong`,
			wantCode: "HK",
			wantName: "Hong Kong",
		},
		{
			name:     "unknown country preserves name",
			html:     `Country version:</a> Andorra</p>`,
			wantCode: "",
			wantName: "Andorra",
		},
		{
			name:     "missing marker",
			html:     `<html><body>No version here</body></html>`,
			wantCode: "",
			wantName: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotCode, gotName := ParseGoogleTermsCountry(tc.html)
			if gotCode != tc.wantCode || gotName != tc.wantName {
				t.Fatalf("ParseGoogleTermsCountry() = (%q, %q), want (%q, %q)", gotCode, gotName, tc.wantCode, tc.wantName)
			}
		})
	}
}

func TestDetectEgressRegionFromURL(t *testing.T) {
	t.Run("success without auth headers", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Fatalf("unexpected credentials leaked in egress probe: auth=%q cookie=%q", r.Header.Get("Authorization"), r.Header.Get("Cookie"))
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<p><a>Country version:</a> Singapore</p>`))
		}))
		defer srv.Close()

		res := detectEgressRegionFromURL(context.Background(), srv.Client(), srv.URL)
		if res.Error != "" || res.RegionCode != "SG" || res.CountryName != "Singapore" || res.CheckedAt <= 0 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("non-2xx returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		res := detectEgressRegionFromURL(context.Background(), srv.Client(), srv.URL)
		if res.Error == "" || res.RegionCode != "" {
			t.Fatalf("expected error on HTTP 429, got %+v", res)
		}
	})
}
