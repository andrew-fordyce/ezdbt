// ezdbt - easy dbt. Friendly, interactive wrappers around common dbt commands.
//
//	ezdbt run     [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
//	ezdbt build   [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
//	ezdbt compile [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--target X] [--exclude X]
//	ezdbt test    [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [-x | --fail-fast] [--target X] [--exclude X]
//	ezdbt list    [model | text-filter] [-u[=N]] [-d[=N]] [--type T[,T]] [--target X] [--exclude X]
//	ezdbt seed    [seed | text-filter] [--dir] [--full-refresh] [--empty] [--target X] [--exclude X]
//	ezdbt run-operation [macro | text-filter] [--packages] [--args YAML] [--target X]
//	ezdbt snapshot [snapshot | text-filter] [--target X] [--exclude X]
//	ezdbt freshness [source | model | text-filter] [--tables] [--type source|model] [--target X] [--exclude X]
//	ezdbt retry
//	ezdbt docs    [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--empty-catalog] [--no-compile] [--serve-only | --no-serve] [--port N] [--no-browser] [--target X] [--exclude X]
//	ezdbt debug   [target | text-filter] [--connection]
//	ezdbt format  [model | text-filter] [--dir] [--check] [-l KEY=VALUE]...
//	ezdbt lint    [model | text-filter] [--dir] [--changed] [--fix] [--rules X] [--exclude-rules X] [--config PATH] [--jinja-render-mode M]
//	ezdbt clone   [model | text-filter] [--dir | --modified] [-u[=N]] [-d[=N]] [--state DIR] [--full-refresh] [--threads N] [--target X] [--exclude X]
//	ezdbt state-explain [node | text-filter] [--log-file PATH] (dbt v2, needs dbt State enabled)
//	ezdbt show    [model | test | analysis | text-filter] [--limit N] [--target X]
//	ezdbt show --info [view | text-filter] [--limit N] (dbt v2)
//	ezdbt clean   [--outside]
//	ezdbt deps | parse | check | init | system | environment | invocation | login | version | source
//	                                                        (passed through to dbt as-is; --help works too)
//	ezdbt --version                                         (ezdbt's own version; ezdbt version shows dbt's too)
//
// dbt's own spellings work too: ls (list), fmt (format), env (environment), state explain (state-explain).
//
// An exact model name selects that model straight away; any other text filters the picker list by
// model name or path. --dir picks directories (path: selectors) instead of single models.
// --state picks dbt's state: and result: selectors instead, comparing with target/, a saved target/baseline, or --state=DIR.
// -u / -d add upstream parents / downstream children (dbt's + operator), optionally N generations.
//
// Every command also accepts --no-tip. Any other dbt command is passed through too.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"ezdbt/internal/commands"
	"ezdbt/internal/ui"
)

// version is ezdbt's own version, set when building a release:
//
//	go build -ldflags "-X main.version=v1.0.0"
//
// Without it, the version Go stamps into the build is used: the module version for
// `go install ...@v1.0.0`, or one worked out from git for a local build on Go 1.24+. Otherwise "dev".
var version = "dev"

// ezdbtVersion is the version ezdbt --version reports.
func ezdbtVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

type command struct {
	name    string
	summary string
	run     func(args []string) int
}

// To add a command: write a `func RunSomething(args []string) int` in internal/commands and list it here.
var ezdbtCommands = []command{
	{"run", "interactively choose dbt models and run them", commands.RunRun},
	{"build", "interactively choose dbt models and build them", commands.RunBuild},
	{"compile", "interactively choose dbt models and compile them", commands.RunCompile},
	{"test", "interactively choose dbt models and run their tests", commands.RunTest},
	{"list", "list the project's models, tests, seeds and sources, filtered by text or lineage", commands.RunList},
	{"seed", "interactively choose dbt seeds (CSVs) and load them", commands.RunSeed},
	{"run-operation", "interactively choose a macro, fill in its arguments, and run it", commands.RunRunOperation},
	{"snapshot", "interactively choose dbt snapshots and take them", commands.RunSnapshot},
	{"freshness", "interactively choose dbt sources (and models, on dbt v2) and check how fresh their data is", commands.RunFreshness},
	{"retry", "show what failed in the last dbt command, then rerun just that", commands.RunRetry},
	{"docs", "interactively choose dbt models, generate their docs and serve them", commands.RunDocs},
	{"debug", "interactively choose a profile target and check its setup and connection", commands.RunDebug},
	{"format", "interactively choose dbt models and format their SQL (dbt v2)", commands.RunFormat},
	{"lint", "interactively choose dbt models and lint their SQL, then offer fixes (dbt v2)", commands.RunLint},
	{"clone", "interactively choose dbt models and clone them from another environment (e.g. prod)", commands.RunClone},
	{"state-explain", "see why dbt State ran, skipped or cloned each node in the last run (dbt v2)", commands.RunStateExplain},
	{"show", "interactively choose a model, analysis or failed test and preview its rows", commands.RunShow},
	{"clean", "see what dbt clean would delete (and what depends on it) before it does", commands.RunClean},
	{"deps", "install the packages listed in packages.yml", commands.PassthroughRunner("deps")},
	{"parse", "parse the project and write the manifest, without running anything", commands.PassthroughRunner("parse")},
	{"check", "run the project's configured checks and report pass/fail (dbt v2)", commands.PassthroughRunner("check")},
	{"init", "scaffold a new dbt project or profile (dbt's own interactive prompts)", commands.PassthroughRunner("init")},
	{"system", "update or uninstall the dbt v2 CLI, or install ADBC adapter drivers (dbt v2)", commands.PassthroughRunner("system")},
	{"environment", "show local and dbt platform configuration (dbt platform CLI)", commands.PassthroughRunner("environment")},
	{"invocation", "list active dbt invocations (dbt platform CLI)", commands.PassthroughRunner("invocation")},
	{"login", "sign in to dbt platform (dbt platform CLI)", commands.PassthroughRunner("login")},
	{"version", "show ezdbt's and the installed dbt's versions", commands.PassthroughRunner("version")},
	{"source", "work with sources (source freshness has a picker: ezdbt freshness)", commands.PassthroughRunner("source")},
	{"rpc", "(retired) explain why ezdbt doesn't pass this through", commands.RunRpc},
}

// aliases are dbt's own spellings of commands ezdbt has under another name.
var aliases = map[string]string{"ls": "list", "fmt": "format", "env": "environment"}

// resolveAlias rewrites dbt's spellings (ls, fmt, env, "state explain") to ezdbt's commands.
func resolveAlias(args []string) []string {
	if len(args) >= 2 && args[0] == "state" && args[1] == "explain" {
		return append([]string{"state-explain"}, args[2:]...)
	}
	if name, ok := aliases[args[0]]; ok {
		return append([]string{name}, args[1:]...)
	}
	return args
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: ezdbt <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	for _, c := range ezdbtCommands {
		fmt.Fprintf(w, "  %-13s %s\n", c.name, c.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "run `ezdbt <command> --help` for a command's options, `ezdbt --version` for ezdbt's version")
	fmt.Fprintln(w, "environment: NO_COLOR turns colours off; NONSENSE_NO_TIPS hides the explanatory tips")
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage(os.Stdout)
		return
	}
	if args[0] == "--version" {
		fmt.Println("ezdbt " + ezdbtVersion())
		return
	}
	args = resolveAlias(args)
	commands.Version = ezdbtVersion()
	ui.UseColor = os.Getenv("NO_COLOR") == "" && ui.EnableColor()

	for _, c := range ezdbtCommands {
		if c.name == args[0] {
			os.Exit(c.run(args[1:]))
		}
	}
	// Not one of ezdbt's own commands: pass it through to dbt as-is, so a dbt command ezdbt
	// hasn't caught up with still works, and typos get dbt's own "no such command" error.
	os.Exit(commands.RunPassthrough(args[0], args[1:]))
}
