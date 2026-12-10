package ui

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var stdin = bufio.NewReader(os.Stdin)

// stdinIsTerminal is true when a person is typing (as opposed to input coming from a pipe or file).
var stdinIsTerminal = func() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}()

// Prompt shows text followed by ": " and reads one line. ok is false if input ended before
// anything was typed (Ctrl-D, or a closed pipe).
func Prompt(text string) (line string, ok bool) {
	fmt.Print(text + ": ")
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		fmt.Println()
		return "", false
	}
	line = strings.TrimRight(line, "\r\n")
	if !stdinIsTerminal {
		fmt.Println(line)
	}
	return line, true
}

var (
	rangeToken  = regexp.MustCompile(`^(\d+)[.\-]{1,2}(\d+)$`)
	numberToken = regexp.MustCompile(`^\d+$`)
)

const maxRangeSpan = 1_000_000
const maxListedIDs = 20

// ResolveSelection turns text like "1-3 5 ^2" into a sorted, de-duplicated list of IDs, where a
// leading ^ excludes an ID or range. limit is the highest valid ID. On bad input it returns a
// plain-English reason instead.
func ResolveSelection(input string, limit int) (ids []int, reason string) {
	include := map[int]bool{}
	exclude := map[int]bool{}

	for _, token := range strings.Fields(input) {
		invalid := fmt.Sprintf("'%s' is not a valid ID or range.", token)
		core := strings.TrimPrefix(token, "^")
		target := include
		if strings.HasPrefix(token, "^") {
			target = exclude
		}

		if m := rangeToken.FindStringSubmatch(core); m != nil {
			start, err1 := strconv.Atoi(m[1])
			finish, err2 := strconv.Atoi(m[2])
			if err1 != nil || err2 != nil {
				return nil, invalid
			}
			if start > finish {
				start, finish = finish, start
			}
			if finish-start > maxRangeSpan {
				return nil, invalid
			}
			for i := start; i <= finish; i++ {
				target[i] = true
			}
		} else if numberToken.MatchString(core) {
			n, err := strconv.Atoi(core)
			if err != nil {
				return nil, invalid
			}
			target[n] = true
		} else {
			return nil, invalid
		}
	}

	var bad []int
	for _, set := range []map[int]bool{include, exclude} {
		for id := range set {
			if id < 1 || id > limit {
				bad = append(bad, id)
			}
		}
	}
	if len(bad) > 0 {
		sort.Ints(bad)
		var names []string
		for i, id := range bad {
			if i == 0 || id != bad[i-1] {
				names = append(names, strconv.Itoa(id))
			}
		}
		shown := strings.Join(names, ", ")
		if len(names) > maxListedIDs {
			shown = strings.Join(names[:maxListedIDs], ", ") + fmt.Sprintf(", ... (%d more)", len(names)-maxListedIDs)
		}
		return nil, fmt.Sprintf("ID(s) %s are out of range (1-%d).", shown, limit)
	}

	for id := range include {
		if !exclude[id] {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids, ""
}

// ExpandAllSelection turns "a" or "A" into "1-N" for selecting all items
func ExpandAllSelection(input string, limit int) string {
	if strings.EqualFold(strings.TrimSpace(input), "a") {
		return fmt.Sprintf("1-%d", limit)
	}
	return input
}

// ResolvedSelection is the parsed selection of available models/nodes/directories with any prefixes or suffixes
// for each id, and whether they are to be excluded from the selection
type ResolvedSelection struct {
	Id  int
	Pre string
	Suf string
	Exc bool
}

// ResolveSelectionNew turns text like "1-3 @5 ^2+" into a sorted, de-duplicated list of IDs, where a
// leading ^ excludes an ID or range, + denotes dbt's graph and @ operators. limit is the highest
// valid ID. On bad input it returns a plain-English reason instead, returns the IDs, any prefixes
// or suffixes, and whether an id should be excluded as indicated by the ^ operator
func ResolveSelectionNew(input string, limit int) (Picks []ResolvedSelection, reason string) {
	include := map[int]bool{}
	exclude := map[int]bool{}

	for _, token := range strings.Fields(input) {
		invalid := fmt.Sprintf("'%s' is not a valid ID or range.", token)
		core := strings.TrimPrefix(token, "^")
		target := include
		if strings.HasPrefix(token, "^") {
			target = exclude
		}

		if m := rangeToken.FindStringSubmatch(core); m != nil {
			start, err1 := strconv.Atoi(m[1])
			finish, err2 := strconv.Atoi(m[2])
			if err1 != nil || err2 != nil {
				return nil, invalid
			}
			if start > finish {
				start, finish = finish, start
			}
			if finish-start > maxRangeSpan {
				return nil, invalid
			}
			for i := start; i <= finish; i++ {
				target[i] = true
			}
		} else if numberToken.MatchString(core) {
			n, err := strconv.Atoi(core)
			if err != nil {
				return nil, invalid
			}
			target[n] = true
		} else {
			return nil, invalid
		}
	}

	var bad []int
	for _, set := range []map[int]bool{include, exclude} {
		for id := range set {
			if id < 1 || id > limit {
				bad = append(bad, id)
			}
		}
	}
	if len(bad) > 0 {
		sort.Ints(bad)
		var names []string
		for i, id := range bad {
			if i == 0 || id != bad[i-1] {
				names = append(names, strconv.Itoa(id))
			}
		}
		shown := strings.Join(names, ", ")
		if len(names) > maxListedIDs {
			shown = strings.Join(names[:maxListedIDs], ", ") + fmt.Sprintf(", ... (%d more)", len(names)-maxListedIDs)
		}
		return nil, fmt.Sprintf("ID(s) %s are out of range (1-%d).", shown, limit)
	}

	for id := range include {
		if !exclude[id] {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids, ""
}
