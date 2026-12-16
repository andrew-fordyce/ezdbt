package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"ezdbt/internal/dbttest"
)

const ezdbtTestCommand = "EZDBT_TEST_COMMAND"

var ezdbtTestCommands = map[string]func([]string) int{
	"build":         RunBuild,
	"clean":         RunClean,
	"clone":         RunClone,
	"compile":       RunCompile,
	"debug":         RunDebug,
	"docs":          RunDocs,
	"format":        RunFormat,
	"freshness":     RunFreshness,
	"lint":          RunLint,
	"list":          RunList,
	"retry":         RunRetry,
	"run":           RunRun,
	"run-operation": RunRunOperation,
	"seed":          RunSeed,
	"show":          RunShow,
	"snapshot":      RunSnapshot,
	"state-explain": RunStateExplain,
	"test":          RunTest,
}

// TestMain lets the test binary stand in for ezdbt (EZDBT_TEST_COMMAND names the command) and for
// dbt (dbttest.FakeDbt), so end-to-end tests run the real command code in a separate process.
func TestMain(m *testing.M) {
	dbttest.RunFakeDbtIfRequested()
	if name := os.Getenv(ezdbtTestCommand); name != "" {
		run, ok := ezdbtTestCommands[name]
		if !ok {
			fmt.Fprintf(os.Stderr, "ezdbt: unknown test command %q\n", name)
			os.Exit(2)
		}
		os.Exit(run(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// newE2EProject is the standard dbttest project with the fake dbt on its PATH, answering nothing
// until the test calls FakeDbt with responses.
func newE2EProject(t *testing.T) *dbttest.Project {
	t.Helper()
	project := dbttest.NewProject(t)
	project.FakeDbt()
	return project
}

// runEzdbtIn runs `ezdbt args...` in dir with env, typing input, and returns everything it printed
// and its exit code. The test is skipped under `go test -short`.
func runEzdbtIn(t *testing.T, dir string, env []string, input string, args ...string) (string, int) {
	t.Helper()
	if testing.Short() {
		t.Skip("end-to-end test")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args[1:]...)
	cmd.Dir = dir
	cmd.Env = slices.Concat(env, []string{
		ezdbtTestCommand + "=" + args[0],
		"NONSENSE_NO_TIPS=1",
		"NO_COLOR=1",
	})
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	shown := "ezdbt " + strings.Join(args, " ")
	if ctx.Err() != nil {
		t.Fatalf("%s didn't finish within 2 minutes; output:\n%s", shown, out)
	}
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("running %s: %v\nOutput:\n%s", shown, err, out)
	return "", 0
}

// runEzdbt is runEzdbtIn from the project folder with the project's environment.
func runEzdbt(t *testing.T, project *dbttest.Project, input string, args ...string) (string, int) {
	t.Helper()
	return runEzdbtIn(t, project.Root, project.Env, input, args...)
}

func ezdbtCheck(t *testing.T, out string, code, wantCode int, wants ...string) {
	t.Helper()
	failed := false
	if code != wantCode {
		t.Errorf("exit code %d, want %d", code, wantCode)
		failed = true
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q", want)
			failed = true
		}
	}
	if failed {
		t.Logf("ezdbt printed:\n%s", out)
	}
}
