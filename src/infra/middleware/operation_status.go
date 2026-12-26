package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"internal-developer-platform/src/shared/constants"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type OperationFinder interface {
	FindOperation(ctx context.Context, principalID, opID string) (string, int, error)
}

type OperationResource struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// OperationStatus reports a held or finished request to the principal that sent it (API-002.14).
func OperationStatus(finder OperationFinder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("operationId")
		principal, ok := resolveIdempotencyPrincipal(r)
		if !ok {
			WriteError(w, r, sharederrors.NewUnauthorizedError("authentication is required"))
			return
		}
		state, status, err := finder.FindOperation(r.Context(), principal, id)
		if errors.Is(err, sql.ErrNoRows) {
			WriteError(w, r, sharederrors.NewNotFoundError("operation not found"))
			return
		}
		if err != nil {
			WriteError(w, r, err)
			return
		}
		WriteSuccessEnvelope(w, r, http.StatusOK, OperationResource{ID: id, State: operationState(state, status)})
	}
}

func operationState(recordState string, status int) string {
	switch recordState {
	case constants.IdempotencyStatePendingConfirmation:
		return recordState
	case constants.IdempotencyStateInProgress:
		return constants.OperationStateRunning
	}
	if status >= http.StatusBadRequest {
		return constants.OperationStateFailed
	}
	return constants.OperationStateSucceeded
}
