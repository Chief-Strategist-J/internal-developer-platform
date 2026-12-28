/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG DNS & ACME TLS ADAPTERS (I-04, I-14, I-146)

 1. Role:
    - Real net.Resolver DNS TXT verification adapter and ACME HTTP TLS issuance adapter
    using bounded config timeouts and resilience.NewHTTPClient.
 2. Invariants:
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type NetDNSVerifierAdapter struct {
	resolver *net.Resolver
	timeout  time.Duration
}

func NewNetDNSVerifierAdapter(timeout time.Duration) *NetDNSVerifierAdapter {
	return &NetDNSVerifierAdapter{resolver: net.DefaultResolver, timeout: timeout}
}

func (a *NetDNSVerifierAdapter) VerifyTXTRecord(ctx context.Context, recordName, expectedValue string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "dns.lookup txt", func(ctx context.Context) (bool, error) {
		lookupCtx := ctx
		if a.timeout > 0 {
			var cancel context.CancelFunc
			lookupCtx, cancel = context.WithTimeout(ctx, a.timeout)
			defer cancel()
		}
		records, err := a.resolver.LookupTXT(lookupCtx, recordName)
		if err != nil {
			instrument.AddEvent(ctx, "error.recovered", attribute.String("error.message", err.Error()))
			return false, nil
		}
		for _, r := range records {
			if strings.TrimSpace(r) == expectedValue {
				return true, nil
			}
		}
		return false, nil
	})
}

type HTTPTLSCertIssuerAdapter struct {
	client  *http.Client
	baseURL string
}

func NewHTTPTLSCertIssuerAdapter(baseURL string, timeout time.Duration) *HTTPTLSCertIssuerAdapter {
	return &HTTPTLSCertIssuerAdapter{
		client:  resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

func (a *HTTPTLSCertIssuerAdapter) RequestCertificate(ctx context.Context, dom catalogContracts.AppDomain, issuer, challenge string) (catalogContracts.Certificate, error) {
	return instrument.ClientSpanResult(ctx, "tls.request_certificate", func(ctx context.Context) (catalogContracts.Certificate, error) {
		if a.baseURL == "" {
			return catalogContracts.Certificate{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("tls certificate issuer url is not configured"))
		}
		body, _ := json.Marshal(map[string]any{"hostname": dom.Hostname, "issuer": issuer, "challenge": challenge})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/certificates", bytes.NewReader(body))
		if err != nil {
			return catalogContracts.Certificate{}, instrument.FromExternal(errors.Join(sharedErrors.NewInternalError("tls issuer request is invalid"), err))
		}
		req.Header.Set("Content-Type", "application/json")
		instrument.InjectHTTPHeaders(ctx, req.Header)
		resp, err := a.client.Do(req)
		if err != nil {
			return catalogContracts.Certificate{}, instrument.FromExternal(errors.Join(sharedErrors.NewDownstreamUnavailableError("tls issuer unreachable"), err))
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode >= 400 {
			return catalogContracts.Certificate{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("tls issuer returned non-success status"))
		}
		now := time.Now().UTC()
		return catalogContracts.Certificate{
			TenantID: dom.TenantID, DomainID: dom.ID, Status: "PENDING",
			Issuer: issuer, Challenge: challenge, SubjectAltNames: []string{dom.Hostname},
			AutoRenew: true, LastRenewalAt: &now,
		}, nil
	})
}
