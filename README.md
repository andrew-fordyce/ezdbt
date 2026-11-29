# ezdbt

Friendly, interactive Go wrappers around dbt commands. Inspired by the PowerShell version in NonsenseScripts.

## Commands

```
ezdbt run     [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt build   [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt compile [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--target X] [--exclude X]
ezdbt test    [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [-x | --fail-fast] [--target X] [--exclude X]
ezdbt ls      [model | text-filter] [-u[=N]] [-d[=N]] [--type T[,T]] [--target X] [--exclude X]
ezdbt snapshot [snapshot | text-filter] [--target X] [--exclude X]
ezdbt freshness [source | text-filter] [--tables] [--target X] [--exclude X]
ezdbt retry
ezdbt docs    [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--empty-catalog] [--no-compile] [--serve-only | --no-serve] [--port N] [--no-browser] [--target X] [--exclude X]
ezdbt debug   [target | text-filter] [--connection]
ezdbt format  [model | text-filter] [--dir] [--check] [-l KEY=VALUE]...
```

- `run` - run the chosen models
- `build` - build the chosen models (run, then test, seed and snapshot in DAG order)
- `compile` - compile the chosen models (render Jinja and resolve references) without running them
- `test` - run the tests attached to the chosen models (at the confirm prompt, `l` lists those tests)
- `ls` - list the project's models, tests, seeds, snapshots and sources in one table, without running anything
- `snapshot` - take the chosen snapshots (pick by name, source model or file)
- `freshness` - check how fresh the chosen sources' data is (`dbt source freshness`), then summarise what needs attention
- `retry` - show what errored, failed or was skipped in the last dbt command, then rerun just that (`dbt retry`, dbt 1.6+)
- `docs` - choose models, generate the docs site with catalog queries for just those (`dbt docs generate --select`), then serve it (`dbt docs serve`)
- `debug` - choose a target from your profile, see its connection settings and any unset env vars, then check it (`dbt debug`)
- `format` - choose models or directories and format their SQL with your `.sqlfluff` layout rules, optionally checking first (`dbt format`, dbt v2)

## Installation

```bash
git clone https://github.com/yourusername/ezdbt.git
cd ezdbt
go build -o ezdbt
```

## Usage

### Run models interactively

```bash
ezdbt run
```

This command:
1. Finds your dbt project (looks for `dbt_project.yml`)
2. Scans the project's `model-paths` for `.sql` and `.py` model files
3. Presents an interactive table of available models
4. Lets you select which models to run by ID, range, or exclusion
5. Shows the command that will be executed
6. Confirms before running `dbt run` from the project root

### Choosing what to select

| Argument / flag | Effect |
|-----------------|--------|
| `stg_orders` | An exact model name skips the picker and selects that model |
| `orders` | Any other text filters the picker to models whose name or path contains it |
| `--dir` | Pick directories instead of single models (selected as `path:models/staging`) |
| `-u` / `-u=N` | Also select upstream parents: all generations (`+model`) or N (`N+model`) |
| `-d` / `-d=N` | Also select downstream children: all generations (`model+`) or N (`model+N`) |
| `--exclude X` | Pass a dbt selector to `--exclude`, e.g. `tag:slow` |
| `--full-refresh` | Rebuild incremental models from scratch (`run` and `build` only) |
| `-x` / `--fail-fast` | Stop at the first failing test (`test` only) |
| `--target X` | Use a profiles.yml target other than the default |

Flags can go before or after the model/filter argument. Use `-u=2`, not `-u 2`: a separate `2` is
read as a text filter.

### Build models

```bash
ezdbt build
```

Similar to `run`, but executes `dbt build` instead (runs models, then tests and seeds).

### Compile models

```bash
ezdbt compile
```

Similar to `run`, but executes `dbt compile` instead (checks syntax and resolves references).

### List what's in the project

```bash
ezdbt ls orders               # every model, test, seed, source... whose name or path contains "orders"
ezdbt ls orders --type test   # just those tests (--type accepts model, test, seed, snapshot, source, ...)
ezdbt ls stg_orders -d        # stg_orders and everything downstream of it
```

Runs `dbt ls --output json` and shows the result as one table (type, name, path), grouped by type
with a count of each. Unlike dbt's `--select`, the text filter is a plain substring match on any
resource's name or path, so it finds the tests, sources and seeds for something as well as its
models. With `-u` / `-d` the filter instead chooses the models to start from (an exact name wins),
and the list follows their lineage. Nothing is run in the warehouse.

### Take snapshots

```bash
ezdbt snapshot                   # pick from every snapshot
ezdbt snapshot orders_snapshot   # take that snapshot straight away
ezdbt snapshot orders            # pick from snapshots whose name, source model or file contains "orders"
```

Finds the snapshots under the project's `snapshot-paths`: `{% snapshot name %}` blocks in `.sql`
files, and YAML `snapshots:` entries that have a `relation:` (dbt 1.9+). A `snapshots:` YAML file
that only adds descriptions and columns doesn't add anything to the list. The picker shows what each
snapshot copies (its `ref()` / `source()`). Afterwards it suggests `dbt run --select snapshot+` for
the models built from the snapshots, since taking a snapshot doesn't update them.

### Check source freshness

```bash
ezdbt freshness                  # pick from every source
ezdbt freshness star             # pick from sources whose name or file contains "star"
ezdbt freshness --tables claim   # pick single source tables instead of whole sources
```

Runs `dbt source freshness`, which every dbt version has (dbt v2's `dbt freshness` also covers
models). Sources come from the `sources:` YAML under `model-paths`. The picker shows how many tables
each source has and what freshness config it has: `warn/error set`, `loaded_at_field only` (no
threshold to be stale against) or `not configured`. Afterwards it reads `target/sources.json`
and lists every table that warned or errored, with how long ago it was last loaded.

### Retry what failed

```bash
ezdbt retry
```

Reads `target/run_results.json` and shows the last dbt command, how long ago it finished, and a
table of everything `dbt retry` will rerun (errors, failures and the nodes skipped because of them;
warnings aren't retried). After you confirm, it runs `dbt retry` and lists anything still failing.
dbt overwrites `run_results.json` on most commands, so retry before running anything else. When
`run`, `build`, `test` or `snapshot` fail, they suggest `ezdbt retry`. Needs dbt 1.6 or later.

### Docs for just what you're working on

```bash
ezdbt docs                    # pick models ('a' for the whole project), generate, then serve
ezdbt docs stg_orders -u      # that model and everything upstream of it
ezdbt docs --empty-catalog    # skip the warehouse entirely: descriptions and lineage only
ezdbt docs --serve-only       # serve what's already generated
```

The slow part of `dbt docs generate` is the catalog: a query against the warehouse's
information_schema for every table in the project. `ezdbt docs` passes your picks to
`dbt docs generate --select` (dbt 1.7+), so only those models are queried. The site still lists the
whole project, but only the picked models get column types and stats. `--no-compile` reuses the
last compile and `--empty-catalog` skips the catalog altogether. Once generated, it runs
`dbt docs serve` (`--port N`, `--no-browser`) until you press Ctrl+C; `--no-serve` stops after
generating.

### Check your connection

```bash
ezdbt debug                   # pick a target from the project's profile ('a' checks them all)
ezdbt debug prod              # check that target straight away
ezdbt debug --connection      # only test the warehouse connection
```

Finds the `profiles.yml` dbt will use (`DBT_PROFILES_DIR`, the project folder, then `~/.dbt`) and
shows the targets in the project's profile with their account, database, schema, user and role,
filling in `env_var()` values from your environment. Any environment variable a target needs that
isn't set is flagged before dbt runs, since that's the most common reason `dbt debug` fails. If the
profile can't be read, it runs plain `dbt debug`, which explains what's wrong.

### Format SQL

```bash
ezdbt format                  # pick models ('a' for every SQL file in the project)
ezdbt format --dir            # pick directories
ezdbt format --check          # only report what isn't formatted; change nothing
ezdbt format -l indent=2      # override a layout rule for this run (repeatable)
```

Runs `dbt format` (dbt v2) on the picked model files or directories, one run per path since dbt
format takes a single path. At the prompt, `c` checks first with `dbt format --check`, lists the
files that need formatting, and then formats just those. Formatting rewrites files in place, so
review the result with `git diff`.

## Model Selection Syntax

At the selection prompt, you can:
- Select by ID: `1 3 5`
- Select ranges: `1-5` or `1..5` or `1.5` (all equivalent)
- Exclude models: `1-10 ^3 ^5` (selects 1-10 except 3 and 5)
- Select all: `a` or `A` (shorthand for `1-N`)
- Combine: `1 3-7 ^5` (selects 1, 3, 4, 6, 7)

## Confirmation Options

After showing the dbt command, you can:
- `y` or blank: Run the dbt command
- `l`: List the selected models with `dbt ls` (dry run)
- `q`: Quit without running anything

## Project Detection

ezdbt finds your dbt project by:
1. Checking the `DBT_PROJECT_DIR` environment variable
2. Searching from the current directory upward for `dbt_project.yml`
3. Checking the git repository root

dbt is then run from the project root, so ezdbt works from any subfolder.

## Environment Variables

- `DBT_PROJECT_DIR` - Explicitly set the dbt project directory
- `NO_COLOR` - Disable colored output
- `NONSENSE_NO_TIPS` - Disable explanatory tips

## Examples

```bash
# Interactive model selection
ezdbt run

# Run one model and everything downstream of it, rebuilding incrementals
ezdbt run stg_orders -d --full-refresh

# Pick from models whose name or path contains "finance"
ezdbt build finance

# Pick whole directories, with one generation of parents, against the prod target
ezdbt build --dir -u=1 --target prod

# Compile everything in a directory except slow models
ezdbt compile models/marts --dir --exclude tag:slow

# Test a model and everything downstream of it, stopping at the first failure
ezdbt test stg_orders -d -x

# Without tips
ezdbt run --no-tip
```

## Development

The project follows the same structure as [ezgit](https://github.com/yourusername/ezgit):
- `main.go` - Command routing and entry point
- `common.go` - Shared utilities (output, dbt execution, project detection, tables, input)
- `run.go`, `build.go`, `compile.go`, `test.go`, `ls.go`, `snapshot.go`, `freshness.go`, `retry.go`, `docs.go`, `debug.go`, `format.go` - One file per command, each holding its whole workflow, wired up in `main.go`
- `models.go` - Model data the commands share (model/directory lists, name matching, `-u`/`-d` lineage)
- `term_*.go` - Platform-specific color support (Windows/Unix)

## License

MIT License - see LICENSE file for details

## notes for me

The commands that benefit most are the ones that choose specific things to act on. A picker earns its keep there; for the rest a wrapper would just print dbt's own command back at you.

same picker pattern as run/build/test

build, run, compile, test, list	Already done.
seed	Pick from the CSVs under seed-paths, filter by text, --full-refresh. A near-copy of run.go.
snapshot	Pick from the snapshots under snapshot-paths. Also a near-copy of run.go.
show	Pick one model (a single choice), then --limit N (e.g. -n 20). It's a natural "what does this model look like?" step after run.
freshness (dbt source freshness on v1)	Pick sources, filtered by text. The wrapper can also hide the v1/v2 command difference.
run-operation	Probably the most useful new one. List the macros by scanning macros/ for {% macro name(args) %}, pick one, prompt for each argument, then build the --args YAML for you. That YAML is easy to get wrong by hand.

light wrapper: show then confirm

retry	Show the last command and what failed, from run_results.json, then confirm. Best paired with failed, as we discussed.
clean	List the clean-targets it will delete, then confirm, like ezgit clean.
clone	Model picker plus --state pointing at a prod manifest. Useful, but only for people who use deferral and state.
lint / format (v2 only)	Pick files, or default to the files git says have changed, then preview and confirm. Very ezgit-like, but v2 only for now.
docs	generate, then offer to serve it. Small convenience.
debug	Run it and explain the common failures in plain words. A target picker read from profiles.yml could be shared with every command's --target.

Little or no benefit to wrapping with a runner, maybe dont do these

deps, parse, init and help: these take nothing to choose, init is already interactive.
source beyond freshness, and check (v2): niche.
dbt platform CLI commands (cancel, environment, invocation, login, reattach): skip.
system and wizard: skip.