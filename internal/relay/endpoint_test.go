package relay

import (
	"net/url"
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	got, err := Endpoint("wss://example.test", "room-token")
	if err != nil {
		t.Fatalf("Endpoint: %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse endpoint: %v", err)
	}
	if parsed.Path != "/ws" {
		t.Fatalf("path = %q", parsed.Path)
	}
	if parsed.Query().Get("room") != "room-token" {
		t.Fatalf("room query = %q", parsed.Query().Get("room"))
	}

	got, err = Endpoint("https://example.test/custom", "room-token")
	if err != nil {
		t.Fatalf("Endpoint custom path: %v", err)
	}
	if !strings.HasPrefix(got, "wss://example.test/custom?") {
		t.Fatalf("custom endpoint = %q", got)
	}
}

func TestEndpointDefaultIsWSS(t *testing.T) {
	got, err := Endpoint("", "room")
	if err != nil {
		t.Fatalf("Endpoint: %v", err)
	}
	if !strings.HasPrefix(got, "wss://relay.difan.dpdns.org/ws?") {
		t.Fatalf("default endpoint = %q", got)
	}
}

func TestCandidateEndpointsFallsBackFromDefaultRelay(t *testing.T) {
	got, err := CandidateEndpoints("", "room")
	if err != nil {
		t.Fatalf("CandidateEndpoints: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("candidates = %v", got)
	}
	if !strings.HasPrefix(got[0], "wss://relay.difan.dpdns.org/ws?") {
		t.Fatalf("primary = %q", got[0])
	}
	if !strings.HasPrefix(got[1], "wss://ttybeam-relay.difanmu.workers.dev/ws?") {
		t.Fatalf("fallback = %q", got[1])
	}
}

func TestCandidateEndpointsFallsBackFromWorkersDev(t *testing.T) {
	got, err := CandidateEndpoints("wss://ttybeam-relay.difanmu.workers.dev/ws", "room")
	if err != nil {
		t.Fatalf("CandidateEndpoints: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("candidates = %v", got)
	}
	if !strings.HasPrefix(got[0], "wss://ttybeam-relay.difanmu.workers.dev/ws?") {
		t.Fatalf("primary = %q", got[0])
	}
	if !strings.HasPrefix(got[1], "wss://relay.difan.dpdns.org/ws?") {
		t.Fatalf("fallback = %q", got[1])
	}
}

func TestCandidateEndpointsKeepsExplicitRelay(t *testing.T) {
	got, err := CandidateEndpoints("wss://relay.example/ws", "room")
	if err != nil {
		t.Fatalf("CandidateEndpoints: %v", err)
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "wss://relay.example/ws?") {
		t.Fatalf("explicit candidates = %v", got)
	}
}
