/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DECISION RECORD TYPES (V.3 role 02, BR-DEC-01..04)

 1. Role:
    - A change approval record: eligible voters, quorum K of N, deadline, votes, and the adopted decision.
 2. Invariants:
    - An adopted record never changes; a reversal is a new record with supersedes; zero inline comments below this header.
*/
package contracts

import "time"

const (
	DecisionOpen    = "OPEN"
	DecisionAdopted = "ADOPTED"
	VoteYes         = "YES"
	VoteNo          = "NO"
	VoteAbstain     = "ABSTAIN"

	RuleDecisionQuorum     = "deployment-orchestrator.decision-quorum-not-met"
	RuleDecisionOwner      = "deployment-orchestrator.decision-owner-not-eligible"
	RuleDecisionSupersedes = "deployment-orchestrator.decision-supersedes-not-adopted"
	RuleDecisionMember     = "deployment-orchestrator.decision-voter-not-member"

	MaxDecisionTextLen = MaxApprovalReasonLen
)

type Member struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Cursor string `json:"-"`
}

type DecisionVoter struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Choice  string     `json:"choice,omitempty"`
	Comment string     `json:"comment,omitempty"`
	CastAt  *time.Time `json:"castAt,omitempty"`
}

type DecisionTally struct {
	Yes     int `json:"yes"`
	No      int `json:"no"`
	Abstain int `json:"abstain"`
}

type DecisionRecord struct {
	ID              string          `json:"id"`
	TenantID        string          `json:"-"`
	VersionNo       int             `json:"versionNo"`
	SupersedesID    string          `json:"supersedesId,omitempty"`
	Title           string          `json:"title"`
	ChangeClass     string          `json:"changeClass"`
	SubjectRef      string          `json:"subjectRef,omitempty"`
	Quorum          int             `json:"quorum"`
	Deadline        time.Time       `json:"deadline"`
	Status          string          `json:"status"`
	Voters          []DecisionVoter `json:"voters"`
	Tally           DecisionTally   `json:"tally"`
	VotingClosed    bool            `json:"votingClosed"`
	ViewerEligible  bool            `json:"viewerEligible"`
	Rationale       string          `json:"rationale,omitempty"`
	FollowUpOwnerID string          `json:"followUpOwnerId,omitempty"`
	AdoptedBy       string          `json:"adoptedBy,omitempty"`
	AdoptedAt       *time.Time      `json:"adoptedAt,omitempty"`
	CreatedBy       string          `json:"createdBy"`
	CreatedAt       time.Time       `json:"createdAt"`
	Version         int64           `json:"version"`
}

type CreateDecisionRecordRequest struct {
	Title        string    `json:"title"`
	ChangeClass  string    `json:"changeClass"`
	SubjectRef   string    `json:"subjectRef,omitempty"`
	VoterIDs     []string  `json:"voterIds"`
	Quorum       int       `json:"quorum"`
	Deadline     time.Time `json:"deadline"`
	SupersedesID string    `json:"supersedesId,omitempty"`
}

type CastVoteRequest struct {
	Choice  string `json:"choice"`
	Comment string `json:"comment,omitempty"`
}

type AdoptDecisionRequest struct {
	Rationale       string `json:"rationale"`
	FollowUpOwnerID string `json:"followUpOwnerId"`
}
