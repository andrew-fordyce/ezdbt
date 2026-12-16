// show.go - `ezdbt show`: choose one SQL model, analysis, or a test that failed or warned in the
// last dbt command, and preview its rows in the terminal. For a test, those are the rows that made
// it fail. On dbt v2, --info picks a view of the dbt Information Schema to query instead.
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
//
// The picker lists, in order:
//   - Failed tests: data tests that failed or warned in the last dbt command, from
//     target/run_results.json; that command and how long ago it ran are
//     shown under the table.
//   - SQL models: Python models are left out, since dbt show only runs SQL. Naming one stops with
//     the --inline command that reads the table it last built instead.
//   - Analyses: .sql files under analysis-paths (findAnalyses). dbt has no default for that, so
//     without it there are none.
//
// dbt show previews one node at a time, so pick a single ID. For a model the confirm prompt adds
// 't': 'y' runs the model's SQL from scratch (its upstream models must already be built in your
// target), while 't' reads the table it last built with --inline "select * from {{ ref('model') }}"
// (builtSQL) in place of --select.
//
// --info picks from a fixed list of Information Schema views (infoViews). It reads dbt's metadata
// rather than the warehouse, so it runs without asking. The dbt_rt views (run results, invocations,
// freshness, ...) and column_lineage are only filled in by runs with --generate-info-schema. On v1
// it's left out of --help and the tip, and stops with an error if used; telling the versions apart
// costs a dbt --version on every ezdbt show. The version is read before the flags are defined, so
// on v1 --info gets no usage text, and flagsFor leaves flags without usage text out of --help.
package commands

import (
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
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
func failedTests(results dbt.RunResults) []ui.PickItem {
	var items []ui.PickItem
	for _, r := range results.Results {
		kind, name := dbt.NodeName(r.UniqueID)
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
		items = append(items, ui.PickItem{
			Name:     name,
			Selector: name,
			Search:   name,
			Kind:     "test",
			Cells:    []ui.Cell{{Text: "test", Color: color}, {Text: name}, {Text: ui.Truncate(detail, 70), Color: "DarkGray"}},
		})
	}
	return items
}

// findAnalyses finds the .sql files under the project's analysis-paths. Unlike model-paths there's
// no default: without the setting, dbt treats no files as analyses.
func findAnalyses(projectDir string) ([]dbt.File, error) {
	data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml"))
	if err != nil {
		return nil, nil
	}
	var files []dbt.File
	for _, p := range dbt.ProjectPaths(string(data), "analysis-paths", "") {
		if p == "" {
			continue
		}
		err := filepath.WalkDir(filepath.Join(projectDir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".sql") {
				return nil
			}
			rel, _ := filepath.Rel(projectDir, path)
			rel = filepath.ToSlash(rel)
			files = append(files, dbt.File{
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
func showList(tests []ui.PickItem, models, analyses []dbt.File) []ui.PickItem {
	items := append([]ui.PickItem(nil), tests...)
	add := func(kind string, files []dbt.File) {
		for _, f := range files {
			items = append(items, ui.PickItem{
				Name:     f.Model,
				Selector: f.Model,
				Search:   f.Model + " " + f.Path,
				Kind:     kind,
				Cells:    []ui.Cell{{Text: kind, Color: listTypeColor[kind]}, {Text: f.Model}, {Text: f.Directory, Color: "DarkGray"}},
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
func infoItems() []ui.PickItem {
	items := make([]ui.PickItem, len(infoViews))
	for i, v := range infoViews {
		namespace, name, holds := v[0], v[1], v[2]
		color := "DarkGray"
		if namespace == "dbt_rt" {
			color = "Magenta"
		}
		items[i] = ui.PickItem{
			Name:     name,
			Selector: name,
			Search:   namespace + "." + name + " " + holds,
			Cells:    []ui.Cell{{Text: name}, {Text: namespace, Color: color}, {Text: holds, Color: "DarkGray"}},
		}
	}
	return items
}

// pickOne shows items as a table, then note (if any), and asks for one ID. ok is false when the
// person quit or the input was wrong; code is then the exit code to return.
func pickOne(title string, headers []string, items []ui.PickItem, note, question string) (picked ui.PickItem, ok bool, code int) {
	rows := make([][]ui.Cell, len(items))
	for i, it := range items {
		rows[i] = it.Cells
	}
	ui.Table(title, headers, rows, true)
	if note != "" {
		ui.Say("DarkGray", note)
	}
	fmt.Println()
	line, got := ui.Prompt(question)
	line = strings.TrimSpace(line)
	if !got || line == "" || strings.EqualFold(line, "q") {
		ui.Say("DarkGray", "Quit.")
		return ui.PickItem{}, false, 0
	}
	ids, reason := ui.ResolveSelection(line, len(items))
	switch {
	case reason != "":
		ui.Say("Red", "Error: "+reason)
		return ui.PickItem{}, false, 1
	case len(ids) != 1:
		ui.Say("Red", "Error: dbt show previews one thing at a time; choose a single ID.")
		return ui.PickItem{}, false, 1
	}
	return items[ids[0]-1], true, 0
}

// RunShow is `ezdbt show [model | test | analysis | text-filter] [options]`. Returns the exit code.
func RunShow(args []string) int {
	// --info is dbt v2 only, so on v1 it's left out of --help and the tip (0 = can't tell: offer it)
	major := dbt.MajorVersion()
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
		ui.Say("Red", "Error: --limit must be a positive number.")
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

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	if *info {
		return showInfo(req, pos, projectDir, inProjectRoot)
	}

	// dbt show can't run Python models, so they're left out of the list (but recognised if named)
	files, err := dbt.FindFiles(projectDir)
	if err != nil {
		ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
	}
	var models []dbt.File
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
		ui.Fail("Error: could not read dbt analyses. Aborting.", err.Error())
	}
	var tests []ui.PickItem
	testsNote := ""
	if rr, found := dbt.ReadRunResults(filepath.Join(dbt.TargetDir(projectDir), "run_results.json"), time.Time{}); found {
		tests = failedTests(rr)
		testsNote = "The failed tests are from the last dbt command: " + rr.Command()
		if at, err := time.Parse(time.RFC3339Nano, rr.Metadata.GeneratedAt); err == nil {
			testsNote += " (" + ui.Age(time.Since(at).Seconds()) + " ago)"
		}
		testsNote += "."
	}
	items := showList(tests, models, analyses)
	if len(items) == 0 {
		ui.Fail("Error: no SQL models, analyses or failed tests found. Aborting.",
			"dbt show previews SQL models (model-paths), analyses (analysis-paths) and data tests.")
	}

	// an exact name is chosen straight away; any other text narrows the list to pick from
	var picked ui.PickItem
	if len(pos) == 1 {
		if it, found := ui.ExactPickItem(items, pos[0]); found {
			picked = it
		} else if name, isPython := python[strings.ToLower(pos[0])]; isPython {
			built := req
			built.inline = builtSQL(name)
			ui.Fail(fmt.Sprintf("Error: %s is a Python model, and dbt show only runs SQL. Aborting.", name),
				"To see the table it last built, run: "+ui.DisplayCommand(built.args()))
		} else if items = ui.FilterPickItems(items, pos[0]); len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no model, analysis or failed test matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run without a filter to see everything there is to preview.")
		}
	}

	if picked.Selector == "" {
		if len(items) > 100 {
			ui.Say("Yellow", fmt.Sprintf("Warning: %d models, analyses and tests listed. Pass text to filter the list.", len(items)))
		}
		note := ""
		for _, it := range items {
			if it.Kind == "test" {
				note = testsNote
				break
			}
		}
		if picked, ok, code = pickOne("Available to preview", []string{"Type", "Name", "Directory / result"}, items, note,
			"Select one to preview by ID, or 'q' to quit"); !ok {
			return code
		}
	}
	req.selector = picked.Selector

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	on := "your default target"
	if req.target != "" {
		on = "target " + req.target
	}
	question := "Input 'y' to run it on " + on + ", or 'q' to quit"
	if picked.Kind == "model" {
		question = "Input 'y' to run its SQL on " + on + ", 't' to read the table it last built instead, or 'q' to quit"
	}
	line, got := ui.Prompt(question)
	switch answer := strings.ToLower(strings.TrimSpace(line)); {
	case answer == "" || answer == "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case answer == "t" && picked.Kind == "model":
		req.inline = builtSQL(picked.Selector)
		fmt.Println()
		ui.Say("DarkGray", "Command to execute:")
		ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	case answer == "q":
		ui.Say("DarkGray", "Quit.")
		return 0
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !dbt.RunDbt(req.args()...) {
		fmt.Println()
		ui.Say("Red", "dbt show reported errors (see above).")
		switch {
		case req.inline != "":
			fmt.Println("If " + picked.Name + " hasn't been built in this target yet, build it first (ezdbt run " + picked.Name + "),")
			fmt.Println("or answer 'y' instead of 't' to run its SQL.")
		case picked.Kind == "model":
			fmt.Println("dbt show runs the SQL in your target, so the models it refs must be built there already:")
			fmt.Println("ezdbt run " + picked.Name + " -u builds it and everything upstream of it.")
		default:
			fmt.Println("dbt show runs the SQL in your target, so the models it refs must be built there already.")
		}
		return 1
	}
	fmt.Println()
	if picked.Kind == "test" {
		ui.Say("Green", "Those are the rows the test flagged. Fix the data or the model, then test it again.")
	} else {
		ui.Say("Green", "Done. dbt show only reads, so nothing in the warehouse changed.")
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
		if it, found := ui.ExactPickItem(items, name); found {
			req.info = it.Selector
		} else if items = ui.FilterPickItems(items, pos[0]); len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no Information Schema view matches '%s'. Aborting.", pos[0]),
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
		req.info = picked.Selector
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()
	if !dbt.RunDbt(req.args()...) {
		fmt.Println()
		ui.Say("Red", "dbt show --info reported errors (see above).")
		fmt.Println("The dbt_rt views and column_lineage are filled in by runs with --generate-info-schema, e.g.")
		fmt.Println("dbt build --generate-info-schema (for column_lineage: dbt compile --generate-info-schema --static-analysis strict).")
		return 1
	}
	return 0
}
