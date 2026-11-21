package proxy

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestOfficialPreflightReportsConfiguredThreshold(t *testing.T) {
	for _, threshold := range []int{0, 1, 2, 5} {
		t.Run(fmt.Sprint(threshold), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyResetFirst)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.CandidateMinPercent = threshold
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = nil
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"primary", "backup"} {
				snap, _ := s.accountStore.GetQuotaSnapshot(id)
				for i := range snap.Models {
					if snap.Models[i].Window == model.QuotaWindowFiveHour {
						snap.Models[i].RemainingFraction = .01
						snap.Models[i].Percentage = 1
					}
				}
				if err := s.accountStore.SaveQuotaSnapshot(id, snap); err != nil {
					t.Fatal(err)
				}
			}
			s.httpClient = &http.Client{Transport: recoveryRoundTripper(func(*http.Request) (*http.Response, error) {
				t.Error("preflight must not contact upstream")
				return nil, errors.New("unexpected upstream request")
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			want := threshold
			if want < 1 {
				want = 5
			}
			if response.Code != http.StatusTooManyRequests || !strings.Contains(response.Body.String(), fmt.Sprintf("当前 %d%%", want)) {
				t.Fatalf("status=%d body=%s, want threshold=%d%%", response.Code, response.Body.String(), want)
			}
		})
	}
}

func TestOfficialPreflightPreservesActiveHosts(t *testing.T) {
	for _, blocked := range []bool{true, false} {
		t.Run(fmt.Sprint("backup-host-active=", blocked), func(t *testing.T) {
			s := newOfficialRecoverySandbox(t, model.StrategyFailoverRelay)
			if err := s.configStore.Update(func(cfg *model.AppConfig) error {
				cfg.AccountPoolRelayConfig.ExcludedAccountIDs = []string{"primary"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			s.SetActiveHostEmailsProvider(func() []string {
				if blocked {
					return []string{"backup@example.invalid"}
				}
				return nil
			})
			var attempts []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, `{"candidates":[]}`)
			}))
			t.Cleanup(upstream.Close)
			t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", upstream.URL)
			transport := upstream.Client().Transport
			s.httpClient = &http.Client{Timeout: 3 * time.Second, Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
				attempts = append(attempts, r.Header.Get("Authorization"))
				return transport.RoundTrip(r)
			})}
			response := runOfficialRecoveryRequest(t, s, "/v1internal:generateContent", "primary-token")
			if blocked {
				if response.Code != http.StatusTooManyRequests || len(attempts) != 0 {
					t.Fatalf("preflight status=%d attempts=%v; must not drop ActiveHostIDs", response.Code, attempts)
				}
			} else if response.Code != http.StatusOK || !reflect.DeepEqual(attempts, []string{"Bearer backup-token"}) {
				t.Fatalf("legal backup status=%d attempts=%v", response.Code, attempts)
			}
		})
	}
}
