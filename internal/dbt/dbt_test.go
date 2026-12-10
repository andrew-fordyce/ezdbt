package dbt

import "testing"

func TestParseMajor(t *testing.T) {
	cases := []struct {
		out  string
		want int
	}{
		{"dbt 2.0.1\n", 2},
		{"dbt-fusion 2.0.0-beta.40\n", 2},
		{"Core:\n  - installed: 1.7.6\n  - latest:    1.7.6 - Up to date!\n\nPlugins:\n  - snowflake: 1.7.1 - Up to date!\n", 1},
		{"installed version: 1.0.0\n   latest version: 1.0.0\n", 1},
		{"Cloud CLI - 0.35.7 (fae78a6 2024-01-18T22:34:52Z)\n", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := ParseMajor(c.out); got != c.want {
			t.Errorf("ParseMajor(%q) = %d, want %d", c.out, got, c.want)
		}
	}
}
