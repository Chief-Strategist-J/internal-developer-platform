/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL STATE MACHINES (V.3 role 08, SM-01)

 1. Role:
    - Table-driven transition tables for connections, repositories and CI runs; the database trigger enforces the same tables.
 2. Invariants:
    - Terminal states (REVOKED, REMOVED, SUCCEEDED, FAILED, CANCELLED) have no outgoing edge; a same-state move is an illegal transition.
    - Zero inline comments below this header.
*/
package machines

import (
	"fmt"
	"slices"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
)

type Table map[string][]string

var connectionTable = Table{
	contracts.ConnectionActive:    {contracts.ConnectionDegraded, contracts.ConnectionSuspended, contracts.ConnectionRevoked},
	contracts.ConnectionDegraded:  {contracts.ConnectionActive, contracts.ConnectionSuspended, contracts.ConnectionRevoked},
	contracts.ConnectionSuspended: {contracts.ConnectionActive, contracts.ConnectionRevoked},
	contracts.ConnectionRevoked:   {},
}

var repositoryTable = Table{
	contracts.RepositoryActive:   {contracts.RepositoryDegraded, contracts.RepositoryRemoved},
	contracts.RepositoryDegraded: {contracts.RepositoryActive, contracts.RepositoryRemoved},
	contracts.RepositoryRemoved:  {},
}

var runTable = Table{
	contracts.RunQueued:    {contracts.RunRunning, contracts.RunCancelled},
	contracts.RunRunning:   {contracts.RunSucceeded, contracts.RunFailed, contracts.RunCancelled},
	contracts.RunSucceeded: {},
	contracts.RunFailed:    {},
	contracts.RunCancelled: {},
}

func (t Table) Move(from, to string) (string, error) {
	next, known := t[from]
	if !known {
		return from, fmt.Errorf("%w: unknown state %q", contracts.ErrIllegalTransition, from)
	}
	if !slices.Contains(next, to) {
		return from, fmt.Errorf("%w: %s -> %s", contracts.ErrIllegalTransition, from, to)
	}
	return to, nil
}

func (t Table) Terminal(state string) bool {
	next, known := t[state]
	return known && len(next) == 0
}

func (t Table) Edges() [][2]string {
	var out [][2]string
	for from, targets := range t {
		for _, to := range targets {
			out = append(out, [2]string{from, to})
		}
	}
	return out
}

func TransitionConnection(from, to string) (string, error) { return connectionTable.Move(from, to) }

func TransitionRepository(from, to string) (string, error) { return repositoryTable.Move(from, to) }

func TransitionRun(from, to string) (string, error) { return runTable.Move(from, to) }

func ConnectionEdges() [][2]string { return connectionTable.Edges() }

func RepositoryEdges() [][2]string { return repositoryTable.Edges() }

func RunEdges() [][2]string { return runTable.Edges() }

func RunTerminal(state string) bool { return runTable.Terminal(state) }

func ConnectionTerminal(state string) bool { return connectionTable.Terminal(state) }

func RunPath(from, to string) []string {
	if from == contracts.RunQueued && slices.Contains([]string{contracts.RunSucceeded, contracts.RunFailed}, to) {
		return []string{contracts.RunRunning, to}
	}
	return []string{to}
}

var workspaceTable = Table{
	contracts.WorkspaceReady:   {contracts.WorkspaceLocked, contracts.WorkspaceFailed, contracts.WorkspaceCleaned},
	contracts.WorkspaceLocked:  {contracts.WorkspaceReady, contracts.WorkspaceFailed, contracts.WorkspaceCleaned},
	contracts.WorkspaceFailed:  {contracts.WorkspaceReady, contracts.WorkspaceLocked, contracts.WorkspaceCleaned},
	contracts.WorkspaceCleaned: {},
}

var jobTable = Table{
	contracts.JobQueued:    {contracts.JobRunning, contracts.JobCancelled},
	contracts.JobRunning:   {contracts.JobSucceeded, contracts.JobFailed, contracts.JobCancelled},
	contracts.JobSucceeded: {},
	contracts.JobFailed:    {},
	contracts.JobCancelled: {},
}

func TransitionWorkspace(from, to string) (string, error) {
	return workspaceTable.Move(from, to)
}

func TransitionJob(from, to string) (string, error) {
	return jobTable.Move(from, to)
}

func JobTerminal(state string) bool {
	return jobTable.Terminal(state)
}
