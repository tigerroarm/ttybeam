package wave

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestClientAggregatesEventSubscriptions(t *testing.T) {
	t.Parallel()

	socketDir, err := os.MkdirTemp("/tmp", "ttybeam-wave-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	socketPath := filepath.Join(socketDir, "wave.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	subscriptions := make(chan []string, 4)
	inputs := make(chan []byte, 1)
	go serveFakeWaveRPC(t, listener, subscriptions, inputs)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Dial(ctx, fakeToken(socketPath))
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer client.Close()

	blocks, err := client.ListBlocks(ctx, "workspace")
	if err != nil {
		t.Fatalf("ListBlocks: %v", err)
	}
	if len(blocks) != 1 || blocks[0].BlockID != "block-1" {
		t.Fatalf("blocks = %+v", blocks)
	}

	if err := client.Subscribe(ctx, EventBlockFile, []string{"block:one"}); err != nil {
		t.Fatalf("first subscribe: %v", err)
	}
	if err := client.Subscribe(ctx, EventBlockFile, []string{"block:two"}); err != nil {
		t.Fatalf("second subscribe: %v", err)
	}

	firstScopes := <-subscriptions
	secondScopes := <-subscriptions
	want := []string{"block:one", "block:two"}
	if !reflect.DeepEqual(firstScopes, []string{"block:one"}) {
		t.Fatalf("first scopes = %v", firstScopes)
	}
	if !reflect.DeepEqual(secondScopes, want) {
		t.Fatalf("second scopes = %v, want %v", secondScopes, want)
	}

	select {
	case event := <-client.Events():
		fileData, err := event.FileData()
		if err != nil {
			t.Fatalf("FileData: %v", err)
		}
		if fileData.ZoneID != "block-2" || fileData.Data64 != "aGVsbG8=" {
			t.Fatalf("event data = %+v", fileData)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Wave event")
	}

	if err := client.ControllerInput(ctx, "block-1", []byte("id\n")); err != nil {
		t.Fatalf("ControllerInput: %v", err)
	}
	select {
	case input := <-inputs:
		if string(input) != "id\n" {
			t.Fatalf("input = %q", input)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for controller input")
	}
}

func TestMergeStrings(t *testing.T) {
	t.Parallel()

	got := mergeStrings([]string{"block:a", "block:b"}, []string{"block:b", "block:c", " "})
	want := []string{"block:a", "block:b", "block:c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeStrings = %v, want %v", got, want)
	}
}

func TestParseClaimsReadsBlockID(t *testing.T) {
	t.Parallel()

	token := fakeTokenWithClaims("/tmp/wave-test.sock", map[string]any{
		"sock":    "/tmp/wave-test.sock",
		"blockid": "block-from-token",
	})
	claims, err := ParseClaims(token)
	if err != nil {
		t.Fatalf("ParseClaims: %v", err)
	}
	if claims.BlockID != "block-from-token" {
		t.Fatalf("block ID = %q", claims.BlockID)
	}
}

func serveFakeWaveRPC(t *testing.T, listener net.Listener, subscriptions chan<- []string, inputs chan<- []byte) {
	t.Helper()
	conn, err := listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	encoder := json.NewEncoder(conn)
	for scanner.Scan() {
		var request struct {
			Command string          `json:"command"`
			ReqID   string          `json:"reqid"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			return
		}
		var data any
		switch request.Command {
		case "authenticate":
			data = map[string]any{"routeid": "proc:test"}
		case "blockslist":
			data = []map[string]any{{
				"blockid": "block-1",
				"tabid":   "tab-1",
				"meta":    map[string]any{"view": "term"},
			}}
		case "eventsub":
			var subscription struct {
				Scopes []string `json:"scopes"`
			}
			_ = json.Unmarshal(request.Data, &subscription)
			subscriptions <- subscription.Scopes
			data = nil
		case "controllerinput":
			var input struct {
				Data64 string `json:"inputdata64"`
			}
			_ = json.Unmarshal(request.Data, &input)
			raw, _ := base64.StdEncoding.DecodeString(input.Data64)
			inputs <- raw
			data = nil
		}
		response := map[string]any{
			"resid": request.ReqID,
			"data":  data,
		}
		if err := encoder.Encode(response); err != nil {
			return
		}
		if request.Command == "eventsub" {
			_ = encoder.Encode(map[string]any{
				"command": "eventrecv",
				"data": map[string]any{
					"event":  EventBlockFile,
					"scopes": []string{"block:block-2"},
					"data": map[string]any{
						"zoneid":   "block-2",
						"filename": "term",
						"fileop":   "append",
						"data64":   "aGVsbG8=",
					},
				},
			})
		}
	}
}

func fakeToken(socketPath string) string {
	return fakeTokenWithClaims(socketPath, map[string]any{
		"iss":       "waveterm",
		"sock":      socketPath,
		"procroute": true,
		"exp":       time.Now().Add(time.Hour).Unix(),
	})
}

func fakeTokenWithClaims(socketPath string, claims map[string]any) string {
	encode := base64.RawURLEncoding.EncodeToString
	header := encode([]byte(`{"alg":"none","typ":"JWT"}`))
	if claims["sock"] == nil {
		claims["sock"] = socketPath
	}
	payload, _ := json.Marshal(claims)
	return header + "." + encode(payload) + ".test"
}
