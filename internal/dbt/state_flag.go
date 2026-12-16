package dbt

import "fmt"

// StateFlag is --state: on its own it compares with the target folder; --state=DIR compares with
// DIR relative to the project folder.
type StateFlag struct {
	Enabled bool
	Dir     string
}

func (s *StateFlag) IsBoolFlag() bool { return true }

func (s *StateFlag) String() string {
	if s == nil || !s.Enabled {
		return ""
	}
	return s.Dir
}

func (s *StateFlag) Set(value string) error {
	switch value {
	case "true":
		*s = StateFlag{Enabled: true}
	case "false":
		*s = StateFlag{}
	case "":
		return fmt.Errorf("expected a folder, e.g. --state=target/baseline")
	default:
		*s = StateFlag{Enabled: true, Dir: value}
	}
	return nil
}
