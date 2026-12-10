package commands

import (
	"os"
	"path/filepath"
	"testing"

	"ezdbt/internal/dbt"
)

func TestStateFolder(t *testing.T) {
	t.Setenv("DBT_TARGET_PATH", "")
	project := t.TempDir()
	target := filepath.Join(project, "target")
	if _, _, err := stateFolder(project, target); err == nil {
		t.Error("stateFolder with no manifest.json: want an error")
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
	if got, results, err := stateFolder(project, target); err != nil || got != "target" || results {
		t.Errorf("stateFolder = %q, %v, %v; want \"target\", no results", got, results, err)
	}
	write(filepath.Join(target, "run_results.json"), "{}")
	if _, results, _ := stateFolder(project, target); !results {
		t.Error("stateFolder with run_results.json: want results")
	}

	// a folder outside the project stays absolute, since it isn't under where dbt runs
	outside := filepath.Join(t.TempDir(), "elsewhere")
	write(filepath.Join(outside, "manifest.json"), "{}")
	if got, _, err := stateFolder(project, outside); err != nil || got != outside {
		t.Errorf("stateFolder = %q, %v; want %q", got, err, outside)
	}

	// saving a baseline copies both files and drops a stale run_results.json
	baseline := filepath.Join(target, "baseline")
	if err := saveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if got, results, err := stateFolder(project, baseline); err != nil || got != filepath.Join("target", "baseline") || !results {
		t.Errorf("after saveBaseline: %q, %v, %v; want target\\baseline with results", got, results, err)
	}
	os.Remove(filepath.Join(target, "run_results.json"))
	if err := saveBaseline(target, baseline); err != nil {
		t.Fatal(err)
	}
	if _, results, _ := stateFolder(project, baseline); results {
		t.Error("saveBaseline without run_results.json: want the old one removed")
	}

	if !movingState(project, "target") || !movingState(project, target) {
		t.Error("movingState(target): want true")
	}
	if movingState(project, filepath.Join("target", "baseline")) || movingState(project, "") {
		t.Error("movingState(baseline or none): want false")
	}
}

func TestStateFlag(t *testing.T) {
	var f stateFlag
	if err := f.Set("true"); err != nil || !f.set || f.dir != "" {
		t.Errorf("--state: got %+v, %v", f, err)
	}
	if err := f.Set("target/baseline"); err != nil || !f.set || f.dir != "target/baseline" {
		t.Errorf("--state=target/baseline: got %+v, %v", f, err)
	}
	if err := f.Set(""); err == nil {
		t.Error("--state=: want an error")
	}
}
func TestWithLineage(t *testing.T) {
	var up, down depth
	if err := up.Set("true"); err != nil {
		t.Fatal(err)
	}
	if err := down.Set("2"); err != nil {
		t.Fatal(err)
	}
	if got, want := withLineage([]string{"a", "path:models/staging"}, up, down), "+a+2 +path:models/staging+2"; got != want {
		t.Errorf("withLineage = %q, want %q", got, want)
	}
	if err := up.Set("0"); err == nil {
		t.Error("depth.Set(\"0\") should fail")
	}
}

func TestExactAndFilterItems(t *testing.T) {
	files := []dbt.File{
		{Model: "stg_orders", Path: "models/staging/stg_orders.sql", Directory: "models/staging"},
		{Model: "stg_orders_v2", Path: "models/staging/stg_orders_v2.sql", Directory: "models/staging"},
		{Model: "fct_orders", Path: "models/marts/fct_orders.sql", Directory: "models/marts"},
	}
	if it, ok := exactItem(modelItems(files), "STG_ORDERS"); !ok || it.selector != "stg_orders" {
		t.Errorf("exactItem model = %+v, %v", it, ok)
	}
	if got := filterItems(modelItems(files), "staging"); len(got) != 2 {
		t.Errorf("filterItems by path matched %d, want 2", len(got))
	}
	if got := filterItems(modelItems(files), `models\staging`); len(got) != 2 {
		t.Errorf("filterItems by Windows path matched %d, want 2", len(got))
	}
	dirs := dirItems(files)
	if it, ok := exactItem(dirs, `models\marts\`); !ok || it.selector != "path:models/marts" {
		t.Errorf("exactItem dir = %+v, %v", it, ok)
	}
}
