// compile.go - `ezdbt compile`: choose dbt models and compile them, which renders their Jinja and
// resolves ref() / source() into plain SQL under target/compiled, without running anything in the
// warehouse. Handy for checking a change, or copying the SQL into a query editor.
//
//	ezdbt compile                   pick from every model
//	ezdbt compile stg_orders        compile that model straight away
//	ezdbt compile orders            pick from models whose name or path contains "orders"
//	ezdbt compile stg_orders -d     compile it and everything downstream of it (-d=2: two generations)
//	ezdbt compile --dir -u          pick directories, plus everything upstream of them
//	ezdbt compile --state           pick from dbt's state: / result: selectors, e.g. state:modified (--state=DIR: compare with DIR)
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

// compileRequest is one `dbt compile`: what was chosen and the options that go with it.
type compileRequest struct {
	selectors []string // model names, path:dir with --dir, or state: selectors with --state
	up, down  dbt.Depth
	exclude   string
	target    string
	state     string // the --state folder
}

// args is the dbt compile command line.
func (r compileRequest) args() []string {
	args := []string{"compile", "--select", dbt.WithLineage(r.selectors, r.up, r.down)}
	if r.state != "" {
		args = append(args, "--state", r.state)
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the models that would compile.
func (r compileRequest) listArgs() []string {
	args := []string{"ls", "--select", dbt.WithLineage(r.selectors, r.up, r.down), "--resource-type", "model"}
	if r.state != "" {
		args = append(args, "--state", r.state)
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// RunCompile is `ezdbt compile [model | text-filter] [options]`. Returns the exit code.
func RunCompile(args []string) int {
	fs, o := flagsFor("compile", "[model | text-filter]")
	var req compileRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	var state dbt.StateFlag
	fs.Var(&state, "state", "pick dbt's state: and result: selectors instead of models (--state=DIR to compare with DIR, not target/)")
	fs.Var(&req.up, "u", "also compile upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "also compile downstream children (-d=N for N generations)")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "Compiling turns each model's Jinja into the plain SQL dbt would run, without running it. It's a\n"+
		"quick check that refs and macros resolve, and the SQL lands in target/compiled to copy and inspect.")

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
		if req.state, results, ok = chooseState(projectDir, "compile", state); !ok {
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

	// an exact name compiles straight away; any other text narrows the list to pick from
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
		line, got := ui.Prompt("Select " + list.plural + " to compile by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := ui.ResolveSelection(ui.ExpandAllSelection(line, len(list.items)), len(list.items))
		if reason != "" {
			ui.Say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			ui.Say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			req.selectors = append(req.selectors, list.items[id-1].Selector)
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
	question := "Input 'y' to compile, 'l' to list the models first (dbt ls), or 'q' to quit"
	if moving {
		question = "Input 'y' to compile, or 'q' to quit"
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
		ui.Say("Red", "dbt compile reported errors (see above). Nothing was run in the warehouse.")
		fmt.Println("Fix the Jinja, ref() or source() it points to, then compile again.")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Compiled. Nothing was run in the warehouse.")
	fmt.Println("The compiled SQL is under: " + filepath.Join(projectDir, "target", "compiled"))
	return 0
}
