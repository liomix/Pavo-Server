package location

import (
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/liomix/astro-liomix-server/internal/platform/httpkit"
)

// HTTPConfig carries the transport-level tuning of the location routes.
type HTTPConfig struct {
	// TrustForwardedFor makes the handler read the client address from
	// X-Forwarded-For instead of the connection.
	//
	// Off by default, and for the same reason the comment module refuses that
	// header: anyone can send it. Turn it on only when a proxy you control
	// rewrites it — and then the left-most entry is the reader, everything after
	// it is whoever relayed the request.
	TrustForwardedFor bool
}

// RegisterRoutes mounts the location endpoints on mux. The caller owns the
// router and the middleware stack, so this module stays free of global setup.
func RegisterRoutes(mux *http.ServeMux, logger *slog.Logger, svc *Service, cfg HTTPConfig) {
	if logger == nil {
		logger = slog.Default()
	}
	h := &locationHandler{
		svc:          svc,
		logger:       logger,
		trustForward: cfg.TrustForwardedFor,
	}

	mux.HandleFunc("GET /api/v1/location/me", h.me)
}

// locationHandler serves the location endpoints.
type locationHandler struct {
	svc          *Service
	logger       *slog.Logger
	trustForward bool
}

// me answers where this request came from.
//
// It is never cacheable: the answer is about one reader's address, and a shared
// cache storing it would hand the next reader somebody else's city. The route
// also carries no path parameter — "who is asking" is the whole input.
func (h *locationHandler) me(w http.ResponseWriter, r *http.Request) {
	result, err := h.svc.Resolve(r.Context(), h.clientIP(r))
	if err != nil {
		httpkit.WriteError(w, r, h.logger, err)
		return
	}
	httpkit.WriteJSON(w, h.logger, http.StatusOK, toPayload(result))
}

// clientIP returns the address to geolocate.
//
// RemoteAddr is used as-is unless TrustForwardedFor is on: behind a proxy it is
// the proxy, which geolocates the owner's own server room — a wrong answer that
// looks right. The header is only believed when the operator said a proxy sets
// it, and only its first entry, which is the client's.
func (h *locationHandler) clientIP(r *http.Request) string {
	if h.trustForward {
		if raw := r.Header.Get("X-Forwarded-For"); raw != "" {
			first := strings.TrimSpace(strings.Split(raw, ",")[0])
			if first != "" {
				return first
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// Without a port there is nothing to split; the raw value is already an
		// address in every case this server produces.
		return r.RemoteAddr
	}
	return host
}
