package dbt

import (
	"path/filepath"
	"testing"
)

func TestSamePath(t *testing.T) {
	dir := t.TempDir()
	if !SamePath(dir, filepath.Join(dir, ".")) {
		t.Error("equivalent paths should match")
	}
	if SamePath(dir, t.TempDir()) {
		t.Error("different paths should not match")
	}
}
