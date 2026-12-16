package dbt

import "testing"

func TestStateFlag(t *testing.T) {
	var flag StateFlag
	if err := flag.Set("true"); err != nil || !flag.Enabled || flag.Dir != "" {
		t.Errorf("--state: got %+v, %v", flag, err)
	}
	if err := flag.Set("target/baseline"); err != nil || !flag.Enabled || flag.Dir != "target/baseline" {
		t.Errorf("--state=target/baseline: got %+v, %v", flag, err)
	}
	if err := flag.Set(""); err == nil {
		t.Error("--state=: want an error")
	}
}
