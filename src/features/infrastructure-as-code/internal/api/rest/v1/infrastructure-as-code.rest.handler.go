/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE REST HANDLER (V.3 role 02, API v2.0, OB v4.0)

1. Purpose:
   - HTTP ingress for the IaC API: parses strict JSON, builds the Principal ONLY from the verified credential, opens the handler span,
     maps results to envelopes with ETag and Location, and maps typed errors once at the boundary.
2. Invariants:
   - No verified principal means 401; a tenant, actor or approver in the body is rejected by the strict decoder (no such field exists).
   - Header tenant/user mismatches against the credential are 403 (middleware.VerifyPrincipalMatch).
   - Unknown errors are never echoed: WriteDomainError falls back to a generic 500; dependency failures are 503 with Retry-After.
   - Zero inline comments below this header.
*/

package restv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const featureName = "infrastructure-as-code"

type InfrastructureAsCodeHandler struct {
	svc     *service.InfrastructureAsCodeService
	ssePoll time.Duration
}

func NewInfrastructureAsCodeHandler(svc *service.InfrastructureAsCodeService, ssePoll time.Duration) *InfrastructureAsCodeHandler {
	return &InfrastructureAsCodeHandler{svc: svc, ssePoll: ssePoll}
}

type call struct {
	w   http.ResponseWriter
	r   *http.Request
	who contracts.Principal
	ctx context.Context
}

func principalOf(r *http.Request) (contracts.Principal, error) {
	sub := middleware.GetSubjectFromContext(r.Context())
	if sub == nil || sub.ID == "" || sub.TenantID == "" {
		return contracts.Principal{}, sharederrors.NewUnauthorizedError("a verified principal is required")
	}
	if err := middleware.VerifyPrincipalMatch(r, ""); err != nil {
		return contracts.Principal{}, err
	}
	return contracts.Principal{ID: sub.ID, TenantID: sub.TenantID, Roles: sub.Roles}, nil
}

func (h *InfrastructureAsCodeHandler) handle(op string, fn func(c call) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instrument.RecordRoute(r)
		meta := middleware.ExtractIngressMetadata(r)
		ctx := observability.WithTenantID(r.Context(), meta.TenantID)
		spec := instrument.RoleSpanSpec{Feature: featureName, Role: "handler", Op: op, MinDepth: instrument.D2}
		_ = instrument.WrapRole(ctx, spec, func(ctx context.Context) error {
			who, err := principalOf(r)
			if err == nil {
				err = fn(call{w: w, r: r, who: who, ctx: ctx})
			}
			if err != nil {
				instrument.Log(ctx, observability.LogLevelWarn, "infrastructure-as-code request rejected", observability.String("op", op))
				middleware.WriteDomainError(w, r, err, http.StatusInternalServerError)
			}
			return err
		}, attribute.String("http.method", r.Method))
	}
}

func fromAPI[T any](c call, parse func() (T, error)) (T, error) {
	return instrument.SpanResultWithDepth(c.ctx, contracts.SpanSchemaFromAPI, instrument.D2, func(context.Context) (T, error) {
		return parse()
	})
}

func decode[T any](c call) (T, error) {
	var in T
	if status, code, err := middleware.DecodeStrictJSON(c.r, &in); err != nil {
		return in, &sharederrors.ApplicationError{StatusCode: status, CanonicalCode: code, Message: "request body rejected"}
	}
	return in, nil
}

func ifMatch(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(middleware.ExtractIngressMetadata(r).IfMatch)
	if raw == "" {
		return 0, sharederrors.NewPreconditionRequiredError("If-Match is required")
	}
	v, err := strconv.ParseInt(strings.Trim(strings.TrimPrefix(raw, "W/"), `"`), 10, 64)
	if err != nil {
		return 0, sharederrors.NewValidationError("If-Match must carry the resource version")
	}
	return v, nil
}

func (c call) ok(status int, data any, version int64, location string) error {
	if location != "" {
		c.w.Header().Set(constants.HeaderLocation, location)
	}
	middleware.WriteVersionedSuccessEnvelope(c.w, c.r, status, data, version)
	return nil
}

func (c call) idemKey() string {
	return middleware.ExtractIngressMetadata(c.r).IdempotencyKey
}

func (c call) tail(prefix, suffix string) string {
	return strings.TrimSuffix(strings.TrimPrefix(c.r.URL.Path, prefix), suffix)
}

// servePage reads one row more than the page holds, so the cursor knows whether another page follows.
func servePage[T any](c call, id func(T) string, seed string, list func(contracts.PageAfter) ([]T, error)) error {
	page, err := middleware.ParsePageRequest(c.r, middleware.BuildFilterHash(seed+c.who.TenantID))
	if err != nil {
		return err
	}
	items, err := list(contracts.PageAfter{ID: page.LastID, Limit: page.Limit + 1})
	if err != nil {
		return err
	}
	paged, req := middleware.FinalizeCursorPage(c.r.WithContext(c.ctx), page, items, id)
	middleware.WriteSuccessEnvelope(c.w, req, http.StatusOK, paged)
	return nil
}

func paginate[T any](c call, items []T, id func(T) string, seed string) error {
	paged, req, err := middleware.PaginateSlice(c.r.WithContext(c.ctx), items, id, middleware.BuildFilterHash(seed+c.who.TenantID))
	if err != nil {
		return err
	}
	middleware.WriteSuccessEnvelope(c.w, req, http.StatusOK, paged)
	return nil
}

func (h *InfrastructureAsCodeHandler) Modules() http.HandlerFunc {
	return h.handle("modules", func(c call) error {
		items, err := h.svc.Modules(c.ctx, c.who)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, items, 0, "")
	})
}

func (h *InfrastructureAsCodeHandler) ModulePrice() http.HandlerFunc {
	return h.handle("module_price", func(c call) error {
		parts := strings.Split(strings.Trim(c.tail(PathModules+"/", ""), "/"), "/")
		if len(parts) != modulePriceParts || parts[1] != segVersions || parts[3] != segPrice {
			return sharederrors.NewNotFoundError("unknown catalog resource")
		}
		rows, err := h.svc.ModulePrice(c.ctx, c.who, parts[0], parts[2])
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, rows, 0, "")
	})
}

func (h *InfrastructureAsCodeHandler) PlanPreview() http.HandlerFunc {
	return h.handle("plan_preview", func(c call) error {
		body, err := decode[contracts.RequestBody](c)
		if err != nil {
			return err
		}
		in, err := fromAPI(c, func() (contracts.CreateInput, error) { return contracts.FromAPIRequest(body) })
		if err != nil {
			return err
		}
		out, err := h.svc.Preview(c.ctx, c.who, in)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, 0, "")
	})
}

func (h *InfrastructureAsCodeHandler) CreateRun() http.HandlerFunc {
	return h.handle("create_run", func(c call) error {
		body, err := decode[contracts.RequestBody](c)
		if err != nil {
			return err
		}
		in, err := fromAPI(c, func() (contracts.CreateInput, error) { return contracts.FromAPIRequest(body) })
		if err != nil {
			return err
		}
		run, err := h.svc.CreateRun(c.ctx, c.who, in, c.idemKey())
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, run, run.Version, PathRuns+"/"+run.PublicID)
	})
}

func (h *InfrastructureAsCodeHandler) ListRuns() http.HandlerFunc {
	return h.handle("list_runs", func(c call) error {
		items, err := h.svc.ListRuns(c.ctx, c.who, contracts.RunFilter{Status: strings.ToUpper(c.r.URL.Query().Get(queryStatus))})
		if err != nil {
			return err
		}
		return paginate(c, items, func(r contracts.Run) string { return r.PublicID }, "runs")
	})
}

func (h *InfrastructureAsCodeHandler) GetRun() http.HandlerFunc {
	return h.handle("get_run", func(c call) error {
		run, err := h.svc.GetRun(c.ctx, c.who, c.tail(PathRuns+"/", ""))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, run, run.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) ApproveRun() http.HandlerFunc {
	return h.handle("approve_run", func(c call) error {
		body, err := decode[contracts.ApproveBody](c)
		if err != nil {
			return err
		}
		hash, err := fromAPI(c, func() (string, error) { return contracts.FromAPIApprove(body) })
		if err != nil {
			return err
		}
		run, err := h.svc.Approve(c.ctx, c.who, c.tail(PathRuns+"/", suffixApprove), hash)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, run, run.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) CancelRun() http.HandlerFunc {
	return h.handle("cancel_run", func(c call) error {
		body, err := decode[contracts.CancelBody](c)
		if err != nil {
			return err
		}
		run, err := h.svc.Cancel(c.ctx, c.who, c.tail(PathRuns+"/", suffixCancel), strings.TrimSpace(body.Reason))
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, run, run.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) RunEvents() http.HandlerFunc {
	return h.handle("run_events", func(c call) error {
		id := c.tail(PathRuns+"/", suffixEvents)
		run, err := h.svc.GetRun(c.ctx, c.who, id)
		if err != nil {
			return err
		}
		flusher, ok := c.w.(http.Flusher)
		if !ok {
			return sharederrors.NewInternalError("streaming unsupported")
		}
		c.w.Header().Set(constants.HeaderContentType, contentTypeSSE)
		c.w.WriteHeader(http.StatusOK)
		return h.stream(c, run, flusher)
	})
}

func (h *InfrastructureAsCodeHandler) stream(c call, run contracts.Run, flusher http.Flusher) error {
	ticker := time.NewTicker(h.ssePoll)
	defer ticker.Stop()
	last := int64(-1)
	rc := http.NewResponseController(c.w)
	for {
		if run.Version != last {
			if err := h.writeFrame(c.w, rc, run); err != nil {
				logStreamEnd(c.ctx, err)
				return nil
			}
			flusher.Flush()
			last = run.Version
		}
		if h.svc.Terminal(run) {
			return nil
		}
		select {
		case <-c.ctx.Done():
			return nil
		case <-ticker.C:
			next, err := h.svc.GetRun(c.ctx, c.who, run.PublicID)
			if err != nil {
				logStreamEnd(c.ctx, err)
				return nil
			}
			run = next
		}
	}
}

func (h *InfrastructureAsCodeHandler) writeFrame(w http.ResponseWriter, rc *http.ResponseController, run contracts.Run) error {
	if err := rc.SetWriteDeadline(time.Now().Add(h.ssePoll)); err != nil {
		return err
	}
	return writeSSE(w, run)
}

func (h *InfrastructureAsCodeHandler) ListResources() http.HandlerFunc {
	return h.handle("list_resources", func(c call) error {
		q := c.r.URL.Query()
		filter := contracts.ResourceFilter{Env: q.Get(queryEnv), Cloud: q.Get(queryCloud)}
		return servePage(c, func(r contracts.Resource) string { return r.PublicID }, "resources"+filter.Env+filter.Cloud, func(page contracts.PageAfter) ([]contracts.Resource, error) {
			return h.svc.ListResources(c.ctx, c.who, filter, page)
		})
	})
}

func (h *InfrastructureAsCodeHandler) PatchResource() http.HandlerFunc {
	return h.handle("patch_resource", func(c call) error {
		expected, err := ifMatch(c.r)
		if err != nil {
			return err
		}
		body, err := decode[contracts.PatchResourceBody](c)
		if err != nil {
			return err
		}
		patch, err := fromAPI(c, func() (map[string]any, error) { return contracts.FromAPIPatch(body) })
		if err != nil {
			return err
		}
		run, err := h.svc.PatchResource(c.ctx, c.who, c.tail(PathResources+"/", ""), patch, service.ChangeRequest{Expected: expected, Key: c.idemKey()})
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, run, run.Version, PathRuns+"/"+run.PublicID)
	})
}

func (h *InfrastructureAsCodeHandler) DeleteResource() http.HandlerFunc {
	return h.handle("delete_resource", func(c call) error {
		expected, err := ifMatch(c.r)
		if err != nil {
			return err
		}
		body, err := decode[contracts.DeleteResourceBody](c)
		if err != nil {
			return err
		}
		req := service.ChangeRequest{Expected: expected, Key: c.idemKey(), Retention: contracts.FromAPIDelete(body)}
		run, err := h.svc.DeleteResource(c.ctx, c.who, c.tail(PathResources+"/", ""), req)
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, run, run.Version, PathRuns+"/"+run.PublicID)
	})
}

func (h *InfrastructureAsCodeHandler) Cost() http.HandlerFunc {
	return h.handle("cost", func(c call) error {
		q := c.r.URL.Query()
		out, err := h.svc.CostSummary(c.ctx, c.who, contracts.ResourceFilter{Env: q.Get(queryEnv), Cloud: q.Get(queryCloud)})
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, 0, "")
	})
}

func (h *InfrastructureAsCodeHandler) ListSavings() http.HandlerFunc {
	return h.handle("list_savings", func(c call) error {
		return servePage(c, func(s contracts.Savings) string { return s.PublicID }, "savings", func(page contracts.PageAfter) ([]contracts.Savings, error) {
			return h.svc.ListSavings(c.ctx, c.who, page)
		})
	})
}

func (h *InfrastructureAsCodeHandler) AcceptSavings() http.HandlerFunc {
	return h.handle("accept_savings", func(c call) error {
		run, err := h.svc.AcceptSavings(c.ctx, c.who, c.tail(PathSavings+"/", suffixAccept))
		if err != nil {
			return err
		}
		return c.ok(http.StatusAccepted, run, run.Version, PathRuns+"/"+run.PublicID)
	})
}

func (h *InfrastructureAsCodeHandler) ListDrift() http.HandlerFunc {
	return h.handle("list_drift", func(c call) error {
		stack := c.r.URL.Query().Get(queryStack)
		return servePage(c, func(f contracts.DriftFinding) string { return f.PublicID }, "drift"+stack, func(page contracts.PageAfter) ([]contracts.DriftFinding, error) {
			return h.svc.ListDrift(c.ctx, c.who, stack, page)
		})
	})
}

func (h *InfrastructureAsCodeHandler) ResolveDrift() http.HandlerFunc {
	return h.handle("resolve_drift", func(c call) error {
		body, err := decode[contracts.ResolveDriftBody](c)
		if err != nil {
			return err
		}
		action, err := fromAPI(c, func() (string, error) { return contracts.FromAPIResolve(body) })
		if err != nil {
			return err
		}
		f, err := h.svc.ResolveDrift(c.ctx, c.who, c.tail(PathDrift+"/", suffixResolve), action)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, f, f.Version, "")
	})
}

func (h *InfrastructureAsCodeHandler) GetSettings() http.HandlerFunc {
	return h.handle("get_settings", func(c call) error {
		out, err := h.svc.GetSettings(c.ctx, c.who)
		if err != nil {
			return err
		}
		c.w.Header().Set(constants.HeaderETag, `"`+strconv.FormatInt(out.Version, 10)+`"`)
		return c.ok(http.StatusOK, out, 0, "")
	})
}

func (h *InfrastructureAsCodeHandler) PutSettings() http.HandlerFunc {
	return h.handle("put_settings", func(c call) error {
		expected, err := ifMatch(c.r)
		if err != nil {
			return err
		}
		body, err := decode[contracts.SettingsBody](c)
		if err != nil {
			return err
		}
		var budget, threshold float64
		err = instrument.SpanWithDepth(c.ctx, contracts.SpanSchemaFromAPI, instrument.D2, func(context.Context) (err error) {
			budget, threshold, err = contracts.FromAPISettings(body)
			return err
		})
		if err != nil {
			return err
		}
		out, err := h.svc.PutSettings(c.ctx, c.who, budget, threshold, expected)
		if err != nil {
			return err
		}
		return c.ok(http.StatusOK, out, out.Version, "")
	})
}

func logStreamEnd(ctx context.Context, err error) {
	instrument.Log(ctx, observability.LogLevelWarn, "infrastructure-as-code run stream ended early", observability.String("error", err.Error()))
}

func writeSSE(w http.ResponseWriter, run contracts.Run) error {
	raw, err := json.Marshal(run)
	if err != nil {
		return instrument.FromExternal(err)
	}
	_, err = fmt.Fprintf(w, "event: run\ndata: %s\n\n", raw)
	return instrument.FromExternal(err)
}
