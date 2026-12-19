package network

import (
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProviderProbeClient 只为目录和模型探测（含其服务账号换票）收紧重定向，不修改共享客户端。
func ProviderProbeClient(base *http.Client, timeout time.Duration, provider model.Provider) *http.Client {
	client := WithTimeoutClient(base, timeout)
	// 自定义头名不能用来判断其中是否包含租户凭据。
	credentialed := (provider.APIKey != nil && strings.TrimSpace(*provider.APIKey) != "") ||
		(provider.CredentialsFile != nil && strings.TrimSpace(*provider.CredentialsFile) != "") ||
		len(provider.Headers) != 0 || len(provider.HeaderOverrides) != 0 || client.Jar != nil
	previous := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if previous != nil {
			if err := previous(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 { // net/http's default when CheckRedirect is nil
			return errors.New("stopped after 10 redirects")
		}
		if !sameProviderOrigin(via[len(via)-1].URL, req.URL) &&
			(credentialed || probeRequestHasIdentity(req) || slices.ContainsFunc(via, probeRequestHasIdentity)) {
			return errors.New("拒绝带凭据的服务商探测跨源重定向")
		}
		return nil
	}
	return client
}

// ProviderGenerationClient 为 BYOK 正式生成复制客户端策略，保留底层连接池、代理与超时配置，
// 默认拦截跨源重定向和 HTTPS 降级，避免对话正文或凭据被自动发送到非预期端点。
func ProviderGenerationClient(base *http.Client) *http.Client {
	if base == nil {
		base = NewRegistry().GetGatewayClient(nil)
	}
	client := *base
	previous := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if previous != nil {
			if err := previous(req, via); err != nil {
				return err
			}
		} else if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 && !sameProviderOrigin(via[len(via)-1].URL, req.URL) {
			return errors.New("拒绝服务商生成请求跨源重定向或协议降级，请检查供应商端点配置")
		}
		return nil
	}
	return &client
}

func probeRequestHasIdentity(r *http.Request) bool {
	// 自定义端点也可能用签名查询串鉴权，不能只检查重定向后仍可见的 Authorization。
	return r.URL.User != nil || r.URL.RawQuery != "" || r.Header.Get(model.HeaderAuthorization) != "" ||
		r.Header.Get("Cookie") != "" || r.Header.Get(model.HeaderProxyAuthorization) != ""
}

func sameProviderOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if strings.EqualFold(u.Scheme, "https") {
			return "443"
		}
		return "80"
	}
	if (a.Scheme != "https" && a.Scheme != "http") || a.Scheme != b.Scheme || port(a) != port(b) {
		return false
	}
	host, otherHost := a.Hostname(), b.Hostname()
	if host == otherHost {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		other, err := netip.ParseAddr(otherHost)
		return err == nil && ip == other // IPv6 zone 名区分大小写。
	}
	// DNS 的 ASCII 大小写等价；不要用 Unicode 折叠将两个不同的 IDN 当作同源。
	nonASCII := func(r rune) bool { return r > 127 }
	return strings.IndexFunc(host, nonASCII) < 0 && strings.IndexFunc(otherHost, nonASCII) < 0 && strings.EqualFold(host, otherHost)
}
