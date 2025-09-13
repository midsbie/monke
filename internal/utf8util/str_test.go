package utf8util

import (
	"bytes"
	"testing"
)

func TestTrimToValidUTF8(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want []byte
	}{
		{
			name: "valid ascii",
			in:   []byte("hello world"),
			want: []byte("hello world"),
		},
		{
			name: "valid utf-8",
			in:   []byte("hello, 世界"),
			want: []byte("hello, 世界"),
		},
		{
			name: "incomplete utf-8 at the end",
			in:   []byte("hello, "), // Incomplete "世"
			want: []byte("hello, "),
		},
		{
			name: "multiple incomplete utf-8 chars",
			in:   []byte("hello, 世"), // "世" and incomplete "界"
			want: []byte("hello, 世"),
		},
		{
			name: "all invalid",
			in:   []byte(""),
			want: []byte(""),
		},
		{
			name: "empty",
			in:   []byte(""),
			want: []byte(""),
		},
		{
			name: "a single valid non-ascii char",
			in:   []byte("世"),
			want: []byte("世"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TrimToValidUTF8(tt.in)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("TrimToValidUTF8() = %q, want %q", got, tt.want)
			}
		})
	}
}
