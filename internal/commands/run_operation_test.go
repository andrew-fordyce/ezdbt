package commands

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRunOperationRequestArgs(t *testing.T) {
	r := runOperationRequest{macro: "dbt_utils.log_info", argYAML: "{message: 'hi there'}", target: "prod"}
	want := []string{"run-operation", "dbt_utils.log_info", "--args", "{message: 'hi there'}", "--target", "prod"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, want := (runOperationRequest{macro: "m"}).args(), []string{"run-operation", "m"}; !reflect.DeepEqual(got, want) {
		t.Errorf("no args = %q, want %q", got, want)
	}
}

func TestSqlMacros(t *testing.T) {
	content := `{% macro grant_select(role) %}
  grant select on {{ this }} to {{ role }}
{% endmacro %}

{%- macro clean_stale(
    days=7,
    schemas=['a', 'b'],
    note="x, (y)",
    since=modules.datetime.date.today()
) -%}
{% endmacro %}

{% macro no_args() %}{% endmacro %}
{% test not_a_macro(model) %}{% endtest %}
`
	got := sqlMacros(content, "macros/ops.sql")
	want := []macroDef{
		{name: "grant_select", path: "macros/ops.sql", args: []macroArg{{name: "role"}}},
		{name: "clean_stale", path: "macros/ops.sql", args: []macroArg{
			{"days", "7", true},
			{"schemas", "['a', 'b']", true},
			{"note", `"x, (y)"`, true},
			{"since", "modules.datetime.date.today()", true},
		}},
		{name: "no_args", path: "macros/ops.sql"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sqlMacros =\n%+v\nwant\n%+v", got, want)
	}
	if got, want := got[1].signature(), `days=7, schemas=['a', 'b'], note="x, (y)", since=modules.datetime.date.today()`; got != want {
		t.Errorf("signature = %q, want %q", got, want)
	}
}

func TestArgsYAML(t *testing.T) {
	cases := map[string]string{
		"reporter":        "'reporter'",
		"my_schema.table": "'my_schema.table'",
		"it's":            "'it''s'",
		"a: b":            "'a: b'",
		"7":               "7",
		"-1.5":            "-1.5",
		"True":            "True",
		"null":            "null",
		"[a, b]":          "[a, b]",
		"{x: 1}":          "{x: 1}",
		"'7'":             "'7'",
		` "quoted" `:      `"quoted"`,
	}
	for in, want := range cases {
		if got := yamlArg(in); got != want {
			t.Errorf("yamlArg(%q) = %q, want %q", in, got, want)
		}
	}
	if got, want := argsYAML([][2]string{{"role", "reporter"}, {"days", "7"}}), "{role: 'reporter', days: 7}"; got != want {
		t.Errorf("argsYAML = %q, want %q", got, want)
	}
	if got := argsYAML(nil); got != "" {
		t.Errorf("argsYAML(nil) = %q, want empty", got)
	}
}

func TestFindMacros(t *testing.T) {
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
	write("dbt_project.yml", "name: proj\nmacro-paths: [\"ops\"]\n")
	write("ops/b.sql", "{% macro zeta() %}{% endmacro %}")
	write("ops/a.sql", "{% macro alpha(x) %}{% endmacro %}")
	write("macros/ignored.sql", "{% macro not_in_macro_paths() %}{% endmacro %}")
	write("dbt_packages/dbt-utils/dbt_project.yml", "name: 'dbt_utils'\n")
	write("dbt_packages/dbt-utils/macros/star.sql",
		"{% macro star(from, except=[]) %}{% endmacro %}\n{% macro default__star(from) %}{% endmacro %}\n{% macro test_old(model) %}{% endmacro %}")

	got, err := findMacros(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range got {
		names = append(names, m.qualified())
	}
	if want := []string{"alpha", "zeta"}; !reflect.DeepEqual(names, want) {
		t.Errorf("project macros = %q, want %q", names, want)
	}

	got, err = findMacros(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	names = nil
	for _, m := range got {
		names = append(names, m.qualified())
	}
	if want := []string{"alpha", "zeta", "dbt_utils.star"}; !reflect.DeepEqual(names, want) {
		t.Errorf("with packages = %q, want %q", names, want)
	}
	if p := got[2].path; p != "dbt_packages/dbt-utils/macros/star.sql" {
		t.Errorf("package macro path = %q", p)
	}
}
