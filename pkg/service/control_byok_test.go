package service

import (
	"errors"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestControlSingleBYOKModelPreservesConcurrentChanges(t *testing.T) {
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	svc := &StudioService{configStore: cfg}
	svc.providersSvc = svc.buildProvidersService()
	p := model.Provider{ID: "p", Name: "local", Protocol: model.ProtocolOpenAIResponses, Enabled: true}
	b := model.ProviderModelBinding{BindingID: "b", ProviderConfigID: p.ID, ProviderModelID: "m", DisplayName: "before", Enabled: true}
	if err := svc.SaveProviderWithBindings(p, []model.ProviderModelBinding{b}); err != nil {
		t.Fatal(err)
	}
	commit := svc.providersSvc.Update
	interleave := func(edit func(*model.ProviderModelBinding)) {
		svc.providersSvc.Update = func(mutate func(*model.AppConfig) error) error {
			if err := cfg.Update(func(c *model.AppConfig) error {
				edit(&c.ProviderModelBindings[0])
				return nil
			}); err != nil {
				return err
			}
			return commit(mutate)
		}
	}
	req := model.ControlBYOKModelUpdateRequest{BindingID: b.BindingID, DisplayName: new("after")}
	interleave(func(m *model.ProviderModelBinding) { m.ProviderVendor = "updated" })
	if _, err := ApplyControlSingleBYOKModel(svc, req); !errors.Is(err, ErrProviderChanged) {
		t.Fatalf("应拒绝覆盖并发修改，得到 %v", err)
	}
	if got := cfg.Get().ProviderModelBindings[0]; got.DisplayName != "before" || got.ProviderVendor != "updated" {
		t.Fatal("拒绝提交时改变了已保存的模型")
	}
	interleave(func(m *model.ProviderModelBinding) { m.Enabled = false })
	if _, err := ApplyControlSingleBYOKModel(svc, req); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Get().ProviderModelBindings[0]; got.Enabled || got.DisplayName != "after" || got.ProviderVendor != "updated" {
		t.Fatal("单模型更新未保留独立开关或其他已保存字段")
	}
}
