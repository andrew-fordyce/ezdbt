package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateDir(t *testing.T) {
	t.Setenv("DBT_TARGET_PATH", "")
	project := t.TempDir()
	if _, _, err := stateDir(project); err == nil {
		t.Error("stateDir with no target/manifest.json: want an error")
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
	write(filepath.Join(project, "target", "manifest.json"), "{}")
	if got, results, err := stateDir(project); err != nil || got != "target" || results {
		t.Errorf("stateDir = %q, %v, %v; want \"target\", no results", got, results, err)
	}
	write(filepath.Join(project, "target", "run_results.json"), "{}")
	if _, results, _ := stateDir(project); !results {
		t.Error("stateDir with run_results.json: want results")
	}

	// a target-path outside the project stays absolute, since it isn't under where dbt runs
	outside := filepath.Join(t.TempDir(), "elsewhere")
	write(filepath.Join(outside, "manifest.json"), "{}")
	write(filepath.Join(project, "dbt_project.yml"), "name: x\ntarget-path: \""+filepath.ToSlash(outside)+"\"\n")
	if got, _, err := stateDir(project); err != nil || got != outside {
		t.Errorf("stateDir = %q, %v; want %q", got, err, outside)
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
	files := []dbtFile{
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
	dirs := dirItems(files)
	if it, ok := exactItem(dirs, `models\marts\`); !ok || it.selector != "path:models/marts" {
		t.Errorf("exactItem dir = %+v, %v", it, ok)
	}
}
