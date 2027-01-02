/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PAGERDUTY ON-CALL READ ADAPTER (V.3 role 09, I-42, BR-ONC-02)

 1. Role:
    - Reads who is on call for the tenant escalation policy from the PagerDuty REST API.
 2. Invariants:
    - Read-only; the token is sent only to the configured API host and redirects are blocked. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	pagerDutyAccept      = "application/vnd.pagerduty+json;version=2"
	pagerDutyTokenScheme = "Token token="
	pagerDutyPrimary     = 1
	pagerDutySecondary   = 2
	pagerDutyLead        = 3
)

type PagerDutySchedule struct {
	client   *http.Client
	baseURL  string
	maxBytes int64
}

func NewPagerDutySchedule(cfg contracts.Config, transport http.RoundTripper) *PagerDutySchedule {
	client := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.PagerTimeout, BlockRedirects: true, Transport: transport})
	return &PagerDutySchedule{client: client, baseURL: cfg.PagerDutyAPIURL, maxBytes: cfg.MaxWebhookBytes}
}

type pagerDutyOncall struct {
	Level int        `json:"escalation_level"`
	End   *time.Time `json:"end"`
	User  struct {
		Summary string `json:"summary"`
	} `json:"user"`
}

type pagerDutyPolicy struct {
	Policy struct {
		Rules []struct {
			Delay int `json:"escalation_delay_in_minutes"`
		} `json:"escalation_rules"`
	} `json:"escalation_policy"`
}

func (p *PagerDutySchedule) Roster(ctx context.Context, account contracts.PagerDutyAccount, limit int) (out contracts.OncallRoster, err error) {
	policyID := account.PolicyID
	err = instrument.ClientSpan(ctx, contracts.SpanPagerDutyRead, func(ctx context.Context) error {
		var policy pagerDutyPolicy
		if err := p.get(ctx, account, "/escalation_policies/"+url.PathEscape(policyID), &policy); err != nil {
			return err
		}
		var oncalls struct {
			Oncalls []pagerDutyOncall `json:"oncalls"`
		}
		query := url.Values{"escalation_policy_ids[]": {policyID}, "limit": {strconv.Itoa(limit)}}
		if err := p.get(ctx, account, "/oncalls?"+query.Encode(), &oncalls); err != nil {
			return err
		}
		out = pagerDutyRoster(oncalls.Oncalls)
		if rules := policy.Policy.Rules; len(rules) > 0 && out.Secondary != nil {
			out.SecondaryDelayMinutes = &rules[0].Delay
		}
		return nil
	})
	return out, err
}

func pagerDutyRoster(oncalls []pagerDutyOncall) (out contracts.OncallRoster) {
	slots := map[int]**contracts.Responder{pagerDutyPrimary: &out.Primary, pagerDutySecondary: &out.Secondary, pagerDutyLead: &out.Lead}
	for _, o := range oncalls {
		slot := slots[o.Level]
		if slot == nil || *slot != nil {
			continue
		}
		*slot = &contracts.Responder{Name: o.User.Summary, Until: o.End}
		if o.Level == pagerDutyPrimary {
			out.NextShiftStart = o.End
		}
	}
	return out
}

// PageTimes returns when each incident PagerDuty raised on the policy since the given time was created.
func (p *PagerDutySchedule) PageTimes(ctx context.Context, account contracts.PagerDutyAccount, since time.Time, limit int) (out []time.Time, err error) {
	err = instrument.ClientSpan(ctx, contracts.SpanPagerDutyIncidents, func(ctx context.Context) error {
		for offset, more := 0, true; more; {
			var page struct {
				Incidents []struct {
					CreatedAt time.Time `json:"created_at"`
					Policy    struct {
						ID string `json:"id"`
					} `json:"escalation_policy"`
				} `json:"incidents"`
				More bool `json:"more"`
			}
			query := url.Values{"since": {since.UTC().Format(time.RFC3339)}, "limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
			if err := p.get(ctx, account, "/incidents?"+query.Encode(), &page); err != nil {
				return err
			}
			for _, incident := range page.Incidents {
				if incident.Policy.ID == account.PolicyID {
					out = append(out, incident.CreatedAt)
				}
			}
			offset, more = offset+len(page.Incidents), page.More && len(page.Incidents) > 0
		}
		return nil
	})
	return out, err
}

func (p *PagerDutySchedule) get(ctx context.Context, account contracts.PagerDutyAccount, path string, into any) error {
	base := p.baseURL
	if account.APIURL != "" {
		base = strings.TrimRight(account.APIURL, "/")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return pagerPortError(kernel.PortErrorUnavailable, "pagerduty request build failed", err)
	}
	req.Header.Set("Accept", pagerDutyAccept)
	req.Header.Set("Authorization", pagerDutyTokenScheme+account.Token)
	res, err := p.client.Do(req)
	if err != nil {
		return pagerTransportError(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= http.StatusMultipleChoices {
		return pagerStatusError(res)
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, p.maxBytes)).Decode(into); err != nil {
		return pagerPortError(kernel.PortErrorUnavailable, "pagerduty response was not readable", err)
	}
	return nil
}
