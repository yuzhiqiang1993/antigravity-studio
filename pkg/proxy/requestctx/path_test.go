package requestctx

import "testing"

func TestNormalizeProxyPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "", want: "/"},
		{in: "/", want: "/"},
		{in: "/v1internal:generateContent", want: "/v1internal:generateContent"},
		{in: "/v1internal:loadCodeAssist", want: "/v1internal:loadCodeAssist"},
		{in: "/v1internal/cascadeNuxes", want: "/v1internal/cascadeNuxes"},
		{in: "/dummy_path_padding/v1internal/cascadeNuxes", want: "/v1internal/cascadeNuxes"},
		{in: "/v1internal/hash/retrieveUserQuotaSummary", want: "/retrieveUserQuotaSummary"},
		{in: "/v1internal/a.b/v1internal:loadCodeAssist", want: "/v1internal:loadCodeAssist"},
		{in: "/v1internal/hash/", want: "/"},
		{in: "/v1internal/", want: "/"},
		{in: "/dummy_path_padding", want: "/"},
	}
	for _, tc := range cases {
		if got := NormalizeProxyPath(tc.in); got != tc.want {
			t.Errorf("NormalizeProxyPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
