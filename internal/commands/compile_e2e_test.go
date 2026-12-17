package commands

import (
	"path/filepath"
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2ECompileExactModel(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"compile", "--select", "fct_orders", "--target", "dev"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "y\n", "compile", "fct_orders", "--target", "dev")
	ezdbtCheck(t, out, code, 0,
		"dbt compile --select fct_orders --target dev",
		"Compiled. Nothing was run in the warehouse.",
		filepath.Join(project.Root, "target", "compiled"))
	project.WantDbtCalls(want)
}

func TestE2ECompileListPreview(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"ls", "--select", "fct_orders", "--resource-type", "model"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "l\n", "compile", "fct_orders")
	ezdbtCheck(t, out, code, 0, "'l' to list the models first")
	project.WantDbtCalls(want)
}

func TestE2ECompileFailure(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"compile", "--select", "fct_orders"}
	project.FakeDbt(dbttest.Response{Args: want, Stderr: "ref 'missing' not found\n", ExitCode: 1})
	out, code := runEzdbt(t, project, "y\n", "compile", "fct_orders")
	ezdbtCheck(t, out, code, 1, "ref 'missing' not found", "dbt compile reported errors")
	project.WantDbtCalls(want)
}

func TestE2ECompilePickerGraphOperatorsListPreview(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"ls", "--select", "+fct_orders", "--exclude", "stg_orders", "--resource-type", "model"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "+1 ^2\nl\n", "compile")
	ezdbtCheck(t, out, code, 0, "Select models to compile by ID", "dbt compile --select +fct_orders --exclude stg_orders")
	project.WantDbtCalls(want)
}
