package dbt

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateFolder(t *testing.T) {
	t.Setenv("DBT_TARGET_PATH", "")
	project := t.TempDir()
	target := filepath.Join(project, "target")
	if _, _, err := StateFolder(project, target); err == nil {
		t.Error("StateFolder with no manifest.json: want an error")
	}

	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(target, "manifest.json"), "{}")
	if got, results, err := StateFolder(project, target); err != nil || got != "target" || results {
		t.Errorf("StateFolder = %q, %v, %v; want \"target\", no results", got, results, err)
	}
	write(filepath.Join(target, "run_results.json"), "{}")
	if _, results, _ := StateFolder(project, target); !results {
		t.Error("StateFolder with run_results.json: want results")
	}

	outside := filepath.Join(t.TempDir(), "elsewhere")
	write(filepath.Join(outside, "manifest.json"), "{}")
	if got, _, err := StateFolder(project, outside); err != nil || got != outside {
		t.Errorf("StateFolder = %q, %v; want %q", got, err, outside)
	}

	baseline := filepath.Join(target, "baseline")
	if err := SaveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if got, results, err := StateFolder(project, baseline); err != nil || got != filepath.Join("target", "baseline") || !results {
		t.Errorf("after SaveBaseline: %q, %v, %v; want target baseline with results", got, results, err)
	}
	os.Remove(filepath.Join(target, "run_results.json"))
	if err := SaveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if _, results, _ := StateFolder(project, baseline); results {
		t.Error("SaveBaseline without run_results.json: want the old one removed")
	}

	if !MovingState(project, "target") || !MovingState(project, target) {
		t.Error("MovingState(target): want true")
	}
	if MovingState(project, filepath.Join("target", "baseline")) || MovingState(project, "") {
		t.Error("MovingState(baseline or none): want false")
	}
}
