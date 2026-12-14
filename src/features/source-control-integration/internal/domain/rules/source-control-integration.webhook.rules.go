/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL WEBHOOK RULES (V.3 role 07, SEC-WEBHOOK, I-51)

 1. Role:
    - Pure per-provider signature verification, secret overlap selection, fail-closed timestamp validation, and strongly typed payload extraction.
 2. Invariants:
    - Every signature comparison is constant time; missing or expired explicit timestamp headers fail closed (never trusts unsigned Date).
    - Zero untyped any/interface{} containers; every function <= 30 non-blank lines. Zero inline comments below this header.
*/
package rules

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type Signature struct {
	Scheme    string
	Header    string
	BasicUser string
	Headers   map[string]string
	Body      []byte
	Now       contracts.Instant
	Window    contracts.Span
}

func mac(secret string, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	for _, part := range parts {
		h.Write(part)
	}
	return h.Sum(nil)
}

func equalHex(want []byte, got string) bool {
	decoded, err := hex.DecodeString(strings.TrimSpace(got))
	return err == nil && hmac.Equal(want, decoded)
}

func VerifySignature(sig Signature, secret string) bool {
	value := sig.Headers[strings.ToLower(sig.Header)]
	if value == "" || secret == "" {
		return false
	}
	switch sig.Scheme {
	case contracts.SchemeHMACPrefixed:
		rest, found := strings.CutPrefix(value, contracts.SignaturePrefix)
		return found && equalHex(mac(secret, sig.Body), rest)
	case contracts.SchemeHMACHex:
		return equalHex(mac(secret, sig.Body), value)
	case contracts.SchemeTokenHeader:
		return subtle.ConstantTimeCompare([]byte(value), []byte(secret)) == 1
	case contracts.SchemeBasicAuth:
		return verifyBasic(value, sig.BasicUser, secret)
	case contracts.SchemeTimestamped:
		return verifyTimestamped(sig, value, secret)
	}
	return false
}

func verifyBasic(header, user, secret string) bool {
	encoded, found := strings.CutPrefix(header, "Basic ")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if !found || err != nil {
		return false
	}
	want := user + ":" + secret
	return subtle.ConstantTimeCompare(raw, []byte(want)) == 1
}

func parseTimestamped(value string) (stamp int64, digest string, ok bool) {
	for _, part := range strings.Split(value, ",") {
		key, val, cut := strings.Cut(strings.TrimSpace(part), "=")
		if !cut {
			continue
		}
		switch key {
		case contracts.TimestampKey:
			parsed, err := strconv.ParseInt(val, 10, 64)
			stamp, ok = parsed, err == nil
		case contracts.SignatureKey:
			digest = val
		}
	}
	return stamp, digest, ok && digest != ""
}

func verifyTimestamped(sig Signature, value, secret string) bool {
	stamp, digest, ok := parseTimestamped(value)
	if !ok {
		return false
	}
	skew := sig.Now.Unix() - stamp
	if skew < 0 {
		skew = -skew
	}
	if skew > int64(sig.Window.Seconds()) {
		return false
	}
	return equalHex(mac(secret, []byte(strconv.FormatInt(stamp, 10)+"."), sig.Body), digest)
}

func VerifyWebhookTimestamp(headers map[string]string, now contracts.Instant, window contracts.Span) bool {
	if window <= 0 {
		return false
	}
	for _, key := range []string{"x-github-hook-timestamp", "x-webhook-timestamp", "x-signature-timestamp"} {
		raw := strings.TrimSpace(headers[key])
		if raw == "" {
			continue
		}
		ts, ok := contracts.ParseWebhookTime(raw)
		if !ok {
			return false
		}
		skew := now.Sub(ts)
		if skew < 0 {
			skew = -skew
		}
		return skew <= window
	}
	return false
}

func WebhookSecretRefs(repo contracts.Repository, now contracts.Instant, overlap contracts.Span) []string {
	refs := []string{repo.WebhookSecretRef}
	if repo.PrevSecretRef != "" && repo.SecretRotatedAt != nil && now.Before(repo.SecretRotatedAt.Add(overlap)) {
		refs = append(refs, repo.PrevSecretRef)
	}
	return refs
}

func WithinReplayWindow(seen, now contracts.Instant, window contracts.Span) bool {
	return now.Sub(seen) <= window
}

type githubWebhookDoc struct {
	Action     string `json:"action"`
	Ref        string `json:"ref"`
	RefType    string `json:"ref_type"`
	After      string `json:"after"`
	Deleted    bool   `json:"deleted"`
	Number     int    `json:"number"`
	EventType  string `json:"eventType"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	WorkflowRun struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HeadBranch string `json:"head_branch"`
		HeadSHA    string `json:"head_sha"`
	} `json:"workflow_run"`
	WorkflowJob struct {
		ID         int64  `json:"id"`
		RunID      int64  `json:"run_id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	} `json:"workflow_job"`
	PullRequest struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Merged bool   `json:"merged"`
		Head   struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
	CheckSuite struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HeadBranch string `json:"head_branch"`
		HeadSHA    string `json:"head_sha"`
	} `json:"check_suite"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	RepositoriesAdded []struct {
		FullName string `json:"full_name"`
	} `json:"repositories_added"`
	RepositoriesRemoved []struct {
		FullName string `json:"full_name"`
	} `json:"repositories_removed"`
}

type gitlabWebhookDoc struct {
	Project struct {
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
	Ref              string `json:"ref"`
	CheckoutSHA      string `json:"checkout_sha"`
	ObjectAttributes struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	} `json:"object_attributes"`
	EventType string `json:"eventType"`
}

type bitbucketWebhookDoc struct {
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Push struct {
		Changes []struct {
			New struct {
				Name   string `json:"name"`
				Target struct {
					Hash string `json:"hash"`
				} `json:"target"`
			} `json:"new"`
		} `json:"changes"`
	} `json:"push"`
	EventType string `json:"eventType"`
}

type azureWebhookDoc struct {
	Resource struct {
		Repository struct {
			Name string `json:"name"`
		} `json:"repository"`
		RefUpdates []struct {
			Name        string `json:"name"`
			NewObjectID string `json:"newObjectId"`
		} `json:"refUpdates"`
	} `json:"resource"`
	EventType string `json:"eventType"`
}

type genericWebhookDoc struct {
	Repository string `json:"repository"`
	Ref        string `json:"ref"`
	SHA        string `json:"sha"`
	RunID      string `json:"runId"`
	State      string `json:"state"`
	EventType  string `json:"eventType"`
}

func decodeTypedJSON[T any](body []byte) (T, error) {
	var doc T
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&doc); err != nil {
		return doc, contracts.ErrInvalid
	}
	return doc, nil
}

func formatInt64ID(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func extractByProvider(kind string, body []byte) (contracts.WebhookEvent, error) {
	switch kind {
	case "github", "gitea":
		return extractGitHubWebhook(body)
	case "gitlab":
		doc, err := decodeTypedJSON[gitlabWebhookDoc](body)
		return contracts.WebhookEvent{Repository: doc.Project.PathWithNamespace, Ref: doc.Ref, SHA: doc.CheckoutSHA, RunID: formatInt64ID(doc.ObjectAttributes.ID), RunState: doc.ObjectAttributes.Status, EventType: doc.EventType}, err
	case "bitbucket":
		return extractBitbucket(body)
	case "azure-devops":
		return extractAzure(body)
	default:
		doc, err := decodeTypedJSON[genericWebhookDoc](body)
		return contracts.WebhookEvent{Repository: doc.Repository, Ref: doc.Ref, SHA: doc.SHA, RunID: doc.RunID, RunState: doc.State, EventType: doc.EventType}, err
	}
}

func extractGitHubWebhook(body []byte) (contracts.WebhookEvent, error) {
	doc, err := decodeTypedJSON[githubWebhookDoc](body)
	if err != nil {
		return contracts.WebhookEvent{}, err
	}
	prNum := doc.Number
	if prNum == 0 {
		prNum = doc.PullRequest.Number
	}
	ev := contracts.WebhookEvent{
		EventType: doc.EventType, Action: doc.Action, Repository: doc.Repository.FullName,
		Ref: doc.Ref, RefType: doc.RefType, SHA: doc.After, DeletedBranch: doc.Deleted,
		RunID: formatInt64ID(doc.WorkflowRun.ID), RunState: firstNonEmpty(doc.WorkflowRun.Conclusion, doc.WorkflowRun.Status),
		JobID: formatInt64ID(doc.WorkflowJob.ID), JobStatus: firstNonEmpty(doc.WorkflowJob.Conclusion, doc.WorkflowJob.Status),
		CheckSuiteID: formatInt64ID(doc.CheckSuite.ID), PullRequestNumber: prNum,
		PullRequestState: doc.PullRequest.State, Merged: doc.PullRequest.Merged, InstallationID: formatInt64ID(doc.Installation.ID),
	}
	applyGitHubSubFields(&ev, doc)
	return ev, nil
}

func applyGitHubSubFields(ev *contracts.WebhookEvent, doc githubWebhookDoc) {
	if ev.SHA == "" {
		ev.SHA = firstNonEmpty(doc.WorkflowRun.HeadSHA, doc.PullRequest.Head.SHA, doc.CheckSuite.HeadSHA)
	}
	if ev.Ref == "" {
		ev.Ref = firstNonEmpty(doc.WorkflowRun.HeadBranch, doc.PullRequest.Head.Ref, doc.CheckSuite.HeadBranch)
	}
	if ev.RunID == "" && doc.WorkflowJob.RunID > 0 {
		ev.RunID = formatInt64ID(doc.WorkflowJob.RunID)
	}
	if ev.RunState == "" {
		ev.RunState = firstNonEmpty(doc.CheckSuite.Conclusion, doc.CheckSuite.Status)
	}
	for _, r := range doc.RepositoriesAdded {
		if r.FullName != "" {
			ev.RepositoriesAdded = append(ev.RepositoriesAdded, r.FullName)
		}
	}
	for _, r := range doc.RepositoriesRemoved {
		if r.FullName != "" {
			ev.RepositoriesRemoved = append(ev.RepositoriesRemoved, r.FullName)
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractBitbucket(body []byte) (contracts.WebhookEvent, error) {
	doc, err := decodeTypedJSON[bitbucketWebhookDoc](body)
	ev := contracts.WebhookEvent{Repository: doc.Repository.FullName, EventType: doc.EventType}
	if len(doc.Push.Changes) > 0 {
		ev.Ref = doc.Push.Changes[0].New.Name
		ev.SHA = doc.Push.Changes[0].New.Target.Hash
	}
	return ev, err
}

func extractAzure(body []byte) (contracts.WebhookEvent, error) {
	doc, err := decodeTypedJSON[azureWebhookDoc](body)
	ev := contracts.WebhookEvent{Repository: doc.Resource.Repository.Name, EventType: doc.EventType}
	if len(doc.Resource.RefUpdates) > 0 {
		ev.Ref = doc.Resource.RefUpdates[0].Name
		ev.SHA = doc.Resource.RefUpdates[0].NewObjectID
	}
	return ev, err
}

func ParseWebhookEvent(spec contracts.ProviderSpec, headers map[string]string, body []byte) (contracts.WebhookEvent, error) {
	ev, err := extractByProvider(spec.Type, body)
	if err != nil {
		return contracts.WebhookEvent{}, err
	}
	if hdrType := headers[strings.ToLower(spec.WebhookEventHeader)]; hdrType != "" {
		ev.EventType = hdrType
	}
	ev.DeliveryID = headers[strings.ToLower(spec.WebhookDeliveryHeader)]
	if ev.DeliveryID == "" {
		sum := sha256.Sum256(body)
		ev.DeliveryID = hex.EncodeToString(sum[:])
	}
	return ev, nil
}
