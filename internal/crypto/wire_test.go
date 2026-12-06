package wire

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const (
	testViewerA = "AAAAAAAAAAAAAAAAAAAAAA"
	testViewerB = "BBBBBBBBBBBBBBBBBBBBBB"
)

func TestDeriveKeyUsesSecretText(t *testing.T) {
	const (
		secret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		roomID = "AbCdEfGhIjKlMnOp"
		want   = "467dd6d3ceda7e43b794bde8cd9dc969538d5814bb0cf2ffcc60b906c9236a06"
	)

	key, err := DeriveKey(secret, roomID, infoOutput)
	if err != nil {
		t.Fatalf("DeriveKey: %v", err)
	}
	if got := hex.EncodeToString(key); got != want {
		t.Fatalf("derived key = %s, want %s", got, want)
	}
}

func TestAADCanonicalEncoding(t *testing.T) {
	const room = "AbCdEfGhIjKlMnOp"
	if got := string(OutputAAD(room, 42)); got != "ttybeam/v1/AbCdEfGhIjKlMnOp/output/42" {
		t.Fatalf("output AAD = %q", got)
	}
	if got := string(DirectedOutputAAD(room, testViewerA, 9001)); got !=
		"ttybeam/v1/AbCdEfGhIjKlMnOp/direct/AAAAAAAAAAAAAAAAAAAAAA/9001" {
		t.Fatalf("directed output AAD = %q", got)
	}
	if got := string(InputAAD(room, testViewerA, 0)); got !=
		"ttybeam/v1/AbCdEfGhIjKlMnOp/input/AAAAAAAAAAAAAAAAAAAAAA/0" {
		t.Fatalf("input AAD = %q", got)
	}
}

func TestValidViewerID(t *testing.T) {
	for _, value := range []string{
		testViewerA,
		"abcdefghijklmnopqrstuv",
		"0123456789-_ABCDEFGHIJ",
	} {
		if !ValidViewerID(value) {
			t.Fatalf("ValidViewerID(%q) = false", value)
		}
	}
	for _, value := range []string{
		"",
		"short",
		testViewerA + "A",
		testViewerA + "=",
		"AAAAAAAAAAAAAAAAAAAAA/",
		"AAAAAAAAAAAAAAAAAAAAA\u0000",
	} {
		if ValidViewerID(value) {
			t.Fatalf("ValidViewerID(%q) = true", value)
		}
	}
}

func TestOutputFrameLayoutAndRoundTrip(t *testing.T) {
	codec, err := NewCodec("output-token", "input-token", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}

	frame, err := codec.SealOutput(7, []byte("hello from the pty"))
	if err != nil {
		t.Fatalf("SealOutput: %v", err)
	}
	if frame[0] != FrameOutput {
		t.Fatalf("output frame type = %#x", frame[0])
	}
	if seq := binary.BigEndian.Uint64(frame[1:9]); seq != 7 {
		t.Fatalf("header seq = %d", seq)
	}
	seq, output, err := codec.OpenOutput(frame)
	if err != nil {
		t.Fatalf("OpenOutput: %v", err)
	}
	if seq != 7 || string(output) != "hello from the pty" {
		t.Fatalf("output = seq %d, %q", seq, output)
	}

	headerTampered := append([]byte(nil), frame...)
	binary.BigEndian.PutUint64(headerTampered[1:9], 8)
	if _, _, err := codec.OpenOutput(headerTampered); !errors.Is(err, ErrAuth) {
		t.Fatalf("seq tamper error = %v, want ErrAuth", err)
	}
}

func TestDirectedOutputBindsTarget(t *testing.T) {
	codec, err := NewCodec("output-token", "", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	frame, err := codec.SealDirectedOutput(testViewerA, 12, []byte(`{"t":"snapshot"}`))
	if err != nil {
		t.Fatalf("SealDirectedOutput: %v", err)
	}
	if frame[0] != FrameDirectedOutput {
		t.Fatalf("directed frame type = %#x", frame[0])
	}
	if got := string(frame[1 : 1+ViewerIDEncodedBytes]); got != testViewerA {
		t.Fatalf("target header = %q", got)
	}

	target, seq, plaintext, err := codec.OpenDirectedOutput(frame)
	if err != nil {
		t.Fatalf("OpenDirectedOutput: %v", err)
	}
	if target != testViewerA || seq != 12 || string(plaintext) != `{"t":"snapshot"}` {
		t.Fatalf("opened directed frame = %q %d %q", target, seq, plaintext)
	}

	redirected := append([]byte(nil), frame...)
	copy(redirected[1:1+ViewerIDEncodedBytes], testViewerB)
	if _, _, _, err := codec.OpenDirectedOutput(redirected); !errors.Is(err, ErrAuth) {
		t.Fatalf("redirected frame error = %v, want ErrAuth", err)
	}
}

func TestInputBindsViewerAndSequence(t *testing.T) {
	codec, err := NewCodec("output-token", "input-token", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	frame, err := codec.SealInput(testViewerA, 0, []byte("ls\r"))
	if err != nil {
		t.Fatalf("SealInput: %v", err)
	}
	if frame[0] != FrameInput {
		t.Fatalf("input frame type = %#x", frame[0])
	}
	viewerID, seq, input, err := codec.OpenInput(frame)
	if err != nil {
		t.Fatalf("OpenInput: %v", err)
	}
	if viewerID != testViewerA || seq != 0 || string(input) != "ls\r" {
		t.Fatalf("input = %q %d %q", viewerID, seq, input)
	}

	reassigned := append([]byte(nil), frame...)
	copy(reassigned[1:1+ViewerIDEncodedBytes], testViewerB)
	if _, _, _, err := codec.OpenInput(reassigned); !errors.Is(err, ErrAuth) {
		t.Fatalf("viewer reassignment error = %v, want ErrAuth", err)
	}

	sequenceChanged := append([]byte(nil), frame...)
	binary.BigEndian.PutUint64(sequenceChanged[1+ViewerIDEncodedBytes:], 1)
	if _, _, _, err := codec.OpenInput(sequenceChanged); !errors.Is(err, ErrAuth) {
		t.Fatalf("sequence tamper error = %v, want ErrAuth", err)
	}
}

func TestTamperAndCrossDirectionRejected(t *testing.T) {
	codec, err := NewCodec("output-token", "input-token", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}

	outputFrame, err := codec.SealOutput(0, []byte("hello"))
	if err != nil {
		t.Fatalf("SealOutput: %v", err)
	}
	tampered := append([]byte(nil), outputFrame...)
	tampered[len(tampered)-1] ^= 0xff
	if _, _, err := codec.OpenOutput(tampered); !errors.Is(err, ErrAuth) {
		t.Fatalf("tampered frame error = %v, want ErrAuth", err)
	}

	inputFrame, err := codec.SealInput(testViewerA, 0, []byte("input"))
	if err != nil {
		t.Fatalf("SealInput: %v", err)
	}
	if _, _, err := codec.OpenOutput(inputFrame); err == nil {
		t.Fatal("input frame unexpectedly opened as output")
	}
	if _, _, _, err := codec.OpenInput(outputFrame); err == nil {
		t.Fatal("output frame unexpectedly opened as input")
	}
}

func TestReadOnlyCodecRejectsInput(t *testing.T) {
	codec, err := NewCodec("output-token", "", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	if codec.InputEnabled() {
		t.Fatal("read-only codec has input enabled")
	}
	frame := make([]byte, inputHeaderSize+nonceSize+tagSize)
	frame[0] = FrameInput
	copy(frame[1:], testViewerA)
	if _, _, _, err := codec.OpenInput(frame); !errors.Is(err, ErrInputDisabled) {
		t.Fatalf("OpenInput error = %v, want ErrInputDisabled", err)
	}
}

func TestInputChunkSizeAndRelayFrameLimit(t *testing.T) {
	codec, err := NewCodec("output-token", "input-token", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	raw := bytes.Repeat([]byte{0x5a}, MaxInputChunkBytes)
	payload, err := json.Marshal(struct {
		T string `json:"t"`
		D string `json:"d"`
	}{T: "input", D: base64.StdEncoding.EncodeToString(raw)})
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	frame, err := codec.SealInput(testViewerA, 0, payload)
	if err != nil {
		t.Fatalf("SealInput max chunk: %v", err)
	}
	if len(frame) >= 128*1024 {
		t.Fatalf("max input frame = %d bytes, want < 128 KiB", len(frame))
	}
	if _, err := codec.SealInput(testViewerA, 1, make([]byte, MaxInputPayloadBytes+1)); !errors.Is(err, ErrPayloadSize) {
		t.Fatalf("oversize input error = %v, want ErrPayloadSize", err)
	}
}

func TestShortFrameRejected(t *testing.T) {
	codec, err := NewCodec("output-token", "input-token", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	if _, _, err := codec.OpenOutput([]byte{FrameOutput, 1, 2}); !errors.Is(err, ErrShortFrame) {
		t.Fatalf("OpenOutput error = %v, want ErrShortFrame", err)
	}
	if _, _, _, err := codec.OpenInput([]byte{FrameInput, 1, 2}); !errors.Is(err, ErrShortFrame) {
		t.Fatalf("OpenInput error = %v, want ErrShortFrame", err)
	}
}

func TestErrorsDoNotContainPayload(t *testing.T) {
	codec, err := NewCodec("output-token", "", "room-token")
	if err != nil {
		t.Fatalf("NewCodec: %v", err)
	}
	frame, err := codec.SealOutput(0, []byte("secret-terminal-output"))
	if err != nil {
		t.Fatalf("SealOutput: %v", err)
	}
	frame[len(frame)-1] ^= 1
	_, _, err = codec.OpenOutput(frame)
	if err == nil || strings.Contains(err.Error(), "secret-terminal-output") {
		t.Fatalf("unexpected error: %v", err)
	}
}
