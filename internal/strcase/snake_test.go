package strcase

import "testing"

func TestLowerSnake(t *testing.T) {
	cases := []struct {
		in  string
		out string
	}{
		{"RUN_COMMAND", "run_command"},
		{"RunCommand", "run_command"},
		{"runCommand", "run_command"},
		{"run-command", "run_command"},
		{"run command", "run_command"},
		{" run__command ", "run_command"},
		{"HTTPRequest", "http_request"},
		{"JSONHTTPServer", "jsonhttp_server"},
		{"path/to/file", "path_to_file"},
		{"foo:bar", "foo_bar"},
		{"", ""},
		{"_", ""},
		{"___", ""},
		{"A", "a"},
		{"aB", "a_b"},
		{"a1B", "a1_b"},
	}

	for _, c := range cases {
		got := LowerSnake(c.in)
		if got != c.out {
			t.Errorf("LowerSnake(%q) = %q; want %q", c.in, got, c.out)
		}
	}
}
