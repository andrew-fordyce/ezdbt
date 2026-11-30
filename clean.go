// clean.go - `ezdbt clean`: show what dbt clean is about to delete before it does. dbt clean deletes
// every folder in clean-targets (dbt_project.yml; by default the target folder), so there's nothing
// to pick: instead each folder is listed with its size and what goes with it (the last run's
// results, the --state baseline, installed packages, ...), and anything that looks like a mistake
// (the project itself, model files, files tracked by git) has to be confirmed by typing "delete".
//
//	ezdbt clean            preview, then confirm: 'y' deletes, 'k' keeps target/baseline
//	ezdbt clean --outside  also delete clean-targets outside the project
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// cleanRequest is one `dbt clean`.
type cleanRequest struct {
	outside bool // also delete clean-targets outside the project
}

// args is the dbt clean command line.
func (r cleanRequest) args() []string {
	if r.outside {
		return []string{"clean", "--no-clean-project-files-only"}
	}
	return []string{"clean"}
}

// cleanTargetNames are the clean-targets in dbt_project.yml content, or the target folder when
// it isn't set (dbt's default).
func cleanTargetNames(projectDir, projectYml string) []string {
	names := projectPaths(projectYml, "clean-targets", "")
	if len(names) == 1 && names[0] == "" {
		target := targetDir(projectDir)
		if rel, err := filepath.Rel(projectDir, target); err == nil && within(projectDir, target) {
			target = rel
		}
		return []string{filepath.ToSlash(target)}
	}
	return names
}

// within reports whether path is dir or somewhere inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// cleanLoss is something ezdbt or dbt uses that dbt clean would delete along with a folder.
type cleanLoss struct {
	key  string // what it is, for the advice afterwards
	path string // absolute
	what string
}

// cleanLosses are the things worth knowing about before they're deleted, wherever they live.
func cleanLosses(projectDir, projectYml string) []cleanLoss {
	target := targetDir(projectDir)
	logs := projectSetting(projectYml, "log-path")
	if logs == "" {
		logs = "logs"
	}
	packages := projectSetting(projectYml, "packages-install-path")
	if packages == "" {
		packages = "dbt_packages"
	}
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(projectDir, p)
	}
	losses := []cleanLoss{
		{"results", filepath.Join(target, "run_results.json"), "the last run's results: ezdbt retry, show's failed tests and result: selectors read them"},
		{"manifest", filepath.Join(target, "manifest.json"), "the manifest --state compares with when it compares with target"},
		{"baseline", filepath.Join(target, "baseline"), "your --state baseline (saved with 's' at the --state prompt)"},
		{"docs", filepath.Join(target, "index.html"), "the generated docs site (ezdbt docs makes it again)"},
		{"freshness", filepath.Join(target, "freshness.json"), "the last freshness results (dbt v2)"},
		{"freshness", filepath.Join(target, "sources.json"), "the last source freshness results"},
		{"state-logs", filepath.Join(abs(logs), "state"), "dbt State's logs, which ezdbt state-explain reads"},
		{"packages", abs(packages), "the installed packages: run dbt deps before the next dbt command"},
	}
	for _, c := range findStateFolders(projectDir) {
		losses = append(losses, cleanLoss{"clone-state", filepath.Join(projectDir, c.dir, "manifest.json"),
			"the manifest in " + filepath.ToSlash(c.dir) + ", which ezdbt clone can copy from"})
	}
	return losses
}

// cleanTarget is one clean-targets folder and what deleting it would mean.
type cleanTarget struct {
	name   string // as written in clean-targets
	path   string // absolute
	inside bool   // inside the project; dbt only deletes the others with --no-clean-project-files-only
	exists bool
	files  int
	size   int64
	losses []cleanLoss
	danger []string // reasons it looks like a mistake
}

// inspectCleanTargets looks at each clean-target. tracked counts the files under a folder that git
// tracks.
func inspectCleanTargets(projectDir, projectYml string, names []string, tracked func(path string) int) []cleanTarget {
	projectDir = filepath.Clean(projectDir)
	type source struct{ path, label string }
	var sources []source
	for _, s := range [][2]string{{"model-paths", "models"}, {"seed-paths", "seeds"}, {"macro-paths", "macros"},
		{"snapshot-paths", "snapshots"}, {"test-paths", "tests"}, {"analysis-paths", ""}} {
		for _, p := range projectPaths(projectYml, s[0], s[1]) {
			if p == "" {
				continue
			}
			label := s[0] + " (" + filepath.ToSlash(p) + ")"
			if !filepath.IsAbs(p) {
				p = filepath.Join(projectDir, p)
			}
			sources = append(sources, source{filepath.Clean(p), label})
		}
	}
	losses := cleanLosses(projectDir, projectYml)
	home, _ := os.UserHomeDir()

	var targets []cleanTarget
	for _, name := range names {
		t := cleanTarget{name: name, path: name}
		if !filepath.IsAbs(t.path) {
			t.path = filepath.Join(projectDir, t.path)
		}
		t.path = filepath.Clean(t.path)
		t.inside = within(projectDir, t.path)

		switch {
		case within(t.path, projectDir):
			t.danger = append(t.danger, "holds the whole dbt project")
		case filepath.Dir(t.path) == t.path:
			t.danger = append(t.danger, "is a drive or filesystem root")
		case home != "" && samePath(t.path, home):
			t.danger = append(t.danger, "is your home folder")
		}
		seen := map[string]bool{}
		for _, s := range sources {
			reason := ""
			switch {
			case within(t.path, s.path):
				reason = "holds " + s.label
			case within(s.path, t.path):
				reason = "is inside " + s.label
			}
			if reason != "" && !seen[reason] {
				seen[reason] = true
				t.danger = append(t.danger, reason)
			}
		}

		if info, err := os.Stat(t.path); err == nil && info.IsDir() {
			t.exists = true
			filepath.WalkDir(t.path, func(_ string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					t.files++
					if info, err := d.Info(); err == nil {
						t.size += info.Size()
					}
				}
				return nil
			})
			if n := tracked(t.path); n > 0 {
				t.danger = append(t.danger, fmt.Sprintf("has %d file(s) tracked by git", n))
			}
			for _, l := range losses {
				if within(t.path, l.path) {
					if _, err := os.Stat(l.path); err == nil {
						t.losses = append(t.losses, l)
					}
				}
			}
		}
		targets = append(targets, t)
	}
	return targets
}

// gitTracked counts the files under path that git tracks (0 if it isn't in a git repository).
func gitTracked(projectDir, path string) int {
	cmd := exec.Command("git", "ls-files", "--", path)
	cmd.Dir = projectDir
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	return strings.Count(string(out), "\n")
}

// runClean is `ezdbt clean [--outside]`. Returns the exit code.
func runClean(args []string) int {
	fs, o := flagsFor("clean")
	var req cleanRequest
	fs.BoolVar(&req.outside, "outside", false, "also delete clean-targets outside the project (dbt's --no-clean-project-files-only)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	preflight()
	showTip(*o, "dbt clean deletes every folder listed in clean-targets in dbt_project.yml (by default the target\n"+
		"folder), plus any agent skills dbt installed. Everything in them goes: the last run's results,\n"+
		"the --state baseline, generated docs and, if listed, installed packages. Nothing in the warehouse\n"+
		"changes. This shows what's in each folder first, and 'k' keeps the --state baseline.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml"))
	if err != nil {
		fail("Error: could not read dbt_project.yml. Aborting.", err.Error())
	}
	yml := string(data)
	targets := inspectCleanTargets(projectDir, yml, cleanTargetNames(projectDir, yml),
		func(path string) int { return gitTracked(projectDir, path) })

	// what dbt will actually delete: folders that exist, outside the project only with --outside
	var cleaned []cleanTarget
	dangerous, skippedOutside := false, false
	rows := make([][]cell, len(targets))
	for i, t := range targets {
		status := cell{text: "will be deleted", color: "Yellow"}
		switch {
		case !t.inside && !req.outside:
			status = cell{text: "outside the project: --outside to delete it", color: "DarkGray"}
			skippedOutside = true
		case !t.exists:
			status = cell{text: "not there", color: "DarkGray"}
		case len(t.danger) > 0:
			status = cell{text: "CHECK: " + strings.Join(t.danger, ", "), color: "Red"}
		case !t.inside:
			status = cell{text: "will be deleted (outside the project)", color: "Yellow"}
		}
		if (t.inside || req.outside) && t.exists {
			cleaned = append(cleaned, t)
			dangerous = dangerous || len(t.danger) > 0
		}
		size, files := "", ""
		if t.exists {
			size, files = fileSize(t.size), fmt.Sprint(t.files)
		}
		rows[i] = []cell{{text: t.name}, {text: size}, {text: files}, status}
	}
	table("clean-targets", []string{"Folder", "Size", "Files", "Status"}, rows, false)

	if len(cleaned) == 0 {
		fmt.Println()
		say("Green", "Nothing to delete: none of the clean-targets exist.")
		if skippedOutside {
			fmt.Println("Add --outside to include the ones outside the project.")
		}
		return 0
	}

	baseline := filepath.Join(targetDir(projectDir), "baseline")
	hold := filepath.Join(projectDir, ".ezdbt-baseline")
	baselineGoes, holdFree := false, true
	fmt.Println()
	for _, t := range cleaned {
		if len(t.losses) > 0 {
			say("Gray", "Deleting "+t.name+" also deletes:")
			for _, l := range t.losses {
				say("DarkGray", "  - "+l.what)
				baselineGoes = baselineGoes || l.key == "baseline"
			}
		}
		holdFree = holdFree && !within(t.path, hold)
	}
	if dangerous {
		fmt.Println()
		for _, t := range cleaned {
			for _, d := range t.danger {
				say("Red", "Check: "+t.name+" "+d+".")
			}
		}
		fmt.Println("clean-targets should only list folders dbt generates (target, dbt_packages, logs). Fix")
		fmt.Println("dbt_project.yml unless you really mean to delete these.")
	}
	if skippedOutside {
		say("Yellow", "dbt clean may stop with an error on clean-targets outside the project; --outside deletes them too.")
	}

	_, holdErr := os.Stat(hold)
	canKeep := baselineGoes && holdFree && !dangerous && os.IsNotExist(holdErr)
	if baselineGoes && holdErr == nil {
		say("Yellow", "A baseline kept by an earlier ezdbt clean is still in "+hold+": move it back to "+baseline+" first to use 'k'.")
	}

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCommand(req.args()))
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	keep := false
	if dangerous {
		line, _ := prompt("Type 'delete' to run it anyway, or anything else to quit")
		if !strings.EqualFold(strings.TrimSpace(line), "delete") {
			say("DarkGray", "Quit. Nothing was deleted.")
			return 0
		}
	} else {
		question := "Input 'y' to delete them, or 'q' to quit"
		if canKeep {
			question = "Input 'y' to delete them, 'k' to keep target/baseline and delete the rest, or 'q' to quit"
		}
		line, _ := prompt(question)
		switch answer := strings.ToLower(strings.TrimSpace(line)); {
		case answer == "y":
		case answer == "k" && canKeep:
			keep = true
		case answer == "" || answer == "q":
			say("DarkGray", "Quit. Nothing was deleted.")
			return 0
		default:
			say("Red", "Error: Invalid input. Aborting.")
			return 1
		}
	}

	if keep {
		if err := os.Rename(baseline, hold); err != nil {
			fail("Error: could not move the baseline out of the way, so nothing was deleted. Aborting.", err.Error())
		}
		say("DarkGray", "Moved the baseline to "+hold+" while dbt cleans; it goes back afterwards.")
	}
	fmt.Println()
	ok := runDbt(req.args()...)
	if keep {
		restoreErr := os.MkdirAll(filepath.Dir(baseline), 0o755)
		if restoreErr == nil {
			restoreErr = os.Rename(hold, baseline)
		}
		if restoreErr != nil {
			fmt.Println()
			say("Red", "Error: could not put the baseline back: "+restoreErr.Error())
			fmt.Println("It's safe in " + hold + "; move it to " + baseline + " yourself.")
			return 1
		}
		say("DarkGray", "Put the baseline back in "+baseline+".")
	}
	if !ok {
		fmt.Println()
		say("Red", "dbt clean reported errors (see above).")
		if skippedOutside {
			fmt.Println("If it's about a folder outside the project, add --outside, or take it out of clean-targets.")
		}
		return 1
	}

	fmt.Println()
	say("Green", "Cleaned.")
	lost := map[string]bool{}
	for _, t := range cleaned {
		for _, l := range t.losses {
			lost[l.key] = true
		}
	}
	if lost["packages"] {
		fmt.Println("Run dbt deps to install the packages again before the next dbt command.")
	}
	if lost["results"] {
		fmt.Println("ezdbt retry and show's failed tests have nothing to go on until the next dbt command.")
	}
	if lost["baseline"] && !keep {
		fmt.Println("The --state baseline is gone; save a new one with 's' at the next --state prompt.")
	}
	return 0
}
