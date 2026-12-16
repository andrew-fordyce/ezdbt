// run.go - `ezdbt run`: choose dbt models and run them, which builds each one in the warehouse as
// a view, table or incremental update (whatever its materialization says).
//
//	ezdbt run                     pick from every model
//	ezdbt run stg_orders          run that model straight away
//	ezdbt run orders              pick from models whose name or path contains "orders"
//	ezdbt run stg_orders -d       run it and everything downstream of it (-d=2: two generations)
//	ezdbt run --dir -u            pick directories, plus everything upstream of them
//	ezdbt run --full-refresh      rebuild incremental models from scratch
//	ezdbt run --state             pick from dbt's state: / result: selectors, e.g. state:modified (--state=DIR: compare with DIR)
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// runRequest is one `dbt run`: what was chosen and the options that go with it.
type runRequest struct {
	selectors   []string // model names, path:dir with --dir, or state: selectors with --state
	excludes    []string // dbt selectors to exclude (from ^ID or --exclude)
	up, down    dbt.Depth
	target      string
	state       string // the --state folder
	fullRefresh bool
}

func appendSelectionFlags(args, selectors, excludes []string, up, down dbt.Depth) []string {
	if len(selectors) > 0 {
		args = append(args, "--select")
		for _, sel := range selectors {
			args = append(args, dbt.WithLineage([]string{sel}, up, down))
		}
	}
	if len(excludes) > 0 {
		args = append(args, "--exclude")
		args = append(args, excludes...)
	}
	return args
}

// args is the dbt run command line.
func (r runRequest) args() []string {
	args := appendSelectionFlags([]string{"run"}, r.selectors, r.excludes, r.up, r.down)
	if r.state != "" {
		args = append(args, "--state", r.state)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	if r.fullRefresh {
		args = append(args, "--full-refresh")
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the models that would run.
func (r runRequest) listArgs() []string {
	args := appendSelectionFlags([]string{"ls"}, r.selectors, r.excludes, r.up, r.down)
	args = append(args, "--resource-type", "model")
	if r.state != "" {
		args = append(args, "--state", r.state)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// RunRun is `ezdbt run [model | text-filter] [options]`. Returns the exit code.
func RunRun(args []string) int {
	fs, o := flagsFor("run", "[model | text-filter]")
	var req runRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	var state dbt.StateFlag
	fs.Var(&state, "state", "pick dbt's state: and result: selectors instead of models (--state=DIR to compare with DIR, not target/)")
	fs.Var(&req.up, "u", "also run upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "also run downstream children (-d=N for N generations)")
	fs.BoolVar(&req.fullRefresh, "full-refresh", false, "rebuild incremental models from scratch")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	var cliExclude string
	fs.StringVar(&cliExclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	if cliExclude != "" {
		req.excludes = append(req.excludes, cliExclude)
	}
	preflight()
	showTip(*o, "Running a model builds it in the warehouse (as a view, table or incremental update). It does\n"+
		"not run tests: use ezdbt test afterwards, or ezdbt build to do both in one go.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	var list modelList
	if state.Enabled {
		if *dirs {
			ui.Fail("Error: --dir and --state can't be used together. Aborting.")
		}
		var results, ok bool
		if req.state, results, ok = chooseState(projectDir, "run", state); !ok {
			return 0
		}
		ui.Say("DarkGray", "Comparing with "+filepath.Join(req.state, "manifest.json")+".")
		if !results {
			ui.Say("DarkGray", "No run_results.json there yet, so the result: selectors aren't listed.")
		}
		list = stateList(results)
	} else {
		files, err := dbt.FindFiles(projectDir)
		if err != nil {
			ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
		}
		if len(files) == 0 {
			ui.Fail("Error: no .sql or .py model files found in the project. Aborting.")
		}
		list = listModels(files, *dirs)
	}

	// an exact name runs straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := dbt.ExactItem(list.items, pos[0]); found {
			req.selectors = []string{it.Selector}
		} else if list.items = dbt.FilterItems(list.items, pos[0]); len(list.items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		if len(list.items) > 100 {
			ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
		}
		ui.Table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := ui.Prompt("Select " + list.plural + " to run by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
		selected, excluded, reason := ui.ResolveSelectionNew(ui.ExpandAllSelection(line, len(list.items)), len(list.items))
		if reason != "" {
			ui.Say("Red", "Error: "+reason)
			return 1
		}
		if len(selected) == 0 {
			ui.Say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, sel := range selected {
			model := list.items[sel.Id-1].Selector
			req.selectors = append(req.selectors, sel.Prefix+model+sel.Suffix)
		}
		for _, exc := range excluded {
			model := list.items[exc.Id-1].Selector
			req.excludes = append(req.excludes, exc.Prefix+model+exc.Suffix)
		}
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	moving := dbt.MovingState(projectDir, req.state)
	question := "Input 'y' to run, 'l' to list the models first (dbt ls), or 'q' to quit"
	if moving {
		question = "Input 'y' to run, or 'q' to quit"
	}
	line, got := ui.Prompt(question)
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case "l":
		if moving {
			ui.Say("Red", "Error: 'l' isn't available when comparing with target: dbt ls would overwrite the manifest being compared with. Aborting.")
			return 1
		}
		fmt.Println()
		return exitCode(dbt.RunDbt(req.listArgs()...))
	case "q":
		ui.Say("DarkGray", "Quit.")
		return 0
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !dbt.RunDbt(req.args()...) {
		fmt.Println()
		ui.Say("Red", "dbt run reported errors (see above). Models downstream of a failure were skipped.")
		fmt.Print("Once you've fixed them, rerun only what failed or was skipped with: ")
		ui.Say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Run complete.")
	if req.state != "" {
		// the run has just rewritten the manifest, so the same state: selectors would now pick nothing
		return 0
	}
	fmt.Print("Models aren't tested by a run. To test them: ")
	ui.Say("Magenta", ui.DisplayCommand([]string{"test", "--select", dbt.WithLineage(req.selectors, req.up, req.down)}))
	return 0
}
