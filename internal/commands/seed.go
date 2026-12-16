// seed.go - `ezdbt seed`: choose dbt seeds (the CSV files under seed-paths) and load them into the
// warehouse as tables.
//
//	ezdbt seed                     pick from every seed
//	ezdbt seed country_codes       load that seed straight away
//	ezdbt seed codes               pick from seeds whose name or path contains "codes"
//	ezdbt seed --dir               pick directories of seeds instead of single seeds
//	ezdbt seed --full-refresh      drop and recreate the tables (needed after changing a CSV's columns)
//	ezdbt seed --empty             create the tables with their columns but no rows (dbt 1.12+)
//
// Also: --target X (a different profiles.yml target), --exclude X (a dbt selector to leave out).
//
// The picker shows each seed's row count (counted with encoding/csv) and size. Seeds over 1 MB
// (largeSeed) are yellow: dbt's docs say seeds are for small reference data, and state:modified
// doesn't compare the contents of seeds that large. A normal load keeps the table and replaces its
// rows. Afterwards it suggests dbt run --select seed+, since loading a seed doesn't rebuild the
// models that read from it. There's no -u / -d: seeds have no parents, and dbt seed only ever loads
// seeds.
package commands

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// largeSeed is the size above which a seed is flagged: dbt's state:modified stops comparing a
// seed's contents past 1 MB, and seeds that big are usually better loaded another way.
const largeSeed = 1 << 20

// seedRequest is one `dbt seed`: what was chosen and the options that go with it.
type seedRequest struct {
	selectors   []string // seed names, or path:dir with --dir
	exclude     string
	target      string
	fullRefresh bool
	empty       bool
}

// args is the dbt seed command line.
func (r seedRequest) args() []string {
	args := []string{"seed", "--select", strings.Join(r.selectors, " ")}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	if r.fullRefresh {
		args = append(args, "--full-refresh")
	}
	if r.empty {
		args = append(args, "--empty")
	}
	return args
}

// listArgs is the 'l' preview: dbt ls for the same selection, listing the seeds that would load.
func (r seedRequest) listArgs() []string {
	args := []string{"ls", "--select", strings.Join(r.selectors, " "), "--resource-type", "seed"}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// seedFile is a CSV seed found in the project. rows is -1 when the file couldn't be read as CSV.
type seedFile struct {
	name, path, dir string
	size            int64
	rows            int
}

// csvRows counts the data rows (everything after the header) in a CSV, allowing quoted fields
// that span lines. It returns -1 if the CSV can't be parsed.
func csvRows(r io.Reader) int {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	n := 0
	for {
		_, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return -1
		}
		n++
	}
	return max(n-1, 0)
}

// findSeeds finds every .csv under the project's seed-paths, sorted by name.
func findSeeds(projectDir string) ([]seedFile, error) {
	paths := []string{"seeds"}
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = dbt.ProjectPaths(string(data), "seed-paths", "seeds")
	}
	var seeds []seedFile
	seen := map[string]bool{}
	for _, p := range paths {
		err := filepath.WalkDir(filepath.Join(projectDir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".csv") {
				return nil
			}
			rel, _ := filepath.Rel(projectDir, path)
			rel = filepath.ToSlash(rel)
			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			if seen[strings.ToLower(name)] {
				return nil
			}
			seen[strings.ToLower(name)] = true
			s := seedFile{name: name, path: rel, dir: pathpkg.Dir(rel), rows: -1}
			if info, err := d.Info(); err == nil {
				s.size = info.Size()
			}
			if f, err := os.Open(path); err == nil {
				s.rows = csvRows(f)
				f.Close()
			}
			seeds = append(seeds, s)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(seeds, func(i, j int) bool { return strings.ToLower(seeds[i].name) < strings.ToLower(seeds[j].name) })
	return seeds, nil
}

// fileSize renders a byte count as "512 B", "12.3 KB" or "1.5 MB".
func fileSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// seedList is the seed picker's list: one row per seed, or with dirs one row per directory
// (selected as path:dir, which dbt expands to every seed under it).
func seedList(seeds []seedFile, dirs bool) modelList {
	if dirs {
		files := make([]dbt.File, len(seeds))
		for i, s := range seeds {
			files[i] = dbt.File{Path: s.path, Directory: s.dir, Model: s.name}
		}
		return modelList{items: dbt.Dirs(files), singular: "directory", plural: "directories", headers: []string{"Directory", "Seeds"}}
	}
	items := make([]dbt.Item, len(seeds))
	extraCells := make([][]ui.Cell, len(seeds))
	for i, s := range seeds {
		rows := "?"
		if s.rows >= 0 {
			rows = strconv.Itoa(s.rows)
		}
		sizeColor := "DarkGray"
		if s.size > largeSeed {
			sizeColor = "Yellow"
		}
		items[i] = dbt.Item{
			Name:     s.name,
			Selector: s.name,
			Search:   s.name + " " + s.path,
			Detail:   s.dir,
		}
		extraCells[i] = []ui.Cell{{Text: rows, Color: "Cyan"}, {Text: fileSize(s.size), Color: sizeColor}}
	}
	return modelList{items: items, singular: "seed", plural: "seeds", headers: []string{"Seed", "Rows", "Size", "Directory"}, extraCells: extraCells}
}

// RunSeed is `ezdbt seed [seed | text-filter] [options]`. Returns the exit code.
func RunSeed(args []string) int {
	fs, o := flagsFor("seed", "[seed | text-filter]")
	var req seedRequest
	dirs := fs.Bool("dir", false, "pick directories of seeds instead of single seeds")
	fs.BoolVar(&req.fullRefresh, "full-refresh", false, "drop and recreate the seed tables (needed after changing a CSV's columns)")
	fs.BoolVar(&req.empty, "empty", false, "create the seed tables with their columns but no rows (dbt 1.12+)")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "Seeding loads each chosen CSV into the warehouse as a table, replacing the rows that were there.\n"+
		"If you've changed a CSV's columns, add --full-refresh so the table is recreated with the new ones.\n"+
		"Models that read from a seed aren't rebuilt by seeding it.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	seeds, err := findSeeds(projectDir)
	if err != nil {
		ui.Fail("Error: could not read dbt seeds. Aborting.", err.Error())
	}
	if len(seeds) == 0 {
		ui.Fail("Error: no .csv files found in the project's seed-paths. Aborting.",
			"Seeds are CSV files under seed-paths in dbt_project.yml (default: seeds).")
	}
	list := seedList(seeds, *dirs)

	// an exact name loads straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := dbt.ExactItem(list.items, pos[0]); found {
			req.selectors = []string{it.Selector}
		} else if list.items = dbt.FilterItems(list.items, pos[0]); len(list.items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		ui.Table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		if !*dirs {
			for _, s := range seeds {
				if s.size > largeSeed {
					ui.Say("Yellow", "Seeds over 1 MB are shown in yellow: they're slow to load, and state:modified won't spot changes to them.")
					fmt.Println()
					break
				}
			}
		}
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := ui.Prompt("Select " + list.plural + " to load by ID")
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

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, got := ui.Prompt("Input 'y' to load the seeds, 'l' to list them first (dbt ls), or 'q' to quit")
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
		ui.Say("Red", "dbt seed reported errors (see above).")
		if !req.fullRefresh {
			ui.Say("DarkGray", "If a CSV's columns changed since it was last loaded, try again with --full-refresh.")
		}
		fmt.Print("Once you've fixed them, rerun only what failed with: ")
		ui.Say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Seeds loaded.")
	downstream := make([]string, len(req.selectors))
	for i, s := range req.selectors {
		downstream[i] = s + "+"
	}
	fmt.Print("Models built from these seeds aren't updated by loading them. To run them: ")
	next := []string{"run", "--select", strings.Join(downstream, " ")}
	if req.target != "" {
		next = append(next, "--target", req.target)
	}
	ui.Say("Magenta", ui.DisplayCommand(next))
	return 0
}
