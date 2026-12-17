package commands

import (
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2ETestExactModelFailFast(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"test", "--select", "stg_orders", "--exclude", "tag:slow", "--fail-fast"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "y\n", "test", "stg_orders", "-x", "--exclude", "tag:slow")
	ezdbtCheck(t, out, code, 0,
		"dbt test --select stg_orders --exclude tag:slow --fail-fast",
		"All tests passed.")
	project.WantDbtCalls(want)
}

func TestE2ETestListPreviewListsTests(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"ls", "--select", "2+stg_orders", "--resource-type", "test"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "l\n", "test", "stg_orders", "-u=2")
	ezdbtCheck(t, out, code, 0, "'l' to list the tests first")
	project.WantDbtCalls(want)
}

func TestE2ETestFailure(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"test", "--select", "fct_orders"}
	project.FakeDbt(dbttest.Response{Args: want, ExitCode: 1})
	out, code := runEzdbt(t, project, "1\ny\n", "test", "fct")
	ezdbtCheck(t, out, code, 1, "Some tests failed or errored", "ezdbt retry")
	project.WantDbtCalls(want)
}

func TestE2ETestPickerGraphOperators(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"test", "--select", "fct_orders+", "--exclude", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "1+ ^2\ny\n", "test")
	ezdbtCheck(t, out, code, 0, "dbt test --select fct_orders+ --exclude stg_orders")
	project.WantDbtCalls(want)
}
