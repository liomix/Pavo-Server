package location_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/liomix/astro-liomix-server/internal/location"
	"github.com/liomix/astro-liomix-server/internal/platform/apperr"
)

// stubLocator records how often it was asked and answers with a canned result.
type stubLocator struct {
	result location.Location
	err    error
	calls  int
	ips    []string
}

func (s *stubLocator) LocateIP(_ context.Context, ip string) (location.Location, error) {
	s.calls++
	s.ips = append(s.ips, ip)
	if s.err != nil {
		return location.Location{}, s.err
	}
	found := s.result
	found.IP = ip
	return found, nil
}

// guangzhou is the default owner location and a convenient stub answer.
var guangzhou = location.Location{
	Province:  "广东省",
	City:      "广州市",
	Adcode:    "440100",
	Centre:    location.Coordinates{Latitude: 23.1291, Longitude: 113.2644},
	HasCentre: true,
}

func newTestService(t *testing.T, locator location.Locator, opts ...location.Option) *location.Service {
	t.Helper()

	svc, err := location.NewService(locator, opts...)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return svc
}

func TestDistanceBetweenKnownCities(t *testing.T) {
	t.Parallel()

	// 广州 → 北京 is about 1888 km on a sphere. Assert a range rather than a
	// literal: the point is the formula, not the fourth significant figure.
	km := location.Distance(
		location.Coordinates{Latitude: 23.1291, Longitude: 113.2644},
		location.Coordinates{Latitude: 39.9042, Longitude: 116.4074},
	)
	if km < 1850 || km > 1920 {
		t.Fatalf("Distance() = %d km, want roughly 1888", km)
	}

	if got := location.Distance(guangzhou.Centre, guangzhou.Centre); got != 0 {
		t.Fatalf("Distance(same point) = %d, want 0", got)
	}
}

func TestLabelDropsDuplicateMunicipality(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   location.Location
		want string
	}{
		{"province and city", location.Location{Province: "广东省", City: "广州市"}, "广东省 广州市"},
		{"municipality", location.Location{Province: "北京市", City: "北京市"}, "北京市"},
		{"city only", location.Location{City: "堺市"}, "堺市"},
		{"province only", location.Location{Province: "大阪府"}, "大阪府"},
		{"nothing", location.Location{}, ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.in.Label(); got != tc.want {
				t.Fatalf("Label() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveComputesDistanceToOwner(t *testing.T) {
	t.Parallel()

	beijing := location.Location{
		Province:  "北京市",
		City:      "北京市",
		Centre:    location.Coordinates{Latitude: 39.9042, Longitude: 116.4074},
		HasCentre: true,
	}
	locator := &stubLocator{result: beijing}
	svc := newTestService(t, locator,
		location.WithOwner("广州市", guangzhou.Centre),
		location.WithCacheTTL(0),
	)

	result, err := svc.Resolve(context.Background(), "1.2.3.4")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if !result.DistanceKnown {
		t.Fatal("DistanceKnown = false, want true")
	}
	if result.DistanceKm < 1850 || result.DistanceKm > 1920 {
		t.Fatalf("DistanceKm = %d, want roughly 1888", result.DistanceKm)
	}
	if result.OwnerLabel != "广州市" {
		t.Fatalf("OwnerLabel = %q, want 广州市", result.OwnerLabel)
	}
	if got := result.Label(); got != "北京市" {
		t.Fatalf("Label() = %q, want 北京市", got)
	}
}

func TestResolveCachesPerAddress(t *testing.T) {
	t.Parallel()

	locator := &stubLocator{result: guangzhou}
	svc := newTestService(t, locator, location.WithCacheTTL(time.Hour))

	for i := 0; i < 3; i++ {
		if _, err := svc.Resolve(context.Background(), "1.2.3.4"); err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
	}
	if locator.calls != 1 {
		t.Fatalf("locator called %d times, want 1 — the answer is cached", locator.calls)
	}
	if svc.Cached() != 1 {
		t.Fatalf("Cached() = %d, want 1", svc.Cached())
	}

	// A different address is a different question.
	if _, err := svc.Resolve(context.Background(), "5.6.7.8"); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if locator.calls != 2 {
		t.Fatalf("locator called %d times, want 2", locator.calls)
	}
}

func TestResolveSkipsProviderForPrivateAddresses(t *testing.T) {
	t.Parallel()

	locator := &stubLocator{result: guangzhou}
	svc := newTestService(t, locator, location.WithCacheTTL(time.Hour))

	for _, ip := range []string{"127.0.0.1", "192.168.1.10", "10.0.0.5", "::1"} {
		result, err := svc.Resolve(context.Background(), ip)
		if err != nil {
			t.Fatalf("Resolve(%q) error = %v", ip, err)
		}
		if result.Known() {
			t.Fatalf("Resolve(%q) = %+v, want an unknown location", ip, result.Location)
		}
	}
	if locator.calls != 0 {
		t.Fatalf("locator called %d times for private addresses, want 0", locator.calls)
	}
}

func TestResolveRejectsGarbage(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, &stubLocator{})
	if _, err := svc.Resolve(context.Background(), "not-an-ip"); !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("Resolve(garbage) error = %v, want ErrInvalid", err)
	}
}

func TestResolveReportsProviderFailureAsUnavailable(t *testing.T) {
	t.Parallel()

	locator := &stubLocator{err: errors.New("quota exceeded")}
	svc := newTestService(t, locator, location.WithCacheTTL(0))

	_, err := svc.Resolve(context.Background(), "1.2.3.4")
	if !errors.Is(err, apperr.ErrUnavailable) {
		t.Fatalf("Resolve() error = %v, want ErrUnavailable", err)
	}
}

func TestResolveWithoutCentreOmitsDistance(t *testing.T) {
	t.Parallel()

	// An overseas answer often has no rectangle: the city is known, the distance
	// is not, and the card must not claim "0 公里".
	locator := &stubLocator{result: location.Location{Province: "大阪府", City: "堺市"}}
	svc := newTestService(t, locator, location.WithOwner("广州市", guangzhou.Centre), location.WithCacheTTL(0))

	result, err := svc.Resolve(context.Background(), "8.8.8.8")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if result.DistanceKnown {
		t.Fatal("DistanceKnown = true without a centre")
	}
	if !result.Known() {
		t.Fatal("Known() = false for a located address")
	}
}

func TestNewServiceRequiresLocator(t *testing.T) {
	t.Parallel()

	if _, err := location.NewService(nil); err == nil {
		t.Fatal("NewService(nil) = nil error, want failure")
	}
}

// geocodingLocator adds the optional Geocoder capability to the stub, so the
// fallback path can be exercised.
type geocodingLocator struct {
	stubLocator
	centre  location.Coordinates
	found   bool
	geocode int
}

func (g *geocodingLocator) Geocode(_ context.Context, _ string) (location.Coordinates, bool, error) {
	g.geocode++
	return g.centre, g.found, nil
}

func TestResolveGeocodesWhenProviderHasNoCentre(t *testing.T) {
	t.Parallel()

	// 堺市 is the case the card is most interesting for: an overseas city the IP
	// endpoint names but does not bound, so the distance has to come from a
	// geocode call.
	locator := &geocodingLocator{
		stubLocator: stubLocator{result: location.Location{Province: "大阪府", City: "堺市"}},
		centre:      location.Coordinates{Latitude: 34.5733, Longitude: 135.4830},
		found:       true,
	}
	svc := newTestService(t, locator,
		location.WithOwner("广州市", guangzhou.Centre),
		location.WithCacheTTL(0),
	)

	result, err := svc.Resolve(context.Background(), "8.8.8.8")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if locator.geocode != 1 {
		t.Fatalf("geocode called %d times, want 1", locator.geocode)
	}
	if !result.DistanceKnown {
		t.Fatal("DistanceKnown = false, want the geocoded distance")
	}
	if result.DistanceKm < 1900 || result.DistanceKm > 2600 {
		t.Fatalf("DistanceKm = %d, want roughly 2400", result.DistanceKm)
	}
}

func TestResolveSkipsGeocodeWhenCentreIsKnown(t *testing.T) {
	t.Parallel()

	locator := &geocodingLocator{
		stubLocator: stubLocator{result: guangzhou},
		centre:      location.Coordinates{Latitude: 0, Longitude: 0},
		found:       true,
	}
	svc := newTestService(t, locator, location.WithOwner("广州市", guangzhou.Centre), location.WithCacheTTL(0))

	if _, err := svc.Resolve(context.Background(), "1.2.3.4"); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if locator.geocode != 0 {
		t.Fatalf("geocode called %d times, want 0 when the rectangle was present", locator.geocode)
	}
}

// selfLocator can answer "where is this server", the development fallback.
type selfLocator struct {
	stubLocator
	self      location.Location
	selfCalls int
}

func (s *selfLocator) LocateSelf(_ context.Context) (location.Location, error) {
	s.selfCalls++
	return s.self, nil
}

func TestResolveFallsBackToServerAddressWhenEnabled(t *testing.T) {
	t.Parallel()

	// Locally every request arrives from 127.0.0.1, which has no location. With
	// the fallback on — the default in development — the card still appears,
	// describing the machine the server runs on.
	locator := &selfLocator{self: guangzhou}
	svc := newTestService(t, locator,
		location.WithOwner("广州市", guangzhou.Centre),
		location.WithSelfLookup(true),
		location.WithCacheTTL(0),
	)

	result, err := svc.Resolve(context.Background(), "127.0.0.1")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if locator.selfCalls != 1 {
		t.Fatalf("LocateSelf called %d times, want 1", locator.selfCalls)
	}
	if !result.Known() || result.IP != "127.0.0.1" {
		t.Fatalf("Resolve() = %+v, want a known location reported for 127.0.0.1", result)
	}
}

func TestResolveDoesNotFallBackWhenDisabled(t *testing.T) {
	t.Parallel()

	locator := &selfLocator{self: guangzhou}
	svc := newTestService(t, locator, location.WithSelfLookup(false), location.WithCacheTTL(0))

	result, err := svc.Resolve(context.Background(), "127.0.0.1")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if locator.selfCalls != 0 {
		t.Fatalf("LocateSelf called %d times, want 0", locator.selfCalls)
	}
	if result.Known() {
		t.Fatalf("Resolve() = %+v, want an unknown location", result)
	}
}

func TestResolveAppliesCalibrationOffset(t *testing.T) {
	t.Parallel()

	// A manual calibration moves the resolved point, and therefore the distance,
	// by the same vector for every visitor. The test pins that behaviour so
	// nobody mistakes it for a per-address correction later.
	locator := &stubLocator{result: guangzhou}
	svc := newTestService(t, locator,
		location.WithOwner("测试点", location.Coordinates{Latitude: 23.2, Longitude: 113.3}),
		location.WithOffset(0.04, 0.046),
		location.WithCacheTTL(0),
	)

	plain := newTestService(t, &stubLocator{result: guangzhou},
		location.WithOwner("测试点", location.Coordinates{Latitude: 23.2, Longitude: 113.3}),
		location.WithCacheTTL(0),
	)

	shifted, err := svc.Resolve(context.Background(), "1.2.3.4")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	original, err := plain.Resolve(context.Background(), "1.2.3.4")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if shifted.Centre.Latitude != guangzhou.Centre.Latitude+0.04 {
		t.Fatalf("latitude = %v, want the offset applied", shifted.Centre.Latitude)
	}
	if shifted.DistanceKm == original.DistanceKm {
		t.Fatalf("distance did not change (%d), want it measured from the shifted point", shifted.DistanceKm)
	}
}
