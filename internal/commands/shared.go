package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// openProject finds the dbt project (see dbt.ProjectDir), asking which when several turn up at
// the same depth, then points dbt at it and says which it is. ezdbt ends there when there's no
// project or the person quits. inProjectRoot reports whether ezdbt was started in the project
// folder itself, i.e. whether dbt's command needs a "(from ...)" note.
func openProject() (projectDir string, inProjectRoot bool) {
	found, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.", err.Error(),
			"Point DBT_PROJECT_DIR at your dbt project, or unset it, then try again.")
	}
	if found.Searched > 0 {
		ui.Say("DarkGray", fmt.Sprintf("Searched %d folders below %s for a dbt project.", found.Searched, strings.Join(found.Roots, " and ")))
	}
	if found.Dir == "" && len(found.Candidates) == 0 {
		looked := fmt.Sprintf("Looked in: DBT_PROJECT_DIR, here and every parent folder, and up to %d folder levels below here", dbt.ProjectSearchDepth)
		if len(found.Roots) > 1 {
			looked += " and below the Git repo root"
		}
		guidance := []string{looked + "."}
		if found.HitDepthLimit {
			guidance = append(guidance, fmt.Sprintf("There were folders deeper than %d levels that weren't searched.", dbt.ProjectSearchDepth))
		}
		ui.Fail("Error: could not find a dbt project. Aborting.",
			append(guidance, "Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")...)
	}
	if found.Dir == "" {
		found.Dir = pickProject(found.Candidates, found.Base)
	}

	dbt.WorkDir = found.Dir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", found.Dir, found.Source))
	cwd, _ := os.Getwd()
	return found.Dir, dbt.SamePath(cwd, found.Dir)
}

// pickProject asks which of several dbt projects found below base to use.
func pickProject(candidates []string, base string) string {
	fmt.Println()
	ui.Say("Yellow", fmt.Sprintf("Found %d dbt projects at the same depth below %s, so you need to pick one.", len(candidates), base))
	rows := make([][]ui.Cell, len(candidates))
	for i, dir := range candidates {
		shown := dir
		if rel, err := filepath.Rel(base, dir); err == nil {
			shown = rel
		}
		rows[i] = []ui.Cell{{Text: shown}}
	}
	ui.Table("dbt projects", []string{"Project folder"}, rows, true)
	fmt.Println()
	line, ok := ui.Prompt("Select the dbt project to use by ID, or 'q' to quit")
	answer := strings.TrimSpace(line)
	if !ok || strings.EqualFold(answer, "q") {
		ui.Say("DarkGray", "Quit.")
		os.Exit(0)
	}
	id, err := strconv.Atoi(answer)
	if err != nil || id < 1 || id > len(candidates) {
		ui.Fail(fmt.Sprintf("Error: '%s' is not a project ID (1-%d). Aborting.", answer, len(candidates)))
	}
	fmt.Println()
	return candidates[id-1]
}

// ---------- small helpers ----------

func exitCode(success bool) int {
	if success {
		return 0
	}
	return 1
}
