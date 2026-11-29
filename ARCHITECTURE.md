# ezdbt Architecture

## Project Overview

ezdbt is a single-package Go project that provides interactive CLI wrappers around dbt commands. It's structured similarly to [ezgit](https://github.com/yourusername/ezgit) with shared utilities and command-specific implementations.

## File Organization

```
ezdbt/
├── Core Files
│   ├── main.go               - Entry point, command routing
│   ├── common.go             - Shared utilities (~400 lines)
│   └── run.go                - run/build/compile command implementations
│
├── Platform-Specific
│   ├── term_windows.go       - Windows ANSI color support
│   └── term_notwindows.go    - Unix/Linux/macOS color support
│
├── Testing
│   └── common_test.go        - Unit tests for utilities
│
├── Configuration
│   ├── go.mod                - Go module definition
│   └── .github/workflows/ci.yml - GitHub Actions CI/CD
│
├── Documentation
│   ├── README.md             - Main user documentation
│   ├── QUICKSTART.md         - Quick start guide
│   ├── PORTING_NOTES.md      - Details about porting from PowerShell
│   └── ARCHITECTURE.md       - This file
│
└── Metadata
    ├── LICENSE               - MIT License
    └── .gitignore           - Git ignore patterns
```

## Code Organization

### main.go (~50 lines)

Handles command-line argument parsing and routing.

```
main()
  ├── Parse os.Args
  ├── Route to command.run()
  └── Exit with return code
```

**Command Structure:**
- Defined as slice of `command` structs
- Each has name, summary, and run function
- Run functions return exit code (0=success)

### common.go (~400 lines)

Provides shared utilities organized into sections:

#### Output Helpers
- `paint(color, s)` - Apply ANSI color
- `say(color, s)` - Print colored line
- `sayInline(color, s)` - Print without newline
- `pad(s, width)` - Right-pad to width
- `fail(msg, guidance...)` - Print error and exit

#### dbt Execution
- `dbt(args...) (string, bool)` - Run dbt, return output + success
- `dbtCode(args...) (string, int)` - Run dbt, return output + exit code
- `runDbt(args...) bool` - Run dbt, show output live
- `runDbtEnv(extraEnv, args...) bool` - runDbt with environment vars
- `displayCommand(args) string` - Format command for display
- `preflight() bool` - Verify dbt is installed

#### Project Detection
- `dbtProjectDir() (string, string, error)` - Find dbt_project.yml, return path + source
- `isValidProjectDir(dir) bool` - Check if dir contains dbt_project.yml
- `dbtProfilesDir(projectDir) (string, string, error)` - Find the profiles.yml dbt will use (DBT_PROFILES_DIR, project folder, ~/.dbt)
- `gitRepoRoot() (string, error)` - Find git repository root

#### File Discovery
- `findDbtFiles(projectDir) ([]dbtFile, error)` - Scan for model files
- `dbtFile` struct - Represents one model file
- Handles both `.sql` and `.py` files
- Respects `model-paths` from dbt_project.yml

#### Table Rendering
- `cell` struct - Single table cell with text and color
- `table(title, headers, rows, withIndex)` - Render formatted table
- Dynamic column sizing
- Colored output with borders

#### Interactive Input
- `stdin` - Buffered stdin reader
- `stdinIsTerminal` - Is input from a real terminal?
- `prompt(text) (string, bool)` - Read one line from user
- `resolveSelection(input, limit) ([]int, string)` - Parse "1 3-5 ^2" format
- `expandAllSelection(input, limit) string` - Expand "a" to "1-N"

#### Command Framework
- `options` struct - Shared command options
- `flagsFor(name, ...args)` - Create flagset for command
- `parseFlags(fs, args)` - Parse and validate flags
- `showTip(o, text)` - Show tip unless --no-tip

### run.go (~270 lines)

Implements the three interactive commands:

#### Command Functions
- `runRunCommand(args) int` - `ezdbt run`
- `runBuildCommand(args) int` - `ezdbt build`  
- `runCompileCommand(args) int` - `ezdbt compile`

Each command:
1. Parses flags
2. Shows tip
3. Finds dbt project
4. Discovers model files
5. Calls `interactiveModelSelection()`
6. Shows command and asks for confirmation
7. Executes dbt via `runDbtModel()`

#### Helper Functions
- `interactiveModelSelection(files, opts) ([]int, error)` - Display table, get selections
- `runDbtModel(command, models) int` - Execute dbt command and return exit code

### term_windows.go (~30 lines)

Windows-specific color support:

```go
enableColor() bool
  ├── Load kernel32.dll
  ├── Get console mode via GetConsoleMode
  ├── Enable virtual terminal processing
  └── Return success
```

### term_notwindows.go (~15 lines)

Unix/Linux/macOS color support:

```go
enableColor() bool
  ├── Check if stdout is a terminal
  └── Return true if it is (terminals support ANSI)
```

Build tags ensure only one is compiled per platform:
- `//go:build windows` for term_windows.go
- `//go:build !windows` for term_notwindows.go

### common_test.go (~60 lines)

Unit tests for utility functions:

- `TestResolveSelection` - Selection parsing
- `TestExpandAllSelection` - "a" expansion
- `TestTruncate` - Text truncation

Run with: `go test ./...`

## Data Flow

### Typical Run

```
User runs: ezdbt run
     ↓
main() routes to runRunCommand()
     ↓
Show tip + find dbt project
     ↓
Scan for model files
     ↓
Show table with 1-based IDs
     ↓
User enters selection: "1-5 ^2"
     ↓
resolveSelection() parses input → [1,3,4,5]
     ↓
Build command: dbt run --select model1 model3 model4 model5
     ↓
Show command and prompt for confirmation
     ↓
User enters "y"
     ↓
runDbt() executes: dbt run --select ...
     ↓
Live output displayed to user
     ↓
Return exit code (0 = success)
```

## Key Design Decisions

### 1. Single Package
- All code in `main` package
- No internal packages
- Simpler to build and distribute
- Follows ezgit pattern

### 2. Shared Command Framework
- `options` struct for --no-tip, etc.
- Reusable `flagsFor()` and `parseFlags()`
- Consistent experience across commands

### 3. Build-time Platform Detection
- Compile-time selection via build tags
- No runtime OS checks for color support
- Cleaner, more efficient code

### 4. Flexible Selection Syntax
- `1 3 5` - individual IDs
- `1-5` - ranges
- `^2` - exclusions
- Familiar from many CLI tools

### 5. User-Friendly Defaults
- Finds dbt project automatically
- Shows tips on first run (disable with --no-tip)
- Respects NO_COLOR env var
- Colored output by default

### 6. Confirmation Loops
- Always show command before running
- Options to preview with `dbt ls`
- Quit option always available
- Prevents accidental runs

## Extension Points

### Adding a New Command

1. Create `newcommand.go`
2. Write `runNewCommand(args []string) int`
3. Add to commands slice in main.go
4. Command gets --no-tip and --help automatically

Example:
```go
// newcommand.go
func runNewCommand(args []string) int {
    fs, o := flagsFor("new")
    code, ok := parseFlags(fs, args)
    if !ok { return code }
    
    showTip(*o, "This command does something new")
    // ... implementation ...
    return 0
}

// main.go
var commands = []command{
    // ... existing commands ...
    {"new", "description of new command", runNewCommand},
}
```

### Adding Project Detection Logic

Modify `dbtProjectDir()` in common.go to check additional locations.

### Adding File Filtering

Extend `findDbtFiles()` to support:
- `.jinja` files
- `.yml` files
- Custom patterns

### Platform-Specific Code

Create new `term_*.go` files with:
- `//go:build <constraint>` tag
- `enableColor() bool` function

Compiler automatically picks the right one.

## Testing Strategy

### Unit Tests
- Test parsing functions
- Test string manipulation
- In `common_test.go`

### Integration Testing
- Manual testing with real dbt projects
- Future: fixture projects in test data
- Future: CI/CD test runs

### Cross-Platform Testing
- GitHub Actions runs on Linux
- Manual testing on Windows/macOS

## Performance Considerations

### File Discovery
- `filepath.Walk()` is efficient
- Single pass through directory tree
- No recursive goroutines needed

### Table Rendering
- Dynamic sizing in one pass
- Columns sized to max content width
- Efficient for typical project sizes (100-1000 models)

### Large Projects (10,000+ models)
- Future: Add pagination
- Future: Add incremental search
- Future: Add caching

## Dependencies

### Standard Library Only
- `bufio` - Buffered I/O
- `errors` - Error handling
- `exec` - Run external commands
- `flag` - Command-line flags
- `fmt` - String formatting
- `os` - File and OS operations
- `path/filepath` - Path handling
- `regexp` - Pattern matching
- `runtime` - Platform detection
- `sort` - Sorting
- `strconv` - Number conversion
- `strings` - String manipulation
- `unicode/utf8` - UTF-8 handling

### External Dependencies
- None! Pure Go standard library

This keeps the binary small and self-contained.

## Security Considerations

### Command Injection
- User selections parsed and validated before use
- Model names come from filesystem (safe)
- dbt command constructed safely

### File Access
- Only reads dbt_project.yml and model files
- Respects git repository boundaries
- No recursive unsafe operations

## Future Improvements

### Short Term
- Text filtering in table
- Scope switching (File/Directory/Model)
- State mode comparisons

### Medium Term
- Configuration files (~/.ezdbt/config)
- Fuzzy search
- Output caching
- Performance optimizations

### Long Term
- dbt Fusion support
- Custom selectors
- Multi-project support
- API mode (stdin/stdout for scripting)
