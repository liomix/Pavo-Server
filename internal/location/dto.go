package location

// locationPayload is one reader's answer as the API reports it.
//
// Optional numbers are pointers so "unknown" and "zero" stay distinguishable on
// the wire: a reader standing in the owner's own city is 0 km away, which is a
// real answer, while an address the provider could not place has no distance at
// all. The client paints the same card either way, but only one of them may say
// "约 0 公里".
type locationPayload struct {
	IP       string `json:"ip"`
	Province string `json:"province"`
	City     string `json:"city"`
	Adcode   string `json:"adcode"`
	// Label is "省 市" pre-joined, so the client does not reimplement the rule
	// that municipalities should not be printed twice.
	Label      string   `json:"label"`
	Latitude   *float64 `json:"latitude,omitempty"`
	Longitude  *float64 `json:"longitude,omitempty"`
	DistanceKm *int     `json:"distanceKm,omitempty"`
	// OwnerLabel names the place the distance is measured to.
	OwnerLabel string `json:"ownerLabel,omitempty"`
	// Known is false when the provider had nothing to say about this address —
	// the client hides the card instead of printing an empty sentence.
	Known bool `json:"known"`
}

// toPayload converts a result into its wire shape.
func toPayload(r Result) locationPayload {
	payload := locationPayload{
		IP:         r.IP,
		Province:   r.Province,
		City:       r.City,
		Adcode:     r.Adcode,
		Label:      r.Label(),
		OwnerLabel: r.OwnerLabel,
		Known:      r.Known(),
	}
	if r.HasCentre {
		latitude, longitude := r.Centre.Latitude, r.Centre.Longitude
		payload.Latitude = &latitude
		payload.Longitude = &longitude
	}
	if r.DistanceKnown {
		distance := r.DistanceKm
		payload.DistanceKm = &distance
	}
	return payload
}
