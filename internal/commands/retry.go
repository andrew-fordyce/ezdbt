// retry.go - `ezdbt retry`: rerun only what errored, failed or was skipped in the last dbt command.
// Shows which command that was and what went wrong before asking, then reports what's still
// failing.
//
//	ezdbt retry
//
// dbt retry reads target/run_results.json, which most dbt commands overwrite, so it always repeats
// the most recent one, with that command's own options (--select, --target, --full-refresh...).
// Needs dbt 1.6 or later.
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// retryStatuses are the statuses dbt retry reruns. Warnings and passes are left alone.
var retryStatuses = map[string]bool{"error": true, "fail": true, "skipped": true, "runtime error": true, "partial success": true}

// retryRows is a table row for each node dbt retry would rerun, plus how many of each status there are.
func retryRows(results dbt.RunResults) (rows [][]ui.Cell, counts map[string]int) {
	counts = map[string]int{}
	for _, r := range results.Results {
		counts[r.Status]++
		if !retryStatuses[r.Status] {
			continue
		}
		color := "Red"
		if r.Status == "skipped" {
			color = "DarkGray"
		}
		kind, name := dbt.NodeName(r.UniqueID)
		message := strings.Join(strings.Fields(r.Message), " ")
		if r.Status == "skipped" && message == "" {
			message = "skipped because something upstream failed"
		}
		rows = append(rows, []ui.Cell{{Text: r.Status, Color: color}, {Text: kind}, {Text: name}, {Text: ui.Truncate(message, 70), Color: "DarkGray"}})
	}
	return rows, counts
}

// RunRetry is `ezdbt retry`. Returns the exit code.
func RunRetry(args []string) int {
	fs, o := flagsFor("retry")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	preflight()
	showTip(*o, "dbt retry reruns only what errored, failed or was skipped in the most recent dbt command, with\n"+
		"that command's own options. It reads target/run_results.json, which most dbt commands overwrite, so\n"+
		"fix the cause first and retry before running anything else.")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	resultsPath := filepath.Join(dbt.TargetDir(projectDir), "run_results.json")
	last, found := dbt.ReadRunResults(resultsPath, time.Time{})
	if !found {
		fmt.Println()
		ui.Say("Yellow", "Nothing to retry: there's no readable run_results.json yet.")
		fmt.Println("dbt writes it when a command such as run, build or test finishes.")
		return 0
	}

	fmt.Println()
	fmt.Print("Last command: ")
	ui.Say("Magenta", last.Command())
	if at, err := time.Parse(time.RFC3339Nano, last.Metadata.GeneratedAt); err == nil {
		ui.Say("DarkGray", "Finished "+ui.Age(time.Since(at).Seconds())+" ago.")
	}

	rows, counts := retryRows(last)
	if len(rows) == 0 {
		fmt.Println()
		ui.Say("Green", "Nothing to retry: nothing errored, failed or was skipped in that command.")
		return 0
	}
	ui.Table("To retry", []string{"Status", "Type", "Name", "Message"}, rows, false)
	var summary []string
	for _, s := range []string{"error", "runtime error", "fail", "partial success", "skipped"} {
		if counts[s] > 0 {
			summary = append(summary, fmt.Sprintf("%d %s", counts[s], s))
		}
	}
	line := fmt.Sprintf("%d to retry: %s.", len(rows), strings.Join(summary, ", "))
	if counts["warn"] == 1 {
		line += " 1 warning isn't retried."
	} else if counts["warn"] > 1 {
		line += fmt.Sprintf(" %d warnings aren't retried.", counts["warn"])
	}
	ui.Say("Gray", line)
	fmt.Println()

	answer, got := ui.Prompt("Input 'y' to retry them, or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(answer)) {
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
	var before time.Time
	if info, err := os.Stat(resultsPath); err == nil {
		before = info.ModTime()
	}
	succeeded := dbt.RunDbt("retry")
	fmt.Println()
	if succeeded {
		ui.Say("Green", "Retry complete: everything that was retried now passes.")
		return 0
	}

	// unchanged results mean dbt never got as far as retrying (e.g. a dbt older than 1.6)
	after, found := dbt.ReadRunResults(resultsPath, before.Add(time.Nanosecond))
	if !found {
		ui.Say("Red", "dbt retry stopped before running anything (see above).")
		fmt.Print("It needs dbt 1.6 or later. Check your version with: ")
		ui.Say("Magenta", "dbt --version")
		return 1
	}
	if rows, _ := retryRows(after); len(rows) > 0 {
		ui.Table("Still failing", []string{"Status", "Type", "Name", "Message"}, rows, false)
		fmt.Println()
	}
	ui.Say("Red", "Some of it still fails (see above).")
	fmt.Print("Fix the cause, then retry again with: ")
	ui.Say("Magenta", "ezdbt retry")
	return 1
}
