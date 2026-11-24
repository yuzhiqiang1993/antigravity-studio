package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
)

var officialFailoverJitterFn = defaultOfficialFailoverJitter

func defaultOfficialFailoverJitter(ctx context.Context) bool {
	delay := time.Duration(150+rand.IntN(201)) * time.Millisecond
	if ctx == nil {
		time.Sleep(delay)
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func waitOfficialFailoverJitter(ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if fn := officialFailoverJitterFn; fn != nil {
		return fn(ctx)
	}
	return true
}

// relayFailoverDelayFn 在跨账号接力/故障转移切换前引入 300~1000ms 随机退避，
// 降低上游边缘网关识别为瞬时连发号池探针的风险；测试可在 TestMain 中置 nil。
var relayFailoverDelayFn = defaultRelayFailoverDelay

func defaultRelayFailoverDelay(ctx context.Context) bool {
	delay := time.Duration(300+rand.IntN(701)) * time.Millisecond
	if ctx == nil {
		time.Sleep(delay)
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func waitRelayFailoverDelay(ctx context.Context) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	fn := relayFailoverDelayFn
	if fn == nil {
		return true
	}
	return fn(ctx)
}

// fields 只引用已校验的不可变正文；重试可以复用解析结果，但不能复用其他账号的 project。
type relayedEnvelope struct {
	body   []byte
	fields map[string]json.RawMessage
}

func parseRelayedEnvelope(body []byte) (*relayedEnvelope, error) {
	d := jsontext.NewDecoder(bytes.NewBuffer(body), jsontext.AllowDuplicateNames(true))
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return nil, fmt.Errorf("跨账号正文必须是单个 JSON 对象")
	}
	fields := make(map[string]json.RawMessage)
	for {
		t, err := d.ReadToken()
		if err != nil {
			return nil, fmt.Errorf("跨账号正文不是完整的 JSON 对象")
		}
		if t.Kind() == '}' {
			break
		}
		name := t.String()
		if strings.EqualFold(name, "project") {
			if fields["project"] != nil || !bytes.HasSuffix(body[:d.InputOffset()], []byte(`"project"`)) {
				return nil, fmt.Errorf("顶层 project 重复或字段名不规范")
			}
		}
		value, err := d.ReadValue()
		if err != nil {
			return nil, fmt.Errorf("跨账号正文包含无效 JSON 值")
		}
		if name == "project" && value.Kind() != '"' {
			return nil, fmt.Errorf("顶层 project 必须为字符串")
		}
		// ReadValue 的缓冲区只在下一次读取前有效，改为持有原始正文的切片。
		end := d.InputOffset()
		fields[name] = body[end-int64(len(value)) : end]
	}
	if _, err := d.ReadToken(); err != io.EOF {
		return nil, fmt.Errorf("跨账号正文的 JSON 对象后存在额外内容")
	}
	return &relayedEnvelope{body: body, fields: fields}, nil
}

func upstreamBaseURLOf(fullURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(fullURL))
	if err == nil && parsed.Scheme != "" && parsed.Host != "" {
		return parsed.Scheme + "://" + parsed.Host
	}
	return network.EffectiveCloudCodeBaseURL()
}

func (s *Server) resolveRelayedAccountProjectID(
	ctx context.Context,
	acc *model.AccountInfo,
	fullURL string,
	incomingUA string,
) (string, error) {
	if acc == nil || strings.TrimSpace(acc.ID) == "" {
		return "", fmt.Errorf("目标接力账号无效，无法解析真实 cloudaicompanionProject")
	}
	snapshot := *acc
	var writeProject network.ProjectIDWriter
	if s.accountStore != nil {
		pid, err := s.accountStore.GetCloudCodeProjectID(snapshot)
		if err != nil {
			return "", err
		}
		snapshot.CloudCodeProjectID = pid
		writeProject = s.accountStore.UpdateCloudCodeProjectID
	}
	if pid := strings.TrimSpace(snapshot.CloudCodeProjectID); pid != "" {
		acc.CloudCodeProjectID = pid
		return pid, nil
	}
	token := s.ensureAccountAccessToken(ctx, acc, false)
	if strings.TrimSpace(token) == "" {
		return "", fmt.Errorf("无法获取目标接力账号 %s 的 Access Token", accountEmailOf(acc))
	}
	uaProvider := func() string {
		if ua := network.DefaultCloudCodeHostUserAgent(); ua != "" {
			return ua
		}
		return strings.TrimSpace(incomingUA)
	}
	baseURL := upstreamBaseURLOf(fullURL)
	pid, err := network.ResolveCloudCodeProjectID(ctx, s.apiHTTPClient(acc), baseURL, snapshot, token, uaProvider, writeProject)
	if err == nil {
		acc.CloudCodeProjectID = pid
	}
	return pid, err
}

func (p *officialPipeline) prepareThoughtSignaturesForAccount() {
	if !p.isAiChat || p.server == nil {
		return
	}
	accKey := "host"
	if p.finalAccount != nil && strings.TrimSpace(p.finalAccount.ID) != "" {
		accKey = p.finalAccount.ID
	}
	p.thoughtScopeKey = "official:" + accKey + ":" + p.modelID
	baseBody := p.rawBodyBytes
	if len(baseBody) == 0 {
		baseBody = p.bodyBytes
	}
	p.bodyBytes, _ = p.server.thoughtSignatures.PrepareRequest(p.sess.SessionID, p.thoughtScopeKey, baseBody)
	p.thoughtSigSanitized = false
}

type relayedProjectResolveError struct {
	err error
}

func (e *relayedProjectResolveError) Error() string {
	return e.err.Error()
}

func (e *relayedProjectResolveError) Unwrap() error {
	return e.err
}

func (p *officialPipeline) resolveRelayedEquivalentWireModel() string {
	if p.relayDisabled || !p.isAiChat || p.server == nil || p.server.accountStore == nil || p.finalAccount == nil {
		return ""
	}
	targetSnap, ok := p.server.accountStore.GetQuotaSnapshot(p.finalAccount.ID)
	if !ok {
		return ""
	}
	srcModelID := strings.TrimSpace(p.baseWireUpstreamModelID)
	if srcModelID == "" {
		srcModelID = strings.TrimSpace(p.dCtx.ModelID)
	}
	if srcModelID == "" {
		return ""
	}
	equiv, matched := pool.ResolveAccountEquivalentModel(&targetSnap, srcModelID)
	if !matched {
		equiv, matched = pool.ResolveAccountEquivalentModel(&targetSnap, srcModelID, p.server.accountStore.QuotasSnapshotReadOnly())
	}
	if !matched {
		return ""
	}
	targetWire := strings.TrimSpace(model.NormalizeModelID(equiv.RuntimeModelID))
	if targetWire == "" {
		targetWire = strings.TrimSpace(model.NormalizeModelID(equiv.ID))
	}
	if targetWire == "" || strings.EqualFold(targetWire, model.NormalizeModelID(srcModelID)) {
		return ""
	}
	return targetWire
}

func rewriteDirectEquivalentModelBody(body []byte, targetWireModel string) ([]byte, error) {
	if len(body) == 0 || strings.TrimSpace(targetWireModel) == "" {
		return body, nil
	}
	if env, err := parseRelayedEnvelope(body); err == nil {
		top := maps.Clone(env.fields)
		if !applyRelayedRequestScoping(top, "", false, targetWireModel) {
			return body, nil
		}
		return marshalJSONNoEscapeHTML(top)
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil || len(root) == 0 {
		return body, nil
	}
	if !applyRelayedRequestScoping(root, "", false, targetWireModel) {
		return body, nil
	}
	return marshalJSONNoEscapeHTML(root)
}

func (p *officialPipeline) prepareRelayedUpstreamBody(fullURL string) ([]byte, error) {
	if !p.isCrossAccountRelay() {
		targetWireModel := p.resolveRelayedEquivalentWireModel()
		if targetWireModel == "" {
			return p.bodyBytes, nil
		}
		p.wireUpstreamModelID = targetWireModel
		return rewriteDirectEquivalentModelBody(p.bodyBytes, targetWireModel)
	}
	// 正文清洗会替换切片。仅在仍使用同一份不可变正文时复用顶层字段。
	env := p.relayEnvelope
	if env == nil || len(env.body) != len(p.bodyBytes) || &env.body[0] != &p.bodyBytes[0] {
		var err error
		env, err = parseRelayedEnvelope(p.bodyBytes)
		if err != nil {
			return nil, err
		}
		p.relayEnvelope = env
	}
	targetProjectID := ""
	if env.fields["project"] != nil {
		pid, err := p.server.resolveRelayedAccountProjectID(p.r.Context(), p.finalAccount, fullURL, p.r.UserAgent())
		if err != nil {
			return nil, &relayedProjectResolveError{err: err}
		}
		targetProjectID = pid
	}
	targetWireModel := p.resolveRelayedEquivalentWireModel()
	if targetWireModel != "" {
		p.wireUpstreamModelID = targetWireModel
	}
	return scopeRelayedUpstreamBody(env, p.finalAccount.ID, targetProjectID, targetWireModel)
}
