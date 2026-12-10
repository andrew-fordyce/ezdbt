package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCleanRequestArgs(t *testing.T) {
	if got, want := (cleanRequest{}).args(), []string{"clean"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, want := (cleanRequest{outside: true}).args(), []string{"clean", "--no-clean-project-files-only"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestCleanTargetNames(t *testing.T) {
	t.Setenv("DBT_TARGET_PATH", "")
	dir := t.TempDir()
	if got, want := cleanTargetNames(dir, "name: p\n"), []string{"target"}; !reflect.DeepEqual(got, want) {
		t.Errorf("default = %q, want %q", got, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "dbt_project.yml"), []byte("name: p\ntarget-path: build/out\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := cleanTargetNames(dir, "name: p\ntarget-path: build/out\n"), []string{"build/out"}; !reflect.DeepEqual(got, want) {
		t.Errorf("with target-path = %q, want %q", got, want)
	}
	yml := "name: p\nclean-targets:\n  - target\n  - dbt_packages\n"
	if got, want := cleanTargetNames(dir, yml), []string{"target", "dbt_packages"}; !reflect.DeepEqual(got, want) {
		t.Errorf("clean-targets = %q, want %q", got, want)
	}
}

func TestWithin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p")
	cases := []struct {
		path string
		want bool
	}{
		{root, true},
		{filepath.Join(root, "target"), true},
		{filepath.Join(root, "..", "elsewhere"), false},
		{root + "x", false},
	}
	for _, c := range cases {
		if got := within(root, c.path); got != c.want {
			t.Errorf("within(%q, %q) = %v, want %v", root, c.path, got, c.want)
		}
	}
}

func TestInspectCleanTargets(t *testing.T) {
	t.Setenv("DBT_TARGET_PATH", "")
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	write := func(rel, content string) {
		path := filepath.Join(project, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	yml := "name: p\n"
	write("dbt_project.yml", yml)
	write("target/run_results.json", "{}")
	write("target/baseline/manifest.json", "{}")
	write("dbt_packages/dbt_utils/dbt_project.yml", "name: dbt_utils\n")
	write("models/staging/a.sql", "select 1")

	tracked := func(path string) int {
		if filepath.Base(path) == "dbt_packages" {
			return 3
		}
		return 0
	}
	got := inspectCleanTargets(project, yml, []string{"target", "dbt_packages", "models/staging", ".", "../elsewhere", "logs"}, tracked)
	summary := map[string]string{}
	for _, c := range got {
		var keys []string
		for _, l := range c.losses {
			keys = append(keys, l.key)
		}
		summary[c.name] = strings.Join([]string{
			map[bool]string{true: "in", false: "out"}[c.inside],
			map[bool]string{true: "exists", false: "missing"}[c.exists],
			strings.Join(keys, "+"),
			strings.Join(c.danger, "; "),
		}, " | ")
	}
	want := map[string]string{
		"target":         "in | exists | results+baseline | ",
		"dbt_packages":   "in | exists | packages | has 3 file(s) tracked by git",
		"models/staging": "in | exists |  | is inside model-paths (models)",
		".":              "in | exists | results+baseline+packages | holds the whole dbt project; holds model-paths (models); holds seed-paths (seeds); holds macro-paths (macros); holds snapshot-paths (snapshots); holds test-paths (tests)",
		"../elsewhere":   "out | missing |  | ",
		"logs":           "in | missing |  | ",
	}
	if !reflect.DeepEqual(summary, want) {
		for name := range want {
			if summary[name] != want[name] {
				t.Errorf("%s:\n got  %q\n want %q", name, summary[name], want[name])
			}
		}
	}
	if got[0].files != 2 || got[0].size != 4 {
		t.Errorf("target: %d files, %d bytes; want 2 files, 4 bytes", got[0].files, got[0].size)
	}
}
