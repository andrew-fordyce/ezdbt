// models.go - the dbt model data that ezdbt's model commands (run, build, compile, test) work with:
// the list of models or directories to pick from, matching a typed name or filter against it, the
// -u / -d lineage flags, and --state's list of state: and result: selectors. Each command's workflow lives in its own file.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- lineage (-u / -d) ----------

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

// withLineage applies -u / -d to each selector and joins them into one --select value,
// e.g. ["a", "b"] with -d becomes "a+ b+".
func withLineage(selectors []string, up, down depth) string {
	sel := make([]string, len(selectors))
	for i, s := range selectors {
		sel[i] = up.graphOperator(true) + s + down.graphOperator(false)
	}
	return strings.Join(sel, " ")
}

// ---------- what to pick from ----------

// pickItem is one row of a model list: a model, or a directory of models.
type pickItem struct {
	name     string // what an exact positional argument is compared with
	selector string // what goes into --select
	search   string // what a text filter is matched against
	kind     string // the resource type, where one list mixes several (show)
	cells    []cell
}

// modelList is what a command offers to pick from: single models, or directories of models.
type modelList struct {
	items    []pickItem
	singular string // "model" or "directory"
	plural   string // "models" or "directories"
	headers  []string
}

// listModels builds the list for files: one row per model, or with dirs one row per directory
// (selected as path:dir, which dbt expands to every model under it).
func listModels(files []dbtFile, dirs bool) modelList {
	if dirs {
		return modelList{dirItems(files), "directory", "directories", []string{"Directory", "Models"}}
	}
	return modelList{modelItems(files), "model", "models", []string{"Model", "Directory"}}
}

// rows is the list as table rows.
func (l modelList) rows() [][]cell {
	rows := make([][]cell, len(l.items))
	for i, it := range l.items {
		rows[i] = it.cells
	}
	return rows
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
	arg = strings.TrimRight(strings.ReplaceAll(filepath.ToSlash(arg), `\`, "/"), "/")
	for _, it := range items {
		if strings.EqualFold(it.name, arg) {
			return it, true
		}
	}
	return pickItem{}, false
}

// filterItems keeps the items whose search text contains filter (ignoring case).
func filterItems(items []pickItem, filter string) []pickItem {
	filter = strings.ToLower(strings.ReplaceAll(filepath.ToSlash(filter), `\`, "/"))
	var kept []pickItem
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.search), filter) {
			kept = append(kept, it)
		}
	}
	return kept
}

// ---------- state (--state) ----------

// stateList is the --state pick list: dbt's state: selectors, which compare the project with the
// manifest.json in the --state folder, then with results its result: selectors, which pick by
// status in that folder's run_results.json.
func stateList(results bool) modelList {
	selectors := [][2]string{
		{"state:modified", "new, plus anything changed: its SQL, config, or the macros and vars it uses"},
		{"state:new", "not in the manifest: added since"},
		{"state:old", "already in the manifest"},
		{"state:unmodified", "in the manifest and unchanged"},
	}
	if results {
		selectors = append(selectors, [][2]string{
			{"result:error", "errored in the last command"},
			{"result:fail", "tests that failed"},
			{"result:warn", "tests that warned"},
			{"result:skipped", "skipped because something upstream errored or failed"},
			{"result:success", "models, seeds and snapshots that succeeded"},
			{"result:pass", "tests that passed"},
		}...)
	}
	items := make([]pickItem, len(selectors))
	for i, s := range selectors {
		items[i] = pickItem{
			name:     s[0],
			selector: s[0],
			search:   s[0],
			cells:    []cell{{text: s[0]}, {text: s[1], color: "DarkGray"}},
		}
	}
	return modelList{items, "state selector", "state selectors", []string{"Selector", "Selects"}}
}

// stateFlag is --state: on its own it compares with the target folder (after asking whether to use
// a saved baseline instead); --state=DIR compares with DIR, relative to the project folder.
type stateFlag struct {
	set bool
	dir string
}

func (s *stateFlag) IsBoolFlag() bool { return true }

func (s *stateFlag) String() string {
	if s == nil || !s.set {
		return ""
	}
	return s.dir
}

func (s *stateFlag) Set(v string) error {
	switch v {
	case "true":
		*s = stateFlag{set: true}
	case "false":
		*s = stateFlag{}
	case "":
		return fmt.Errorf("expected a folder, e.g. --state=target/baseline")
	default:
		*s = stateFlag{set: true, dir: v}
	}
	return nil
}

// stateFolder checks dir has the manifest.json --state needs, and whether it has the
// run_results.json the result: selectors need. It returns dir relative to the project when it's
// inside it, since dbt runs from there.
func stateFolder(projectDir, dir string) (rel string, results bool, err error) {
	dir = filepath.Clean(dir)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		return "", false, fmt.Errorf("no manifest.json in %s", dir)
	}
	_, rerr := os.Stat(filepath.Join(dir, "run_results.json"))
	results = rerr == nil
	if r, err := filepath.Rel(projectDir, dir); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return r, results, nil
	}
	return dir, results, nil
}

// chooseState settles which folder --state compares with. --state=DIR is used as given. Plain
// --state means the target folder, which nearly every dbt command rewrites, so state:modified there
// means "since the last dbt command". So it asks first: compare with target, save target's
// artifacts as a baseline (target/baseline) that stays put until saved again, or use that baseline.
// cmd is the ezdbt command, for the hint on reusing a baseline. ok is false if the user quit.
func chooseState(projectDir, cmd string, flag stateFlag) (dir string, results bool, ok bool) {
	if flag.dir != "" {
		full := flag.dir
		if !filepath.IsAbs(full) {
			full = filepath.Join(projectDir, full)
		}
		dir, results, err := stateFolder(projectDir, full)
		if err != nil {
			fail("Error: --state="+flag.dir+" has no manifest.json in it. Aborting.",
				"Point it at a folder holding a manifest.json from an earlier dbt command (relative to "+projectDir+").")
		}
		return dir, results, true
	}

	target := filepath.Clean(targetDir(projectDir))
	baseline := filepath.Join(target, "baseline")
	tDir, tResults, tErr := stateFolder(projectDir, target)
	bDir, bResults, bErr := stateFolder(projectDir, baseline)
	if tErr != nil && bErr != nil {
		fail("Error: --state needs the manifest.json written by an earlier dbt command. Aborting.",
			tErr.Error()+". Run dbt once (e.g. ezdbt compile) before making your changes.")
	}

	say("DarkGray", "Nearly every dbt command rewrites "+filepath.Join(target, "manifest.json")+", so comparing with")
	say("DarkGray", "target shows what's changed since the last one. Save it as a baseline to compare with a fixed point instead.")
	var options []string
	if tErr == nil {
		options = append(options, "'y' to compare with target", "'s' to save target as the baseline and compare with that")
	}
	if bErr == nil {
		saved := ""
		if info, err := os.Stat(filepath.Join(baseline, "manifest.json")); err == nil {
			saved = " (saved " + age(time.Since(info.ModTime()).Seconds()) + " ago)"
		}
		options = append(options, "'b' to compare with the baseline"+saved)
	}
	options = append(options, "or 'q' to quit")
	fmt.Println()
	line, got := prompt("Input " + strings.Join(options, ", "))
	choice := strings.ToLower(strings.TrimSpace(line))
	switch {
	case !got || choice == "q":
		say("DarkGray", "Quit.")
		return "", false, false
	case (choice == "" || choice == "y") && tErr == nil:
		return tDir, tResults, true
	case choice == "b" && bErr == nil:
		say("DarkGray", "Comparing with the baseline in "+bDir+".")
		return bDir, bResults, true
	case choice == "s" && tErr == nil:
		if err := saveBaseline(target, baseline); err != nil {
			fail("Error: could not save the baseline. Aborting.", err.Error())
		}
		say("Green", "Saved target's manifest.json and run_results.json to "+baseline+".")
		dir, results, _ := stateFolder(projectDir, baseline)
		fmt.Print("Until you save again, compare with it straight away using: ")
		say("Magenta", "ezdbt "+cmd+" --state="+filepath.ToSlash(dir))
		return dir, results, true
	}
	say("Red", "Error: Invalid input. Aborting.")
	os.Exit(1)
	return "", false, false
}

// movingState reports whether state is the target folder itself, which the next dbt command (even
// dbt ls) rewrites. Empty state means no --state.
func movingState(projectDir, state string) bool {
	if state == "" {
		return false
	}
	if !filepath.IsAbs(state) {
		state = filepath.Join(projectDir, state)
	}
	return strings.EqualFold(filepath.Clean(state), filepath.Clean(targetDir(projectDir)))
}
// saveBaseline copies target's manifest.json, and run_results.json if there is one, into baseline,
// replacing what was saved before.
func saveBaseline(target, baseline string) error {
	if err := os.MkdirAll(baseline, 0o755); err != nil {
		return err
	}
	os.Remove(filepath.Join(baseline, "run_results.json"))
	for _, name := range []string{"manifest.json", "run_results.json"} {
		data, err := os.ReadFile(filepath.Join(target, name))
		if os.IsNotExist(err) && name == "run_results.json" {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(baseline, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ---------- small helpers ----------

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
