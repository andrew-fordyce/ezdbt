# ezdbt - Go Port Summary

## Overview

ezdbt is a Go port of the dbt functionality from NonsenseScripts PowerShell module. It provides friendly, interactive wrappers around common dbt commands following the same philosophy as ezgit for git commands.

## Ported Functionality

### From Start-Dbt.ps1

The main interactive command-runner from NonsenseScripts has been ported to Go with the following features:

#### Core Commands
- **`ezdbt run`** - Run selected dbt models
- **`ezdbt build`** - Build selected dbt models (run + test)
- **`ezdbt compile`** - Compile selected dbt models (syntax check + reference resolution)

#### Key Features

1. **Project Detection**
   - Searches for `dbt_project.yml` from current directory upward
   - Checks `DBT_PROJECT_DIR` environment variable
   - Falls back to git repository root
   - Shows which source was used for transparency

2. **Model Discovery**
   - Finds all `.sql` and `.py` files in model directories
   - Reads `model-paths` configuration from `dbt_project.yml`
   - Falls back to default `models/` directory
   - Displays count of discovered models

3. **Interactive Model Selection**
   - Displays table of available models with ID, name, and directory
   - Supports flexible selection syntax:
     - Individual IDs: `1 3 5`
     - Ranges: `1-5`, `1..5`, or `1.5` (all equivalent)
     - Exclusions: `1-10 ^3 ^5` (select 1-10 except 3 and 5)
     - Select all: `a` or `A` shorthand
   - Warnings for large model sets (>100 models)
   - Input validation with helpful error messages

4. **Confirmation Loop**
   - Shows full dbt command before execution
   - Allows preview with `dbt ls` before committing
   - Supports force execution with `dbt Fusion` (via `dbtf` alias - future enhancement)
   - Quit option with graceful exit

5. **Output & Presentation**
   - Colored output (follows PowerShell color scheme)
   - Cross-platform color support (Windows/Linux/macOS)
   - Dynamic table formatting with aligned columns
   - Explanatory tips (can be disabled with `--no-tip` or `NONSENSE_NO_TIPS`)
   - Clear error messages with guidance

### Not Yet Ported (Future Enhancements)

The following advanced features from Start-Dbt.ps1 are not yet implemented:

- **State Mode** - Comparing against previous dbt runs (`--select state:*`)
- **Text Filtering** - Real-time filtering by model name/directory/file
- **Scope Switching** - Runtime scope changes (File/Directory/Model/State)
- **Git History** - Showing which models have recent git changes
- **dbt Fusion** - Support for dbt Fusion CLI alternative
- **Multiple profiles** - Validation of dbt_project.yml against profiles.yml

### From Sync-DbtVersion.ps1

Not yet ported. This functionality is specific to Python virtual environments and may require a different approach in Go, or be handled via documentation about using `dbt` from the target Python environment.

## Project Structure

```
ezdbt/
├── .github/
│   └── workflows/
│       └── ci.yml              # GitHub Actions CI/CD
├── .gitignore
├── LICENSE                      # MIT License
├── README.md                    # User documentation
├── go.mod                       # Go module file
├── main.go                      # Command routing & entry point
├── common.go                    # Shared utilities (15KB)
│   ├── Output helpers (colors, tables)
│   ├── dbt execution (runDbt, dbt, dbtCode)
│   ├── Project detection (dbtProjectDir, isValidProjectDir)
│   ├── File discovery (findDbtFiles, dbtFile struct)
│   ├── Interactive input (prompt, resolveSelection)
│   └── Command framework (flagsFor, parseFlags, options)
├── run.go                       # run, build, compile commands
├── term_windows.go              # Windows ANSI color support
├── term_notwindows.go           # Unix/macOS color support
└── common_test.go               # Unit tests for common utilities
```

## Key Differences from PowerShell Version

1. **Syntax is Go-idiomatic** instead of PowerShell
2. **No virtual environment handling** - assumes dbt is available in PATH
3. **Simpler scope/filter model** - focuses on core functionality first
4. **Cross-platform by design** - color support built-in for Windows/Unix
5. **Single binary** - no module imports needed, easier distribution
6. **Standard Go testing** - uses `testing` package instead of Pester

## Usage Examples

```bash
# Interactive model selection with run command
ezdbt run

# Build models interactively  
ezdbt build

# Compile and check syntax
ezdbt compile

# Without explanatory tips
ezdbt run --no-tip

# Selection examples at the prompt:
# - "1 3 5" - select models 1, 3, and 5
# - "1-10" - select models 1 through 10
# - "1-20 ^5 ^10" - select 1-20 except 5 and 10
# - "a" - select all models
```

## Testing

Basic unit tests are included for:
- Selection parsing (`resolveSelection`)
- All-select expansion (`expandAllSelection`)
- Text truncation (`truncate`)

Run tests with:
```bash
go test ./...
```

## Building

```bash
go build -o ezdbt
```

For cross-platform builds:
```bash
GOOS=windows GOARCH=amd64 go build -o ezdbt.exe
GOOS=linux GOARCH=amd64 go build -o ezdbt
GOOS=darwin GOARCH=amd64 go build -o ezdbt
```

## Environment Variables

- `DBT_PROJECT_DIR` - Explicitly specify the dbt project directory
- `DBT_PROFILES_DIR` - Explicitly specify the profiles.yml directory
- `NO_COLOR` - Disable colored output
- `NONSENSE_NO_TIPS` - Disable explanatory tips

## Design Philosophy

Following the same principles as ezgit:

1. **Interactive first** - Provide visual feedback and confirmation loops
2. **Helpful errors** - Clear messages when something goes wrong
3. **User-friendly** - Sensible defaults, with options for power users
4. **Cross-platform** - Works consistently on Windows, Linux, and macOS
5. **Single binary** - Easy to install and use
6. **Discoverable** - Tips and help text guide users

## Future Enhancements

Potential additions in priority order:

1. Text filtering and scope switching
2. State mode for comparing dbt runs
3. Git history integration
4. dbt Fusion support
5. Configuration file for per-project settings
6. Fuzzy search for model selection
7. Output caching/memoization for faster repeated runs

## Related Projects

- **[ezgit](https://github.com/yourusername/ezgit)** - Friendly git wrapper (same philosophy)
- **[NonsenseScripts](https://github.com/yourusername/NonsenseScripts)** - Original PowerShell module
