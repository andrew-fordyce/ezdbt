package dbt 

import (
	"strconv"
	"fmt"
	"strings"
)

// ---------- lineage (-u / -d) ----------

// depth is a lineage flag (-u / -d). On its own it means "all generations"; -u=N limits it to N.
type Depth struct {
	set bool
	n   int // 0 = unlimited
}

func (d *Depth) IsBoolFlag() bool { return true }

func (d *Depth) String() string {
	switch {
	case d == nil || !d.set:
		return ""
	case d.n == 0:
		return "all"
	}
	return strconv.Itoa(d.n)
}

func (d *Depth) Set(s string) error {
	switch s {
	case "true":
		*d = Depth{set: true}
	case "false":
		*d = Depth{}
	default:
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return fmt.Errorf("expected a positive number of generations, got %q", s)
		}
		*d = Depth{set: true, n: n}
	}
	return nil
}


// graphOperator is dbt's "+" (all generations) or "N+" / "+N" (N generations).
func (d Depth) graphOperator(upstream bool) string {
	switch {
	case !d.set:
		return ""
	case d.n == 0:
		return "+"
	case upstream:
		return strconv.Itoa(d.n) + "+"
	}
	return "+" + strconv.Itoa(d.n)
}

// WithLineage applies -u / -d to each selector and joins them into one --select value,
// e.g. ["a", "b"] with -d becomes "a+ b+". A selector that already has a graph operator on a side
// (picked as +1 or 1+) keeps it, and @ already covers both sides, so -u / -d never double up.
func WithLineage(selectors []string, up, down Depth) string {
	sel := make([]string, len(selectors))
	for i, s := range selectors {
		at := strings.HasPrefix(s, "@")
		if !at && !strings.HasPrefix(s, "+") {
			s = up.graphOperator(true) + s
		}
		if !at && !strings.HasSuffix(s, "+") {
			s += down.graphOperator(false)
		}
		sel[i] = s
	}
	return strings.Join(sel, " ")
}
