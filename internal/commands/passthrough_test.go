package commands

import (
	"reflect"
	"testing"
)

func TestPassthroughArgsKnownCommand(t *testing.T) {
	t.Setenv("NONSENSE_NO_TIPS", "")
	dbtArgs, noTip := passthroughArgs("deps", nil)
	if want := []string{"deps"}; !reflect.DeepEqual(dbtArgs, want) {
		t.Errorf("dbtArgs = %q, want %q", dbtArgs, want)
	}
	if noTip {
		t.Error("noTip = true, want false")
	}
}

func TestPassthroughArgsPassesExtraArgsThrough(t *testing.T) {
	dbtArgs, _ := passthroughArgs("deps", []string{"--add-package", "dbt-labs/dbt_utils@1.1.1"})
	want := []string{"deps", "--add-package", "dbt-labs/dbt_utils@1.1.1"}
	if !reflect.DeepEqual(dbtArgs, want) {
		t.Errorf("dbtArgs = %q, want %q", dbtArgs, want)
	}
}

func TestPassthroughArgsFiltersNoTip(t *testing.T) {
	t.Setenv("NONSENSE_NO_TIPS", "")
	dbtArgs, noTip := passthroughArgs("parse", []string{"--no-tip", "--no-partial-parse"})
	if want := []string{"parse", "--no-partial-parse"}; !reflect.DeepEqual(dbtArgs, want) {
		t.Errorf("dbtArgs = %q, want %q", dbtArgs, want)
	}
	if !noTip {
		t.Error("noTip = false, want true (--no-tip was passed)")
	}
}

func TestPassthroughArgsVersionMapsToFlag(t *testing.T) {
	dbtArgs, _ := passthroughArgs("version", nil)
	if want := []string{"--version"}; !reflect.DeepEqual(dbtArgs, want) {
		t.Errorf("dbtArgs = %q, want %q", dbtArgs, want)
	}
}

func TestPassthroughArgsUnknownCommandUsesItsOwnName(t *testing.T) {
	dbtArgs, _ := passthroughArgs("frobnicate", []string{"--select", "x"})
	want := []string{"frobnicate", "--select", "x"}
	if !reflect.DeepEqual(dbtArgs, want) {
		t.Errorf("dbtArgs = %q, want %q", dbtArgs, want)
	}
}

func TestPassthroughsHaveTipsAndArgs(t *testing.T) {
	for name, spec := range passthroughs {
		if len(spec.dbtArgs) == 0 {
			t.Errorf("%s: dbtArgs is empty", name)
		}
		if spec.tip == "" {
			t.Errorf("%s: tip is empty", name)
		}
	}
}

func TestRunRpcExplainsAndFails(t *testing.T) {
	if code := RunRpc(nil); code != 1 {
		t.Errorf("RunRpc code = %d, want 1", code)
	}
}
