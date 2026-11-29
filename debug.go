// debug.go - `ezdbt debug`: choose a target from your dbt profile and check it with dbt debug: that
// dbt can find and read profiles.yml and dbt_project.yml, that git is installed, and that it can
// connect to the warehouse. Before running it shows each target's connection settings (with the
// env_var() values filled in) and warns about any environment variables that aren't set.
//
//	ezdbt debug                     pick a target from the project's profile ('a' checks them all)
//	ezdbt debug prod                check that target straight away
//	ezdbt debug --connection        only test the warehouse connection, skipping the other checks
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// debugRequest is one `dbt debug`.
type debugRequest struct {
	target     string // "" = the profile's default target
	connection bool
}

// args is the dbt debug command line.
func (r debugRequest) args() []string {
	args := []string{"debug"}
	if r.target != "" {
		args = append(args, "--target", r.target)
	}
	if r.connection {
		args = append(args, "--connection")
	}
	return args
}

// envRef is one env_var('NAME') or env_var('NAME', 'default') in profiles.yml.
type envRef struct {
	name       string
	hasDefault bool
}

// missing reports whether dbt would fail on this reference: no default and the variable isn't set.
func (e envRef) missing() bool {
	_, set := os.LookupEnv(e.name)
	return !e.hasDefault && !set
}

// dbtTarget is one entry under a profile's outputs:, e.g. dev or prod.
type dbtTarget struct {
	name   string
	fields map[string]string // its settings as written (quotes removed), e.g. "type": "snowflake"
	env    []envRef          // the environment variables its settings use, in order, without repeats
}

// unset lists the environment variables the target needs that aren't set.
func (t dbtTarget) unset() []string {
	var names []string
	for _, e := range t.env {
		if e.missing() {
			names = append(names, e.name)
		}
	}
	return names
}

// field is the first of keys the target sets, with its env_var() calls filled in.
func (t dbtTarget) field(keys ...string) string {
	for _, k := range keys {
		if v, ok := t.fields[k]; ok {
			return renderEnv(v)
		}
	}
	return ""
}

// dbtProfile is the profile a project uses: its targets and which one is the default.
type dbtProfile struct {
	name          string
	defaultTarget string // as written, possibly an env_var() call; see renderEnv
	targets       []dbtTarget
}

var (
	envVarCall = regexp.MustCompile(`env_var\(\s*['"]([^'"]+)['"]\s*(,)?`)
	envVarExpr = regexp.MustCompile(`\{\{\s*env_var\(\s*['"]([^'"]+)['"]\s*(?:,\s*['"]([^'"]*)['"]\s*)?\)\s*\}\}`)
)

// envRefs finds the env_var() calls in a profiles.yml value.
func envRefs(v string) []envRef {
	var refs []envRef
	for _, m := range envVarCall.FindAllStringSubmatch(v, -1) {
		refs = append(refs, envRef{name: m[1], hasDefault: m[2] != ""})
	}
	return refs
}

// renderEnv fills in the {{ env_var(...) }} expressions in a value the way dbt would, showing
// "<NAME unset>" for a variable that isn't set and has no default.
func renderEnv(v string) string {
	return envVarExpr.ReplaceAllStringFunc(v, func(expr string) string {
		m := envVarExpr.FindStringSubmatch(expr)
		if val, set := os.LookupEnv(m[1]); set {
			return val
		}
		if strings.Contains(expr, ",") {
			return m[2]
		}
		return "<" + m[1] + " unset>"
	})
}

// profileName reads profile: from dbt_project.yml content.
func profileName(projectYml string) string {
	for _, line := range strings.Split(strings.ReplaceAll(projectYml, "\r\n", "\n"), "\n") {
		if rest, ok := strings.CutPrefix(line, "profile:"); ok {
			if i := strings.Index(rest, " #"); i >= 0 {
				rest = rest[:i]
			}
			return strings.Trim(strings.TrimSpace(rest), `"'`)
		}
	}
	return ""
}

// readProfile finds the named profile in profiles.yml content. found is false if it isn't there,
// in which case names lists the profiles that are.
func readProfile(yml, name string) (p dbtProfile, names []string, found bool) {
	p.name = name
	in, inOutputs := false, false
	childIndent, outIndent := -1, -1
	var cur *dbtTarget
	for _, raw := range strings.Split(strings.ReplaceAll(yml, "\r\n", "\n"), "\n") {
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		key, val, isKey := strings.Cut(text, ":")
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		val = strings.TrimSpace(val)
		if len(val) > 0 && (val[0] == '"' || val[0] == '\'') {
			if j := strings.IndexByte(val[1:], val[0]); j >= 0 {
				val = val[1 : j+1]
			}
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}

		if indent == 0 {
			if in {
				break
			}
			if isKey && key != "config" {
				names = append(names, key)
			}
			in = isKey && key == name
			continue
		}
		if !in {
			continue
		}
		if childIndent < 0 {
			childIndent = indent
		}
		if indent <= childIndent {
			if isKey && key == "target" {
				p.defaultTarget = val
			}
			inOutputs = isKey && key == "outputs"
			continue
		}
		if !inOutputs {
			continue
		}
		if outIndent < 0 {
			outIndent = indent
		}
		if indent == outIndent && isKey {
			p.targets = append(p.targets, dbtTarget{name: key, fields: map[string]string{}})
			cur = &p.targets[len(p.targets)-1]
			continue
		}
		if cur == nil {
			continue
		}
		for _, ref := range envRefs(text) {
			seen := false
			for _, e := range cur.env {
				seen = seen || e.name == ref.name
			}
			if !seen {
				cur.env = append(cur.env, ref)
			}
		}
		if _, dup := cur.fields[key]; isKey && !dup && val != "" {
			cur.fields[key] = val
		}
	}
	return p, names, in
}

// runDebug is `ezdbt debug [target | text-filter] [--connection]`. Returns the exit code.
func runDebug(args []string) int {
	fs, o := flagsFor("debug", "[target | text-filter]")
	connection := fs.Bool("connection", false, "only test the warehouse connection, skipping the other checks")
	pos, code, ok := parseFlagsInterspersed(fs, args, 1)
	if !ok {
		return code
	}
	preflight()
	showTip(*o, "dbt debug checks your setup: that dbt can find and read profiles.yml and dbt_project.yml,\n"+
		"that git is installed, and that it can connect to the warehouse with the target you pick.\n"+
		"--connection checks only the connection.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project or set DBT_PROJECT_DIR, then try again.")
	}
	dbtWorkDir = projectDir
	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))
	cwd, _ := os.Getwd()
	inProjectRoot := samePath(cwd, projectDir)

	// read the targets to pick from; if that isn't possible, dbt debug itself is the best way to see why
	var profile dbtProfile
	var problem, profilesPath string
	projectYml, _ := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml"))
	if name := profileName(string(projectYml)); name == "" {
		problem = "dbt_project.yml doesn't say which profile to use (profile:)."
	} else if dir, source, err := dbtProfilesDir(projectDir); err != nil {
		problem = "Can't find the profiles.yml dbt will use: " + err.Error() + "."
	} else if data, err := os.ReadFile(filepath.Join(dir, "profiles.yml")); err != nil {
		problem = "Can't read profiles.yml: " + err.Error() + "."
	} else {
		profilesPath = filepath.Join(dir, "profiles.yml")
		say("DarkGray", fmt.Sprintf("Using profiles: %s (%s)", profilesPath, source))
		var names []string
		var found bool
		if profile, names, found = readProfile(string(data), name); !found {
			problem = fmt.Sprintf("profiles.yml has no '%s' profile, which dbt_project.yml asks for.", name)
			if len(names) > 0 {
				problem += " It has: " + strings.Join(names, ", ") + "."
			}
		} else if len(profile.targets) == 0 {
			problem = fmt.Sprintf("The '%s' profile in profiles.yml has no outputs (targets).", name)
		}
	}
	if problem != "" {
		say("Yellow", problem)
		fmt.Println("dbt debug will explain what it finds.")
		req := debugRequest{connection: *connection}
		if len(pos) == 1 {
			req.target = pos[0]
		}
		return confirmDebug([]debugRequest{req}, nil, "", projectDir, inProjectRoot)
	}

	defaultName := renderEnv(profile.defaultTarget)
	targets := profile.targets
	var chosen []dbtTarget
	if len(pos) == 1 {
		for _, t := range targets {
			if strings.EqualFold(t.name, pos[0]) {
				chosen = []dbtTarget{t}
			}
		}
		if chosen == nil {
			var kept []dbtTarget
			for _, t := range targets {
				if strings.Contains(strings.ToLower(t.name+" "+t.field("type")), strings.ToLower(pos[0])) {
					kept = append(kept, t)
				}
			}
			if targets = kept; len(targets) == 0 {
				fail(fmt.Sprintf("Error: no target in the '%s' profile matches '%s'. Aborting.", profile.name, pos[0]),
					"Run without a filter to see every target.")
			}
		}
	}

	rows := make([][]cell, len(targets))
	for i, t := range targets {
		name := cell{text: t.name}
		if t.name == defaultName {
			name = cell{text: t.name + " (default)", color: "Green"}
		}
		env := cell{text: "-"}
		if unset := t.unset(); len(unset) > 0 {
			env = cell{text: fmt.Sprintf("%d of %d unset", len(unset), len(t.env)), color: "Red"}
		} else if len(t.env) > 0 {
			env = cell{text: fmt.Sprintf("all %d set", len(t.env)), color: "Green"}
		}
		rows[i] = []cell{name, {text: t.field("type")}, {text: truncate(t.field("account", "host", "server", "project", "path"), 40)},
			{text: t.field("database", "dbname", "catalog")}, {text: t.field("schema", "dataset")},
			{text: t.field("user", "username")}, {text: t.field("role")}, env}
	}
	headers := []string{"Target", "Type", "Account / host", "Database", "Schema", "User", "Role", "Env vars"}

	if chosen == nil && len(targets) == 1 {
		table("Target in profile '"+profile.name+"'", headers, rows, false)
		chosen = targets
	}
	if chosen == nil {
		table("Targets in profile '"+profile.name+"'", headers, rows, true)
		fmt.Println()
		say("DarkGray", "Separate IDs with spaces, hyphenate for ranges, prefix ^ to exclude, 'a' for all, or 'q' to quit.")
		fmt.Println()
		line, got := prompt("Select targets to check by ID")
		if !got || strings.EqualFold(strings.TrimSpace(line), "q") {
			say("DarkGray", "Quit.")
			return 0
		}
		ids, reason := resolveSelection(expandAllSelection(line, len(targets)), len(targets))
		if reason != "" {
			say("Red", "Error: "+reason)
			return 1
		}
		if len(ids) == 0 {
			say("DarkGray", "Nothing selected.")
			return 0
		}
		for _, id := range ids {
			chosen = append(chosen, targets[id-1])
		}
	}

	reqs := make([]debugRequest, len(chosen))
	for i, t := range chosen {
		reqs[i] = debugRequest{target: t.name, connection: *connection}
		if unset := t.unset(); len(unset) > 0 {
			fmt.Println()
			say("Yellow", fmt.Sprintf("Target '%s' uses environment variables that aren't set, so dbt will fail to read it:", t.name))
			say("Yellow", "  "+strings.Join(unset, ", "))
		}
	}
	return confirmDebug(reqs, chosen, profilesPath, projectDir, inProjectRoot)
}

// confirmDebug shows the dbt debug commands, asks, runs each, and sums up. chosen holds the
// target each request checks (nil when the profile couldn't be read).
func confirmDebug(reqs []debugRequest, chosen []dbtTarget, profilesPath, projectDir string, inProjectRoot bool) int {
	fmt.Println()
	say("DarkGray", "Command to execute:")
	for _, r := range reqs {
		say("DarkGray", displayCommand(r.args()))
	}
	if !inProjectRoot {
		say("DarkGray", "(from "+projectDir+")")
	}
	fmt.Println()

	line, got := prompt("Input 'y' to check, or 'q' to quit")
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y":
		if !got {
			say("DarkGray", "Quit.")
			return 0
		}
	case "q":
		say("DarkGray", "Quit.")
		return 0
	default:
		say("Red", "Error: Invalid input. Aborting.")
		return 1
	}

	passed := make([]bool, len(reqs))
	for i, r := range reqs {
		fmt.Println()
		if len(reqs) > 1 {
			say("Cyan", "Checking target "+r.target)
		}
		passed[i] = runDbt(r.args()...)
	}

	fmt.Println()
	if len(reqs) > 1 {
		rows := make([][]cell, len(reqs))
		for i, r := range reqs {
			result := cell{text: "OK", color: "Green"}
			if !passed[i] {
				result = cell{text: "failed", color: "Red"}
			}
			rows[i] = []cell{{text: r.target}, result}
		}
		table("Results", []string{"Target", "Result"}, rows, false)
		fmt.Println()
	}

	failed := 0
	for i, r := range reqs {
		if passed[i] {
			continue
		}
		failed++
		if i < len(chosen) {
			if unset := chosen[i].unset(); len(unset) > 0 {
				say("Yellow", fmt.Sprintf("Set %s, then check '%s' again.", strings.Join(unset, ", "), r.target))
			}
		}
	}
	if failed == 0 {
		say("Green", "All checks passed.")
		return 0
	}
	say("Red", "Some checks failed (see above).")
	if profilesPath != "" {
		fmt.Println("The connection settings are in " + profilesPath + ".")
	}
	return 1
}
