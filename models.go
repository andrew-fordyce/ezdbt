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

// stateDir is the folder for --state: the project's target folder, whose manifest.json and
// run_results.json are what the last dbt command wrote. It's relative to the project when inside
// it, since dbt runs from there. results reports whether run_results.json is there too, which the
// result: selectors need.
//
// target/ is a moving baseline: nearly every dbt command rewrites manifest.json, so state:modified
// means "since the last dbt command", and result: means "in the last command that ran nodes". A fixed
// remote state (e.g. a prod manifest pulled from a repo) is planned; see the --state section of README.md.
func stateDir(projectDir string) (dir string, results bool, err error) {
	dir = filepath.Clean(targetDir(projectDir))
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		return "", false, fmt.Errorf("no manifest.json in %s", dir)
	}
	_, rerr := os.Stat(filepath.Join(dir, "run_results.json"))
	results = rerr == nil
	if rel, err := filepath.Rel(projectDir, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel, results, nil
	}
	return dir, results, nil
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
