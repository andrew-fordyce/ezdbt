// lint.go - `ezdbt lint`: choose dbt models (or directories of them) and lint their SQL with dbt
// lint (dbt v2), which checks the SQLFluff rules in your .sqlfluff file. Linting changes nothing;
// if it finds violations you're offered 'f' to apply the auto-fixes to the files that failed (dbt
// lint --fix), then they're linted again to show what's left. Needs dbt v2.
//
//	ezdbt lint                      pick models ('a' for every SQL file in the project)
//	ezdbt lint stg_orders           lint that model straight away
//	ezdbt lint orders               pick from models whose name or path contains "orders"
//	ezdbt lint --dir                pick directories
//	ezdbt lint --changed            lint the files changed in your git working tree; no picker
//	ezdbt lint --fix                fix as well as lint (asks first, since it rewrites files)
//
// Also: --rules CP01,RF03 / --exclude-rules X (override .sqlfluff), --config PATH (a different
// .sqlfluff), --jinja-render-mode symbolic|rendered|turbo.
//
// dbt lint runs once per picked path (format.go's picker). It never connects to the warehouse, so
// it runs without asking. Some rules can't be auto-fixed, hence the re-lint after 'f'; review fixes
// with git diff. --format json / github-annotation aren't offered, since they're for CI. Like
// format, it stops on dbt v1, and warns but carries on if the version can't be told.
package commands

import (
	"fmt"
	"os"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// lintRequest is the dbt lint runs for a selection: one per picked path, since dbt lint takes a
// single file.
type lintRequest struct {
	paths        []string // project-relative files or directories; nil = the whole project (or --changed)
	changed      bool
	fix          bool
	rules        string
	excludeRules string
	config       string
	renderMode   string
}

// args is the dbt lint command line for one path ("" = the whole project).
func (r lintRequest) args(path string, fix bool) []string {
	args := []string{"lint"}
	if path != "" {
		args = append(args, path)
	}
	if r.changed {
		args = append(args, "--changed")
	}
	if fix {
		args = append(args, "--fix")
	}
	for _, f := range [][2]string{{"--rules", r.rules}, {"--exclude-rules", r.excludeRules}, {"--config", r.config}, {"--jinja-render-mode", r.renderMode}} {
		if f[1] != "" {
			args = append(args, f[0], f[1])
		}
	}
	return args
}

// targets is what each dbt lint run covers: the picked paths, or the whole project.
func (r lintRequest) targets() []string {
	if r.paths == nil {
		return []string{""}
	}
	return r.paths
}

// RunLint is `ezdbt lint [model | text-filter] [options]`. Returns the exit code.
func RunLint(args []string) int {
	fs, o := flagsFor("lint", "[model | text-filter]")
	var req lintRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	fs.BoolVar(&req.changed, "changed", false, "lint only the files changed in your git working tree (no picker)")
	fs.BoolVar(&req.fix, "fix", false, "apply the auto-fixes as well as linting (asks first, since it rewrites files)")
	fs.StringVar(&req.rules, "rules", "", "comma-separated rule codes to check, overriding .sqlfluff (e.g. CP01,RF03)")
	fs.StringVar(&req.excludeRules, "exclude-rules", "", "comma-separated rule codes to skip, overriding .sqlfluff")
	fs.StringVar(&req.config, "config", "", "path to a .sqlfluff file to use instead of the one found in the project")
	fs.StringVar(&req.renderMode, "jinja-render-mode", "", "how Jinja is rendered before linting: symbolic (dbt's default), rendered or turbo")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	switch req.renderMode {
	case "", "symbolic", "rendered", "turbo":
	default:
		ui.Say("Red", fmt.Sprintf("Error: --jinja-render-mode must be symbolic, rendered or turbo, not '%s'.", req.renderMode))
		return 2
	}
	if req.changed && len(pos) > 0 {
		ui.Say("Red", "Error: --changed lints the files git says have changed, so it doesn't take a model or filter.")
		return 2
	}
	preflight()
	showTip(*o, "dbt lint checks SQL against the SQLFluff rules in your .sqlfluff file (e.g. CP01 for keyword\n"+
		"capitalisation). It needs dbt v2 and never connects to the warehouse. Linting changes nothing;\n"+
		"if it finds problems you can choose 'f' to apply the fixes it knows how to make.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)
	requireDbtV2("lint")

	if !req.changed {
		paths, picked, code := pickPaths(sqlPathList(projectDir, *dirs), pos, "lint")
		if !picked {
			return code
		}
		req.paths = paths
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	showLintCommands(req, req.fix)
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}

	// --fix rewrites files, so it's confirmed first; plain linting only reads them
	if req.fix {
		fmt.Println()
		line, got := ui.Prompt("Input 'y' to lint and fix, or 'q' to quit")
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "", "y":
			if !got {
				ui.Say("DarkGray", "Quit.")
				return 0
			}
		case "q":
			ui.Say("DarkGray", "Quit.")
			return 0
		default:
			ui.Say("Red", "Error: Invalid input. Aborting.")
			return 1
		}
		return fixAndRelint(req)
	}

	failing := lintPaths(req)
	if failing == nil {
		return 0
	}
	if req.paths != nil {
		req.paths = failing
	}
	line, got := ui.Prompt("Input 'f' to apply the auto-fixes to these (dbt lint --fix), or 'q' to quit")
	switch a := strings.ToLower(strings.TrimSpace(line)); {
	case got && a == "f":
	case !got || a == "" || a == "q":
		ui.Say("DarkGray", "Quit.")
		return 1
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}
	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	showLintCommands(req, true)
	return fixAndRelint(req)
}

// fixAndRelint runs dbt lint --fix over req, then lints again to show what the fixes didn't cover
// (some rules can't be fixed automatically). Returns the exit code.
func fixAndRelint(req lintRequest) int {
	for _, path := range req.targets() {
		fmt.Println()
		dbt.RunDbt(req.args(path, true)...)
	}
	fmt.Println()
	ui.Say("DarkGray", "Linting again to see what's left (some rules can't be fixed automatically):")
	if lintPaths(req) != nil {
		return 1
	}
	ui.Say("DarkGray", "Review the fixes with: git diff")
	return 0
}

// lintPaths runs dbt lint over req and reports what it found. failing is nil when everything
// passed; otherwise it's the picked paths that failed, or [""] for a whole-project (or --changed)
// run.
func lintPaths(req lintRequest) (failing []string) {
	for _, path := range req.targets() {
		fmt.Println()
		if !dbt.RunDbt(req.args(path, false)...) {
			failing = append(failing, path)
		}
	}
	fmt.Println()
	if failing == nil {
		ui.Say("Green", "No lint violations.")
		return nil
	}
	if req.paths != nil {
		rows := make([][]ui.Cell, len(failing))
		for i, p := range failing {
			rows[i] = []ui.Cell{{Text: p}}
		}
		ui.Table("Lint violations in", []string{"Path"}, rows, false)
		ui.Say("DarkGray", "(a failed lint can also mean dbt couldn't lint the file, e.g. a Jinja error; see above)")
	} else {
		ui.Say("Yellow", "Lint violations found (see above).")
	}
	fmt.Println()
	return failing
}

// showLintCommands prints the dbt lint commands for req, shortening a long list.
func showLintCommands(req lintRequest, fix bool) {
	targets := req.targets()
	for i, path := range targets {
		if i == 5 && len(targets) > 6 {
			ui.Say("DarkGray", fmt.Sprintf("... and %d more like it", len(targets)-5))
			break
		}
		ui.Say("DarkGray", ui.DisplayCommand(req.args(path, fix)))
	}
}
