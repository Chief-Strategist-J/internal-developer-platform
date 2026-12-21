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

type LogDownloadConfig struct {
	MaxLogBytes          int
	MaxArchiveBytes      int
	MaxArchiveEntries    int
	MaxUncompressedBytes int
	AllowedHosts         []string
}

type Config struct {
	Timeout               time.Duration
	MaxResponseBytes      int
	MaxDiffBytes          int
	RequestsPerSecond     int
	MaxConcurrentRequests int
	RetryBudgetRatio      float64
	AllowInsecureLoopback bool
	RetryMaxAttempts      int
	RetryBaseBackoff      time.Duration
	RetryMaxBackoff       time.Duration
	MaxRetryAfter         time.Duration
	CacheTTL              time.Duration
	CacheMaxBytes         int64
	LogDownload           LogDownloadConfig
}

type RequestOptions struct {
	TenantID     string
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

type TreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

type TreeResponse struct {
	SHA       string      `json:"sha"`
	Tree      []TreeEntry `json:"tree"`
	Truncated bool        `json:"truncated"`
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
	Name  string `json:"name"`
	Path  string `json:"path"`
	State string `json:"state"`
}

type WorkflowDispatchRequest struct {
	Ref    string            `json:"ref"`
	Inputs map[string]string `json:"inputs,omitempty"`
}

type WorkflowRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Event      string `json:"event"`
	HTMLURL    string `json:"html_url"`
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	WorkflowID int64  `json:"workflow_id"`
	RunNumber  int64  `json:"run_number"`
	RunAttempt int    `json:"run_attempt"`
	Actor      struct {
		Login string `json:"login"`
	} `json:"actor"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type WorkflowRunsResponse struct {
	TotalCount   int           `json:"total_count"`
	WorkflowRuns []WorkflowRun `json:"workflow_runs"`
}

type CommitListQuery struct {
	Branch string
	Author string
	Path   string
	Since  string
	Until  string
	Page   PageOptions
}

type CommitStats struct {
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Total     int `json:"total"`
}

type CommitFile struct {
	SHA       string `json:"sha"`
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Changes   int    `json:"changes"`
	Patch     string `json:"patch"`
}

type CommitParent struct {
	SHA     string `json:"sha"`
	HTMLURL string `json:"html_url"`
}

type CommitDetailResponse struct {
	SHA     string         `json:"sha"`
	HTMLURL string         `json:"html_url"`
	Commit  CommitDetail   `json:"commit"`
	Stats   CommitStats    `json:"stats"`
	Parents []CommitParent `json:"parents"`
	Files   []CommitFile   `json:"files"`
}

type CommitPullRequest struct {
	ID       int64  `json:"id"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	State    string `json:"state"`
	HTMLURL  string `json:"html_url"`
	Draft    bool   `json:"draft"`
	MergedAt string `json:"merged_at"`
	Head     struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"base"`
}

type WorkflowItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	State     string `json:"state"`
	HTMLURL   string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type WorkflowsResponse struct {
	TotalCount int            `json:"total_count"`
	Workflows  []WorkflowItem `json:"workflows"`
}

type WorkflowRunsQuery struct {
	WorkflowID string
	Branch     string
	Status     string
	Event      string
	HeadSHA    string
	Page       PageOptions
}

type WorkflowJobStep struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	Number      int    `json:"number"`
	StartedAt   string `json:"started_at"`
	CompletedAt string `json:"completed_at"`
}

type WorkflowJob struct {
	ID          int64             `json:"id"`
	RunID       int64             `json:"run_id"`
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Conclusion  string            `json:"conclusion"`
	HTMLURL     string            `json:"html_url"`
	RunnerName  string            `json:"runner_name"`
	StartedAt   string            `json:"started_at"`
	CompletedAt string            `json:"completed_at"`
	Steps       []WorkflowJobStep `json:"steps"`
}

type WorkflowJobsResponse struct {
	TotalCount int           `json:"total_count"`
	Jobs       []WorkflowJob `json:"jobs"`
}

type WorkflowArtifact struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SizeInBytes int64  `json:"size_in_bytes"`
	Expired     bool   `json:"expired"`
	CreatedAt   string `json:"created_at"`
	ExpiresAt   string `json:"expires_at"`
}

type WorkflowArtifactsResponse struct {
	TotalCount int                `json:"total_count"`
	Artifacts  []WorkflowArtifact `json:"artifacts"`
}

type RepoContentResponse struct {
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	Size     int    `json:"size"`
	Content  string `json:"content"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	SHA      string `json:"sha"`
}

type LogEntry struct {
	Name    string
	Content string
}

type LogArchiveResult struct {
	Truncated bool
	Entries   []LogEntry
}

type IdentityResult struct {
	Login  string
	Scopes []string
	Header http.Header
}
