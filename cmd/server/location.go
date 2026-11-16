package main

import (
	"context"

	"github.com/liomix/astro-liomix-server/internal/location"
	"github.com/liomix/astro-liomix-server/internal/platform/amap"
)

// amapLocator adapts the AMap client to location.Locator.
//
// The adapter exists so neither side knows the other: internal/location declares
// the port and owns the meaning of a location, internal/platform/amap owns the
// vendor's request and response shapes, and this file is the only place that
// maps one onto the other. It follows the same pattern as moderation.go and
// notify.go for the comment module.
type amapLocator struct {
	client *amap.Client
}

var (
	_ location.Locator     = amapLocator{}
	_ location.Geocoder    = amapLocator{}
	_ location.SelfLocator = amapLocator{}
)

// LocateIP converts AMap's answer into the module's type.
func (a amapLocator) LocateIP(ctx context.Context, ip string) (location.Location, error) {
	found, err := a.client.LocateIP(ctx, ip)
	if err != nil {
		return location.Location{}, err
	}
	return location.Location{
		IP:       found.IP,
		Province: found.Province,
		City:     found.City,
		Adcode:   found.Adcode,
		Centre: location.Coordinates{
			Latitude:  found.Latitude,
			Longitude: found.Longitude,
		},
		HasCentre: found.HasCentre,
	}, nil
}

// Geocode converts AMap's answer into the module's coordinates.
func (a amapLocator) Geocode(ctx context.Context, address string) (location.Coordinates, bool, error) {
	lat, lng, found, err := a.client.Geocode(ctx, address)
	if err != nil {
		return location.Coordinates{}, false, err
	}
	return location.Coordinates{Latitude: lat, Longitude: lng}, found, nil
}

// LocateSelf asks AMap where this machine is. Only development reaches it: in
// production the reader's address is public, so nothing falls back to this.
func (a amapLocator) LocateSelf(ctx context.Context) (location.Location, error) {
	found, err := a.client.LocateSelf(ctx)
	if err != nil {
		return location.Location{}, err
	}
	return location.Location{
		IP:       found.IP,
		Province: found.Province,
		City:     found.City,
		Adcode:   found.Adcode,
		Centre: location.Coordinates{
			Latitude:  found.Latitude,
			Longitude: found.Longitude,
		},
		HasCentre: found.HasCentre,
	}, nil
}
