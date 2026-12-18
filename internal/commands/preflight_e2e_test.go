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
	ezdbtCheck(t, out, code, 1, "Error: could not find a dbt project. Aborting.",
		"Looked in: DBT_PROJECT_DIR, here and every parent folder, and up to 5 folder levels below here.")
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

// writeNestedProject writes a dbt project with one model in dir, a folder inside project.
func writeNestedProject(project *dbttest.Project, dir, model string) {
	project.WriteFile(dir+"/dbt_project.yml", "name: test_project\nmodel-paths: [\"models\"]\n")
	project.WriteFile(dir+"/models/"+model+".sql", "select 1\n")
}

func TestE2EProjectFoundBelow(t *testing.T) {
	project := dbttest.NewDir(t)
	writeNestedProject(project, "dbt", "stg_orders")
	writeNestedProject(project, "dbt/target/copy", "ignored") // a deeper project is never preferred
	want := []string{"run", "--select", "stg_orders"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "1\ny\n", "run", "stg*ord")
	ezdbtCheck(t, out, code, 0, "Using dbt project: "+project.Path("dbt")+" (found below the current directory)",
		"(from "+project.Path("dbt")+")")
	project.WantDbtCallsIn(project.Path("dbt"), want)
}

func TestE2EProjectPickedFromSeveral(t *testing.T) {
	project := dbttest.NewDir(t)
	writeNestedProject(project, "one", "model_one")
	writeNestedProject(project, "two", "model_two")
	writeNestedProject(project, "dbt_packages/pkg", "package_model") // a package, not a project
	want := []string{"run", "--select", "model_two"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "2\ny\n", "run", "model_two")
	ezdbtCheck(t, out, code, 0, "Found 2 dbt projects at the same depth below", "1   one", "2   two",
		"(picked from those below the current directory)")
	project.WantDbtCallsIn(project.Path("two"), want)
}

func TestE2EProjectPickerQuitAndBadID(t *testing.T) {
	for _, tt := range []struct {
		input    string
		wantCode int
		want     string
	}{
		{"q\n", 0, "Quit."},
		{"3\n", 1, "Error: '3' is not a project ID (1-2). Aborting."},
	} {
		project := dbttest.NewDir(t)
		writeNestedProject(project, "one", "model_one")
		writeNestedProject(project, "two", "model_two")
		project.FakeDbt()
		out, code := runEzdbt(t, project, tt.input, "run")
		ezdbtCheck(t, out, code, tt.wantCode, tt.want)
		project.WantDbtCalls()
	}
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
