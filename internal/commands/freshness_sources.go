// freshness_sources.go - source freshness configuration parsed from project YAML.
package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ezdbt/internal/dbt"
)

// freshnessConfig is what a source or table's YAML says about freshness.
type freshnessConfig struct {
	loadedAt  bool // has a loaded_at_field
	threshold bool // has a warn_after or error_after
	off       bool // freshness: null
}

// sourceTable is one table of a source, with its own freshness config (on top of the source's).
type sourceTable struct {
	name string
	freshnessConfig
}

// sourceDef is a source found in the project's YAML.
type sourceDef struct {
	name, path string
	freshnessConfig
	tables []sourceTable
}

// tableFreshness is what applies to a table: its own config, falling back to its source's.
func (s sourceDef) tableFreshness(t sourceTable) freshnessConfig {
	return freshnessConfig{
		loadedAt:  t.loadedAt || s.loadedAt,
		threshold: t.threshold || s.threshold,
		off:       t.off,
	}
}

// describeFreshness summarises freshness config for a set of tables, e.g. "warn/error set" or
// "loaded_at_field only". A threshold is enough: without a loaded_at_field, dbt uses the
// warehouse's last-modified time where the adapter supports it.
func describeFreshness(configs []freshnessConfig) string {
	withThreshold, withLoadedAt := 0, 0
	for _, config := range configs {
		switch {
		case config.off:
		case config.threshold:
			withThreshold++
		case config.loadedAt:
			withLoadedAt++
		}
	}
	switch {
	case len(configs) == 0:
		return ""
	case withThreshold == len(configs):
		return "warn/error set"
	case withThreshold > 0:
		return fmt.Sprintf("warn/error on %d of %d", withThreshold, len(configs))
	case withLoadedAt > 0:
		return "loaded_at_field only"
	}
	return "not configured"
}

// yamlSources finds the sources and tables under a top-level sources: key in YAML content.
func yamlSources(content, path string) []sourceDef {
	var defs []sourceDef
	in, inTables := false, false
	srcIndent, tblIndent := -1, -1
	var src *sourceDef
	var tbl *sourceTable
	flush := func() {
		if src != nil {
			defs = append(defs, *src)
		}
		src, tbl = nil, nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			flush()
			in, inTables, srcIndent = strings.HasPrefix(trimmed, "sources:"), false, -1
			continue
		}
		if !in {
			continue
		}
		name, isItem := strings.CutPrefix(trimmed, "- name:")
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		switch {
		case isItem && (srcIndent == -1 || indent == srcIndent):
			flush()
			src, srcIndent, inTables, tblIndent = &sourceDef{name: name, path: path}, indent, false, -1
			continue
		case src == nil:
			continue
		case indent == srcIndent+2 && !strings.HasPrefix(trimmed, "-"):
			inTables, tbl = strings.HasPrefix(trimmed, "tables:"), nil
			if inTables {
				continue
			}
		case inTables && isItem && (tblIndent == -1 || indent == tblIndent):
			tblIndent = indent
			src.tables = append(src.tables, sourceTable{name: name})
			tbl = &src.tables[len(src.tables)-1]
			continue
		}
		config := &src.freshnessConfig
		if inTables && tbl != nil && indent > tblIndent {
			config = &tbl.freshnessConfig
		}
		switch {
		case strings.HasPrefix(trimmed, "loaded_at_field:"), strings.HasPrefix(trimmed, "loaded_at_query:"):
			config.loadedAt = true
		case strings.HasPrefix(trimmed, "warn_after:"), strings.HasPrefix(trimmed, "error_after:"):
			config.threshold = true
		case strings.HasPrefix(trimmed, "freshness:"):
			if value := strings.TrimSpace(strings.TrimPrefix(trimmed, "freshness:")); value == "null" || value == "~" || value == "none" {
				config.off = true
			}
		}
	}
	flush()
	return defs
}

// findSources finds every source declared in YAML under the project's model paths, sorted by name.
func findSources(projectDir string) ([]sourceDef, error) {
	paths := []string{"models"}
	if data, err := os.ReadFile(filepath.Join(projectDir, "dbt_project.yml")); err == nil {
		paths = dbt.ModelPaths(string(data))
	}
	var defs []sourceDef
	for _, modelPath := range paths {
		err := filepath.WalkDir(filepath.Join(projectDir, modelPath), func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if ext := strings.ToLower(filepath.Ext(path)); ext != ".yml" && ext != ".yaml" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(projectDir, path)
			defs = append(defs, yamlSources(string(data), filepath.ToSlash(rel))...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(defs, func(i, j int) bool {
		return strings.ToLower(defs[i].name) < strings.ToLower(defs[j].name)
	})
	return defs, nil
}
