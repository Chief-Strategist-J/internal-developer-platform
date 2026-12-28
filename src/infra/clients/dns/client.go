// Package dns calls the Route 53 and Cloud DNS record APIs with short-lived federated credentials.
package dns

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

var (
	ErrRefused     = errors.New("dns provider refused the request")
	ErrUnavailable = errors.New("dns provider is unavailable")
	ErrRateLimited = errors.New("dns provider rate limited the request")
)

const txtChunkBytes = 255

type Settings struct {
	Integration      string
	BaseURL          string
	Timeout          time.Duration
	MaxResponseBytes int
	MaxRetries       int
}

type Credential struct {
	ProjectID string
	Token     string
	AccessKey string
	SecretKey string

	Account           string
	Region            string
	RequestsPerSecond int
}

type Record struct {
	Name   string
	Type   string
	TTL    int
	Values []string
}

type transport struct {
	settings Settings
	http     *http.Client
	executor *resilience.ResilienceExecutor
	limiters *sync.Map
}

func newTransport(s Settings) transport {
	s.BaseURL = strings.TrimRight(s.BaseURL, "/")
	res := resilience.DefaultResilienceConfig()
	res.IntegrationID, res.Provider, res.MaxRetries = s.Integration, s.Integration, s.MaxRetries
	return transport{settings: s, http: resilience.NewGuardedHTTPClient(s.Timeout, nil), executor: resilience.NewResilienceExecutor(res), limiters: &sync.Map{}}
}

type kernelRetry struct{ err error }

func (k *kernelRetry) Error() string { return k.err.Error() }

func (k *kernelRetry) Unwrap() []error {
	return []error{k.err, &kernel.PortError{Retryable: true}}
}

func (t transport) wait(ctx context.Context, cred Credential) error {
	if cred.RequestsPerSecond <= 0 {
		return ErrUnavailable
	}
	limit := rate.Limit(cred.RequestsPerSecond)
	stored, _ := t.limiters.LoadOrStore(cred.Account, rate.NewLimiter(limit, 1))
	limiter := stored.(*rate.Limiter)
	limiter.SetLimit(limit)
	if limiter.Wait(ctx) != nil {
		return ErrRateLimited
	}
	return nil
}

func (t transport) do(ctx context.Context, cred Credential, idempotent bool, build func(context.Context) (*http.Request, error)) ([]byte, error) {
	if t.settings.BaseURL == "" || t.settings.Timeout <= 0 || t.settings.MaxResponseBytes <= 0 {
		return nil, ErrUnavailable
	}
	var body []byte
	err := t.executor.Execute(ctx, idempotent, func(ctx context.Context) error {
		req, err := build(ctx)
		if err != nil {
			return err
		}
		if err := t.wait(ctx, cred); err != nil {
			return err
		}
		instrument.InjectHTTPHeaders(ctx, req.Header)
		body, err = t.roundTrip(req)
		return err
	})
	return body, err
}

func (t transport) roundTrip(req *http.Request) ([]byte, error) {
	resp, err := t.http.Do(req)
	if err != nil {
		return nil, retryableFailure(ErrUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(t.settings.MaxResponseBytes)+1))
	if err != nil || len(body) > t.settings.MaxResponseBytes {
		return nil, ErrUnavailable
	}
	switch {
	case resp.StatusCode < http.StatusMultipleChoices:
		return body, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, retryableFailure(ErrRateLimited)
	case resp.StatusCode >= http.StatusInternalServerError:
		return nil, retryableFailure(ErrUnavailable)
	}
	return nil, ErrRefused
}

func retryableFailure(err error) error {
	return &kernelRetry{err: err}
}

func fqdn(name string) string { return strings.TrimSuffix(name, ".") + "." }

func bare(name string) string { return strings.TrimSuffix(strings.ReplaceAll(name, `\052`, "*"), ".") }

func encodeValues(recordType string, values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		switch recordType {
		case "TXT":
			v = quoteTXT(v)
		case "CNAME":
			v = fqdn(v)
		}
		out = append(out, v)
	}
	return out
}

func decodeValues(recordType string, values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		switch recordType {
		case "TXT":
			v = unquoteTXT(v)
		case "CNAME":
			v = strings.TrimSuffix(v, ".")
		}
		out = append(out, v)
	}
	return out
}

func quoteTXT(v string) string {
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	var chunks []string
	for len(v) > txtChunkBytes {
		chunks, v = append(chunks, `"`+escape.Replace(v[:txtChunkBytes])+`"`), v[txtChunkBytes:]
	}
	return strings.Join(append(chunks, `"`+escape.Replace(v)+`"`), " ")
}

func unquoteTXT(v string) string {
	var out strings.Builder
	quoted, escaped := false, false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case escaped:
			out.WriteByte(c)
			escaped = false
		case c == '\\':
			escaped = true
		case c == '"':
			quoted = !quoted
		case quoted:
			out.WriteByte(c)
		}
	}
	return out.String()
}
