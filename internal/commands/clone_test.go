package commands

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/dbttest"
)

func TestCloneRequestArgs(t *testing.T) {
	var down dbt.Depth
	if err := down.Set("true"); err != nil {
		t.Fatal(err)
	}
	r := cloneRequest{selectors: []string{"stg_orders"}, down: down, state: "prod-artifacts", target: "dev", threads: 50, fullRefresh: true}
	want := []string{"clone", "--select", "stg_orders+", "--state", "prod-artifacts", "--target", "dev", "--threads", "50", "--full-refresh"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	wantLs := []string{"ls", "--select", "stg_orders+", "--resource-type", "model", "--state", "prod-artifacts", "--target", "dev"}
	if got := r.listArgs(); !reflect.DeepEqual(got, wantLs) {
		t.Errorf("listArgs = %q, want %q", got, wantLs)
	}
}

func TestStateMaterializations(t *testing.T) {
	path := dbttest.NewDir(t).WriteFile("manifest.json", `{"metadata": {}, "nodes": {
		"model.shop.stg_orders": {"resource_type": "model", "name": "stg_orders", "package_name": "shop", "config": {"materialized": "table"}},
		"model.shop.Orders_View": {"resource_type": "model", "name": "Orders_View", "package_name": "shop", "config": {"materialized": "view"}},
		"model.other.pkg_model": {"resource_type": "model", "name": "pkg_model", "package_name": "other", "config": {"materialized": "table"}},
		"test.shop.not_null_x": {"resource_type": "test", "name": "not_null_x", "package_name": "shop", "config": {"materialized": "test"}}
	}}`)
	got, err := stateMaterializations(path, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"stg_orders": "table", "orders_view": "view"}; !reflect.DeepEqual(got, want) {
		t.Errorf("stateMaterializations = %v, want %v", got, want)
	}

	files := []dbt.File{{Model: "stg_orders", Directory: "models/staging"}, {Model: "new_model", Directory: "models/staging"}}
	list := inStateColumn(got)(listModels(files, scopeModel))
	if c := list.rows()[0][2]; c.Text != "table" {
		t.Errorf("stg_orders cell = %+v", c)
	}
	if c := list.rows()[1][2]; c.Text != "missing" || c.Color != "Yellow" {
		t.Errorf("new_model cell = %+v", c)
	}
	if c := inStateColumn(got)(listModels(files, scopeDirectory)).rows()[0][2]; c.Text != "1" {
		t.Errorf("dir in-state count = %+v, want 1", c)
	}
	if c := list.filtered("new").rows()[0][2]; c.Text != "missing" {
		t.Errorf("filtered list kept the wrong in-state cell: %+v", c)
	}
}

func TestFindStateFolders(t *testing.T) {
	p := dbttest.NewDir(t)
	p.Setenv()
	write := func(rel string, mod time.Time) { p.WriteFileAt(rel, "{}", mod) }
	now := time.Now()
	write("dbt_project.yml", now)
	write("target/manifest.json", now)                      // your own artifacts
	write("target/baseline/manifest.json", now)             // ezdbt's baseline of them
	write("target/prod/manifest.json", now.Add(-time.Hour)) // downloaded into target: kept
	write("prod-artifacts/manifest.json", now.Add(-time.Minute))
	write("dbt_packages/pkg/target/manifest.json", now)
	write(".git/x/manifest.json", now)
	write("a/b/c/d/manifest.json", now) // too deep

	var got []string
	for _, c := range findStateFolders(p.Root) {
		got = append(got, filepath.ToSlash(c.dir))
	}
	if want := []string{"prod-artifacts", "target/prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("findStateFolders = %q, want %q (newest first)", got, want)
	}
}
