package ui

import (
	"io"
	"os"
	"testing"
)

func captureStdout(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()

	done := make(chan string)
	go func() {
		data, _ := io.ReadAll(reader)
		done <- string(data)
	}()
	run()
	_ = writer.Close()
	out := <-done
	_ = reader.Close()
	return out
}

func setUseColor(t *testing.T, enabled bool) {
	t.Helper()
	original := UseColor
	UseColor = enabled
	t.Cleanup(func() { UseColor = original })
}

func TestPaint(t *testing.T) {
	tests := []struct {
		name     string
		useColor bool
		color    string
		want     string
	}{
		{"colour off", false, "Red", "hi"},
		{"known colour", true, "Red", "\x1b[91mhi\x1b[0m"},
		{"unknown colour", true, "Purple", "hi"},
		{"default colour", true, "", "hi"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setUseColor(t, test.useColor)
			if got := Paint(test.color, "hi"); got != test.want {
				t.Errorf("Paint(%q, \"hi\") = %q, want %q", test.color, got, test.want)
			}
		})
	}
}

func TestPad(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{"shorter is padded", "ab", 5, "ab   "},
		{"exact width is unchanged", "abcde", 5, "abcde"},
		{"longer is not cut", "abcdef", 5, "abcdef"},
		{"counts characters, not bytes", "é", 3, "é  "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Pad(test.text, test.width); got != test.want {
				t.Errorf("Pad(%q, %d) = %q, want %q", test.text, test.width, got, test.want)
			}
		})
	}
}

func TestDisplayCommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"plain arguments", []string{"run", "--select", "stg_orders"}, "dbt run --select stg_orders"},
		{"space is quoted", []string{"run", "--select", "tag:daily model"}, "dbt run --select 'tag:daily model'"},
		{"quote is doubled", []string{"show", "--inline", "select 'x'"}, "dbt show --inline 'select ''x'''"},
		{"newline is quoted", []string{"show", "--inline", "select\n1"}, "dbt show --inline 'select\n1'"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := DisplayCommand(test.args); got != test.want {
				t.Errorf("DisplayCommand(%q) = %q, want %q", test.args, got, test.want)
			}
		})
	}
}
