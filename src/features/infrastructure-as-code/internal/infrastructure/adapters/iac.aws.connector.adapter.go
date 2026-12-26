/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AWS CONNECTOR (V.3 role 11)

 1. Role:
    - STS AssumeRoleWithWebIdentity (unsigned query call); the returned role session must belong to the stated account.
 2. Invariants:
    - The temporary credentials in the response are discarded.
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
	Arn string `xml:"AssumeRoleWithWebIdentityResult>AssumedRoleUser>Arn"`
}

func (a *ConnectorAdapter) verifyAWS(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error) {
	var view contracts.CloudIdentityView
	token, err := a.identityToken(conn.Provider)
	if err != nil {
		return view, err
	}
	form := url.Values{
		"Action": {awsSTSAction}, "Version": {awsSTSVersion}, "RoleArn": {conn.RoleARN}, "RoleSessionName": {conn.ConnectionID},
		"WebIdentityToken": {token}, "DurationSeconds": {strconv.Itoa(a.cfg.AWSSessionSeconds)},
	}
	raw, err := a.send(ctx, connectorCall{provider: conn.Provider, tenantID: conn.TenantID, method: http.MethodPost, url: a.cfg.AWSSTSURL, contentType: formEncoded, body: []byte(form.Encode())})
	if err != nil {
		return view, err
	}
	var out awsAssumeResponse
	if xml.Unmarshal(raw, &out) != nil || out.Arn == "" {
		return view, unavailable("AWS STS response could not be read", nil)
	}
	parts := strings.Split(out.Arn, ":")
	if len(parts) < 6 || parts[4] != conn.AccountID {
		return view, refused("the role does not belong to the stated AWS account")
	}
	view.Principal, view.AccountOrProj = out.Arn, parts[4]
	return view, nil
}
