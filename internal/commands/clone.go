// clone.go - `ezdbt clone`: choose dbt models and clone them from another environment (usually
// prod) into your target with dbt clone. Tables are zero-copy clones where the warehouse supports
// it (Snowflake, Databricks, BigQuery); anything else becomes a view pointing at the source.
// Relations that already exist in your target are left alone unless you add --full-refresh.
//
//	ezdbt clone                     pick from every model
//	ezdbt clone stg_orders -d       clone that model and everything downstream of it
//	ezdbt clone --dir               pick directories
//	ezdbt clone --modified -d       clone state:modified (new or changed models) and their children
//	ezdbt clone --state=prod-run    clone from the manifest.json in prod-run
//
// The source environment comes from --state=DIR, else DBT_STATE, else a folder in the project
// holding a manifest.json (not your own target folder), picked from a list if there's more than
// one. Also: --full-refresh, --threads N, --target X, --exclude X.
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

// cloneRequest is one `dbt clone`: what was chosen and where it's cloned from.
type cloneRequest struct {
	selectors   []string // model names, path:dir with --dir, or state:modified with --modified
	up, down    dbt.Depth
	state       string // the folder holding the source environment's manifest.json
	exclude     string
	target      string
	threads     int
	fullRefresh bool
}

// args is the dbt clone command line.
func (r cloneRequest) args() []string {
	args := []string{"clone", "--select", dbt.WithLineage(r.selectors, r.up, r.down), "--state", r.state}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	if r.threads > 0 {
		args = append(args, "--threads", strconv.Itoa(r.threads))
	}
	if r.fullRefresh {
		args = append(args, "--full-refresh")
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the models that would be cloned.
func (r cloneRequest) listArgs() []string {
	args := []string{"ls", "--select", dbt.WithLineage(r.selectors, r.up, r.down), "--resource-type", "model", "--state", r.state}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// stateMaterializations reads the models in a manifest.json, keyed by lower-case name, with how
// each is materialized there. With project set, other packages' models are left out.
func stateMaterializations(manifestPath, project string) (map[string]string, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Nodes map[string]struct {
			ResourceType string `json:"resource_type"`
			Name         string `json:"name"`
			PackageName  string `json:"package_name"`
			Config       struct {
				Materialized string `json:"materialized"`
			} `json:"config"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%s isn't a dbt manifest: %v", manifestPath, err)
	}
	mats := map[string]string{}
	for _, n := range manifest.Nodes {
		if n.ResourceType == "model" && (project == "" || strings.EqualFold(n.PackageName, project)) {
			mats[strings.ToLower(n.Name)] = n.Config.Materialized
		}
	}
	return mats, nil
}

// stateCell shows how a model is materialized in the source environment, which decides what
// clone does with it: a table is cloned, a view is copied as a view, ephemeral has nothing to clone.
func stateCell(mats map[string]string, model string) ui.Cell {
	m, found := mats[strings.ToLower(model)]
	switch {
	case !found:
		return ui.Cell{Text: "missing", Color: "Yellow"}
	case m == "ephemeral":
		return ui.Cell{Text: "ephemeral (nothing to clone)", Color: "DarkGray"}
	case m == "view":
		return ui.Cell{Text: "view", Color: "Gray"}
	}
	return ui.Cell{Text: m, Color: "Cyan"}
}

// cloneList is the model picker with an "In state" column: each model's materialization in the
// source manifest, or with dirs how many of each directory's models are in it.
func cloneList(files []dbt.File, dirs bool, mats map[string]string) modelList {
	list := listModels(files, dirs)
	list.headers = append(list.headers, "In state")
	list.extraCells = make([][]ui.Cell, len(list.items))
	if dirs {
		inState := map[string]int{}
		for _, f := range files {
			if _, found := mats[strings.ToLower(f.Model)]; found {
				inState[f.Directory]++
			}
		}
		for i := range list.items {
			list.extraCells[i] = []ui.Cell{{Text: strconv.Itoa(inState[list.items[i].Name]), Color: "DarkGray"}}
		}
		return list
	}
	for i, f := range files {
		list.extraCells[i] = []ui.Cell{stateCell(mats, f.Model)}
	}
	return list
}

// ownArtifacts reports whether dir (absolute) is your own target folder or ezdbt's baseline in it:
// those describe your target, so cloning from them would copy your relations onto themselves.
func ownArtifacts(projectDir, dir string) bool {
	target := filepath.Clean(dbt.TargetDir(projectDir))
	dir = filepath.Clean(dir)
	return strings.EqualFold(dir, target) || strings.EqualFold(dir, filepath.Join(target, "baseline"))
}

// stateCandidate is a folder in the project holding a manifest.json clone could copy from.
type stateCandidate struct {
	dir   string // relative to the project
	saved time.Time
}

// findStateFolders finds the folders in the project (up to three levels down) holding a
// manifest.json, newest first, leaving out your own target folder, packages, logs and hidden or
// tooling folders.
func findStateFolders(projectDir string) []stateCandidate {
	skip := map[string]bool{"dbt_packages": true, "node_modules": true, "logs": true, "venv": true, "__pycache__": true}
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		if p := dbt.ProjectSetting(string(data), "packages-install-path"); p != "" {
			skip[filepath.ToSlash(filepath.Clean(p))] = true
		}
	}
	var found []stateCandidate
	filepath.WalkDir(projectDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(projectDir, path)
		if rel == "." {
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		if strings.HasPrefix(d.Name(), ".") || skip[d.Name()] || skip[slashRel] || strings.Count(slashRel, "/") >= 3 {
			return filepath.SkipDir
		}
		if ownArtifacts(projectDir, path) {
			return nil
		}
		if info, err := os.Stat(filepath.Join(path, "manifest.json")); err == nil && !info.IsDir() {
			found = append(found, stateCandidate{rel, info.ModTime()})
		}
		return nil
	})
	sort.SliceStable(found, func(i, j int) bool { return found[i].saved.After(found[j].saved) })
	return found
}

// cloneState settles which folder to clone from: --state, else DBT_STATE, else a folder found in
// the project (asking which, if there's more than one). ok is false if the user quit.
func cloneState(projectDir, flagDir string) (dir string, ok bool) {
	given, from := flagDir, "--state"
	if given == "" {
		given, from = os.Getenv("DBT_STATE"), "DBT_STATE"
	}
	if given != "" {
		full := given
		if !filepath.IsAbs(full) {
			full = filepath.Join(projectDir, full)
		}
		if ownArtifacts(projectDir, full) {
			ui.Fail(fmt.Sprintf("Error: %s=%s is your own target folder. Aborting.", from, given),
				"clone copies another environment's relations (usually prod) into your target, so it needs",
				"that environment's manifest.json, e.g. downloaded from its last job run.")
		}
		rel, _, err := dbt.StateFolder(projectDir, full)
		if err != nil {
			ui.Fail(fmt.Sprintf("Error: %s=%s has no manifest.json in it. Aborting.", from, given),
				"Point it at the folder holding the source environment's manifest.json (relative to "+projectDir+").")
		}
		return rel, true
	}

	found := findStateFolders(projectDir)
	if len(found) == 0 {
		ui.Fail("Error: clone needs the manifest.json of the environment to clone from (usually prod). Aborting.",
			"Download it (e.g. from a dbt platform job's artifacts, or your CI) into a folder such as prod-artifacts,",
			"then run: ezdbt clone --state=prod-artifacts (or set DBT_STATE).")
	}
	saved := func(c stateCandidate) string { return ui.Age(time.Since(c.saved).Seconds()) + " ago" }
	if len(found) == 1 {
		ui.Say("DarkGray", fmt.Sprintf("Cloning from the manifest.json in %s (saved %s).", found[0].dir, saved(found[0])))
		return found[0].dir, true
	}
	rows := make([][]ui.Cell, len(found))
	for i, c := range found {
		rows[i] = []ui.Cell{{Text: filepath.ToSlash(c.dir)}, {Text: saved(c), Color: "DarkGray"}}
	}
	ui.Table("Folders with a manifest.json to clone from", []string{"Folder", "Saved"}, rows, true)
	fmt.Println()
	line, got := ui.Prompt("Select the environment's folder by ID, or 'q' to quit")
	line = strings.TrimSpace(line)
	if !got || line == "" || strings.EqualFold(line, "q") {
		ui.Say("DarkGray", "Quit.")
		return "", false
	}
	ids, reason := ui.ResolveSelection(line, len(found))
	switch {
	case reason != "":
		ui.Fail("Error: " + reason)
	case len(ids) != 1:
		ui.Fail("Error: clone copies from one environment; choose a single ID.")
	}
	return found[ids[0]-1].dir, true
}

// RunClone is `ezdbt clone [model | text-filter] [options]`. Returns the exit code.
func RunClone(args []string) int {
	fs, o := flagsFor("clone", "[model | text-filter]")
	var req cloneRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	modified := fs.Bool("modified", false, "clone state:modified (models new or changed since the state manifest) instead of picking")
	stateDir := fs.String("state", "", "folder holding the source environment's manifest.json (default: DBT_STATE, else one found in the project)")
	fs.Var(&req.up, "u", "also clone upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "also clone downstream children (-d=N for N generations)")
	fs.BoolVar(&req.fullRefresh, "full-refresh", false, "replace relations that already exist in your target (by default they're left alone)")
	fs.IntVar(&req.threads, "threads", 0, "clone statements to run at once; they're independent, so more is faster")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to clone into instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	if *modified && (len(pos) > 0 || *dirs) {
		ui.Say("Red", "Error: --modified selects state:modified itself, so it doesn't take a model, filter or --dir.")
		return 2
	}
	if req.threads < 0 {
		ui.Say("Red", "Error: --threads must be a positive number.")
		return 2
	}
	preflight()
	showTip(*o, "dbt clone copies models from another environment (usually prod) into your target: tables\n"+
		"as zero-copy clones where the warehouse supports it, otherwise as views pointing at the source.\n"+
		"It needs that environment's manifest.json (--state). Relations already in your target are left\n"+
		"alone unless you add --full-refresh. Unlike --defer, it creates real objects, e.g. for BI tools.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	if req.state, ok = cloneState(projectDir, *stateDir); !ok {
		return 0
	}
	stateFull := req.state
	if !filepath.IsAbs(stateFull) {
		stateFull = filepath.Join(projectDir, stateFull)
	}
	project := ""
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		project = dbt.ProjectSetting(string(data), "name")
	}
	mats, err := stateMaterializations(filepath.Join(stateFull, "manifest.json"), project)
	if err != nil {
		ui.Fail("Error: could not read the state manifest. Aborting.", err.Error())
	}

	if *modified {
		req.selectors = []string{"state:modified"}
	} else {
		files, err := dbt.FindFiles(projectDir)
		if err != nil {
			ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
		}
		if len(files) == 0 {
			ui.Fail("Error: no .sql or .py model files found in the project. Aborting.")
		}
		list := cloneList(files, *dirs, mats)

		// an exact name is chosen straight away; any other text narrows the list to pick from
		if len(pos) == 1 {
			if it, found := dbt.ExactItem(list.items, pos[0]); found {
				req.selectors = []string{it.Selector}
			} else if list.items = dbt.FilterItems(list.items, pos[0]); len(list.items) == 0 {
				ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
					"Check the spelling, or run without a filter to see everything.")
			}
		}

		if req.selectors == nil {
			if len(list.items) > 100 {
				ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
			}
			ui.Table("Available "+list.plural, list.headers, list.rows(), true)
			fmt.Println()
			ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
			ui.Say("DarkGray", "Example: 1 3-5 ^4")
			fmt.Println()
			line, got := ui.Prompt("Select " + list.plural + " to clone by ID")
			if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
				ui.Say("DarkGray", "Quit.")
				return 0
			}
			ids, reason := ui.ResolveSelection(ui.ExpandAllSelection(line, len(list.items)), len(list.items))
			if reason != "" {
				ui.Say("Red", "Error: "+reason)
				return 1
			}
			if len(ids) == 0 {
				ui.Say("DarkGray", "Nothing selected.")
				return 0
			}
			for _, id := range ids {
				req.selectors = append(req.selectors, list.items[id-1].Selector)
			}
		}

		if !*dirs {
			var missing []string
			for _, s := range req.selectors {
				if _, found := mats[strings.ToLower(s)]; !found {
					missing = append(missing, s)
				}
			}
			if len(missing) > 0 {
				ui.Say("Yellow", "Not in the state manifest, so there's nothing to clone them from: "+strings.Join(missing, ", "))
			}
		}
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	into := "your default target"
	if req.target != "" {
		into = "target " + req.target
	}
	line, got := ui.Prompt("Input 'y' to clone into " + into + ", 'l' to list the models first (dbt ls), or 'q' to quit")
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
	if !dbt.RunDbt(req.args()...) {
		fmt.Println()
		ui.Say("Red", "dbt clone reported errors (see above).")
		fmt.Print("Once you've fixed them, rerun only what failed with: ")
		ui.Say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Clone complete.")
	if !req.fullRefresh {
		ui.Say("DarkGray", "Relations that already existed in your target were left as they were; add --full-refresh to replace them.")
	}
	return 0
}
