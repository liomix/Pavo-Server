package amap_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/liomix/astro-liomix-server/internal/platform/amap"
)

// newTestClient points the client at a stub server and returns both.
func newTestClient(t *testing.T, handler http.HandlerFunc, secret string) *amap.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := amap.New(amap.Config{
		Key:     "testkey",
		Secret:  secret,
		BaseURL: server.URL,
		Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return client
}

func TestLocateIPSignsRequest(t *testing.T) {
	t.Parallel()

	var query map[string]string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = map[string]string{}
		for key := range r.URL.Query() {
			query[key] = r.URL.Query().Get(key)
		}
		_, _ = io.WriteString(w, `{"status":"1","info":"OK","province":"北京市","city":"北京市","adcode":"110000","rectangle":"116.0119343,39.66127144;116.7829835,40.2164962"}`)
	}, "testsecret")

	if _, err := client.LocateIP(context.Background(), "1.2.3.4"); err != nil {
		t.Fatalf("LocateIP() error = %v", err)
	}

	if query["key"] != "testkey" || query["ip"] != "1.2.3.4" {
		t.Fatalf("query = %v, want key and ip", query)
	}
	// MD5 over the parameters sorted by name ("ip" < "key"), joined as k=v, with
	// the private key appended with no separator. The literal below is that
	// digest for this exact input; it is written out rather than recomputed so
	// the test fails if the canonical form changes shape.
	const want = "3805715738b27187c641fa7f3fbdf8ec"
	if query["sig"] != want {
		t.Fatalf("sig = %q, want %q", query["sig"], want)
	}
}

func TestLocateIPWithoutSecretOmitsSignature(t *testing.T) {
	t.Parallel()

	var signed string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		signed = r.URL.Query().Get("sig")
		_, _ = io.WriteString(w, `{"status":"1","info":"OK","province":"广东省","city":"广州市"}`)
	}, "")

	if _, err := client.LocateIP(context.Background(), "1.2.3.4"); err != nil {
		t.Fatalf("LocateIP() error = %v", err)
	}
	if signed != "" {
		t.Fatalf("sig = %q, want it absent for an unsigned key", signed)
	}
}

func TestLocateIPReadsEmptyArraysAsEmptyStrings(t *testing.T) {
	t.Parallel()

	// AMap writes "nothing" as an empty array, not as "". A plain string field
	// would fail to decode and turn "unknown city" into an error.
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"1","info":"OK","province":"广东省","city":[],"adcode":[],"rectangle":[]}`)
	}, "")

	got, err := client.LocateIP(context.Background(), "1.2.3.4")
	if err != nil {
		t.Fatalf("LocateIP() error = %v", err)
	}
	if got.City != "" || got.Adcode != "" {
		t.Fatalf("LocateIP() = %+v, want empty city and adcode", got)
	}
	if got.Province != "广东省" {
		t.Fatalf("province = %q, want 广东省", got.Province)
	}
	if got.HasCentre {
		t.Fatal("HasCentre = true without a rectangle")
	}
}

func TestLocateIPDerivesCentreFromRectangle(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"1","info":"OK","province":"北京市","city":"北京市","rectangle":"116.0,39.0;118.0,41.0"}`)
	}, "")

	got, err := client.LocateIP(context.Background(), "1.2.3.4")
	if err != nil {
		t.Fatalf("LocateIP() error = %v", err)
	}
	if !got.HasCentre {
		t.Fatal("HasCentre = false, want true")
	}
	// Centre of the rectangle, in (lat, lng) order.
	if got.Latitude != 40 || got.Longitude != 117 {
		t.Fatalf("centre = (%v, %v), want (40, 117)", got.Latitude, got.Longitude)
	}
}

func TestLocateIPReportsProviderErrors(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":"0","info":"INVALID_USER_SCODE","infocode":"10008"}`)
	}, "testsecret")

	_, err := client.LocateIP(context.Background(), "1.2.3.4")
	if err == nil {
		t.Fatal("LocateIP() = nil error, want the provider's refusal")
	}
}

func TestNewRequiresKey(t *testing.T) {
	t.Parallel()

	if _, err := amap.New(amap.Config{}); err == nil {
		t.Fatal("New() = nil error without a key, want failure")
	}
}
