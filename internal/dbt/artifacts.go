package dbt

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

// RunResult is one node result from run_results.json.
type RunResult struct {
	UniqueID string `json:"unique_id"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// RunResults is the shared portion of dbt's run_results.json artifact.
type RunResults struct {
	Metadata struct {
		GeneratedAt string `json:"generated_at"`
	} `json:"metadata"`
	Args struct {
		Which             string `json:"which"`
		InvocationCommand string `json:"invocation_command"`
	} `json:"args"`
	Results []RunResult `json:"results"`
}

// ReadRunResults reads run_results.json when it exists, is valid, and is not older than since.
func ReadRunResults(path string, since time.Time) (RunResults, bool) {
	var results RunResults
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(since) {
		return results, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &results) != nil {
		return results, false
	}
	return results, true
}

// Command returns the invocation command recorded by dbt.
func (r RunResults) Command() string {
	if r.Args.InvocationCommand != "" {
		return r.Args.InvocationCommand
	}
	return "dbt " + r.Args.Which
}

// FreshnessResult is one source table or model result in freshness.json or sources.json.
type FreshnessResult struct {
	UniqueID     string  `json:"unique_id"`
	ResourceType string  `json:"resource_type"`
	Status       string  `json:"status"`
	AgeSecs      float64 `json:"max_loaded_at_time_ago_in_s"`
	Error        string  `json:"error"`
	Message      string  `json:"message"`
}

// ReadFreshnessResults reads a current freshness artifact and normalizes its result fields.
func ReadFreshnessResults(path string, since time.Time) []FreshnessResult {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Before(since) {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var document struct {
		Results []FreshnessResult `json:"results"`
	}
	if json.Unmarshal(data, &document) != nil {
		return nil
	}
	for i, result := range document.Results {
		document.Results[i].Status = strings.ToLower(result.Status)
		if result.ResourceType == "" {
			document.Results[i].ResourceType, _, _ = strings.Cut(result.UniqueID, ".")
		}
	}
	return document.Results
}

// NodeName splits a dbt unique ID into its resource type and readable resource name.
func NodeName(uniqueID string) (kind, name string) {
	parts := strings.Split(uniqueID, ".")
	switch {
	case len(parts) < 3:
		return "", uniqueID
	case parts[0] == "source" || parts[0] == "unit_test":
		return parts[0], strings.Join(parts[2:], ".")
	}
	return parts[0], parts[2]
}

// ResultName removes the resource type and package from a dbt unique ID.
func ResultName(uniqueID string) string {
	if parts := strings.Split(uniqueID, "."); len(parts) >= 3 {
		return strings.Join(parts[2:], ".")
	}
	return uniqueID
}
