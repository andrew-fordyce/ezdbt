// freshness_models.go - model freshness configuration parsed from dbt ls output.
package commands

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"ezdbt/internal/dbt"
)

// freshnessRule is a warn_after or error_after rule.
type freshnessRule struct {
	Count  *float64 `json:"count"`
	Period string   `json:"period"`
}

func (r *freshnessRule) set() bool {
	return r != nil && r.Count != nil && *r.Count > 0 && r.Period != ""
}

// short renders the rule as "12h", "30m" or "2d".
func (r *freshnessRule) short() string {
	return strconv.FormatFloat(*r.Count, 'f', -1, 64) + strings.ToLower(r.Period[:1])
}

// freshnessModel is a model with a freshness threshold reported by dbt ls.
type freshnessModel struct {
	name, path, rules string
}

// parseFreshnessModels picks models with freshness thresholds out of dbt ls JSON output.
func parseFreshnessModels(out string) (models []freshnessModel, listed, configs int, other []string) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var node struct {
			Type   string `json:"resource_type"`
			Name   string `json:"name"`
			Path   string `json:"original_file_path"`
			Config *struct {
				Freshness *struct {
					Warn  *freshnessRule `json:"warn_after"`
					Error *freshnessRule `json:"error_after"`
				} `json:"freshness"`
			} `json:"config"`
		}
		text, ok := dbt.ListJSON(line)
		if !ok || json.Unmarshal([]byte(text), &node) != nil || node.Type != "model" || node.Name == "" {
			other = append(other, line)
			continue
		}
		listed++
		if node.Config == nil {
			continue
		}
		configs++
		if freshness := node.Config.Freshness; freshness != nil && (freshness.Warn.set() || freshness.Error.set()) {
			var rules []string
			if freshness.Warn.set() {
				rules = append(rules, "warn "+freshness.Warn.short())
			}
			if freshness.Error.set() {
				rules = append(rules, "error "+freshness.Error.short())
			}
			models = append(models, freshnessModel{node.Name, node.Path, strings.Join(rules, ", ")})
		}
	}
	sort.Slice(models, func(i, j int) bool {
		return strings.ToLower(models[i].name) < strings.ToLower(models[j].name)
	})
	return models, listed, configs, other
}
