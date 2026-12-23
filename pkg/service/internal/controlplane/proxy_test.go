package controlplane

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type proxyFixture struct {
	API
	current        model.AppConfig
	result         model.OutboundProxyTestResult
	tested         model.OutboundProxyConfig
	inFlightChange bool
}

func (f *proxyFixture) GetConfig() model.AppConfig { return f.current }
func (f *proxyFixture) TestOutboundProxy(cfg model.OutboundProxyConfig) (*model.OutboundProxyTestResult, error) {
	f.tested = cfg
	if f.inFlightChange {
		f.current.OutboundProxy.Host = "user-choice.invalid"
	}
	return &f.result, nil
}

func TestProxyVerifiedBeforeSave(t *testing.T) {
	previous := model.OutboundProxyConfig{Mode: "manual", Protocol: "http", Host: "original.invalid", Port: 7890, Auth: &model.ProxyAuth{Username: "user", Password: "fixture"}, FallbackToDirect: true}
	f := &proxyFixture{current: model.AppConfig{OutboundProxy: previous}}
	s := &Service{API: f, GatewayPort: func() int { return 8321 }, UpdateConfig: func(mutate func(*model.AppConfig) error) (model.AppConfig, error) {
		err := mutate(&f.current)
		return f.current, err
	}}
	input := OutboundProxyInput{TestBeforeSave: true, Host: "next.invalid", Fallback: new(false)}
	for _, result := range []model.OutboundProxyTestResult{{}, {Success: true}, {Success: true, SessionVerified: true, FellBackToDirect: true}} {
		f.result = result
		if _, err := ApplyOutboundProxy(s, input); err == nil || !previous.Equal(f.current.OutboundProxy) {
			t.Fatal("should keep original configuration")
		}
		if f.tested.Auth != nil || f.tested.FallbackToDirect {
			t.Fatal("probe used stale auth or fallback")
		}
	}
	f.result = model.OutboundProxyTestResult{Success: true, SessionVerified: true}
	f.inFlightChange = true
	if _, err := ApplyOutboundProxy(s, input); err == nil || f.current.OutboundProxy.Host != "user-choice.invalid" {
		t.Fatal("overwrote newer changes")
	}
	f.inFlightChange = false
	if saved, err := ApplyOutboundProxy(s, input); err != nil || !saved.Equal(f.tested) || saved.Host != input.Host {
		t.Fatalf("verified candidate was not committed: %v", err)
	}
}
