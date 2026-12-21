package relay

import (
	"fmt"
	"net/url"
	"strings"
)

const DefaultURL = "wss://relay.difan.dpdns.org/ws"

// FallbackURL is the workers.dev public relay. Hosts and viewers try it when
// the default custom-domain entry is unreachable.
const FallbackURL = "wss://ttybeam-relay.difanmu.workers.dev/ws"

func CandidateBases(base string) []string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = DefaultURL
	}
	bases := []string{base}
	switch {
	case sameRelayBase(base, DefaultURL) && !sameRelayBase(base, FallbackURL):
		bases = append(bases, FallbackURL)
	case sameRelayBase(base, FallbackURL) && !sameRelayBase(base, DefaultURL):
		bases = append(bases, DefaultURL)
	}
	return bases
}

func CandidateEndpoints(base, roomID string) ([]string, error) {
	candidates := CandidateBases(base)
	endpoints := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		endpoint, err := Endpoint(candidate, roomID)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func sameRelayBase(left, right string) bool {
	leftURL, leftErr := url.Parse(strings.TrimSpace(left))
	rightURL, rightErr := url.Parse(strings.TrimSpace(right))
	if leftErr != nil || rightErr != nil {
		return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
	}
	return strings.EqualFold(leftURL.Host, rightURL.Host)
}

// Endpoint normalizes a relay base URL and attaches the room id to the query.
// A bare host gets the protocol's standard /ws path.
func Endpoint(base, roomID string) (string, error) {
	if strings.TrimSpace(base) == "" {
		base = DefaultURL
	}
	if roomID == "" {
		return "", fmt.Errorf("ttybeam: empty room id")
	}

	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", fmt.Errorf("ttybeam: parse relay URL: %w", err)
	}
	switch u.Scheme {
	case "wss", "ws":
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("ttybeam: relay URL must use ws, wss, http, or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("ttybeam: relay URL is missing a host")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws"
	}
	u.Fragment = ""
	query := u.Query()
	query.Set("room", roomID)
	u.RawQuery = query.Encode()
	return u.String(), nil
}
