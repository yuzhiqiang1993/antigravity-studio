package store

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestConfigRevisionCommitsOnlyWithSuccessfulPersistence(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	first := cs.Get()
	if first.ConfigRevision != 1 {
		t.Fatalf("initial revision=%d", first.ConfigRevision)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error { cfg.Language = "en-US"; return nil }); err != nil {
		t.Fatal(err)
	}
	committed := cs.Get()
	if committed.ConfigRevision != first.ConfigRevision+1 {
		t.Fatalf("revision=%d", committed.ConfigRevision)
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), committed) {
		t.Fatal("revision or data changed on reload")
	}
	if err := os.Remove(paths.ConfigFile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(paths.ConfigFile(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := cs.Update(func(cfg *model.AppConfig) error { cfg.Language = "zh-CN"; return nil }); err == nil {
		t.Fatal("write unexpectedly succeeded")
	}
	if !reflect.DeepEqual(cs.Get(), committed) {
		t.Fatal("failed write advanced revision or published data")
	}
}

func TestLoadMigratesLegacyRelayDefaultsWithoutChangingEnablement(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	if err := os.MkdirAll(paths.RootDir(), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := DefaultAppConfig()
	legacy.ConfigRevision = 17
	legacy.AccountPoolRelayConfig = model.AccountPoolRelayConfig{Enabled: false, ExcludedAccountIDs: []string{"  account-a  ", "account-a", ""}}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile(), data, 0600); err != nil {
		t.Fatal(err)
	}
	cs, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	got := cs.Get()
	if got.ConfigRevision != 18 || got.AccountPoolRelayConfig.Enabled || got.AccountPoolRelayConfig.Strategy != model.StrategyFailoverRelay || got.AccountPoolRelayConfig.CandidateMinPercent != 5 || got.AccountPoolRelayConfig.RateLimitCooldownSeconds != 60 || !reflect.DeepEqual(got.AccountPoolRelayConfig.ExcludedAccountIDs, []string{"account-a"}) {
		t.Fatalf("legacy config not normalized: %+v", got)
	}
	reloaded, err := NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Get(), got) {
		t.Fatal("migration was not persisted or repeated on reload")
	}
}
