/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AWS CONNECTOR (V.3 role 11)

 1. Role:
    - STS AssumeRoleWithWebIdentity (unsigned query call); the returned role session must belong to the stated account.
 2. Invariants:
    - Verification discards the temporary credentials; a session hands them to the caller and never stores or logs them.
*/
package adapters

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

const (
	awsSTSAction  = "AssumeRoleWithWebIdentity"
	awsSTSVersion = "2011-06-15"
	formEncoded   = "application/x-www-form-urlencoded"
)

type awsAssumeResponse struct {
	Arn          string `xml:"AssumeRoleWithWebIdentityResult>AssumedRoleUser>Arn"`
	AccessKeyID  string `xml:"AssumeRoleWithWebIdentityResult>Credentials>AccessKeyId"`
	SecretKey    string `xml:"AssumeRoleWithWebIdentityResult>Credentials>SecretAccessKey"`
	SessionToken string `xml:"AssumeRoleWithWebIdentityResult>Credentials>SessionToken"`
}

func (a *ConnectorAdapter) verifyAWS(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	var view contracts.CloudIdentityView
	out, err := a.assumeAWS(ctx, conn)
	if err != nil {
		return view, err
	}
	view.Principal, view.AccountOrProj = out.Arn, conn.AccountID
	return view, nil
}

func (a *ConnectorAdapter) assumeAWS(ctx context.Context, conn contracts.CloudConnection) (awsAssumeResponse, error) {
	var out awsAssumeResponse
	token, err := a.identityToken(conn.Provider)
	if err != nil {
		return out, err
	}
	form := url.Values{
		"Action": {awsSTSAction}, "Version": {awsSTSVersion}, "RoleArn": {conn.RoleARN}, "RoleSessionName": {conn.ConnectionID},
		"WebIdentityToken": {token}, "DurationSeconds": {strconv.Itoa(a.cfg.AWSSessionSeconds)},
	}
	raw, err := a.send(ctx, connectorCall{provider: conn.Provider, tenantID: conn.TenantID, method: http.MethodPost, url: a.cfg.AWSSTSURL, contentType: formEncoded, body: []byte(form.Encode())})
	if err != nil {
		return out, err
	}
	if xml.Unmarshal(raw, &out) != nil || out.Arn == "" {
		return out, unavailable("AWS STS response could not be read", nil)
	}
	parts := strings.Split(out.Arn, ":")
	if len(parts) < 6 || parts[4] != conn.AccountID {
		return out, refused("the role does not belong to the stated AWS account")
	}
	return out, nil
}
