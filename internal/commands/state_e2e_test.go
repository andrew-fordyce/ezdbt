package commands

import (
	"path/filepath"
	"testing"

	"ezdbt/internal/dbttest"
)

func TestE2EStateComparesWithTarget(t *testing.T) {
	project := newE2EProject(t)
	project.StateArtifacts("target", true)
	want := []string{"run", "--select", "state:modified+", "--state", "target"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "y\n1\ny\n", "run", "--state", "-d")
	ezdbtCheck(t, out, code, 0,
		"'y' to compare with target",
		"Available state selectors",
		"result:error",
		"Input 'y' to run, or 'q' to quit",
		"Run complete.")
	project.WantDbtCalls(want)
}

func TestE2EStateTargetRefusesListPreview(t *testing.T) {
	project := newE2EProject(t)
	project.StateArtifacts("target", false)
	out, code := runEzdbt(t, project, "y\nl\n", "run", "state:modified", "--state")
	ezdbtCheck(t, out, code, 1, "'l' isn't available when comparing with target")
	project.WantDbtCalls()
}

func TestE2EStateSavesBaseline(t *testing.T) {
	project := newE2EProject(t)
	project.StateArtifacts("target", true)
	baseline := filepath.Join("target", "baseline")
	want := []string{"run", "--select", "state:modified", "--state", baseline}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "s\ny\n", "run", "state:modified", "--state")
	ezdbtCheck(t, out, code, 0,
		"Saved target's manifest.json and run_results.json",
		"ezdbt run --state=target/baseline",
		"'l' to list the models first",
		"Run complete.")
	project.WantDbtCalls(want)
	for _, name := range []string{"manifest.json", "run_results.json"} {
		if !project.Exists("target/baseline/" + name) {
			t.Errorf("baseline is missing %s", name)
		}
	}
}

func TestE2EStateUsesExistingBaseline(t *testing.T) {
	project := newE2EProject(t)
	project.StateArtifacts("target/baseline", false)
	baseline := filepath.Join("target", "baseline")
	want := []string{"build", "--select", "state:new", "--state", baseline}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "b\ny\n", "build", "state:new", "--state")
	ezdbtCheck(t, out, code, 0, "'b' to compare with the baseline (saved ", "Build complete")
	project.WantDbtCalls(want)
}

func TestE2EStateDirectoryWithoutResultsHidesResultSelectors(t *testing.T) {
	project := newE2EProject(t)
	project.StateArtifacts("prod_state", false)
	out, code := runEzdbt(t, project, "", "run", "result:error", "--state=prod_state")
	ezdbtCheck(t, out, code, 1,
		"No run_results.json there yet",
		"Error: no state selector matches 'result:error'. Aborting.")
	project.WantDbtCalls()
}

func TestE2EStateErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		input string
		want  string
	}{
		{"missing folder", []string{"run", "--state=missing"}, "", "Error: --state=missing has no manifest.json in it. Aborting."},
		{"no artifacts yet", []string{"run", "--state"}, "", "Error: --state needs the manifest.json written by an earlier dbt command."},
		{"invalid choice", []string{"run", "--state"}, "x\n", "Error: Invalid input. Aborting."},
		{"baseline choice without baseline", []string{"run", "--state"}, "b\n", "Error: Invalid input. Aborting."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			project := newE2EProject(t)
			if test.input != "" {
				project.StateArtifacts("target", false)
			}
			out, code := runEzdbt(t, project, test.input, test.args...)
			ezdbtCheck(t, out, code, 1, test.want)
			project.WantDbtCalls()
		})
	}
}
