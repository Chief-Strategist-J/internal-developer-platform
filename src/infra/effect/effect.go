// Package effect records that a request has changed something, so that a failed request is not blindly retried (AP-41).
package effect

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/lib/pq"
)

const transactionWroteSQL = `SELECT txid_current_if_assigned() IS NOT NULL`

type markerKey struct{}

// With makes Mark call mark for work done under the returned context.
func With(ctx context.Context, mark func()) context.Context {
	return context.WithValue(ctx, markerKey{}, mark)
}

// Mark reports that an effect has started.
func Mark(ctx context.Context) {
	if mark, ok := ctx.Value(markerKey{}).(func()); ok {
		mark()
	}
}

// MarkRequest marks an outbound request that can change the other system.
func MarkRequest(req *http.Request) {
	switch req.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		Mark(req.Context())
	}
}

// Commit commits tx and marks the effect when it wrote and the outcome is not a clear refusal by the database.
func Commit(ctx context.Context, tx *sql.Tx) error {
	mark, tracked := ctx.Value(markerKey{}).(func())
	if !tracked {
		return tx.Commit()
	}
	var wrote bool
	if err := tx.QueryRowContext(ctx, transactionWroteSQL).Scan(&wrote); err != nil {
		return err
	}
	err := tx.Commit()
	var refused *pq.Error
	if wrote && !errors.As(err, &refused) {
		mark()
	}
	return err
}
