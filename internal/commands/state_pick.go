package commands

import (
	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// chooseState settles which folder --state compares with. --state=DIR is used as given. Plain
// --state means the target folder, which nearly every dbt command rewrites, so state:modified there
// means "since the last dbt command". So it asks first: compare with target, save target's
// artifacts as a baseline (target/baseline) that stays put until saved again, or use that baseline.
// cmd is the ezdbt command, for the hint on reusing a baseline. ok is false if the user quit.
func chooseState(projectDir, cmd string, flag dbt.StateFlag) (dir string, results bool, ok bool) {
	if flag.Dir != "" {
		full := flag.Dir
		if !filepath.IsAbs(full) {
			full = filepath.Join(projectDir, full)
		}
		dir, results, err := dbt.StateFolder(projectDir, full)
		if err != nil {
			ui.Fail("Error: --state="+flag.Dir+" has no manifest.json in it. Aborting.",
				"Point it at a folder holding a manifest.json from an earlier dbt command (relative to "+projectDir+").")
		}
		return dir, results, true
	}

	target := filepath.Clean(dbt.TargetDir(projectDir))
	baseline := filepath.Join(target, "baseline")
	tDir, tResults, tErr := dbt.StateFolder(projectDir, target)
	bDir, bResults, bErr := dbt.StateFolder(projectDir, baseline)
	if tErr != nil && bErr != nil {
		ui.Fail("Error: --state needs the manifest.json written by an earlier dbt command. Aborting.",
			tErr.Error()+". Run dbt once (e.g. ezdbt compile) before making your changes.")
	}

	ui.Say("DarkGray", "Nearly every dbt command rewrites "+filepath.Join(target, "manifest.json")+", so comparing with")
	ui.Say("DarkGray", "target shows what's changed since the last one. Save it as a baseline to compare with a fixed point instead.")
	var options []string
	if tErr == nil {
		options = append(options, "'y' to compare with target", "'s' to save target as the baseline and compare with that")
	}
	if bErr == nil {
		saved := ""
		if info, err := os.Stat(filepath.Join(baseline, "manifest.json")); err == nil {
			saved = " (saved " + ui.Age(time.Since(info.ModTime()).Seconds()) + " ago)"
		}
		options = append(options, "'b' to compare with the baseline"+saved)
	}
	options = append(options, "or 'q' to quit")
	fmt.Println()
	line, got := ui.Prompt("Input " + strings.Join(options, ", "))
	choice := strings.ToLower(strings.TrimSpace(line))
	switch {
	case !got || choice == "q":
		ui.Say("DarkGray", "Quit.")
		return "", false, false
	case (choice == "" || choice == "y") && tErr == nil:
		return tDir, tResults, true
	case choice == "b" && bErr == nil:
		ui.Say("DarkGray", "Comparing with the baseline in "+bDir+".")
		return bDir, bResults, true
	case choice == "s" && tErr == nil:
		if err := dbt.SaveBaseline(target, baseline); err != nil {
			ui.Fail("Error: could not save the baseline. Aborting.", err.Error())
		}
		ui.Say("Green", "Saved target's manifest.json and run_results.json to "+baseline+".")
		dir, results, _ := dbt.StateFolder(projectDir, baseline)
		fmt.Print("Until you save again, compare with it straight away using: ")
		ui.Say("Magenta", "ezdbt "+cmd+" --state="+filepath.ToSlash(dir))
		return dir, results, true
	}
	ui.Say("Red", "Error: Invalid input. Aborting.")
	os.Exit(1)
	return "", false, false
}
