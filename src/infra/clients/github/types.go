/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB CLIENT TYPED CONTRACTS (I-146, I-147, I-157)

 1. Role:
    - Strongly typed request/response structures for GitHub App, OAuth, REST v3 explorer, Git writes, webhooks, and Actions APIs.
 2. Invariants:
    - Zero untyped interface{} or any fields; zero secret values in Error(). Zero inline comments below this header.
*/
package github

import (
	"fmt"
	"net/http"
	"time"
)

type Config struct {
	Timeout               time.Duration
	MaxResponseBytes      int
	RequestsPerSecond     int
	AllowInsecureLoopback bool
	RetryMaxAttempts      int
	RetryBaseBackoff      time.Duration
	RetryMaxBackoff       time.Duration
	MaxRetryAfter         time.Duration
}

type RequestOptions struct {
	BaseURL      string
	AllowedHosts []string
	Token        string
	CAPEM        string
	Headers      map[string]string
}

type RepoRef struct {
	Owner string
	Name  string
}

type PageOptions struct {
	Page    int
	PerPage int
}

type APIError struct {
	StatusCode     int
	Kind           string
	RetryAfter     time.Duration
	UnknownOutcome bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github client error (%s, status=%d)", e.Kind, e.StatusCode)
}

const (
	ErrKindCredential  = "credential"
	ErrKindThrottled   = "throttled"
	ErrKindUnavailable = "unavailable"
	ErrKindNotFound    = "not_found"
	ErrKindConflict    = "conflict"
	ErrKindInvalid     = "invalid"
	ErrKindHostBlocked = "host_blocked"
	ErrKindTooLarge    = "response_too_large"
	ErrKindUnknown     = "outcome_unknown"
)

type UserResponse struct {
	Login string `json:"login"`
}

type Organization struct {
	ID          int64  `json:"id"`
	Login       string `json:"login"`
	Description string `json:"description"`
	AvatarURL   string `json:"avatar_url"`
}

type InstallationAccount struct {
	Login string `json:"login"`
}

type Installation struct {
	ID      int64               `json:"id"`
	Account InstallationAccount `json:"account"`
}

type RepositoryOwner struct {
	Login string `json:"login"`
}

type RepositoryPermissions struct {
	Pull  bool `json:"pull"`
	Push  bool `json:"push"`
	Admin bool `json:"admin"`
}

type Repository struct {
	ID            int64                 `json:"id"`
	Name          string                `json:"name"`
	FullName      string                `json:"full_name"`
	Owner         RepositoryOwner       `json:"owner"`
	DefaultBranch string                `json:"default_branch"`
	Private       bool                  `json:"private"`
	HTMLURL       string                `json:"html_url"`
	Permissions   RepositoryPermissions `json:"permissions"`
}

type InstallationReposResponse struct {
	TotalCount   int          `json:"total_count"`
	Repositories []Repository `json:"repositories"`
}

type BranchCommit struct {
	SHA string `json:"sha"`
}

type Branch struct {
	Name      string       `json:"name"`
	Commit    BranchCommit `json:"commit"`
	Protected bool         `json:"protected"`
}

type CommitAuthor struct {
	Name string `json:"name"`
	Date string `json:"date"`
}

type CommitDetail struct {
	Message string       `json:"message"`
	Author  CommitAuthor `json:"author"`
}

type CommitItem struct {
	SHA     string       `json:"sha"`
	HTMLURL string       `json:"html_url"`
	Commit  CommitDetail `json:"commit"`
}

type CompareResponse struct {
	Status       string       `json:"status"`
	AheadBy      int          `json:"ahead_by"`
	BehindBy     int          `json:"behind_by"`
	TotalCommits int          `json:"total_commits"`
	HTMLURL      string       `json:"html_url"`
	Commits      []CommitItem `json:"commits"`
}

type BranchProtectionResponse struct {
	EnforceAdmins struct {
		Enabled bool `json:"enabled"`
	} `json:"enforce_admins"`
	RequiredPullRequestReviews struct {
		RequiredApprovingReviewCount int  `json:"required_approving_review_count"`
		RequireCodeOwnerReviews      bool `json:"require_code_owner_reviews"`
	} `json:"required_pull_request_reviews"`
	RequiredStatusChecks struct {
		Contexts []string `json:"contexts"`
	} `json:"required_status_checks"`
	AllowForcePushes struct {
		Enabled bool `json:"enabled"`
	} `json:"allow_force_pushes"`
	AllowDeletions struct {
		Enabled bool `json:"enabled"`
	} `json:"allow_deletions"`
}

type RefResponse struct {
	Ref    string `json:"ref"`
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

type CreateRefRequest struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

type PutContentRequest struct {
	Message string `json:"message"`
	Content string `json:"content"`
	Branch  string `json:"branch"`
	SHA     string `json:"sha,omitempty"`
}

type PutContentResponse struct {
	Commit struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
	} `json:"commit"`
}

type CreatePRRequest struct {
	Title string `json:"title"`
	Head  string `json:"head"`
	Base  string `json:"base"`
	Body  string `json:"body,omitempty"`
}

type PullRequestResponse struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
	State   string `json:"state"`
	Head    struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
}

type WebhookConfig struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
	Secret      string `json:"secret,omitempty"`
}

type WebhookRequest struct {
	Name   string        `json:"name,omitempty"`
	Active bool          `json:"active"`
	Events []string      `json:"events,omitempty"`
	Config WebhookConfig `json:"config"`
}

type WebhookResponse struct {
	ID int64 `json:"id"`
}

type InstallationTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type OAuthTokenRequest struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri,omitempty"`
}

type OAuthTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Scope       string `json:"scope"`
	Error       string `json:"error,omitempty"`
}

type WorkflowResponse struct {
	ID    int64  `json:"id"`
	State string `json:"state"`
}

type WorkflowDispatchRequest struct {
	Ref    string            `json:"ref"`
	Inputs map[string]string `json:"inputs,omitempty"`
}

type WorkflowRun struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HTMLURL    string `json:"html_url"`
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
}

type WorkflowRunsResponse struct {
	WorkflowRuns []WorkflowRun `json:"workflow_runs"`
}

type IdentityResult struct {
	Login  string
	Scopes []string
	Header http.Header
}
