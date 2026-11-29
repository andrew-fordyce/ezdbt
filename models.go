// run.go - ezdbt run, build, compile and test: choose dbt models (or directories of models) and hand
// them to dbt with a --select built from the choice plus any lineage and option flags.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// modelCommand describes one dbt command that works on a selection of models.
type modelCommand struct {
	name        string
	tip         string
	fullRefresh bool // whether dbt accepts --full-refresh for this command
	failFast    bool // whether ezdbt offers -x / --fail-fast for this command
}

var (
	runCommand = modelCommand{"run",
		"This command runs dbt models. Pass a model name to run it straight away, or text to filter the list, " +
			"then pick exactly which models to run.", true, false}
	buildCommand = modelCommand{"build",
		"This command builds dbt models (runs them, then tests, seeds and snapshots them in DAG order). " +
			"Pass a model name to build it straight away, or text to filter the list.", true, false}
	compileCommand = modelCommand{"compile",
		"This command compiles dbt models (renders Jinja and resolves references) without running them. " +
			"Pass a model name to compile it straight away, or text to filter the list.", false, false}
	testCommand = modelCommand{"test",
		"This command runs the dbt tests attached to the models you choose (data tests and unit tests). " +
			"Pass a model name to test it straight away, or text to filter the list.", false, true}
)

func runRunCommand(args []string) int     { return runModelCommand(runCommand, args) }
func runBuildCommand(args []string) int   { return runModelCommand(buildCommand, args) }
func runCompileCommand(args []string) int { return runModelCommand(compileCommand, args) }
func runTestCommand(args []string) int    { return runModelCommand(testCommand, args) }

// depth is a lineage flag (-u / -d). On its own it means "all generations"; -u=N limits it to N.
type depth struct {
	set bool
	n   int // 0 = unlimited
}

func (d *depth) IsBoolFlag() bool { return true }

func (d *depth) String() string {
	switch {
	case d == nil || !d.set:
		return ""
	case d.n == 0:
		return "all"
	}
	return strconv.Itoa(d.n)
}

func (d *depth) Set(s string) error {
	switch s {
	case "true":
		*d = depth{set: true}
	case "false":
		*d = depth{}
	default:
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return fmt.Errorf("expected a positive number of generations, got %q", s)
		}
		*d = depth{set: true, n: n}
	}
	return nil
}

// graphOperator is dbt's "+" (all generations) or "N+" / "+N" (N generations).
func (d depth) graphOperator(upstream bool) string {
	switch {
	case !d.set:
		return ""
	case d.n == 0:
		return "+"
	case upstream:
		return strconv.Itoa(d.n) + "+"
	}
	return "+" + strconv.Itoa(d.n)
}

// selectOptions are the selection and dbt flags shared by run, build and compile.
type selectOptions struct {
	dir         bool
	up, down    depth
	fullRefresh bool
	failFast    bool
	target      string
	exclude     string
}

// dbtArgs builds the dbt command line for the chosen selectors.
func (so selectOptions) dbtArgs(command string, selectors []string) []string {
	sel := make([]string, len(selectors))
	for i, s := range selectors {
		sel[i] = so.up.graphOperator(true) + s + so.down.graphOperator(false)
	}
	args := []string{command, "--select", strings.Join(sel, " ")}
	if so.exclude != "" {
		args = append(args, "--exclude", so.exclude)
	}
	if so.fullRefresh && command != "ls" {
		args = append(args, "--full-refresh")
	}
	if so.failFast && command != "ls" {
		args = append(args, "--fail-fast")
	}
	if so.target != "" {
		args = append(args, "--target", so.target)
	}
	return args
}

// listArgs builds the dbt ls preview for command. For test it lists the tests that would run
// rather than the models they are attached to.
func (so selectOptions) listArgs(command string, selectors []string) []string {
	args := so.dbtArgs("ls", selectors)
	if command == "test" {
		args = append(args, "--resource-type", "test")
	}
	return args
}

// pickItem is one row of the picker: a model or a directory of models.
type pickItem struct {
	name     string // what an exact positional argument is compared with
	selector string // what goes into --select
	search   string // what a text filter is matched against
	cells    []cell
}

func modelItems(files []dbtFile) []pickItem {
	items := make([]pickItem, len(files))
	for i, f := range files {
		items[i] = pickItem{
			name:     f.Model,
			selector: f.Model,
			search:   f.Model + " " + f.Path,
			cells:    []cell{{text: f.Model}, {text: f.Directory, color: "DarkGray"}},
		}
	}
	return items
}

func dirItems(files []dbtFile) []pickItem {
	counts := map[string]int{}
	for _, f := range files {
		counts[f.Directory]++
	}
	dirs := make([]string, 0, len(counts))
	for d := range counts {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	items := make([]pickItem, len(dirs))
	for i, d := range dirs {
		items[i] = pickItem{
			name:     d,
			selector: "path:" + d,
			search:   d,
			cells:    []cell{{text: d}, {text: strconv.Itoa(counts[d]), color: "DarkGray"}},
		}
	}
	return items
}

// exactItem finds the item whose name is exactly arg (ignoring case and a trailing slash).
func exactItem(items []pickItem, arg string) (pickItem, bool) {
	arg = strings.TrimRight(filepath.ToSlash(arg), "/")
	for _, it := range items {
		if strings.EqualFold(it.name, arg) {
			return it, true
		}
	}
	return pickItem{}, false
}

// filterItems keeps the items whose search text contains filter (ignoring case).
func filterItems(items []pickItem, filter string) []pickItem {
	filter = strings.ToLower(filepath.ToSlash(filter))
	var kept []pickItem
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.search), filter) {
			kept = append(kept, it)
		}
	}
	return kept
}

func runModelCommand(c modelCommand, args []string) int {
	fs, o := flagsFor(c.name, "[model | text-filter]")
	var so selectOptions
	fs.BoolVar(&so.dir, "dir", false, "pick directories of models instead of single models")
	fs.Var(&so.up, "u", "also select upstream parents (-u=N for N generations)")
	fs.Var(&so.down, "d", "also select downstream children (-d=N for N generations)")
	if c.fullRefresh {
		fs.BoolVar(&so.fullRefresh, "full-refresh", false, "rebuild incremental models from scratch")
	}
	if c.failFast {
		fs.BoolVar(&so.failFast, "fail-fast", false, "stop at the first failure")
		fs.BoolVar(&so.failFast, "x", false, "same as --fail-fast")
	}
	fs.StringVar(&so.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&so.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}

	preflight()
	showTip(*o, c.tip)

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	files, err := findDbtFiles(projectDir)
	if err != nil {
		fail("Error: could not read dbt models. Aborting.", err.Error())
	}
	if len(files) == 0 {
		fail("Error: no .sql or .py model files found in the project. Aborting.")
	}

	items, what := modelItems(files), "model"
	if so.dir {
		items, what = dirItems(files), "directory"
	}

	var chosen []pickItem
	if len(pos) == 1 {
		if it, found := exactItem(items, pos[0]); found {
			chosen = []pickItem{it}
		} else if items = filterItems(items, pos[0]); len(items) == 0 {
			fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", what, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if chosen == nil {
		ids, ok := pickItems(items, what)
		if !ok {
			return 1
		}
		if len(ids) == 0 {
			say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			chosen = append(chosen, items[id-1])
		}
	}

	selectors := make([]string, len(chosen))
	for i, it := range chosen {
		selectors[i] = it.selector
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(so.dbtArgs(c.name, selectors)))
	if cwd, err := os.Getwd(); err == nil && !samePath(cwd, projectDir) {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, ok := prompt("Input 'y' to run, 'l' to list (dbt ls), or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !ok {
			say("DarkGray", "Quit.")
			return 0
		}
		fmt.Println()
		return exitCode(runDbt(so.dbtArgs(c.name, selectors)...))
	case "l":
		fmt.Println()
		return exitCode(runDbt(so.listArgs(c.name, selectors)...))
	case "q":
		say("DarkGray", "Quit.")
		return 0
	}
	say("Red", "Error: Invalid input. Aborting.")
	return 1
}

// pickItems shows the numbered table and returns the 1-based IDs chosen. ok is false if the
// person quit or typed something invalid.
func pickItems(items []pickItem, what string) (ids []int, ok bool) {
	plural := what + "s"
	if what == "directory" {
		plural = "directories"
	}
	headers := []string{"Model", "Directory"}
	if what == "directory" {
		headers = []string{"Directory", "Models"}
	}
	if len(items) > 100 {
		say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(items), plural))
	}

	rows := make([][]cell, len(items))
	for i, it := range items {
		rows[i] = it.cells
	}
	table("Available "+plural, headers, rows, true)

	fmt.Println()
	say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, or 'a' for all.")
	say("DarkGray", "Example: 1 3-5 ^4")
	fmt.Println()

	line, ok := prompt("Select " + plural + " by ID")
	if !ok {
		say("DarkGray", "Quit.")
		return nil, false
	}
	ids, reason := resolveSelection(expandAllSelection(line, len(items)), len(items))
	if reason != "" {
		say("Red", "Error: "+reason)
		return nil, false
	}
	return ids, true
}

func exitCode(success bool) int {
	if success {
		return 0
	}
	return 1
}

// samePath reports whether two directory paths point at the same place.
func samePath(a, b string) bool {
	a, errA := filepath.Abs(a)
	b, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}
