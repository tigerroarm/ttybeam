package wave

import (
	"encoding/json"
	"testing"
)

func TestParseORef(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "wave string reference", raw: `"block:1234"`, want: "1234"},
		{name: "bare string", raw: `"5678"`, want: "5678"},
		{name: "object compatibility", raw: `{"otype":"block","oid":"abcd"}`, want: "abcd"},
		{name: "null", raw: `null`, want: ""},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseORef(json.RawMessage(test.raw))
			if err != nil {
				t.Fatalf("parseORef: %v", err)
			}
			if got != test.want {
				t.Fatalf("parseORef = %q, want %q", got, test.want)
			}
		})
	}
}
