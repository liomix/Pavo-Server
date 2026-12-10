// Package amap is a minimal client for AMap's (高德地图) Web-service APIs.
//
// It exists so the location module can ask "where is this IP" without knowing
// anything about AMap: request signing, the response's habit of writing missing
// strings as `[]`, and the error shape all stop here.
//
// Only the endpoints the blog actually uses are implemented, and each one is a
// separate method with its own response type — a generic "call AMap" helper
// would just move the parsing back into the caller.
package amap

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the Web-service host. It is a field on Client so tests can
// point at an httptest server instead of the internet.
const DefaultBaseURL = "https://restapi.amap.com"

// maxBodySize caps what this client will read from AMap. A response with a
// location in it is a few hundred bytes; anything at the megabyte scale is not
// a response this client knows what to do with.
const maxBodySize int64 = 64 << 10

// Config describes one AMap key.
type Config struct {
	// Key is the Web-service key from the AMap console.
	Key string
	// Secret is the private key of the digital signature. When empty the
	// request is sent unsigned, which only works for keys that do not have
	// signing enabled.
	Secret string
	// BaseURL overrides the API host. Empty means DefaultBaseURL.
	BaseURL string
	// Timeout bounds one call, on top of whatever deadline the caller's context
	// already carries.
	Timeout time.Duration
}

// Client talks to AMap.
type Client struct {
	key     string
	secret  string
	baseURL string
	http    *http.Client
}

// New builds a client. A missing key is an error rather than an unusable
// client: the feature is optional, so "no key" belongs in the wiring code, not
// in a nil check on every call.
func New(cfg Config) (*Client, error) {
	key := strings.TrimSpace(cfg.Key)
	if key == "" {
		return nil, fmt.Errorf("amap: key is required")
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Client{
		key:     key,
		secret:  strings.TrimSpace(cfg.Secret),
		baseURL: base,
		http:    &http.Client{Timeout: timeout},
	}, nil
}

// IPLocation is what AMap knows about an address.
//
// Latitude/Longitude are the centre of the city rectangle AMap returns, not the
// reader's position: the IP endpoint promises a city, and pretending otherwise
// would make the distance on the page look more precise than it is.
type IPLocation struct {
	IP        string
	Province  string
	City      string
	Adcode    string
	Latitude  float64
	Longitude float64
	// HasCentre reports whether the response carried a rectangle to derive
	// Latitude and Longitude from. False for most overseas addresses.
	HasCentre bool
}

// LocateIP asks AMap where an address is.
//
// An unknown address is not an error: AMap answers 200 with empty fields, and
// the caller decides what to show. Only a transport failure, a non-200 status or
// an AMap-level error come back as errors.
func (c *Client) LocateIP(ctx context.Context, ip string) (IPLocation, error) {
	return c.locate(ctx, map[string]string{
		"key": c.key,
		"ip":  ip,
	})
}

// locate performs the IP lookup with the given parameters and decodes the answer.
func (c *Client) locate(ctx context.Context, params map[string]string) (IPLocation, error) {
	ip := params["ip"]

	body, err := c.get(ctx, "/v3/ip", params)
	if err != nil {
		return IPLocation{}, err
	}

	var payload struct {
		Status    flexString `json:"status"`
		Info      flexString `json:"info"`
		Infocode  flexString `json:"infocode"`
		Province  flexString `json:"province"`
		City      flexString `json:"city"`
		Adcode    flexString `json:"adcode"`
		Rectangle flexString `json:"rectangle"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return IPLocation{}, fmt.Errorf("amap: decode ip response: %w", err)
	}
	if string(payload.Status) != "1" {
		return IPLocation{}, fmt.Errorf("amap: %s (%s)", payload.Info, payload.Infocode)
	}

	location := IPLocation{
		IP:       ip,
		Province: strings.TrimSpace(string(payload.Province)),
		City:     strings.TrimSpace(string(payload.City)),
		Adcode:   strings.TrimSpace(string(payload.Adcode)),
	}
	if lat, lng, ok := rectangleCentre(string(payload.Rectangle)); ok {
		location.Latitude = lat
		location.Longitude = lng
		location.HasCentre = true
	}
	return location, nil
}

// LocateSelf asks AMap where the machine making the request is.
//
// Omitting the `ip` parameter makes AMap locate the caller's own address. It is
// only useful in development, where the browser and this server are the same
// box: the connection then arrives from 127.0.0.1, which cannot be located, and
// the card would never appear. In production the reader's address is public and
// this is never called.
func (c *Client) LocateSelf(ctx context.Context) (IPLocation, error) {
	return c.locate(ctx, map[string]string{"key": c.key})
}

// Geocode turns a place name into its centre point.
//
// The IP endpoint only knows Chinese cities well enough to return a bounding
// box; for a foreign address it answers with the province and city and no
// rectangle at all. This is the fallback that lets the page still say how far
// the reader is, and it costs one more request — so it is called only when the
// IP answer had no centre, never as a second step for every lookup.
func (c *Client) Geocode(ctx context.Context, address string) (lat, lng float64, ok bool, err error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return 0, 0, false, nil
	}

	body, err := c.get(ctx, "/v3/geocode/geo", map[string]string{
		"key":     c.key,
		"address": address,
	})
	if err != nil {
		return 0, 0, false, err
	}

	var payload struct {
		Status   flexString `json:"status"`
		Info     flexString `json:"info"`
		Infocode flexString `json:"infocode"`
		Geocodes []struct {
			Location flexString `json:"location"`
		} `json:"geocodes"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, 0, false, fmt.Errorf("amap: decode geocode response: %w", err)
	}
	if string(payload.Status) != "1" {
		return 0, 0, false, fmt.Errorf("amap: %s (%s)", payload.Info, payload.Infocode)
	}
	if len(payload.Geocodes) == 0 {
		// An address AMap does not cover: not an error, just nothing to say.
		return 0, 0, false, nil
	}

	// "lng,lat" — the other way round from the type it becomes.
	parts := strings.Split(string(payload.Geocodes[0].Location), ",")
	if len(parts) != 2 {
		return 0, 0, false, nil
	}
	lngValue, errLng := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	latValue, errLat := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errLng != nil || errLat != nil {
		return 0, 0, false, nil
	}
	return latValue, lngValue, true, nil
}

// get performs one signed GET and returns the body.
func (c *Client) get(ctx context.Context, path string, params map[string]string) ([]byte, error) {
	query := c.signedQuery(params)
	endpoint := c.baseURL + path + "?" + query

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("amap: build request: %w", err)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("amap: %s: %w", path, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("amap: %s: unexpected status %s", path, response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, fmt.Errorf("amap: read %s: %w", path, err)
	}
	return body, nil
}

// signedQuery renders params as a query string, adding `sig` when a secret is
// configured.
//
// The signature is MD5 over the parameters sorted by name, joined as
// `k=v&k=v`, with the private key appended directly — no separator. That is
// AMap's documented rule, and it is computed over the *raw* values; the result
// is URL-encoded afterwards, when the wire format is built.
func (c *Client) signedQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var canonical strings.Builder
	for i, key := range keys {
		if i > 0 {
			canonical.WriteByte('&')
		}
		canonical.WriteString(key)
		canonical.WriteByte('=')
		canonical.WriteString(params[key])
	}

	wire := url.Values{}
	for key, value := range params {
		wire.Set(key, value)
	}
	if c.secret != "" {
		sum := md5.Sum([]byte(canonical.String() + c.secret))
		wire.Set("sig", hex.EncodeToString(sum[:]))
	}
	return wire.Encode()
}

// rectangleCentre turns "lng,lat;lng,lat" into its middle point.
func rectangleCentre(raw string) (lat, lng float64, ok bool) {
	parts := strings.Split(strings.TrimSpace(raw), ";")
	if len(parts) != 2 {
		return 0, 0, false
	}
	first := strings.Split(parts[0], ",")
	second := strings.Split(parts[1], ",")
	if len(first) != 2 || len(second) != 2 {
		return 0, 0, false
	}

	parse := func(text string) (float64, bool) {
		value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return 0, false
		}
		return value, true
	}

	lng1, ok1 := parse(first[0])
	lat1, ok2 := parse(first[1])
	lng2, ok3 := parse(second[0])
	lat2, ok4 := parse(second[1])
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return 0, 0, false
	}
	return (lat1 + lat2) / 2, (lng1 + lng2) / 2, true
}

// flexString decodes a JSON value that AMap writes either as a string or as an
// empty array.
//
// AMap's IP endpoint answers `"city": []` when it has nothing to say — a shape
// that fails a plain `string` field and would otherwise turn "unknown city" into
// a decode error for the whole response.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*f = flexString(text)
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		// Empty array or a list of values; only the empty case means "nothing",
		// and AMap never sends the other one for these fields.
		*f = ""
		return nil
	}
	// Numbers appear for adcode on some plans.
	*f = flexString(trimmed)
	return nil
}
