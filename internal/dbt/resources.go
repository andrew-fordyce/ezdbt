package dbt

import (
	"encoding/json"
	"strings"
)

// ResourceTypes turns text such as "models, test" into dbt's singular resource type names.
func ResourceTypes(s string) []string {
	plural := map[string]string{
		"models": "model", "tests": "test", "seeds": "seed", "snapshots": "snapshot",
		"sources": "source", "exposures": "exposure", "metrics": "metric", "analyses": "analysis",
		"unit_tests": "unit_test", "semantic_models": "semantic_model", "saved_queries": "saved_query",
	}
	var types []string
	for _, resourceType := range strings.Split(s, ",") {
		resourceType = strings.ToLower(strings.TrimSpace(resourceType))
		if singular, ok := plural[resourceType]; ok {
			resourceType = singular
		}
		if resourceType != "" {
			types = append(types, resourceType)
		}
	}
	return types
}

// ListNode is one resource returned by dbt ls --output json.
type ListNode struct {
	Type string `json:"resource_type"`
	Name string `json:"name"`
	Path string `json:"original_file_path"`
}

// ParseListOutput extracts resources from dbt ls JSON lines and returns all other output separately.
func ParseListOutput(out string) (nodes []ListNode, other []string) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if text, ok := ListJSON(line); ok {
			var node ListNode
			if json.Unmarshal([]byte(text), &node) == nil && node.Type != "" && node.Name != "" {
				nodes = append(nodes, node)
				continue
			}
		}
		other = append(other, line)
	}
	return nodes, other
}

// ListJSON returns the JSON object from a dbt ls output line, unwrapping JSON log events.
func ListJSON(line string) (string, bool) {
	i := strings.Index(line, "{")
	if i < 0 {
		return "", false
	}
	text := line[i:]
	var event struct {
		Data struct {
			Msg string `json:"msg"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(text), &event) == nil && strings.HasPrefix(event.Data.Msg, "{") {
		text = event.Data.Msg
	}
	return text, true
}

var resourceTypeOrder = []string{"model", "seed", "snapshot", "test", "unit_test", "source", "exposure", "analysis"}

// ResourceTypeRank orders resources by when they are built, checked, fed, or consumed.
func ResourceTypeRank(resourceType string) int {
	for i, ordered := range resourceTypeOrder {
		if ordered == resourceType {
			return i
		}
	}
	return len(resourceTypeOrder)
}

// ResourceTypePlural returns the plural resource name for a count.
func ResourceTypePlural(resourceType string, count int) string {
	switch {
	case count == 1:
		return resourceType
	case strings.HasSuffix(resourceType, "is"):
		return strings.TrimSuffix(resourceType, "is") + "es"
	case strings.HasSuffix(resourceType, "y"):
		return strings.TrimSuffix(resourceType, "y") + "ies"
	}
	return resourceType + "s"
}
