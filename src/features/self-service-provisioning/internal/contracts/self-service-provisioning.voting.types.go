/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PRIORITY VOTING TYPES

 1. Role:
    - Voting rounds, their items and one voter's placed votes.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

import "time"

type VotingItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	MyVotes     int    `json:"myVotes"`
	TotalVotes  *int   `json:"totalVotes,omitempty"`
}

type VotingRound struct {
	ID              string       `json:"id"`
	Title           string       `json:"title"`
	VotesPerPerson  int          `json:"votesPerPerson"`
	MaxVotesPerItem int          `json:"maxVotesPerItem"`
	ClosesAt        time.Time    `json:"closesAt"`
	Closed          bool         `json:"closed"`
	CreatedAt       time.Time    `json:"createdAt"`
	CreatedBy       string       `json:"-"`
	Items           []VotingItem `json:"items"`
}

type VotingItemRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type VotingRoundRequest struct {
	Title           string              `json:"title"`
	VotesPerPerson  int                 `json:"votesPerPerson"`
	MaxVotesPerItem int                 `json:"maxVotesPerItem"`
	ClosesAt        time.Time           `json:"closesAt"`
	Items           []VotingItemRequest `json:"items"`
}

type VoteRef struct {
	TenantID string
	VoterID  string
	RoundID  string
	ItemID   string
}

type VoteBudget struct {
	VotesPerPerson  int
	MaxVotesPerItem int
	Placed          int
	OnItem          int
	Closed          bool
}
