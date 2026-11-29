# ezdbt

Friendly, interactive Go wrappers around dbt commands. Inspired by the PowerShell version in NonsenseScripts.

## Commands

- `ezdbt run` - Interactively choose dbt models and run them
- `ezdbt build` - Build models interactively (runs models, then tests)
- `ezdbt compile` - Compile models interactively (checks syntax and resolves references)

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
2. Scans for all `.sql` and `.py` model files
3. Presents an interactive table of available models
4. Lets you select which models to run by ID, range, or exclusion
5. Shows the command that will be executed
6. Confirms before running `dbt run`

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
1. Checking the `-ProjectDir` environment variable (or DBT_PROJECT_DIR)
2. Searching from the current directory upward for `dbt_project.yml`
3. Checking the git repository root

## Environment Variables

- `DBT_PROJECT_DIR` - Explicitly set the dbt project directory
- `NO_COLOR` - Disable colored output
- `NONSENSE_NO_TIPS` - Disable explanatory tips

## Examples

```bash
# Interactive model selection
ezdbt run

# Build with confirmation
ezdbt build

# Compile and list first
ezdbt compile

# Without tips
ezdbt run --no-tip

# Run, then select "1-5" at the prompt
ezdbt run
# ... shows available models ...
# Input your selection: 1-5
# Lists the command and shows confirmation
```

## Development

The project follows the same structure as [ezgit](https://github.com/yourusername/ezgit):
- `main.go` - Command routing and entry point
- `common.go` - Shared utilities (output, dbt execution, project detection, tables, input)
- `run.go` - Implementation of run, build, and compile commands
- `term_*.go` - Platform-specific color support (Windows/Unix)

## License

MIT License - see LICENSE file for details

