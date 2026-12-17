// models.go - the dbt model data that ezdbt's model commands (run, build, compile, test) work with:
// the list of models or directories to pick from, matching a typed name or filter against it, the
// -u / -d lineage flags, and --state's list of state: and result: selectors. Each command's
// workflow lives in its own file.
//
// --state swaps the model picker for dbt's state selectors and adds --state <folder>:
//   - state:modified / new / old / unmodified compare the project with that folder's manifest.json.
//   - result:error / fail / warn / skipped / success / pass pick by status in its run_results.json,
//     and are only listed once that file exists. fail / warn / pass are test statuses; success is
//     for models, seeds and snapshots.
//
// They combine (state:modified result:error). result:error result:skipped with -d is close to ezdbt
// retry, but can be mixed with other selectors and flags; retry reruns exactly the last command.
//
// Plain --state asks which folder (chooseState): 'y' target/ itself, 's' saves target's
// manifest.json and run_results.json to target/baseline (replacing any earlier one) and compares
// with that, 'b' compares with the saved baseline (only offered once one exists). target/baseline
// is a fixed point: dbt doesn't write to it, it's gitignored with target/, and dbt clean removes
// it. --state=DIR skips the question (DIR is relative to the project; use '=', since a separate
// word is read as a text filter).
//
// Comparing with target/ is weak, because dbt rewrites it: almost every command rewrites
// manifest.json, and every command that runs nodes (compile included) rewrites run_results.json.
// So state:modified means "since the last dbt command", any dbt run in between (another ezdbt
// command, an editor extension) quietly hides your changes, and running the same selection twice
// picks nothing the second time. The 'l' preview isn't offered there, since dbt ls would replace
// the manifest before the real command ran, and dbt's warning that the state and target folders
// are the same is expected. A baseline or --state=DIR avoids all of this; dbt intends --state to
// point at a separate fixed copy, usually prod's. Fetching a remote (prod) state automatically
// could come later; --state=DIR already works with artifacts pulled down by hand.
package dbt

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"ezdbt/internal/textmatch"
)

type Item struct {
	Name     string   // what an exact positional argument is compared with
	Selector string   // what goes into --select
	Search   string   // what a text filter is matched against
	Detail   string   // second column: directory, model count, or description
	Models   []string // for a directory or layer, the models it covers
	ByName   bool     // select Models by name rather than Selector (a model path's own files: path: on it would select everything under it)
}

// Selectors is what picking the item puts into --select.
func (it Item) Selectors() []string {
	if it.ByName {
		return it.Models
	}
	return []string{it.Selector}
}

// Models returns one item per model.
func Models(files []File) []Item {
	items := make([]Item, len(files))
	for i, f := range files {
		items[i] = Item{
			Name:     f.Model,
			Selector: f.Model,
			Search:   f.Model + " " + f.Path,
			Detail:   f.Directory,
		}
	}
	return items
}

// Dirs returns one item per directory, selected as path:dir, which dbt expands to
// every model under it. Detail is the number of models in it.
func Dirs(files []File) []Item {
	return groupItems(files, func(f File) string { return f.Directory })
}

// Layers returns one item per top-level folder in each model path (models/staging, models/marts),
// selected as path:folder. dbt's project-structure guide calls these layers.
func Layers(files []File) []Item {
	return groupItems(files, func(f File) string {
		root := f.Root
		if root == "" { // not from FindFiles: take the first folder as the model path
			root, _, _ = strings.Cut(f.Directory, "/")
		}
		rest, under := strings.CutPrefix(f.Directory, root+"/")
		if !under {
			return f.Directory
		}
		top, _, _ := strings.Cut(rest, "/")
		return root + "/" + top
	})
}

// groupItems makes one item per group of files, keyed by group(file) and sorted by it. A group
// that is a model path itself (files directly in models/) is shown as models/* and selects its
// models by name, since path:models would select every model in the project.
func groupItems(files []File, group func(File) string) []Item {
	models := map[string][]string{}
	isRoot := map[string]bool{}
	for _, f := range files {
		g := group(f)
		models[g] = append(models[g], f.Model)
		if f.Root != "" && f.Directory == f.Root {
			isRoot[g] = true
		}
	}
	keys := make([]string, 0, len(models))
	for g := range models {
		keys = append(keys, g)
	}
	sort.Strings(keys)
	items := make([]Item, len(keys))
	for i, g := range keys {
		items[i] = Item{
			Name:     g,
			Selector: "path:" + g,
			Search:   g,
			Detail:   strconv.Itoa(len(models[g])),
			Models:   models[g],
		}
		if isRoot[g] {
			items[i].Name = g + "/*"
			items[i].ByName = true
		}
	}
	return items
}

// ExactItem finds the item whose name is exactly arg (ignoring case and a trailing slash).
func ExactItem(items []Item, arg string) (Item, bool) {
	arg = strings.TrimRight(strings.ReplaceAll(filepath.ToSlash(arg), `\`, "/"), "/")
	for _, it := range items {
		if strings.EqualFold(it.Name, arg) {
			return it, true
		}
	}
	return Item{}, false
}

// FilterItems keeps the items whose search text contains filter (ignoring case, with * as a wildcard).
func FilterItems(items []Item, filter string) []Item {
	filter = strings.ReplaceAll(filepath.ToSlash(filter), `\`, "/")
	var kept []Item
	for _, it := range items {
		if textmatch.Contains(it.Search, filter) {
			kept = append(kept, it)
		}
	}
	return kept
}
