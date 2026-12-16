// list.go - `ezdbt list`: list what's in the dbt project (models, tests, seeds, snapshots,
// sources...) as one table, optionally narrowed by text or following a model's lineage. Nothing is
// run.
//
//	ezdbt list                      everything dbt knows about in the project
//	ezdbt list orders               only things whose name or path contains "orders" (tests too)
//	ezdbt list orders --type test   only the tests that mention orders
//	ezdbt list stg_orders -d        stg_orders and everything downstream of it (-d=2: two generations)
//	ezdbt list orders -u            every model matching "orders", plus everything upstream of them
//
// Also: --type model,seed (one or more resource types), --target X, --exclude X.
//
// Runs dbt ls --output json (parsed line by line) and shows one table (type, name, path) grouped by
// type with counts. Unlike dbt's --select, the text filter is applied here, as a plain substring
// match on any resource's name or path, so it finds a model's tests, sources and seeds too. With -u
// / -d the filter instead chooses the models to start from, and the list follows their lineage.
package commands

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// listRequest is one `dbt ls`: what to start from and which resource types to list.
type listRequest struct {
	selectors []string // model names to follow lineage from (empty = the whole project)
	up, down  dbt.Depth
	types     []string // dbt resource types, e.g. model, test
	exclude   string
	target    string
}

// args is the dbt ls command line. JSON output gives each node's type and path, not just its name.
func (r listRequest) args() []string {
	args := []string{"ls"}
	if len(r.selectors) > 0 {
		args = append(args, "--select", dbt.WithLineage(r.selectors, r.up, r.down))
	}
	for _, t := range r.types {
		args = append(args, "--resource-type", t)
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return append(args, "--output", "json")
}

var listTypeColor = map[string]string{
	"model": "Cyan", "seed": "Green", "snapshot": "Blue", "test": "Yellow", "unit_test": "Yellow",
	"source": "Magenta",
}

// RunList is `ezdbt list [model | text-filter] [options]`. Returns the exit code.
func RunList(args []string) int {
	fs, o := flagsFor("list", "[model | text-filter]")
	var req listRequest
	typeList := fs.String("type", "", "only list these resource types, e.g. test or model,seed")
	fs.Var(&req.up, "u", "list the filter's models plus their upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "list the filter's models plus their downstream children (-d=N for N generations)")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	req.types = dbt.ResourceTypes(*typeList)
	filter := ""
	if len(pos) == 1 {
		filter = pos[0]
	}
	lineage := req.up.String() != "" || req.down.String() != ""
	if lineage && filter == "" {
		ui.Fail("Error: -u and -d need a model to start from. Aborting.",
			"Example: ezdbt list stg_orders -d")
	}
	preflight()
	showTip(*o, "dbt list (ls) shows what dbt has found in the project without running anything. The text filter\n"+
		"matches names and paths of every kind of resource, so 'ezdbt list orders' also shows the tests and\n"+
		"sources for orders. With -u / -d the filter picks models and the list follows their lineage instead.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	// with lineage, the filter chooses the models to start from (an exact name wins over partial matches)
	if lineage {
		files, err := dbt.FindFiles(projectDir)
		if err != nil {
			ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
		}
		items := dbt.Models(files)
		if it, found := dbt.ExactItem(items, filter); found {
			items = []dbt.Item{it}
		} else {
			items = dbt.FilterItems(items, filter)
		}
		if len(items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no model matches '%s'. Aborting.", filter),
				"Check the spelling, or run ezdbt list without -u / -d to search tests, seeds and sources too.")
		}
		for _, it := range items {
			req.selectors = append(req.selectors, it.Selector)
		}
	}

	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	out, exit := dbt.DbtCode(req.args()...)
	nodes, other := dbt.ParseListOutput(out)
	if exit != 0 {
		fmt.Println()
		for _, line := range other {
			fmt.Println(line)
		}
		if exit == -1 {
			ui.Fail("Error: could not run dbt. Aborting.", "Check dbt is installed and on your PATH.")
		}
		ui.Fail("Error: dbt ls failed (see above). Aborting.",
			"This usually means the project doesn't parse, or profiles.yml / --target is wrong. Try: dbt debug")
	}

	if !lineage && filter != "" {
		f := strings.ToLower(strings.ReplaceAll(filter, `\`, "/"))
		kept := nodes[:0]
		for _, n := range nodes {
			if strings.Contains(strings.ToLower(n.Name+" "+n.Path), f) {
				kept = append(kept, n)
			}
		}
		nodes = kept
	}
	if len(nodes) == 0 {
		fmt.Println()
		if filter != "" && !lineage {
			ui.Say("Yellow", fmt.Sprintf("Nothing matches '%s'.", filter))
		} else {
			ui.Say("Yellow", "dbt listed nothing for that selection.")
		}
		return 0
	}

	sort.SliceStable(nodes, func(i, j int) bool {
		if a, b := dbt.ResourceTypeRank(nodes[i].Type), dbt.ResourceTypeRank(nodes[j].Type); a != b {
			return a < b
		}
		if nodes[i].Type != nodes[j].Type {
			return nodes[i].Type < nodes[j].Type
		}
		return nodes[i].Path+nodes[i].Name < nodes[j].Path+nodes[j].Name
	})
	rows := make([][]ui.Cell, len(nodes))
	counts := map[string]int{}
	var order []string
	for i, n := range nodes {
		rows[i] = []ui.Cell{{Text: n.Type, Color: listTypeColor[n.Type]}, {Text: n.Name}, {Text: n.Path, Color: "DarkGray"}}
		if counts[n.Type] == 0 {
			order = append(order, n.Type)
		}
		counts[n.Type]++
	}
	ui.Table("", []string{"Type", "Name", "Path"}, rows, false)

	var summary []string
	for _, t := range order {
		summary = append(summary, fmt.Sprintf("%d %s", counts[t], dbt.ResourceTypePlural(t, counts[t])))
	}
	ui.Say("Gray", strings.Join(summary, ", "))

	// next step: build what was listed
	if lineage && counts["model"] > 0 {
		fmt.Println()
		fmt.Print("To build these models and run their tests: ")
		ui.Say("Magenta", ui.DisplayCommand([]string{"build", "--select", dbt.WithLineage(req.selectors, req.up, req.down)}))
		if cwd, _ := os.Getwd(); !dbt.SamePath(cwd, projectDir) {
			ui.Say("DarkGray", "(from "+projectDir+")")
		}
	} else if filter != "" && counts["model"] > 0 {
		fmt.Println()
		fmt.Print("To pick from these models and run them: ")
		ui.Say("Magenta", "ezdbt run "+filter)
	}
	return 0
}
