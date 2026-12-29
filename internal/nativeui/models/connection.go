package models

import (
	"cmp"
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var protocols = []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses, model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent}

func protocolName(id string) string {
	switch id {
	case model.ProtocolOpenAIChatCompletions:
		return "OpenAI · Chat Completions"
	case model.ProtocolOpenAIResponses:
		return "OpenAI · Responses API"
	case model.ProtocolAnthropicMessages:
		return "Anthropic · Messages API"
	case model.ProtocolGeminiGenerateContent:
		return "Google · Gemini generateContent"
	}
	return id
}

var apiVersion = regexp.MustCompile(`(?:^|/)v[0-9]+(?:(?:alpha|beta)[0-9]*)?(?:/|$)`)

func normalizeURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || strings.Contains(value, "://") {
		return value
	}
	u, err := url.Parse("https://" + value)
	if err == nil && (strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()) {
		u.Scheme = "http"
		return u.String()
	}
	return "https://" + value
}

func endpoints(base, protocol string) (string, string) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return "", ""
	}
	root := strings.TrimRight(u.Path, "/")
	if !apiVersion.MatchString(root) {
		root += "/v1"
		if protocol == model.ProtocolGeminiGenerateContent {
			root += "beta"
		}
	}
	suffix := "/chat/completions"
	switch protocol {
	case model.ProtocolAnthropicMessages:
		suffix = "/messages"
	case model.ProtocolOpenAIResponses:
		suffix = "/responses"
	case model.ProtocolGeminiGenerateContent:
		suffix = "/models/{model}:generateContent"
	}
	u.Path = root + "/models"
	modelsURL := u.String()
	u.Path = root + suffix
	return modelsURL, strings.ReplaceAll(u.String(), "%7Bmodel%7D", "{model}")
}

func origin(base, endpoint string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	if endpoint != "" {
		u, err = u.Parse(endpoint)
		if err != nil {
			return ""
		}
	}
	if u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

type destination struct{ base, models, generate, protocol string }

func providerDestination(p model.Provider) destination {
	return destination{origin(p.BaseURL, ""), origin(p.BaseURL, model.StringOrEmpty(p.ModelsEndpoint)), origin(p.BaseURL, model.StringOrEmpty(p.GenerateEndpoint)), p.Protocol}
}

func (a destination) matches(b destination, scope string, service bool) bool {
	if service && a.protocol != b.protocol {
		return false
	}
	models := a.models != "" && a.models == b.models
	generate := a.generate != "" && a.generate == b.generate
	if scope == "models" {
		return models
	}
	if scope == "generate" {
		return generate
	}
	return a.base != "" && a.base == b.base && models && generate
}

func isVertex(base, protocol string) bool {
	if protocol != model.ProtocolGeminiGenerateContent {
		return false
	}
	u, err := url.Parse(normalizeURL(base))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "aiplatform.googleapis.com" || strings.HasSuffix(host, "-aiplatform.googleapis.com")
}

func optional(text string) *string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return &text
}

func filterHeaders(headers map[string]string) map[string]string {
	var kept map[string]string
	for name, value := range headers {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "authorization", "x-api-key", "x-goog-api-key", "proxy-authorization", "api-key", "cookie":
			continue
		}
		if kept == nil {
			kept = make(map[string]string)
		}
		kept[name] = value
	}
	return kept
}

type connection struct {
	name, protocol, base, models, generate         *ui.Signal[string]
	apiKey, file, inline, project, location, email *ui.Signal[string]
	connect, idle, request, retries                *ui.Signal[string]
	enabled, advanced, sendPromptCacheKey          *ui.Signal[bool]
	auth                                           *ui.Signal[int]
	keyTarget, serviceTarget                       destination
	keyPending, servicePending                     bool
}

func newConnection(p model.Provider) *connection {
	text := ui.NewSignal[string]
	seconds := func(ms, def int64) *ui.Signal[string] {
		return text(strconv.FormatFloat(float64(cmp.Or(ms, def))/1000, 'f', -1, 64))
	}
	modelsURL, genURL := model.StringOrEmpty(p.ModelsEndpoint), model.StringOrEmpty(p.GenerateEndpoint)
	for _, protocol := range protocols {
		m, g := endpoints(p.BaseURL, protocol)
		if modelsURL == m {
			modelsURL = ""
		}
		if genURL == g {
			genURL = ""
		}
	}
	key, inline := model.StringOrEmpty(p.APIKey), ""
	mode := 0
	if strings.HasPrefix(strings.TrimSpace(key), "{") {
		inline, key = key, ""
	} else if key != "" && p.CredentialsFile == nil {
		mode = 1
	}
	return &connection{
		name: text(p.Name), protocol: text(p.Protocol), base: text(p.BaseURL),
		models: text(modelsURL), generate: text(genURL),
		apiKey: text(key), file: text(model.StringOrEmpty(p.CredentialsFile)), inline: text(inline),
		project: text(model.StringOrEmpty(p.GCPProjectID)), location: text(model.StringOrEmpty(p.GCPLocation)), email: text(""),
		connect: seconds(p.ConnectTimeoutMs, 30000), idle: seconds(p.StreamIdleTimeoutMs, 600000), request: seconds(p.RequestTimeoutMs, 600000), retries: text(strconv.Itoa(p.MaxRetries)),
		sendPromptCacheKey: ui.NewSignal(p.SendPromptCacheKey),
		enabled:            ui.NewSignal(p.Enabled), advanced: ui.NewSignal(modelsURL != "" || genURL != ""), auth: ui.NewSignal(mode),
		keyTarget: providerDestination(p), serviceTarget: providerDestination(p),
	}
}

func (c *connection) target() model.Provider {
	p := model.Provider{Protocol: c.protocol.Peek(), BaseURL: normalizeURL(c.base.Peek())}
	m, g := endpoints(p.BaseURL, p.Protocol)
	p.ModelsEndpoint = optional(cmp.Or(strings.TrimSpace(c.models.Peek()), m))
	p.GenerateEndpoint = optional(cmp.Or(strings.TrimSpace(c.generate.Peek()), g))
	return p
}

// 原凭据不会自动授权给另一个来源。清空后重新输入才会绑定到新地址。
func (c *connection) authorize(service bool) {
	d := providerDestination(c.target())
	if service {
		c.serviceTarget = d
		c.servicePending = d.base == ""
	} else {
		c.keyTarget = d
		c.keyPending = d.base == ""
	}
}

func (c *connection) authorizePending(now destination, service bool) destination {
	allowed, pending := &c.keyTarget, &c.keyPending
	if service {
		allowed, pending = &c.serviceTarget, &c.servicePending
	}
	if *pending && now.base != "" {
		allowed.base = now.base
		allowed.models = cmp.Or(allowed.models, now.models)
		allowed.generate = cmp.Or(allowed.generate, now.generate)
		*pending = false
	}
	return *allowed
}

func (c *connection) serviceMode() bool {
	return c.auth.Peek() == 0 && (isVertex(c.base.Peek(), c.protocol.Peek()) || c.file.Peek() != "" || c.inline.Peek() != "")
}

type serviceAccount struct {
	Type    string `json:"type"`
	Email   string `json:"client_email"`
	Key     string `json:"private_key"`
	Project string `json:"project_id"`
}

func (c *connection) build(original *model.Provider, id, scope string) (model.Provider, string) {
	p := c.target()
	p.Name = strings.TrimSpace(c.name.Peek())
	p.Enabled = c.enabled.Peek()
	p.SendPromptCacheKey = model.SupportsPromptCacheKey(p.Protocol) && c.sendPromptCacheKey.Peek()
	p.ID = id
	if p.Name == "" && scope == "save" {
		return p, "providerNameRequired"
	}
	if p.BaseURL == "" {
		return p, "providerBaseUrlRequired"
	}
	dest := providerDestination(p)
	if dest.base == "" || dest.models == "" || dest.generate == "" {
		return p, "providerBaseUrlInvalid"
	}
	service := c.serviceMode()
	if service {
		p.CredentialsFile = optional(c.file.Peek())
		if p.CredentialsFile == nil && strings.TrimSpace(c.inline.Peek()) != "" {
			var sa serviceAccount
			if json.Unmarshal([]byte(c.inline.Peek()), &sa) != nil || sa.Type != "service_account" || strings.TrimSpace(sa.Email) == "" || strings.TrimSpace(sa.Key) == "" {
				return p, "providerCredentialsInvalidJson"
			}
			p.APIKey = optional(c.inline.Peek())
		}
	} else {
		if strings.HasPrefix(strings.TrimSpace(c.apiKey.Peek()), "{") {
			var sa serviceAccount
			if json.Unmarshal([]byte(c.apiKey.Peek()), &sa) != nil || sa.Type != "service_account" || sa.Email == "" || sa.Key == "" {
				return p, "providerCredentialsInvalidJson"
			}
			if c.keyTarget.protocol != p.Protocol {
				return p, "providerCredentialsTargetChanged"
			}
		}
		p.APIKey = optional(c.apiKey.Peek())
	}
	if (p.APIKey != nil || p.CredentialsFile != nil) && !c.authorizePending(dest, service).matches(dest, scope, service) {
		return p, "providerCredentialsTargetChanged"
	}
	p.GCPProjectID = optional(c.project.Peek())
	p.GCPLocation = optional(c.location.Peek())
	p.RetryDelayMs = 1000
	if original != nil {
		p.RetryDelayMs = original.RetryDelayMs
		if providerDestination(*original).matches(dest, scope, false) {
			p.Headers, p.HeaderOverrides = original.Headers, original.HeaderOverrides
			if model.StringOrEmpty(p.APIKey) != model.StringOrEmpty(original.APIKey) || model.StringOrEmpty(p.CredentialsFile) != model.StringOrEmpty(original.CredentialsFile) {
				p.Headers, p.HeaderOverrides = filterHeaders(p.Headers), filterHeaders(p.HeaderOverrides)
			}
		}
	}
	p.ConnectTimeoutMs = timeout(c.connect.Peek(), 30, 1)
	p.StreamIdleTimeoutMs = timeout(c.idle.Peek(), 600, 5)
	p.RequestTimeoutMs = timeout(c.request.Peek(), 600, 1)
	retries, err := strconv.Atoi(strings.TrimSpace(c.retries.Peek()))
	if err != nil {
		retries = 2
	}
	p.MaxRetries = min(10, max(0, retries))
	return p, ""
}

func timeout(text string, fallback, minimum int64) int64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || n != n || n > 9223372036 {
		return fallback * 1000
	}
	return max(int64(n*1000), minimum*1000)
}
