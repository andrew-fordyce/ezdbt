package commands

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"ezdbt/internal/ui"
)

// options are the settings every command shares.
type options struct{ noTip bool }

// flagsFor starts a flag set for a command. Every command understands --no-tip.
func flagsFor(name string, usageArgs ...string) (*flag.FlagSet, *options) {
	o := &options{noTip: os.Getenv("NONSENSE_NO_TIPS") != ""}
	commandName := "ezdbt " + name
	if len(usageArgs) > 0 {
		commandName += " " + strings.Join(usageArgs, " ")
	}
	fs := flag.NewFlagSet(commandName, flag.ContinueOnError)
	fs.BoolVar(&o.noTip, "no-tip", o.noTip, "hide the explanatory tip")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: %s [options]\n\noptions:\n", fs.Name())
		fs.VisitAll(func(f *flag.Flag) {
			if f.Usage == "" {
				return // hidden, e.g. a dbt v2 flag on dbt v1
			}
			flagText := "--" + f.Name
			if len(f.Name) == 1 {
				flagText = "-" + f.Name
			}
			fmt.Fprintf(fs.Output(), "  %-18s %s\n", flagText, f.Usage)
		})
	}
	return fs, o
}

// parseFlags parses a command's arguments. ok is false when the program should stop now.
func parseFlags(fs *flag.FlagSet, args []string) (code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return 2, false
	}
	return 0, true
}

// parseFlagsInterspersed is parseFlags plus up to max positional arguments, which may come before,
// between or after the flags (Go's flag package alone stops at the first positional). Everything
// after "--" is positional.
func parseFlagsInterspersed(fs *flag.FlagSet, args []string, max int) (pos []string, code int, ok bool) {
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0, false
			}
			return nil, 2, false
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			pos = append(pos, rest...)
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) > max {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument %q\n", fs.Name(), pos[max])
		return nil, 2, false
	}
	return pos, 0, true
}

// showTip prints an explanatory tip unless tips are switched off.
func showTip(o options, text string) {
	if !o.noTip {
		ui.Say("Blue", text)
	}
}
