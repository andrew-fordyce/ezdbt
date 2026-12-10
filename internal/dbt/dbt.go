// Package dbt runs dbt and finds what it works on: the dbt project, profiles.yml, model files and
// the target folder. Nothing here prints anything or knows about any particular ezdbt command.
package dbt

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
)

// WorkDir is the folder dbt runs in ("" = the current folder). Commands set it to the dbt
// project root, because dbt resolves dbt_project.yml and path: selectors from where it runs.
var WorkDir string

func DbtCommand(args ...string) *exec.Cmd {
	cmd := exec.Command("dbt", args...)
	cmd.Dir = WorkDir
	return cmd
}

// DbtCode runs a dbt command and returns its captured output and exit code (-1 if dbt could not
// be run at all). Some dbt commands use the exit code to convey status.
func DbtCode(args ...string) (string, int) {
	out, err := DbtCommand(args...).Output()
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	return string(out), -1
}

// Dbt runs a dbt command and returns its captured output and whether it exited successfully.
func Dbt(args ...string) (string, bool) {
	out, code := DbtCode(args...)
	return out, code == 0
}

// RunDbt runs a dbt command and lets its output go straight to the terminal (use this when the
// person should see what dbt says). Dbt inherits our keyboard, so anything that needs user input
// will work.
func RunDbt(args ...string) bool {
	return RunDbtEnv(nil, args...)
}

// RunDbtEnv is RunDbt with extra environment variables (KEY=value) set for that one command.
func RunDbtEnv(extraEnv []string, args ...string) bool {
	cmd := DbtCommand(args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return cmd.Run() == nil
}

var versionLine = regexp.MustCompile(`(?m)^\s*(?:dbt(?:-fusion)?\s+|(?:-\s*)?installed(?: version)?:\s*)v?(\d+)\.`)

// ParseMajor reads the major version from `dbt --version` output: "dbt 2.0.1" (v2),
// "dbt-fusion 2.0.0-beta.40" (Fusion previews) or "  - installed: 1.7.6" (v1). 0 means unknown,
// e.g. the dbt platform CLI, which reports its own version rather than dbt's.
func ParseMajor(out string) int {
	m := versionLine.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// MajorVersion runs `dbt --version` and returns dbt's major version, or 0 if it can't tell.
func MajorVersion() int {
	out, _ := DbtCode("--version")
	return ParseMajor(out)
}
