package commands

import (
	"ezdbt/internal/dbt"
	"reflect"
	"testing"
)

func TestRunRequestArgs(t *testing.T) {
	var down dbt.Depth
	if err := down.Set("true"); err != nil {
		t.Fatal(err)
	}
	r := runRequest{selectors: []string{"a"}, down: down, excludes: []string{"tag:slow", "tag:modified"}, target: "prod", fullRefresh: true}
	if got, want := r.args(), []string{"run", "--select", "a+", "--exclude", "tag:slow", "tag:modified", "--target", "prod", "--full-refresh"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "a+", "--exclude", "tag:slow", "tag:modified", "--resource-type", "model", "--target", "prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listArgs = %q, want %q", got, want)
	}

	s := runRequest{selectors: []string{"state:modified"}, down: down, state: "target"}
	if got, want := s.args(), []string{"run", "--select", "state:modified+", "--state", "target"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args with --state = %q, want %q", got, want)
	}
}
