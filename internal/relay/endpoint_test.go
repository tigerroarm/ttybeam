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
	if !strings.HasPrefix(got, "wss://ttybeam-relay.difanmu.workers.dev/ws?") {
		t.Fatalf("default endpoint = %q", got)
	}
}
