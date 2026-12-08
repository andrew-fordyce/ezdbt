// show.go - `ezdbt show`: choose one SQL model, analysis, or a test that failed or warned in the last
// dbt command, and preview its rows in the terminal. For a test, those are the rows that made it
// fail. On dbt v2, --info picks a view of the dbt Information Schema to query instead.
//
//	ezdbt show                        pick from failed tests, SQL models and analyses
//	ezdbt show stg_orders             preview that model straight away (after confirming)
//	ezdbt show orders                 pick from those whose name or path contains "orders"
//	ezdbt show stg_orders --limit 20  20 rows instead of dbt's 5
//	ezdbt show --info                 pick an Information Schema view to query (dbt v2)
//	ezdbt show --info models          query that view straight away
//
// Also: --target X (a different profiles.yml target). Every dbt show gets --no-write-json, so a
// preview leaves the last command's run_results.json alone: the failed tests are read from it, and
// so is dbt retry.
package main

import (
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// showRequest is one `dbt show`: a node to preview, an --inline query, or an --info view.
type showRequest struct {
	selector string // the model, analysis or test to preview
	inline   string // a query to run instead (builtSQL)
	info     string // an Information Schema view to query instead (dbt v2)
	limit    int    // rows to show; 0 leaves dbt's default of 5
	target   string
}

// args is the dbt show command line.
func (r showRequest) args() []string {
	var args []string
	switch {
	case r.info != "":
		args = []string{"show", "--info", r.info}
	case r.inline != "":
		args = []string{"show", "--inline", r.inline}
	default:
		args = []string{"show", "--select", r.selector}
	}
	if r.limit > 0 {
		args = append(args, "--limit", strconv.Itoa(r.limit))
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return append(args, "--no-write-json")
}

// builtSQL is the --inline query that reads what a model last built in the target, where
// dbt show --select always runs the model's own SQL from scratch.
func builtSQL(model string) string {
	return "select * from {{ ref('" + model + "') }}"
}

// failedTests are the data tests that failed or warned in these results, to pick from: dbt show
// runs a test's query, which returns the rows that made it fail. Unit tests are left out: they
// compare against expected rows instead, so there are no failing rows to show.
func (rr runResults) failedTests() []pickItem {
	var items []pickItem
	for _, r := range rr.Results {
		kind, name := nodeName(r.UniqueID)
		if kind != "test" || (r.Status != "fail" && r.Status != "warn") {
			continue
		}
		color := "Red"
		if r.Status == "warn" {
			color = "Yellow"
		}
		detail := r.Status
		if message := strings.Join(strings.Fields(r.Message), " "); message != "" {
			detail += ": " + message
		}
		items = append(items, pickItem{
			name:     name,
			selector: name,
			search:   name,
			kind:     "test",
			cells:    []cell{{text: "test", color: color}, {text: name}, {text: truncate(detail, 70), color: "DarkGray"}},
		})
	}
	return items
}

// findAnalyses finds the .sql files under the project's analysis-paths. Unlike model-paths there's
// no default: without the setting, dbt treats no files as analyses.
func findAnalyses(projectDir string) ([]dbtFile, error) {
	data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml"))
	if err != nil {
		return nil, nil
	}
	var files []dbtFile
	for _, p := range projectPaths(string(data), "analysis-paths", "") {
		if p == "" {
			continue
		}
		err := filepath.WalkDir(filepath.Join(projectDir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".sql") {
				return nil
			}
			rel, _ := filepath.Rel(projectDir, path)
			rel = filepath.ToSlash(rel)
			files = append(files, dbtFile{
				Path:      rel,
				Name:      d.Name(),
				Directory: pathpkg.Dir(rel),
				Model:     strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// showList is what `ezdbt show` picks from: the failed tests first, since seeing why one failed is
// the usual reason to come here straight after a run, then SQL models, then analyses.
func showList(tests []pickItem, models, analyses []dbtFile) []pickItem {
	items := append([]pickItem(nil), tests...)
	add := func(kind string, files []dbtFile) {
		for _, f := range files {
			items = append(items, pickItem{
				name:     f.Model,
				selector: f.Model,
				search:   f.Model + " " + f.Path,
				kind:     kind,
				cells:    []cell{{text: kind, color: listTypeColor[kind]}, {text: f.Model}, {text: f.Directory, color: "DarkGray"}},
			})
		}
	}
	add("model", models)
	add("analysis", analyses)
	return items
}

// infoViews are the views of the dbt Information Schema (version 1) that --info can query:
// namespace, name and what each holds, from docs.getdbt.com/reference/info-schema. The dbt_rt
// views hold what happened in runs rather than what the project defines.
var infoViews = [][3]string{
	{"dbt", "models", "all models: materialization, relation, config, tags, SQL"},
	{"dbt", "sources", "all sources: relation, loader, loaded_at_field"},
	{"dbt", "seeds", "all seeds"},
	{"dbt", "snapshots", "all snapshots"},
	{"dbt", "analyses", "all analyses"},
	{"dbt", "data_tests", "all data tests (generic and singular): model, column, severity"},
	{"dbt", "unit_tests", "all unit tests: model, given, expect"},
	{"dbt", "macros", "all macros: arguments, description, SQL"},
	{"dbt", "functions", "all user-defined functions"},
	{"dbt", "hooks", "on-run-start and on-run-end hooks"},
	{"dbt", "checks", "all checks"},
	{"dbt", "dag_nodes", "every node in the DAG, with its resource type"},
	{"dbt", "edges", "DAG edges: one row per parent -> child"},
	{"dbt", "node_columns", "each node's columns: name, declared type, description"},
	{"dbt", "column_lineage", "column-level lineage (needs --static-analysis strict)"},
	{"dbt", "project", "the project: name, dbt version, adapter, git branch"},
	{"dbt", "packages", "installed packages, one row per package"},
	{"dbt", "project_vars", "project variables, one row per scope and name"},
	{"dbt", "project_env_vars", "environment variables the project uses"},
	{"dbt", "groups", "all groups and their owners"},
	{"dbt", "exposures", "all exposures: type, owner, url"},
	{"dbt", "docs_blocks", "all docs blocks"},
	{"dbt", "metrics", "all metrics"},
	{"dbt", "saved_queries", "all saved queries"},
	{"dbt", "semantic_models", "all semantic models"},
	{"dbt", "semantic_entities", "semantic model entities"},
	{"dbt", "semantic_measures", "semantic model measures"},
	{"dbt", "semantic_dimensions", "semantic model dimensions"},
	{"dbt", "time_spines", "time spine definitions"},
	{"dbt_rt", "invocations", "one row per dbt invocation"},
	{"dbt_rt", "run_results", "each node's result in each invocation"},
	{"dbt_rt", "run_results_latest", "each node's most recent result"},
	{"dbt_rt", "freshness", "freshness results for sources and models"},
	{"dbt_rt", "relations", "warehouse catalog data per relation (needs --write-catalog)"},
	{"dbt_rt", "adapter_queries", "the queries dbt sent to the warehouse"},
}

// infoItems is the --info pick list.
func infoItems() []pickItem {
	items := make([]pickItem, len(infoViews))
	for i, v := range infoViews {
		namespace, name, holds := v[0], v[1], v[2]
		color := "DarkGray"
		if namespace == "dbt_rt" {
			color = "Magenta"
		}
		items[i] = pickItem{
			name:     name,
			selector: name,
			search:   namespace + "." + name + " " + holds,
			cells:    []cell{{text: name}, {text: namespace, color: color}, {text: holds, color: "DarkGray"}},
		}
	}
	return items
}

// pickOne shows items as a table, then note (if any), and asks for one ID. ok is false when the
// person quit or the input was wrong; code is then the exit code to return.
func pickOne(title string, headers []string, items []pickItem, note, question string) (picked pickItem, ok bool, code int) {
	rows := make([][]cell, len(items))
	for i, it := range items {
		rows[i] = it.cells
	}
	table(title, headers, rows, true)
	if note != "" {
		say("DarkGray", note)
	}
	fmt.Println()
	line, got := prompt(question)
	line = strings.TrimSpace(line)
	if !got || line == "" || strings.EqualFold(line, "q") {
		say("DarkGray", "Quit.")
		return pickItem{}, false, 0
	}
	ids, reason := resolveSelection(line, len(items))
	switch {
	case reason != "":
		say("Red", "Error: "+reason)
		return pickItem{}, false, 1
	case len(ids) != 1:
		say("Red", "Error: dbt show previews one thing at a time; choose a single ID.")
		return pickItem{}, false, 1
	}
	return items[ids[0]-1], true, 0
}

// runShow is `ezdbt show [model | test | analysis | text-filter] [options]`. Returns the exit code.
func runShow(args []string) int {
	// --info is dbt v2 only, so on v1 it's left out of --help and the tip (0 = can't tell: offer it)
	major := dbtMajorVersion()
	fs, o := flagsFor("show", "[model | test | analysis | text-filter]")
	var req showRequest
	infoHelp := "pick a dbt Information Schema view to query instead: project metadata, not the warehouse (dbt v2)"
	if major == 1 {
		infoHelp = ""
	}
	info := fs.Bool("info", false, infoHelp)
	fs.IntVar(&req.limit, "limit", 0, "rows to show (dbt's default is 5)")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	if req.limit < 0 {
		say("Red", "Error: --limit must be a positive number.")
		return 2
	}
	preflight()
	if *info {
		requireV2(major, "show --info")
		showTip(*o, "--info queries a view of the dbt Information Schema: your project's models, sources, tests,\n"+
			"macros, lineage and more as tables, read from local metadata without touching the warehouse.\n"+
			"Add --limit N for more than 5 rows.")
	} else {
		tip := "dbt show runs one model's SQL in your target and prints the first rows (5, or --limit N). It\n" +
			"runs the SQL from scratch: 't' at the prompt reads the table the model last built instead. Tests\n" +
			"that failed in the last run come first, to see the rows that made them fail; --no-write-json\n" +
			"keeps that run's results in place for the next show, and for ezdbt retry."
		if major != 1 {
			tip += "\nOn dbt v2, --info queries the dbt Information Schema (your project's metadata) instead."
		}
		showTip(*o, tip)
	}

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	if *info {
		return showInfo(req, pos, projectDir, inProjectRoot)
	}

	// dbt show can't run Python models, so they're left out of the list (but recognised if named)
	files, err := findDbtFiles(projectDir)
	if err != nil {
		fail("Error: could not read dbt models. Aborting.", err.Error())
	}
	var models []dbtFile
	python := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f.Name, ".py") {
			python[strings.ToLower(f.Model)] = f.Model
		} else {
			models = append(models, f)
		}
	}
	analyses, err := findAnalyses(projectDir)
	if err != nil {
		fail("Error: could not read dbt analyses. Aborting.", err.Error())
	}
	var tests []pickItem
	testsNote := ""
	if rr, found := readRunResults(filepath.Join(targetDir(projectDir), "run_results.json"), time.Time{}); found {
		tests = rr.failedTests()
		testsNote = "The failed tests are from the last dbt command: " + rr.command()
		if at, err := time.Parse(time.RFC3339Nano, rr.Metadata.GeneratedAt); err == nil {
			testsNote += " (" + age(time.Since(at).Seconds()) + " ago)"
		}
		testsNote += "."
	}
	items := showList(tests, models, analyses)
	if len(items) == 0 {
		fail("Error: no SQL models, analyses or failed tests found. Aborting.",
			"dbt show previews SQL models (model-paths), analyses (analysis-paths) and data tests.")
	}

	// an exact name is chosen straight away; any other text narrows the list to pick from
	var picked pickItem
	if len(pos) == 1 {
		if it, found := exactItem(items, pos[0]); found {
			picked = it
		} else if name, isPython := python[strings.ToLower(pos[0])]; isPython {
			built := req
			built.inline = builtSQL(name)
			fail(fmt.Sprintf("Error: %s is a Python model, and dbt show only runs SQL. Aborting.", name),
				"To see the table it last built, run: "+displayCommand(built.args()))
		} else if items = filterItems(items, pos[0]); len(items) == 0 {
			fail(fmt.Sprintf("Error: no model, analysis or failed test matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run without a filter to see everything there is to preview.")
		}
	}

	if picked.selector == "" {
		if len(items) > 100 {
			say("Yellow", fmt.Sprintf("Warning: %d models, analyses and tests listed. Pass text to filter the list.", len(items)))
		}
		note := ""
		for _, it := range items {
			if it.kind == "test" {
				note = testsNote
				break
			}
		}
		if picked, ok, code = pickOne("Available to preview", []string{"Type", "Name", "Directory / result"}, items, note,
			"Select one to preview by ID, or 'q' to quit"); !ok {
			return code
		}
	}
	req.selector = picked.selector

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	on := "your default target"
	if req.target != "" {
		on = "target " + req.target
	}
	question := "Input 'y' to run it on " + on + ", or 'q' to quit"
	if picked.kind == "model" {
		question = "Input 'y' to run its SQL on " + on + ", 't' to read the table it last built instead, or 'q' to quit"
	}
	line, got := prompt(question)
	switch answer := strings.ToLower(strings.TrimSpace(line)); {
	case answer == "" || answer == "y":
		if !got {
			say("DarkGray", "Quit.")
			return 0
		}
	case answer == "t" && picked.kind == "model":
		req.inline = builtSQL(picked.selector)
		fmt.Println()
		say("DarkGray", "Command to execute:")
		say("DarkGray", displayCommand(req.args()))
	case answer == "q":
		say("DarkGray", "Quit.")
		return 0
	default:
		say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !runDbt(req.args()...) {
		fmt.Println()
		say("Red", "dbt show reported errors (see above).")
		switch {
		case req.inline != "":
			fmt.Println("If " + picked.name + " hasn't been built in this target yet, build it first (ezdbt run " + picked.name + "),")
			fmt.Println("or answer 'y' instead of 't' to run its SQL.")
		case picked.kind == "model":
			fmt.Println("dbt show runs the SQL in your target, so the models it refs must be built there already:")
			fmt.Println("ezdbt run " + picked.name + " -u builds it and everything upstream of it.")
		default:
			fmt.Println("dbt show runs the SQL in your target, so the models it refs must be built there already.")
		}
		return 1
	}
	fmt.Println()
	if picked.kind == "test" {
		say("Green", "Those are the rows the test flagged. Fix the data or the model, then test it again.")
	} else {
		say("Green", "Done. dbt show only reads, so nothing in the warehouse changed.")
	}
	return 0
}

// showInfo is `ezdbt show --info [view | text-filter]`: pick a view of the dbt Information Schema
// and query it. It reads local project metadata, not the warehouse, so it runs without asking.
// Returns the exit code.
func showInfo(req showRequest, pos []string, projectDir string, inProjectRoot bool) int {
	items := infoItems()
	if len(pos) == 1 {
		// the docs write views as dbt.models or dbt_rt.run_results; dbt show takes just the name
		name := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(pos[0]), "dbt_rt."), "dbt.")
		if it, found := exactItem(items, name); found {
			req.info = it.selector
		} else if items = filterItems(items, pos[0]); len(items) == 0 {
			fail(fmt.Sprintf("Error: no Information Schema view matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run ezdbt show --info without a filter to see every view.")
		}
	}
	if req.info == "" {
		picked, ok, code := pickOne("dbt Information Schema views", []string{"View", "Namespace", "Holds"}, items,
			"dbt_rt views (results of runs) and column_lineage are filled in by runs with --generate-info-schema.",
			"Select a view to query by ID, or 'q' to quit")
		if !ok {
			return code
		}
		req.info = picked.selector
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()
	if !runDbt(req.args()...) {
		fmt.Println()
		say("Red", "dbt show --info reported errors (see above).")
		fmt.Println("The dbt_rt views and column_lineage are filled in by runs with --generate-info-schema, e.g.")
		fmt.Println("dbt build --generate-info-schema (for column_lineage: dbt compile --generate-info-schema --static-analysis strict).")
		return 1
	}
	return 0
}
