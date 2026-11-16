// Package location answers "where is the reader", from the address they connect
// from.
//
// It is a thin use case on purpose: the lookup itself is a third-party API
// (declared as a port and implemented in internal/platform/amap by cmd/server),
// and the only logic this module owns is what a location means — which address
// is worth asking about, how far it is from the site owner, and what the answer
// looks like on the wire.
//
// Nothing is stored about a reader. A resolved location lives in memory for a
// short while so one page does not spend the map provider's quota several times,
// and it disappears with the process.
package location

import (
	"fmt"
	"math"
	"net"
	"strings"

	"github.com/liomix/astro-liomix-server/internal/platform/apperr"
)

// Coordinates is a point on the earth, in degrees.
type Coordinates struct {
	Latitude  float64
	Longitude float64
}

// Location is where one address is, as far as the provider can tell.
//
// City-level precision is all an IP address supports, so the centre of the city
// is the best coordinate available. Coordinates always describe that centre, not
// the reader, and the distance derived from them is therefore an estimate — the
// UI says "约" and means it.
type Location struct {
	IP       string
	Province string
	City     string
	Adcode   string
	// Centre is only meaningful when HasCentre is true: overseas addresses, and
	// addresses the provider does not know, come back without a rectangle.
	Centre    Coordinates
	HasCentre bool
}

// Known reports whether the provider recognised the address at all.
func (l Location) Known() bool {
	return l.Province != "" || l.City != "" || l.HasCentre
}

// Label is how the location is written on the page: "省 市", or whichever half
// the provider filled in.
//
// Duplicates are dropped because municipalities report the same name twice
// ("北京市 北京市"), which reads like a stutter.
func (l Location) Label() string {
	province := strings.TrimSpace(l.Province)
	city := strings.TrimSpace(l.City)
	switch {
	case province == "":
		return city
	case city == "" || city == province:
		return province
	default:
		return province + " " + city
	}
}

// Result is the answer to "where is this reader, and how far from the owner".
type Result struct {
	Location
	// OwnerLabel names the site owner's place, so the page can say "距站长
	// （广州）". It comes from configuration, not from the provider.
	OwnerLabel string
	// DistanceKm is zero when either end has no coordinates; DistanceKnown says
	// which is which, because zero kilometres is a real answer (same city).
	DistanceKm    int
	DistanceKnown bool
}

// ValidateIP normalises and checks an address before it is sent to the provider.
//
// The provider is a paid third party, so garbage never reaches it: a repeated
// invalid address would burn quota and produce nothing but errors.
func ValidateIP(raw string) (string, error) {
	ip := strings.TrimSpace(raw)
	if ip == "" {
		return "", &apperr.ValidationError{Field: "ip", Code: apperr.FieldRequired, Message: "is required"}
	}
	// RemoteAddr is "host:port" for some callers; keep only the host.
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	ip = strings.Trim(ip, "[]")
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", &apperr.ValidationError{Field: "ip", Code: apperr.FieldInvalidFormat, Message: "must be an IP address"}
	}
	return parsed.String(), nil
}

// IsPublic reports whether an address is routable on the internet. Private,
// loopback and link-local addresses cannot be located, and asking about them
// only wastes a request.
func IsPublic(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	if parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsLinkLocalUnicast() ||
		parsed.IsLinkLocalMulticast() || parsed.IsUnspecified() || parsed.IsMulticast() {
		return false
	}
	return true
}

// Distance returns the great-circle distance between two points, in kilometres,
// rounded to the nearest one.
//
// The haversine formula is the right tool here: the numbers go on a page as
// "约 N 公里", and a sphere's error (a few tenths of a percent) disappears
// against the rounding.
func Distance(a, b Coordinates) int {
	const earthRadiusKm = 6371.0
	toRad := math.Pi / 180

	dLat := (b.Latitude - a.Latitude) * toRad
	dLon := (b.Longitude - a.Longitude) * toRad
	lat1 := a.Latitude * toRad
	lat2 := b.Latitude * toRad

	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	// Guard the sqrt: floating point can push 1-h a hair below zero for
	// antipodal points.
	angle := 2 * math.Atan2(math.Sqrt(math.Max(0, h)), math.Sqrt(math.Max(0, 1-h)))
	return int(math.Round(earthRadiusKm * angle))
}

// describe returns a short, human-readable form used in error wrapping.
func describe(l Location) string {
	if label := l.Label(); label != "" {
		return label
	}
	return fmt.Sprintf("ip %s", l.IP)
}
