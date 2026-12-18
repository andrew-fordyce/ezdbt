# ezdbt

Friendly, interactive wrappers around dbt. A Go port of the dbt helpers in my 
PowerShell module, built the same way as ezgit: each command lets you pick what to act
on from a table, shows the exact dbt command, and asks before running it.

In a very early draft state, i'm not sure that i'd recommend using it unless you want to 
help me find all the bugs.

## Install
#### Download a release
Prebuilt Linux, macOS and Windows binaries are attached to the
[GitHub releases](https://github.com/andrew-fordyce/ezdbt/releases). Download
the archive for your platform (`.zip` on Windows, `.tar.gz` elsewhere), extract the `ezdbt`
(or `ezdbt.exe`) binary inside it, and put it somewhere on your `PATH`.
#### Build from source
Requires Go 1.22 or newer.
```text
git clone https://github.com/andrew-fordyce/ezdbt.git
cd ezdbt
go build -trimpath -ldflags="-s -w" -o ezdbt .
```
On Windows, build `ezdbt.exe` instead:
```text
go build -trimpath -ldflags="-s -w" -o ezdbt.exe .
```

## Usage
Run ezdbt from anywhere inside a dbt project, with `dbt` on your `PATH`:
```text
ezdbt <command> [options]
```
Use `ezdbt --help` for the complete command list, or
`ezdbt <command> --help` for command-specific options. Most commands also
provide an explanatory tip; suppress it for one invocation with `--no-tip`.

## Commands

| Command | What it does |
| --- | --- |
| `run` | Run the chosen models |
| `build` | Build the chosen models (run, then test, seed and snapshot in DAG order) |
| `compile` | Compile the chosen models (render Jinja and resolve references) without running them |
| `test` | Run the tests attached to the chosen models |
| `list` (or `ls`) | List the project's models, tests, seeds, snapshots and sources in one table, without running anything |
| `seed` | Load the chosen seeds (CSV files) into the warehouse as tables |
| `run-operation` | Choose a macro, answer a prompt for each of its arguments, and run it (the `--args` YAML is built for you) |
| `snapshot` | Take the chosen snapshots |
| `freshness` | Check how fresh the chosen sources' (and on dbt v2, models') data is, then summarise what needs attention |
| `retry` | Show what errored, failed or was skipped in the last dbt command, then rerun just that (`dbt retry`, dbt 1.6+) |
| `docs` | Generate the docs site with catalog queries for just the chosen models, then serve it |
| `debug` | Choose a profile target, see its settings and any unset env vars, then check it (`dbt debug`) |
| `format` | Format the chosen models' SQL with your `.sqlfluff` layout rules (`dbt format`, dbt v2) |
| `lint` | Lint the chosen models' SQL against your `.sqlfluff` rules, then offer to apply the auto-fixes (`dbt lint`, dbt v2) |
| `clone` | Clone the chosen models from another environment (usually prod) into your target (`dbt clone`) |
| `state-explain` | Pick a node for the full `--verbose` breakdown of why dbt State ran, skipped or cloned it (`dbt state explain`, dbt v2) |
| `show` | Preview the first rows of a chosen model, analysis, or test that failed in the last run (`dbt show`); on dbt v2, `--info` queries the dbt Information Schema instead |
| `clean` | See what `dbt clean` would delete and what goes with it (last run's results, the `--state` baseline, packages), then confirm; `k` keeps the baseline |
| `deps`, `parse`, `check`, `init`, `system`, `environment`, `invocation`, `login`, `version`, `source` | Nothing to pick, so these just run with project detection and a tip; see [passthrough.go](internal/commands/passthrough.go) |

Every command also takes `--no-tip` and `--help`. dbt's own spellings work too: `ls` (`list`),
`fmt` (`format`), `env` (`environment`) and `state explain` (`state-explain`). Any dbt command not
listed above (e.g. a future dbt command) is passed through to dbt the same way, with no tip and no
project detection.

## Choosing what to act on

The model commands (`run`, `build`, `compile`, `test`, `docs`, `format`, `lint`, `clone`) share one picker; `list`,
`seed`, `run-operation`, `snapshot`, `freshness`, `debug` and `show` use the same pattern for their own lists.

| Argument / flag | Effect |
|-----------------|--------|
| `stg_orders` | An exact name skips the picker and selects that model |
| `orders` | Any other text filters the picker to models whose name or path contains it. `*` matches any run of characters, so `3993*strang` finds `AR3993__int__srt_18_strangulation_claims` (quote it in bash/zsh, e.g. `'3993*strang'`, so the shell doesn't expand it) |
| `--scope=X` | Start the picker on `model`s, `directory`s (`path:models/staging`) or `layer`s, the top-level folders in a model path (`path:models/marts`). The first letter works too: `--scope=d` (`run`, `build`, `compile`, `test`, `clone`) |
| `--dir` | Pick directories instead of single models: `--scope=directory` (`docs`, `format` and `lint` have only this one) |
| `--state[=DIR]` | Pick dbt's `state:` and `result:` selectors instead of models, comparing with target, a saved baseline, or `DIR` (`run`, `build`, `compile`, `test`; see [state_pick.go](internal/commands/state_pick.go)) |
| `-u` / `-u=N` | Also select upstream parents of everything picked: all generations (`+model`) or N (`N+model`) |
| `-d` / `-d=N` | Also select downstream children of everything picked: all generations (`model+`) or N (`model+N`) |
| `--exclude X` | Pass a dbt selector to `--exclude`, e.g. `tag:slow` |
| `--target X` | Use a profiles.yml target other than the default |

Flags can go before or after the model/filter argument. Use `-u=2`, not `-u 2`: a separate `2` is
read as a text filter.

At the picker prompt:
- `1 3 5` - those IDs
- `1-5` (or `1..5`, `1.5`) - a range
- `1-10 ^3 ^5` - a range minus some
- `a` - everything listed
- `m`, `d`, `l` (or `model`, `directory`, `layer`) - switch the list to models, directories or
  layers, keeping any text filter (`run`, `build`, `compile`, `test`, `clone`)
- `q` - quit

Models that sit directly in a model path (e.g. `models/fct_orders.sql`) get one `models/*` row
in the directory and layer lists. It selects them by name, since `path:models` would select the
whole project.

`run`, `build`, `compile`, `test` and `clone` also take dbt's
[graph operators](https://docs.getdbt.com/reference/node-selection/graph-operators) on each ID or
range, so one pick can mix lineage:

| Input | Selects |
|-------|---------|
| `+1` | model 1 and all its parents |
| `1+` | model 1 and all its children |
| `+1+` | both |
| `@1` | model 1, its children, and all their parents |
| `+1-3` | each of models 1 to 3 with their parents |
| `^2+` | leaves out model 2 and its children |

In those commands, a `^` pick is also passed to dbt as `--exclude`, so `+1 ^2+` becomes
`--select +fct_orders --exclude stg_orders+`, and its operators exclude the lineage as well.
That goes alongside any `--exclude` flag. The `-u` and `-d` flags still apply to every pick, but
only add an operator on a side the pick doesn't already cover, so `+1` with `-u -d` is
`+fct_orders+` rather than `++fct_orders+`. With `--state`, the operators work on the state
selectors' IDs too, e.g. `1+` for `result:error+`.

The other pickers (`docs`, `format`, `lint`, `seed`, `snapshot`, `freshness`, ...) choose things
graph operators don't apply to, or pass names dbt doesn't select by graph, so they take plain IDs.

Then the dbt command is shown and you confirm: `y` (or Enter) runs it, `l` previews the selection
with `dbt ls` (`run`, `build`, `compile`, `test`, `seed`, `snapshot`), and `q` quits. dbt always runs from the project
root, so ezdbt works from any subfolder.

## Project detection

ezdbt looks for the dbt project (the folder holding `dbt_project.yml`) in this order, as
`Start-Dbt` does:

1. the `DBT_PROJECT_DIR` environment variable, which must point at one
2. the current folder, then each parent folder (dbt's own default), passing over installed
   packages' projects in `dbt_packages` / `dbt_modules`
3. up to 5 folder levels below the current folder, so a repo with its project in `dbt/` works
   from the repo root
4. the same search below the git repository root, if you're in one (git is optional)

The downward searches stop at the shallowest level with a project, and don't enter hidden folders
(`.git`, `.venv`, ...), `dbt_packages`, `dbt_modules`, `target`, `logs`, `node_modules`, symlinks
or junctions. If several projects turn up at the same level, ezdbt lists them and asks which to
use. Models are found under the project's `model-paths` (default `models`).

## Configuration

- `DBT_PROJECT_DIR` sets the dbt project folder, if ezdbt can't find it.
- `NO_COLOR` disables coloured output.
- `NONSENSE_NO_TIPS` disables explanatory tips for every command.
- `--no-tip` disables the tip for one command.

## Development

Build and run a local copy:

```text
go build -o ezdbt .
cd path\to\a\dbt-project
path\to\ezdbt\ezdbt run
```

Run the test suite, static checks, and formatting check:

```text
go test ./...
go vet ./...
gofmt -l .
```

For a local build that reports a version, stamp it so `ezdbt --version` shows it (`go install ...@v1.0.0` builds
get it from the module version automatically):

```bash
go build -trimpath -ldflags="-s -w -X main.version=$(git describe --tags)" -o ezdbt .
```

Pushing a `v*` tag runs `.github/workflows/release.yml`, which tests, then publishes a GitHub
release with one archive per platform (`ezdbt-<version>-<os>-<arch>.zip` on Windows, `.tar.gz`
elsewhere) holding just the `ezdbt`/`ezdbt.exe` binary, plus `checksums.txt`:

```bash
git tag v1.0.0
git push origin v1.0.0
```

The continuous integration workflow (`.github/workflows/ci.yml`) runs `go vet` and the tests on
Linux, Windows and macOS, then builds Linux amd64, Windows amd64 and macOS arm64 binaries, on every
push to main and every pull request. A failing test fails the check.

Unit tests cover command lines and parsing. End-to-end tests (`*_e2e_test.go`) run the real
commands against a throwaway dbt project and a fake `dbt` built from the test binary, both from
[internal/dbttest](internal/dbttest/dbttest.go): `newE2EProject` writes the project,
`project.FakeDbt(dbttest.Respond(args...))` says which dbt calls to expect, and `runEzdbt` pipes
answers into the prompts. `go test -short ./...` skips them.

To try a whole workflow by hand without a warehouse, put a fake `dbt` first on your PATH that
echoes its arguments, and pipe answers into the prompts:

```powershell
mkdir $env:TEMP\fakedbt; '@echo FAKE-DBT args=%*' | Set-Content $env:TEMP\fakedbt\dbt.cmd
$env:PATH = "$env:TEMP\fakedbt;$env:PATH"; $env:NO_COLOR = 1
cd path\to\dbt\project
"1", "y" | ezdbt run --no-tip
```

A fake `dbt` can also write `target/run_results.json`, `target/sources.json` or
`target/freshness.json` to test what `retry` and `freshness` do with dbt's results. For
`freshness`, it also has to answer `dbt --version`: print `dbt 2.0.1` to test the v2 path (and
for `format` and `lint`, which otherwise warn that they can't tell the version). `state-explain`
needs the same, plus `dbt state explain` lines on stdout to parse (`SKIP_EXECUTION node - reason`),
and `logs/state/*.jsonl` files to test the multiple-runs picker. `show` asks `dbt --version` too:
print `  - installed: 1.9.0` (v1's format) to check `--info` is hidden. A `target/run_results.json`
with failed tests fills the top of its picker.

## Project structure

Standard library only. Like ezgit, `main.go` lists the commands, picks the one requested and
prints top-level usage; everything else lives under `internal/`, split by responsibility:

- `internal/dbt` - runs dbt and finds what it works on: running it (`RunDbt` streams output,
  `DbtCode` captures it, `WorkDir` is where it runs), reading `dbt --version` (`MajorVersion`),
  project and profiles.yml detection (`ProjectDir`, `ProfilesDir`), reading `dbt_project.yml`
  settings (`ProjectSetting`, `ProjectPaths`), model file discovery (`FindFiles`) and the target
  folder (`TargetDir`). Nothing here prints anything or knows about any particular ezdbt command.
- `internal/ui` - how things are shown to and asked of the person: colours and `Say`, `Fail`, the
  `Table` renderer, `Prompt`, the ID-selection grammar (`ResolveSelection` for plain IDs,
  `ResolveSelectionNew` for IDs with graph operators and `^` excludes), `Truncate`, `Age`,
  rendering a dbt command for display (`DisplayCommand`), and turning on ANSI colour
  (`term_windows.go` / `term_notwindows.go`, chosen per OS at build time). Nothing here runs dbt.
- `internal/commands` - one file per command, each exporting a `RunSomething(args []string) int`
  that wires the other two together. Shared pieces:
  - `flags.go` - flag parsing (`flagsFor`, `parseFlags`, `parseFlagsInterspersed`, `showTip`)
  - `preflight.go` - checking dbt is installed, and stopping v2-only commands on v1 (`requireDbtV2`)
  - `model_list.go` - what the model commands share: the scoped model / directory / layer picker
    (`modelPicker`, `addPickerFlags`, `choose`), the model and state pick lists (`listModels`,
    `stateList`), and turning the picks into `--select` / `--exclude` (`appendSelectionFlags`)
  - `state_pick.go` - `--state`'s folder prompt and baseline (`chooseState`)

  Exact-name and text-filter matching (`ExactItem`, `FilterItems`) live in `internal/dbt/models.go`,
  and the `-u` / `-d` lineage flag (`Depth`, `WithLineage`) in `internal/dbt/lineage.go`.
- `internal/textmatch` - the text filter every picker shares: case-insensitive, with `*` wildcards.
- `internal/dbttest` - test fixtures only: a throwaway dbt project and the fake `dbt` the
  end-to-end tests run against (like ezgit's `gittest`).

Tests sit beside the code they cover, in the same package.

Like ezgit, each command file holds its whole workflow inline in `Run<Name>(args []string) int`:
flags, tip, finding the project, the picker, the confirm prompt, running dbt, and what to say
afterwards. The comment at the top of each file describes what the command does and any details
worth knowing before changing it. Only genuinely shared helpers live in `internal/dbt`, `internal/ui` and the shared
files in `internal/commands`.

Next to it sits a request type (`runRequest`, `docsRequest`, ...) whose `args()` (and `listArgs()`
for the `l` preview) builds the dbt command line from what was picked. Keeping the command line in
one small method makes it easy to unit-test without running dbt.

YAML is parsed by hand (indentation and `key:` lines) to stay dependency-free, so stick to the
shapes dbt projects actually use and test them against real files.

To add a command:

1. Write `func RunSomething(args []string) int` in `internal/commands/something.go`. For a model
   picker, copy the closest existing command (`test.go` is the simplest) and change what's specific.
2. Add one line to `ezdbtCommands` in `main.go`, and the usage line in its header comment.
3. Add a `something_test.go` covering the request's `args()` and any parsing.
4. Add it to the command list in `README.md`, and describe it in the file's header comment.

## To do

#### Notes for me

The commands that benefit most are the ones that choose specific things to act on. A picker earns
its keep there; for the rest a wrapper would just print dbt's own command back at you. Stick to
commands in the official dbt spec.

Done: run, build, compile, test (all with --state, state: and result:), list, seed, run-operation, snapshot, freshness (v2 `dbt freshness` with models, v1 fallback), retry, docs, debug, format, lint, clone, state-explain, show (with v2 `--info`), clean (preview and safety checks), deps/parse/check/init/system/environment/invocation/login/version/source (passthrough, plus any unlisted dbt command), dbt's aliases (ls, fmt, env, state explain), `ezdbt --version`.

Still worth doing (picker):
- run-operation follow-ups: `--sql` (dbt 1.12+) runs a SQL / Jinja string without a macro; nothing
  to pick, so not wrapped yet. Could show a macro's description from its `macros:` YAML in the picker.
- show follow-ups: `--info` passes bare view names, which the docs show for the `dbt` views
  (`models`, `column_lineage`) but not for the `dbt_rt` ones (`run_results`, ...), so try one on a
  real v2 run. `--no-write-json` on v2's `dbt show` is from the global-config docs, not seen yet.
  `--output json` (scripting) and free-form `--inline` SQL (nothing to pick) aren't wrapped.
  `--defer --state` would let a preview read prod's tables for parents not built in dev.
- lint follow-up: a results summary (rule counts per file) needs a sample of `dbt lint --format json`
  output first.
- state-explain follow-up: the `UNKNOWN` decision and "cloned" decision token names haven't been
  seen from a real run yet (only the docs' SKIP_EXECUTION/READY_TO_EXECUTE/UNKNOWN examples), so
  check `decisionColor` and the node-name derivation (especially for unit tests) against one.
- clean follow-ups: `--no-clean-project-files-only` is documented for v2; check whether v1 accepts
  it, and what plain `dbt clean` actually does with a clean-target outside the project (the docs
  say it errors). With `ai_provider` set, `dbt clean` also removes the agent skills dbt installed,
  which the preview doesn't list.
- passthrough follow-up: `environment`, `invocation`, `login` and `system` are described from their
  docs pages, not tried against a real dbt platform CLI or v2 install, so check the tips and the
  "runs from the current folder" choice (rather than requiring a project) against one.

Light or no wrapper:
- help - nothing to choose, built into the flag parsing.
- source beyond freshness: passed through with a tip; `source freshness` has the `freshness` picker.
- rpc: retired; `ezdbt rpc` explains that instead of passing it through.

State mode next steps:
- Done: target/baseline (saved from the prompt) and --state=DIR.
- Maybe: fetching a prod manifest (e.g. from dbt Cloud) into a folder for --state=DIR.
- --defer / --favor-state: only useful once --state=DIR points at a prod manifest. clone now finds
  prod manifests in the project (`findStateFolders`), which run / build could reuse for --defer.

#### Start-Dbt parity

Compared with NonsenseScripts' current `Start-Dbt.ps1` (`dbtrun`) and its former standalone
`Start-DbtState.ps1` (`dbtrunstate`, since merged into `dbtrun -State`). ezdbt already has the
safer state implementation: a saved baseline, `--state=DIR`, an optional `run_results.json`, and
the additional `result:pass` selector. The remaining useful picker behaviour is:

##### Priority 0: picker and selector parity

- [x] Extend the ID-selection grammar with per-selection dbt graph operators: `+1`, `1+`, `@1`,
  `+1-3`, `^1+` and `^+1` (run, build, compile, test, clone). `-u` / `-d` stay as global lineage
  flags. Not done: dbt's depth forms on an ID (`2+1`, `1+3`); use `-u=N` / `-d=N` for those.
- [x] Preserve `^` selections as dbt `--exclude` selectors (including their graph operators),
  rather than only subtracting those IDs from the selected rows.
- [ ] Add one persistent interactive loop shared by run, build and compile. Let `r`, `b` and `c`
  switch the dbt command without restarting and retain the current filter, scope and selections.
- [x] Allow the picker to switch among model (`m`), directory (`d`) and layer (`l`, top-level
  model folder) scopes, at the prompt or with `--scope=`. `--dir` remains as `--scope=directory`.
  A text filter keyword (`filter <text>` / `f <text>`) is planned to go alongside these.
- [ ] Let `s` switch from node selection to state selection and `n` switch back, retaining the
  command, filter and scope.
- [ ] Let `t` replace or clear the text filter and redraw the table. Offer filter/scope/state
  switches when a filter has no matches or produces more than 100 rows.
- [ ] Add a confirmation option to return to the picker with its context intact. Continue allowing
  repeated `dbt ls` previews before execution.

##### Priority 1: useful interactive defaults

- [ ] In state mode, make Enter use command-aware defaults: run selects errors, skipped, modified
  and new; build also selects failed tests; compile selects modified and new.
- [ ] Accept raw state selectors alongside table IDs, including graph operators and exclusions,
  e.g. `result:error+ ^state:unmodified`.
- [ ] Highlight the most recently changed rows and make them the Enter default. Prefer the latest
  Git commit time and fall back to the file modification time when Git history is unavailable.
- [ ] Support `*` and `?` wildcards in text filters as well as the current substring matching.
- [ ] Show the ages of state `manifest.json` and `run_results.json`, warning when they may be stale.
- [ ] Revisit the exact-model fast path: an exact positional name currently skips the table, so
  decide how it should expose command, scope and state switches without losing the quick path.

##### Priority 2: lower-priority parity

- [ ] Offer dbt Fusion execution and listing when available (`dbtf` in NonsenseScripts).
- [ ] Split very large selector sets before they exceed Windows' command-line limit.
- [x] Downward project discovery, and a picker when several projects are found at the same depth.
- [ ] Add explicit project/profile directory flags (`--project-dir`, `--profiles-dir`).
- [ ] Add shell completion that understands the selected file/directory/model scope.
- [ ] Port `Sync-DbtVersion.ps1` behaviour if it still provides value beyond `ezdbt version`.

#### v2 gaps found against docs.getdbt.com

Checked the current command list against
[docs.getdbt.com/category/list-of-commands?version=2](https://docs.getdbt.com/category/list-of-commands?version=2).
Everything else there is already Done or in the lists above; these are the ones that aren't:

- **freshness on v2** - done: `dbt freshness` with models in the picker and `freshness.json`
  afterwards, falling back to `dbt source freshness` on v1. Still open: `--exclude-resource-type`
  isn't offered (`--type` covers it), and the v2 `freshness.json` statuses other than
  pass/warn/error haven't been seen from a real run yet, so check the summary against one.
  `format` and `lint` now check `dbt.MajorVersion` first (`requireDbtV2`) and stop on v1.
- **state explain (v2 only, needs dbt State on)** - done: picks a node from the decision summary
  for the full `--verbose` breakdown, with a `logs/state/*.jsonl` picker for an older run. Open
  questions are in "Still worth doing" above (decision names, unit test selection).
- **rpc, version** - done differently: version is passed through as `dbt --version` (nothing to
  pick, so no explainer file of its own); rpc is the old dbt-rpc server, retired before v2, so
  `ezdbt rpc` explains that instead of running it.
- **deps, parse, check, init, system, environment, invocation, login, source** - done: passed through with
  a one-line tip and project detection (or none, for the ones that aren't project-specific); see
  `internal/commands/passthrough.go`.
- `cancel`, `reattach` and `wizard` have dropped off the v2 docs page, so they're out of the skip
  list above.
