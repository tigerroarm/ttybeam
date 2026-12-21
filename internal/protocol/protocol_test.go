package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	ttywire "github.com/tigerroarm/ttybeam/internal/crypto"
)

func TestAuthHashesSecretText(t *testing.T) {
	const secret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const want = "0f007385b6f9d4b7eeb2748605afe1a984a0a3bfa3f014d09e2a784ce9e5cd1a"
	if got := Auth(secret); got != want {
		t.Fatalf("Auth = %s, want %s", got, want)
	}
}

func TestGenerateMaterial(t *testing.T) {
	readOnly, err := GenerateMaterial(false)
	if err != nil {
		t.Fatalf("GenerateMaterial read-only: %v", err)
	}
	if readOnly.InSecret != "" {
		t.Fatal("read-only material contains an input secret")
	}
	if got := decodedLen(t, readOnly.RoomID); got != RoomIDBytes {
		t.Fatalf("room bytes = %d", got)
	}
	if got := decodedLen(t, readOnly.OutSecret); got != SecretBytes {
		t.Fatalf("output secret bytes = %d", got)
	}

	writable, err := GenerateMaterial(true)
	if err != nil {
		t.Fatalf("GenerateMaterial writable: %v", err)
	}
	if got := decodedLen(t, writable.InSecret); got != SecretBytes {
		t.Fatalf("input secret bytes = %d", got)
	}
	if writable.OutSecret == readOnly.OutSecret || writable.RoomID == readOnly.RoomID {
		t.Fatal("session material was reused")
	}

	resume, err := GenerateResumeSecret()
	if err != nil {
		t.Fatalf("GenerateResumeSecret: %v", err)
	}
	if got := decodedLen(t, resume); got != SecretBytes {
		t.Fatalf("resume secret bytes = %d", got)
	}
	if resume == writable.OutSecret || resume == writable.InSecret {
		t.Fatal("resume secret reused session material")
	}
}

func TestBuildLinksKeepsSecretsInFragment(t *testing.T) {
	const (
		room = "room_token"
		out  = "output_token"
		in   = "input_token"
	)
	links, err := BuildLinks("https://ttybeam.pages.dev/base/", room, out, in)
	if err != nil {
		t.Fatalf("BuildLinks: %v", err)
	}
	if !strings.HasSuffix(links.ReadOnly, "/base/t/room_token#k=output_token") {
		t.Fatalf("read-only link = %s", links.ReadOnly)
	}
	if !strings.HasSuffix(links.Writable, "/base/t/room_token#k=output_token&i=input_token") {
		t.Fatalf("writable link = %s", links.Writable)
	}

	for _, raw := range []string{links.ReadOnly, links.Writable} {
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("parse link: %v", err)
		}
		if parsed.RawQuery != "" {
			t.Fatalf("secret leaked into query: %s", parsed.RawQuery)
		}
		if parsed.Fragment == "" {
			t.Fatal("fragment missing")
		}
	}

	readOnly, err := BuildLinks(DefaultViewerBase, room, out, "")
	if err != nil {
		t.Fatalf("BuildLinks read-only: %v", err)
	}
	if readOnly.Writable != "" {
		t.Fatalf("read-only session generated writable link: %s", readOnly.Writable)
	}
}

func TestRingWrapsAndKeepsNewestBytes(t *testing.T) {
	ring := NewRing(8)
	ring.Write([]byte("abcdef"))
	ring.Write([]byte("ghij"))
	if got := string(ring.Snapshot()); got != "cdefghij" {
		t.Fatalf("snapshot = %q, want cdefghij", got)
	}

	ring.Write([]byte("0123456789"))
	if got := string(ring.Snapshot()); got != "23456789" {
		t.Fatalf("large write snapshot = %q", got)
	}
	if ring.Len() != 8 {
		t.Fatalf("ring length = %d", ring.Len())
	}
}

func TestRingCapacityIsTwoMiB(t *testing.T) {
	if RingCapacity != 2*1024*1024 {
		t.Fatalf("RingCapacity = %d", RingCapacity)
	}
	ring := NewRing(RingCapacity)
	first := strings.Repeat("a", RingCapacity)
	ring.Write([]byte(first))
	ring.Write([]byte("tail"))
	snapshot := string(ring.Snapshot())
	if len(snapshot) != RingCapacity {
		t.Fatalf("snapshot size = %d", len(snapshot))
	}
	if !strings.HasSuffix(snapshot, "tail") {
		t.Fatal("newest bytes missing after wrap")
	}
}

func TestSnapshotChunksEmpty(t *testing.T) {
	chunks := SnapshotChunks("session-one", nil)
	if len(chunks) != 1 {
		t.Fatalf("empty snapshot chunks = %d", len(chunks))
	}
	if chunks[0].T != "snapshot" || chunks[0].SID != "session-one" || chunks[0].Seq != 0 || !chunks[0].Last || chunks[0].D != "" {
		t.Fatalf("empty snapshot = %+v", chunks[0])
	}
}

func TestSnapshotChunksTwoMiBAndFrameSize(t *testing.T) {
	ring := NewRing(RingCapacity)
	data := make([]byte, RingCapacity)
	for i := range data {
		data[i] = byte(i % 251)
	}
	ring.Write(data)

	chunks := SnapshotChunks("session-one", ring.Snapshot())
	wantChunks := (RingCapacity + SnapshotChunkBytes - 1) / SnapshotChunkBytes
	if len(chunks) != wantChunks {
		t.Fatalf("snapshot chunks = %d, want %d", len(chunks), wantChunks)
	}

	var rebuilt []byte
	codec, err := ttywire.NewCodec("out-token", "", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	for index, chunk := range chunks {
		if chunk.SID != "session-one" {
			t.Fatalf("chunk %d session = %q", index, chunk.SID)
		}
		if chunk.Seq != index {
			t.Fatalf("chunk %d has seq %d", index, chunk.Seq)
		}
		if chunk.Last != (index == len(chunks)-1) {
			t.Fatalf("chunk %d last = %v", index, chunk.Last)
		}
		raw, err := DecodeData(chunk.D)
		if err != nil {
			t.Fatalf("decode chunk %d: %v", index, err)
		}
		if len(raw) > SnapshotChunkBytes {
			t.Fatalf("chunk %d raw size = %d", index, len(raw))
		}
		rebuilt = append(rebuilt, raw...)

		plain, err := json.Marshal(chunk)
		if err != nil {
			t.Fatalf("marshal chunk: %v", err)
		}
		frame, err := codec.SealDirectedOutput(
			"AAAAAAAAAAAAAAAAAAAAAA",
			uint64(index),
			plain,
		)
		if err != nil {
			t.Fatalf("seal chunk: %v", err)
		}
		if len(frame) >= 128*1024 {
			t.Fatalf("encrypted snapshot frame %d is %d bytes", index, len(frame))
		}
	}
	if !bytes.Equal(rebuilt, data) {
		t.Fatal("rebuilt snapshot does not match ring contents")
	}
}

func decodedLen(t *testing.T, encoded string) int {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode token %q: %v", encoded, err)
	}
	if hex.EncodeToString(raw) == "" {
		t.Fatal("empty decoded token")
	}
	return len(raw)
}
