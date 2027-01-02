/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OFFBOARDING REST HANDLER (V.3 role 02)

 1. Role:
    - Offboarding preview, schedule and cancel endpoints.
 2. Invariants:
    - The actor comes from the token; zero inline comments below header.
*/
package restv1

import (
	"context"
	"net/http"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/service"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

type cancelOffboardingRequest struct {
	Reason string `json:"reason"`
}

func (h *IdentityHandler) HandleOffboarding(w http.ResponseWriter, r *http.Request) {
	orgSpan(w, r, "offboarding", func(ctx context.Context, r *http.Request, meta utils.IngressMetadata) error {
		userID, action, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, constants.EndpointIdentityOffboardingPrefix), "/")
		cmd := service.OffboardCommand{TenantID: meta.TenantID, Actor: meta.UserID, UserID: userID}
		switch {
		case r.Method == http.MethodGet && action == "preview":
			preview, err := h.svc.PreviewOffboarding(ctx, meta.TenantID, userID)
			return respond(w, r, preview, 0, err)
		case r.Method == http.MethodPost && action == "schedule":
			return h.scheduleOffboarding(ctx, w, r, cmd)
		case r.Method == http.MethodPost && action == "cancel":
			return h.cancelOffboarding(ctx, w, r, cmd)
		}
		return writeEnvelopeError(w, r, meta, 0, errors.NewNotFoundError("resource not found"))
	})
}

func (h *IdentityHandler) scheduleOffboarding(ctx context.Context, w http.ResponseWriter, r *http.Request, cmd service.OffboardCommand) error {
	var in contracts.OffboardingRequest
	if err := decodeClosedJSON(r, &in); err != nil {
		return writeEnvelopeError(w, r, utils.IngressMetadata{}, 0, err)
	}
	cmd.Request = in
	record, err := h.svc.ScheduleOffboarding(ctx, cmd)
	return respond(w, r, record, record.Version, err)
}

func (h *IdentityHandler) cancelOffboarding(ctx context.Context, w http.ResponseWriter, r *http.Request, cmd service.OffboardCommand) error {
	var in cancelOffboardingRequest
	if err := decodeClosedJSON(r, &in); err != nil {
		return writeEnvelopeError(w, r, utils.IngressMetadata{}, 0, err)
	}
	version, _ := parseIfMatchVersion(extractIngressMeta(r).IfMatch)
	record, err := h.svc.CancelOffboarding(ctx, cmd, in.Reason, version)
	return respond(w, r, record, record.Version, err)
}
