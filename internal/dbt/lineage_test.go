package dbt

import "testing"

func TestWithLineage(t *testing.T) {
	var up, down Depth
	if err := up.Set("true"); err != nil {
		t.Fatal(err)
	}
	if err := down.Set("2"); err != nil {
		t.Fatal(err)
	}
	if got, want := WithLineage([]string{"a", "path:models/staging"}, up, down), "+a+2 +path:models/staging+2"; got != want {
		t.Errorf("WithLineage = %q, want %q", got, want)
	}
	if err := up.Set("0"); err == nil {
		t.Error("Depth.Set(\"0\") should fail")
	}
}
