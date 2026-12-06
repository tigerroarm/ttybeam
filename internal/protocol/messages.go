package protocol

import (
	"encoding/base64"
)

type Hello struct {
	V    int    `json:"v"`
	T    string `json:"t"`
	Role string `json:"role"`
	Auth string `json:"auth"`
	TTL  int    `json:"ttl,omitempty"`
	Name string `json:"name,omitempty"`
}

type Ready struct {
	V        int    `json:"v"`
	T        string `json:"t"`
	Role     string `json:"role"`
	Room     string `json:"room"`
	ViewerID string `json:"viewer_id,omitempty"`
}

type PeerEvent struct {
	V        int    `json:"v"`
	T        string `json:"t"`
	Event    string `json:"event"`
	Name     string `json:"name,omitempty"`
	ViewerID string `json:"viewer_id,omitempty"`
}

type ErrorMessage struct {
	V       int    `json:"v"`
	T       string `json:"t"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Meta struct {
	T        string `json:"t"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
	Title    string `json:"title"`
	TTL      int    `json:"ttl"`
	Writable bool   `json:"writable"`
}

type Snapshot struct {
	T    string `json:"t"`
	Seq  int    `json:"seq"`
	Last bool   `json:"last"`
	D    string `json:"d"`
}

type Term struct {
	T string `json:"t"`
	D string `json:"d"`
}

type Exit struct {
	T    string `json:"t"`
	Code int    `json:"code"`
}

type Input struct {
	T string `json:"t"`
	D string `json:"d"`
}

type Ping struct {
	T  string `json:"t"`
	TS int64  `json:"ts"`
}

func NewMeta(cols, rows int, title string, ttl int, writable bool) Meta {
	return Meta{
		T:        "meta",
		Cols:     cols,
		Rows:     rows,
		Title:    title,
		TTL:      ttl,
		Writable: writable,
	}
}

const SnapshotChunkBytes = 24 * 1024

func NewSnapshot(seq int, last bool, raw []byte) Snapshot {
	return Snapshot{
		T:    "snapshot",
		Seq:  seq,
		Last: last,
		D:    base64.StdEncoding.EncodeToString(raw),
	}
}

// SnapshotChunks splits one replay buffer into ordered wire frames. An empty
// replay still emits a single terminal chunk so viewers can finish cleanly.
func SnapshotChunks(raw []byte) []Snapshot {
	if len(raw) == 0 {
		return []Snapshot{NewSnapshot(0, true, nil)}
	}
	count := (len(raw) + SnapshotChunkBytes - 1) / SnapshotChunkBytes
	chunks := make([]Snapshot, 0, count)
	for seq, offset := 0, 0; offset < len(raw); seq, offset = seq+1, offset+SnapshotChunkBytes {
		end := offset + SnapshotChunkBytes
		if end > len(raw) {
			end = len(raw)
		}
		chunks = append(chunks, NewSnapshot(seq, end == len(raw), raw[offset:end]))
	}
	return chunks
}

func NewTerm(raw []byte) Term {
	return Term{T: "term", D: base64.StdEncoding.EncodeToString(raw)}
}

func NewExit(code int) Exit {
	return Exit{T: "exit", Code: code}
}

func NewInput(raw []byte) Input {
	return Input{T: "input", D: base64.StdEncoding.EncodeToString(raw)}
}

func DecodeData(encoded string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(encoded)
}
