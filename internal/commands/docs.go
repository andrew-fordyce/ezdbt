// docs.go - `ezdbt docs`: choose dbt models, generate the docs site for them (dbt docs generate),
// then serve it in your browser (dbt docs serve). Generating asks the warehouse about every table
// for the catalog (column types and stats), which is the slow part on a big project; picking models
// limits those queries to just them. The site still lists the whole project, but only the picked
// models get catalog details.
//
//	ezdbt docs                      pick models ('a' for the whole project), generate, then serve
//	ezdbt docs stg_orders -u        that model and everything upstream of it
//	ezdbt docs orders               pick from models whose name or path contains "orders"
//	ezdbt docs --dir                pick directories of models
//	ezdbt docs --empty-catalog      skip the warehouse entirely: descriptions and lineage only
//	ezdbt docs --no-compile         reuse the last compile instead of compiling again
//	ezdbt docs --serve-only         serve the docs already generated, without regenerating
//	ezdbt docs --no-serve           generate only
//
// Also: --port N (default 8080), --no-browser, --target X (a different profiles.yml target),
// --exclude X (a dbt selector to leave out).
package commands

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// docsRequest is one `dbt docs generate` plus `dbt docs serve`: what was chosen and the options.
type docsRequest struct {
	selectors    []string // model names, or path:dir with --dir; nil = the whole project
	up, down     dbt.Depth
	exclude      string
	target       string
	noCompile    bool
	emptyCatalog bool
	port         int
	noBrowser    bool
}

// generateArgs is the dbt docs generate command line.
func (r docsRequest) generateArgs() []string {
	args := []string{"docs", "generate"}
	if len(r.selectors) > 0 {
		args = append(args, "--select", dbt.WithLineage(r.selectors, r.up, r.down))
	}
	if r.exclude != "" {
		args = append(args, "--exclude", r.exclude)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	if r.noCompile {
		args = append(args, "--no-compile")
	}
	if r.emptyCatalog {
		args = append(args, "--empty-catalog")
	}
	return args
}

// serveArgs is the dbt docs serve command line.
func (r docsRequest) serveArgs() []string {
	args := []string{"docs", "serve"}
	if r.port != 0 {
		args = append(args, "--port", strconv.Itoa(r.port))
	}
	if r.noBrowser {
		args = append(args, "--no-browser")
	}
	return args
}

// RunDocs is `ezdbt docs [model | text-filter] [options]`. Returns the exit code.
func RunDocs(args []string) int {
	fs, o := flagsFor("docs", "[model | text-filter]")
	var req docsRequest
	dirs := fs.Bool("dir", false, "pick directories of models instead of single models")
	fs.Var(&req.up, "u", "also document upstream parents (-u=N for N generations)")
	fs.Var(&req.down, "d", "also document downstream children (-d=N for N generations)")
	fs.BoolVar(&req.noCompile, "no-compile", false, "reuse the last compile instead of compiling again")
	fs.BoolVar(&req.emptyCatalog, "empty-catalog", false, "skip the warehouse catalog queries (no column types or stats)")
	serveOnly := fs.Bool("serve-only", false, "serve the docs already generated, without regenerating")
	noServe := fs.Bool("no-serve", false, "generate the docs but don't serve them")
	fs.IntVar(&req.port, "port", 0, "port to serve the docs on (dbt's default is 8080)")
	fs.BoolVar(&req.noBrowser, "no-browser", false, "serve without opening a browser")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	fs.StringVar(&req.exclude, "exclude", "", "dbt selector to leave out, e.g. tag:slow")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	if *serveOnly && *noServe {
		ui.Say("Red", "Error: --serve-only and --no-serve can't be used together.")
		return 2
	}
	if *serveOnly && (len(pos) > 0 || *dirs || req.up.String() != "" || req.down.String() != "" || req.noCompile || req.emptyCatalog || req.exclude != "" || req.target != "") {
		ui.Say("Red", "Error: --serve-only serves what's already generated; it only takes --port and --no-browser.")
		return 2
	}
	preflight()
	showTip(*o, "dbt docs builds a website of your project. Generating it asks the warehouse about every\n"+
		"table (the catalog), which is the slow part; picking models limits that to just them. The site\n"+
		"still lists every model, but only the ones you picked get column types and stats.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	if *serveOnly {
		index := filepath.Join(dbt.TargetDir(projectDir), "index.html")
		info, err := os.Stat(index)
		if err != nil {
			ui.Fail("Error: no generated docs found ("+index+" is missing). Aborting.",
				"Generate them first with: ezdbt docs")
		}
		ui.Say("DarkGray", "Docs generated "+ui.Age(time.Since(info.ModTime()).Seconds())+" ago.")
		return serveDocs(req, projectDir, inProjectRoot)
	}

	files, err := dbt.FindFiles(projectDir)
	if err != nil {
		ui.Fail("Error: could not read dbt models. Aborting.", err.Error())
	}
	if len(files) == 0 {
		ui.Fail("Error: no .sql or .py model files found in the project. Aborting.")
	}
	list := listModels(files, dirScope(*dirs))

	// an exact name documents straight away; any other text narrows the list to pick from
	chosen := false
	if len(pos) == 1 {
		if it, found := dbt.ExactItem(list.items, pos[0]); found {
			req.selectors, chosen = it.Selectors(), true
		} else if list.items = dbt.FilterItems(list.items, pos[0]); len(list.items) == 0 {
			ui.Fail(fmt.Sprintf("Error: no %s matches '%s'. Aborting.", list.singular, pos[0]),
				"Check the spelling, or run without a filter to see everything.")
		}
	}

	if !chosen {
		if len(list.items) > 100 {
			ui.Say("Yellow", fmt.Sprintf("Warning: %d %s listed. Pass text to filter the list.", len(list.items), list.plural))
		}
		ui.Table("Available "+list.plural, list.headers, list.rows(), true)
		fmt.Println()
		ui.Say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		ui.Say("DarkGray", "Example: 1 3-5 ^4")
		fmt.Println()
		line, got := ui.Prompt("Select " + list.plural + " to document by ID")
		answer := strings.TrimSpace(line)
		if !got || strings.EqualFold(answer, "q") {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
		// 'a' with no text filter is the whole project, so leave --select off and let dbt document everything
		if strings.EqualFold(answer, "a") && len(pos) == 0 {
			req.selectors = nil
		} else {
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
				req.selectors = append(req.selectors, list.items[id-1].Selectors()...)
			}
		}
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.generateArgs()))
	if !*noServe {
		ui.Say("DarkGray", ui.DisplayCommand(req.serveArgs()))
	}
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	if req.selectors == nil && !req.emptyCatalog {
		ui.Say("Yellow", "The whole project's catalog will be queried, which can take a while. --empty-catalog skips it.")
	}
	fmt.Println()

	line, got := ui.Prompt("Input 'y' to generate the docs, or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case "q":
		ui.Say("DarkGray", "Quit.")
		return 0
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !dbt.RunDbt(req.generateArgs()...) {
		fmt.Println()
		ui.Say("Red", "Generating the docs failed (see above).")
		if req.selectors != nil {
			fmt.Println("Choosing what to document (--select) needs dbt 1.7 or later. Check your version with: dbt --version")
		}
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Docs generated in "+dbt.TargetDir(projectDir)+".")
	if *noServe {
		fmt.Print("Serve them later with: ")
		ui.Say("Magenta", "ezdbt docs --serve-only")
		return 0
	}
	return serveDocs(req, projectDir, inProjectRoot)
}

// serveDocs runs dbt docs serve until the person presses Ctrl+C.
func serveDocs(req docsRequest, projectDir string, inProjectRoot bool) int {
	port := req.port
	if port == 0 {
		port = 8080
	}
	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.serveArgs()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	ui.Say("DarkGray", fmt.Sprintf("Serving at http://localhost:%d. Press Ctrl+C to stop.", port))
	fmt.Println()

	// Ctrl+C is how the server is stopped, so let dbt take it and keep running to say so
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)
	ok := dbt.RunDbt(req.serveArgs()...)
	fmt.Println()
	select {
	case <-interrupted:
		ui.Say("DarkGray", "Stopped serving the docs.")
		return 0
	default:
	}
	if ok {
		return 0
	}
	ui.Say("Red", "Serving the docs failed (see above).")
	fmt.Printf("If port %d is already in use, try another with: ", port)
	ui.Say("Magenta", fmt.Sprintf("ezdbt docs --serve-only --port %d", port+1))
	return 1
}
