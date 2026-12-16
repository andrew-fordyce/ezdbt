package dbt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BaselineDir is where a saved baseline lives for a given target folder.
func BaselineDir(target string) string {
	return filepath.Join(target, "baseline")
}

// StateFolder checks that dir has the manifest.json required by --state and reports whether it
// also has run_results.json. Paths inside the project are returned relative to where dbt runs.
func StateFolder(projectDir, dir string) (rel string, results bool, err error) {
	dir = filepath.Clean(dir)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		return "", false, fmt.Errorf("no manifest.json in %s", dir)
	}
	_, resultsErr := os.Stat(filepath.Join(dir, "run_results.json"))
	results = resultsErr == nil
	if rel, err := filepath.Rel(projectDir, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel, results, nil
	}
	return dir, results, nil
}

// MovingState reports whether state is the target folder that the next dbt command will rewrite.
func MovingState(projectDir, state string) bool {
	if state == "" {
		return false
	}
	if !filepath.IsAbs(state) {
		state = filepath.Join(projectDir, state)
	}
	return strings.EqualFold(filepath.Clean(state), filepath.Clean(TargetDir(projectDir)))
}

// SaveBaseline copies target's state artifacts into baseline, replacing any previous results.
func SaveBaseline(target, baseline string) error {
	if err := os.MkdirAll(baseline, 0o755); err != nil {
		return err
	}
	os.Remove(filepath.Join(baseline, "run_results.json"))
	for _, name := range []string{"manifest.json", "run_results.json"} {
		data, err := os.ReadFile(filepath.Join(target, name))
		if os.IsNotExist(err) && name == "run_results.json" {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(baseline, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
