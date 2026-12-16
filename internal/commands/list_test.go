package commands

import (
	"reflect"
	"testing"

	"ezdbt/internal/dbt"
)

func TestListRequestArgs(t *testing.T) {
	if got, want := (listRequest{}).args(), []string{"ls", "--output", "json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	var down dbt.Depth
	if err := down.Set("2"); err != nil {
		t.Fatal(err)
	}
	r := listRequest{selectors: []string{"a"}, down: down, types: dbt.ResourceTypes("Models, test"), target: "prod"}
	want := []string{"ls", "--select", "a+2", "--resource-type", "model", "--resource-type", "test", "--target", "prod", "--output", "json"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}
