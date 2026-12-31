package settings

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestProfileDiffShowsChangedMembersAndOnlyStoredSwitches(t *testing.T) {
	e := &editor{Page: &kit.Page{Lang: "en-US"}}
	now := model.SettingsProfile{
		Relay:            model.DefaultAccountPoolRelayConfig(),
		Providers:        map[string]model.ProfileSwitch{"p": {Enabled: true}, "new": {Enabled: true}},
		DisabledOfficial: []string{"a", "b"},
	}
	now.Relay.ExcludedAccountIDs = []string{"one"}
	next := now
	next.Relay.ExcludedAccountIDs = []string{"two"}
	next.Relay.WeeklyMinPercent = 9
	next.Providers = map[string]model.ProfileSwitch{"p": {}}
	next.DisabledOfficial = []string{"b", "a"}
	v := &service.DesktopSettingsProfileSnapshot{
		SettingsProfiles: model.SettingsProfiles{Profiles: map[string]model.SettingsProfile{"work": next}},
		Current:          now, ProviderNames: map[string]string{"p": "Demo"},
	}
	rows := e.profileDiff(v, "work")
	if len(rows) != 4 || rows[0].to != "9%" || !strings.Contains(rows[1].label, "one") || !strings.Contains(rows[2].label, "two") ||
		rows[1].from != rows[2].to || rows[1].to != rows[2].from || !strings.Contains(rows[3].label, "Demo") {
		t.Fatalf("wrong diff %+v", rows)
	}
	e.Private = true
	if len(e.profileDiff(v, "work")) != 0 {
		t.Fatal("private view revealed profile data")
	}
	e.Private = false
	v.Blocked = map[string]error{"work": model.ErrProfileReference}
	if len(e.profileDiff(v, "work")) != 0 {
		t.Fatal("invalid profile looked applicable")
	}
}
