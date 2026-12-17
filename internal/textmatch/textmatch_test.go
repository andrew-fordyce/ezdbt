package textmatch

import "testing"

func TestContains(t *testing.T) {
	const name = "AR3993__int__srt_18_strangulation_claims"
	tests := []struct {
		pattern string
		want    bool
	}{
		{"strang", true},
		{"STRANG", true},
		{"3993*strang", true},
		{"ar*int*claims", true},
		{"*claims*", true},
		{"strang*3993", false}, // the pieces must appear in order
		{"3993*nope", false},
		{"int*int", false}, // each piece is a separate occurrence
		{"", true},
	}
	for _, tt := range tests {
		if got := Contains(name, tt.pattern); got != tt.want {
			t.Errorf("Contains(%q) = %v, want %v", tt.pattern, got, tt.want)
		}
	}
}
