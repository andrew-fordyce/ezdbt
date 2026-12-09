# ezdbt

Friendly, interactive wrappers around dbt. A Go port of the dbt helpers in my NonsenseScripts
PowerShell module, built the same way as ezgit: each command lets you pick what to act
on from a table, shows the exact dbt command, and asks before running it.

In a very early draft state, i'm not sure that i'd recommend using it unless you want to 
help me find all the bugs.

## Commands

```
ezdbt run       [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt build     [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt compile   [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [--target X] [--exclude X]
ezdbt test      [model | text-filter] [--dir] [--state[=DIR]] [-u[=N]] [-d[=N]] [-x | --fail-fast] [--target X] [--exclude X]
ezdbt list      [model | text-filter] [-u[=N]] [-d[=N]] [--type T[,T]] [--target X] [--exclude X]
ezdbt seed      [seed | text-filter] [--dir] [--full-refresh] [--empty] [--target X] [--exclude X]
ezdbt run-operation [macro | text-filter] [--packages] [--args YAML] [--target X]
ezdbt snapshot  [snapshot | text-filter] [--target X] [--exclude X]
ezdbt freshness [source | model | text-filter] [--tables] [--type source|model] [--target X] [--exclude X]
ezdbt retry
ezdbt docs      [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--empty-catalog] [--no-compile]
                [--serve-only | --no-serve] [--port N] [--no-browser] [--target X] [--exclude X]
ezdbt debug     [target | text-filter] [--connection]
ezdbt format    [model | text-filter] [--dir] [--check] [-l KEY=VALUE]...
ezdbt lint      [model | text-filter] [--dir] [--changed] [--fix] [--rules X] [--exclude-rules X]
                [--config PATH] [--jinja-render-mode symbolic|rendered|turbo]
ezdbt clone     [model | text-filter] [--dir | --modified] [-u[=N]] [-d[=N]] [--state DIR]
                [--full-refresh] [--threads N] [--target X] [--exclude X]
ezdbt state-explain [node | text-filter] [--log-file PATH]  # dbt v2, needs dbt State enabled
ezdbt show      [model | test | analysis | text-filter] [--limit N] [--target X]
ezdbt show --info [view | text-filter] [--limit N]  # dbt v2
ezdbt clean     [--outside]
ezdbt deps | parse | check | init | system | environment | invocation | login | version | source
                # passed through to dbt as-is (project detection + a tip, nothing to pick)
ezdbt --version # ezdbt's own version
```

- `run` - run the chosen models
- `build` - build the chosen models (run, then test, seed and snapshot in DAG order)
- `compile` - compile the chosen models (render Jinja and resolve references) without running them
- `test` - run the tests attached to the chosen models
- `list` (or `ls`) - list the project's models, tests, seeds, snapshots and sources in one table, without running anything
- `seed` - load the chosen seeds (CSV files) into the warehouse as tables
- `run-operation` - choose a macro, answer a prompt for each of its arguments, and run it (the `--args` YAML is built for you)
- `snapshot` - take the chosen snapshots
- `freshness` - check how fresh the chosen sources' (and on dbt v2, models') data is, then summarise what needs attention
- `retry` - show what errored, failed or was skipped in the last dbt command, then rerun just that (`dbt retry`, dbt 1.6+)
- `docs` - generate the docs site with catalog queries for just the chosen models, then serve it
- `debug` - choose a profile target, see its settings and any unset env vars, then check it (`dbt debug`)
- `format` - format the chosen models' SQL with your `.sqlfluff` layout rules (`dbt format`, dbt v2)
- `lint` - lint the chosen models' SQL against your `.sqlfluff` rules, then offer to apply the auto-fixes (`dbt lint`, dbt v2)
- `clone` - clone the chosen models from another environment (usually prod) into your target (`dbt clone`)
- `state-explain` - pick a node for the full `--verbose` breakdown of why dbt State ran, skipped or cloned it (`dbt state explain`, dbt v2)
- `show` - preview the first rows of a chosen model, analysis, or test that failed in the last run (`dbt show`); on dbt v2, `--info` queries the dbt Information Schema instead
- `clean` - see what `dbt clean` would delete and what goes with it (last run's results, the `--state` baseline, packages), then confirm; `k` keeps the baseline
- `deps`, `parse`, `check`, `init`, `system`, `environment`, `invocation`, `login`, `version`, `source` - nothing to pick, so these just run with project detection and a tip; see [Passthrough commands](#passthrough-commands)

Every command also takes `--no-tip` and `--help`. dbt's own spellings work too: `ls` (`list`),
`fmt` (`format`), `env` (`environment`) and `state explain` (`state-explain`). Any dbt command not
listed above (e.g. a future dbt command) is passed through to dbt the same way, with no tip and no
project detection.

## Install

Needs Go 1.22+ to build, and `dbt` on your PATH to run.

```bash
go build -o ezdbt .        # ezdbt.exe on Windows
```

Put the binary somewhere on your PATH, then run it from anywhere inside a dbt project.
`ezdbt --version` shows which ezdbt you have (for a plain `go build`, "dev", or on Go 1.24+ a
version worked out from git); `ezdbt version` shows ezdbt's and dbt's.

## Choosing what to act on

The model commands (`run`, `build`, `compile`, `test`, `docs`, `format`, `lint`, `clone`) share one picker; `list`,
`seed`, `run-operation`, `snapshot`, `freshness`, `debug` and `show` use the same pattern for their own lists.

| Argument / flag | Effect |
|-----------------|--------|
| `stg_orders` | An exact name skips the picker and selects that model |
| `orders` | Any other text filters the picker to models whose name or path contains it |
| `--dir` | Pick directories instead of single models (selected as `path:models/staging`) |
| `--state[=DIR]` | Pick dbt's `state:` and `result:` selectors instead of models, comparing with target, a saved baseline, or `DIR` (`run`, `build`, `compile`, `test`; see below) |
| `-u` / `-u=N` | Also select upstream parents: all generations (`+model`) or N (`N+model`) |
| `-d` / `-d=N` | Also select downstream children: all generations (`model+`) or N (`model+N`) |
| `--exclude X` | Pass a dbt selector to `--exclude`, e.g. `tag:slow` |
| `--target X` | Use a profiles.yml target other than the default |

Flags can go before or after the model/filter argument. Use `-u=2`, not `-u 2`: a separate `2` is
read as a text filter.

At the picker prompt:
- `1 3 5` - those IDs
- `1-5` (or `1..5`, `1.5`) - a range
- `1-10 ^3 ^5` - a range minus some
- `a` - everything listed
- `q` - quit

Then the dbt command is shown and you confirm: `y` (or Enter) runs it, `l` previews the selection
with `dbt ls` (`run`, `build`, `compile`, `test`, `seed`, `snapshot`), and `q` quits. dbt always runs from the project
root, so ezdbt works from any subfolder.

## Commands in more detail

### run, build, compile, test

```bash
ezdbt run stg_orders -d --full-refresh   # that model and everything downstream, rebuilding incrementals
ezdbt build finance                      # pick from models whose name or path contains "finance"
ezdbt build --dir -u=1 --target prod     # pick directories, plus one generation of parents, on prod
ezdbt compile marts --dir --exclude tag:slow
ezdbt test stg_orders -d -x              # test it and everything downstream, stop at the first failure
```

`--full-refresh` is for `run` and `build`; `-x` / `--fail-fast` is for `test`, whose `l` preview
lists the tests rather than the models. When a run fails, the command suggests `ezdbt retry`.

### --state

```bash
ezdbt build --state                      # pick from the state: and result: selectors
ezdbt run state:modified -d --state      # run what changed, and everything downstream of it
ezdbt build --state result -d            # pick from the result: selectors, plus everything downstream
```

`--state` swaps the model picker for dbt's state selectors and adds `--state <folder>` to the
command, so dbt compares with the artifacts in that folder:

- `state:modified`, `state:new`, `state:old` and `state:unmodified` compare the project with
  `manifest.json`.
- `result:error`, `result:fail`, `result:warn`, `result:skipped`, `result:success` and
  `result:pass` pick by each node's status in `run_results.json`. They're only listed once that file
  exists. `fail`, `warn` and `pass` are test statuses; `success` is for models, seeds and snapshots.

You can combine them, e.g. `state:modified result:error` (what changed, plus what errored). Picking
`result:error result:skipped` with `-d` is close to `ezdbt retry`, but it can be combined with the
other selectors and flags. `retry` reruns exactly the last command.

#### Which folder: target, a baseline, or --state=DIR

Plain `--state` asks first:

```
Input 'y' to compare with target, 's' to save target as the baseline and compare with that,
'b' to compare with the baseline (saved 2h 5m ago), or 'q' to quit:
```

- `y` compares with `target/` itself (changes since the last dbt command; see below).
- `s` copies `target/manifest.json` and `target/run_results.json` to `target/baseline/` (replacing
  any earlier baseline) and compares with that. Do this before you start editing.
- `b` compares with the saved baseline. Only offered once one exists.

`target/baseline/` is a fixed point: dbt doesn't write to it, it's already gitignored with the
rest of `target/`, and `dbt clean` removes it. Save again whenever you want a new starting point.

`--state=DIR` skips the question and compares with `DIR` (relative to the project folder), e.g.
`ezdbt run --state=target/baseline` or a copy kept anywhere else. Use `=`: `--state DIR` with a
space reads `DIR` as a text filter.

**The weakness of comparing with `target/`:** it's the same folder dbt writes its artifacts to,
so the baseline isn't fixed. It's whatever the last dbt command wrote:

- Almost every dbt command (`ls`, `compile`, `run`, `test`, `docs generate`...) rewrites
  `target/manifest.json`. So `state:modified` means "changed since the last dbt command", not
  "since a point you chose".
- `run_results.json` is rewritten by every command that runs nodes (including `compile`), so
  `result:` describes only the last of those commands.
- Running any dbt command between editing and `--state` (including another ezdbt command, or an
  editor extension that runs dbt in the background) quietly hides your changes.
- Running the same `--state` selection twice picks nothing the second time, because the first run
  moved the baseline.
- The `l` preview isn't offered, because `dbt ls` would replace the manifest before the real
  command ran. (It is offered with a baseline or `--state=DIR`.)
- dbt warns that the state and target folders are the same. That's expected here.

A saved baseline avoids all of these. dbt intends `--state` to point at a separate, fixed copy of
the artifacts, usually production's, so that `state:modified` means "different from prod".

**Coming later:** a remote state. `--state=DIR` already works with artifacts pulled down from
elsewhere (e.g. a prod `manifest.json` kept in a repo); fetching them could be automated later.

### list

```bash
ezdbt list orders               # every model, test, seed, source... whose name or path contains "orders"
ezdbt list orders --type test   # just those tests (model, test, seed, snapshot, source, ...)
ezdbt list stg_orders -d        # stg_orders and everything downstream of it
```

`ezdbt ls` does the same, like dbt. Runs `dbt ls --output json` and shows one table (type, name,
path), grouped by type with counts.
Unlike dbt's `--select`, the text filter is a plain substring match on any resource's name or path,
so it finds the tests, sources and seeds for something as well as its models. With `-u` / `-d` the
filter instead chooses the models to start from, and the list follows their lineage.

### seed

```bash
ezdbt seed                       # pick from every seed
ezdbt seed country_codes         # load that seed straight away
ezdbt seed --dir --full-refresh  # pick seed folders and recreate their tables
ezdbt seed --empty               # create the tables with their columns but no rows (dbt 1.12+)
```

Finds the `.csv` files under `seed-paths` (default `seeds`) and shows each one's row count and
size. Seeds over 1 MB are shown in yellow: dbt's docs say seeds are for small reference data, and
`state:modified` doesn't compare the contents of seeds that large. Use `--full-refresh` after
changing a CSV's columns; a normal load keeps the table and replaces its rows. Afterwards it
suggests `dbt run --select seed+`, since loading a seed doesn't rebuild the models that read from
it. There's no `-u` / `-d`: seeds have no parents, and `dbt seed` only ever loads seeds.

### run-operation

```bash
ezdbt run-operation                   # pick from the project's macros
ezdbt run-operation grant_select      # that macro straight away; you're still asked for its arguments
ezdbt run-operation --packages star   # include installed packages' macros, e.g. dbt_utils.star
ezdbt run-operation grant_select --args '{role: reporter}'   # pass --args yourself, no prompts
```

Finds the `{% macro name(args) %}` blocks in `.sql` files under `macro-paths` (default `macros`)
and shows each one's arguments and defaults. `--packages` adds the macros of every package under
`packages-install-path` (default `dbt_packages`), named `package.macro`, leaving out adapter
implementations (`default__x`) and old-style tests (`test_x`).

After you pick one macro, it asks for each argument in turn: Enter keeps the default (or leaves a
required one out, with a warning). It builds the `--args` YAML from your answers:

- Plain text is quoted as a string, so `reporter`, `my_schema.old_table` or `a: b` arrive as text.
- Numbers, `true` / `false` / `null`, `[lists]` and `{mappings}` go in as typed.
- Quote a value (`'7'`) to force it to be text.

It runs against your target, so it shows which target before you confirm. There's no `l`
preview: dbt has nothing to list for an operation.

### snapshot

```bash
ezdbt snapshot                   # pick from every snapshot
ezdbt snapshot orders_snapshot   # take that snapshot straight away
```

Finds the snapshots under `snapshot-paths`: `{% snapshot %}` blocks in `.sql` files, and YAML
`snapshots:` entries with a `relation:` (dbt 1.9+). The picker shows what each one copies (its
`ref()` / `source()`). Afterwards it suggests `dbt run --select snapshot+`, since taking a snapshot
doesn't rebuild the models that read from it.

### freshness

```bash
ezdbt freshness                  # pick from every source, plus models with freshness on dbt v2
ezdbt freshness --tables claim   # pick single source tables instead of whole sources
ezdbt freshness --type model     # only models (dbt v2)
```

It runs `dbt --version` first. On dbt v2 it runs `dbt freshness`, which checks sources and
models. On v1, or if the version can't be told (e.g. the dbt platform CLI), it runs
`dbt source freshness`, which checks sources only.

The picker is one table with a Type column; `--type source` or `--type model` narrows it.

- **Sources** come from the `sources:` YAML under `model-paths`. Each shows its freshness config:
  `warn/error set`, `loaded_at_field only` (nothing to be stale against) or `not configured`. A
  `warn_after` / `error_after` without a `loaded_at_field` counts as set: dbt then uses the
  warehouse's last-modified time.
- **Models** (v2 only) come from `dbt ls --resource-type model --output json`, so freshness set in
  model YAML, `dbt_project.yml` (`+freshness`) or `config()` is all found. Only models with a
  `warn_after` or `error_after` are listed, with their thresholds, e.g. `warn 24h, error 2d`.
  `build_after` alone doesn't count; it's for dbt State scheduling.

Afterwards it reads `target/freshness.json` (v2) or `target/sources.json` (v1) and lists
everything that warned or errored, with how long since it loaded.

### retry

Reads `target/run_results.json`, shows the last dbt command, how long ago it finished, and a table
of what `dbt retry` will rerun (errors, failures and the nodes skipped because of them; warnings
aren't retried). After you confirm it runs `dbt retry` and lists anything still failing. dbt
overwrites `run_results.json` on most commands, so retry before running anything else.

### docs

```bash
ezdbt docs                    # pick models ('a' for the whole project), generate, then serve
ezdbt docs --empty-catalog    # skip the warehouse entirely: descriptions and lineage only
ezdbt docs --serve-only       # serve what's already generated
```

The slow part of `dbt docs generate` is the catalog: a warehouse query for every table in the
project. Your picks go to `dbt docs generate --select` (dbt 1.7+), so only those are queried. The
site still lists the whole project, but only the picked models get column types and stats.
`--no-compile` reuses the last compile. It then runs `dbt docs serve` until you press Ctrl+C.

### debug

```bash
ezdbt debug                   # pick a target from the project's profile ('a' checks them all)
ezdbt debug prod --connection # only test that target's warehouse connection
```

Finds the `profiles.yml` dbt will use (`DBT_PROFILES_DIR`, the project folder, then `~/.dbt`) and
shows the targets in the project's profile with their account, database, schema, user and role,
filling in `env_var()` values. Environment variables a target needs but that aren't set are flagged
before dbt runs, since they're the most common reason `dbt debug` fails.

### format

```bash
ezdbt format                  # pick models ('a' for every SQL file in the project)
ezdbt format --check          # only report what isn't formatted; change nothing
ezdbt format -l indent=2      # override a layout rule for this run (repeatable; long form --layout)
```

Runs `dbt format` (dbt v2) on the picked files or directories, one run per path. At the prompt,
`c` checks first with `dbt format --check`, lists the files that need formatting, then formats just
those. Files are rewritten in place, so review the result with `git diff`.

### lint

```bash
ezdbt lint                    # pick models ('a' for every SQL file in the project)
ezdbt lint --dir              # pick directories
ezdbt lint --changed          # lint the files changed in your git working tree; no picker
ezdbt lint --fix              # lint and apply the auto-fixes (asks first)
ezdbt lint --rules CP01,RF03  # only these rules this run (--exclude-rules to skip some)
```

Runs `dbt lint` (dbt v2) on the picked files or directories, one run per path. It reads the
`.sqlfluff` rules and never connects to the warehouse, so it runs without asking. If anything fails,
it lists the paths with violations and offers `f` to run `dbt lint --fix` on just those, then
lints them again to show what the fixes didn't cover (some rules can't be auto-fixed). Review the
fixes with `git diff`. `--format json` / `github-annotation` aren't offered; they're for CI.

`format` and `lint` check `dbt --version` first and stop on dbt v1. If they can't tell the
version (e.g. the dbt platform CLI), they warn and let dbt try.

### clone

```bash
ezdbt clone                         # pick models to clone from prod into your target
ezdbt clone stg_orders -d           # that model and everything downstream of it
ezdbt clone --modified -d           # state:modified and its children (new or changed since prod)
ezdbt clone --state=prod-artifacts  # say which folder holds prod's manifest.json
ezdbt clone --dir --full-refresh    # pick directories, replacing relations already in your target
```

Runs `dbt clone`, which copies models from another environment into your target: tables as
zero-copy clones on Snowflake, Databricks and BigQuery, anything else as a view pointing at the
source. Relations already in your target are left alone unless you add `--full-refresh`.
`--threads N` runs more clone statements at once (they're independent).

It needs that environment's `manifest.json`, found in this order:

1. `--state=DIR` (relative to the project folder).
2. The `DBT_STATE` environment variable.
3. Folders in the project, up to three levels down, holding a `manifest.json`. One is used
   straight away; with several, you pick (newest first). Packages, `logs`, hidden folders, your
   own `target` folder and `target/baseline` are left out, since cloning from your own artifacts
   would copy your relations onto themselves. `--state` pointing at them is refused for the same reason.

The picker's "In state" column is each model's materialization in that manifest: a table or
incremental is cloned, a view is copied as a view, ephemeral has nothing to clone, and `missing`
(yellow) means it isn't in prod yet. With `--dir` it's how many of each directory's models are
there. `l` lists the models with `dbt ls` first, as `run` does.

### state-explain

```bash
ezdbt state-explain                # pick a node from the decision summary for the --verbose detail
ezdbt state-explain customers      # show that node's --verbose breakdown straight away
ezdbt state-explain --log-file logs/state/responses_2026_08_25_11_00_15_667.jsonl   # an older run
```

Needs dbt v2 and dbt State enabled. Runs `dbt state explain` to get the one-line decision for every
node from the last run (`READY_TO_EXECUTE`, `SKIP_EXECUTION`, cloned, or `UNKNOWN` if dbt State
can't say), shown as a table, then lets you pick a node for the full `--verbose` step-by-step
reasoning (table analysis, query analysis, data freshness) instead of scrolling through `--verbose`
for the whole project. `a` picks the whole project, which also shows dbt's run configuration summary.

With more than one saved run in `logs/state`, it first asks which to explain (Enter for the most
recent, dbt's own default); `--log-file` skips that and goes straight to the one you name.

### show

```bash
ezdbt show                        # pick a model, analysis or failed test to preview
ezdbt show stg_orders --limit 20  # that model's first 20 rows (after confirming)
ezdbt show orders                 # pick from those whose name or path contains "orders"
ezdbt show --info                 # pick a dbt Information Schema view to query (dbt v2)
ezdbt show --info models          # query that view straight away
```

Runs `dbt show`, which runs one node's SQL in your target and prints the first rows: 5, or
`--limit N`. The picker lists, in this order:

- **Failed tests** - data tests that failed or warned in the last dbt command (from
  `target/run_results.json`; that command and how long ago it ran are shown under the table).
  Previewing a test shows the rows that made it fail.
- **SQL models** - Python models are left out, since `dbt show` only runs SQL. Naming one stops
  with the `--inline` command that reads the table it last built instead.
- **Analyses** - `.sql` files under `analysis-paths`. dbt has no default for that setting, so
  without it there are none.

`dbt show` previews one node at a time, so pick a single ID. For a model, the confirm prompt adds
`t`: `y` runs the model's SQL from scratch (its upstream models must already be built in your
target), while `t` reads the table it last built, with
`--inline "select * from {{ ref('model') }}"`.

Every `dbt show` gets `--no-write-json`, so a preview doesn't overwrite `run_results.json`: the
failed tests stay listed for the next preview, and `ezdbt retry` still sees the last real run.

`--info` (dbt v2) queries the [dbt Information Schema](https://docs.getdbt.com/reference/info-schema)
instead: your project's models, sources, tests, macros, lineage and so on as tables, read from
dbt's metadata rather than the warehouse, so it runs without asking. The `dbt_rt` views (run
results, invocations, freshness, ...) and `column_lineage` are only filled in by runs with
`--generate-info-schema`. On dbt v1, `--info` is left out of `--help` and the tip, and stops
with an error if used. Telling the two apart costs a `dbt --version` on every `ezdbt show`.

### clean

```bash
ezdbt clean            # see what's in each clean-target, then confirm
ezdbt clean --outside  # also delete clean-targets outside the project
```

`dbt clean` deletes every folder in `clean-targets` (in `dbt_project.yml`; without it, the target
folder), so there's nothing to pick. Instead ezdbt shows each folder's size and file count, and
lists what goes with it:

- the last run's `run_results.json` (`retry`, `show`'s failed tests and `result:` selectors read it)
- the `--state` baseline in `target/baseline`, and any other `manifest.json` folder `clone` could use
- `target/manifest.json`, the generated docs site, the last freshness results
- `logs/state` (`state-explain`) and installed packages (`dbt deps` needed again)

`y` runs `dbt clean`; Enter or `q` quits, so a stray Enter never deletes anything. If the baseline
would go, `k` moves it to `.ezdbt-baseline` in the project, runs `dbt clean`, then puts it back.

A clean-target that looks like a mistake is shown in red, and you have to type `delete` to go
ahead: one that holds the project itself (`.`), holds or sits inside `model-paths`, `seed-paths`,
`macro-paths`, `snapshot-paths`, `test-paths` or `analysis-paths`, has files tracked by git, or is
a drive root or your home folder.

dbt only deletes clean-targets inside the project unless told otherwise, and the docs say it
errors on the others. They're listed as skipped; `--outside` passes
`--no-clean-project-files-only` (dbt v2) to delete them too, with the same checks.

### Passthrough commands

```bash
ezdbt deps          # dbt deps
ezdbt parse         # dbt parse
ezdbt check         # dbt check (dbt v2)
ezdbt init          # dbt init
ezdbt system        # dbt system (dbt v2)
ezdbt environment   # dbt environment (dbt platform CLI)
ezdbt invocation    # dbt invocation (dbt platform CLI)
ezdbt login         # dbt login (dbt platform CLI)
ezdbt version       # ezdbt's version, then dbt --version
ezdbt source ...    # dbt source (source freshness has a picker: ezdbt freshness)
```

These have nothing to pick - no model, node or target to choose - and nothing destructive enough
to ask "are you sure?" first, so ezdbt just runs them: a one-line explanation of what the command
does (unless `--no-tip`), the project found the same way as every other command, and then dbt gets
everything else on the command line untouched (so `--add-package`, `--version 2.0.1`, or any flag
dbt adds later all keep working without an ezdbt change). `init`, `system`, `environment`,
`invocation`, `login` and `version` aren't about an existing project, so they run from the current
folder instead of looking for one.

`dbt rpc` isn't passed through: it's the old long-running RPC server, retired well before dbt v2,
so `ezdbt rpc` just explains that instead of trying to run it.

Any dbt command not in this list - a newer dbt command ezdbt hasn't added an explainer for - is
passed through the same way, minus the explanation
and the project detection: `ezdbt <command> [args...]` runs `dbt <command> [args...]` from wherever
you are, same as typing `dbt` yourself. A typo gets dbt's own "no such command" error rather than
ezdbt's.

## Project detection

ezdbt uses, in order: the `DBT_PROJECT_DIR` environment variable, the nearest `dbt_project.yml`
in the current folder or above, then the git repository root. Models are found under the
project's `model-paths` (default `models`).

## Environment variables

- `DBT_PROJECT_DIR` - the dbt project folder, if ezdbt can't find it
- `NO_COLOR` - turn colours off
- `NONSENSE_NO_TIPS` - hide the explanatory tips (the same as `--no-tip` on every command)

## Troubleshooting

- **`dbt` not found** - if dbt lives in a Python virtual environment, activate it first
  (`.venv\Scripts\activate` on Windows, `source .venv/bin/activate` elsewhere).
- **No colours on Windows** - use Windows Terminal or PowerShell 7; the old console host may not
  show them. `NO_COLOR` turns them off entirely.
- **A dbt command fails straight away** - `ezdbt debug` checks your profile and connection.

## Development

See [ezdbt development](#ezdbt-development) below.

## License

MIT - see [LICENSE](LICENSE).

# ezdbt development

## Layout

Everything is one Go package (standard library only), so files share each other's functions.

- `main.go` - the command list; picks the command from the first argument
- `common.go` - shared plumbing: colours and `say`, running dbt (`runDbt` streams output, `dbtCode`
  captures it, `dbtMajorVersion` reads `dbt --version`), project and profiles.yml detection, reading `dbt_project.yml` settings
  (`projectPaths`), model file discovery, dbt artifact helpers (`targetDir`, `age`), the `table`
  renderer, `prompt`, the ID-selection grammar (`resolveSelection`), and flag parsing
  (`flagsFor`, `parseFlags`, `parseFlagsInterspersed`, `showTip`)
- `models.go` - what the model commands share: the model / directory pick list (`listModels`),
  exact-name and text-filter matching, the `-u` / `-d` lineage flag (`depth`, `withLineage`), and
  `--state`'s pick list, folder prompt and baseline (`stateList`, `chooseState`, `saveBaseline`)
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

- `list.go` - parses `dbt ls --output json` line by line and text-filters every resource type itself
- `seed.go` - finds `.csv` files in `seed-paths` itself and counts their rows with `encoding/csv`
- `run_operation.go` - scans `.sql` files in `macro-paths` (and packages' with `--packages`) for
  macro signatures; picks one macro, not several; builds `--args` from the answers (`yamlArg`)
- `snapshot.go` - finds snapshots in `snapshot-paths` itself: `.sql` blocks and YAML with `relation:`
- `freshness.go` - `dbt --version` (`dbtMajorVersion`) picks `dbt freshness` (v2) or `dbt source freshness`
  (v1); reads `sources:` YAML by hand, and models' freshness from `dbt ls --output json` (v2);
  summarises `target/freshness.json` or `target/sources.json` afterwards
- `retry.go` - no picker; reads `run_results.json` before and after `dbt retry`
- `docs.go` - 'a' leaves `--select` off; serves until Ctrl+C, which it catches to exit cleanly
- `debug.go` - target picker; reads the project's profile from profiles.yml by hand and fills in `env_var()`
- `format.go` - picks become file paths, not selectors; one `dbt format` per path. `sqlPathList` and
  `pickPaths` are shared with lint
- `lint.go` - the format picker, then lint; on violations offers `--fix` and re-lints
- `clone.go` - the model picker plus an "In state" column read from the state `manifest.json`;
  finds the state folder itself (`cloneState`) instead of using run's target / baseline prompt
- `state_explain.go` - parses `dbt state explain`'s one-line-per-node summary (`parseStateExplain`),
  then reruns `--verbose -s "names"` for the picked ones; `logs/state/*.jsonl` runs via `--log-file`
- `show.go` - one pick from failed tests (retry's `readRunResults`), SQL models and analyses
  (`findAnalyses`); `t` swaps `--select` for an `--inline` `ref()` query (`builtSQL`); `--info` picks
  from a fixed list of Information Schema views (`infoViews`). It reads `dbtMajorVersion` before
  defining its flags so `--info` can be hidden on v1: `flagsFor` leaves flags with no usage text
  out of `--help`
- `clean.go` - no picker; `inspectCleanTargets` sizes each clean-target, matches it against known
  artifacts (`cleanLosses`) and flags mistakes (project or source paths, `git ls-files`); `k` renames
  `target/baseline` aside around `dbt clean`
- `passthrough.go` - no picker, no request type; one map of `name -> passthroughSpec` (a tip, dbt
  args and whether the command needs a project), `passthroughArgs` builds the dbt command line and
  separates out `--no-tip` without a `flag.FlagSet` (so dbt's own flags for these commands need no
  ezdbt change); `main.go` falls back to it for any command not registered, so new dbt commands
  work straight away. `resolveAlias` in `main.go` maps dbt's spellings (`ls`, `fmt`, `env`,
  `state explain`) to ezdbt's commands first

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

A fake `dbt` can also write `target/run_results.json`, `target/sources.json` or
`target/freshness.json` to test what `retry` and `freshness` do with dbt's results. For
`freshness`, it also has to answer `dbt --version`: print `dbt 2.0.1` to test the v2 path (and
for `format` and `lint`, which otherwise warn that they can't tell the version). `state-explain`
needs the same, plus `dbt state explain` lines on stdout to parse (`SKIP_EXECUTION node - reason`),
and `logs/state/*.jsonl` files to test the multiple-runs picker. `show` asks `dbt --version` too:
print `  - installed: 1.9.0` (v1's format) to check `--info` is hidden. A `target/run_results.json`
with failed tests fills the top of its picker.

## notes for me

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

## Start-Dbt parity (to do)

Compared with NonsenseScripts' current `Start-Dbt.ps1` (`dbtrun`) and its former standalone
`Start-DbtState.ps1` (`dbtrunstate`, since merged into `dbtrun -State`). ezdbt already has the
safer state implementation: a saved baseline, `--state=DIR`, an optional `run_results.json`, and
the additional `result:pass` selector. The remaining useful picker behaviour is:

### Priority 0: picker and selector parity

- [ ] Extend the ID-selection grammar with per-selection dbt graph operators: `+1`, `1+`, `1++`,
  `+1-3`, `^1+` and `^+1`. Keep `-u` / `-d` as convenient global lineage flags.
- [ ] Preserve `^` selections as dbt `--exclude` selectors (including their graph operators),
  rather than only subtracting those IDs from the selected rows.
- [ ] Add one persistent interactive loop shared by run, build and compile. Let `r`, `b` and `c`
  switch the dbt command without restarting and retain the current filter, scope and selections.
- [ ] Allow the picker to switch among individual model/file (`f`), directory (`d`) and top-level
  model-folder (`m`) scopes. `--dir` currently provides only the second of those alternatives.
- [ ] Let `s` switch from node selection to state selection and `n` switch back, retaining the
  command, filter and scope.
- [ ] Let `t` replace or clear the text filter and redraw the table. Offer filter/scope/state
  switches when a filter has no matches or produces more than 100 rows.
- [ ] Add a confirmation option to return to the picker with its context intact. Continue allowing
  repeated `dbt ls` previews before execution.

### Priority 1: useful interactive defaults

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

### Priority 2: lower-priority parity

- [ ] Offer dbt Fusion execution and listing when available (`dbtf` in NonsenseScripts).
- [ ] Split very large selector sets before they exceed Windows' command-line limit.
- [ ] Add explicit project/profile directory flags, downward project discovery, and a picker when
  several projects are found at the same depth.
- [ ] Add shell completion that understands the selected file/directory/model scope.
- [ ] Port `Sync-DbtVersion.ps1` behaviour if it still provides value beyond `ezdbt version`.

## v2 gaps found against docs.getdbt.com (to do)

Checked the current command list against
[docs.getdbt.com/category/list-of-commands?version=2](https://docs.getdbt.com/category/list-of-commands?version=2).
Everything else there is already Done or in the lists above; these are the ones that aren't:

- **freshness on v2** - done: `dbt freshness` with models in the picker and `freshness.json`
  afterwards, falling back to `dbt source freshness` on v1. Still open: `--exclude-resource-type`
  isn't offered (`--type` covers it), and the v2 `freshness.json` statuses other than
  pass/warn/error haven't been seen from a real run yet, so check the summary against one.
  `format` and `lint` now check `dbtMajorVersion` first (`requireDbtV2`) and stop on v1.
- **state explain (v2 only, needs dbt State on)** - done: picks a node from the decision summary
  for the full `--verbose` breakdown, with a `logs/state/*.jsonl` picker for an older run. Open
  questions are in "Still worth doing" above (decision names, unit test selection).
- **rpc, version** - done differently: version is passed through as `dbt --version` (nothing to
  pick, so no explainer file of its own); rpc is the old dbt-rpc server, retired before v2, so
  `ezdbt rpc` explains that instead of running it.
- **deps, parse, check, init, system, environment, invocation, login, source** - done: passed through with
  a one-line tip and project detection (or none, for the ones that aren't project-specific); see
  "Passthrough commands" above.
- `cancel`, `reattach` and `wizard` have dropped off the v2 docs page, so they're out of the skip
  list above.
