// Package amap is the location module's AMap (高德地图) adapter: the vendor's
// Web-service client plus the mapping onto location's ports.
//
// The two halves live together because they only exist for each other. The
// client knows request signing and AMap's habit of writing missing strings as
// `[]`; the adapter knows what location.Location means. Keeping them in one
// package is what lets the module own its vendor instead of leaking it into
// platform, which is reserved for code with more than one consumer.
package amap

import (
	"context"

	"github.com/liomix/pavo-server/internal/location"
)

// Locator adapts the AMap client to location.Locator, location.Geocoder and
// location.SelfLocator.
//
// It implements all three optional capabilities because AMap happens to answer
// all three; the module still depends on the interfaces, so an adapter that only
// knows the first one remains possible.
type Locator struct {
	client *Client
}

var (
	_ location.Locator     = (*Locator)(nil)
	_ location.Geocoder    = (*Locator)(nil)
	_ location.SelfLocator = (*Locator)(nil)
)

// NewLocator builds the client and the adapter in one step. A missing key is an
// error here rather than an unusable locator: the feature is optional, so "no
// key" is a wiring decision.
func NewLocator(cfg Config) (*Locator, error) {
	client, err := New(cfg)
	if err != nil {
		return nil, err
	}
	return &Locator{client: client}, nil
}

// LocateIP converts AMap's answer into the module's type.
func (l *Locator) LocateIP(ctx context.Context, ip string) (location.Location, error) {
	found, err := l.client.LocateIP(ctx, ip)
	if err != nil {
		return location.Location{}, err
	}
	return found.toLocation(), nil
}

// Geocode converts AMap's answer into the module's coordinates.
func (l *Locator) Geocode(ctx context.Context, address string) (location.Coordinates, bool, error) {
	lat, lng, found, err := l.client.Geocode(ctx, address)
	if err != nil {
		return location.Coordinates{}, false, err
	}
	return location.Coordinates{Latitude: lat, Longitude: lng}, found, nil
}

// LocateSelf asks AMap where this machine is. Only development reaches it: in
// production the reader's address is public, so nothing falls back to this.
func (l *Locator) LocateSelf(ctx context.Context) (location.Location, error) {
	found, err := l.client.LocateSelf(ctx)
	if err != nil {
		return location.Location{}, err
	}
	return found.toLocation(), nil
}

// toLocation maps one vendor answer onto the module's entity, so the two
// lookups that return a place share the conversion.
func (f IPLocation) toLocation() location.Location {
	return location.Location{
		IP:       f.IP,
		Province: f.Province,
		City:     f.City,
		Adcode:   f.Adcode,
		Centre: location.Coordinates{
			Latitude:  f.Latitude,
			Longitude: f.Longitude,
		},
		HasCentre: f.HasCentre,
	}
}
