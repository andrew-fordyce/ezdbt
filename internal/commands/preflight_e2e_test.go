package commands

import (
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2ERunHelp(t *testing.T) {
	project := newE2EProject(t)
	out, code := runEzdbt(t, project, "", "run", "--help")
	ezdbtCheck(t, out, code, 0, "usage: ezdbt run", "--no-tip", "--full-refresh")
}

func TestE2ENoProject(t *testing.T) {
	project := newE2EProject(t)
	out, code := runEzdbtIn(t, t.TempDir(), project.Env, "", "run")
	ezdbtCheck(t, out, code, 1, "Error: could not find a dbt project. Aborting.")
}

func TestE2EDbtMissing(t *testing.T) {
	project := newE2EProject(t)
	env := append(project.Env, "PATH="+t.TempDir())
	out, code := runEzdbtIn(t, project.Root, env, "", "run")
	ezdbtCheck(t, out, code, 1, "Error: 'dbt' command not found in this session PATH. Aborting.")
	project.WantDbtCalls()
}

func TestE2EProjectFromEnvironment(t *testing.T) {
	project := newE2EProject(t)
	want := []string{"run", "--select", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	env := append(project.Env, "DBT_PROJECT_DIR="+project.Root)
	out, code := runEzdbtIn(t, t.TempDir(), env, "y\n", "run", "stg_orders")
	ezdbtCheck(t, out, code, 0, "(DBT_PROJECT_DIR environment variable)", "(from "+project.Root+")")
	project.WantDbtCalls(want)
}

func TestE2EProjectFromInvalidEnvironment(t *testing.T) {
	project := newE2EProject(t)
	env := append(project.Env, "DBT_PROJECT_DIR="+t.TempDir())
	out, code := runEzdbtIn(t, project.Root, env, "", "run", "stg_orders")
	ezdbtCheck(t, out, code, 1, "Error: could not find a dbt project. Aborting.")
	project.WantDbtCalls()
}

func TestE2ENoModels(t *testing.T) {
	project := newE2EProject(t)
	project.WriteFile("dbt_project.yml", "name: test_project\nmodel-paths: [\"empty\"]\n")
	out, code := runEzdbt(t, project, "", "run")
	ezdbtCheck(t, out, code, 1, "Error: no .sql or .py model files found in the project. Aborting.")
	project.WantDbtCalls()
}

func TestE2EModelPathsFromProjectFile(t *testing.T) {
	project := newE2EProject(t)
	project.WriteFile("dbt_project.yml", "name: test_project\nmodel-paths:\n  - models\n  - \"extra\"  # more\n")
	project.WriteFile("extra/int_orders.py", "def model(dbt, session):\n    return None\n")
	out, code := runEzdbt(t, project, "q\n", "run")
	ezdbtCheck(t, out, code, 0, "fct_orders", "stg_orders", "int_orders", "extra")
	project.WantDbtCalls()
}
