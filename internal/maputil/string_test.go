package maputil

import "testing"

func TestStringOrEmpty(t *testing.T) {
	tests := []struct {
		name string
		m    map[string]any
		key  string
		want string
	}{
		{
			name: "key exists with string value",
			m:    map[string]any{"foo": "bar"},
			key:  "foo",
			want: "bar",
		},
		{
			name: "key exists with non-string value",
			m:    map[string]any{"foo": 123},
			key:  "foo",
			want: "",
		},
		{
			name: "key does not exist",
			m:    map[string]any{"bar": "baz"},
			key:  "foo",
			want: "",
		},
		{
			name: "map is nil",
			m:    nil,
			key:  "foo",
			want: "",
		},
		{
			name: "key exists with empty string value",
			m:    map[string]any{"foo": ""},
			key:  "foo",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StringOrEmpty(tt.m, tt.key); got != tt.want {
				t.Errorf("StringOrEmpty() = %v, want %v", got, tt.want)
			}
		})
	}
}
