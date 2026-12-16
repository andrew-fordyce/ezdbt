// state_explain.go - `ezdbt state-explain`: see why dbt State ran, skipped or cloned each node in
// the last run. dbt state explain (dbt v2, needs dbt State enabled) reports a one-line decision per
// node; this picks a node (or several) from that summary and reruns with --verbose for the full
// step-by-step breakdown, instead of scrolling through --verbose output for the whole project.
//
//	ezdbt state-explain                pick nodes from the decision summary, for the --verbose detail
//	ezdbt state-explain customers      show the --verbose breakdown for that node straight away
//	ezdbt state-explain --log-file logs/state/responses_2026_08_25_11_00_15_667.jsonl
//	                                   explain an older run instead of the most recent one
//
// With no positional argument and more than one logs/state/*.jsonl file, it first asks which run
// to explain (Enter for the most recent, dbt's own default).
//
// The summary (parsed by parseStateExplain) decisions are READY_TO_EXECUTE, SKIP_EXECUTION, cloned,
// or UNKNOWN if dbt State can't say. The picked nodes are rerun as --verbose -s "names", with
// --log-file for an older run. The --verbose detail covers table analysis, query analysis and data
// freshness. 'a' picks the whole project, which also shows dbt's run configuration summary.
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// stateExplainRequest is one `dbt state explain`: which run, and (once a node is picked) which
// selector to add --verbose for.
type stateExplainRequest struct {
	logFile string // "" = dbt's own default, the most recent execution
}

// args is the dbt state explain command line. selector is "" for the whole project.
func (r stateExplainRequest) args(verbose bool, selector string) []string {
	args := []string{"state", "explain"}
	if r.logFile != "" {
		args = append(args, "--log-file", r.logFile)
	}
	if verbose {
		args = append(args, "--verbose")
	}
	if selector != "" {
		args = append(args, "-s", selector)
	}
	return args
}

// stateExplainResult is one line of the decision summary: "DECISION unique.id - reason".
type stateExplainResult struct {
	Decision string
	UniqueID string
	Reason   string
}

var stateExplainLine = regexp.MustCompile(`(?m)^([A-Z][A-Z_]*)\s+(\S+)\s+-\s+(.*?)\r?$`)

// parseStateExplain finds the "DECISION unique.id - reason" lines in dbt state explain's output;
// any other line (blank lines, dbt's own logging) is ignored.
func parseStateExplain(out string) []stateExplainResult {
	var results []stateExplainResult
	for _, m := range stateExplainLine.FindAllStringSubmatch(out, -1) {
		results = append(results, stateExplainResult{Decision: m[1], UniqueID: m[2], Reason: m[3]})
	}
	return results
}

// name is the node without its resource type and package, e.g. "customers" or
// "orders.test_order_items_compute_to_bools_correctly".
func (r stateExplainResult) name() string { return dbt.ResultName(r.UniqueID) }

// decisionColor is the colour a decision is shown in: skipped (cheaper, nothing went wrong) is
// muted, executed stands out, cloned is called out separately, and anything dbt State explain
// couldn't work out is a warning.
func decisionColor(decision string) string {
	switch {
	case strings.Contains(decision, "SKIP"):
		return "DarkGray"
	case strings.Contains(decision, "CLONE"):
		return "Magenta"
	case strings.Contains(decision, "READY") || strings.Contains(decision, "EXECUT"):
		return "Cyan"
	case strings.Contains(decision, "UNKNOWN"):
		return "Yellow"
	}
	return "Gray"
}

// logFileCandidate is a saved logs/state/*.jsonl run, found under the project.
type logFileCandidate struct {
	path  string // project-relative, forward slashes
	saved time.Time
}

// findStateLogFiles finds the .jsonl files under logs/state, newest first.
func findStateLogFiles(projectDir string) []logFileCandidate {
	entries, err := os.ReadDir(filepath.Join(projectDir, "logs", "state"))
	if err != nil {
		return nil
	}
	var found []logFileCandidate
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		found = append(found, logFileCandidate{filepath.ToSlash(filepath.Join("logs", "state", e.Name())), info.ModTime()})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].saved.After(found[j].saved) })
	return found
}

// chooseStateLogFile settles which run to explain: "" (dbt's own default, the most recent
// execution) unless there's more than one logs/state/*.jsonl and the person asks for an older one.
// ok is false if they quit.
func chooseStateLogFile(projectDir string) (logFile string, ok bool) {
	found := findStateLogFiles(projectDir)
	if len(found) < 2 {
		return "", true
	}
	rows := make([][]ui.Cell, len(found))
	for i, f := range found {
		label := ui.Age(time.Since(f.saved).Seconds()) + " ago"
		if i == 0 {
			label += " (most recent)"
		}
		rows[i] = []ui.Cell{{Text: f.path}, {Text: label, Color: "DarkGray"}}
	}
	ui.Table("Saved dbt State runs (logs/state)", []string{"Log file", "Saved"}, rows, true)
	fmt.Println()
	line, got := ui.Prompt("Select an older run by ID to explain instead, or press Enter for the most recent")
	answer := strings.TrimSpace(line)
	switch {
	case !got || strings.EqualFold(answer, "q"):
		ui.Say("DarkGray", "Quit.")
		return "", false
	case answer == "":
		return "", true
	}
	ids, reason := ui.ResolveSelection(answer, len(found))
	switch {
	case reason != "":
		ui.Fail("Error: " + reason)
	case len(ids) != 1:
		ui.Fail("Error: state-explain explains one run at a time; choose a single ID.")
	}
	return found[ids[0]-1].path, true
}

// RunStateExplain is `ezdbt state-explain [node | text-filter] [--log-file PATH]`. Returns the exit code.
func RunStateExplain(args []string) int {
	fs, o := flagsFor("state-explain", "[node | text-filter]")
	var req stateExplainRequest
	fs.StringVar(&req.logFile, "log-file", "", "a specific logs/state/*.jsonl run to explain, instead of the most recent")
	fs.StringVar(&req.logFile, "l", "", "the same as --log-file")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "dbt State decides per node whether to run it, skip it as a no-op, or clone it from prod, based\n"+
		"on whether its query changed and whether its upstream data is still fresh. state explain shows\n"+
		"that decision and why; it needs dbt State enabled and never touches the warehouse itself.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)
	requireDbtV2("state explain")

	if req.logFile == "" {
		if req.logFile, ok = chooseStateLogFile(projectDir); !ok {
			return 0
		}
	}

	out, dbtExit := dbt.DbtCode(req.args(false, "")...)
	results := parseStateExplain(out)
	if len(results) == 0 {
		fmt.Println(strings.TrimRight(out, "\n"))
		if dbtExit != 0 {
			ui.Say("Red", "dbt state explain reported errors (see above).")
			return 1
		}
		ui.Say("Yellow", "No node decisions found in the output. Is dbt State enabled for this project?")
		return 0
	}

	items := make([]ui.PickItem, len(results))
	for i, r := range results {
		items[i] = ui.PickItem{
			Name:     r.name(),
			Selector: r.name(),
			Search:   r.name() + " " + r.UniqueID + " " + r.Decision,
			Cells:    []ui.Cell{{Text: r.Decision, Color: decisionColor(r.Decision)}, {Text: r.name()}, {Text: ui.Truncate(r.Reason, 70), Color: "DarkGray"}},
		}
	}

	// an exact node name shows its line, then goes straight to the --verbose breakdown
	if len(pos) == 1 {
		if it, found := ui.ExactPickItem(items, pos[0]); found {
			fmt.Println()
			ui.Table("State decision", []string{"Decision", "Node", "Reason"}, [][]ui.Cell{it.Cells}, false)
			return explainVerbose(req, it.Selector, projectDir, inProjectRoot)
		}
		if items = ui.FilterPickItems(items, pos[0]); len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no node matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run without a filter to see every node's decision.")
		}
	}

	fmt.Println()
	rows := make([][]ui.Cell, len(items))
	for i, it := range items {
		rows[i] = it.Cells
	}
	ui.Table("State decisions", []string{"Decision", "Node", "Reason"}, rows, true)
	fmt.Println()
	ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for the whole project, or 'q' to quit.")
	line, got := ui.Prompt("Select nodes by ID for the --verbose breakdown")
	answer := strings.TrimSpace(line)
	if !got || strings.EqualFold(answer, "q") || answer == "" {
		ui.Say("DarkGray", "Quit.")
		return 0
	}
	if strings.EqualFold(answer, "a") {
		return explainVerbose(req, "", projectDir, inProjectRoot)
	}
	ids, reason := ui.ResolveSelection(ui.ExpandAllSelection(answer, len(items)), len(items))
	if reason != "" {
		ui.Say("Red", "Error: "+reason)
		return 1
	}
	if len(ids) == 0 {
		ui.Say("DarkGray", "Nothing selected.")
		return 0
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = items[id-1].Selector
	}
	return explainVerbose(req, strings.Join(names, " "), projectDir, inProjectRoot)
}

// explainVerbose runs dbt state explain --verbose for selector ("" = the whole project, which also
// adds dbt's run configuration summary at the top). Returns the exit code.
func explainVerbose(req stateExplainRequest, selector, projectDir string, inProjectRoot bool) int {
	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args(true, selector)))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()
	if !dbt.RunDbt(req.args(true, selector)...) {
		ui.Say("Red", "dbt state explain reported errors (see above).")
		return 1
	}
	return 0
}
