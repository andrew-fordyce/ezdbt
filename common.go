// common.go - helpers shared by every ezdbt command: coloured output, running dbt, dbt project detection,
// and the interactive table renderer.
//
// All files in this folder are one Go package ("main"), so anything defined here can be used from
// other files without importing it.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------- output helpers ----------

var useColor bool

// PowerShell's console colour names mapped to ANSI codes. As in PowerShell, plain names like
// "Red" are the bright variants and "Gray"/"DarkGray" are the two greys.
var ansi = map[string]string{
	"Gray": "37", "DarkGray": "90", "Red": "91", "Green": "92",
	"Yellow": "93", "Blue": "94", "Magenta": "95", "Cyan": "96",
}

func paint(color, s string) string {
	code, ok := ansi[color]
	if !useColor || !ok {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func say(color, s string)       { fmt.Println(paint(color, s)) }
func sayInline(color, s string) { fmt.Print(paint(color, s)) }

// pad right-pads s with spaces to the given width, counting characters rather than bytes.
func pad(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// fail prints the standard red error (plus any guidance lines) and stops with exit code 1.
func fail(msg string, guidance ...string) {
	fmt.Println()
	say("Red", msg)
	for _, line := range guidance {
		fmt.Println(line)
	}
	fmt.Println()
	os.Exit(1)
}

// ---------- running dbt ----------

// dbtWorkDir is the folder dbt runs in ("" = the current folder). Commands set it to the dbt
// project root, because dbt resolves dbt_project.yml and path: selectors from where it runs.
var dbtWorkDir string

func dbtCommand(args ...string) *exec.Cmd {
	cmd := exec.Command("dbt", args...)
	cmd.Dir = dbtWorkDir
	return cmd
}

// dbtCode runs a dbt command and returns its captured output and exit code (-1 if dbt could not
// be run at all). Some dbt commands use the exit code to convey status.
func dbtCode(args ...string) (string, int) {
	out, err := dbtCommand(args...).Output()
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	return string(out), -1
}

// dbt runs a dbt command and returns its captured output and whether it exited successfully.
func dbt(args ...string) (string, bool) {
	out, code := dbtCode(args...)
	return out, code == 0
}

// runDbt runs a dbt command and lets its output go straight to the terminal (use this when the
// person should see what dbt says). Dbt inherits our keyboard, so anything that needs user input
// will work.
func runDbt(args ...string) bool {
	return runDbtEnv(nil, args...)
}

// runDbtEnv is runDbt with extra environment variables (KEY=value) set for that one command.
func runDbtEnv(extraEnv []string, args ...string) bool {
	cmd := dbtCommand(args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	return cmd.Run() == nil
}

// displayCommand renders a dbt command the way it is shown to the person: arguments containing
// whitespace are wrapped in single quotes (PowerShell style).
func displayCommand(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t\r\n") {
			a = "'" + strings.ReplaceAll(a, "'", "''") + "'"
		}
		parts[i] = a
	}
	return "dbt " + strings.Join(parts, " ")
}

var dbtVersionLine = regexp.MustCompile(`(?m)^\s*(?:dbt(?:-fusion)?\s+|(?:-\s*)?installed(?: version)?:\s*)v?(\d+)\.`)

// parseDbtMajor reads the major version from `dbt --version` output: "dbt 2.0.1" (v2),
// "dbt-fusion 2.0.0-beta.40" (Fusion previews) or "  - installed: 1.7.6" (v1). 0 means unknown,
// e.g. the dbt platform CLI, which reports its own version rather than dbt's.
func parseDbtMajor(out string) int {
	m := dbtVersionLine.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// dbtMajorVersion runs `dbt --version` and returns dbt's major version, or 0 if it can't tell.
func dbtMajorVersion() int {
	out, _ := dbtCode("--version")
	return parseDbtMajor(out)
}

// requireDbtV2 stops a v2-only command (format, lint) before it runs if dbt is v1. If the version
// can't be told (e.g. the dbt platform CLI), it warns and carries on, leaving dbt to decide.
func requireDbtV2(command string) {
	requireV2(dbtMajorVersion(), command)
}

// requireV2 is requireDbtV2 for a major version already read with dbtMajorVersion.
func requireV2(major int, command string) {
	switch {
	case major >= 2:
	case major == 1:
		fail(fmt.Sprintf("Error: dbt %s needs dbt v2, and this is dbt v1. Aborting.", command),
			"Check your version with: dbt --version. To upgrade, see docs.getdbt.com/docs/dbt-versions/dbt-upgrade/upgrading-to-v2")
	default:
		say("Yellow", fmt.Sprintf("Couldn't tell the dbt version from dbt --version; dbt %s needs v2, so it may fail.", command))
	}
}

// preflight checks dbt is installed and returns true if everything is OK.
func preflight() bool {
	if _, err := exec.LookPath("dbt"); err != nil {
		fail("Error: 'dbt' command not found in this session PATH. Aborting.",
			"Install dbt (via your project's virtual environment or globally) and try again.")
	}
	return true
}

// ---------- dbt project detection ----------

// dbtProjectDir attempts to find the dbt project root by searching for dbt_project.yml.
// It searches from the current working directory upward, and also checks the root of the git repo
// if one exists.
func dbtProjectDir() (string, string, error) {
	// Try current directory and parents
	current, err := os.Getwd()
	if err != nil {
		return "", "", err
	}

	// Check explicit DBT_PROJECT_DIR env var
	if explicit := os.Getenv("DBT_PROJECT_DIR"); explicit != "" {
		if isValidProjectDir(explicit) {
			return explicit, "DBT_PROJECT_DIR environment variable", nil
		}
		return "", "", fmt.Errorf("DBT_PROJECT_DIR points to %q but it doesn't contain dbt_project.yml", explicit)
	}

	// Search from current directory upward
	for {
		candidate := filepath.Join(current, "dbt_project.yml")
		if _, err := os.Stat(candidate); err == nil {
			return current, "current directory or parent", nil
		}

		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}

	// Try git repo root if inside one
	gitRoot, _ := gitRepoRoot()
	if gitRoot != "" && gitRoot != current {
		candidate := filepath.Join(gitRoot, "dbt_project.yml")
		if _, err := os.Stat(candidate); err == nil {
			return gitRoot, "git repository root", nil
		}
	}

	return "", "", fmt.Errorf("could not find dbt_project.yml")
}

// isValidProjectDir checks if a directory contains dbt_project.yml
func isValidProjectDir(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "dbt_project.yml"))
	return err == nil
}

// gitRepoRoot returns the root of the git repository, or empty string if not in one.
func gitRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}
	return "", err
}

// ---------- dbt profile detection ----------

// dbtProfilesDir finds the directory containing the profiles.yml dbt will use, in dbt's own order:
// DBT_PROFILES_DIR, then the folder dbt runs in (ezdbt runs it from the project root), then ~/.dbt.
func dbtProfilesDir(projectDir string) (string, string, error) {
	if explicit := os.Getenv("DBT_PROFILES_DIR"); explicit != "" {
		if _, err := os.Stat(filepath.Join(explicit, "profiles.yml")); err == nil {
			return explicit, "DBT_PROFILES_DIR environment variable", nil
		}
		return "", "", fmt.Errorf("DBT_PROFILES_DIR points to %q but it doesn't contain profiles.yml", explicit)
	}
	if _, err := os.Stat(filepath.Join(projectDir, "profiles.yml")); err == nil {
		return projectDir, "dbt project folder", nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		dbtDir := filepath.Join(home, ".dbt")
		if _, err := os.Stat(filepath.Join(dbtDir, "profiles.yml")); err == nil {
			return dbtDir, "~/.dbt", nil
		}
	}
	return "", "", fmt.Errorf("could not find profiles.yml in DBT_PROFILES_DIR, the project folder or ~/.dbt")
}

// ---------- dbt file discovery ----------

// dbtFile represents a dbt model or file
type dbtFile struct {
	Path      string
	Name      string
	Directory string
	Model     string
	Modified  string
}

// modelPaths reads model-paths from dbt_project.yml content. Without the setting, dbt uses "models".
func modelPaths(projectYml string) []string {
	return projectPaths(projectYml, "model-paths", "models")
}

// projectSetting reads a top-level setting such as profile: or name: from dbt_project.yml content,
// or "" if it isn't set.
func projectSetting(projectYml, key string) string {
	for _, line := range strings.Split(strings.ReplaceAll(projectYml, "\r\n", "\n"), "\n") {
		if rest, ok := strings.CutPrefix(line, key+":"); ok {
			if i := strings.Index(rest, " #"); i >= 0 {
				rest = rest[:i]
			}
			return strings.Trim(strings.TrimSpace(rest), `"'`)
		}
	}
	return ""
}

// projectPaths reads a list setting such as model-paths from dbt_project.yml content, in either
// YAML list style (["a", "b"] or "- a" lines), falling back to def when it isn't set.
func projectPaths(projectYml, key, def string) []string {
	unquote := func(s string) string {
		if i := strings.Index(s, " #"); i >= 0 {
			s = s[:i]
		}
		return strings.Trim(strings.TrimSpace(s), `"'`)
	}
	lines := strings.Split(strings.ReplaceAll(projectYml, "\r\n", "\n"), "\n")
	for i, line := range lines {
		rest, found := strings.CutPrefix(line, key+":")
		if !found {
			continue
		}
		var paths []string
		if rest = unquote(rest); strings.HasPrefix(rest, "[") {
			for _, p := range strings.Split(strings.Trim(rest, "[]"), ",") {
				if p = unquote(p); p != "" {
					paths = append(paths, p)
				}
			}
		} else {
			for _, l := range lines[i+1:] {
				l = strings.TrimSpace(l)
				if l == "" || strings.HasPrefix(l, "#") {
					continue
				}
				item, isItem := strings.CutPrefix(l, "-")
				if !isItem {
					break
				}
				if p := unquote(item); p != "" {
					paths = append(paths, p)
				}
			}
		}
		if len(paths) > 0 {
			return paths
		}
	}
	return []string{def}
}

// findDbtFiles finds the .sql and .py model files under the project's model paths.
func findDbtFiles(projectDir string) ([]dbtFile, error) {
	var paths []string
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = modelPaths(string(data))
	} else {
		paths = []string{"models"}
	}

	var files []dbtFile
	for _, modelPath := range paths {
		fullPath := filepath.Join(projectDir, modelPath)
		if err := filepath.Walk(fullPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() {
				return nil
			}
			if !strings.HasSuffix(info.Name(), ".sql") && !strings.HasSuffix(info.Name(), ".py") {
				return nil
			}

			relPath, _ := filepath.Rel(projectDir, path)
			modelName := info.Name()
			if strings.HasSuffix(modelName, ".sql") {
				modelName = strings.TrimSuffix(modelName, ".sql")
			} else if strings.HasSuffix(modelName, ".py") {
				modelName = strings.TrimSuffix(modelName, ".py")
			}
			relPath = filepath.ToSlash(relPath)
			files = append(files, dbtFile{
				Path:      relPath,
				Name:      info.Name(),
				Directory: pathpkg.Dir(relPath),
				Model:     modelName,
				Modified:  info.ModTime().Format("2006-01-02 15:04:05"),
			})
			return nil
		}); err != nil {
			return nil, err
		}
	}

	return files, nil
}

// ---------- dbt artifacts ----------

// age renders a number of seconds as "45m", "3h 20m" or "2d 4h".
func age(secs float64) string {
	d := time.Duration(secs) * time.Second
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}

// targetDir is where dbt writes its artifacts: DBT_TARGET_PATH, else target-path in dbt_project.yml, else target.
func targetDir(projectDir string) string {
	dir := os.Getenv("DBT_TARGET_PATH")
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); dir == "" && err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if rest, ok := strings.CutPrefix(line, "target-path:"); ok {
				if i := strings.Index(rest, " #"); i >= 0 {
					rest = rest[:i]
				}
				dir = strings.Trim(strings.TrimSpace(rest), `"'`)
			}
		}
	}
	if dir == "" {
		dir = "target"
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(projectDir, dir)
	}
	return dir
}

// ---------- table ----------

// A cell is one piece of text in a table, with an optional colour name ("" = default colour).
type cell struct{ text, color string }

// table prints a table with dynamically sized columns. Each row is a slice of cells, one per header.
// With withIndex, a 1-based "ID" column is added on the left.
// Prints nothing if there are no rows.
func table(title string, headers []string, rows [][]cell, withIndex bool) {
	if len(rows) == 0 {
		return
	}
	if withIndex {
		headers = append([]string{"ID"}, headers...)
		indexed := make([][]cell, len(rows))
		for i, r := range rows {
			indexed[i] = append([]cell{{text: strconv.Itoa(i + 1)}}, r...)
		}
		rows = indexed
	}

	widths := make([]int, len(headers))
	for c, h := range headers {
		widths[c] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for c, ce := range r {
			widths[c] = max(widths[c], utf8.RuneCountInString(ce.text))
		}
	}
	total := 2 * (len(headers) - 1)
	for _, w := range widths {
		total += w
	}
	sep := strings.Repeat("-", total)
	last := len(headers) - 1

	fit := func(text string, c int) string {
		if c == last {
			return text
		}
		return pad(text, widths[c]) + "  "
	}

	if title != "" {
		fmt.Println()
		say("Gray", title)
	}
	say("DarkGray", sep)
	for c, h := range headers {
		sayInline("DarkGray", fit(h, c))
	}
	fmt.Println()
	say("DarkGray", sep)
	for _, r := range rows {
		for c, ce := range r {
			sayInline(ce.color, fit(ce.text, c))
		}
		fmt.Println()
	}
	say("DarkGray", sep)
}

// ---------- interactive input ----------

var stdin = bufio.NewReader(os.Stdin)

// stdinIsTerminal is true when a person is typing (as opposed to input coming from a pipe or file).
var stdinIsTerminal = func() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}()

// prompt shows text followed by ": " and reads one line. ok is false if input ended before
// anything was typed (Ctrl-D, or a closed pipe).
func prompt(text string) (line string, ok bool) {
	fmt.Print(text + ": ")
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		fmt.Println()
		return "", false
	}
	line = strings.TrimRight(line, "\r\n")
	if !stdinIsTerminal {
		fmt.Println(line)
	}
	return line, true
}

var (
	rangeToken  = regexp.MustCompile(`^(\d+)[.\-]{1,2}(\d+)$`)
	numberToken = regexp.MustCompile(`^\d+$`)
)

const maxRangeSpan = 1_000_000
const maxListedIDs = 20

// resolveSelection turns text like "1-3 5 ^2" into a sorted, de-duplicated list of IDs, where a
// leading ^ excludes an ID or range. limit is the highest valid ID. On bad input it returns a
// plain-English reason instead.
func resolveSelection(input string, limit int) (ids []int, reason string) {
	include := map[int]bool{}
	exclude := map[int]bool{}

	for _, token := range strings.Fields(input) {
		invalid := fmt.Sprintf("'%s' is not a valid ID or range.", token)
		core := strings.TrimPrefix(token, "^")
		target := include
		if strings.HasPrefix(token, "^") {
			target = exclude
		}

		if m := rangeToken.FindStringSubmatch(core); m != nil {
			start, err1 := strconv.Atoi(m[1])
			finish, err2 := strconv.Atoi(m[2])
			if err1 != nil || err2 != nil {
				return nil, invalid
			}
			if start > finish {
				start, finish = finish, start
			}
			if finish-start > maxRangeSpan {
				return nil, invalid
			}
			for i := start; i <= finish; i++ {
				target[i] = true
			}
		} else if numberToken.MatchString(core) {
			n, err := strconv.Atoi(core)
			if err != nil {
				return nil, invalid
			}
			target[n] = true
		} else {
			return nil, invalid
		}
	}

	var bad []int
	for _, set := range []map[int]bool{include, exclude} {
		for id := range set {
			if id < 1 || id > limit {
				bad = append(bad, id)
			}
		}
	}
	if len(bad) > 0 {
		sort.Ints(bad)
		var names []string
		for i, id := range bad {
			if i == 0 || id != bad[i-1] {
				names = append(names, strconv.Itoa(id))
			}
		}
		shown := strings.Join(names, ", ")
		if len(names) > maxListedIDs {
			shown = strings.Join(names[:maxListedIDs], ", ") + fmt.Sprintf(", ... (%d more)", len(names)-maxListedIDs)
		}
		return nil, fmt.Sprintf("ID(s) %s are out of range (1-%d).", shown, limit)
	}

	for id := range include {
		if !exclude[id] {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids, ""
}

// expandAllSelection turns "a" or "A" into "1-N" for selecting all items
func expandAllSelection(input string, limit int) string {
	if strings.EqualFold(strings.TrimSpace(input), "a") {
		return fmt.Sprintf("1-%d", limit)
	}
	return input
}

// ---------- truncate ----------

// truncate shortens text to at most `limit` characters, ending in "..." 
func truncate(s string, limit int) string {
	r := []rune(s)
	switch {
	case len(r) <= limit:
		return s
	case limit == 0:
		return ""
	case limit < 4:
		return string(r[:limit])
	}
	return string(r[:limit-3]) + "..."
}

// ---------- commands ----------

// options are the settings every command shares.
type options struct{ noTip bool }

// flagsFor starts a flag set for a command. Every command understands --no-tip.
func flagsFor(name string, usageArgs ...string) (*flag.FlagSet, *options) {
	o := &options{noTip: os.Getenv("NONSENSE_NO_TIPS") != ""}
	commandName := "ezdbt " + name
	if len(usageArgs) > 0 {
		commandName += " " + strings.Join(usageArgs, " ")
	}
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.BoolVar(&o.noTip, "no-tip", o.noTip, "hide the explanatory tip")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: %s [options]\n\noptions:\n", fs.Name())
		fs.VisitAll(func(f *flag.Flag) {
			if f.Usage == "" {
				return // hidden, e.g. a dbt v2 flag on dbt v1
			}
			flagText := "--" + f.Name
			if len(f.Name) == 1 {
				flagText = "-" + f.Name
			}
			fmt.Fprintf(fs.Output(), "  %-18s %s\n", flagText, f.Usage)
		})
	}
	return fs, o
}

// parseFlags parses a command's arguments. ok is false when the program should stop now.
func parseFlags(fs *flag.FlagSet, args []string) (code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return 2, false
	}
	return 0, true
}

// parseFlagsInterspersed is parseFlags plus up to max positional arguments, which may come before,
// between or after the flags (Go's flag package alone stops at the first positional). Everything
// after "--" is positional.
func parseFlagsInterspersed(fs *flag.FlagSet, args []string, max int) (pos []string, code int, ok bool) {
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0, false
			}
			return nil, 2, false
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			pos = append(pos, rest...)
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) > max {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument %q\n", fs.Name(), pos[max])
		return nil, 2, false
	}
	return pos, 0, true
}

// showTip prints an explanatory tip unless tips are switched off.
func showTip(o options, text string) {
	if !o.noTip {
		say("Blue", text)
	}
}

// helper function for max (not in older Go versions)
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
