// freshness.go - `ezdbt freshness`: choose dbt sources and check how fresh their data is. dbt looks
// up the newest loaded_at_field value in each table and compares its age with the source's
// warn_after / error_after thresholds. Runs `dbt source freshness`, which every dbt version has.
//
//	ezdbt freshness                 pick from every source
//	ezdbt freshness cdp_prod__star  check that source straight away
//	ezdbt freshness star            pick from sources whose name or file contains "star"
//	ezdbt freshness --tables claim  pick single tables whose name contains "claim"
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// freshnessRequest is one `dbt source freshness`: what was chosen and the options that go with it.
type freshnessRequest struct {
	selectors []string // source:name, or source:name.table with --tables
	exclude   string
	target    string
}

// args is the dbt source freshness command line.
func (r freshnessRequest) args() []string {
	args := []string{"source", "freshness", "--select", strings.Join(r.selectors, " ")}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the source tables to check.
func (r freshnessRequest) listArgs() []string {
	args := []string{"ls", "--select", strings.Join(r.selectors, " "), "--resource-type", "source"}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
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

// describe summarises freshness config for a set of tables, e.g. "warn/error set" or "loaded_at_field only".
func describeFreshness(configs []freshnessConfig) string {
	withThreshold, withLoadedAt := 0, 0
	for _, c := range configs {
		if c.off {
			continue
		}
		if c.threshold && c.loadedAt {
			withThreshold++
		} else if c.loadedAt {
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
		case strings.HasPrefix(trimmed, "loaded_at_field:"):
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
		paths = modelPaths(string(data))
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

// freshnessResult is one table's outcome in dbt's sources.json.
type freshnessResult struct {
	UniqueID string  `json:"unique_id"`
	Status   string  `json:"status"`
	AgeSecs  float64 `json:"max_loaded_at_time_ago_in_s"`
	Error    string  `json:"error"`
}

// readFreshnessResults reads sources.json, returning nothing if it's missing or older than since
// (so a previous run's results are never shown as this one's).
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
	return doc.Results
}

// sourceTableName turns "source.project.src.table" into "src.table".
func sourceTableName(uniqueID string) string {
	parts := strings.Split(uniqueID, ".")
	if len(parts) >= 4 {
		return strings.Join(parts[2:], ".")
	}
	return uniqueID
}

// age renders a number of seconds as "45m", "3h 20m" or "2d 4h".
func age(secs float64) string {
	d := time.Duration(secs) * time.Second
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}

// targetDir is where dbt writes its artifacts: DBT_TARGET_PATH, else target-path in dbt_project.yml, else target.
func targetDir(projectDir string) string {
	dir := os.Getenv("DBT_TARGET_PATH")
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); dir == "" && err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if rest, ok := strings.CutPrefix(line, "target-path:"); ok {
				if i := strings.Index(rest, " #"); i >= 0 {
					rest = rest[:i]
				}
				dir = strings.Trim(strings.TrimSpace(rest), `"'`)
			}
		}
	}
	if dir == "" {
		dir = "target"
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(projectDir, dir)
	}
	return dir
}

// runFreshness is `ezdbt freshness [source | text-filter] [options]`. Returns the exit code.
func runFreshness(args []string) int {
	fs, o := flagsFor("freshness", "[source | text-filter]")
	var req freshnessRequest
	tables := fs.Bool("tables", false, "pick single source tables instead of whole sources")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "Freshness asks the warehouse for the newest loaded_at_field value in each source table and\n"+
		"compares its age with warn_after / error_after. A table without those thresholds has nothing to be\n"+
		"stale against. Nothing is built; the results are saved to target/sources.json.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	sources, err := findSources(projectDir)
	if err != nil {
		fail("Error: could not read dbt sources. Aborting.", err.Error())
	}
	if len(sources) == 0 {
		fail("Error: no sources found in the project's YAML. Aborting.",
			"Sources are declared under a top-level sources: key in a .yml file in your models folder.")
	}

	// one row per source, or with --tables one row per source table
	var items []pickItem
	singular, plural, headers := "source", "sources", []string{"Source", "Tables", "Freshness", "File"}
	if *tables {
		singular, plural, headers = "source table", "source tables", []string{"Source table", "Freshness", "File"}
	}
	for _, s := range sources {
		configs := make([]freshnessConfig, len(s.tables))
		for i, t := range s.tables {
			configs[i] = s.tableFreshness(t)
			if *tables {
				full := s.name + "." + t.name
				items = append(items, pickItem{
					name:     full,
					selector: "source:" + full,
					search:   full + " " + s.path,
					cells:    []cell{{text: full}, {text: describeFreshness(configs[i : i+1]), color: "Cyan"}, {text: s.path, color: "DarkGray"}},
				})
			}
		}
		if !*tables {
			items = append(items, pickItem{
				name:     s.name,
				selector: "source:" + s.name,
				search:   s.name + " " + s.path,
				cells: []cell{{text: s.name}, {text: strconv.Itoa(len(s.tables)), color: "DarkGray"},
					{text: describeFreshness(configs), color: "Cyan"}, {text: s.path, color: "DarkGray"}},
			})
		}
	}

	// an exact name is checked straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := exactItem(items, pos[0]); found {
			req.selectors = []string{it.selector}
		} else if items = filterItems(items, pos[0]); len(items) == 0 {
			fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		if len(items) > 100 {
			say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(items), plural))
		}
		rows := make([][]cell, len(items))
		for i, it := range items {
			rows[i] = it.cells
		}
		table("Available "+plural, headers, rows, true)
		fmt.Println()
		say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := prompt("Select " + plural + " to check by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := resolveSelection(expandAllSelection(line, len(items)), len(items))
		if reason != "" {
			say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			req.selectors = append(req.selectors, items[id-1].selector)
		}
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, got := prompt("Input 'y' to check freshness, 'l' to list the source tables first (dbt ls), or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			say("DarkGray", "Quit.")
			return 0
		}
	case "l":
		fmt.Println()
		return exitCode(runDbt(req.listArgs()...))
	case "q":
		say("DarkGray", "Quit.")
		return 0
	default:
		say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	started := time.Now().Add(-time.Second)
	succeeded := runDbt(req.args()...)

	// summarise dbt's results: a count per status, then a row for everything that didn't pass
	results := readFreshnessResults(filepath.Join(targetDir(projectDir), "sources.json"), started)
	if len(results) > 0 {
		rank := map[string]int{"runtime error": 0, "error": 1, "warn": 2, "pass": 3}
		sort.SliceStable(results, func(i, j int) bool { return rank[results[i].Status] < rank[results[j].Status] })
		counts := map[string]int{}
		var rows [][]cell
		for _, r := range results {
			counts[r.Status]++
			if r.Status == "pass" {
				continue
			}
			color, detail := "Yellow", "last loaded "+age(r.AgeSecs)+" ago"
			if r.Status != "warn" {
				color = "Red"
			}
			if r.Status == "runtime error" {
				detail = truncate(strings.TrimSpace(r.Error), 80)
			}
			rows = append(rows, []cell{{text: r.Status, color: color}, {text: sourceTableName(r.UniqueID)}, {text: detail, color: "DarkGray"}})
		}
		table("Needs attention", []string{"Status", "Source table", "Detail"}, rows, false)
		fmt.Println()
		var summary []string
		for _, s := range []string{"pass", "warn", "error", "runtime error"} {
			if counts[s] > 0 {
				summary = append(summary, fmt.Sprintf("%d %s", counts[s], s))
			}
		}
		say("Gray", fmt.Sprintf("%d source tables checked: %s", len(results), strings.Join(summary, ", ")))
	}

	fmt.Println()
	if !succeeded {
		say("Red", "Some source tables are past their error_after threshold, or couldn't be checked (see above).")
		fmt.Println("Stale data usually means the load feeding that source hasn't run; check its loaded_at_field is right too.")
		return 1
	}
	if len(results) == 0 {
		say("Yellow", "No freshness results found in target/sources.json. dbt only checks tables that have a")
		say("Yellow", "loaded_at_field plus a warn_after or error_after on the source or table.")
		return 0
	}
	say("Green", "Freshness check complete.")
	return 0
}
