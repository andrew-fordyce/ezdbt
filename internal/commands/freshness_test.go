package commands

import (
	"reflect"
	"testing"
)

func TestFreshnessRequestArgs(t *testing.T) {
	r := freshnessRequest{selectors: []string{"source:star", "source:raw.events"}, target: "prod"}
	want := []string{"source", "freshness", "--select", "source:star source:raw.events", "--target", "prod"}
	if got := r.args(); !reflect.DeepEqual(got, want) {
		t.Errorf("v1 args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "source:star source:raw.events", "--resource-type", "source", "--target", "prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v1 listArgs = %q, want %q", got, want)
	}

	r = freshnessRequest{selectors: []string{"source:star", "stg_orders"}, v2: true}
	if got, want := r.args(), []string{"freshness", "--select", "source:star stg_orders"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v2 args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "source:star stg_orders", "--resource-type", "source", "--resource-type", "model"}; !reflect.DeepEqual(got, want) {
		t.Errorf("v2 listArgs = %q, want %q", got, want)
	}
}
