package commands

import (
	"slices"
	"testing"
)

const testProfiles = `config:
  send_anonymous_usage_stats: false

other:
  target: x
  outputs:
    x:
      type: duckdb

snowflake:
  target: "{{ env_var('EZDBT_TEST_TARGET', 'dev') }}"
  outputs:
    dev:
      type: snowflake
      account: "{{ env_var('EZDBT_TEST_ACCOUNT') }}"
      user: "{{ env_var('EZDBT_TEST_UNSET') }}" # who
      schema: "{{ env_var('EZDBT_TEST_SCHEMA', 'dbt_me') }}"
      threads: 20
      query_tag:
        team: data
    prod:
      type: snowflake
      account: acme.eu-west-1
      password: "{{ env_var('EZDBT_TEST_ACCOUNT') }}"
`

func TestReadProfile(t *testing.T) {
	t.Setenv("EZDBT_TEST_ACCOUNT", "acme")

	p, _, found := readProfile(testProfiles, "snowflake")
	if !found || len(p.targets) != 2 || p.targets[0].name != "dev" || p.targets[1].name != "prod" {
		t.Fatalf("readProfile = %+v, found %v; want targets dev and prod", p, found)
	}
	if got := renderEnv(p.defaultTarget); got != "dev" {
		t.Errorf("default target = %q, want the env_var default dev", got)
	}
	dev := p.targets[0]
	if got := dev.field("account"); got != "acme" {
		t.Errorf("account = %q, want the env value acme", got)
	}
	if got := dev.field("user"); got != "<EZDBT_TEST_UNSET unset>" {
		t.Errorf("user = %q, want it marked unset (and the comment dropped)", got)
	}
	if got := dev.field("schema"); got != "dbt_me" {
		t.Errorf("schema = %q, want the env_var default", got)
	}
	// a variable with a default never stops dbt, so only the one with neither counts as unset
	if got := dev.unset(); !slices.Equal(got, []string{"EZDBT_TEST_UNSET"}) {
		t.Errorf("unset = %q, want [EZDBT_TEST_UNSET]", got)
	}
	if got := p.targets[1].field("account"); got != "acme.eu-west-1" {
		t.Errorf("prod account = %q", got)
	}

	if _, names, found := readProfile(testProfiles, "missing"); found || !slices.Equal(names, []string{"other", "snowflake"}) {
		t.Errorf("missing profile: found %v, names %q; want not found and [other snowflake]", found, names)
	}
}
