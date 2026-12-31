/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MONITORING CONNECTION RULES (V.3 role 05)

  - Closed source list; the address is normalised without a trailing slash.
  - An omitted token keeps the saved one; an empty token clears it.
  - A saved token never follows a changed scheme, host or port: the save is refused until the token is entered again.
  - Private addresses are not judged here: the guarded client decides at dial time on the resolved IP.
  - Zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func NormalizeConnection(source string, req contracts.SaveConnectionRequest) (string, error) {
	if !contracts.KnownSource(source) {
		return "", contracts.PathIssue(contracts.PathConnectionSource, contracts.MsgUnknownConnSource)
	}
	base := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(base, "#") {
		return "", bodyIssue("baseUrl", contracts.MsgBaseURL)
	}
	if req.Token != nil && strings.ContainsFunc(*req.Token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", bodyIssue("token", contracts.MsgToken)
	}
	return base, nil
}

func CheckKeptToken(previous contracts.ConnectionRecord, baseURL string, token *string) error {
	if token != nil || previous.SecretRef == "" || sameOrigin(previous.BaseURL, baseURL) {
		return nil
	}
	return bodyIssue("token", contracts.MsgTokenReentry)
}

func sameOrigin(a, b string) bool {
	x, errA := url.Parse(a)
	y, errB := url.Parse(b)
	return errA == nil && errB == nil && x.Scheme == y.Scheme && strings.EqualFold(x.Host, y.Host)
}

var linkLocalRanges = []netip.Prefix{netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("fe80::/10")}

func PrivateRanges(configured []string) ([]string, error) {
	out := make([]string, 0, len(configured))
	for _, raw := range configured {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || slices.ContainsFunc(linkLocalRanges, prefix.Overlaps) {
			return nil, fmt.Errorf(contracts.MsgPrivateRange, raw)
		}
		out = append(out, raw)
	}
	return out, nil
}

func CheckIfMatch(found bool, version int64, ifMatch string) error {
	switch {
	case found && ifMatch == "":
		return sharedErrors.NewPreconditionRequiredError(contracts.MsgIfMatchRequired)
	case ifMatch != "" && (!found || ifMatch != contracts.ConnectionETag(version)):
		return sharedErrors.NewPreconditionFailedError(contracts.MsgIfMatchStale)
	}
	return nil
}

func bodyIssue(name, detail string) error {
	return &contracts.InvalidError{Issues: []contracts.FieldIssue{{Pointer: contracts.BodyPointerPrefix + name, Detail: detail, Rule: contracts.RuleValidation}}}
}
