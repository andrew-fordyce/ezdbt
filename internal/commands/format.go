// format.go - `ezdbt format`: choose dbt models (or directories of them) and format their SQL with
// dbt format, which applies the layout rules (indentation, commas, line length) from your .sqlfluff
// file in place. Choose 'c' at the prompt to check first (dbt format --check) and see which files
// would change before anything is rewritten. Needs dbt v2.
//
//	ezdbt format                    pick models ('a' for every SQL file in the project)
//	ezdbt format stg_orders         format that model straight away
//	ezdbt format orders             pick from models whose name or path contains "orders"
//	ezdbt format --dir              pick directories
//	ezdbt format --check            only report which files aren't formatted; change nothing
//	ezdbt format -l indent=2        override a layout rule for this run (repeatable; long form --layout)
//
// Picks become file paths, not dbt selectors (the picker, sqlPathList and pickPaths, is shared with
// lint), and dbt format runs once per path. 'c' lists the files that need formatting, then formats
// just those. Files are rewritten in place, so review the result with git diff. It checks dbt
// --version first and stops on v1; if the version can't be told (e.g. the dbt platform CLI), it
// warns and lets dbt try.
package commands

import (
	"fmt"
	"os"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// layoutFlags collects repeated --layout KEY=VALUE options.
type layoutFlags []string

func (l *layoutFlags) String() string     { return strings.Join(*l, " ") }
func (l *layoutFlags) Set(v string) error { *l = append(*l, v); return nil }

// formatRequest is the dbt format runs for a selection: one per picked path, since dbt format
// takes a single file or directory.
type formatRequest struct {
	paths  []string // project-relative files or directories; nil = the whole project
	check  bool
	layout []string
}

// args is the dbt format command line for one path ("" = the whole project).
func (r formatRequest) args(path string, check bool) []string {
	args := []string{"format"}
	if path != "" {
		args = append(args, path)
	}
	if check {
		args = append(args, "--check")
	}
	for _, l := range r.layout {
		args = append(args, "--layout", l)
	}
	return args
}

// targets is what each dbt format run covers: the picked paths, or the whole project.
func (r formatRequest) targets() []string {
	if r.paths == nil {
		return []string{""}
	}
	return r.paths
}

// RunFormat is `ezdbt format [model | text-filter] [options]`. Returns the exit code.
func RunFormat(args []string) int {
	fs, o := flagsFor("format", "[model | text-filter]")
	var req formatRequest
	var layout layoutFlags
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	fs.BoolVar(&req.check, "check", false, "only report which files aren't formatted; change nothing")
	fs.Var(&layout, "layout", "override a layout rule for this run, e.g. indent=2, commas=leading, line-length=100 (repeatable)")
	fs.Var(&layout, "l", "the same as --layout")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	req.layout = layout
	preflight()
	showTip(*o, "dbt format rewrites SQL files in place to match the layout rules in your .sqlfluff file\n"+
		"(indentation, commas, line length). It needs dbt v2. Choose 'c' to check first and see which\n"+
		"files would change.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	requireDbtV2("format")

	verb := "format"
	if req.check {
		verb = "check"
	}
	paths, picked, code := pickPaths(sqlPathList(projectDir, *dirs), pos, verb)
	if !picked {
		return code
	}
	req.paths = paths

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	showFormatCommands(req, req.check)
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	if req.check {
		_, unformatted := checkFormat(req)
		if unformatted > 0 {
			fmt.Print("Format them with: ")
			ui.Say("Magenta", "ezdbt format"+strings.TrimPrefix(ui.DisplayCommand(req.args("", false)), "dbt format"))
		}
		return exitCode(unformatted == 0)
	}

	line, got := ui.Prompt("Input 'y' to format, 'c' to check which files would change first, or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case "c":
		needed, unformatted := checkFormat(req)
		if unformatted == 0 {
			return 0
		}
		if req.paths != nil {
			req.paths = needed
		}
		fmt.Println()
		ui.Say("DarkGray", "Command to execute:")
		showFormatCommands(req, false)
		fmt.Println()
		line, got = ui.Prompt("Input 'y' to format, or 'q' to quit")
		if a := strings.ToLower(strings.TrimSpace(line)); !got || (a != "" && a != "y") {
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

	failed := 0
	for _, path := range req.targets() {
		fmt.Println()
		if !dbt.RunDbt(req.args(path, false)...) {
			failed++
		}
	}
	fmt.Println()
	if failed > 0 {
		ui.Say("Red", "Formatting failed (see above).")
		fmt.Println("dbt format needs dbt v2. Check your version with: dbt --version")
		return 1
	}
	ui.Say("Green", "Formatted. Review the changes with: git diff")
	return 0
}

// sqlPathList is the picker list for the commands that take SQL file paths rather than dbt
// selectors (format, lint): every .sql model file, or with dirs every directory of them.
func sqlPathList(projectDir string, dirs bool) modelList {
	all, err := dbt.FindFiles(projectDir)
	if err != nil {
		ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
	}
	var files []dbt.File
	for _, f := range all {
		if strings.HasSuffix(f.Name, ".sql") {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		ui.Fail("Error: no .sql model files found in the project. Aborting.")
	}
	list := listModels(files, dirScope(dirs))
	for i := range list.items {
		if dirs {
			// dbt format takes folders, not selectors, so a model path's row formats everything under it
			list.items[i].Name = strings.TrimSuffix(list.items[i].Name, "/*")
			list.items[i].Selector = strings.TrimPrefix(list.items[i].Selector, "path:")
		} else {
			list.items[i].Selector = files[i].Path
		}
	}
	return list
}

// pickPaths chooses from list: an exact name in pos straight away, otherwise from a table, which
// any other text in pos narrows first. paths is nil for the whole project ('a' with no filter: one
// run over every SQL file, not one per model). picked is false when the person quit, nothing was
// chosen or the input was wrong; code is then the exit code to return.
func pickPaths(list modelList, pos []string, verb string) (paths []string, picked bool, code int) {
	if len(pos) == 1 {
		if it, found := dbt.ExactItem(list.items, pos[0]); found {
			return []string{it.Selector}, true, 0
		}
		if list.items = dbt.FilterItems(list.items, pos[0]); len(list.items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if len(list.items) > 100 {
		ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
	}
	ui.Table("Available "+list.plural, list.headers, list.rows(), true)
	fmt.Println()
	ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
	ui.Say("DarkGray", "Example: 1 3-5 ^4")
	fmt.Println()
	line, got := ui.Prompt("Select " + list.plural + " to " + verb + " by ID")
	answer := strings.TrimSpace(line)
	if !got || strings.EqualFold(answer, "q") {
		ui.Say("DarkGray", "Quit.")
		return nil, false, 0
	}
	if strings.EqualFold(answer, "a") && len(pos) == 0 {
		return nil, true, 0
	}
	ids, reason := ui.ResolveSelection(ui.ExpandAllSelection(line, len(list.items)), len(list.items))
	if reason != "" {
		ui.Say("Red", "Error: "+reason)
		return nil, false, 1
	}
	if len(ids) == 0 {
		ui.Say("DarkGray", "Nothing selected.")
		return nil, false, 0
	}
	for _, id := range ids {
		paths = append(paths, list.items[id-1].Selector)
	}
	return paths, true, 0
}

// showFormatCommands prints the dbt format commands for req, shortening a long list.
func showFormatCommands(req formatRequest, check bool) {
	targets := req.targets()
	for i, path := range targets {
		if i == 5 && len(targets) > 6 {
			ui.Say("DarkGray", fmt.Sprintf("... and %d more like it", len(targets)-5))
			break
		}
		ui.Say("DarkGray", ui.DisplayCommand(req.args(path, check)))
	}
}

// checkFormat runs dbt format --check over req and reports what it found. needed is the picked
// paths that aren't formatted (nil when the whole project was checked in one run); unformatted
// counts the runs that failed.
func checkFormat(req formatRequest) (needed []string, unformatted int) {
	for _, path := range req.targets() {
		fmt.Println()
		if !dbt.RunDbt(req.args(path, true)...) {
			unformatted++
			if path != "" {
				needed = append(needed, path)
			}
		}
	}
	fmt.Println()
	if unformatted == 0 {
		ui.Say("Green", "Everything is already formatted.")
		return nil, 0
	}
	if len(needed) > 0 {
		rows := make([][]ui.Cell, len(needed))
		for i, p := range needed {
			rows[i] = []ui.Cell{{Text: p}}
		}
		ui.Table("Needs formatting", []string{"Path"}, rows, false)
		ui.Say("DarkGray", "(a failed check can also mean dbt couldn't check the file, e.g. before dbt v2; see above)")
		fmt.Println()
		return needed, unformatted
	}
	ui.Say("Yellow", "Some files need formatting (see above).")
	return nil, unformatted
}
