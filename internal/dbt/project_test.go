package dbt

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ezdbt/internal/dbttest"
)

func TestProjectsBelow(t *testing.T) {
	root := t.TempDir()
	mk := func(dirs ...string) {
		for _, d := range dirs {
			full := filepath.Join(root, filepath.FromSlash(d))
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(full, "dbt_project.yml"), []byte("name: x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// skipped folders and anything deeper than the shallowest match are passed over
	mk("a/b", "c/d", "a/b/nested", "x/y/z", ".hidden/p", "dbt_packages/p", "target/p", "skip/p")
	found, _, deeper := projectsBelow(root, 3, filepath.Join(root, "skip"))
	want := []string{filepath.Join(root, "a", "b"), filepath.Join(root, "c", "d")}
	if !reflect.DeepEqual(found, want) || deeper {
		t.Errorf("projectsBelow = %v (deeper %v), want %v", found, deeper, want)
	}

	if found, _, deeper := projectsBelow(root, 1, ""); found != nil || !deeper {
		t.Errorf("depth 1: projectsBelow = %v (deeper %v), want nothing with folders left unsearched", found, deeper)
	}
}

func TestInPackages(t *testing.T) {
	for dir, want := range map[string]bool{
		filepath.Join("repo", "dbt"):                        false,
		filepath.Join("repo", "dbt", "dbt_packages", "pkg"): true,
		filepath.Join("repo", "DBT_MODULES", "pkg"):         true,
	} {
		if got := inPackages(dir); got != want {
			t.Errorf("inPackages(%q) = %v, want %v", dir, got, want)
		}
	}
}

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

func TestProjectPaths(t *testing.T) {
	tests := []struct {
		name string
		yml  string
		want []string
	}{
		{"empty inline list falls back", "seed-paths: []\n", []string{"seeds"}},
		{"empty block list falls back", "seed-paths:\nname: x\n", []string{"seeds"}},
		{"indented key is not top level", "nested:\n  seed-paths: [data]\n", []string{"seeds"}},
		{"similar key is ignored", "seed-paths-extra: [data]\n", []string{"seeds"}},
		{"block list skips comments", "seed-paths:\n  # first\n  - data # inline\n  - 'more'\n", []string{"data", "more"}},
		{"inline list trims spaces and blanks", "seed-paths: [ data , , \"more\" ]\n", []string{"data", "more"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ProjectPaths(test.yml, "seed-paths", "seeds"); !reflect.DeepEqual(got, test.want) {
				t.Errorf("ProjectPaths(%q) = %q, want %q", test.yml, got, test.want)
			}
		})
	}
}

func TestProjectSetting(t *testing.T) {
	yml := "name: 'jaffle_shop'\r\nprofile: \"warehouse\"  # which profile\r\n  version: nested\r\n"
	tests := []struct{ key, want string }{
		{"name", "jaffle_shop"},
		{"profile", "warehouse"},
		{"version", ""},
		{"missing", ""},
	}
	for _, test := range tests {
		if got := ProjectSetting(yml, test.key); got != test.want {
			t.Errorf("ProjectSetting(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestTargetDir(t *testing.T) {
	p := dbttest.NewDir(t)
	absolute := filepath.Join(t.TempDir(), "elsewhere")
	tests := []struct {
		name string
		env  string
		yml  string
		want string
	}{
		{"default", "", "name: x\n", p.Path("target")},
		{"project setting", "", "target-path: \"build\" # out\n", p.Path("build")},
		{"environment wins", "env_target", "target-path: build\n", p.Path("env_target")},
		{"absolute path", absolute, "", absolute},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("DBT_TARGET_PATH", test.env)
			p.WriteFile("dbt_project.yml", test.yml)
			if got := TargetDir(p.Root); got != test.want {
				t.Errorf("TargetDir() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestFindFiles(t *testing.T) {
	p := dbttest.NewDir(t)
	for name, content := range map[string]string{
		"dbt_project.yml":               "model-paths: [models, extra, missing]\n",
		"models/staging/stg_orders.sql": "select 1",
		"models/marts/fct_orders.py":    "def model(dbt, session): pass",
		"models/schema.yml":             "version: 2",
		"models/README.md":              "docs",
		"extra/int_orders.sql":          "select 1",
		"analyses/not_a_model.sql":      "select 1",
	} {
		p.WriteFile(name, content)
	}
	files, err := FindFiles(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	var got []File
	for _, f := range files {
		if f.Modified == "" {
			t.Errorf("%s has no modified time", f.Path)
		}
		f.Modified = ""
		got = append(got, f)
	}
	want := []File{
		{Path: "models/marts/fct_orders.py", Name: "fct_orders.py", Directory: "models/marts", Model: "fct_orders", Root: "models"},
		{Path: "models/staging/stg_orders.sql", Name: "stg_orders.sql", Directory: "models/staging", Model: "stg_orders", Root: "models"},
		{Path: "extra/int_orders.sql", Name: "int_orders.sql", Directory: "extra", Model: "int_orders", Root: "extra"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FindFiles() = %+v, want %+v", got, want)
	}
}

func TestProfilesDir(t *testing.T) {
	p := dbttest.NewDir(t)
	p.Setenv()
	if _, _, err := ProfilesDir(p.Root); err == nil {
		t.Error("ProfilesDir() with no profiles.yml anywhere should fail")
	}

	home := filepath.Join(p.Home, ".dbt")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "profiles.yml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if dir, source, err := ProfilesDir(p.Root); err != nil || dir != home || source != "~/.dbt" {
		t.Errorf("ProfilesDir() from home = %q, %q, %v", dir, source, err)
	}

	p.WriteFile("profiles.yml", "")
	if dir, source, err := ProfilesDir(p.Root); err != nil || dir != p.Root || source != "dbt project folder" {
		t.Errorf("ProfilesDir() in project = %q, %q, %v", dir, source, err)
	}

	explicit := dbttest.NewDir(t)
	explicit.WriteFile("profiles.yml", "")
	t.Setenv("DBT_PROFILES_DIR", explicit.Root)
	if dir, source, err := ProfilesDir(p.Root); err != nil || dir != explicit.Root || source != "DBT_PROFILES_DIR environment variable" {
		t.Errorf("ProfilesDir() with env = %q, %q, %v", dir, source, err)
	}

	t.Setenv("DBT_PROFILES_DIR", t.TempDir())
	if _, _, err := ProfilesDir(p.Root); err == nil {
		t.Error("ProfilesDir() should fail when DBT_PROFILES_DIR has no profiles.yml, even with others present")
	}
}
