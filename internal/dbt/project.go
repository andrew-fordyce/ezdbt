package dbt

import (
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"
)

// ProjectSearchDepth is how many folder levels below the current directory (and the Git repo root)
// ProjectDir looks for a dbt project.
const ProjectSearchDepth = 5

// skipProjectSearch are folders that never hold your dbt project, so the downward search doesn't
// enter them. Hidden folders (.git, .venv, ...) are skipped too.
var skipProjectSearch = map[string]bool{"dbt_packages": true, "dbt_modules": true, "target": true, "logs": true, "node_modules": true}

// ProjectSearch is what ProjectDir found: one project in Dir, or several at the same depth in
// Candidates for the person to choose from. Both are empty when there's no project to be found.
type ProjectSearch struct {
	Dir           string
	Source        string   // how it was found, e.g. "current directory or parent"
	Candidates    []string // sorted
	Base          string   // the folder Candidates were found below
	Roots         []string // the folders searched below
	Searched      int      // folders checked by the downward search
	HitDepthLimit bool     // folders deeper than ProjectSearchDepth went unsearched
}

// ProjectDir finds the dbt project (the folder holding dbt_project.yml), in this order:
//  1. DBT_PROJECT_DIR, which must hold one
//  2. the current directory, then each parent folder (dbt's own default), passing over the
//     projects of installed packages (dbt_packages, dbt_modules)
//  3. up to ProjectSearchDepth folder levels below the current directory, stopping at the
//     shallowest level with a project
//  4. the same search below the Git repo root, if this is in one (git is optional)
func ProjectDir() (ProjectSearch, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return ProjectSearch{}, err
	}
	if explicit := os.Getenv("DBT_PROJECT_DIR"); explicit != "" {
		if IsValidProjectDir(explicit) {
			return ProjectSearch{Dir: explicit, Source: "DBT_PROJECT_DIR environment variable"}, nil
		}
		return ProjectSearch{}, fmt.Errorf("DBT_PROJECT_DIR points to %q but it doesn't contain dbt_project.yml", explicit)
	}

	for dir := cwd; ; {
		if IsValidProjectDir(dir) && !inPackages(dir) {
			return ProjectSearch{Dir: dir, Source: "current directory or parent"}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	var s ProjectSearch
	searches := []struct{ root, label, skip string }{{cwd, "the current directory", ""}}
	if root, err := gitRepoRoot(); err == nil && root != "" && !SamePath(root, cwd) {
		// cwd's own folders were just searched, so don't go through them again
		searches = append(searches, struct{ root, label, skip string }{filepath.FromSlash(root), "the Git repo root", cwd})
	}
	for _, search := range searches {
		found, searched, deeper := projectsBelow(search.root, ProjectSearchDepth, search.skip)
		s.Roots = append(s.Roots, search.root)
		s.Searched += searched
		s.HitDepthLimit = s.HitDepthLimit || deeper
		if len(found) == 1 {
			s.Dir, s.Source = found[0], "found below "+search.label
			return s, nil
		}
		if len(found) > 1 {
			s.Candidates, s.Base, s.Source = found, search.root, "picked from those below "+search.label
			return s, nil
		}
	}
	return s, nil
}

// projectsBelow searches breadth first below root, up to maxDepth folder levels, for folders
// holding dbt_project.yml. The first level with a match is the shallowest, so nothing deeper is
// searched. Symlinks and junctions are never entered (they can loop back), nor is skip. deeper
// reports that nothing was found but there were folders past maxDepth.
func projectsBelow(root string, maxDepth int, skip string) (found []string, searched int, deeper bool) {
	level := []string{root}
	for depth := 0; depth <= maxDepth && len(level) > 0 && len(found) == 0; depth++ {
		var next []string
		for _, dir := range level {
			searched++
			if IsValidProjectDir(dir) {
				found = append(found, dir)
				continue
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue // unreadable folders are passed over rather than ending the search
			}
			for _, e := range entries {
				name, child := e.Name(), filepath.Join(dir, e.Name())
				if !e.IsDir() || strings.HasPrefix(name, ".") || skipProjectSearch[strings.ToLower(name)] ||
					(skip != "" && SamePath(child, skip)) {
					continue
				}
				next = append(next, child)
			}
		}
		level = next
	}
	sort.Strings(found)
	return found, searched, len(found) == 0 && len(level) > 0
}

// inPackages reports whether dir is inside an installed package's folder, whose dbt_project.yml
// is the package's, not yours.
func inPackages(dir string) bool {
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if p := strings.ToLower(part); p == "dbt_packages" || p == "dbt_modules" {
			return true
		}
	}
	return false
}

// IsValidProjectDir checks if a directory contains dbt_project.yml
func IsValidProjectDir(dir string) bool {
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

// ProfilesDir finds the directory containing the profiles.yml dbt will use, in dbt's own order:
// DBT_PROFILES_DIR, then the folder dbt runs in (ezdbt runs it from the project root), then ~/.dbt.
func ProfilesDir(projectDir string) (string, string, error) {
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

// File represents a dbt model or file
type File struct {
	Path      string
	Name      string
	Directory string
	Model     string
	Modified  string
	Root      string // the model path it was found under, e.g. "models" ("" when not from FindFiles)
}

// ModelPaths reads model-paths from dbt_project.yml content. Without the setting, dbt uses "models".
func ModelPaths(projectYml string) []string {
	return ProjectPaths(projectYml, "model-paths", "models")
}

// ProjectSetting reads a top-level setting such as profile: or name: from dbt_project.yml content,
// or "" if it isn't set.
func ProjectSetting(projectYml, key string) string {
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

// ProjectPaths reads a list setting such as model-paths from dbt_project.yml content, in either
// YAML list style (["a", "b"] or "- a" lines), falling back to def when it isn't set.
func ProjectPaths(projectYml, key, def string) []string {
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

// FindFiles finds the .sql and .py model files under the project's model paths.
func FindFiles(projectDir string) ([]File, error) {
	var paths []string
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = ModelPaths(string(data))
	} else {
		paths = []string{"models"}
	}

	var files []File
	for _, modelPath := range paths {
		root := pathpkg.Clean(filepath.ToSlash(modelPath))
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
			files = append(files, File{
				Path:      relPath,
				Name:      info.Name(),
				Directory: pathpkg.Dir(relPath),
				Model:     modelName,
				Modified:  info.ModTime().Format("2006-01-02 15:04:05"),
				Root:      root,
			})
			return nil
		}); err != nil {
			return nil, err
		}
	}

	return files, nil
}

// TargetDir is where dbt writes its artifacts: DBT_TARGET_PATH, else target-path in dbt_project.yml, else target.
func TargetDir(projectDir string) string {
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
