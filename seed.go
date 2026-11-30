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
package main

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
		paths = projectPaths(string(data), "seed-paths", "seeds")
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
		files := make([]dbtFile, len(seeds))
		for i, s := range seeds {
			files[i] = dbtFile{Path: s.path, Directory: s.dir, Model: s.name}
		}
		return modelList{dirItems(files), "directory", "directories", []string{"Directory", "Seeds"}}
	}
	items := make([]pickItem, len(seeds))
	for i, s := range seeds {
		rows := "?"
		if s.rows >= 0 {
			rows = strconv.Itoa(s.rows)
		}
		sizeColor := "DarkGray"
		if s.size > largeSeed {
			sizeColor = "Yellow"
		}
		items[i] = pickItem{
			name:     s.name,
			selector: s.name,
			search:   s.name + " " + s.path,
			cells:    []cell{{text: s.name}, {text: rows, color: "Cyan"}, {text: fileSize(s.size), color: sizeColor}, {text: s.dir, color: "DarkGray"}},
		}
	}
	return modelList{items, "seed", "seeds", []string{"Seed", "Rows", "Size", "Directory"}}
}

// runSeed is `ezdbt seed [seed | text-filter] [options]`. Returns the exit code.
func runSeed(args []string) int {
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

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	seeds, err := findSeeds(projectDir)
	if err != nil {
		fail("Error: could not read dbt seeds. Aborting.", err.Error())
	}
	if len(seeds) == 0 {
		fail("Error: no .csv files found in the project's seed-paths. Aborting.",
			"Seeds are CSV files under seed-paths in dbt_project.yml (default: seeds).")
	}
	list := seedList(seeds, *dirs)

	// an exact name loads straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := exactItem(list.items, pos[0]); found {
			req.selectors = []string{it.selector}
		} else if list.items = filterItems(list.items, pos[0]); len(list.items) == 0 {
			fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if req.selectors == nil {
		table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		if !*dirs {
			for _, s := range seeds {
				if s.size > largeSeed {
					say("Yellow", "Seeds over 1 MB are shown in yellow: they're slow to load, and state:modified won't spot changes to them.")
					fmt.Println()
					break
				}
			}
		}
		say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := prompt("Select " + list.plural + " to load by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := resolveSelection(expandAllSelection(line, len(list.items)), len(list.items))
		if reason != "" {
			say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			req.selectors = append(req.selectors, list.items[id-1].selector)
		}
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, got := prompt("Input 'y' to load the seeds, 'l' to list them first (dbt ls), or 'q' to quit")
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
	if !runDbt(req.args()...) {
		fmt.Println()
		say("Red", "dbt seed reported errors (see above).")
		if !req.fullRefresh {
			say("DarkGray", "If a CSV's columns changed since it was last loaded, try again with --full-refresh.")
		}
		fmt.Print("Once you've fixed them, rerun only what failed with: ")
		say("Magenta", "ezdbt retry")
		return 1
	}
	fmt.Println()
	say("Green", "Seeds loaded.")
	downstream := make([]string, len(req.selectors))
	for i, s := range req.selectors {
		downstream[i] = s + "+"
	}
	fmt.Print("Models built from these seeds aren't updated by loading them. To run them: ")
	next := []string{"run", "--select", strings.Join(downstream, " ")}
	if req.target != "" {
		next = append(next, "--target", req.target)
	}
	say("Magenta", displayCommand(next))
	return 0
}
