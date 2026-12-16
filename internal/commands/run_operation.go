// run_operation.go - `ezdbt run-operation`: choose a macro, fill in its arguments one by one, and
// run it with `dbt run-operation`. The arguments are turned into the --args YAML for you, which is
// easy to get wrong by hand (quoting, braces, shell escaping).
//
//	ezdbt run-operation                    pick from the project's macros
//	ezdbt run-operation grant_select       run that macro straight away (still asks for its arguments)
//	ezdbt run-operation grant              pick from macros whose name or file contains "grant"
//	ezdbt run-operation --packages         also list macros from installed packages (dbt_utils.star, ...)
//	ezdbt run-operation x --args '{a: 1}'  pass --args as given instead of asking
//
// Also: --target X (a different profiles.yml target).
//
// Macros are the {% macro name(args) %} blocks in .sql files under macro-paths (default macros),
// shown with their arguments and defaults. --packages adds those under packages-install-path
// (default dbt_packages) as package.macro, leaving out adapter implementations (default__x) and
// old-style tests (test_x). Only one macro is picked, not several, since each has its own
// arguments.
//
// For each argument, Enter keeps the default (or leaves a required one out, with a warning).
// In the --args YAML built from the answers (yamlArg), plain text is quoted as a string (so
// reporter, my_schema.old_table or a: b arrive as text); numbers, true / false / null, [lists] and
// {mappings} go in as typed; quote a value ('7') to force text. It runs against your target, so
// the target is shown before you confirm. There's no 'l' preview: dbt has nothing to list.
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ezdbt/internal/dbt"
	"ezdbt/internal/ui"
)

// runOperationRequest is one `dbt run-operation`: the macro and the arguments to call it with.
type runOperationRequest struct {
	macro   string // macro name, or package.macro for a package's macro
	argYAML string // the --args YAML, e.g. {role: 'reporter', days: 7}; empty for none
	target  string
}

// args is the dbt run-operation command line.
func (r runOperationRequest) args() []string {
	args := []string{"run-operation", r.macro}
	if r.argYAML != "" {
		args = append(args, "--args", r.argYAML)
	}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	return args
}

// macroArg is one parameter in a macro's signature, with its default if it has one.
type macroArg struct {
	name, def  string
	hasDefault bool
}

// macroDef is a macro found in the project or an installed package.
type macroDef struct {
	name, pkg, path string // pkg is "" for the project's own macros
	args            []macroArg
}

// qualified is the name run-operation is given: the macro, or package.macro.
func (m macroDef) qualified() string {
	if m.pkg == "" {
		return m.name
	}
	return m.pkg + "." + m.name
}

// signature is the argument list as written, e.g. "role, days=7".
func (m macroDef) signature() string {
	parts := make([]string, len(m.args))
	for i, a := range m.args {
		parts[i] = a.name
		if a.hasDefault {
			parts[i] += "=" + a.def
		}
	}
	return strings.Join(parts, ", ")
}

var macroStart = regexp.MustCompile(`\{%-?\s*macro\s+([A-Za-z_]\w*)\s*\(`)

// sqlMacros finds the {% macro name(args) %} blocks in a .sql file. The argument list can span
// lines and its defaults can hold quotes, commas and brackets, so it's scanned to the matching ")".
func sqlMacros(content, path string) []macroDef {
	var defs []macroDef
	for _, m := range macroStart.FindAllStringSubmatchIndex(content, -1) {
		end := closingParen(content, m[1])
		if end < 0 {
			continue
		}
		defs = append(defs, macroDef{name: content[m[2]:m[3]], path: path, args: splitMacroArgs(content[m[1]:end])})
	}
	return defs
}

// closingParen is the index of the ")" that closes the "(" just before start, skipping anything in
// quotes or nested brackets, or -1 if there isn't one.
func closingParen(s string, start int) int {
	depth := 0
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' && depth == 0:
			return i
		case c == ')' || c == ']' || c == '}':
			depth--
		}
	}
	return -1
}

// splitMacroArgs parses a macro's argument list ("role, days=7, cols=['a', 'b']") into arguments,
// splitting only on commas outside quotes and brackets.
func splitMacroArgs(s string) []macroArg {
	var parts []string
	depth, from := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			parts = append(parts, s[from:i])
			from = i + 1
		}
	}
	parts = append(parts, s[from:])
	var args []macroArg
	for _, p := range parts {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		name, def, hasDefault := strings.Cut(p, "=")
		args = append(args, macroArg{strings.TrimSpace(name), strings.Join(strings.Fields(def), " "), hasDefault})
	}
	return args
}

// macrosIn finds the macros in the .sql files under dir's macro-paths. pkg is the package name
// ("" for the project itself); paths are shown relative to root.
func macrosIn(root, dir, pkg string) ([]macroDef, error) {
	paths := []string{"macros"}
	if data, err := os.ReadFile(filepath.Join(dir, "dbt_project.yml")); err == nil {
		paths = dbt.ProjectPaths(string(data), "macro-paths", "macros")
	}
	var defs []macroDef
	for _, p := range paths {
		err := filepath.WalkDir(filepath.Join(dir, p), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".sql") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			for _, m := range sqlMacros(string(data), filepath.ToSlash(rel)) {
				m.pkg = pkg
				defs = append(defs, m)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return defs, nil
}

// findMacros finds the project's macros, sorted by name, and with packages the macros of every
// package installed under packages-install-path after them. Package macros that are adapter
// implementations (default__x, snowflake__x) or old-style tests (test_x) are left out: they're
// called through the macro that dispatches to them, not run on their own.
func findMacros(projectDir string, packages bool) ([]macroDef, error) {
	defs, err := macrosIn(projectDir, projectDir, "")
	if err != nil {
		return nil, err
	}
	sort.SliceStable(defs, func(i, j int) bool { return strings.ToLower(defs[i].name) < strings.ToLower(defs[j].name) })
	if !packages {
		return defs, nil
	}

	installPath := "dbt_packages"
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		if p := dbt.ProjectSetting(string(data), "packages-install-path"); p != "" {
			installPath = p
		}
	}
	entries, _ := os.ReadDir(filepath.Join(projectDir, installPath))
	var pkgDefs []macroDef
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(projectDir, installPath, e.Name())
		pkg := e.Name()
		if data, err := os.ReadFile(filepath.Join(dir, "dbt_project.yml")); err == nil {
			if name := dbt.ProjectSetting(string(data), "name"); name != "" {
				pkg = name
			}
		}
		found, err := macrosIn(projectDir, dir, pkg)
		if err != nil {
			return nil, err
		}
		for _, m := range found {
			if !strings.Contains(m.name, "__") && !strings.HasPrefix(m.name, "test_") {
				pkgDefs = append(pkgDefs, m)
			}
		}
	}
	sort.SliceStable(pkgDefs, func(i, j int) bool {
		return strings.ToLower(pkgDefs[i].qualified()) < strings.ToLower(pkgDefs[j].qualified())
	})
	return append(defs, pkgDefs...), nil
}

var yamlScalar = regexp.MustCompile(`^(?i:-?\d+(\.\d+)?|true|false|null|~)$`)

// yamlArg turns what was typed for an argument into a YAML value. Numbers, true / false / null,
// lists ([a, b]), mappings ({a: 1}) and anything already quoted go in as typed; any other text
// becomes a single-quoted string, so values like reporter, my_schema.table or a: b arrive as text.
func yamlArg(v string) string {
	v = strings.TrimSpace(v)
	switch {
	case yamlScalar.MatchString(v),
		strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]"),
		strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}"),
		len(v) >= 2 && (v[0] == '\'' || v[0] == '"') && v[len(v)-1] == v[0]:
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", "''") + "'"
}

// argsYAML builds the --args mapping from name / value pairs, e.g. {role: 'reporter', days: 7}.
// No pairs gives "", meaning no --args at all.
func argsYAML(pairs [][2]string) string {
	if len(pairs) == 0 {
		return ""
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = p[0] + ": " + yamlArg(p[1])
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// RunRunOperation is `ezdbt run-operation [macro | text-filter] [options]`. Returns the exit code.
func RunRunOperation(args []string) int {
	fs, o := flagsFor("run-operation", "[macro | text-filter]")
	var req runOperationRequest
	packages := fs.Bool("packages", false, "also list macros from installed packages (e.g. dbt_utils)")
	argsFlag := fs.String("args", "", "the macro's arguments as YAML, e.g. '{role: reporter}', instead of being asked for each")
	fs.StringVar(&req.target, "target", "", "profiles.yml target to use instead of the default")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "run-operation calls one macro against the warehouse, outside of any model: handy for grants,\n"+
		"dropping old tables or one-off fixes. It runs with your target's permissions, so check which\n"+
		"target it's on. You're asked for each argument; text is quoted for you, while numbers,\n"+
		"true / false, [lists] and {mappings} go in as typed (quote a value to force it to be text).")

	projectDir, projectSource, err := dbt.ProjectDir()
	if err != nil {
		ui.Fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbt.WorkDir = projectDir
	ui.Say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := dbt.SamePath(cwd, projectDir)

	macros, err := findMacros(projectDir, *packages)
	if err != nil {
		ui.Fail("Error: could not read dbt macros. Aborting.", err.Error())
	}
	if len(macros) == 0 {
		hint := "Macros are {% macro name(args) %} blocks in .sql files under macro-paths (default: macros)."
		if !*packages {
			hint += " Add --packages to list installed packages' macros too."
		}
		ui.Fail("Error: no macros found. Aborting.", hint)
	}
	items := make([]ui.PickItem, len(macros))
	for i, m := range macros {
		items[i] = ui.PickItem{
			Name:     m.qualified(),
			Selector: m.qualified(),
			Search:   m.qualified() + " " + m.path,
			Cells:    []ui.Cell{{Text: m.qualified()}, {Text: ui.Truncate(m.signature(), 60), Color: "Cyan"}, {Text: m.path, Color: "DarkGray"}},
		}
	}
	byName := map[string]macroDef{}
	for _, m := range macros {
		byName[m.qualified()] = m
	}

	// an exact name is chosen straight away; any other text narrows the list to pick from
	if len(pos) == 1 {
		if it, found := ui.ExactPickItem(items, pos[0]); found {
			req.macro = it.Selector
		} else if items = ui.FilterPickItems(items, pos[0]); len(items) == 0 {
			hint := "Check the spelling, or run without a filter to see every macro."
			if !*packages {
				hint += " For a package's macro, add --packages."
			}
			ui.Fail(fmt.Sprintf("Error: no macro matches '%s'. Aborting.", pos[0]), hint)
		}
	}

	if req.macro == "" {
		rows := make([][]ui.Cell, len(items))
		for i, it := range items {
			rows[i] = it.Cells
		}
		ui.Table("Available macros", []string{"Macro", "Arguments", "File"}, rows, true)
		fmt.Println()
		line, got := ui.Prompt("Select a macro to run by ID, or 'q' to quit")
		line = strings.TrimSpace(line)
		if !got || strings.EqualFold(line, "q") || line == "" {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := ui.ResolveSelection(line, len(items))
		switch {
		case reason != "":
			ui.Say("Red", "Error: "+reason)
			return 1
		case len(ids) != 1:
			ui.Say("Red", "Error: run-operation runs one macro at a time; choose a single ID.")
			return 1
		}
		req.macro = items[ids[0]-1].Selector
	}
	macro := byName[req.macro]

	// ask for each argument, unless --args gave them all
	if *argsFlag != "" {
		req.argYAML = *argsFlag
	} else if len(macro.args) > 0 {
		fmt.Println()
		ui.Say("Gray", fmt.Sprintf("Arguments for %s (Enter keeps a default):", req.macro))
		var pairs [][2]string
		for _, a := range macro.args {
			label := "  " + a.name + " (required)"
			if a.hasDefault {
				label = "  " + a.name + " (default " + a.def + ")"
			}
			line, got := ui.Prompt(label)
			if !got {
				ui.Say("DarkGray", "Quit.")
				return 0
			}
			if strings.TrimSpace(line) == "" {
				if !a.hasDefault {
					ui.Say("Yellow", "  "+a.name+" has no default, so the macro will see it as undefined.")
				}
				continue
			}
			pairs = append(pairs, [2]string{a.name, line})
		}
		req.argYAML = argsYAML(pairs)
	}

	fmt.Println()
	ui.Say("DarkGray", "Command to execute:")
	ui.Say("DarkGray", ui.DisplayCommand(req.args()))
	if !inProjectRoot {
		ui.Say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	on := "your default target"
	if req.target != "" {
		on = "target " + req.target
	}
	line, got := ui.Prompt("Input 'y' to run it on " + on + ", or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			ui.Say("DarkGray", "Quit.")
			return 0
		}
	case "q":
		ui.Say("DarkGray", "Quit.")
		return 0
	default:
		ui.Say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	fmt.Println()
	if !dbt.RunDbt(req.args()...) {
		fmt.Println()
		ui.Say("Red", "dbt run-operation reported errors (see above).")
		fmt.Println("If an argument was the wrong type (e.g. text where a number or list was expected), run it again;")
		fmt.Println("the exact --args sent is shown above.")
		return 1
	}
	fmt.Println()
	ui.Say("Green", "Operation complete.")
	return 0
}
