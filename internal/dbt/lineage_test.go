package dbt

import "testing"

func depth(t *testing.T, value string) Depth {
	t.Helper()
	var d Depth
	if value != "" {
		if err := d.Set(value); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestWithLineage(t *testing.T) {
	tests := []struct {
		name      string
		selectors []string
		up, down  string
		want      string
	}{
		{"no lineage", []string{"a"}, "", "", "a"},
		{"all upstream", []string{"a"}, "true", "", "+a"},
		{"all downstream", []string{"a"}, "", "true", "a+"},
		{"limited upstream puts number before plus", []string{"a"}, "2", "", "2+a"},
		{"limited downstream puts number after plus", []string{"a"}, "", "3", "a+3"},
		{"each selector gets both", []string{"a", "path:models/staging"}, "true", "2", "+a+2 +path:models/staging+2"},
		{"false clears", []string{"a"}, "false", "false", "a"},
		{"no selectors", nil, "true", "true", ""},
		{"picked upstream keeps its own", []string{"+a"}, "2", "true", "+a+"},
		{"picked downstream keeps its own", []string{"a+"}, "true", "3", "+a+"},
		{"picked both keeps both", []string{"+a+"}, "true", "true", "+a+"},
		{"at covers both sides", []string{"@a"}, "true", "true", "@a"},
		{"applies per selector", []string{"+a", "b"}, "true", "", "+a +b"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := WithLineage(test.selectors, depth(t, test.up), depth(t, test.down))
			if got != test.want {
				t.Errorf("WithLineage(%q, -u=%s, -d=%s) = %q, want %q", test.selectors, test.up, test.down, got, test.want)
			}
		})
	}
}

func TestDepthSet(t *testing.T) {
	for _, bad := range []string{"0", "-1", "two", ""} {
		var d Depth
		if err := d.Set(bad); err == nil {
			t.Errorf("Depth.Set(%q) should fail", bad)
		}
	}
	tests := []struct{ value, want string }{
		{"true", "all"},
		{"4", "4"},
		{"false", ""},
	}
	for _, test := range tests {
		d := depth(t, test.value)
		if got := d.String(); got != test.want {
			t.Errorf("Depth.Set(%q).String() = %q, want %q", test.value, got, test.want)
		}
	}
	var unset *Depth
	if got := unset.String(); got != "" {
		t.Errorf("nil Depth.String() = %q, want empty", got)
	}
}
