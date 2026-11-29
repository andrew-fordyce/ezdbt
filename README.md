# ezdbt

Friendly, interactive wrappers around dbt. A Go port of the dbt helpers in my NonsenseScripts
PowerShell module, built the same way as ezgit: each command lets you pick what to act
on from a table, shows the exact dbt command, and asks before running it.

## Commands

```
ezdbt run       [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt build     [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--full-refresh] [--target X] [--exclude X]
ezdbt compile   [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--target X] [--exclude X]
ezdbt test      [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [-x | --fail-fast] [--target X] [--exclude X]
ezdbt ls        [model | text-filter] [-u[=N]] [-d[=N]] [--type T[,T]] [--target X] [--exclude X]
ezdbt snapshot  [snapshot | text-filter] [--target X] [--exclude X]
ezdbt freshness [source | text-filter] [--tables] [--target X] [--exclude X]
ezdbt retry
ezdbt docs      [model | text-filter] [--dir] [-u[=N]] [-d[=N]] [--empty-catalog] [--no-compile]
                [--serve-only | --no-serve] [--port N] [--no-browser] [--target X] [--exclude X]
ezdbt debug     [target | text-filter] [--connection]
ezdbt format    [model | text-filter] [--dir] [--check] [-l KEY=VALUE]...
```

- `run` - run the chosen models
- `build` - build the chosen models (run, then test, seed and snapshot in DAG order)
- `compile` - compile the chosen models (render Jinja and resolve references) without running them
- `test` - run the tests attached to the chosen models
- `ls` - list the project's models, tests, seeds, snapshots and sources in one table, without running anything
- `snapshot` - take the chosen snapshots
- `freshness` - check how fresh the chosen sources' data is (`dbt source freshness`), then summarise what needs attention
- `retry` - show what errored, failed or was skipped in the last dbt command, then rerun just that (`dbt retry`, dbt 1.6+)
- `docs` - generate the docs site with catalog queries for just the chosen models, then serve it
- `debug` - choose a profile target, see its settings and any unset env vars, then check it (`dbt debug`)
- `format` - format the chosen models' SQL with your `.sqlfluff` layout rules (`dbt format`, dbt v2)

Every command also takes `--no-tip` and `--help`.

## Install

Needs Go 1.22+ to build, and `dbt` on your PATH to run.

```bash
go build -o ezdbt .        # ezdbt.exe on Windows
```

Put the binary somewhere on your PATH, then run it from anywhere inside a dbt project.

## Choosing what to act on

The model commands (`run`, `build`, `compile`, `test`, `docs`, `format`) share one picker; `ls`,
`snapshot`, `freshness` and `debug` use the same pattern for their own lists.

| Argument / flag | Effect |
|-----------------|--------|
| `stg_orders` | An exact name skips the picker and selects that model |
| `orders` | Any other text filters the picker to models whose name or path contains it |
| `--dir` | Pick directories instead of single models (selected as `path:models/staging`) |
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
with `dbt ls` (`run`, `build`, `compile`, `test`, `snapshot`), and `q` quits. dbt always runs from the project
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

### ls

```bash
ezdbt ls orders               # every model, test, seed, source... whose name or path contains "orders"
ezdbt ls orders --type test   # just those tests (model, test, seed, snapshot, source, ...)
ezdbt ls stg_orders -d        # stg_orders and everything downstream of it
```

Runs `dbt ls --output json` and shows one table (type, name, path), grouped by type with counts.
Unlike dbt's `--select`, the text filter is a plain substring match on any resource's name or path,
so it finds the tests, sources and seeds for something as well as its models. With `-u` / `-d` the
filter instead chooses the models to start from, and the list follows their lineage.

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
ezdbt freshness                  # pick from every source
ezdbt freshness --tables claim   # pick single source tables instead of whole sources
```

Runs `dbt source freshness`, which every dbt version has. Sources come from the `sources:` YAML
under `model-paths`, and the picker shows each one's freshness config: `warn/error set`,
`loaded_at_field only` (nothing to be stale against) or `not configured`. Afterwards it reads
`target/sources.json` and lists every table that warned or errored, with how long since it loaded.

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
ezdbt format -l indent=2      # override a layout rule for this run (repeatable)
```

Runs `dbt format` (dbt v2) on the picked files or directories, one run per path. At the prompt,
`c` checks first with `dbt format --check`, lists the files that need formatting, then formats just
those. Files are rewritten in place, so review the result with `git diff`.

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

See [DEVELOPMENT.md](DEVELOPMENT.md).

## License

MIT - see [LICENSE](LICENSE).

## notes for me

The commands that benefit most are the ones that choose specific things to act on. A picker earns
its keep there; for the rest a wrapper would just print dbt's own command back at you. Stick to
commands in the official dbt spec.

Done: run, build, compile, test, ls, snapshot, freshness, retry, docs, debug, format.

Still worth doing (picker):
- seed - pick from the CSVs under seed-paths, filter by text, --full-refresh. A near-copy of run.go.
- run-operation - list the macros in macros/ (`{% macro name(args) %}`), pick one, prompt for each
  argument, then build the --args YAML, which is easy to get wrong by hand.
- show - pick one model, --limit N. Skipped for now: it runs the query, so just look in Snowflake.
- clone - model picker plus --state pointing at a prod manifest. Only for deferral/state users.
- lint (v2 only) - like format, plus `--changed`, then offer `--fix` and re-lint. A results summary
  needs a sample of `dbt lint --format json` output first.

Light or no wrapper:
- clean - nothing to pick; only worth it to warn before losing run_results.json or generated docs.
- deps, parse, init, help - nothing to choose; init is already interactive.
- source beyond freshness, check (v2): niche.
- dbt platform CLI (cancel, environment, invocation, login, reattach), system, wizard: skip.

Not yet ported from Start-Dbt.ps1: state mode (`state:modified` against a prod manifest), showing
which models have recent git changes, the dbt Fusion `dbtf` alias, and Sync-DbtVersion.ps1.
