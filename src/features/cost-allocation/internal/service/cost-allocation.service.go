/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION SERVICE (V.3 role 06, CA-01, CA-02, CA-03, CA-08, CA-11, CF-04)

1. Purpose:
   - Stateless orchestrator implementing CostAllocationServicePort:
       RunAllocation   strict-parse -> allocate -> reconcile -> hash -> persist the input snapshot and result.
                       Idempotent by run id: the same inputs return the stored result; different inputs conflict.
       ReplayRun       recompute from the stored snapshot and compare result hashes (CA-02).
       PublishStatement only a RECONCILED run without blocking violations moves to PUBLISHED (CA-01, CA-08, CA-11).
       GetRun          read a stored run.
   - Every operation opens a service span and explains itself: invoice month, rule version, state, difference,
     violation codes, and one event per violation (VIII.2).
2. Invariants:
   - Holds no mutable state; the only IO is through RepositoryPort and span recording.
   - Port errors are mapped once, here, into application errors (E-01).
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	stderrors "errors"
	"sort"
	"strings"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/machines"
	"internal-developer-platform/src/features/cost-allocation/internal/domain/rules"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"

	"go.opentelemetry.io/otel/attribute"
)

type CostAllocationService struct {
	repo ports.RepositoryPort
}

func NewCostAllocationService(repo ports.RepositoryPort) *CostAllocationService {
	return &CostAllocationService{repo: repo}
}

func mapPortErrorToApplicationError(err error) error {
	var portErr *kernel.PortError
	if !stderrors.As(err, &portErr) {
		return errors.NewInternalError("cost allocation persistence failure", err)
	}
	switch portErr.Kind {
	case kernel.PortErrorNotFound:
		return errors.NewNotFoundError(portErr.Message)
	case kernel.PortErrorConflict:
		return errors.NewConflictError(portErr.Message)
	}
	return errors.NewInternalError("cost allocation persistence failure", err)
}

func mapAllocationToSummary(allocation contracts.Allocation) string {
	codes := make([]string, 0, len(allocation.Violations))
	for _, violation := range allocation.Violations {
		codes = append(codes, violation.Code)
	}
	sort.Strings(codes)
	return strings.Join(codes, ",")
}

func annotateAllocation(ctx context.Context, allocation contracts.Allocation) {
	observability.AnnotateSpan(ctx,
		attribute.String("cost.invoice_month", allocation.InvoiceMonth),
		attribute.String("cost.rule_version", allocation.RuleVersion),
		attribute.String("cost.state", string(allocation.State)),
		attribute.Int64("cost.difference_minor", allocation.DifferenceMinor),
		attribute.Int("cost.violation.count", len(allocation.Violations)),
		attribute.String("cost.violation.codes", mapAllocationToSummary(allocation)))
	for _, violation := range allocation.Violations {
		observability.AddSpanEvent(ctx, "invariant.violated",
			attribute.String("invariant", violation.Invariant), attribute.String("code", violation.Code),
			attribute.String("severity", string(violation.Severity)), attribute.String("message", violation.Message))
	}
}

func domainSpan(ctx context.Context, name string, fn func() error) (err error) {
	_ = instrument.SpanWithDepth(ctx, contracts.SpanDomainPrefix+name, instrument.D2, func(context.Context) error {
		err = fn()
		return err
	})
	return err
}

func evaluateAllocation(ctx context.Context, input contracts.AllocationInput) (allocation contracts.Allocation) {
	instrument.Step(ctx, contracts.SpanDomainPrefix+"evaluate_allocation", func(context.Context) string {
		allocation = rules.EvaluateAllocation(input)
		allocation.ResultHash = rules.EvaluateResultHash(allocation)
		return ""
	})
	return allocation
}

func validateInput(ctx context.Context, input contracts.AllocationInput) error {
	return domainSpan(ctx, "evaluate_input_schema", func() error {
		if err := contracts.EvaluateInputSchema(input); err != nil {
			observability.AnnotateSpan(ctx, attribute.Bool("cost.validation.rejected", true), attribute.String("cost.validation.reason", err.Error()))
			return errors.NewValidationError(err.Error())
		}
		return nil
	})
}

func checkPublishable(ctx context.Context, result contracts.Allocation) error {
	return domainSpan(ctx, "check_publishable", func() error {
		if !machines.CanPublish(result.State, result.Violations) {
			return errors.NewConflictError("statement is not publishable in state " + string(result.State))
		}
		if err := machines.EvaluateTransition(result.State, contracts.StatementStatePublished); err != nil {
			return errors.NewConflictError(err.Error())
		}
		return nil
	})
}

func (s *CostAllocationService) saveOrReturnExisting(ctx context.Context, run contracts.Run) (contracts.Allocation, error) {
	err := s.repo.SaveRun(ctx, run)
	if err == nil {
		return run.Result, nil
	}
	existing, getErr := s.repo.GetRun(ctx, run.Input.RunID)
	if getErr != nil {
		return contracts.Allocation{}, mapPortErrorToApplicationError(err)
	}
	if existing.Result.InputsHash != run.Result.InputsHash {
		return contracts.Allocation{}, errors.NewConflictError("run id already used with different inputs")
	}
	return existing.Result, nil
}

func (s *CostAllocationService) RunAllocation(ctx context.Context, input contracts.AllocationInput) (contracts.Allocation, error) {
	return observability.RunTraced(ctx, "cost_allocation.service.run_allocation",
		func(ctx context.Context) (contracts.Allocation, error) {
			if err := validateInput(ctx, input); err != nil {
				return contracts.Allocation{}, err
			}
			allocation := evaluateAllocation(ctx, input)
			annotateAllocation(ctx, allocation)
			return s.saveOrReturnExisting(ctx, contracts.Run{Input: input, Result: allocation})
		})
}

func (s *CostAllocationService) ReplayRun(ctx context.Context, runID string) (contracts.ReplayReport, error) {
	return observability.RunTraced(ctx, "cost_allocation.service.replay_run",
		func(ctx context.Context) (contracts.ReplayReport, error) {
			run, err := s.repo.GetRun(ctx, runID)
			if err != nil {
				return contracts.ReplayReport{}, mapPortErrorToApplicationError(err)
			}
			replayHash := evaluateAllocation(ctx, run.Input).ResultHash
			observability.AnnotateSpan(ctx, attribute.Bool("cost.replay.reproduced", replayHash == run.Result.ResultHash))
			return contracts.ReplayReport{RunID: runID, Reproduced: replayHash == run.Result.ResultHash,
				StoredHash: run.Result.ResultHash, ReplayHash: replayHash}, nil
		})
}

func (s *CostAllocationService) PublishStatement(ctx context.Context, runID string) (contracts.Allocation, error) {
	return observability.RunTraced(ctx, "cost_allocation.service.publish_statement",
		func(ctx context.Context) (contracts.Allocation, error) {
			run, err := s.repo.GetRun(ctx, runID)
			if err != nil {
				return contracts.Allocation{}, mapPortErrorToApplicationError(err)
			}
			annotateAllocation(ctx, run.Result)
			if err := checkPublishable(ctx, run.Result); err != nil {
				return contracts.Allocation{}, err
			}
			updated, err := s.repo.UpdateState(ctx, runID, run.Result.State, contracts.StatementStatePublished)
			if err != nil {
				return contracts.Allocation{}, mapPortErrorToApplicationError(err)
			}
			return updated.Result, nil
		})
}

type pagedCostRepo interface {
	ListPublishedLinesPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.StatementLine, error)
}

func (s *CostAllocationService) ListPublishedLines(ctx context.Context, tenantID string) ([]contracts.StatementLine, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_published_lines", func(ctx context.Context) ([]contracts.StatementLine, error) {
		return s.repo.ListPublishedLines(ctx, tenantID)
	})
}

func (s *CostAllocationService) ListPublishedLinesPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.StatementLine, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"list_published_lines_page", func(ctx context.Context) ([]contracts.StatementLine, error) {
		if p, ok := s.repo.(pagedCostRepo); ok {
			return p.ListPublishedLinesPage(ctx, tenantID, cursor, limit)
		}
		return s.repo.ListPublishedLines(ctx, tenantID)
	})
}

func (s *CostAllocationService) GetRun(ctx context.Context, runID string) (contracts.Run, error) {
	return observability.RunTraced(ctx, "cost_allocation.service.get_run",
		func(ctx context.Context) (contracts.Run, error) {
			run, err := s.repo.GetRun(ctx, runID)
			if err != nil {
				return contracts.Run{}, mapPortErrorToApplicationError(err)
			}
			return run, nil
		})
}

func (s *CostAllocationService) ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error) {
	return observability.RunTraced(ctx, "cost_allocation.service.resolve_billing_account",
		func(ctx context.Context) (string, error) {
			if strings.TrimSpace(tenantID) == "" {
				return "", errors.NewValidationError("tenant_id is required")
			}
			acct, err := s.repo.ResolveTenantBillingAccount(ctx, tenantID)
			if err != nil {
				return "", mapPortErrorToApplicationError(err)
			}
			return acct, nil
		})
}

func (s *CostAllocationService) UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error {
	return observability.WithSpan(ctx, "cost_allocation.service.upsert_billing_account",
		func(ctx context.Context) error {
			if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(billingAccountID) == "" {
				return errors.NewValidationError("tenant_id and billing_account_id are required")
			}
			if err := s.repo.UpsertTenantBillingAccount(ctx, strings.TrimSpace(tenantID), strings.TrimSpace(billingAccountID)); err != nil {
				return mapPortErrorToApplicationError(err)
			}
			return nil
		})
}
