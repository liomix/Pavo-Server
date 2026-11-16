package location

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/liomix/astro-liomix-server/internal/platform/apperr"
)

// maxCacheEntries bounds the per-process cache. One entry is two strings and a
// couple of numbers, so this is a few hundred kilobytes at worst — the bound
// exists to keep a long-running process from growing without limit, not to save
// memory.
const maxCacheEntries = 2048

// cacheEntry is one resolved address and when it was resolved.
type cacheEntry struct {
	result Result
	at     time.Time
}

// Service holds the location use case: one address in, one place out, with the
// provider's answers cached for a while.
type Service struct {
	locator Locator
	// owner is where the site owner is; DistanceKm is measured to here. The
	// zero value means "not configured", and the distance is then omitted
	// rather than reported as 0 km.
	owner      Coordinates
	ownerLabel string
	ttl        time.Duration
	// selfLookup lets a private address fall back to "where is this server".
	// Only development turns it on; see WithSelfLookup.
	selfLookup bool
	// offset calibrates the resolved point, in degrees. See WithOffset.
	offset Coordinates
	// debugIP replaces the caller's address, for local development only.
	debugIP string
	now     func() time.Time

	mu      sync.Mutex
	entries map[string]cacheEntry
}

// Option configures a Service. Options are applied in order, so later ones win.
type Option func(*Service)

// WithOwner sets the site owner's place, which is what the distance is measured
// to. An empty label falls back to the coordinates' absence of a name.
func WithOwner(label string, at Coordinates) Option {
	return func(s *Service) {
		s.ownerLabel = label
		s.owner = at
	}
}

// WithCacheTTL sets how long one address's answer is reused. Zero or negative
// disables caching, which is what tests that assert call counts want.
func WithCacheTTL(ttl time.Duration) Option {
	return func(s *Service) {
		s.ttl = ttl
	}
}

// WithSelfLookup makes a private address fall back to the server's own public
// address.
//
// This is a development affordance: locally the browser and the server are one
// machine, every request arrives from 127.0.0.1, and without this the card can
// never be seen until the blog is deployed. In production the reader's address is
// public, so the fallback is unreachable — and leaving it off there is the safer
// default, because "the server's city" is not an answer about the reader.
func WithSelfLookup(enabled bool) Option {
	return func(s *Service) {
		s.selfLookup = enabled
	}
}

// WithOffset applies a manual calibration to every resolved point.
//
// It is a blunt instrument, and the documentation says so on purpose: an IP
// resolves to a city, so a point is already off by kilometres, and this shifts
// every visitor by the same vector. It is useful when the provider's guess for
// one's own address is consistently off, and worth nothing else.
func WithOffset(lat, lng float64) Option {
	return func(s *Service) {
		s.offset = Coordinates{Latitude: lat, Longitude: lng}
	}
}

// WithDebugIP forces every lookup to ask about one address.
//
// Development only — the wiring passes it only when the configuration is in
// development mode. It exists because the developer's own connection is often
// unlocatable (VPN, or living outside the provider's coverage), which would
// otherwise make the feature impossible to see without deploying it.
func WithDebugIP(ip string) Option {
	return func(s *Service) {
		s.debugIP = ip
	}
}

// WithClock replaces the time source, mainly in tests.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// NewService wires the use case. A missing locator is a programming error, not a
// runtime condition: the route is only mounted when a provider exists.
func NewService(locator Locator, opts ...Option) (*Service, error) {
	if locator == nil {
		return nil, errors.New("location: locator is required")
	}
	s := &Service{
		locator: locator,
		ttl:     12 * time.Hour,
		now:     time.Now,
		entries: make(map[string]cacheEntry),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// Resolve turns a connected address into a place plus the distance from the site
// owner.
//
// Addresses that cannot be located — loopback, private ranges, the empty string
// a missing header leaves behind — answer with an empty Location instead of an
// error: "we do not know where you are" is a normal state of the world, and the
// caller decides whether to show anything at all.
func (s *Service) Resolve(ctx context.Context, rawIP string) (Result, error) {
	ip, err := ValidateIP(rawIP)
	if err != nil {
		return Result{}, fmt.Errorf("validate ip %q: %w", rawIP, err)
	}

	if s.debugIP != "" {
		ip = s.debugIP
	}

	if !IsPublic(ip) {
		// A private or loopback address cannot be located, and asking the
		// provider about it only spends quota. Development opts into a
		// different question instead — "where is this server" — so the card can
		// be seen before the blog is deployed.
		if s.selfLookup {
			if self, ok := s.locator.(SelfLocator); ok {
				if located, err := self.LocateSelf(ctx); err == nil && located.Known() {
					located.IP = ip
					return s.finish(ctx, located), nil
				}
			}
		}
		return Result{Location: Location{IP: ip}, OwnerLabel: s.ownerLabel}, nil
	}

	if cached, ok := s.lookup(ip); ok {
		return cached, nil
	}

	located, err := s.locator.LocateIP(ctx, ip)
	if err != nil {
		// ErrUnavailable maps to 503: the reader's own request is fine, a
		// dependency is not. The page treats it as "no card", so the wording
		// matters less than the status.
		return Result{}, fmt.Errorf("locate %s: %w: %w", ip, apperr.ErrUnavailable, err)
	}
	located.IP = ip
	result := s.finish(ctx, located)
	s.store(ip, result)
	return result, nil
}

// finish adds what the provider cannot: a centre point for a place known only by
// name, and the distance from there to the site owner.
func (s *Service) finish(ctx context.Context, located Location) Result {
	// An address AMap knows only by name (most non-Chinese cities) carries no
	// bounding box, so there is nothing to measure from. One extra geocode call
	// buys the distance back; it is skipped entirely when the rectangle was
	// already there, so the common path stays one request.
	if !located.HasCentre && located.Known() {
		if geocoder, ok := s.locator.(Geocoder); ok {
			// Best effort: a provider that cannot place the name must not turn
			// into an error page for a card that is only decoration.
			if centre, found, err := geocoder.Geocode(ctx, located.Label()); err == nil && found {
				located.Centre = centre
				located.HasCentre = true
			}
		}
	}

	if located.HasCentre && (s.offset.Latitude != 0 || s.offset.Longitude != 0) {
		located.Centre.Latitude += s.offset.Latitude
		located.Centre.Longitude += s.offset.Longitude
	}

	result := Result{Location: located, OwnerLabel: s.ownerLabel}
	if located.HasCentre && (s.owner.Latitude != 0 || s.owner.Longitude != 0) {
		result.DistanceKm = Distance(located.Centre, s.owner)
		result.DistanceKnown = true
	}
	return result
}

// lookup returns a cached answer that is still fresh.
func (s *Service) lookup(ip string) (Result, bool) {
	if s.ttl <= 0 {
		return Result{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[ip]
	if !ok {
		return Result{}, false
	}
	if s.now().Sub(entry.at) >= s.ttl {
		delete(s.entries, ip)
		return Result{}, false
	}
	return entry.result, true
}

// store caches one answer, dropping expired entries first and then the oldest
// one when the cache is still full.
//
// A map this small does not justify an LRU: sweeping is O(n) over at most
// maxCacheEntries entries, happens only on insert, and keeps the code readable.
func (s *Service) store(ip string, result Result) {
	if s.ttl <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for key, entry := range s.entries {
		if now.Sub(entry.at) >= s.ttl {
			delete(s.entries, key)
		}
	}
	if len(s.entries) >= maxCacheEntries {
		var oldestKey string
		var oldest time.Time
		for key, entry := range s.entries {
			if oldestKey == "" || entry.at.Before(oldest) {
				oldestKey, oldest = key, entry.at
			}
		}
		if oldestKey != "" {
			delete(s.entries, oldestKey)
		}
	}
	s.entries[ip] = cacheEntry{result: result, at: now}
}

// Cached reports how many addresses are currently cached. It exists for tests
// and for a future metrics endpoint; nothing in the request path calls it.
func (s *Service) Cached() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}
