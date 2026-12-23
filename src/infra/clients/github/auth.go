/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB APP JWT & OAUTH EXCHANGE (A-04, PQC External Boundary)

 1. Role:
    - Mints short-lived RS256 GitHub App JWTs and exchanges installation tokens or OAuth authorization codes.
 2. Invariants:
    - RS256 signing is scoped strictly to this external GitHub App boundary per adr-pqc-zero-rsa-migration.md.
    - Private keys and tokens never appear in error text. Zero inline comments below this header.
*/
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	spanInstallationToken = "github.token.installation"
	spanOAuthToken        = "github.token.oauth"
)

func MintAppJWT(appID, privateKeyPEM string, now time.Time) (string, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(privateKeyPEM), `\n`, "\n")
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(normalized))
	if err != nil {
		return "", &APIError{StatusCode: http.StatusUnprocessableEntity, Kind: ErrKindCredential}
	}
	claims := jwt.RegisteredClaims{
		Issuer:    strings.TrimSpace(appID),
		IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		return "", &APIError{StatusCode: http.StatusUnprocessableEntity, Kind: ErrKindCredential}
	}
	return signed, nil
}

func (c *Client) ExchangeInstallationToken(ctx context.Context, opts RequestOptions, installationID, appJWT string) (InstallationTokenResponse, error) {
	return instrument.SpanResult(ctx, spanInstallationToken, func(ctx context.Context) (InstallationTokenResponse, error) {
		return c.exchangeInstallationToken(ctx, opts, installationID, appJWT)
	})
}

func (c *Client) exchangeInstallationToken(ctx context.Context, opts RequestOptions, installationID, appJWT string) (InstallationTokenResponse, error) {
	opts.Token = appJWT
	path := "/app/installations/" + url.PathEscape(strings.TrimSpace(installationID)) + "/access_tokens"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path, body: []byte("{}")})
	if err != nil {
		return InstallationTokenResponse{}, err
	}
	out, err := decodeJSON[InstallationTokenResponse](rep.body)
	if err == nil && strings.TrimSpace(out.Token) == "" {
		return out, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	return out, err
}

func (c *Client) ExchangeOAuthCode(ctx context.Context, opts RequestOptions, req OAuthTokenRequest) (OAuthTokenResponse, error) {
	return instrument.SpanResult(ctx, spanOAuthToken, func(ctx context.Context) (OAuthTokenResponse, error) {
		return c.exchangeOAuthCode(ctx, opts, req)
	})
}

func (c *Client) exchangeOAuthCode(ctx context.Context, opts RequestOptions, req OAuthTokenRequest) (OAuthTokenResponse, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return OAuthTokenResponse{}, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: "/login/oauth/access_token", body: raw})
	if err != nil {
		return OAuthTokenResponse{}, err
	}
	out, err := decodeJSON[OAuthTokenResponse](rep.body)
	if err != nil {
		return out, err
	}
	if out.Error != "" || strings.TrimSpace(out.AccessToken) == "" {
		return out, &APIError{StatusCode: http.StatusUnprocessableEntity, Kind: ErrKindCredential}
	}
	return out, nil
}
