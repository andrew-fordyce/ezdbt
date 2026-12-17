package commands

import (
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2EBuildExactModelWithFlags(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "+stg_orders", "--exclude", "tag:slow", "--target", "prod", "--full-refresh"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "y\n",
		"build", "stg_orders", "-u", "--exclude", "tag:slow", "--target", "prod", "--full-refresh")
	ezdbtCheck(t, out, code, 0,
		"dbt build --select +stg_orders --exclude tag:slow --target prod --full-refresh",
		"Build complete")
	project.WantDbtCalls(want)
}

func TestE2EBuildPickerSelectsEach(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "fct_orders", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "a\ny\n", "build")
	ezdbtCheck(t, out, code, 0, "Select models to build by ID", "dbt build --select fct_orders stg_orders")
	project.WantDbtCalls(want)
}

func TestE2EBuildPickerExclusion(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "stg_orders", "--exclude", "fct_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "1-2 ^1\ny\n", "build")
	ezdbtCheck(t, out, code, 0, "Build complete")
	project.WantDbtCalls(want)
}

func TestE2EBuildPickerGraphOperators(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "+fct_orders", "--exclude", "tag:slow", "stg_orders+"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "+1 ^2+\ny\n", "build", "--exclude", "tag:slow")
	ezdbtCheck(t, out, code, 0,
		"Add dbt's graph operators to an ID",
		"dbt build --select +fct_orders --exclude tag:slow stg_orders+",
		"Build complete")
	project.WantDbtCalls(want)
}

// -u / -d only add an operator where the picked ID doesn't already have one on that side
func TestE2EBuildPickerOperatorsWithLineageFlags(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "+fct_orders+", "@stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "+1 @2\ny\n", "build", "-u", "-d")
	ezdbtCheck(t, out, code, 0, "dbt build --select +fct_orders+ @stg_orders")
	project.WantDbtCalls(want)
}

func TestE2EBuildListPreview(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"ls", "--select", "stg_orders+", "--target", "prod"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "l\n", "build", "stg_orders", "-d", "--target", "prod")
	ezdbtCheck(t, out, code, 0, "'l' to list everything it covers first")
	project.WantDbtCalls(want)
}

func TestE2EBuildFailure(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"build", "--select", "stg_orders"}
	project.FakeDbt(dbttest.Response{Args: want, Stdout: "1 of 2 FAIL not_null_id\n", ExitCode: 1})
	out, code := runEzdbt(t, project, "y\n", "build", "stg_orders")
	ezdbtCheck(t, out, code, 1,
		"1 of 2 FAIL not_null_id",
		"dbt build reported errors or failing tests",
		"ezdbt retry")
	project.WantDbtCalls(want)
}
