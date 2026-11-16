package location_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/liomix/astro-liomix-server/internal/location"
	"github.com/liomix/astro-liomix-server/internal/platform/httpkit"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func newTestRouter(t *testing.T, locator location.Locator, trustForwardedFor bool) http.Handler {
	t.Helper()

	svc := newTestService(t, locator,
		location.WithOwner("广州市", guangzhou.Centre),
		location.WithCacheTTL(0),
	)
	return httpkit.NewRouter(discardLogger(), httpkit.RouterConfig{}, func(mux *http.ServeMux) {
		location.RegisterRoutes(mux, discardLogger(), svc, location.HTTPConfig{
			TrustForwardedFor: trustForwardedFor,
		})
	})
}

// get performs one request from a fixed remote address.
func get(t *testing.T, handler http.Handler, remoteAddr string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/location/me", nil)
	req.RemoteAddr = remoteAddr
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type payload struct {
	IP         string   `json:"ip"`
	Province   string   `json:"province"`
	City       string   `json:"city"`
	Label      string   `json:"label"`
	DistanceKm *int     `json:"distanceKm"`
	OwnerLabel string   `json:"ownerLabel"`
	Latitude   *float64 `json:"latitude"`
	Known      bool     `json:"known"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) payload {
	t.Helper()

	var body payload
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func TestMeAnswersWithLocationAndDistance(t *testing.T) {
	t.Parallel()

	beijing := location.Location{
		Province:  "北京市",
		City:      "北京市",
		Centre:    location.Coordinates{Latitude: 39.9042, Longitude: 116.4074},
		HasCentre: true,
	}
	rec := get(t, newTestRouter(t, &stubLocator{result: beijing}, false), "1.2.3.4:5678", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	// The answer is about one reader: nothing between here and the browser may
	// keep a copy that could be served to the next one.
	if got := rec.Header().Get("Cache-Control"); got != httpkit.CacheNoStore {
		t.Fatalf("Cache-Control = %q, want %q", got, httpkit.CacheNoStore)
	}

	body := decode(t, rec)
	if body.IP != "1.2.3.4" {
		t.Fatalf("ip = %q, want 1.2.3.4", body.IP)
	}
	if body.Label != "北京市" || !body.Known {
		t.Fatalf("body = %+v, want a known 北京市", body)
	}
	if body.DistanceKm == nil || *body.DistanceKm < 1850 || *body.DistanceKm > 1920 {
		t.Fatalf("distanceKm = %v, want roughly 1888", body.DistanceKm)
	}
	if body.OwnerLabel != "广州市" {
		t.Fatalf("ownerLabel = %q, want 广州市", body.OwnerLabel)
	}
}

func TestMeIgnoresForwardedForUnlessTrusted(t *testing.T) {
	t.Parallel()

	// With trust off, the header is a client-supplied lie: the connection is the
	// only thing believed, so a reader cannot place themselves in another city.
	locator := &stubLocator{result: guangzhou}
	rec := get(t, newTestRouter(t, locator, false), "1.2.3.4:5678", map[string]string{
		"X-Forwarded-For": "9.9.9.9",
	})
	if got := decode(t, rec).IP; got != "1.2.3.4" {
		t.Fatalf("ip = %q, want the connection address", got)
	}
	if len(locator.ips) != 1 || locator.ips[0] != "1.2.3.4" {
		t.Fatalf("locator saw %v, want [1.2.3.4]", locator.ips)
	}
}

func TestMeUsesForwardedForWhenTrusted(t *testing.T) {
	t.Parallel()

	// Behind a proxy the connection is the proxy; the header, first entry, is the
	// reader. Only the first entry: the rest are relays between them.
	locator := &stubLocator{result: guangzhou}
	rec := get(t, newTestRouter(t, locator, true), "10.0.0.1:443", map[string]string{
		"X-Forwarded-For": "9.9.9.9, 10.0.0.1",
	})
	if got := decode(t, rec).IP; got != "9.9.9.9" {
		t.Fatalf("ip = %q, want 9.9.9.9", got)
	}
	if len(locator.ips) != 1 || locator.ips[0] != "9.9.9.9" {
		t.Fatalf("locator saw %v, want [9.9.9.9]", locator.ips)
	}
}

func TestMeAnswersUnknownForPrivateAddress(t *testing.T) {
	t.Parallel()

	// A request from localhost during development: no provider call, and the
	// client is told plainly that nothing is known, so it can hide the card.
	locator := &stubLocator{result: guangzhou}
	rec := get(t, newTestRouter(t, locator, false), "127.0.0.1:5678", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := decode(t, rec)
	if body.Known {
		t.Fatalf("known = true for a loopback address: %+v", body)
	}
	if body.DistanceKm != nil {
		t.Fatalf("distanceKm = %v, want it absent", body.DistanceKm)
	}
	if locator.calls != 0 {
		t.Fatalf("locator called %d times, want 0", locator.calls)
	}
}
