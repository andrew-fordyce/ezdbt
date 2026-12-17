package dbt

import (
	"fmt"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"strings"
)

// ProjectDir attempts to find the dbt project root by searching for dbt_project.yml.
// It searches from the current working directory upward, and also checks the root of the git repo
// if one exists.
func ProjectDir() (string, string, error) {
	// Try current directory and parents
	current, err := os.Getwd()
	if err != nil {
		return "", "", err
	}

	// Check explicit DBT_PROJECT_DIR env var
	if explicit := os.Getenv("DBT_PROJECT_DIR"); explicit != "" {
		if IsValidProjectDir(explicit) {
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
