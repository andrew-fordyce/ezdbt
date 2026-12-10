package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSeedRequestArgs(t *testing.T) {
	r := seedRequest{selectors: []string{"a", "path:seeds/ref"}, target: "prod", exclude: "tag:big", fullRefresh: true, empty: true}
	want := []string{"seed", "--select", "a path:seeds/ref", "--exclude", "tag:big", "--target", "prod", "--full-refresh", "--empty"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	want = []string{"ls", "--select", "a path:seeds/ref", "--resource-type", "seed", "--exclude", "tag:big", "--target", "prod"}
	if got := r.listArgs(); !reflect.DeepEqual(got, want) {
		t.Errorf("listArgs = %q, want %q", got, want)
	}
}

func TestCsvRows(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"code,name\n", 0},
		{"code,name\nNZ,New Zealand\nAU,Australia", 2},
		{"code,note\r\nNZ,\"two\nlines\"\r\n", 1},
		{"a,b\n\"unclosed,x\n", -1},
	}
	for _, c := range cases {
		if got := csvRows(strings.NewReader(c.in)); got != c.want {
			t.Errorf("csvRows(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestFindSeeds(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("dbt_project.yml", "name: p\nseed-paths: [\"data\"]\n")
	write("data/ref/Country_Codes.csv", "code,name\nNZ,New Zealand\n")
	write("data/b.CSV", "x\n1\n2\n")
	write("data/readme.md", "not a seed")
	write("seeds/ignored.csv", "x\n")

	got, err := findSeeds(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []seedFile{
		{name: "b", path: "data/b.CSV", dir: "data", size: 6, rows: 2},
		{name: "Country_Codes", path: "data/ref/Country_Codes.csv", dir: "data/ref", size: 25, rows: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findSeeds = %+v, want %+v", got, want)
	}
}
