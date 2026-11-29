// run.go - ezdbt run command: interactively choose dbt models and run them
package main

import (
	"fmt"
	"strings"
)

type runOptions struct {
	common  options
	command string
	scope   string
	filter  string
	state   bool
}

func runRunCommand(args []string) int {
	fs, o := flagsFor("run")
	code, ok := parseFlags(fs, args)
	if !ok {
		return code
	}

	preflight()

	opts := runOptions{
		common:  *o,
		command: "run",
		scope:   "Model",
		state:   false,
	}

	showTip(opts.common, "This command runs dbt models. It filters by file name, directory, or model name, "+
		"and lets you pick exactly which models to run.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project, pass -ProjectDir, or set DBT_PROJECT_DIR, then try again.")
	}

	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	files, err := findDbtFiles(projectDir)
	if err != nil {
		fail("Error: could not read dbt models. Aborting.", err.Error())
	}

	if len(files) == 0 {
		fail("Error: no .sql or .py model files found in the project. Aborting.")
	}

	say("DarkGray", fmt.Sprintf("Found %d model(s)", len(files)))
	fmt.Println()

	// Interactive selection loop
	selectedIDs, err := interactiveModelSelection(files, opts)
	if err != nil {
		if strings.Contains(err.Error(), "quit") {
			say("DarkGray", "Quit.")
			return 0
		}
		fail("Error: selection failed. Aborting.", err.Error())
	}

	if len(selectedIDs) == 0 {
		say("DarkGray", "No models selected.")
		return 0
	}

	// Build and execute the dbt command
	selectedModels := make([]string, len(selectedIDs))
	for i, id := range selectedIDs {
		selectedModels[i] = files[id].Model
	}

	cmdArgs := []string{opts.command, "--select", strings.Join(selectedModels, " ")}
	displayCmd := displayCommand(cmdArgs)

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCmd)
	fmt.Println()

	// Confirm before running
	line, ok := prompt("Input 'y' to run, 'l' to list (dbt ls), or 'q' to quit")
	if !ok || line == "" || strings.ToLower(line) == "y" {
		fmt.Println()
		return runDbtModel(opts.command, selectedModels)
	}

	if strings.ToLower(line) == "l" {
		fmt.Println()
		return runDbtModel("ls", selectedModels)
	}

	if strings.ToLower(line) == "q" {
		say("DarkGray", "Quit.")
		fmt.Println()
		return 0
	}

	say("Red", "Error: Invalid input. Aborting.")
	fmt.Println()
	return 1
}

// interactiveModelSelection presents a table of models and lets the user pick them
func interactiveModelSelection(files []dbtFile, opts runOptions) ([]int, error) {
	if len(files) > 100 {
		say("Yellow", fmt.Sprintf("Warning: found %d models. Consider using a text filter.", len(files)))
		fmt.Println()
	}

	// Build table rows - each row is a slice of cells
	rows := make([][]cell, len(files))
	for i, f := range files {
		rows[i] = []cell{
			{text: f.Model},
			{text: f.Directory, color: "DarkGray"},
		}
	}

	headers := []string{"Model", "Directory"}
	table(fmt.Sprintf("Available %s files", opts.scope), headers, rows, true)

	fmt.Println()
	say("DarkGray", "Syntax: separate by spaces for listed IDs, hyphenate for ranges, prefix ^ to exclude.")
	say("DarkGray", "Example: 1 3-5 ^2")
	fmt.Println()

	line, ok := prompt("Select models by ID")
	if !ok {
		return nil, fmt.Errorf("quit")
	}

	expanded := expandAllSelection(line, len(files))
	ids, reason := resolveSelection(expanded, len(files))
	if reason != "" {
		say("Red", fmt.Sprintf("Error: %s", reason))
		return nil, fmt.Errorf(reason)
	}

	return ids, nil
}

// runDbtModel executes a dbt command with the selected models
func runDbtModel(command string, models []string) int {
	cmdArgs := []string{command, "--select", strings.Join(models, " ")}
	if !runDbt(cmdArgs...) {
		return 1
	}
	return 0
}

func runBuildCommand(args []string) int {
	fs, o := flagsFor("build")
	code, ok := parseFlags(fs, args)
	if !ok {
		return code
	}

	// Similar to run but with 'build' command
	opts := runOptions{
		common:  *o,
		command: "build",
	}

	showTip(opts.common, "This command builds dbt models (runs them, then tests and seeds). "+
		"It filters by file name, directory, or model name, and lets you pick exactly which models to build.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project, pass -ProjectDir, or set DBT_PROJECT_DIR, then try again.")
	}

	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	files, err := findDbtFiles(projectDir)
	if err != nil {
		fail("Error: could not read dbt models. Aborting.", err.Error())
	}

	if len(files) == 0 {
		fail("Error: no .sql or .py model files found in the project. Aborting.")
	}

	say("DarkGray", fmt.Sprintf("Found %d model(s)", len(files)))
	fmt.Println()

	selectedIDs, err := interactiveModelSelection(files, opts)
	if err != nil {
		if strings.Contains(err.Error(), "quit") {
			say("DarkGray", "Quit.")
			return 0
		}
		fail("Error: selection failed. Aborting.", err.Error())
	}

	if len(selectedIDs) == 0 {
		say("DarkGray", "No models selected.")
		return 0
	}

	selectedModels := make([]string, len(selectedIDs))
	for i, id := range selectedIDs {
		selectedModels[i] = files[id].Model
	}

	cmdArgs := []string{opts.command, "--select", strings.Join(selectedModels, " ")}
	displayCmd := displayCommand(cmdArgs)

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCmd)
	fmt.Println()

	line, ok := prompt("Input 'y' to run, 'l' to list (dbt ls), or 'q' to quit")
	if !ok || line == "" || strings.ToLower(line) == "y" {
		fmt.Println()
		return runDbtModel(opts.command, selectedModels)
	}

	if strings.ToLower(line) == "l" {
		fmt.Println()
		return runDbtModel("ls", selectedModels)
	}

	if strings.ToLower(line) == "q" {
		say("DarkGray", "Quit.")
		fmt.Println()
		return 0
	}

	say("Red", "Error: Invalid input. Aborting.")
	fmt.Println()
	return 1
}

func runCompileCommand(args []string) int {
	fs, o := flagsFor("compile")
	code, ok := parseFlags(fs, args)
	if !ok {
		return code
	}

	// Similar to run but with 'compile' command
	opts := runOptions{
		common:  *o,
		command: "compile",
	}

	showTip(opts.common, "This command compiles dbt models (checks syntax and resolves references). "+
		"It filters by file name, directory, or model name, and lets you pick exactly which models to compile.")

	projectDir, projectSource, err := dbtProjectDir()
	if err != nil {
		fail("Error: could not find a dbt project. Aborting.",
			"Navigate into your dbt project, pass -ProjectDir, or set DBT_PROJECT_DIR, then try again.")
	}

	say("DarkGray", fmt.Sprintf("Using dbt project: %s (%s)", projectDir, projectSource))

	files, err := findDbtFiles(projectDir)
	if err != nil {
		fail("Error: could not read dbt models. Aborting.", err.Error())
	}

	if len(files) == 0 {
		fail("Error: no .sql or .py model files found in the project. Aborting.")
	}

	say("DarkGray", fmt.Sprintf("Found %d model(s)", len(files)))
	fmt.Println()

	selectedIDs, err := interactiveModelSelection(files, opts)
	if err != nil {
		if strings.Contains(err.Error(), "quit") {
			say("DarkGray", "Quit.")
			return 0
		}
		fail("Error: selection failed. Aborting.", err.Error())
	}

	if len(selectedIDs) == 0 {
		say("DarkGray", "No models selected.")
		return 0
	}

	selectedModels := make([]string, len(selectedIDs))
	for i, id := range selectedIDs {
		selectedModels[i] = files[id].Model
	}

	cmdArgs := []string{opts.command, "--select", strings.Join(selectedModels, " ")}
	displayCmd := displayCommand(cmdArgs)

	fmt.Println()
	say("DarkGray", "Command to execute:")
	say("DarkGray", displayCmd)
	fmt.Println()

	line, ok := prompt("Input 'y' to run, 'l' to list (dbt ls), or 'q' to quit")
	if !ok || line == "" || strings.ToLower(line) == "y" {
		fmt.Println()
		return runDbtModel(opts.command, selectedModels)
	}

	if strings.ToLower(line) == "l" {
		fmt.Println()
		return runDbtModel("ls", selectedModels)
	}

	if strings.ToLower(line) == "q" {
		say("DarkGray", "Quit.")
		fmt.Println()
		return 0
	}

	say("Red", "Error: Invalid input. Aborting.")
	fmt.Println()
	return 1
}
