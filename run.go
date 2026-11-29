// run.go - `ezdbt run`: choose dbt models and run them, which builds each one in the warehouse as
// a view, table or incremental update (whatever its materialization says).
//
//	ezdbt run                     pick from every model
//	ezdbt run stg_orders          run that model straight away
//	ezdbt run orders              pick from models whose name or path contains "orders"
//	ezdbt run stg_orders -d       run it and everything downstream of it (-d=2: two generations)
//	ezdbt run --dir -u            pick directories, plus everything upstream of them
//	ezdbt run --full-refresh      rebuild incremental models from scratch
//	ezdbt run --state             pick from dbt's state: / result: selectors, e.g. state:modified (--state target)
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// runRequest is one `dbt run`: what was chosen and the options that go with it.
type runRequest struct {
	selectors   []string // model names, path:dir with --dir, or state: selectors with --state
	up, down    depth
	exclude     string
	target      string
	state       string // the --state folder
	fullRefresh bool
}

// args is the dbt run command line.
func (r runRequest) args() []string {
	args := []string{"run", "--select", withLineage(r.selectors, r.up, r.down)}
	if r.state != "" {
		args = append(args, "--state", r.state)
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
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
	args := []string{"ls", "--select", withLineage(r.selectors, r.up, r.down), "--resource-type", "model"}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// runRun is `ezdbt run [model | text-filter] [options]`. Returns the exit code.
func runRun(args []string) int {
	fs, o := flagsFor("run", "[model | text-filter]")
	var req runRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	state := fs.Bool("state", false, "pick dbt's state: and result: selectors instead of models, read from target/")
	fs.Var(&req.up, "u", "also run upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "also run downstream children (-d=N for N generations)")
	fs.BoolVar(&req.fullRefresh, "full-refresh", false, "rebuild incremental models from scratch")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "Running a model builds it in the warehouse (as a view, table or incremental update). It does\n"+
		"not run tests: use ezdbt test afterwards, or ezdbt build to do both in one go.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	var list modelList
	if *state {
		if *dirs {
			fail("Error: --dir and --state can't be used together. Aborting.")
		}
		var results bool
		if req.state, results, err = stateDir(projectDir); err != nil {
			fail("Error: --state needs the manifest.json written by an earlier dbt command. Aborting.",
				err.Error()+". Run dbt once (e.g. ezdbt compile) before making your changes.")
		}
		say("DarkGray", "Comparing with "+filepath.Join(req.state, "manifest.json")+", written by the last dbt command.")
		if !results {
			say("DarkGray", "No run_results.json there yet, so the result: selectors aren't listed.")
		}
		list = stateList(results)
	} else {
		files, err := findDbtFiles(projectDir)
		if err != nil {
			fail("Error: could not read dbt models. Aborting.", err.Error())
		}
		if len(files) == 0 {
			fail("Error: no .sql or .py model files found in the project. Aborting.")
		}
		list = listModels(files, *dirs)
	}

	// an exact name runs straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := exactItem(list.items, pos[0]); found {
			req.selectors = []string{it.selector}
		} else if list.items = filterItems(list.items, pos[0]); len(list.items) == 0 {
			fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		if len(list.items) > 100 {
			say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
		}
		table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := prompt("Select " + list.plural + " to run by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := resolveSelection(expandAllSelection(line, len(list.items)), len(list.items))
		if reason != "" {
			say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			req.selectors = append(req.selectors, list.items[id-1].selector)
		}
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	question := "Input 'y' to run, 'l' to list the models first (dbt ls), or 'q' to quit"
	if req.state != "" {
		question = "Input 'y' to run, or 'q' to quit"
	}
	line, got := prompt(question)
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			say("DarkGray", "Quit.")
			return 0
		}
	case "l":
		if req.state != "" {
			say("Red", "Error: 'l' isn't available with --state: dbt ls would overwrite the manifest being compared with. Aborting.")
			return 1
		}
		fmt.Println()
		return exitCode(runDbt(req.listArgs()...))
	case "q":
		say("DarkGray", "Quit.")
		return 0
	default:
		say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !runDbt(req.args()...) {
		fmt.Println()
		say("Red", "dbt run reported errors (see above). Models downstream of a failure were skipped.")
		fmt.Print("Once you've fixed them, rerun only what failed or was skipped with: ")
		say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	say("Green", "Run complete.")
	if req.state != "" {
		// the run has just rewritten the manifest, so the same state: selectors would now pick nothing
		return 0
	}
	fmt.Print("Models aren't tested by a run. To test them: ")
	say("Magenta", displayCommand([]string{"test", "--select", withLineage(req.selectors, req.up, req.down)}))
	return 0
}
