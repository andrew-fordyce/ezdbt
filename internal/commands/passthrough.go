// passthrough.go - thin wrappers for the dbt commands that have nothing to pick and nothing
// destructive enough to confirm first: project detection and a one-line tip, then straight to
// dbt, with all other arguments passed through untouched (no flag parsing of our own, so new dbt
// flags keep working without ezdbt changes). Anything not listed below is passed through too, so
// a dbt command ezdbt hasn't caught up with still works via `ezdbt <command>`.
package commands

import (
	"fmt"
	"os"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// Version is ezdbt's own version, shown by `ezdbt version`; main sets it at startup.
var Version = "dev"

// passthroughSpec describes one dbt command run as-is.
type passthroughSpec struct {
	dbtArgs     []string // the dbt command line start, e.g. ["deps"]
	tip         string   // shown before running, unless --no-tip
	v2Only      bool     // stop on dbt v1 (requireDbtV2)
	needProject bool     // false for commands that aren't about a project (login, version, ...)
}

var passthroughs = map[string]passthroughSpec{
	"deps": {
		dbtArgs:     []string{"deps"},
		tip:         "dbt deps installs the packages listed in packages.yml / dependencies.yml into dbt_packages. Nothing to pick: this just runs it from the project root.",
		needProject: true,
	},
	"parse": {
		dbtArgs:     []string{"parse"},
		tip:         "dbt parse builds the manifest without running anything, mostly to check the project parses or to warm dbt's partial-parse cache.",
		needProject: true,
	},
	"check": {
		dbtArgs:     []string{"check"},
		tip:         "dbt check (v2) runs the checks defined under docs.build.checks in your project and reports pass/fail; an unknown check name fails the command.",
		v2Only:      true,
		needProject: true,
	},
	"source": {
		dbtArgs:     []string{"source"},
		tip:         "dbt source works with your project's sources; its main subcommand, source freshness, has a picker in ezdbt freshness. Anything else here runs from the project root.",
		needProject: true,
	},
	"init": {
		dbtArgs: []string{"init"},
		tip:     "dbt init scaffolds a new dbt project (or a profile for an existing one) and asks its own questions, so this runs from the current folder rather than looking for an existing project.",
	},
	"system": {
		dbtArgs: []string{"system"},
		tip:     "dbt system (v2) manages the dbt v2 CLI binary itself: update, uninstall, or install ADBC adapter drivers. Only for CDN installs of v2, and not about this project, so it runs from the current folder.",
		v2Only:  true,
	},
	"environment": {
		dbtArgs: []string{"environment"},
		tip:     "dbt environment (dbt platform CLI, or 'dbt env') shows your local and dbt platform configuration: account, project, environment. Not project-specific, so it runs from the current folder.",
	},
	"invocation": {
		dbtArgs: []string{"invocation"},
		tip:     "dbt invocation (dbt platform CLI) lists currently active dbt invocations, e.g. to debug a hanging run or a 'Session occupied' error. Not project-specific, so it runs from the current folder.",
	},
	"login": {
		dbtArgs: []string{"login"},
		tip:     "dbt login opens a browser to sign in to dbt platform (needed for dbt State and the VS Code extension's Catalog tab). Not project-specific, so it runs from the current folder.",
	},
	"version": {
		dbtArgs: []string{"--version"},
		tip:     "Shows ezdbt's version, then dbt's (and its adapters, for v1). Not project-specific, so it runs from the current folder.",
	},
}

// PassthroughRunner builds a command.run function for a dbt command with nothing to pick.
func PassthroughRunner(name string) func([]string) int {
	return func(args []string) int { return RunPassthrough(name, args) }
}

// passthroughArgs splits a passthrough command's raw arguments into the dbt command line to run
// and whether --no-tip was among them (it isn't a dbt flag, so it's filtered out here).
func passthroughArgs(name string, args []string) (dbtArgs []string, noTip bool) {
	spec, known := passthroughs[name]
	if !known {
		spec = passthroughSpec{dbtArgs: []string{name}}
	}
	noTip = os.Getenv("NONSENSE_NO_TIPS") != ""
	dbtArgs = append([]string{}, spec.dbtArgs...)
	for _, a := range args {
		if a == "--no-tip" {
			noTip = true
			continue
		}
		dbtArgs = append(dbtArgs, a)
	}
	return dbtArgs, noTip
}

// RunPassthrough is any dbt command with nothing to pick: preflight, tip, project detection
// (unless the command isn't project-specific), then straight to dbt with args passed through as-is.
// Unlisted commands run the same way, with no tip and no project detection, so new dbt commands
// still work through ezdbt.
func RunPassthrough(name string, args []string) int {
	spec, known := passthroughs[name]
	if !known {
		spec = passthroughSpec{dbtArgs: []string{name}}
	}
	dbtArgs, noTip := passthroughArgs(name, args)

	preflight()
	if spec.tip != "" && !noTip {
		ui.Say("Blue", spec.tip)
	}
	if spec.v2Only {
		requireDbtV2(name)
	}

	var inProjectRoot bool
	if spec.needProject {
		projectDir, projectSource, err := dbt.ProjectDir()
		if err != nil {
			ui.Fail("Error: could not find a dbt project. Aborting.",
				"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
		}
		dbt.WorkDir = projectDir
		ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
		cwd, _ := os.Getwd()
		inProjectRoot = dbt.SamePath(cwd, projectDir)
	} else {
		dbt.WorkDir = ""
		inProjectRoot = true
	}

	fmt.Println()
	if name == "version" {
		ui.Say("Gray", "ezdbt "+Version)
	}
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(dbtArgs))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+dbt.WorkDir+")")
	}
	fmt.Println()

	if !dbt.RunDbt(dbtArgs...) {
		return 1
	}
	return 0
}

// // RunRpc explains that dbt rpc is retired, rather than passing it through.
func RunRpc(args []string) int {
	fmt.Println()
	ui.Say("Yellow", "dbt rpc was the old long-running RPC server for compiling and running queries; it was")
	ui.Say("Yellow", "retired well before v2 and isn't passed through by ezdbt.")
	fmt.Println("Use dbt's regular commands instead, or dbt platform's API for programmatic access.")
	fmt.Println()
	return 1
}
