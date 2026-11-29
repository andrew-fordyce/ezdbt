# ezdbt Development Guide

This guide explains how to maintain, test, and extend ezdbt.

## Project Setup

### Prerequisites
- Go 1.22 or later
- git
- Text editor or IDE

### Clone & Build
```bash
cd C:\Users\FordycA\repos\ezdbt
go build -o ezdbt
```

### Verify Installation
```bash
./ezdbt
./ezdbt run --help
./ezdbt build --help
./ezdbt compile --help
```

## Code Structure Overview

### Entry Point: main.go
- Parses command-line arguments
- Routes to appropriate command
- Returns exit codes

### Shared Utilities: common.go
- Output formatting (colors, tables)
- dbt execution (subprocess management)
- Project detection
- File discovery
- Interactive input handling
- Command framework

### Commands: one file per command
Like ezgit, each command file holds its whole workflow in its `run...Command` function: flags,
tip, finding the project, the picker, the confirm prompt, running dbt, and what to say afterwards.
Next to it sits a request type (`runRequest`, `testRequest`, ...) whose `args()` and `listArgs()`
build the dbt command line and the `l` preview, which keeps them easy to unit-test.

- `run.go` - `ezdbt run` (`--full-refresh`; suggests testing afterwards)
- `build.go` - `ezdbt build` (`--full-refresh`; `l` lists models, tests, seeds and snapshots)
- `compile.go` - `ezdbt compile` (points at `target/compiled` afterwards)
- `test.go` - `ezdbt test` (`-x`/`--fail-fast`; `l` lists the tests)
- `ls.go` - `ezdbt ls` (read-only; parses `dbt ls --output json` and text-filters every resource type)
- `snapshot.go` - `ezdbt snapshot` (finds snapshots in `snapshot-paths` itself: `.sql` blocks and YAML with `relation:`)
- `freshness.go` - `ezdbt freshness` (sources from YAML, `--tables`; summarises `target/sources.json` afterwards)
- `retry.go` - `ezdbt retry` (no picker; shows the last command and what failed from `run_results.json`, then confirms)
- `docs.go` - `ezdbt docs` (model picker; 'a' leaves `--select` off for the whole project; generates then serves, stopping cleanly on Ctrl+C)
- `debug.go` - `ezdbt debug` (target picker; reads the project's profile from profiles.yml by hand, fills in `env_var()` values and flags unset ones)
- `format.go` - `ezdbt format` (model/dir picker over .sql files; selectors are file paths, one `dbt format` per path; optional `--check` pass first)

`common.go` also has the dbt artifact helpers several commands share: `targetDir` (where dbt writes
`run_results.json` / `sources.json`) and `age`.

`models.go` holds only the data the model commands share: the model / directory list
(`listModels`), exact-name and filter matching, and the `-u` / `-d` lineage flag (`depth`,
`withLineage`).

### Platform Support
- `term_windows.go` - Windows ANSI color
- `term_notwindows.go` - Unix/Linux/macOS color

## Development Workflow

### 1. Create a Feature Branch
```bash
git checkout -b feature/text-filtering
```

### 2. Write Code
- Modify appropriate .go file
- Add helper functions to common.go if reusable
- Put each command in its own file named after it (e.g. `seed.go`), registered in main.go

### 3. Add Tests
```go
// In common_test.go
func TestNewFeature(t *testing.T) {
    result := newFeature()
    if result != expected {
        t.Errorf("newFeature() = %v, want %v", result, expected)
    }
}
```

### 4. Build and Test
```bash
go build -o ezdbt
go test ./...
./ezdbt run --help
```

### 5. Test Manually
```bash
# Try with a real dbt project
cd /path/to/dbt/project
/path/to/ezdbt/ezdbt run
```

### 6. Commit
```bash
git add .
git commit -m "Add text filtering feature"
```

## Common Development Tasks

### Add a New Command

1. **Create `new.go` for the command**, with the whole workflow in its `runNewCommand` function.
   For a command that picks models, copy `run.go` and change what's specific; for anything else
   write the flow directly:
```go
func runNewCommand(args []string) int {
    fs, o := flagsFor("new")
    code, ok := parseFlags(fs, args)
    if !ok { return code }
    
    showTip(*o, "Description of what this command does")
    
    // Your command logic here
    projectDir, _, err := dbtProjectDir()
    if err != nil {
        fail("Error finding project", "Make sure you're in a dbt project")
    }
    
    // ... more implementation ...
    
    return 0  // success
}
```

2. **Register in main.go:**
```go
var commands = []command{
    // ... existing commands ...
    {"new", "description of new command", runNewCommand},
}
```

3. **Add tests if appropriate:**
```go
// In common_test.go
func TestNewFeature(t *testing.T) {
    // test your implementation
}
```

4. **Update README.md:**
```markdown
## new command
Description and examples
```

### Add a Shared Utility Function

1. **Add to common.go:**
```go
// newUtility does something useful
func newUtility(input string) (string, error) {
    if input == "" {
        return "", fmt.Errorf("input required")
    }
    // implementation
    return result, nil
}
```

2. **Add tests:**
```go
// In common_test.go
func TestNewUtility(t *testing.T) {
    result, err := newUtility("test")
    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
    if result != expected {
        t.Errorf("got %v, want %v", result, expected)
    }
}
```

### Add Platform-Specific Code

1. **For Windows:**
```go
//go:build windows
package main

func myWindowsFeature() {
    // Windows-specific implementation
}
```

2. **For Unix/Linux/macOS:**
```go
//go:build !windows
package main

func myWindowsFeature() {
    // Unix-specific implementation
}
```

The build system automatically picks the right one.

### Enhance Error Messages

Look for `fail()` calls and add helpful guidance:

```go
// Before
fail("Error: could not find project")

// After
fail("Error: could not find dbt_project.yml",
    "Navigate to your dbt project directory, or",
    "set the DBT_PROJECT_DIR environment variable")
```

## Testing Strategy

### Unit Tests (What to Test)
- Parsing and string manipulation
- Selection resolution
- Table rendering
- Path operations
- File discovery

### Integration Tests (Manual)
- Run with actual dbt projects
- Try different configurations
- Test on Windows/Linux/macOS

### Test File Organization
```go
// common_test.go

func TestFeature1(t *testing.T) { ... }
func TestFeature2(t *testing.T) { ... }

func TestEdgeCases(t *testing.T) {
    tests := []struct{
        input string
        want  string
        fail  bool
    }{
        // test cases
    }
    
    for _, tt := range tests {
        // run test
    }
}
```

### Run Tests
```bash
# Run all tests
go test ./...

# Run with verbose output
go test -v ./...

# Run specific test
go test -run TestFeature ./...

# Run tests with coverage
go test -cover ./...
```

## Code Style

### Follow Go Conventions
- Use `camelCase` for functions and variables
- Use `PascalCase` for exported functions/types
- Keep lines under 100 characters when possible
- Use meaningful variable names

### Comments
- Comment exported functions
- Comment complex logic
- Avoid obvious comments
- Use comment blocks for sections

```go
// good: explains the why
// resolveSelection parses user input like "1-3 5 ^2" into a slice of IDs
func resolveSelection(input string, limit int) ([]int, error) {
    // ...
}

// avoid: states the obvious
// loop through files
for _, f := range files {
    // ...
}
```

### Error Handling
```go
// Preferred
if err != nil {
    fail("Error: descriptive message", "helpful guidance")
}

// For testing
if err != nil {
    t.Fatalf("unexpected error: %v", err)
}

// For recoverable errors
if err != nil {
    say("Yellow", fmt.Sprintf("Warning: %v", err))
}
```

## Debugging Tips

### Print Debugging
```go
// Log with colors
say("Blue", fmt.Sprintf("Debug: %v", variable))

// Log without formatting
fmt.Printf("Debug: %#v\n", variable)
```

### Common Issues

**Problem: Can't find dbt_project.yml**
```go
// Add debugging to dbtProjectDir()
say("DarkGray", fmt.Sprintf("Searching from: %s", current))
```

**Problem: Model selection not working**
```go
// Add debugging to interactiveModelSelection()
say("Blue", fmt.Sprintf("Found %d files", len(files)))
say("Blue", fmt.Sprintf("User input: %q", line))
```

**Problem: dbt command fails**
```go
// runDbt() already shows dbt's output
// Check that dbt is installed: dbt --version
```

## Cross-Platform Testing

### Windows (PowerShell)
```powershell
go build -o ezdbt
.\ezdbt run
```

### Linux
```bash
go build -o ezdbt
./ezdbt run
```

### macOS
```bash
go build -o ezdbt
./ezdbt run
```

### Cross-Compile
```bash
# Build for Windows from Linux
GOOS=windows GOARCH=amd64 go build -o ezdbt.exe

# Build for Linux from Windows
GOOS=linux GOARCH=amd64 go build -o ezdbt

# Build for macOS
GOOS=darwin GOARCH=amd64 go build -o ezdbt
```

## Performance Considerations

### File Discovery
- `filepath.Walk()` is efficient for most projects
- For 10,000+ models, add progress indicator

### Table Rendering
- Dynamic sizing is O(n) where n = number of models
- No significant performance issues up to ~1000 models

### dbt Execution
- Uses `exec.Command()` which is efficient
- Output streams live to terminal (good UX)

### Memory
- No significant memory usage
- Safe for resource-constrained environments

## Documentation

### When to Update
- Add new feature → Update README.md
- Change command behavior → Update QUICKSTART.md
- Major architectural change → Update ARCHITECTURE.md
- Add helper function → Add inline comments
- Fix bugs → Update PORTING_NOTES.md if relevant

### Documentation Locations
- **README.md** - User-facing features
- **QUICKSTART.md** - Getting started guide
- **ARCHITECTURE.md** - Code design
- **Code comments** - Implementation details

## CI/CD Pipeline

### GitHub Actions (.github/workflows/ci.yml)
Runs on every push and pull request:
1. Checkout code
2. Setup Go
3. Run tests
4. Build for Linux and Windows

### Local CI Equivalent
```bash
# Simulate CI pipeline
go test -v ./...
GOOS=linux GOARCH=amd64 go build -o /dev/null .
GOOS=windows GOARCH=amd64 go build -o /dev/null .
```

## Release Process

1. **Update version** (optional, follow semver)
2. **Build release binaries:**
   ```bash
   GOOS=windows GOARCH=amd64 go build -o ezdbt.exe
   GOOS=linux GOARCH=amd64 go build -o ezdbt
   GOOS=darwin GOARCH=amd64 go build -o ezdbt-mac
   ```
3. **Tag release:**
   ```bash
   git tag v1.0.0
   git push origin v1.0.0
   ```
4. **Create GitHub Release**
   - Upload binaries
   - Add release notes

## Future Enhancement Ideas

### Prioritized Backlog
1. Text filtering in model table
2. Scope switching (File/Directory/Model)
3. State mode (compare dbt runs)
4. Configuration file support
5. Git integration (show recent changes)
6. Fuzzy search
7. Pagination for 10,000+ models

### How to Implement Text Filtering
```go
// In interactiveModelSelection()
1. Add text filter parameter
2. Display "Filter: xyz" in table header
3. Filter rows before display
4. Allow updating filter with 'f' or 't' command
```

### How to Implement State Mode
```go
// New file state.go
func interactiveStateSelection() {
    // List changed/failed models
    // Let user select
    // Run with state:* selectors
}
```

## Troubleshooting Guide

### Build Issues
```bash
# Clean build
rm ezdbt ezdbt.exe
go build -o ezdbt

# Check Go version
go version  # Should be 1.22+

# Check imports
go mod tidy
```

### Test Failures
```bash
# Run with verbose output
go test -v ./...

# Run specific test
go test -run TestName -v ./...

# Check test file
cat common_test.go
```

### Runtime Issues
- Always check: Is dbt installed?
- Always check: Are we in a dbt project?
- Always check: Does dbt_project.yml exist?

## Getting Help

- **Go documentation**: https://golang.org/doc
- **Go tools**: `go help <topic>`
- **GitHub issues**: Report bugs and feature requests

## Contributing Guidelines

1. Fork the repository
2. Create a feature branch
3. Make changes with tests
4. Update documentation
5. Submit a pull request

---

**Happy coding! 🚀**
