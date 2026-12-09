package pty

import "testing"

func TestSizeFromInts(t *testing.T) {
	tests := []struct {
		name string
		cols int
		rows int
		want Size
	}{
		{name: "normal", cols: 120, rows: 32, want: Size{Cols: 120, Rows: 32}},
		{name: "zero", cols: 0, rows: 0, want: Size{Cols: 80, Rows: 24}},
		{name: "negative", cols: -1, rows: -1, want: Size{Cols: 80, Rows: 24}},
		{name: "overflow", cols: maxDimension + 1, rows: maxDimension + 1, want: Size{Cols: 80, Rows: 24}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := SizeFromInts(test.cols, test.rows); got != test.want {
				t.Fatalf("SizeFromInts(%d, %d) = %+v, want %+v", test.cols, test.rows, got, test.want)
			}
		})
	}
}
