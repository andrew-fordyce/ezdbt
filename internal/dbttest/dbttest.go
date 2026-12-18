// Package dbttest makes throwaway dbt projects for tests, and a fake dbt to run against them. The
// machine's and the person's own dbt settings (DBT_PROJECT_DIR, DBT_PROFILES_DIR, DBT_TARGET_PATH,
// ~/.dbt) are kept out, so tests behave the same on every computer.
//
// Real dbt needs Python, an adapter and a warehouse, so command tests use FakeDbt instead: a copy
// of the test binary that answers planned argument lists and records every call. A package using
// it must call RunFakeDbtIfRequested first thing in its TestMain.
package dbttest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	fakeDbtPlanEnv = "EZDBT_TEST_DBT_PLAN"
	fakeDbtLogEnv  = "EZDBT_TEST_DBT_LOG"
)

// Project is a throwaway folder, usually holding a dbt project.
type Project struct {
	t    testing.TB
	vars []string // the KEY=value settings that keep dbt isolated

	Root string   // the project folder
	Home string   // the home folder programs see, so ~/.dbt is empty unless a test fills it
	Env  []string // the environment for any program the test starts, including the fake dbt once installed

	planPath string
	logPath  string
}

// NewDir creates an empty folder with no dbt_project.yml, for tests that lay out every file
// themselves.
func NewDir(t testing.TB) *Project {
	t.Helper()
	home := realTempDir(t)
	vars := []string{
		"DBT_PROJECT_DIR=",
		"DBT_PROFILES_DIR=",
		"DBT_TARGET_PATH=",
		"HOME=" + home,
		"USERPROFILE=" + home,
	}
	return &Project{t: t, vars: vars, Root: realTempDir(t), Home: home, Env: environ(vars)}
}

// realTempDir is t.TempDir with symlinks resolved. On macOS the temp folder is under /var, a
// symlink to /private/var, and programs started there see the /private path as their folder.
func realTempDir(t testing.TB) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// NewProject creates a dbt project named test_project with two models: stg_orders, and fct_orders
// built from it.
func NewProject(t testing.TB) *Project {
	t.Helper()
	p := NewDir(t)
	p.WriteFile("dbt_project.yml", "name: test_project\nmodel-paths: [\"models\"]\n")
	p.WriteFile("models/stg_orders.sql", "select 1 as id\n")
	p.WriteFile("models/fct_orders.sql", "select * from {{ ref('stg_orders') }}\n")
	return p
}

// environ is this process's environment plus vars. It is clipped, so appending to it always makes
// a copy rather than two callers sharing (and overwriting) one array.
func environ(vars ...[]string) []string {
	return slices.Clip(slices.Concat(append([][]string{os.Environ()}, vars...)...))
}

// Setenv gives the test's own process the same isolated settings, for tests whose code under test
// reads them itself. Like t.Setenv, it can't be used in parallel tests.
func (p *Project) Setenv() {
	p.t.Helper()
	for _, v := range p.vars {
		name, value, _ := strings.Cut(v, "=")
		p.t.Setenv(name, value)
	}
}

// Path is the full path of name (written with forward slashes) inside the project.
func (p *Project) Path(name string) string {
	return filepath.Join(p.Root, filepath.FromSlash(name))
}

// WriteFile writes content to name inside the project, creating any folders it needs, and returns
// its full path.
func (p *Project) WriteFile(name, content string) string {
	p.t.Helper()
	path := p.Path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// WriteFileAt is WriteFile with the file's modified time set to mod, for code that picks the newest.
func (p *Project) WriteFileAt(name, content string, mod time.Time) string {
	p.t.Helper()
	path := p.WriteFile(name, content)
	if err := os.Chtimes(path, mod, mod); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// ReadFile returns the contents of name inside the project.
func (p *Project) ReadFile(name string) string {
	p.t.Helper()
	data, err := os.ReadFile(p.Path(name))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// Exists reports whether name exists inside the project.
func (p *Project) Exists(name string) bool {
	_, err := os.Stat(p.Path(name))
	return err == nil
}

// Remove deletes name inside the project.
func (p *Project) Remove(name string) {
	p.t.Helper()
	if err := os.Remove(p.Path(name)); err != nil {
		p.t.Fatal(err)
	}
}

// StateArtifacts writes the manifest.json --state needs into dir (relative to the project), plus
// run_results.json when results is true.
func (p *Project) StateArtifacts(dir string, results bool) {
	p.t.Helper()
	p.WriteFile(dir+"/manifest.json", `{"nodes": {}}`)
	if results {
		p.WriteFile(dir+"/run_results.json", `{"results": []}`)
	}
}

// ---------- fake dbt ----------

// Response is what the fake dbt does when called with exactly Args: print Stdout and Stderr, write
// Files (relative to where it runs), and exit with ExitCode.
type Response struct {
	Args     []string          `json:"args"`
	Stdout   string            `json:"stdout,omitempty"`
	Stderr   string            `json:"stderr,omitempty"`
	ExitCode int               `json:"exit_code,omitempty"`
	Files    map[string]string `json:"files,omitempty"`
}

// Respond is a Response that succeeds quietly.
func Respond(args ...string) Response {
	return Response{Args: args}
}

// Call is one run of the fake dbt: its arguments and the folder it ran in.
type Call struct {
	Args []string `json:"args"`
	Dir  string   `json:"dir"`
}

type plan struct {
	Responses []Response `json:"responses"`
}

// FakeDbt puts a fake dbt first on Env's PATH (the first time) and sets what it answers. Called
// with no responses, any call to it fails. The test is skipped under `go test -short`.
func (p *Project) FakeDbt(responses ...Response) {
	p.t.Helper()
	if testing.Short() {
		p.t.Skip("runs a fake dbt; skipped with -short")
	}
	if p.planPath == "" {
		p.installFakeDbt()
	}
	data, err := json.Marshal(plan{Responses: responses})
	if err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(p.planPath, data, 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *Project) installFakeDbt() {
	p.t.Helper()
	exe, err := os.Executable()
	if err != nil {
		p.t.Fatal(err)
	}
	dir := p.t.TempDir()
	name := "dbt"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	copyFile(p.t, exe, filepath.Join(dir, name))
	logs := p.t.TempDir()
	p.planPath = filepath.Join(logs, "plan.json")
	p.logPath = filepath.Join(logs, "calls.jsonl")
	p.Env = environ(p.vars, []string{
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		fakeDbtPlanEnv + "=" + p.planPath,
		fakeDbtLogEnv + "=" + p.logPath,
	})
}

func copyFile(t testing.TB, source, destination string) {
	t.Helper()
	src, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
}

// DbtCalls is every call the fake dbt has had, oldest first.
func (p *Project) DbtCalls() []Call {
	p.t.Helper()
	if p.logPath == "" {
		return nil
	}
	file, err := os.Open(p.logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		p.t.Fatal(err)
	}
	defer file.Close()
	var calls []Call
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var call Call
		if err := json.Unmarshal(scanner.Bytes(), &call); err != nil {
			p.t.Fatal(err)
		}
		calls = append(calls, call)
	}
	if err := scanner.Err(); err != nil {
		p.t.Fatal(err)
	}
	return calls
}

// WantDbtCalls checks the fake dbt was called with exactly each argument list in order, every time
// from the project folder. With no arguments it checks dbt wasn't called at all.
func (p *Project) WantDbtCalls(want ...[]string) {
	p.t.Helper()
	p.WantDbtCallsIn(p.Root, want...)
}

// WantDbtCallsIn is WantDbtCalls for a project in dir rather than the project folder, e.g. one
// ezdbt found below it.
func (p *Project) WantDbtCallsIn(dir string, want ...[]string) {
	p.t.Helper()
	calls := p.DbtCalls()
	got := make([][]string, len(calls))
	for i, call := range calls {
		got[i] = call.Args
		if call.Dir != dir {
			p.t.Errorf("dbt %q ran from %q, want %q", call.Args, call.Dir, dir)
		}
	}
	if want == nil {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		p.t.Errorf("dbt calls = %q, want %q", got, want)
	}
}

// RunFakeDbtIfRequested acts as dbt and exits when this test binary was started as the fake dbt.
// Otherwise it returns straight away. Call it first in TestMain.
func RunFakeDbtIfRequested() {
	planPath := os.Getenv(fakeDbtPlanEnv)
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), filepath.Ext(os.Args[0]))
	if planPath == "" || !strings.EqualFold(name, "dbt") {
		return
	}
	os.Exit(fakeDbt(planPath, os.Args[1:]))
}

func fakeDbt(planPath string, args []string) int {
	cwd, _ := os.Getwd()
	if logPath := os.Getenv(fakeDbtLogEnv); logPath != "" {
		file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 98
		}
		_ = json.NewEncoder(file).Encode(Call{Args: args, Dir: cwd})
		_ = file.Close()
	}
	data, err := os.ReadFile(planPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 98
	}
	var pl plan
	if err := json.Unmarshal(data, &pl); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 98
	}
	for _, response := range pl.Responses {
		if !slices.Equal(response.Args, args) {
			continue
		}
		for name, content := range response.Files {
			path := filepath.Join(cwd, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 98
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 98
			}
		}
		fmt.Print(response.Stdout)
		fmt.Fprint(os.Stderr, response.Stderr)
		return response.ExitCode
	}
	fmt.Fprintf(os.Stderr, "fake dbt: unexpected arguments %q\n", args)
	return 97
}
