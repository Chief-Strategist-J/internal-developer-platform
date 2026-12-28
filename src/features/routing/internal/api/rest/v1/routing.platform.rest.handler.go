/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing PLATFORM SETTINGS HANDLER

  - PlatformAdmin settings and the GitOps host allow-list.
*/
package restv1

import (
	"net/http"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/infra/middleware"
)

const pathHost = "host"

func gitHostID(h contracts.GitHost) string { return h.Host }

func (h *RoutingHandler) platform(w http.ResponseWriter, r *http.Request) {
	settings, err := h.service.Platform(r.Context(), scopeOf(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, settings, settings.Version)
}

func (h *RoutingHandler) savePlatform(w http.ResponseWriter, r *http.Request) {
	current, err := h.service.Platform(r.Context(), scopeOf(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	next := contracts.PlatformSettings{Version: current.Version}
	if !middleware.RequireIfMatch(w, r, current.Version) || !decode(w, r, &next.PlatformSettingsRequest) {
		return
	}
	saved, err := h.service.SavePlatform(r.Context(), scopeOf(r), next)
	if err != nil {
		fail(w, r, err)
		return
	}
	middleware.WriteVersionedSuccessEnvelope(w, r, http.StatusOK, saved, saved.Version)
}

func (h *RoutingHandler) gitHosts(w http.ResponseWriter, r *http.Request) {
	hosts, err := h.service.GitHosts(r.Context(), scopeOf(r))
	page(w, r, hosts, gitHostID, err)
}

func (h *RoutingHandler) addGitHost(w http.ResponseWriter, r *http.Request) {
	request := contracts.GitHostRequest{}
	if !decode(w, r, &request) {
		return
	}
	added, err := h.service.AddGitHost(r.Context(), scopeOf(r), request.Host)
	respond(w, r, added, err)
}

func (h *RoutingHandler) removeGitHost(w http.ResponseWriter, r *http.Request) {
	if err := h.service.RemoveGitHost(r.Context(), scopeOf(r), r.PathValue(pathHost)); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
