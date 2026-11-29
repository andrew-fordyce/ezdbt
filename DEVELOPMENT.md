# ezdbt development

## Layout

Everything is one Go package (standard library only), so files share each other's functions.

- `main.go` - the command list; picks the command from the first argument
- `common.go` - shared plumbing: colours and `say`, running dbt (`runDbt` streams output, `dbtCode`
  captures it), project and profiles.yml detection, reading `dbt_project.yml` settings
  (`projectPaths`), model file discovery, dbt artifact helpers (`targetDir`, `age`), the `table`
  renderer, `prompt`, the ID-selection grammar (`resolveSelection`), and flag parsing
  (`flagsFor`, `parseFlags`, `parseFlagsInterspersed`, `showTip`)
- `models.go` - what the model commands share: the model / directory pick list (`listModels`),
  exact-name and text-filter matching, and the `-u` / `-d` lineage flag (`depth`, `withLineage`)
- `<command>.go` - one file per command, holding its whole workflow
- `term_windows.go` / `term_notwindows.go` - turn on ANSI colour (chosen per OS at build time)

## How a command is written

Like ezgit, each command file holds its whole workflow inline in `run<Name>(args []string) int`:
flags, tip, finding the project, the picker, the confirm prompt, running dbt, and what to say
afterwards. Only genuinely shared helpers live in `common.go` / `models.go`.

Next to it sits a request type (`runRequest`, `docsRequest`, ...) whose `args()` (and `listArgs()`
for the `l` preview) builds the dbt command line from what was picked. Keeping the command line in
one small method makes it easy to unit-test without running dbt.

Notes on individual commands:

- `ls.go` - parses `dbt ls --output json` line by line and text-filters every resource type itself
- `snapshot.go` - finds snapshots in `snapshot-paths` itself: `.sql` blocks and YAML with `relation:`
- `freshness.go` - reads `sources:` YAML by hand; summarises `target/sources.json` afterwards
- `retry.go` - no picker; reads `run_results.json` before and after `dbt retry`
- `docs.go` - 'a' leaves `--select` off; serves until Ctrl+C, which it catches to exit cleanly
- `debug.go` - target picker; reads the project's profile from profiles.yml by hand and fills in `env_var()`
- `format.go` - picks become file paths, not selectors; one `dbt format` per path

YAML is parsed by hand (indentation and `key:` lines) to stay dependency-free, so stick to the
shapes dbt projects actually use and test them against real files.

## Adding a command

1. Write `func runSomething(args []string) int` in `something.go`. For a model picker, copy the
   closest existing command (`test.go` is the simplest) and change what's specific.
2. Add one line to `commands` in `main.go`, and the usage line in its header comment.
3. Add a `something_test.go` covering the request's `args()` and any parsing.
4. Add it to the command list and a short section in `README.md`, and a line above.

## Build and test

```bash
go vet ./...
go test ./...
go build -o ezdbt .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ezdbt.exe .
```

CI (`.github/workflows/ci.yml`) runs the tests and builds for Linux and Windows on every push to
main and every pull request. The test step ends in `|| true`, so failing tests don't fail the build.

Unit tests cover command lines and parsing. To try a whole workflow without a warehouse, put a fake
`dbt` first on your PATH that echoes its arguments, and pipe answers into the prompts:

```powershell
mkdir $env:TEMP\fakedbt; '@echo FAKE-DBT args=%*' | Set-Content $env:TEMP\fakedbt\dbt.cmd
$env:PATH = "$env:TEMP\fakedbt;$env:PATH"; $env:NO_COLOR = 1
cd path\to\dbt\project
"1", "y" | ezdbt run --no-tip
```

A fake `dbt` can also write `target/run_results.json` or `target/sources.json` to test what
`retry` and `freshness` do with dbt's results.
