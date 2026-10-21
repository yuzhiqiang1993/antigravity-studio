package model

import "testing"

func strPtrIdentity(v string) *string { return &v }

// 展示名优先 displayName，并按推理档位追加 (High) 后缀（对齐 CMP detailedDisplayName）。
func TestActivityModelIdentityDetailedDisplayName(t *testing.T) {
	high := ReasoningLevelHigh

	cases := []struct {
		name     string
		identity ActivityModelIdentity
		want     string
	}{
		{
			name:     "无档位：直接用 displayName",
			identity: ActivityModelIdentity{DisplayName: strPtrIdentity("Gemini 4 Argon")},
			want:     "Gemini 4 Argon",
		},
		{
			name: "有档位：追加 High",
			identity: ActivityModelIdentity{
				DisplayName:      strPtrIdentity("Gemini 4 Argon"),
				ReasoningProfile: &ActivityReasoningProfile{Level: &high},
			},
			want: "Gemini 4 Argon (High)",
		},
		{
			name: "展示名已含档位：不重复追加",
			identity: ActivityModelIdentity{
				DisplayName:      strPtrIdentity("Gemini 4 Argon (High)"),
				ReasoningProfile: &ActivityReasoningProfile{Level: &high},
			},
			want: "Gemini 4 Argon (High)",
		},
		{
			name:     "无 displayName：回退 primaryModelId",
			identity: ActivityModelIdentity{CatalogModelID: strPtrIdentity("byok-google-vertex-gemini-4-argon-db498837")},
			want:     "byok-google-vertex-gemini-4-argon-db498837",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.identity.DetailedDisplayName(); got != tc.want {
				t.Errorf("DetailedDisplayName() = %q, want %q", got, tc.want)
			}
		})
	}
}

// primaryModelId 的取值优先级与去前缀规则需与 CMP 一致。
func TestActivityModelIdentityPrimaryModelID(t *testing.T) {
	identity := ActivityModelIdentity{
		RequestedModelID: strPtrIdentity("requested"),
		CatalogModelID:   strPtrIdentity("catalog:byok-demo"),
	}
	if got := identity.PrimaryModelID(); got != "byok-demo" {
		t.Errorf("PrimaryModelID() = %q, want byok-demo（应优先 catalog 并去前缀）", got)
	}
}
