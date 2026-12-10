package dbt

import (
	"reflect"
	"testing"
)

func TestModelPaths(t *testing.T) {
	tests := []struct {
		yml  string
		want []string
	}{
		{"name: x\n", []string{"models"}},
		{"model-paths: [\"models\", 'more']  # comment\n", []string{"models", "more"}},
		{"model-paths:\r\n  - models\r\n\r\n  - \"other\"\r\nseed-paths: [seeds]\r\n", []string{"models", "other"}},
	}
	for _, tt := range tests {
		if got := ModelPaths(tt.yml); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ModelPaths(%q) = %q, want %q", tt.yml, got, tt.want)
		}
	}
}
