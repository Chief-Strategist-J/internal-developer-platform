/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER LOG TYPES (V.3 role 03)

 1. Role:
    - Shapes of the temporary server log copy and its search.
*/
package contracts

import "time"

const (
	PathServerLogs = PathServerByID + "/logs"
	LogJournal     = "system:journal"
)

type LogLine struct {
	ID     int64     `json:"id"`
	Source string    `json:"source"`
	At     time.Time `json:"at"`
	Line   string    `json:"line"`
	Stderr bool      `json:"-"`
}

// LogStream is one time ordered output a log copy continues from.
type LogStream struct {
	Source string
	Stderr bool
}

type LogServer struct{ TenantID, ID string }

type LogQuery struct {
	Since        time.Time
	Source, Text string
	Before       int64
	Limit        int
}

type LogPage struct {
	Items      []LogLine `json:"items"`
	NextCursor string    `json:"nextCursor,omitempty"`
	Sources    []string  `json:"sources"`
}

const (
	PathServerLogSummary = PathServerLogs + "/summary"
	// LogErrorPattern marks a line as an error line (case blind, start of a word).
	LogErrorPattern = `\m(error|fatal|panic|exception)`
)

type LogSummaryQuery struct {
	Since time.Time
	Limit int
}

type LogHour struct {
	Source        string
	Hour          time.Time
	Lines, Errors int
}

// LogActivity is one source's lines, one Hourly entry per hour from the summary's Since.
type LogActivity struct {
	Source string `json:"source"`
	Lines  int    `json:"lines"`
	Errors int    `json:"errors"`
	Hourly []int  `json:"hourly"`
}

// LogError is one group of error lines that differ only in their numbers.
type LogError struct {
	Source    string    `json:"source"`
	Pattern   string    `json:"pattern"`
	Count     int       `json:"count"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Groups    int       `json:"-"`
}

type LogSummary struct {
	Since       time.Time     `json:"since"`
	Sources     []LogActivity `json:"sources"`
	TopErrors   []LogError    `json:"topErrors"`
	ErrorGroups int           `json:"errorGroups"`
}
