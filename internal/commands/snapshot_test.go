package commands

import (
	"reflect"
	"testing"
)

func TestSqlSnapshots(t *testing.T) {
	content := "{% snapshot orders_snapshot %}\n{{ config(unique_key='id', strategy='check') }}\nselect * from {{ ref('stg_orders') }}\n{% endsnapshot %}\n" +
		"{%- snapshot raw_customers_snapshot -%}\nselect * from {{ source(\"crm\", 'customers') }}\n{% endsnapshot %}\n"
	got := sqlSnapshots(content, "snapshots/s.sql")
	want := []snapshotDef{
		{"orders_snapshot", "stg_orders", "snapshots/s.sql"},
		{"raw_customers_snapshot", "crm.customers", "snapshots/s.sql"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sqlSnapshots = %+v, want %+v", got, want)
	}
}

func TestYamlSnapshots(t *testing.T) {
	// a properties file (no relation:) only documents .sql snapshots, so it defines nothing
	properties := "snapshots:\n\n  - name: orders_snapshot\n    description: Snapshot of orders\n    columns:\n    - name: ID\n"
	if got := yamlSnapshots(properties, "snapshots/snapshots.yml"); len(got) != 0 {
		t.Errorf("properties file: got %+v, want none", got)
	}
	defined := "version: 2\nsnapshots:\n  - name: orders_snapshot\n    relation: ref('stg_orders')\n    columns:\n      - name: relation\n  - name: \"raw_snapshot\"\n    relation: source('crm', 'customers')\nmodels:\n  - name: not_a_snapshot\n    relation: ref('x')\n"
	want := []snapshotDef{
		{"orders_snapshot", "stg_orders", "s.yml"},
		{"raw_snapshot", "crm.customers", "s.yml"},
	}
	if got := yamlSnapshots(defined, "s.yml"); !reflect.DeepEqual(got, want) {
		t.Errorf("yamlSnapshots = %+v, want %+v", got, want)
	}
}

func TestSnapshotRequestArgs(t *testing.T) {
	r := snapshotRequest{selectors: []string{"a", "b"}, target: "prod"}
	if got, want := r.args(), []string{"snapshot", "--select", "a b", "--target", "prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
	if got, want := r.listArgs(), []string{"ls", "--select", "a b", "--resource-type", "snapshot", "--target", "prod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listArgs = %q, want %q", got, want)
	}
}
