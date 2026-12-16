package commands

import (
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2ERunExactModel(t *testing.T) {
	project := newE2EProject(t)
	project.FakeDbt(dbttest.Response{
		Args:   []string{"run", "--select", "stg_orders"},
		Stdout: "fake dbt run complete\n",
	})
	out, code := runEzdbt(t, project, "y\n", "run", "stg_orders")
	ezdbtCheck(t, out, code, 0,
		"Command to execute:",
		"dbt run --select stg_orders",
		"fake dbt run complete",
		"Run complete.")
	project.WantDbtCalls([]string{"run", "--select", "stg_orders"})
}

func TestE2ERunFilteredPicker(t *testing.T) {
	project := newE2EProject(t)
	project.FakeDbt(dbttest.Response{
		Args: []string{"run", "--select", "stg_orders"},
	})
	out, code := runEzdbt(t, project, "1\ny\n", "run", "stg")
	ezdbtCheck(t, out, code, 0,
		"Available models",
		"Select models to run by ID",
		"Run complete.")
	project.WantDbtCalls([]string{"run", "--select", "stg_orders"})
}

func TestE2ERunQuit(t *testing.T) {
	project := newE2EProject(t)
	out, code := runEzdbt(t, project, "q\n", "run")
	ezdbtCheck(t, out, code, 0, "Available models", "Quit.")
	project.WantDbtCalls()
}

func TestE2ERunDbtFailure(t *testing.T) {
	project := newE2EProject(t)
	project.FakeDbt(dbttest.Response{
		Args:     []string{"run", "--select", "stg_orders"},
		Stderr:   "database unavailable\n",
		ExitCode: 1,
	})
	out, code := runEzdbt(t, project, "y\n", "run", "stg_orders")
	ezdbtCheck(t, out, code, 1,
		"database unavailable",
		"dbt run reported errors",
		"ezdbt retry")
}

func TestE2ERunFromProjectSubdirectory(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"run", "--select", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbtIn(t, project.Path("models"), project.Env, "y\n", "run", "stg_orders")
	ezdbtCheck(t, out, code, 0, "(from "+project.Root+")", "Run complete.")
	project.WantDbtCalls(want) // and from the project folder, not models
}

func TestE2ERunFlagsBuildTheCommand(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"run", "--select", "stg_orders+2", "--exclude", "tag:slow", "--target", "prod", "--full-refresh"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "y\n",
		"run", "stg_orders", "-d=2", "--exclude", "tag:slow", "--target", "prod", "--full-refresh")
	ezdbtCheck(t, out, code, 0,
		"dbt run --select stg_orders+2 --exclude tag:slow --target prod --full-refresh",
		"Run complete.",
		"dbt test --select stg_orders+2")
	project.WantDbtCalls(want)
}

func TestE2ERunPickerGraphOperatorsAndExclusions(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"run", "--select", "+fct_orders", "--exclude", "tag:slow", "stg_orders+"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "+1 ^2+\ny\n", "run", "--exclude", "tag:slow")
	ezdbtCheck(t, out, code, 0, "dbt run --select +fct_orders --exclude tag:slow stg_orders+")
	project.WantDbtCalls(want)
}

func TestE2ERunPickAll(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"run", "--select", "fct_orders", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "a\ny\n", "run")
	ezdbtCheck(t, out, code, 0, "1   fct_orders", "2   stg_orders", "Run complete.")
	project.WantDbtCalls(want)
}

func TestE2ERunDirectories(t *testing.T) {
	project := newE2EProject(t)
	project.WriteFile("models/staging/stg_customers.sql", "select 1\n")
	want := []string{"run", "--select", "path:models/staging"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "2\ny\n", "run", "--dir")
	ezdbtCheck(t, out, code, 0, "Available directories", "models/staging", "Run complete.")
	project.WantDbtCalls(want)
}

func TestE2ERunListPreview(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"ls", "--select", "stg_orders", "--exclude", "tag:slow", "--resource-type", "model"}
	project.FakeDbt(dbttest.Response{Args: want, Stdout: "test_project.stg_orders\n"})
	out, code := runEzdbt(t, project, "l\n", "run", "stg_orders", "--exclude", "tag:slow")
	ezdbtCheck(t, out, code, 0, "'l' to list the models first", "test_project.stg_orders")
	project.WantDbtCalls(want)
}

func TestE2ERunRejectsBadInput(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		input    string
		wantCode int
		want     string
	}{
		{"unknown filter", []string{"run", "nope"}, "", 1, "Error: no model matches 'nope'. Aborting."},
		{"out of range ID", []string{"run"}, "9\n", 1, "Error: ID(s) 9 are out of range (1-2)."},
		{"invalid ID", []string{"run"}, "one\n", 1, "Error: 'one' is not a valid ID or range."},
		{"everything excluded", []string{"run"}, "1 ^1\n", 0, "Nothing selected."},
		{"invalid confirmation", []string{"run", "stg_orders"}, "maybe\n", 1, "Error: Invalid input. Aborting."},
		{"input ends at confirmation", []string{"run", "stg_orders"}, "", 0, "Quit."},
		{"zero generations", []string{"run", "stg_orders", "-d=0"}, "", 2, "expected a positive number of generations"},
		{"two positionals", []string{"run", "stg_orders", "fct_orders"}, "", 2, `unexpected argument "fct_orders"`},
		{"dir with state", []string{"run", "--dir", "--state=target"}, "", 1, "Error: --dir and --state can't be used together."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			project := newE2EProject(t)
			out, code := runEzdbt(t, project, test.input, test.args...)
			ezdbtCheck(t, out, code, test.wantCode, test.want)
			project.WantDbtCalls()
		})
	}
}
