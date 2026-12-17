// model_list.go - the "what to act on" step shared by the model commands (run, build, compile, test,
// clone): the model, directory, layer and state-selector lists, and the picker that chooses from them.
//
// The picker lists one scope at a time: single models, directories (path:models/staging) or layers,
// dbt's name for the top-level folders in a model path (path:models/marts). --scope (or --dir)
// picks the one to start in, and typing another scope's word or first letter at the ID prompt
// switches to it, keeping any text filter. --state's selectors are a fixed list with no scopes.
package commands

import (
	"flag"
	"fmt"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// modelList is what a command offers to pick from: models, directories, layers, or state selectors.
type modelList struct {
	items      []dbt.Item
	singular   string // "model", "directory", "layer" or "state selector"
	plural     string
	headers    []string
	extraCells [][]ui.Cell
}

// pickScope is what the model picker lists.
type pickScope int

const (
	scopeModel pickScope = iota
	scopeDirectory
	scopeLayer
)

var scopeNames = [...]string{"model", "directory", "layer"}

// parseScope reads a scope's word or first letter, in any case.
func parseScope(s string) (pickScope, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for i, name := range scopeNames {
		if s != "" && (s == name || s == name[:1]) {
			return pickScope(i), true
		}
	}
	return 0, false
}

func (s pickScope) String() string { return scopeNames[s] }

// listModels builds the list for files in a scope.
func listModels(files []dbt.File, scope pickScope) modelList {
	switch scope {
	case scopeDirectory:
		return modelList{items: dbt.Dirs(files), singular: "directory", plural: "directories", headers: []string{"Directory", "Models"}}
	case scopeLayer:
		return modelList{items: dbt.Layers(files), singular: "layer", plural: "layers", headers: []string{"Layer", "Models"}}
	}
	return modelList{items: dbt.Models(files), singular: "model", plural: "models", headers: []string{"Model", "Directory"}}
}

// dirScope is the scope for the commands with only a --dir flag (docs, format, lint).
func dirScope(dirs bool) pickScope {
	if dirs {
		return scopeDirectory
	}
	return scopeModel
}

// stateList is the --state pick list.
func stateList(results bool) modelList {
	return modelList{items: dbt.StateSelectors(results), singular: "state selector", plural: "state selectors", headers: []string{"Selector", "Selects"}}
}

// rows is the list as table rows.
func (l modelList) rows() [][]ui.Cell {
	rows := make([][]ui.Cell, len(l.items))
	for i, it := range l.items {
		rows[i] = []ui.Cell{{Text: it.Name}, {Text: it.Detail, Color: "DarkGray"}}
		if i < len(l.extraCells) {
			rows[i] = append(rows[i], l.extraCells[i]...)
		}
	}
	return rows
}

// filtered keeps the items matching filter, along with their extra cells.
func (l modelList) filtered(filter string) modelList {
	if filter == "" {
		return l
	}
	kept := l
	kept.items, kept.extraCells = nil, nil
	for i, it := range l.items {
		if len(dbt.FilterItems([]dbt.Item{it}, filter)) == 1 {
			kept.items = append(kept.items, it)
			if i < len(l.extraCells) {
				kept.extraCells = append(kept.extraCells, l.extraCells[i])
			}
		}
	}
	return kept
}

// modelPicker chooses what a model command acts on. Make one with addPickerFlags, optionally give
// it a fixed list (--state) or extra columns, then call choose.
type modelPicker struct {
	scope    pickScope
	scopeSet bool // --scope was given
	dir      bool // --dir, the same as --scope=directory
	fixed    *modelList
	columns  func(modelList) modelList // adds command-specific columns, e.g. clone's "In state"
	files    []dbt.File
}

// addPickerFlags registers --scope and --dir on fs.
func addPickerFlags(fs *flag.FlagSet) *modelPicker {
	p := &modelPicker{}
	fs.Var((*scopeFlag)(p), "scope", "what to pick from: model, directory or layer (top-level folders), or m, d, l")
	fs.BoolVar(&p.dir, "dir", false, "the same as --scope=directory")
	return p
}

// scopeFlag is --scope's flag.Value.
type scopeFlag modelPicker

func (f *scopeFlag) String() string {
	if f == nil {
		return ""
	}
	return f.scope.String()
}

func (f *scopeFlag) Set(v string) error {
	s, ok := parseScope(v)
	if !ok {
		return fmt.Errorf("want model, directory or layer (or m, d, l), not %q", v)
	}
	f.scope, f.scopeSet = s, true
	return nil
}

// scoped reports whether --scope or --dir was given, which --state can't be combined with.
func (p *modelPicker) scoped() bool { return p.scopeSet || p.dir }

// checkFlags reports a clash between --dir and --scope, returning the exit code and false.
func (p *modelPicker) checkFlags() (int, bool) {
	if p.dir && p.scopeSet && p.scope != scopeDirectory {
		ui.Say("Red", "Error: --dir is --scope=directory, so it can't be combined with --scope="+p.scope.String()+".")
		return 2, false
	}
	if p.dir {
		p.scope = scopeDirectory
	}
	return 0, true
}

// list is the current scope's list (or the fixed one), with any extra columns.
func (p *modelPicker) list(scope pickScope) modelList {
	if p.fixed != nil {
		return *p.fixed
	}
	l := listModels(p.files, scope)
	if p.columns != nil {
		l = p.columns(l)
	}
	return l
}

// choose returns what to verb ("run", "build", ...): an exact name in pos straight away, otherwise
// what's picked from the list, narrowed by any other text in pos. Each picked ID becomes its item's
// selectors, keeping any graph operators typed with it (+1, 1+, @1), and each ^ID becomes an
// exclude. ok is false when nothing goes ahead, with code the exit code to return.
func (p *modelPicker) choose(projectDir, verb string, pos []string) (selectors, excludes []string, code int, ok bool) {
	if p.fixed == nil {
		files, err := dbt.FindFiles(projectDir)
		if err != nil {
			ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
		}
		if len(files) == 0 {
			ui.Fail("Error: no .sql or .py model files found in the project. Aborting.")
		}
		p.files = files
	}

	list := p.list(p.scope)
	var filter string
	if len(pos) == 1 {
		filter = pos[0]
		if it, found := dbt.ExactItem(list.items, filter); found {
			return it.Selectors(), nil, 0, true
		}
		if list = list.filtered(filter); len(list.items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, filter),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	for {
		if len(list.items) > 100 {
			ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
		}
		ui.Table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Add dbt's graph operators to an ID: +1 upstream, 1+ downstream, @1 downstream and all their parents.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4 +6+")
		if p.fixed == nil {
			ui.Say("DarkGray", p.switchHint())
		}
		fmt.Println()
		line, got := ui.Prompt("Select " + list.plural + " to " + verb + " by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			ui.Say("DarkGray", "Quit.")
			return nil, nil, 0, false
		}
		if scope, isScope := parseScope(line); isScope && p.fixed == nil {
			next := p.list(scope).filtered(filter)
			if len(next.items) == 0 {
				ui.Say("Yellow", fmt.Sprintf("No %s matches '%s', so staying with %s.", next.singular, filter, list.plural))
			} else {
				p.scope, list = scope, next
			}
			fmt.Println()
			continue
		}
		return list.resolve(line)
	}
}

// switchHint says how to switch to the other scopes.
func (p *modelPicker) switchHint() string {
	var others []string
	for i, name := range scopeNames {
		if s := pickScope(i); s != p.scope {
			label := listModels(nil, s).plural
			if s == scopeLayer {
				label += " (top-level folders)"
			}
			others = append(others, fmt.Sprintf("'%s' for %s", name[:1], label))
		}
	}
	return "Switch the list with " + strings.Join(others, " or ") + "."
}

// resolve turns the IDs typed at the prompt into selectors and excludes.
func (l modelList) resolve(line string) (selectors, excludes []string, code int, ok bool) {
	selected, excluded, reason := ui.ResolveSelectionNew(ui.ExpandAllSelection(line, len(l.items)), len(l.items))
	if reason != "" {
		ui.Say("Red", "Error: "+reason)
		return nil, nil, 1, false
	}
	if len(selected) == 0 {
		ui.Say("DarkGray", "Nothing selected.")
		return nil, nil, 0, false
	}
	for _, s := range selected {
		for _, sel := range l.items[s.Id-1].Selectors() {
			selectors = append(selectors, s.Prefix+sel+s.Suffix)
		}
	}
	for _, e := range excluded {
		for _, sel := range l.items[e.Id-1].Selectors() {
			excludes = append(excludes, e.Prefix+sel+e.Suffix)
		}
	}
	return selectors, excludes, 0, true
}

// appendSelectionFlags adds --select (each selector with -u / -d applied) and --exclude to args.
func appendSelectionFlags(args, selectors, excludes []string, up, down dbt.Depth) []string {
	if len(selectors) > 0 {
		args = append(args, "--select")
		for _, sel := range selectors {
			args = append(args, dbt.WithLineage([]string{sel}, up, down))
		}
	}
	if len(excludes) > 0 {
		args = append(args, "--exclude")
		args = append(args, excludes...)
	}
	return args
}
