package middleware

import (
	"net/http"

	"internal-developer-platform/src/shared/constants"
)

type statusOnly struct {
	header http.Header
	status int
}

func (s *statusOnly) Header() http.Header         { return s.header }
func (s *statusOnly) WriteHeader(status int)      { s.status = status }
func (s *statusOnly) Write(b []byte) (int, error) { return len(b), nil }

// ProblemUnmatched answers unknown paths and wrong methods with problem+json instead of the mux's plain text [API-001].
func ProblemUnmatched(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		handler, pattern := mux.Handler(req)
		if pattern != "" {
			next.ServeHTTP(w, req)
			return
		}
		probe := &statusOnly{header: http.Header{}}
		handler.ServeHTTP(probe, req)
		code := constants.ErrCodeNotFound
		switch probe.status {
		case http.StatusNotFound:
		case http.StatusMethodNotAllowed:
			code = constants.ErrCodeMethodNotAllowed
			w.Header().Set("Allow", probe.header.Get("Allow"))
		default:
			next.ServeHTTP(w, req)
			return
		}
		WriteProblem(w, req, probe.status, code, http.StatusText(probe.status))
	})
}
