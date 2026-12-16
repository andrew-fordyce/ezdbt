// snapshot.go - `ezdbt snapshot`: choose dbt snapshots and take them. A snapshot compares what its
// source holds now with what the snapshot table last recorded, and adds a new row version for each
// changed record (dbt_valid_from / dbt_valid_to), so history is kept over time.
//
//	ezdbt snapshot                   pick from every snapshot
//	ezdbt snapshot orders_snapshot   take that snapshot straight away
//	ezdbt snapshot orders            pick from snapshots whose name, source or file contains "orders"
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// snapshotRequest is one `dbt snapshot`: what was chosen and the options that go with it.
type snapshotRequest struct {
	selectors []string // snapshot names
	exclude   string
	target    string
}

// args is the dbt snapshot command line.
func (r snapshotRequest) args() []string {
	args := []string{"snapshot", "--select", strings.Join(r.selectors, " ")}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the snapshots that would be taken.
func (r snapshotRequest) listArgs() []string {
	args := []string{"ls", "--select", strings.Join(r.selectors, " "), "--resource-type", "snapshot"}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// snapshotDef is a snapshot found in the project: its name, what it copies, and where it's defined.
type snapshotDef struct {
	name, source, path string
}

var (
	snapshotBlock = regexp.MustCompile(`\{%-?\s*snapshot\s+(\w+)\s*-?%\}`)
	snapshotRef   = regexp.MustCompile(`(ref|source)\(\s*['"]([^'"]+)['"](?:\s*,\s*['"]([^'"]+)['"])?\s*\)`)
)

// sqlSnapshots finds the {% snapshot name %} ... {% endsnapshot %} blocks in a .sql file, with the
// first ref() / source() each one selects from.
func sqlSnapshots(content, path string) []snapshotDef {
	var defs []snapshotDef
	blocks := snapshotBlock.FindAllStringSubmatchIndex(content, -1)
	for i, b := range blocks {
		end := len(content)
		if i+1 < len(blocks) {
			end = blocks[i+1][0]
		}
		defs = append(defs, snapshotDef{content[b[2]:b[3]], refName(content[b[1]:end]), path})
	}
	return defs
}

// refName is the first ref('x') or source('s', 't') in text, as "x" or "s.t".
func refName(text string) string {
	m := snapshotRef.FindStringSubmatch(text)
	switch {
	case m == nil:
		return ""
	case m[1] == "source" && m[3] != "":
		return m[2] + "." + m[3]
	}
	return m[2]
}

// yamlSnapshots finds snapshots defined in YAML (dbt 1.9+): entries under a top-level snapshots:
// key that have a relation:. Entries without one only describe a .sql snapshot, so they're skipped.
func yamlSnapshots(content, path string) []snapshotDef {
	var defs []snapshotDef
	in, itemIndent := false, -1
	var cur *snapshotDef
	flush := func() {
		if cur != nil && cur.source != "" {
			defs = append(defs, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			flush()
			in = strings.HasPrefix(trimmed, "snapshots:")
			itemIndent = -1
			continue
		}
		if !in {
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "- name:"); ok && (itemIndent == -1 || indent == itemIndent) {
			flush()
			itemIndent = indent
			cur = &snapshotDef{name: strings.Trim(strings.TrimSpace(rest), `"'`), path: path}
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "relation:"); ok && cur != nil && indent == itemIndent+2 {
			if cur.source = refName(rest); cur.source == "" {
				cur.source = strings.Trim(strings.TrimSpace(rest), `"'`)
			}
		}
	}
	flush()
	return defs
}

// findSnapshots finds every snapshot under the project's snapshot-paths, sorted by name.
func findSnapshots(projectDir string) ([]snapshotDef, error) {
	paths := []string{"snapshots"}
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = dbt.ProjectPaths(string(data), "snapshot-paths", "snapshots")
	}
	var defs []snapshotDef
	seen := map[string]bool{}
	for _, p := range paths {
		err := filepath.WalkDir(filepath.Join(projectDir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".sql" && ext != ".yml" && ext != ".yaml" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(projectDir, path)
			rel = filepath.ToSlash(rel)
			found := yamlSnapshots(string(data), rel)
			if ext == ".sql" {
				found = sqlSnapshots(string(data), rel)
			}
			for _, def := range found {
				if !seen[strings.ToLower(def.name)] {
					seen[strings.ToLower(def.name)] = true
					defs = append(defs, def)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(defs, func(i, j int) bool { return strings.ToLower(defs[i].name) < strings.ToLower(defs[j].name) })
	return defs, nil
}

// RunSnapshot is `ezdbt snapshot [snapshot | text-filter] [options]`. Returns the exit code.
func RunSnapshot(args []string) int {
	fs, o := flagsFor("snapshot", "[snapshot | text-filter]")
	var req snapshotRequest
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "A snapshot records how its source looks right now, keeping the old version of any changed row\n"+
		"(see dbt_valid_from / dbt_valid_to). It copies whatever the source model holds, so run that model\n"+
		"first if it's out of date. Taking it against your prod target adds to prod history.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	defs, err := findSnapshots(projectDir)
	if err != nil {
		ui.Fail("Error: could not read dbt snapshots. Aborting.", err.Error())
	}
	if len(defs) == 0 {
		ui.Fail("Error: no snapshots found in the project's snapshot-paths. Aborting.",
			"Snapshots are {% snapshot name %} blocks in .sql files (or snapshots: entries with a relation: in YAML).")
	}
	items := make([]ui.PickItem, len(defs))
	for i, d := range defs {
		items[i] = ui.PickItem{
			Name:     d.name,
			Selector: d.name,
			Search:   d.name + " " + d.source + " " + d.path,
			Cells:    []ui.Cell{{Text: d.name}, {Text: d.source, Color: "Cyan"}, {Text: d.path, Color: "DarkGray"}},
		}
	}

	// an exact name is taken straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := ui.ExactPickItem(items, pos[0]); found {
			req.selectors = []string{it.Selector}
		} else if items = ui.FilterPickItems(items, pos[0]); len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no snapshot matches '%s'. Aborting.", pos[0]),
				"Check the spelling, or run without a filter to see every snapshot.")
		}
	}

	if req.selectors == nil {
		rows := make([][]ui.Cell, len(items))
		for i, it := range items {
			rows[i] = it.Cells
		}
		ui.Table("Available snapshots", []string{"Snapshot", "Snapshot of", "File"}, rows, true)
		fmt.Println()
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := ui.Prompt("Select snapshots to take by ID")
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

	line, got := ui.Prompt("Input 'y' to take the snapshots, 'l' to list them first (dbt ls), or 'q' to quit")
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
		ui.Say("Red", "dbt snapshot reported errors (see above).")
		fmt.Print("Once you've fixed them, rerun only what failed with: ")
		ui.Say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Snapshots taken.")
	downstream := make([]string, len(req.selectors))
	for i, s := range req.selectors {
		downstream[i] = s + "+"
	}
	fmt.Print("Models built from these snapshots aren't updated by taking them. To run them: ")
	next := []string{"run", "--select", strings.Join(downstream, " ")}
	if req.target != "" {
		next = append(next, "--target", req.target)
	}
	ui.Say("Magenta", ui.DisplayCommand(next))
	return 0
}
