package dbt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)
// ---------- state (--state) ----------

// // stateList is the --state pick list: dbt's state: selectors, which compare the project with the
// // manifest.json in the --state folder, then with results its result: selectors, which pick by
// // status in that folder's run_results.json.
// func stateList(results bool) modelList {
// 	selectors := [][2]string{
// 		{"state:modified", "new, plus anything changed: its SQL, config, or the macros and vars it uses"},
// 		{"state:new", "not in the manifest: added since"},
// 		{"state:old", "already in the manifest"},
// 		{"state:unmodified", "in the manifest and unchanged"},
// 	}
// 	if results {
// 		selectors = append(selectors, [][2]string{
// 			{"result:error", "errored in the last command"},
// 			{"result:fail", "tests that failed"},
// 			{"result:warn", "tests that warned"},
// 			{"result:skipped", "skipped because something upstream errored or failed"},
// 			{"result:success", "models, seeds and snapshots that succeeded"},
// 			{"result:pass", "tests that passed"},
// 		}...)
// 	}
// 	items := make([]pickItem, len(selectors))
// 	for i, s := range selectors {
// 		items[i] = pickItem{
// 			name:     s[0],
// 			selector: s[0],
// 			search:   s[0],
// 			cells:    []ui.Cell{{Text: s[0]}, {Text: s[1], Color: "DarkGray"}},
// 		}
// 	}
// 	return modelList{items, "state selector", "state selectors", []string{"Selector", "Selects"}}
// }

// StateSelectors is the --state pick list: dbt's state: selectors, which compare the project with
// the manifest.json in the --state folder, then, when results is true, its result: selectors,
// which pick by status in that folder's run_results.json.
func StateSelectors(results bool) []Item {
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
	items := make([]Item, len(selectors))
	for i, s := range selectors {
		items[i] = Item{Name: s[0], Selector: s[0], Search: s[0], Detail: s[1]}
	}
	return items
}

// StateFlag is --state: on its own it compares with the target folder (after asking whether to use
// a saved baseline instead); --state=DIR compares with DIR, relative to the project folder.
type StateFlag struct {
	Enabled bool
	Dir     string
}

func (s *StateFlag) IsBoolFlag() bool { return true }

func (s *StateFlag) String() string {
	if s == nil || !s.Enabled {
		return ""
	}
	return s.Dir
}

func (s *StateFlag) Set(v string) error {
	switch v {
	case "true":
		*s = StateFlag{Enabled: true}
	case "false":
		*s = StateFlag{}
	case "":
		return fmt.Errorf("expected a folder, e.g. --state=target/baseline")
	default:
		*s = StateFlag{Enabled: true, Dir: v}
	}
	return nil
}

// BaselineDir is where a saved baseline lives for a given target folder.
func BaselineDir(target string) string {
	return filepath.Join(target, "baseline")
}

// StateFolder checks dir has the manifest.json --state needs, and whether it has the
// run_results.json the result: selectors need. It returns dir relative to the project when it's
// inside it, since dbt runs from there.
func StateFolder(projectDir, dir string) (rel string, results bool, err error) {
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

// MovingState reports whether state is the target folder itself, which the next dbt command (even
// dbt ls) rewrites. Empty state means no --state.
func MovingState(projectDir, state string) bool {
	if state == "" {
		return false
	}
	if !filepath.IsAbs(state) {
		state = filepath.Join(projectDir, state)
	}
	return strings.EqualFold(filepath.Clean(state), filepath.Clean(TargetDir(projectDir)))
}

// SaveBaseline copies target's manifest.json, and run_results.json if there is one, into baseline,
// replacing what was saved before.
func SaveBaseline(target, baseline string) error {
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