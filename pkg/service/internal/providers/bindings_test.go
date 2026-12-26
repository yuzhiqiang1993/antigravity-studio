package providers

import (
	"errors"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestProviderEditsCheckSnapshotInsideUpdate(t *testing.T) {
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Config: cfg, Update: cfg.Update}
	p := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIResponses, Enabled: true}
	bindings := []model.ProviderModelBinding{
		{BindingID: "a", ProviderConfigID: p.ID, ProviderModelID: "gpt-5", Enabled: true},
		{BindingID: "b", ProviderConfigID: p.ID, ProviderModelID: "gpt-4", Enabled: true},
	}
	if err := s.SaveProviderWithBindingsIfCurrent(p, bindings, &ProviderSnapshot{}); err != nil {
		t.Fatal(err)
	}
	before := cfg.Get()
	original := before.ProviderModelBindings[0]
	fast := original
	fast.ShowFast = true
	// 另一窗口在旧草稿提交前一步写入同 ID 模型的新配置。
	s.Update = func(mutate func(*model.AppConfig) error) error {
		other := original
		other.TokenLimits.ContextWindow = new(int64(131072))
		if err := (&Service{Update: cfg.Update}).SaveSingleProviderModel(other); err != nil {
			return err
		}
		return cfg.Update(mutate)
	}
	if err := s.SaveSingleProviderModelIfCurrent(fast, &original, p.Protocol); !errors.Is(err, ErrProviderChanged) {
		t.Fatalf("旧 Fast 开关应拒绝提交，得到 %v", err)
	}
	s.Update = cfg.Update
	base := &ProviderSnapshot{Provider: &p, Bindings: before.ProviderModelBindings}
	if err := s.SaveProviderWithBindingsIfCurrent(p, bindings, base); !errors.Is(err, ErrProviderChanged) {
		t.Fatalf("旧整组编辑应拒绝提交，得到 %v", err)
	}
	latest := cfg.Get()
	current := latest.ProviderModelBindings[0]
	if latest.ConfigRevision != before.ConfigRevision+1 || current.ShowFast || current.TokenLimits.ContextWindow == nil || *current.TokenLimits.ContextWindow != 131072 {
		t.Fatal("冲突仍提交了旧配置")
	}
	if err := s.SaveSingleProviderModelIfCurrent(current, &current, model.ProtocolAnthropicMessages); !errors.Is(err, ErrProviderChanged) {
		t.Fatalf("协议变更后仍允许按旧协议保存，得到 %v", err)
	}
	if err := s.ToggleCustomModel(current.BindingID); err != nil {
		t.Fatal(err)
	}
	if err := s.ToggleCustomModel("b"); err != nil {
		t.Fatal(err)
	}
	edited := current
	edited.DisplayName = "新名称"
	if err := s.SaveSingleProviderModelIfCurrent(edited, &current, p.Protocol); err != nil {
		t.Fatal(err)
	}
	saved := cfg.Get().ProviderModelBindings
	if saved[0].DisplayName != edited.DisplayName || saved[0].Enabled || saved[1].Enabled || saved[0].ProviderModelID != original.ProviderModelID {
		t.Fatal("保存覆盖了启用状态或模型 ID")
	}
}
