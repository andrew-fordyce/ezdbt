package commands

import (
	"fmt"
	"os/exec"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// preflight checks dbt is installed and returns true if everything is OK.
func preflight() bool {
	if _, err := exec.LookPath("dbt"); err != nil {
		ui.Fail("Error: 'dbt' command not found in this session PATH. Aborting.",
			"Install dbt (via your project's virtual environment or globally) and try again.")
	}
	return true
}

// requireDbtV2 stops a v2-only command (format, lint) before it runs if dbt is v1. If the version
// can't be told (e.g. the dbt platform CLI), it warns and carries on, leaving dbt to decide.
func requireDbtV2(command string) {
	requireV2(dbt.MajorVersion(), command)
}

// requireV2 is requireDbtV2 for a major version already read with dbt.MajorVersion.
func requireV2(major int, command string) {
	switch {
	case major >= 2:
	case major == 1:
		ui.Fail(fmt.Sprintf("Error: dbt %s needs dbt v2, and this is dbt v1. Aborting.", command),
			"Check your version with: dbt --version. To upgrade, see docs.getdbt.com/docs/dbt-versions/dbt-upgrade/upgrading-to-v2")
	default:
		ui.Say("Yellow", fmt.Sprintf("Couldn't tell the dbt version from dbt --version; dbt %s needs v2, so it may fail.", command))
	}
}
