# Quick Start Guide for ezdbt

## Installation

### From Source

```bash
# Clone the repository
git clone https://github.com/yourusername/ezdbt.git
cd ezdbt

# Build the binary
go build -o ezdbt

# Move to your PATH (example for Windows)
move ezdbt.exe C:\Program Files\ezdbt\
# Or add the current directory to your PATH
```

### Prerequisites

- Go 1.22 or later (for building from source)
- dbt installed and available in your PATH
  - If using a virtual environment, activate it first
  - Or use a global dbt installation (see Sync-DbtVersion in NonsenseScripts)

## First Run

Navigate to your dbt project and run:

```bash
ezdbt run
```

This will:
1. ✅ Find your `dbt_project.yml` automatically
2. ✅ Scan for all model files
3. ✅ Show you a table of available models with IDs
4. ✅ Let you select which ones to run
5. ✅ Show you the exact command before running it
6. ✅ Execute `dbt run` with your selections

## Common Workflows

### Run all models starting with "fact_"

```bash
ezdbt run
# At the Model table, type: fact_
# (This will be enhanced in future versions with text filtering)
```

For now, you can:
1. Run `ezdbt run`
2. Note the IDs of models you want
3. Enter the IDs at the prompt

### Build a specific set of models

```bash
ezdbt build
# Select models at the prompt: "1 2 3"
# Or use ranges: "1-5"
```

### Compile to check for syntax errors

```bash
ezdbt compile
# Select models to check
# Press 'y' to run, 'l' to list first, 'q' to quit
```

### Preview what will run

```bash
ezdbt run
# Select models at the prompt
# When asked for confirmation, type 'l' to list selected models with dbt ls
# This shows exactly which dbt nodes will be selected without running
```

## Selection Guide

At the selection prompt, you can:

| Input | Result | Example |
|-------|--------|---------|
| `1 3 5` | Select models 1, 3, and 5 | Select three specific models |
| `1-5` | Select models 1 through 5 | Select a range |
| `1..5` | Same as 1-5 | Alternative range syntax |
| `1-20 ^5` | Select 1-20 except model 5 | Exclude specific models |
| `1-10 ^3 ^7` | Select 1-10 except 3 and 7 | Exclude multiple models |
| `a` or `A` | Select all models | Quick way to select everything |
| (blank) | No selection | Cancel this run |

## Confirmation Options

After selecting models, you'll see the command and be asked to confirm:

| Input | Action |
|-------|--------|
| `y` | Run the dbt command |
| (blank) | Same as `y` - run the command |
| `l` | List the selected models with `dbt ls` (dry run) |
| `q` | Quit without running anything |

## Troubleshooting

### "dbt command not found"

**Problem:** ezdbt can't find dbt

**Solution:**
- If using a virtual environment, activate it first:
  ```bash
  # Windows
  .venv\Scripts\activate
  
  # Linux/macOS
  source .venv/bin/activate
  ```
- Then run `ezdbt run`

### "Could not find dbt_project.yml"

**Problem:** ezdbt can't locate your dbt project

**Solutions:**
- Navigate into your dbt project directory
- Or set the environment variable:
  ```bash
  # Windows PowerShell
  $env:DBT_PROJECT_DIR = "C:\path\to\dbt\project"
  
  # Windows cmd
  set DBT_PROJECT_DIR=C:\path\to\dbt\project
  
  # Linux/macOS
  export DBT_PROJECT_DIR=/path/to/dbt/project
  ```

### "No models found"

**Problem:** ezdbt found your project but no `.sql` or `.py` files

**Solutions:**
- Ensure you have model files in your project
- Check that your `model-paths` in `dbt_project.yml` is correct
- Verify files have `.sql` or `.py` extensions

### No colored output on Windows

**Problem:** Output isn't colored

**Solution:**
- Ensure you're using a modern terminal:
  - Windows Terminal (recommended)
  - PowerShell 7+
  - Windows 10+ native console (should work)
- Avoid older Command Prompt if possible

### Disable tips/colors

```bash
# Disable colored output
set NO_COLOR=1
ezdbt run

# Disable explanatory tips
set NONSENSE_NO_TIPS=1
ezdbt run

# Both
set NO_COLOR=1
set NONSENSE_NO_TIPS=1
ezdbt run
```

## Tips & Tricks

### Speed up with aliases

**PowerShell:**
```powershell
Set-Alias -Name ezbr -Value ezdbt run
Set-Alias -Name ezbb -Value ezdbt build
Set-Alias -Name ezbc -Value ezdbt compile
```

**Bash/Zsh:**
```bash
alias ezbr='ezdbt run'
alias ezbb='ezdbt build'
alias ezbc='ezdbt compile'
```

Then use:
```bash
ezbr        # Instead of ezdbt run
ezbb        # Instead of ezdbt build
ezbc        # Instead of ezdbt compile
```

### Combine with git

After making model changes, you can review them before running:

```bash
# See what files changed
git diff

# Run the changed models
ezdbt run

# Or build if you want tests to run too
ezdbt build
```

## Getting Help

```bash
# Show available commands
ezdbt

# Show options for a command
ezdbt run --help
ezdbt build --help
ezdbt compile --help

# Disable tips for cleaner output
ezdbt run --no-tip
```

## Next Steps

- Try `ezdbt build` to include tests in your runs
- Use ranges and exclusions to refine your selections
- Add aliases to your shell profile for faster access
- Check out [ezgit](https://github.com/yourusername/ezgit) for similar git workflows

## Feedback & Issues

Found a bug or have a feature request? Please open an issue on GitHub!
