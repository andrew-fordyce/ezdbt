package commands

import (
	"strings"
	"testing"

	"ezdbt/internal/dbttest"
)

// prodState writes a source environment's manifest.json in which fct_orders is a table and
// stg_orders isn't present.
func prodState(project *dbttest.Project) {
	project.WriteFile("prod_state/manifest.json", `{"nodes": {
		"model.test_project.fct_orders": {"resource_type": "model", "name": "fct_orders", "package_name": "test_project", "config": {"materialized": "table"}}
	}}`)
}

func TestE2EClonePickerGraphOperators(t *testing.T) {
	project := newE2EProject(t)
	prodState(project)
	want := []string{"clone", "--select", "+fct_orders", "--exclude", "stg_orders", "--state", "prod_state"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "+1 ^2\ny\n", "clone", "--state=prod_state")
	ezdbtCheck(t, out, code, 0, "dbt clone --select +fct_orders --exclude stg_orders --state prod_state")
	if strings.Contains(out, "Not in the state manifest") {
		t.Errorf("+fct_orders is in the state manifest once its operator is set aside, but ezdbt warned:\n%s", out)
	}
	project.WantDbtCalls(want)
}

func TestE2ECloneWarnsAboutModelsMissingFromState(t *testing.T) {
	project := newE2EProject(t)
	prodState(project)
	want := []string{"ls", "--select", "stg_orders+", "--resource-type", "model", "--state", "prod_state"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "2+\nl\n", "clone", "--state=prod_state")
	ezdbtCheck(t, out, code, 0, "Not in the state manifest, so there's nothing to clone them from: stg_orders")
	project.WantDbtCalls(want)
}

func TestE2ECloneSwitchedScopeKeepsInStateColumn(t *testing.T) {
	project := newE2EProject(t)
	prodState(project)
	want := []string{"ls", "--select", "fct_orders", "stg_orders", "--resource-type", "model", "--state", "prod_state"}
	project.FakeDbt(dbttest.Respond(want...))
	out, code := runEzdbt(t, project, "d\n1\nl\n", "clone", "--state=prod_state")
	ezdbtCheck(t, out, code, 0, "Available directories", "In state")
	if strings.Contains(out, "Not in the state manifest") {
		t.Errorf("the missing-model check is for picked models, not directories, but ezdbt warned:\n%s", out)
	}
	project.WantDbtCalls(want)
}
