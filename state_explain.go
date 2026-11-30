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
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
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
func (r stateExplainResult) name() string { return resultName(r.UniqueID) }

// decisionColor is the colour a decision is shown in: skipped (cheaper, nothing went wrong) is
// muted, executed stands out, cloned is called out separately, and anything dbt State explain
// couldn't work out is a warning.
func decisionColor(decision string) string {
	switch {
	case strings.Contains(decision, "SKIP"):
		return "DarkGray"
	case strings.Contains(decision, "READY") || strings.Contains(decision, "EXECUT"):
		return "Cyan"
	case strings.Contains(decision, "CLONE"):
		return "Magenta"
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
	rows := make([][]cell, len(found))
	for i, f := range found {
		label := age(time.Since(f.saved).Seconds()) + " ago"
		if i == 0 {
			label += " (most recent)"
		}
		rows[i] = []cell{{text: f.path}, {text: label, color: "DarkGray"}}
	}
	table("Saved dbt State runs (logs/state)", []string{"Log file", "Saved"}, rows, true)
	fmt.Println()
	line, got := prompt("Select an older run by ID to explain instead, or press Enter for the most recent")
	answer := strings.TrimSpace(line)
	switch {
	case !got || strings.EqualFold(answer, "q"):
		say("DarkGray", "Quit.")
		return "", false
	case answer == "":
		return "", true
	}
	ids, reason := resolveSelection(answer, len(found))
	switch {
	case reason != "":
		fail("Error: " + reason)
	case len(ids) != 1:
		fail("Error: state-explain explains one run at a time; choose a single ID.")
	}
	return found[ids[0]-1].path, true
}

// runStateExplain is `ezdbt state-explain [node | text-filter] [--log-file PATH]`. Returns the exit code.
func runStateExplain(args []string) int {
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

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)
	requireDbtV2("state explain")

	if req.logFile == "" {
		if req.logFile, ok = chooseStateLogFile(projectDir); !ok {
			return 0
		}
	}

	out, dbtExit := dbtCode(req.args(false, "")...)
	results := parseStateExplain(out)
	if len(results) == 0 {
		fmt.Println(strings.TrimRight(out, "\n"))
		if dbtExit != 0 {
			say("Red", "dbt state explain reported errors (see above).")
			return 1
		}
		say("Yellow", "No node decisions found in the output. Is dbt State enabled for this project?")
		return 0
	}

	items := make([]pickItem, len(results))
	for i, r := range results {
		items[i] = pickItem{
			name:     r.name(),
			selector: r.name(),
			search:   r.name() + " " + r.UniqueID + " " + r.Decision,
			cells:    []cell{{text: r.Decision, color: decisionColor(r.Decision)}, {text: r.name()}, {text: truncate(r.Reason, 70), color: "DarkGray"}},
		}
	}

	// an exact node name shows its line, then goes straight to the --verbose breakdown
	if len(pos) == 1 {
		if it, found := exactItem(items, pos[0]); found {
			fmt.Println()
			table("State decision", []string{"Decision", "Node", "Reason"}, [][]cell{it.cells}, false)
			return explainVerbose(req, it.selector, projectDir, inProjectRoot)
		}
		if items = filterItems(items, pos[0]); len(items) == 0 {
			fail(fmt.Sprintf("Error: no node matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run without a filter to see every node's decision.")
		}
	}

	fmt.Println()
	rows := make([][]cell, len(items))
	for i, it := range items {
		rows[i] = it.cells
	}
	table("State decisions", []string{"Decision", "Node", "Reason"}, rows, true)
	fmt.Println()
	say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for the whole project, or 'q' to quit.")
	line, got := prompt("Select nodes by ID for the --verbose breakdown")
	answer := strings.TrimSpace(line)
	if !got || strings.EqualFold(answer, "q") || answer == "" {
		say("DarkGray", "Quit.")
		return 0
	}
	if strings.EqualFold(answer, "a") {
		return explainVerbose(req, "", projectDir, inProjectRoot)
	}
	ids, reason := resolveSelection(expandAllSelection(answer, len(items)), len(items))
	if reason != "" {
		say("Red", "Error: "+reason)
		return 1
	}
	if len(ids) == 0 {
		say("DarkGray", "Nothing selected.")
		return 0
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = items[id-1].selector
	}
	return explainVerbose(req, strings.Join(names, " "), projectDir, inProjectRoot)
}

// explainVerbose runs dbt state explain --verbose for selector ("" = the whole project, which also
// adds dbt's run configuration summary at the top). Returns the exit code.
func explainVerbose(req stateExplainRequest, selector, projectDir string, inProjectRoot bool) int {
	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args(true, selector)))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()
	if !runDbt(req.args(true, selector)...) {
		say("Red", "dbt state explain reported errors (see above).")
		return 1
	}
	return 0
}
