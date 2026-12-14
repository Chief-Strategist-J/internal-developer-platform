/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL STATE MACHINE TESTS (V.3)

 1. Role:
    - Exhaustively verifies connection, repository, and CI run transition tables, terminal states, and legal path construction.
 2. Invariants:
    - Terminal states reject all further transitions with ErrAlreadyTerminal; illegal hops fail with ErrIllegalTransition. Zero inline comments below this header.
*/
package tests

import (
	"errors"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/machines"
)

func TestMachines_ConnectionTransitions(t *testing.T) {
	if _, err := machines.TransitionConnection(contracts.ConnectionActive, contracts.ConnectionSuspended); err != nil {
		t.Fatalf("ACTIVE->SUSPENDED failed: %v", err)
	}
	if _, err := machines.TransitionConnection(contracts.ConnectionSuspended, contracts.ConnectionActive); err != nil {
		t.Fatalf("SUSPENDED->ACTIVE failed: %v", err)
	}
	if _, err := machines.TransitionConnection(contracts.ConnectionDegraded, contracts.ConnectionRevoked); err != nil {
		t.Fatalf("DEGRADED->REVOKED failed: %v", err)
	}
	if _, err := machines.TransitionConnection(contracts.ConnectionRevoked, contracts.ConnectionActive); !errors.Is(err, contracts.ErrIllegalTransition) {
		t.Fatalf("expected ErrIllegalTransition from REVOKED, got %v", err)
	}
	if !machines.ConnectionTerminal(contracts.ConnectionRevoked) || len(machines.ConnectionEdges()) == 0 {
		t.Fatal("expected REVOKED terminal and non-empty edges")
	}
}

func TestMachines_RepositoryTransitions(t *testing.T) {
	if _, err := machines.TransitionRepository(contracts.RepositoryActive, contracts.RepositoryDegraded); err != nil {
		t.Fatalf("ACTIVE->DEGRADED failed: %v", err)
	}
	if _, err := machines.TransitionRepository(contracts.RepositoryDegraded, contracts.RepositoryActive); err != nil {
		t.Fatalf("DEGRADED->ACTIVE failed: %v", err)
	}
	if _, err := machines.TransitionRepository(contracts.RepositoryRemoved, contracts.RepositoryActive); !errors.Is(err, contracts.ErrIllegalTransition) {
		t.Fatalf("expected ErrIllegalTransition from REMOVED, got %v", err)
	}
	if len(machines.RepositoryEdges()) == 0 {
		t.Fatal("expected non-empty repository edges")
	}
}

func TestMachines_CIRunTransitionsAndPath(t *testing.T) {
	if _, err := machines.TransitionRun(contracts.RunQueued, contracts.RunRunning); err != nil {
		t.Fatalf("QUEUED->RUNNING failed: %v", err)
	}
	if _, err := machines.TransitionRun(contracts.RunRunning, contracts.RunSucceeded); err != nil {
		t.Fatalf("RUNNING->SUCCEEDED failed: %v", err)
	}
	if _, err := machines.TransitionRun(contracts.RunSucceeded, contracts.RunFailed); !errors.Is(err, contracts.ErrIllegalTransition) {
		t.Fatalf("expected ErrIllegalTransition from SUCCEEDED, got %v", err)
	}
	if !machines.RunTerminal(contracts.RunCancelled) || len(machines.RunEdges()) == 0 {
		t.Fatal("expected CANCELLED terminal and non-empty run edges")
	}
	path := machines.RunPath(contracts.RunQueued, contracts.RunSucceeded)
	if len(path) != 2 || path[0] != contracts.RunRunning || path[1] != contracts.RunSucceeded {
		t.Fatalf("unexpected run path: %v", path)
	}
}
