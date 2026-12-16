package dbt

import (
	"path/filepath"
	"testing"

	"ezdbt/internal/dbttest"
)

func TestStateFolder(t *testing.T) {
	p := dbttest.NewDir(t)
	p.Setenv()
	target := p.Path("target")
	if _, _, err := StateFolder(p.Root, target); err == nil {
		t.Error("StateFolder with no manifest.json: want an error")
	}

	p.WriteFile("target/manifest.json", "{}")
	if got, results, err := StateFolder(p.Root, target); err != nil || got != "target" || results {
		t.Errorf("StateFolder = %q, %v, %v; want \"target\", no results", got, results, err)
	}
	p.WriteFile("target/run_results.json", "{}")
	if _, results, _ := StateFolder(p.Root, target); !results {
		t.Error("StateFolder with run_results.json: want results")
	}

	outside := dbttest.NewDir(t)
	outside.StateArtifacts(".", false)
	if got, _, err := StateFolder(p.Root, outside.Root); err != nil || got != outside.Root {
		t.Errorf("StateFolder = %q, %v; want %q", got, err, outside.Root)
	}

	baseline := filepath.Join(target, "baseline")
	if err := SaveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if got, results, err := StateFolder(p.Root, baseline); err != nil || got != filepath.Join("target", "baseline") || !results {
		t.Errorf("after SaveBaseline: %q, %v, %v; want target baseline with results", got, results, err)
	}
	p.Remove("target/run_results.json")
	if err := SaveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if _, results, _ := StateFolder(p.Root, baseline); results {
		t.Error("SaveBaseline without run_results.json: want the old one removed")
	}

	if !MovingState(p.Root, "target") || !MovingState(p.Root, target) {
		t.Error("MovingState(target): want true")
	}
	if MovingState(p.Root, filepath.Join("target", "baseline")) || MovingState(p.Root, "") {
		t.Error("MovingState(baseline or none): want false")
	}
}
