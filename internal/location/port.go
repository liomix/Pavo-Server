package location

import "context"

// Locator resolves an IP address to a place. It is declared here, at the point
// of use, so the provider (AMap, in practice) stays replaceable and this package
// never grows a dependency on one vendor's response shape.
type Locator interface {
	// LocateIP returns where the address is. An address the provider does not
	// know is not an error — it comes back as an empty Location, which
	// Location.Known reports on. Transport failures and provider-level errors
	// (a bad key, an exhausted quota) are errors.
	LocateIP(ctx context.Context, ip string) (Location, error)
}

// Geocoder is an optional extension of the locator: it turns a place name into a
// point.
//
// It exists because an IP only names a city, and the place names that matter
// most to this blog — overseas ones — come back without a bounding box. Without
// this, the distance would silently disappear for exactly the readers the card
// is most interesting for. A Locator that does not implement it still works; the
// distance is then simply unknown.
type Geocoder interface {
	// Geocode returns the centre of address. found is false when the provider
	// does not cover the name, which is a normal answer, not an error.
	Geocode(ctx context.Context, address string) (Coordinates, bool, error)
}

// SelfLocator is an optional capability: locating the machine making the
// request, rather than a given address.
//
// It exists for development, where the browser and the server are the same
// computer and every request arrives from loopback. A Locator without it simply
// reports that nothing is known, which is what production wants anyway.
type SelfLocator interface {
	LocateSelf(ctx context.Context) (Location, error)
}
