package network

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestGoogleServiceAccountTokenExchange(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = r.ParseForm()
		parts := strings.Split(r.PostForm.Get("assertion"), ".")
		if len(parts) != 3 {
			http.Error(w, "bad assertion", http.StatusBadRequest)
			return
		}
		signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
		digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ya29.test", "expires_in": 3600})
	}))
	defer server.Close()

	raw, _ := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "demo-project",
		"private_key_id": "kid-1",
		"private_key":    pemKey,
		"client_email":   "sa@demo-project.iam.gserviceaccount.com",
		"token_uri":      server.URL,
	})
	apiKey := string(raw)
	provider := model.Provider{Protocol: model.ProtocolGeminiGenerateContent, APIKey: &apiKey}

	for range 2 {
		gotURL, token, err := ResolveGoogleServiceAccountAuth(context.Background(), server.Client(), provider,
			"https://aiplatform.googleapis.com/v1/publishers/google/models/gemini-4-carbon:generateContent")
		if err != nil {
			t.Fatal(err)
		}
		if token != "ya29.test" {
			t.Fatalf("token = %q", token)
		}
		want := "https://aiplatform.googleapis.com/v1/projects/demo-project/locations/global/publishers/google/models/gemini-4-carbon:generateContent"
		if gotURL != want {
			t.Fatalf("url = %s", gotURL)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("令牌应被缓存，实际换取 %d 次", calls.Load())
	}

	header := http.Header{}
	header.Set("x-goog-api-key", apiKey)
	ApplyGoogleBearer(header, provider, "ya29.test")
	if header.Get("x-goog-api-key") != "" || header.Get("Authorization") != "Bearer ya29.test" {
		t.Fatalf("鉴权头未替换: %v", header)
	}

	// 凭据文件优先，且项目 ID / 位置可覆盖
	credentialsPath := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(credentialsPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ignoredKey := "AIza-ignored"
	project, location := "override-project", "us-central1"
	fileProvider := model.Provider{
		Protocol:        model.ProtocolGeminiGenerateContent,
		APIKey:          &ignoredKey,
		CredentialsFile: &credentialsPath,
		GCPProjectID:    &project,
		GCPLocation:     &location,
	}
	gotURL, token, err := ResolveGoogleServiceAccountAuth(context.Background(), server.Client(), fileProvider,
		"https://aiplatform.googleapis.com/v1/publishers/google/models/x:generateContent")
	if err != nil || token != "ya29.test" {
		t.Fatalf("凭据文件鉴权失败: %q %v", token, err)
	}
	if want := "https://us-central1-aiplatform.googleapis.com/v1/projects/override-project/locations/us-central1/publishers/google/models/x:generateContent"; gotURL != want {
		t.Fatalf("url = %s", gotURL)
	}

	missing := filepath.Join(t.TempDir(), "missing.json")
	fileProvider.CredentialsFile = &missing
	if _, _, err := ResolveGoogleServiceAccountAuth(context.Background(), server.Client(), fileProvider, gotURL); err == nil {
		t.Fatal("凭据文件不存在时应返回错误，而不是回退到 API Key")
	}
}

func TestGoogleServiceAccountPlainKeyUntouched(t *testing.T) {
	apiKey := "AIza-plain"
	provider := model.Provider{Protocol: model.ProtocolGeminiGenerateContent, APIKey: &apiKey}
	target := "https://generativelanguage.googleapis.com/v1beta/models/x:generateContent"
	gotURL, token, err := ResolveGoogleServiceAccountAuth(context.Background(), nil, provider, target)
	if err != nil || token != "" || gotURL != target {
		t.Fatalf("普通 API Key 不应改写: %s %q %v", gotURL, token, err)
	}
}

func TestVertexURLRewrites(t *testing.T) {
	if got := VertexProjectURL("https://us-central1-aiplatform.googleapis.com/v1/publishers/google/models/x:generateContent", "p", ""); got !=
		"https://us-central1-aiplatform.googleapis.com/v1/projects/p/locations/us-central1/publishers/google/models/x:generateContent" {
		t.Fatalf("区域端点改写错误: %s", got)
	}
	keep := "https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/google/models/x:generateContent"
	if got := VertexProjectURL(keep, "other", ""); got != keep {
		t.Fatalf("已含 projects 不应改写: %s", got)
	}
	if got := vertexPublisherModelsEndpoint("https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/google/models"); got !=
		"https://aiplatform.googleapis.com/v1beta1/publishers/google/models?pageSize=200" {
		t.Fatalf("模型列表改写错误: %s", got)
	}
}

func TestParseVertexPublisherModels(t *testing.T) {
	body := []byte(`{"publisherModels":[{"name":"publishers/google/models/gemini-4-carbon","versionId":"default"},{"name":"publishers/google/models/gemini-4-argon"}]}`)
	models := ParseModelCatalog(body, model.ProtocolGeminiGenerateContent)
	if len(models) != 2 || models[0].ID != "gemini-4-carbon" || models[0].DisplayName != "" || models[1].ID != "gemini-4-argon" {
		t.Fatalf("解析结果错误: %+v", models)
	}
}
