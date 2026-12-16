/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LOCAL GIT EXECUTION TYPES (5.G, I-83, I-147)

 1. Role:
    - Strongly typed configuration, credential container with zeroization, operation requests, execution results, and domain-neutral errors for go-git/v5 execution.
 2. Invariants:
    - Auth credentials expose Zeroize() and never appear in string formatting or logs. Zero inline comments below this header.
*/
package gitexec

import (
	"errors"
	"time"
)

const redactedMarker = "[REDACTED_CREDENTIAL]"

var (
	ErrPathUnsafe       = errors.New("unsafe workspace or file path")
	ErrHostBlocked      = errors.New("remote host is blocked by policy")
	ErrProtectedBranch  = errors.New("cannot write or push to protected branch")
	ErrQuotaExceeded    = errors.New("workspace disk quota exceeded")
	ErrWorkspaceMissing = errors.New("local workspace does not exist")
	ErrAuthFailed       = errors.New("remote git authentication failed")
	ErrConflict         = errors.New("remote git non-fast-forward or conflict")
	ErrInvalid          = errors.New("invalid git execution request")
)

type Config struct {
	WorkspaceRoot         string
	MaxWorkspaceBytes     int64
	Timeout               time.Duration
	MaxLogBytes           int
	AllowInsecureLoopback bool
}

type Auth struct {
	Username string
	Token    string
	CAPEM    string
}

func (a Auth) String() string { return redactedMarker }

func (a *Auth) Zeroize() {
	if a == nil {
		return
	}
	a.Username = ""
	a.Token = ""
	a.CAPEM = ""
}

type RepoRef struct {
	TenantID         string
	UserID           string
	RepositoryID     string
	WorkspaceRelPath string
	RemoteURL        string
	AllowedHosts     []string
}

type FileWrite struct {
	Path    string
	Content string
}

type OperationRequest struct {
	Repo              RepoRef
	Auth              Auth
	Branch            string
	BaseBranch        string
	HeadBranch        string
	CreateBranch      bool
	Files             []FileWrite
	Message           string
	AuthorName        string
	AuthorEmail       string
	ProtectedBranches []string
	DefaultBranch     string
}

type StatusResult struct {
	Branch    string   `json:"branch"`
	HeadSHA   string   `json:"headSha"`
	Clean     bool     `json:"clean"`
	Modified  []string `json:"modified"`
	Untracked []string `json:"untracked"`
	Staged    []string `json:"staged"`
}

type CompareResult struct {
	BaseRef      string `json:"baseRef"`
	HeadRef      string `json:"headRef"`
	Patch        string `json:"patch"`
	FilesChanged int    `json:"filesChanged"`
}

type LogEntry struct {
	Stream string `json:"stream"`
	Chunk  string `json:"chunk"`
}

type ExecResult struct {
	Branch    string        `json:"branch"`
	CommitSHA string        `json:"commitSha"`
	Status    StatusResult  `json:"status"`
	Compare   CompareResult `json:"compare"`
	Logs      []LogEntry    `json:"logs"`
}
