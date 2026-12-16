package dbt

import "testing"

func TestStateSelectors(t *testing.T) {
	if got := StateSelectors(false); len(got) != 4 || got[0].Selector != "state:modified" {
		t.Errorf("StateSelectors(false) = %+v", got)
	}
	if got := StateSelectors(true); len(got) != 10 || got[4].Selector != "result:error" {
		t.Errorf("StateSelectors(true) = %+v", got)
	}
}
