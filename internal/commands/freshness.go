// freshness.go - `ezdbt freshness`: choose dbt sources (and, on dbt v2, models) and check how fresh
// their data is. dbt finds the newest data in each one (its loaded_at_field / loaded_at_query, or
// the warehouse's last-modified time) and compares its age with the warn_after / error_after
// thresholds. On dbt v2 (dbt.MajorVersion) this runs `dbt freshness`; on v1 (or if the version
// can't be told) it runs `dbt source freshness`, which checks sources only.
//
//	ezdbt freshness                 pick from every source, plus models with freshness on dbt v2
//	ezdbt freshness cdp_prod__star  check that source straight away
//	ezdbt freshness star            pick from sources and models whose name or file contains "star"
//	ezdbt freshness --tables claim  pick single source tables whose name contains "claim"
//	ezdbt freshness --type model    pick from models only (dbt v2)
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
//
// The picker is one table with a Type column:
//   - Sources come from the sources: YAML under model-paths (read by hand), each showing its
//     freshness config: "warn/error set", "loaded_at_field only" (nothing to be stale against) or
//     "not configured". A warn_after / error_after without a loaded_at_field counts as set (dbt
//     then uses the warehouse's last-modified time).
//   - Models (v2 only) come from dbt ls --resource-type model --output json, so freshness set in
//     model YAML, dbt_project.yml (+freshness) or config() is all found. Only models with a
//     warn_after or error_after are listed, with their thresholds (warn 24h, error 2d);
//     build_after alone doesn't count, it's for dbt State scheduling.
//
// Afterwards it reads target/freshness.json (v2) or target/sources.json (v1) and lists everything
// that warned or errored, with how long since it loaded.
package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// freshnessRequest is one `dbt freshness` (v2) or `dbt source freshness` (v1): what was chosen and
// the options that go with it.
type freshnessRequest struct {
	selectors []string // source:name, source:name.table with --tables, or a model name (v2)
	exclude   string
	target    string
	v2        bool
}

// args is the dbt freshness command line.
func (r freshnessRequest) args() []string {
	args := []string{"source", "freshness"}
	if r.v2 {
		args = []string{"freshness"}
	}
	args = append(args, "--select", strings.Join(r.selectors, " "))
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing what would be checked.
func (r freshnessRequest) listArgs() []string {
	args := []string{"ls", "--select", strings.Join(r.selectors, " "), "--resource-type", "source"}
	if r.v2 {
		args = append(args, "--resource-type", "model")
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// resultsFile is where dbt writes this command's results in the target folder.
func (r freshnessRequest) resultsFile() string {
	if r.v2 {
		return "freshness.json"
	}
	return "sources.json"
}

// freshnessConfig is what a source or table's YAML says about freshness.
type freshnessConfig struct {
	loadedAt  bool // has a loaded_at_field
	threshold bool // has a warn_after or error_after
	off       bool // freshness: null
}

// sourceTable is one table of a source, with its own freshness config (on top of the source's).
type sourceTable struct {
	name string
	freshnessConfig
}

// sourceDef is a source found in the project's YAML.
type sourceDef struct {
	name, path string
	freshnessConfig
	tables []sourceTable
}

// tableFreshness is what applies to a table: its own config, falling back to its source's.
func (s sourceDef) tableFreshness(t sourceTable) freshnessConfig {
	return freshnessConfig{
		loadedAt:  t.loadedAt || s.loadedAt,
		threshold: t.threshold || s.threshold,
		off:       t.off,
	}
}

// describeFreshness summarises freshness config for a set of tables, e.g. "warn/error set" or
// "loaded_at_field only". A threshold is enough: without a loaded_at_field, dbt uses the
// warehouse's last-modified time where the adapter supports it.
func describeFreshness(configs []freshnessConfig) string {
	withThreshold, withLoadedAt := 0, 0
	for _, c := range configs {
		switch {
		case c.off:
		case c.threshold:
			withThreshold++
		case c.loadedAt:
			withLoadedAt++
		}
	}
	switch {
	case len(configs) == 0:
		return ""
	case withThreshold == len(configs):
		return "warn/error set"
	case withThreshold > 0:
		return fmt.Sprintf("warn/error on %d of %d", withThreshold, len(configs))
	case withLoadedAt > 0:
		return "loaded_at_field only"
	}
	return "not configured"
}

// yamlSources finds the sources (and their tables) under a top-level sources: key in YAML content,
// noting where loaded_at_field, warn_after / error_after and freshness: null appear.
func yamlSources(content, path string) []sourceDef {
	var defs []sourceDef
	in, inTables := false, false
	srcIndent, tblIndent := -1, -1
	var src *sourceDef
	var tbl *sourceTable
	flush := func() {
		if src != nil {
			defs = append(defs, *src)
		}
		src, tbl = nil, nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			flush()
			in, inTables, srcIndent = strings.HasPrefix(trimmed, "sources:"), false, -1
			continue
		}
		if !in {
			continue
		}
		name, isItem := strings.CutPrefix(trimmed, "- name:")
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		switch {
		case isItem && (srcIndent == -1 || indent == srcIndent):
			flush()
			src, srcIndent, inTables, tblIndent = &sourceDef{name: name, path: path}, indent, false, -1
			continue
		case src == nil:
			continue
		case indent == srcIndent+2 && !strings.HasPrefix(trimmed, "-"):
			// a property of the source; tables: starts its table list, anything else ends it
			inTables, tbl = strings.HasPrefix(trimmed, "tables:"), nil
			if inTables {
				continue
			}
		case inTables && isItem && (tblIndent == -1 || indent == tblIndent):
			tblIndent = indent
			src.tables = append(src.tables, sourceTable{name: name})
			tbl = &src.tables[len(src.tables)-1]
			continue
		}
		cfg := &src.freshnessConfig
		if inTables && tbl != nil && indent > tblIndent {
			cfg = &tbl.freshnessConfig
		}
		switch {
		case strings.HasPrefix(trimmed, "loaded_at_field:"), strings.HasPrefix(trimmed, "loaded_at_query:"):
			cfg.loadedAt = true
		case strings.HasPrefix(trimmed, "warn_after:"), strings.HasPrefix(trimmed, "error_after:"):
			cfg.threshold = true
		case strings.HasPrefix(trimmed, "freshness:"):
			if v := strings.TrimSpace(strings.TrimPrefix(trimmed, "freshness:")); v == "null" || v == "~" || v == "none" {
				cfg.off = true
			}
		}
	}
	flush()
	return defs
}

// findSources finds every source declared in YAML under the project's model-paths, sorted by name.
func findSources(projectDir string) ([]sourceDef, error) {
	paths := []string{"models"}
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = dbt.ModelPaths(string(data))
	}
	var defs []sourceDef
	for _, p := range paths {
		err := filepath.WalkDir(filepath.Join(projectDir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if ext := strings.ToLower(filepath.Ext(path)); ext != ".yml" && ext != ".yaml" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(projectDir, path)
			defs = append(defs, yamlSources(string(data), filepath.ToSlash(rel))...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(defs, func(i, j int) bool { return strings.ToLower(defs[i].name) < strings.ToLower(defs[j].name) })
	return defs, nil
}

// freshnessRule is a warn_after or error_after: {count: 12, period: hour}. dbt fills in unset ones
// with a null count and period.
type freshnessRule struct {
	Count  *float64 `json:"count"`
	Period string   `json:"period"`
}

func (r *freshnessRule) set() bool {
	return r != nil && r.Count != nil && *r.Count > 0 && r.Period != ""
}

// short renders the rule as "12h", "30m" or "2d".
func (r *freshnessRule) short() string {
	return strconv.FormatFloat(*r.Count, 'f', -1, 64) + strings.ToLower(r.Period[:1])
}

// freshnessModel is a model with warn_after or error_after configured, as dbt ls reported it.
type freshnessModel struct {
	name, path, rules string // rules is e.g. "warn 24h, error 48h"
}

// parseFreshnessModels picks the models with a freshness threshold out of
// `dbt ls --resource-type model --output json`. build_after (dbt State scheduling) isn't a
// threshold, so models with only that are left out. listed counts every model dbt listed and
// configs how many of those came with their config; other is everything that wasn't a model, to
// show if dbt failed.
func parseFreshnessModels(out string) (models []freshnessModel, listed, configs int, other []string) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var n struct {
			Type   string `json:"resource_type"`
			Name   string `json:"name"`
			Path   string `json:"original_file_path"`
			Config *struct {
				Freshness *struct {
					Warn  *freshnessRule `json:"warn_after"`
					Error *freshnessRule `json:"error_after"`
				} `json:"freshness"`
			} `json:"config"`
		}
		text, ok := listJSON(line)
		if !ok || json.Unmarshal([]byte(text), &n) != nil || n.Type != "model" || n.Name == "" {
			other = append(other, line)
			continue
		}
		listed++
		if n.Config == nil {
			continue
		}
		configs++
		if f := n.Config.Freshness; f != nil && (f.Warn.set() || f.Error.set()) {
			var rules []string
			if f.Warn.set() {
				rules = append(rules, "warn "+f.Warn.short())
			}
			if f.Error.set() {
				rules = append(rules, "error "+f.Error.short())
			}
			models = append(models, freshnessModel{n.Name, n.Path, strings.Join(rules, ", ")})
		}
	}
	sort.Slice(models, func(i, j int) bool { return strings.ToLower(models[i].name) < strings.ToLower(models[j].name) })
	return models, listed, configs, other
}

// freshnessResult is one source table's or model's outcome in dbt's freshness.json (v2) or
// sources.json (v1, sources only).
type freshnessResult struct {
	UniqueID     string  `json:"unique_id"`
	ResourceType string  `json:"resource_type"`
	Status       string  `json:"status"`
	AgeSecs      float64 `json:"max_loaded_at_time_ago_in_s"`
	Error        string  `json:"error"`
	Message      string  `json:"message"`
}

// readFreshnessResults reads freshness.json or sources.json, returning nothing if it's missing or
// older than since (so a previous run's results are never shown as this one's). Statuses are
// lower-cased ("Pass" in freshness.json, "pass" in sources.json) and resource types filled in.
func readFreshnessResults(path string, since time.Time) []freshnessResult {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(since) {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Results []freshnessResult `json:"results"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	for i, r := range doc.Results {
		doc.Results[i].Status = strings.ToLower(r.Status)
		if r.ResourceType == "" {
			doc.Results[i].ResourceType, _, _ = strings.Cut(r.UniqueID, ".")
		}
	}
	return doc.Results
}

// resultName turns "source.project.src.table" into "src.table" and "model.project.name" into "name".
func resultName(uniqueID string) string {
	if parts := strings.Split(uniqueID, "."); len(parts) >= 3 {
		return strings.Join(parts[2:], ".")
	}
	return uniqueID
}

// RunFreshness is `ezdbt freshness [source | model | text-filter] [options]`. Returns the exit code.
func RunFreshness(args []string) int {
	fs, o := flagsFor("freshness", "[source | model | text-filter]")
	var req freshnessRequest
	tables := fs.Bool("tables", false, "pick single source tables instead of whole sources")
	typeList := fs.String("type", "", "only list sources or models (source, model); models need dbt v2")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	wantSources, wantModels := *typeList == "", *typeList == ""
	for _, t := range resourceTypes(*typeList) {
		switch t {
		case "source":
			wantSources = true
		case "model":
			wantModels = true
		default:
			ui.Fail(fmt.Sprintf("Error: --type %s isn't checked for freshness. Aborting.", t),
				"Use --type source, --type model, or leave it off for both.")
		}
	}
	preflight()
	showTip(*o, "Freshness finds the newest data in each source table (and, on dbt v2, each model with freshness\n"+
		"configured) and compares its age with warn_after / error_after. dbt uses loaded_at_field or\n"+
		"loaded_at_query if set, otherwise the warehouse's last-modified time. Nothing is built.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	switch major := dbt.MajorVersion(); {
	case major >= 2:
		req.v2 = true
		ui.Say("DarkGray", fmt.Sprintf("dbt v%d: using dbt freshness, which checks sources and models.", major))
	case major == 1:
		ui.Say("DarkGray", "dbt v1: using dbt source freshness, which checks sources only.")
	default:
		ui.Say("DarkGray", "Couldn't tell the dbt version from dbt --version, so using dbt source freshness (sources only).")
	}
	if !req.v2 {
		if !wantSources {
			ui.Fail("Error: checking models' freshness needs dbt v2 (dbt freshness). Aborting.",
				"dbt v1's dbt source freshness only checks sources. Check your version with: dbt --version")
		}
		wantModels = false
	}

	var items []dbt.Item
	typeCell := func(t string) ui.Cell { return ui.Cell{Text: t, Color: listTypeColor[t]} }

	// one row per source, or with --tables one row per source table
	if wantSources {
		sources, err := findSources(projectDir)
		if err != nil {
			ui.Fail("Error: could not read dbt sources. Aborting.", err.Error())
		}
		for _, s := range sources {
			configs := make([]freshnessConfig, len(s.tables))
			for i, t := range s.tables {
				configs[i] = s.tableFreshness(t)
				if *tables {
					full := s.name + "." + t.name
					items = append(items, dbt.Item{
						Name:     full,
						Selector: "source:" + full,
						Search:   full + " " + s.path,
						Detail: []ui.Cell{typeCell("source"), {Text: full},
							{Text: describeFreshness(configs[i : i+1]), Color: "Cyan"}, {Text: s.path, Color: "DarkGray"}},
					})
				}
			}
			if !*tables {
				items = append(items, dbt.Item{
					Name:     s.name,
					Selector: "source:" + s.name,
					Search:   s.name + " " + s.path,
					Detail: []ui.Cell{typeCell("source"), {Text: s.name}, {Text: strconv.Itoa(len(s.tables)), Color: "DarkGray"},
						{Text: describeFreshness(configs), Color: "Cyan"}, {Text: s.path, Color: "DarkGray"}},
				})
			}
		}
	}

	// models come from dbt itself, since their freshness can be set in YAML, dbt_project.yml or config()
	if wantModels {
		lsArgs := []string{"ls", "--resource-type", "model", "--output", "json"}
		if req.target != "" {
			lsArgs = append(lsArgs, "--target", req.target)
		}
		ui.Say("DarkGray", "Finding models with freshness configured: "+ui.DisplayCommand(lsArgs))
		out, exit := dbt.DbtCode(lsArgs...)
		models, listed, configs, other := parseFreshnessModels(out)
		switch {
		case exit != 0:
			fmt.Println()
			for _, line := range other {
				fmt.Println(line)
			}
			ui.Say("Yellow", "dbt ls failed (see above), so no models are listed.")
		case listed > 0 && configs == 0:
			ui.Say("Yellow", "dbt ls didn't include the models' config, so models can't be listed.")
		}
		for _, m := range models {
			cells := []ui.Cell{typeCell("model"), {Text: m.name}}
			if !*tables {
				cells = append(cells, ui.Cell{})
			}
			items = append(items, dbt.Item{
				Name:     m.name,
				Selector: m.name,
				Search:   m.name + " " + m.path,
				Detail:   append(cells, ui.Cell{Text: m.rules, Color: "Cyan"}, ui.Cell{Text: m.path, Color: "DarkGray"}),
			})
		}
	}

	if len(items) == 0 {
		switch {
		case !wantSources:
			ui.Fail("Error: no models have freshness configured. Aborting.",
				"Give a model a freshness: block with warn_after or error_after in its config.")
		case wantModels:
			ui.Fail("Error: no sources or models with freshness found. Aborting.",
				"Sources are declared under a top-level sources: key in a .yml file in your models folder.")
		}
		ui.Fail("Error: no sources found in the project's YAML. Aborting.",
			"Sources are declared under a top-level sources: key in a .yml file in your models folder.")
	}

	singular, plural, headers := "source", "sources", []string{"Type", "Name", "Tables", "Freshness", "File"}
	if wantModels {
		singular, plural = "source or model", "sources and models"
	}
	if *tables {
		singular, plural, headers = "source table", "source tables", []string{"Type", "Name", "Freshness", "File"}
		if wantModels {
			singular, plural = "source table or model", "source tables and models"
		}
	}

	// an exact name is checked straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := dbt.ExactItem(items, pos[0]); found {
			req.selectors = []string{it.Selector}
		} else if items = dbt.FilterItems(items, pos[0]); len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		if len(items) > 100 {
			ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(items), plural))
		}
		rows := make([][]ui.Cell, len(items))
		for i, it := range items {
			rows[i] = it.cells
		}
		ui.Table("Available "+plural, headers, rows, true)
		fmt.Println()
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := ui.Prompt("Select " + plural + " to check by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := ui.ResolveSelection(ui.ExpandAllSelection(line, len(items)), len(items))
		if reason != "" {
			ui.Say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			ui.Say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			req.selectors = append(req.selectors, items[id-1].Selector)
		}
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, got := ui.Prompt("Input 'y' to check freshness, 'l' to list what will be checked first (dbt ls), or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case "l":
		fmt.Println()
		return exitCode(dbt.RunDbt(req.listArgs()...))
	case "q":
		ui.Say("DarkGray", "Quit.")
		return 0
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	started := time.Now().Add(-time.Second)
	succeeded := dbt.RunDbt(req.args()...)

	// summarise dbt's results: a count per status, then a row for everything that didn't pass
	resultsPath := filepath.Join(dbt.TargetDir(projectDir), req.resultsFile())
	results := readFreshnessResults(resultsPath, started)
	if len(results) > 0 {
		rank := map[string]int{"runtime error": 0, "error": 1, "warn": 2, "pass": 3}
		sort.SliceStable(results, func(i, j int) bool { return rank[results[i].Status] < rank[results[j].Status] })
		counts := map[string]int{}
		var rows [][]ui.Cell
		for _, r := range results {
			counts[r.Status]++
			if r.Status == "pass" {
				continue
			}
			color, detail := "Yellow", "last loaded "+ui.Age(r.AgeSecs)+" ago"
			if r.Status != "warn" {
				color = "Red"
			}
			if r.Status != "warn" && r.Status != "error" {
				msg := r.Error
				if msg == "" {
					msg = r.Message
				}
				detail = ui.Truncate(strings.TrimSpace(msg), 80)
			}
			rows = append(rows, []ui.Cell{{Text: r.Status, Color: color}, typeCell(r.ResourceType),
				{Text: resultName(r.UniqueID)}, {Text: detail, Color: "DarkGray"}})
		}
		ui.Table("Needs attention", []string{"Status", "Type", "Name", "Detail"}, rows, false)
		fmt.Println()
		var summary []string
		for _, s := range []string{"pass", "warn", "error", "runtime error"} {
			if counts[s] > 0 {
				summary = append(summary, fmt.Sprintf("%d %s", counts[s], s))
				delete(counts, s)
			}
		}
		var others []string
		for s := range counts {
			others = append(others, s)
		}
		sort.Strings(others)
		for _, s := range others {
			summary = append(summary, fmt.Sprintf("%d %s", counts[s], s))
		}
		ui.Say("Gray", fmt.Sprintf("%d checked: %s", len(results), strings.Join(summary, ", ")))
	}

	fmt.Println()
	if !succeeded {
		ui.Say("Red", "Some sources or models are past their error_after threshold, or couldn't be checked (see above).")
		fmt.Println("Stale data usually means the load feeding it hasn't run (or, for a model, it hasn't been rebuilt).")
		fmt.Println("Check its loaded_at_field / loaded_at_query is right too.")
		return 1
	}
	if len(results) == 0 {
		ui.Say("Yellow", "No freshness results found in "+resultsPath+".")
		if req.v2 {
			ui.Say("Yellow", "dbt only checks sources and models with a warn_after or error_after set (on the source, table,")
			ui.Say("Yellow", "model, or a folder in dbt_project.yml).")
		} else {
			ui.Say("Yellow", "dbt only checks source tables with a warn_after or error_after set on the table or its source.")
		}
		return 0
	}
	ui.Say("Green", "Freshness check complete.")
	return 0
}
