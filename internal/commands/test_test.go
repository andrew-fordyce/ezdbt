package commands

import (
	"reflect"
	"testing"
)

func TestTestRequestArgs(t *testing.T) {
	r := testRequest{selectors: []string{"a"}, failFast: true}
	if got, want := r.args(), []string{"test", "--select", "a", "--fail-fast"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "a", "--resource-type", "test"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listArgs = %q, want %q", got, want)
	}
}
